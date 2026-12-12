// Package paystack is the web checkout provider (cards, bank transfer, USSD) for
// listeners who subscribe outside the App Store and Google Play. It is the
// payment rail most Nigerian listeners actually have, and it is the only way
// the web app can take a subscription at all.
//
// The trust model matches the store verifiers: the client never asserts a
// plan. A subscription is written only after this server has either asked
// Paystack's API about a transaction it initialised itself, or received a
// webhook whose HMAC proves Paystack sent it.
//
// Identity, mapped onto the existing subscriptions columns so the notification
// ledger (store_notifications) works unchanged:
//
//	original_transaction_id = Paystack customer code (CUS_...), stable per account
//	purchase_token          = Paystack subscription code (SUB_...), once known
//	provider_transaction_id = the latest transaction reference
//	product_id              = the catalogue plan id (monthly, annual)
package paystack

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha512"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/Teamthy/i-confess/internal/billing"
	"github.com/Teamthy/i-confess/internal/models"
)

// Environment variables that configure Paystack. Documented in docs/BILLING.md.
const (
	EnvSecretKey     = "PAYSTACK_SECRET_KEY"
	EnvWebhookSecret = "PAYSTACK_WEBHOOK_SECRET"
	EnvCallbackURL   = "PAYSTACK_CALLBACK_URL"
	EnvBaseURL       = "PAYSTACK_BASE_URL"
	// EnvPlanPrefix + "<PLAN>_<CURRENCY>" holds a Paystack plan code,
	// e.g. PAYSTACK_PLAN_MONTHLY_NGN=PLN_abc123.
	EnvPlanPrefix = "PAYSTACK_PLAN_"

	// Provider is the subscriptions.provider value.
	Provider = "paystack"

	paystackDefaultBaseURL = "https://api.paystack.co"
	// paystackRenewalSlack keeps a renewing subscriber entitled across the
	// hours between the period's end and Paystack's renewal charge (and its
	// webhook) landing. Without it every renewal would flicker to free at
	// midnight.
	paystackRenewalSlack = 48 * time.Hour
	// paystackFailedPaymentGrace is how long a subscriber keeps access after a
	// renewal charge fails. Paystack marks the subscription "attention" and
	// retries on the next payment date; a few days lets the listener fix the
	// card from the manage link without losing their practice.
	paystackFailedPaymentGrace = 3 * 24 * time.Hour
	// paystackSignatureTolerance bounds clock skew on the timestamped signature.
	paystackSignatureTolerance = 5 * time.Minute
)

// ErrSignature means a webhook did not carry a valid signature.
var ErrSignature = errors.New("paystack: webhook signature is invalid")

// PlanCodes maps catalogue plan id -> currency -> Paystack plan code.
type PlanCodes map[string]map[string]string

// Code returns the Paystack plan code for a plan and currency.
func (p PlanCodes) Code(planID, currency string) (string, bool) {
	byCur, ok := p[strings.ToLower(strings.TrimSpace(planID))]
	if !ok {
		return "", false
	}
	code, ok := byCur[strings.ToUpper(strings.TrimSpace(currency))]
	return code, ok && code != ""
}

// Lookup reverses a plan code to its catalogue plan and currency.
func (p PlanCodes) Lookup(code string) (planID, currency string, ok bool) {
	code = strings.TrimSpace(code)
	if code == "" {
		return "", "", false
	}
	for plan, byCur := range p {
		for cur, c := range byCur {
			if c == code {
				return plan, cur, true
			}
		}
	}
	return "", "", false
}

// Offers lists every (plan, currency) pair that can be bought on the web.
func (p PlanCodes) Offers() []CheckoutOffer {
	var out []CheckoutOffer
	for plan, byCur := range p {
		for cur, code := range byCur {
			if code != "" {
				out = append(out, CheckoutOffer{Provider: Provider, PlanID: plan, Currency: cur})
			}
		}
	}
	sortOffers(out)
	return out
}

// CheckoutOffer is one plan a web checkout provider can sell.
type CheckoutOffer struct {
	Provider string `json:"provider"`
	PlanID   string `json:"plan_id"`
	Currency string `json:"currency"`
}

func sortOffers(o []CheckoutOffer) {
	for i := 1; i < len(o); i++ {
		for j := i; j > 0 && offerKey(o[j]) < offerKey(o[j-1]); j-- {
			o[j], o[j-1] = o[j-1], o[j]
		}
	}
}

func offerKey(o CheckoutOffer) string { return o.Provider + "|" + o.PlanID + "|" + o.Currency }

// Client is a configured Paystack client.
type Client struct {
	SecretKey     string
	WebhookSecret string
	BaseURL       string
	CallbackURL   string
	Plans         PlanCodes
	HTTP          *http.Client
}

// FromEnv builds the client from the environment. It returns an error
// wrapping billing.ErrUnconfigured when no secret key or no plan code is set, so the
// checkout route can answer 503 rather than pretend.
func FromEnv() (*Client, error) {
	secret := strings.TrimSpace(os.Getenv(EnvSecretKey))
	if secret == "" {
		return nil, fmt.Errorf("%w: %s is not set", billing.ErrUnconfigured, EnvSecretKey)
	}
	plans := plansFromEnv(os.Environ())
	if len(plans) == 0 {
		return nil, fmt.Errorf("%w: no %s<PLAN>_<CURRENCY> plan code is set", billing.ErrUnconfigured, EnvPlanPrefix)
	}
	base := strings.TrimRight(strings.TrimSpace(os.Getenv(EnvBaseURL)), "/")
	if base == "" {
		base = paystackDefaultBaseURL
	}
	return &Client{
		SecretKey:     secret,
		WebhookSecret: strings.TrimSpace(os.Getenv(EnvWebhookSecret)),
		BaseURL:       base,
		CallbackURL:   strings.TrimSpace(os.Getenv(EnvCallbackURL)),
		Plans:         plans,
		HTTP:          &http.Client{Timeout: 15 * time.Second},
	}, nil
}

// ConfigProblems reports configuration that is present but unsafe for
// the given environment. Empty means fine (including "not configured").
func ConfigProblems(env string) []string {
	secret := strings.TrimSpace(os.Getenv(EnvSecretKey))
	if secret == "" {
		return nil
	}
	var out []string
	env = strings.ToLower(strings.TrimSpace(env))
	if env == "production" && strings.HasPrefix(secret, "sk_test_") {
		out = append(out, EnvSecretKey+" is a test key in production: payments would never settle")
	}
	if env != "development" && env != "test" && env != "production" && strings.HasPrefix(secret, "sk_live_") {
		out = append(out, EnvSecretKey+" is a live key outside production: real cards would be charged")
	}
	if cb := strings.TrimSpace(os.Getenv(EnvCallbackURL)); cb != "" {
		if u, err := url.Parse(cb); err != nil || u.Scheme == "" || u.Host == "" {
			out = append(out, EnvCallbackURL+" must be an absolute URL")
		}
	}
	return out
}

func plansFromEnv(environ []string) PlanCodes {
	out := PlanCodes{}
	for _, kv := range environ {
		key, val, ok := strings.Cut(kv, "=")
		if !ok || !strings.HasPrefix(key, EnvPlanPrefix) {
			continue
		}
		val = strings.TrimSpace(val)
		rest := strings.TrimPrefix(key, EnvPlanPrefix)
		i := strings.LastIndex(rest, "_")
		if val == "" || i <= 0 || i == len(rest)-1 {
			continue
		}
		plan := strings.ToLower(rest[:i])
		cur := strings.ToUpper(rest[i+1:])
		if out[plan] == nil {
			out[plan] = map[string]string{}
		}
		out[plan][cur] = val
	}
	return out
}

// NewCheckoutReference returns an unguessable transaction reference.
func NewCheckoutReference() string {
	var b [12]byte
	_, _ = rand.Read(b[:])
	return "ic_" + hex.EncodeToString(b[:])
}

// Init is what the server asks Paystack to start.
type Init struct {
	Email       string
	PlanID      string
	Currency    string
	AmountMinor int64 // informational; the plan code's amount wins at Paystack
	UserID      string
	Reference   string
	CallbackURL string
}

// InitResult is where the listener is sent to pay.
type InitResult struct {
	AuthorizationURL string `json:"authorization_url"`
	AccessCode       string `json:"access_code"`
	Reference        string `json:"reference"`
	PlanCode         string `json:"-"`
}

type paystackEnvelope struct {
	Status  bool            `json:"status"`
	Message string          `json:"message"`
	Data    json.RawMessage `json:"data"`
}

func (p *Client) do(ctx context.Context, method, path string, body any, out any) error {
	var rdr io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return err
		}
		rdr = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, p.BaseURL+path, rdr)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+p.SecretKey)
	req.Header.Set("Accept", "application/json")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	client := p.HTTP
	if client == nil {
		client = &http.Client{Timeout: 15 * time.Second}
	}
	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("%w: paystack %s %s: %v", billing.ErrProviderError, method, path, err)
	}
	defer func() { _ = resp.Body.Close() }()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return fmt.Errorf("%w: paystack read: %v", billing.ErrProviderError, err)
	}
	var env paystackEnvelope
	if err := json.Unmarshal(raw, &env); err != nil {
		return fmt.Errorf("%w: paystack %s %s answered %d with non-JSON", billing.ErrProviderError, method, path, resp.StatusCode)
	}
	switch {
	case resp.StatusCode == http.StatusNotFound || (resp.StatusCode == http.StatusBadRequest && !env.Status):
		return fmt.Errorf("%w: paystack: %s", billing.ErrInvalidReceipt, env.Message)
	case resp.StatusCode == http.StatusUnauthorized:
		return fmt.Errorf("%w: paystack rejected the secret key", billing.ErrUnconfigured)
	case resp.StatusCode >= 300 || !env.Status:
		return fmt.Errorf("%w: paystack %s %s answered %d: %s", billing.ErrProviderError, method, path, resp.StatusCode, env.Message)
	}
	if out != nil {
		if err := json.Unmarshal(env.Data, out); err != nil {
			return fmt.Errorf("%w: paystack data: %v", billing.ErrProviderError, err)
		}
	}
	return nil
}

// Initialize starts a subscription checkout for a catalogue plan.
func (p *Client) Initialize(ctx context.Context, in Init) (InitResult, error) {
	code, ok := p.Plans.Code(in.PlanID, in.Currency)
	if !ok {
		return InitResult{}, fmt.Errorf("%w: no Paystack plan for %s in %s", billing.ErrInvalidReceipt, in.PlanID, in.Currency)
	}
	if strings.TrimSpace(in.Email) == "" {
		return InitResult{}, fmt.Errorf("%w: an email address is required", billing.ErrInvalidReceipt)
	}
	callback := in.CallbackURL
	if callback == "" {
		callback = p.CallbackURL
	}
	amount := in.AmountMinor
	if amount <= 0 {
		amount = 100 // Paystack requires an amount; the plan's own amount overrides it.
	}
	body := map[string]any{
		"email":     in.Email,
		"amount":    strconv.FormatInt(amount, 10),
		"currency":  strings.ToUpper(in.Currency),
		"plan":      code,
		"reference": in.Reference,
		"metadata": map[string]any{
			"user_id":  in.UserID,
			"plan_id":  in.PlanID,
			"source":   "iconfess_web",
			"currency": strings.ToUpper(in.Currency),
		},
	}
	if callback != "" {
		body["callback_url"] = callback
	}
	var res InitResult
	if err := p.do(ctx, http.MethodPost, "/transaction/initialize", body, &res); err != nil {
		return InitResult{}, err
	}
	if res.AuthorizationURL == "" {
		return InitResult{}, fmt.Errorf("%w: paystack returned no authorization_url", billing.ErrProviderError)
	}
	if res.Reference == "" {
		res.Reference = in.Reference
	}
	res.PlanCode = code
	return res, nil
}

// Transaction is the part of a verified transaction the server uses.
type Transaction struct {
	ID          int64
	Reference   string
	Status      string // success | failed | abandoned | ...
	AmountMinor int64
	Currency    string
	PaidAt      time.Time
	PlanCode    string
	PlanID      string // resolved from PlanCode via configured plan codes
	Customer    Customer
	Metadata    map[string]any
	Domain      string // test | live
}

// Customer identifies the payer.
type Customer struct {
	CustomerCode string `json:"customer_code"`
	Email        string `json:"email"`
}

type paystackTxWire struct {
	ID        int64           `json:"id"`
	Reference string          `json:"reference"`
	Status    string          `json:"status"`
	Amount    json.Number     `json:"amount"`
	Currency  string          `json:"currency"`
	PaidAt    string          `json:"paid_at"`
	PaidAtAlt string          `json:"paidAt"`
	Plan      json.RawMessage `json:"plan"`
	PlanObj   json.RawMessage `json:"plan_object"`
	Customer  Customer        `json:"customer"`
	Metadata  json.RawMessage `json:"metadata"`
	Domain    string          `json:"domain"`
	CreatedAt string          `json:"created_at"`
}

func (w paystackTxWire) toTransaction(plans PlanCodes) Transaction {
	amt, _ := w.Amount.Int64()
	tx := Transaction{
		ID:          w.ID,
		Reference:   w.Reference,
		Status:      strings.ToLower(w.Status),
		AmountMinor: amt,
		Currency:    strings.ToUpper(w.Currency),
		Customer:    w.Customer,
		Domain:      w.Domain,
		Metadata:    decodeMetadata(w.Metadata),
	}
	paid := firstNonEmpty(w.PaidAt, w.PaidAtAlt, w.CreatedAt)
	if t, ok := ParseTime(paid); ok {
		tx.PaidAt = t
	}
	tx.PlanCode = planCode(w.Plan)
	if tx.PlanCode == "" {
		tx.PlanCode = planCode(w.PlanObj)
	}
	if plan, _, ok := plans.Lookup(tx.PlanCode); ok {
		tx.PlanID = plan
	}
	return tx
}

// planCode reads a plan that Paystack sends either as a code string or as an
// object with plan_code, depending on the endpoint.
func planCode(raw json.RawMessage) string {
	if len(raw) == 0 || string(raw) == "null" {
		return ""
	}
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return strings.TrimSpace(s)
	}
	var obj struct {
		PlanCode string `json:"plan_code"`
	}
	if json.Unmarshal(raw, &obj) == nil {
		return strings.TrimSpace(obj.PlanCode)
	}
	return ""
}

// decodeMetadata reads metadata, which Paystack returns as an object or, when
// it was sent as a string, as a JSON-encoded string.
func decodeMetadata(raw json.RawMessage) map[string]any {
	if len(raw) == 0 || string(raw) == "null" {
		return nil
	}
	var m map[string]any
	if json.Unmarshal(raw, &m) == nil {
		return m
	}
	var s string
	if json.Unmarshal(raw, &s) == nil && s != "" {
		if json.Unmarshal([]byte(s), &m) == nil {
			return m
		}
	}
	return nil
}

func metaString(m map[string]any, key string) string {
	if m == nil {
		return ""
	}
	if v, ok := m[key].(string); ok {
		return strings.TrimSpace(v)
	}
	return ""
}

// VerifyTransaction asks Paystack what happened to a reference.
func (p *Client) VerifyTransaction(ctx context.Context, reference string) (Transaction, error) {
	reference = strings.TrimSpace(reference)
	if reference == "" {
		return Transaction{}, fmt.Errorf("%w: reference is required", billing.ErrInvalidReceipt)
	}
	var w paystackTxWire
	if err := p.do(ctx, http.MethodGet, "/transaction/verify/"+url.PathEscape(reference), nil, &w); err != nil {
		return Transaction{}, err
	}
	return w.toTransaction(p.Plans), nil
}

// ManageLink returns Paystack's hosted page where the subscriber can update
// their card or cancel.
func (p *Client) ManageLink(ctx context.Context, subscriptionCode string) (string, error) {
	subscriptionCode = strings.TrimSpace(subscriptionCode)
	if subscriptionCode == "" {
		return "", fmt.Errorf("%w: no Paystack subscription code is recorded yet", billing.ErrInvalidReceipt)
	}
	var out struct {
		Link string `json:"link"`
	}
	if err := p.do(ctx, http.MethodGet, "/subscription/"+url.PathEscape(subscriptionCode)+"/manage/link", nil, &out); err != nil {
		return "", err
	}
	if out.Link == "" {
		return "", fmt.Errorf("%w: paystack returned no manage link", billing.ErrProviderError)
	}
	return out.Link, nil
}

// VerifySignature checks a webhook body against its signature headers.
//
// Paystack signs with one of two schemes:
//
//   - Paystack-Signature: t=<unix>,v1=<key id>:<hex hmac>[,v1=...] — HMAC-SHA512
//     over "<t>.<body>" keyed with the webhook signing secret (whsec_...).
//     The timestamp must be within five minutes.
//   - x-paystack-signature: <hex hmac> — the legacy scheme, HMAC-SHA512 over the
//     body keyed with the secret key.
//
// The timestamped scheme is preferred whenever a webhook secret is configured;
// the legacy one is accepted only when it is not, so configuring the new
// secret also retires the replayable legacy signature.
func (p *Client) VerifySignature(h http.Header, body []byte, now time.Time) error {
	if p.WebhookSecret != "" {
		sig := h.Get("Paystack-Signature")
		if sig == "" {
			return fmt.Errorf("%w: Paystack-Signature header is missing", ErrSignature)
		}
		return verifyTimestamped(sig, p.WebhookSecret, body, now)
	}
	legacy := strings.TrimSpace(h.Get("X-Paystack-Signature"))
	if legacy == "" || p.SecretKey == "" {
		return fmt.Errorf("%w: x-paystack-signature header is missing", ErrSignature)
	}
	mac := hmac.New(sha512.New, []byte(p.SecretKey))
	mac.Write(body)
	want := hex.EncodeToString(mac.Sum(nil))
	if !hmac.Equal([]byte(strings.ToLower(legacy)), []byte(want)) {
		return ErrSignature
	}
	return nil
}

func verifyTimestamped(header, secret string, body []byte, now time.Time) error {
	var (
		ts   string
		sigs []string
	)
	for _, part := range strings.Split(header, ",") {
		k, v, ok := strings.Cut(strings.TrimSpace(part), "=")
		if !ok {
			continue
		}
		switch k {
		case "t":
			ts = v
		case "v1":
			// "<key id>:<signature>"; a header without a key id is tolerated.
			if _, s, ok := strings.Cut(v, ":"); ok {
				sigs = append(sigs, s)
			} else {
				sigs = append(sigs, v)
			}
		}
	}
	if ts == "" || len(sigs) == 0 {
		return fmt.Errorf("%w: malformed Paystack-Signature header", ErrSignature)
	}
	secs, err := strconv.ParseInt(ts, 10, 64)
	if err != nil {
		return fmt.Errorf("%w: bad timestamp", ErrSignature)
	}
	if d := now.Sub(time.Unix(secs, 0)); d > paystackSignatureTolerance || d < -paystackSignatureTolerance {
		return fmt.Errorf("%w: timestamp outside tolerance", ErrSignature)
	}
	mac := hmac.New(sha512.New, []byte(secret))
	mac.Write([]byte(ts))
	mac.Write([]byte("."))
	mac.Write(body)
	want := mac.Sum(nil)
	for _, s := range sigs {
		got, err := hex.DecodeString(strings.TrimSpace(s))
		if err == nil && hmac.Equal(got, want) {
			return nil
		}
	}
	return ErrSignature
}

// SignLegacy computes the legacy signature; used by tests and tools.
func SignLegacy(secretKey string, body []byte) string {
	mac := hmac.New(sha512.New, []byte(secretKey))
	mac.Write(body)
	return hex.EncodeToString(mac.Sum(nil))
}

// SignTimestamped computes a Paystack-Signature header value.
func SignTimestamped(secret, keyID string, body []byte, at time.Time) string {
	ts := strconv.FormatInt(at.Unix(), 10)
	mac := hmac.New(sha512.New, []byte(secret))
	mac.Write([]byte(ts))
	mac.Write([]byte("."))
	mac.Write(body)
	return "t=" + ts + ",v1=" + keyID + ":" + hex.EncodeToString(mac.Sum(nil))
}

// Event is a verified webhook resolved into this server's vocabulary.
type Event struct {
	Event string
	// NotificationID is a stable id for idempotency. Paystack events carry no
	// envelope id, so it is derived from the event name and the object's own
	// identifier (transaction id, subscription code, invoice code).
	NotificationID   string
	EventTime        time.Time
	CustomerCode     string
	CustomerEmail    string
	SubscriptionCode string
	Reference        string
	UserID           string // from metadata the server set at checkout
	PlanID           string
	Currency         string
	AmountMinor      int64

	// Applies reports whether the event changes entitlement.
	Applies   bool
	State     string
	ExpiresAt time.Time
	AutoRenew *bool
	Detail    string
	Domain    string
}

type paystackWebhookWire struct {
	Event string          `json:"event"`
	Data  json.RawMessage `json:"data"`
}

type paystackSubWire struct {
	SubscriptionCode string          `json:"subscription_code"`
	Status           string          `json:"status"`
	NextPaymentDate  string          `json:"next_payment_date"`
	CreatedAt        string          `json:"createdAt"`
	CreatedAtAlt     string          `json:"created_at"`
	UpdatedAt        string          `json:"updatedAt"`
	CancelledAt      string          `json:"cancelledAt"`
	Plan             json.RawMessage `json:"plan"`
	Customer         Customer        `json:"customer"`
	Domain           string          `json:"domain"`
}

type paystackInvoiceWire struct {
	InvoiceCode  string          `json:"invoice_code"`
	Amount       json.Number     `json:"amount"`
	Status       string          `json:"status"`
	Paid         bool            `json:"paid"`
	CreatedAt    string          `json:"created_at"`
	CreatedAtAlt string          `json:"createdAt"`
	UpdatedAt    string          `json:"updated_at"`
	Subscription paystackSubWire `json:"subscription"`
	Customer     Customer        `json:"customer"`
	Domain       string          `json:"domain"`
}

type paystackRefundWire struct {
	ID                   json.Number `json:"id"`
	Status               string      `json:"status"`
	TransactionReference string      `json:"transaction_reference"`
	Amount               json.Number `json:"amount"`
	Currency             string      `json:"currency"`
	Customer             Customer    `json:"customer"`
	CreatedAt            string      `json:"created_at"`
	UpdatedAt            string      `json:"updated_at"`
	Domain               string      `json:"domain"`
}

// ParseEvent decodes a webhook body (already signature-checked) and resolves
// what it means for entitlement. intervalFor returns a catalogue plan's
// interval (month, year, week); received is when the server saw the event,
// used only when Paystack's payload has no usable timestamp.
func (p *Client) ParseEvent(body []byte, intervalFor func(planID string) string, received time.Time) (Event, error) {
	var w paystackWebhookWire
	if err := json.Unmarshal(body, &w); err != nil {
		return Event{}, fmt.Errorf("paystack: webhook is not JSON: %w", err)
	}
	ev := Event{Event: w.Event, EventTime: received.UTC()}
	t := true
	f := false

	switch w.Event {
	case "charge.success":
		var tw paystackTxWire
		if err := json.Unmarshal(w.Data, &tw); err != nil {
			return ev, fmt.Errorf("paystack: charge.success data: %w", err)
		}
		tx := tw.toTransaction(p.Plans)
		ev.NotificationID = "charge.success:" + firstNonEmpty(strconv.FormatInt(tx.ID, 10), tx.Reference)
		if tx.ID == 0 {
			ev.NotificationID = "charge.success:" + tx.Reference
		}
		ev.Reference = tx.Reference
		ev.CustomerCode = tx.Customer.CustomerCode
		ev.CustomerEmail = tx.Customer.Email
		ev.UserID = metaString(tx.Metadata, "user_id")
		ev.Currency = tx.Currency
		ev.AmountMinor = tx.AmountMinor
		ev.Domain = tx.Domain
		ev.PlanID = tx.PlanID
		if ev.PlanID == "" {
			ev.PlanID = metaString(tx.Metadata, "plan_id")
		}
		if !tx.PaidAt.IsZero() {
			ev.EventTime = tx.PaidAt
		}
		if tx.PlanCode == "" {
			ev.Detail = "one-off charge with no plan; not a subscription payment"
			return ev, nil
		}
		if ev.PlanID == "" {
			ev.Detail = "charge for Paystack plan " + tx.PlanCode + " which is not mapped to a catalogue plan"
			return ev, nil
		}
		ev.Applies = true
		ev.State = models.SubscriptionActive
		ev.AutoRenew = &t
		ev.ExpiresAt = PeriodEnd(ev.EventTime, intervalFor(ev.PlanID)).Add(paystackRenewalSlack)
		ev.Detail = "paystack charge " + tx.Reference + " for " + ev.PlanID

	case "subscription.create", "subscription.not_renew", "subscription.disable", "subscription.expiring_cards":
		var sw paystackSubWire
		if err := json.Unmarshal(w.Data, &sw); err != nil {
			return ev, fmt.Errorf("paystack: %s data: %w", w.Event, err)
		}
		ev.SubscriptionCode = sw.SubscriptionCode
		ev.CustomerCode = sw.Customer.CustomerCode
		ev.CustomerEmail = sw.Customer.Email
		ev.Domain = sw.Domain
		if plan, cur, ok := p.Plans.Lookup(planCode(sw.Plan)); ok {
			ev.PlanID, ev.Currency = plan, cur
		}
		status := strings.ToLower(sw.Status)
		ev.NotificationID = w.Event + ":" + sw.SubscriptionCode + ":" + status
		if ts, ok := ParseTime(firstNonEmpty(sw.UpdatedAt, sw.CancelledAt, sw.CreatedAt, sw.CreatedAtAlt)); ok {
			ev.EventTime = ts
		}
		next, hasNext := ParseTime(sw.NextPaymentDate)
		switch w.Event {
		case "subscription.create":
			if !hasNext {
				ev.Detail = "subscription created without a next payment date; recorded only"
				return ev, nil
			}
			ev.Applies, ev.State, ev.AutoRenew = true, models.SubscriptionActive, &t
			ev.ExpiresAt = next.Add(paystackRenewalSlack)
			ev.Detail = "paystack subscription " + sw.SubscriptionCode + " created"
		case "subscription.not_renew":
			// Cancelled by the listener: entitled to the end of the paid period.
			if !hasNext {
				ev.Detail = "cancellation without a period end; recorded only, expiry already set by the last charge"
				ev.AutoRenew = &f
				return ev, nil
			}
			ev.Applies, ev.State, ev.AutoRenew = true, models.SubscriptionCancelled, &f
			ev.ExpiresAt = next
			ev.Detail = "paystack subscription " + sw.SubscriptionCode + " will not renew"
		case "subscription.disable":
			ev.Applies, ev.State, ev.AutoRenew = true, models.SubscriptionExpired, &f
			ev.ExpiresAt = ev.EventTime
			ev.Detail = "paystack subscription " + sw.SubscriptionCode + " disabled (" + status + ")"
		default:
			ev.Detail = "card expiring notice; nothing to change"
		}

	case "invoice.payment_failed", "invoice.create", "invoice.update":
		var iw paystackInvoiceWire
		if err := json.Unmarshal(w.Data, &iw); err != nil {
			return ev, fmt.Errorf("paystack: %s data: %w", w.Event, err)
		}
		ev.SubscriptionCode = iw.Subscription.SubscriptionCode
		ev.CustomerCode = firstNonEmpty(iw.Customer.CustomerCode, iw.Subscription.Customer.CustomerCode)
		ev.CustomerEmail = iw.Customer.Email
		ev.Domain = iw.Domain
		amt, _ := iw.Amount.Int64()
		ev.AmountMinor = amt
		ev.NotificationID = w.Event + ":" + firstNonEmpty(iw.InvoiceCode, ev.SubscriptionCode+":"+iw.CreatedAt)
		if ts, ok := ParseTime(firstNonEmpty(iw.UpdatedAt, iw.CreatedAt, iw.CreatedAtAlt)); ok {
			ev.EventTime = ts
		}
		if w.Event != "invoice.payment_failed" {
			ev.Detail = w.Event + " recorded; renewals are applied from charge.success"
			return ev, nil
		}
		ev.Applies, ev.State, ev.AutoRenew = true, models.SubscriptionGrace, &t
		ev.ExpiresAt = ev.EventTime.Add(paystackFailedPaymentGrace)
		ev.Detail = "paystack renewal charge failed; grace until the card is fixed"

	case "refund.processed":
		var rw paystackRefundWire
		if err := json.Unmarshal(w.Data, &rw); err != nil {
			return ev, fmt.Errorf("paystack: refund data: %w", err)
		}
		ev.CustomerCode = rw.Customer.CustomerCode
		ev.CustomerEmail = rw.Customer.Email
		ev.Reference = rw.TransactionReference
		ev.Domain = rw.Domain
		ev.Currency = strings.ToUpper(rw.Currency)
		amt, _ := rw.Amount.Int64()
		ev.AmountMinor = amt
		ev.NotificationID = "refund.processed:" + firstNonEmpty(rw.ID.String(), rw.TransactionReference)
		if ts, ok := ParseTime(firstNonEmpty(rw.UpdatedAt, rw.CreatedAt)); ok {
			ev.EventTime = ts
		}
		ev.Applies, ev.State, ev.AutoRenew = true, models.SubscriptionRefunded, &f
		ev.Detail = "paystack refund for " + rw.TransactionReference

	default:
		ev.NotificationID = w.Event + ":" + shortHash(body)
		ev.Detail = "event " + w.Event + " is not used for subscriptions"
	}
	if ev.NotificationID == "" || strings.HasSuffix(ev.NotificationID, ":") {
		ev.NotificationID = w.Event + ":" + shortHash(body)
	}
	return ev, nil
}

func shortHash(b []byte) string {
	sum := sha512.Sum512(b)
	return hex.EncodeToString(sum[:10])
}

// PeriodEnd adds one billing interval to a start time.
func PeriodEnd(start time.Time, interval string) time.Time {
	switch strings.ToLower(strings.TrimSpace(interval)) {
	case "year", "annual", "annually":
		return start.AddDate(1, 0, 0)
	case "week", "weekly":
		return start.AddDate(0, 0, 7)
	case "quarter", "quarterly":
		return start.AddDate(0, 3, 0)
	case "biannually":
		return start.AddDate(0, 6, 0)
	default:
		return start.AddDate(0, 1, 0)
	}
}

// RenewalExpiry is the entitlement end for a paid period starting at paidAt.
func RenewalExpiry(paidAt time.Time, interval string) time.Time {
	return PeriodEnd(paidAt, interval).Add(paystackRenewalSlack)
}

// ParseTime parses the timestamp shapes Paystack uses.
func ParseTime(s string) (time.Time, bool) {
	s = strings.TrimSpace(s)
	if s == "" || s == "null" {
		return time.Time{}, false
	}
	for _, layout := range []string{time.RFC3339Nano, time.RFC3339, "2006-01-02T15:04:05.000Z", "2006-01-02 15:04:05"} {
		if t, err := time.Parse(layout, s); err == nil {
			return t.UTC(), true
		}
	}
	return time.Time{}, false
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if s := strings.TrimSpace(v); s != "" && s != "0" {
			return s
		}
	}
	return ""
}
