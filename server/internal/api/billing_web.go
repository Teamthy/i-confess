package api

import (
	"context"
	"errors"
	"io"
	"log"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/Teamthy/i-confess/internal/analytics"
	"github.com/Teamthy/i-confess/internal/billing"
	"github.com/Teamthy/i-confess/internal/entitlements"
	"github.com/Teamthy/i-confess/internal/httpx"
	"github.com/Teamthy/i-confess/internal/models"
	"github.com/Teamthy/i-confess/internal/paystack"
	"github.com/Teamthy/i-confess/internal/store"
)

// Web checkout (Paystack).
//
// The flow:
//
//  1. POST /subscriptions/checkout {plan_id, currency}: the server records a
//     checkout for the caller, asks Paystack to initialise a transaction on the
//     matching Paystack plan, and returns the authorization_url.
//  2. The listener pays on Paystack's page (card, bank transfer, USSD) and is
//     sent back to the web app with ?reference=.
//  3. POST /subscriptions/checkout/{reference}/confirm: the server asks
//     Paystack about the reference and, if it settled, writes the
//     subscription. The webhook (charge.success) does the same independently,
//     so a listener who closes the tab is still subscribed.
//
// Renewals, failed renewals, cancellations and refunds arrive as webhooks and
// go through the same notification ledger as Apple and Google
// (store_notifications), which supplies idempotency and ordering.

// SetPaystack overrides the Paystack client (tests).
func (h *Handler) SetPaystack(p *paystack.Client) { h.paystack = p }

func (h *Handler) paystackClient() (*paystack.Client, error) {
	if h.paystack != nil {
		return h.paystack, nil
	}
	return paystack.FromEnv()
}

// catalogue returns the plan catalogue: the database when it has plans, the
// built-in defaults otherwise.
func (h *Handler) catalogue(ctx context.Context) []billing.Plan {
	if h.plans != nil {
		if dbPlans, err := h.plans.List(ctx); err == nil && len(dbPlans) > 0 {
			return dbPlans
		}
	}
	return billing.DefaultPlans
}

func findPlan(plans []billing.Plan, id string) (billing.Plan, bool) {
	id = strings.ToLower(strings.TrimSpace(id))
	for _, p := range plans {
		if strings.ToLower(p.ID) == id {
			return p, true
		}
	}
	return billing.Plan{}, false
}

func (h *Handler) intervalLookup(ctx context.Context) func(string) string {
	plans := h.catalogue(ctx)
	return func(id string) string {
		if p, ok := findPlan(plans, id); ok {
			return p.Interval
		}
		return "month"
	}
}

// webCheckoutOffers lists what the web can sell, or nil when no web checkout
// is configured. Offers whose plan is no longer in the catalogue are dropped.
func (h *Handler) webCheckoutOffers(ctx context.Context) []paystack.CheckoutOffer {
	ps, err := h.paystackClient()
	if err != nil {
		return nil
	}
	plans := h.catalogue(ctx)
	var out []paystack.CheckoutOffer
	for _, o := range ps.Plans.Offers() {
		if p, ok := findPlan(plans, o.PlanID); ok {
			if _, priced := p.AmountFor(o.Currency); priced {
				out = append(out, o)
			}
		}
	}
	return out
}

func writeBillingError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, billing.ErrUnconfigured):
		log.Printf("billing: web checkout is not configured: %v", err)
		httpx.WriteJSON(w, http.StatusServiceUnavailable, map[string]any{
			"error": "web payments are not set up on this deployment yet",
			"code":  "CHECKOUT_UNCONFIGURED",
		})
	case errors.Is(err, billing.ErrInvalidReceipt):
		httpx.WriteJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error(), "code": "CHECKOUT_INVALID"})
	default:
		log.Printf("billing: payment provider error: %v", err)
		httpx.WriteJSON(w, http.StatusBadGateway, map[string]any{
			"error": "the payment provider could not be reached; please try again",
			"code":  "PROVIDER_UNAVAILABLE",
		})
	}
}

// startCheckout begins a web subscription checkout.
func (h *Handler) startCheckout(w http.ResponseWriter, r *http.Request) {
	userID := h.userID(r)
	if userID == "" {
		httpx.WriteError(w, http.StatusUnauthorized, "authentication required")
		return
	}
	var req struct {
		PlanID   string `json:"plan_id"`
		Currency string `json:"currency"`
		Provider string `json:"provider"`
	}
	if err := httpx.DecodeJSON(r, &req); err != nil || strings.TrimSpace(req.PlanID) == "" {
		httpx.WriteError(w, http.StatusBadRequest, "plan_id is required")
		return
	}
	if req.Provider != "" && req.Provider != paystack.Provider {
		httpx.WriteError(w, http.StatusBadRequest, "provider must be paystack")
		return
	}
	if req.Currency == "" {
		req.Currency = "NGN"
	}
	req.Currency = strings.ToUpper(strings.TrimSpace(req.Currency))

	ps, err := h.paystackClient()
	if err != nil {
		writeBillingError(w, err)
		return
	}
	plan, ok := findPlan(h.catalogue(r.Context()), req.PlanID)
	if !ok {
		httpx.WriteJSON(w, http.StatusBadRequest, map[string]any{"error": "unknown plan", "code": "PLAN_UNKNOWN"})
		return
	}
	amount, ok := plan.AmountFor(req.Currency)
	if !ok {
		httpx.WriteJSON(w, http.StatusBadRequest, map[string]any{"error": "this plan has no price in " + req.Currency, "code": "CURRENCY_UNSUPPORTED"})
		return
	}
	planCode, ok := ps.Plans.Code(plan.ID, req.Currency)
	if !ok {
		httpx.WriteJSON(w, http.StatusBadRequest, map[string]any{"error": "this plan cannot be bought on the web in " + req.Currency, "code": "CURRENCY_UNSUPPORTED"})
		return
	}

	// Already premium through a provider: a second subscription would bill
	// twice. Operators can still see and fix edge cases from the console.
	if rec, err := h.users.SubscriptionRecord(r.Context(), userID); err == nil && rec != nil &&
		rec.Entitled(time.Now().UTC()) && rec.Provider != "" && rec.Provider != "admin" &&
		rec.Status != models.SubscriptionCancelled {
		httpx.WriteJSON(w, http.StatusConflict, map[string]any{
			"error":    "you already have an active subscription",
			"code":     "ALREADY_SUBSCRIBED",
			"provider": rec.Provider,
		})
		return
	}

	user, err := h.users.ByID(r.Context(), userID)
	if err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "could not load the account")
		return
	}

	ref := paystack.NewCheckoutReference()
	if err := h.users.CreateCheckout(r.Context(), store.Checkout{
		Reference: ref, UserID: userID, Provider: paystack.Provider, PlanID: plan.ID,
		Currency: req.Currency, AmountMinor: amount.Minor, PlanCode: planCode,
	}); err != nil {
		log.Printf("billing: could not record checkout for %s: %v", userID, err)
		httpx.WriteError(w, http.StatusInternalServerError, "could not start the checkout")
		return
	}
	res, err := ps.Initialize(r.Context(), paystack.Init{
		Email: user.Email, PlanID: plan.ID, Currency: req.Currency, AmountMinor: amount.Minor,
		UserID: userID, Reference: ref,
	})
	if err != nil {
		_ = h.users.FailCheckout(r.Context(), ref, "initialize: "+err.Error())
		writeBillingError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{
		"provider":          paystack.Provider,
		"reference":         ref,
		"authorization_url": res.AuthorizationURL,
		"access_code":       res.AccessCode,
		"plan_id":           plan.ID,
		"currency":          req.Currency,
		"amount":            amount,
	})
}

// confirmCheckout checks a checkout with Paystack and writes the subscription
// if it settled. Idempotent.
func (h *Handler) confirmCheckout(w http.ResponseWriter, r *http.Request) {
	userID := h.userID(r)
	if userID == "" {
		httpx.WriteError(w, http.StatusUnauthorized, "authentication required")
		return
	}
	ref := strings.TrimSpace(r.PathValue("reference"))
	co, err := h.users.CheckoutByReference(r.Context(), ref)
	if err != nil || co.UserID != userID {
		// Someone else's reference is reported exactly like a missing one.
		httpx.WriteJSON(w, http.StatusNotFound, map[string]any{"error": "checkout not found", "code": "CHECKOUT_NOT_FOUND"})
		return
	}
	if co.Status == store.CheckoutCompleted {
		h.writeConfirmed(w, r, userID, co, false)
		return
	}
	ps, err := h.paystackClient()
	if err != nil {
		writeBillingError(w, err)
		return
	}
	tx, err := ps.VerifyTransaction(r.Context(), ref)
	if err != nil {
		if errors.Is(err, billing.ErrInvalidReceipt) {
			// Paystack does not know the reference yet: the listener came back
			// before paying, or the page was opened by hand.
			httpx.WriteJSON(w, http.StatusOK, map[string]any{"verified": false, "status": store.CheckoutPending, "code": "PAYMENT_PENDING"})
			return
		}
		writeBillingError(w, err)
		return
	}
	switch tx.Status {
	case "success":
	case "failed", "abandoned", "reversed":
		_ = h.users.FailCheckout(r.Context(), ref, "paystack status "+tx.Status)
		httpx.WriteJSON(w, http.StatusOK, map[string]any{"verified": false, "status": store.CheckoutFailed, "code": "PAYMENT_FAILED", "detail": tx.Status})
		return
	default:
		httpx.WriteJSON(w, http.StatusOK, map[string]any{"verified": false, "status": store.CheckoutPending, "code": "PAYMENT_PENDING", "detail": tx.Status})
		return
	}
	if reason := checkoutMismatch(co, tx, userID); reason != "" {
		log.Printf("billing: paystack checkout %s refused: %s", ref, reason)
		_ = h.users.FailCheckout(r.Context(), ref, reason)
		httpx.WriteJSON(w, http.StatusConflict, map[string]any{"verified": false, "code": "CHECKOUT_MISMATCH", "error": "the payment does not match this checkout; contact support"})
		return
	}
	done, err := h.completePaystackCheckout(r.Context(), co, tx.Customer.CustomerCode, tx.Reference, tx.Domain, tx.PaidAt)
	if err != nil {
		h.writeCompleteError(w, ref, err)
		return
	}
	co.Status = store.CheckoutCompleted
	h.writeConfirmed(w, r, userID, co, done)
}

// checkoutMismatch reports why a settled transaction must not complete this
// checkout, or "" when it may.
func checkoutMismatch(co *store.Checkout, tx paystack.Transaction, userID string) string {
	switch {
	case !strings.EqualFold(tx.Currency, co.Currency):
		return "currency " + tx.Currency + " does not match checkout " + co.Currency
	case co.PlanCode != "" && tx.PlanCode != "" && tx.PlanCode != co.PlanCode:
		return "plan " + tx.PlanCode + " does not match checkout " + co.PlanCode
	case tx.Customer.CustomerCode == "":
		return "paystack returned no customer code"
	}
	if meta, _ := tx.Metadata["user_id"].(string); meta != "" && meta != userID {
		return "metadata user does not match checkout owner"
	}
	return ""
}

func (h *Handler) completePaystackCheckout(ctx context.Context, co *store.Checkout, customerCode, reference, domain string, paidAt time.Time) (bool, error) {
	if paidAt.IsZero() {
		paidAt = time.Now().UTC()
	}
	t := true
	expires := paystack.RenewalExpiry(paidAt, h.intervalLookup(ctx)(co.PlanID))
	done, err := h.users.CompleteCheckout(ctx, co.Reference, co.UserID, store.VerifiedSubscription{
		Plan:                  entitlements.PlanPremium,
		Status:                models.SubscriptionActive,
		ExpiresAt:             expires.UTC().Format(time.RFC3339),
		Provider:              paystack.Provider,
		ProviderTransactionID: reference,
		OriginalTransactionID: customerCode,
		ProductID:             co.PlanID,
		StoreEnvironment:      domain,
		AutoRenew:             &t,
	})
	if err == nil && done {
		h.trackBilling(ctx, co.UserID, analytics.EventSubscriptionStarted, map[string]any{"provider": paystack.Provider, "plan_id": co.PlanID, "currency": co.Currency})
	}
	return done, err
}

func (h *Handler) writeCompleteError(w http.ResponseWriter, ref string, err error) {
	switch {
	case errors.Is(err, store.ErrPurchaseOwned):
		httpx.WriteJSON(w, http.StatusConflict, map[string]any{"verified": false, "code": "RECEIPT_ALREADY_REDEEMED", "error": "this Paystack customer is already linked to another account"})
	default:
		log.Printf("billing: could not complete checkout %s: %v", ref, err)
		httpx.WriteError(w, http.StatusInternalServerError, "could not record the subscription")
	}
}

func (h *Handler) writeConfirmed(w http.ResponseWriter, r *http.Request, userID string, co *store.Checkout, firstTime bool) {
	rec, _ := h.users.SubscriptionRecord(r.Context(), userID)
	out := map[string]any{
		"verified":     true,
		"status":       store.CheckoutCompleted,
		"provider":     paystack.Provider,
		"plan_id":      co.PlanID,
		"plan":         entitlements.PlanPremium,
		"first_time":   firstTime,
		"entitlements": entitlementView(h.entitlementsFor(r.Context(), userID)),
	}
	if rec != nil {
		out["state"] = rec.EffectiveStatus(time.Now().UTC())
		out["expires_at"] = rec.EndsAt
	}
	httpx.WriteJSON(w, http.StatusOK, out)
}

// manageSubscription tells the client where the listener manages billing.
func (h *Handler) manageSubscription(w http.ResponseWriter, r *http.Request) {
	userID := h.userID(r)
	if userID == "" {
		httpx.WriteError(w, http.StatusUnauthorized, "authentication required")
		return
	}
	rec, err := h.users.SubscriptionRecord(r.Context(), userID)
	if err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "could not load subscription")
		return
	}
	if rec == nil || rec.Provider == "" || rec.Provider == "admin" {
		provider := "none"
		if rec != nil && rec.Provider == "admin" {
			provider = "admin"
		}
		httpx.WriteJSON(w, http.StatusOK, map[string]any{"provider": provider, "url": "", "detail": "nothing to manage: there is no paid subscription on this account"})
		return
	}
	switch rec.Provider {
	case "apple":
		httpx.WriteJSON(w, http.StatusOK, map[string]any{"provider": "apple", "url": "https://apps.apple.com/account/subscriptions"})
	case "google":
		u := "https://play.google.com/store/account/subscriptions"
		if pkg := strings.TrimSpace(os.Getenv(billing.EnvGooglePackage)); pkg != "" {
			u += "?package=" + pkg
		}
		httpx.WriteJSON(w, http.StatusOK, map[string]any{"provider": "google", "url": u})
	case paystack.Provider:
		ps, err := h.paystackClient()
		if err != nil {
			writeBillingError(w, err)
			return
		}
		link, err := ps.ManageLink(r.Context(), rec.PurchaseToken)
		if err != nil {
			if errors.Is(err, billing.ErrInvalidReceipt) {
				httpx.WriteJSON(w, http.StatusConflict, map[string]any{
					"provider": paystack.Provider, "code": "SUBSCRIPTION_PENDING",
					"error": "Paystack has not confirmed the subscription yet; try again in a few minutes",
				})
				return
			}
			writeBillingError(w, err)
			return
		}
		httpx.WriteJSON(w, http.StatusOK, map[string]any{"provider": paystack.Provider, "url": link})
	default:
		httpx.WriteJSON(w, http.StatusOK, map[string]any{"provider": rec.Provider, "url": ""})
	}
}

// paystackWebhook handles Paystack events.
func (h *Handler) paystackWebhook(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(io.LimitReader(r.Body, maxNotificationBody))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "could not read the notification body")
		return
	}
	ps, err := h.paystackClient()
	if err != nil {
		log.Printf("billing: Paystack webhook refused, not configured: %v", err)
		httpx.WriteJSON(w, http.StatusServiceUnavailable, map[string]any{"error": "paystack is not configured on this deployment", "code": "VERIFIER_UNCONFIGURED"})
		return
	}
	received := time.Now().UTC()
	if err := ps.VerifySignature(r.Header, body, received); err != nil {
		log.Printf("billing: Paystack webhook rejected: %v", err)
		httpx.WriteJSON(w, http.StatusUnauthorized, map[string]any{"error": "the notification signature could not be verified", "code": "INVALID_NOTIFICATION"})
		return
	}
	ctx := r.Context()
	ev, err := ps.ParseEvent(body, h.intervalLookup(ctx), received)
	if err != nil {
		log.Printf("billing: Paystack webhook unreadable: %v", err)
		// Signed but unparseable: retrying will not help.
		httpx.WriteJSON(w, http.StatusOK, notificationResponse{Provider: paystack.Provider, Status: store.NotificationIgnored, Detail: "unreadable payload"})
		return
	}

	// A first payment for a checkout this server started binds the account,
	// even if the listener never comes back to the confirm page.
	if ev.Event == "charge.success" && ev.Reference != "" && ev.Applies {
		if co, cerr := h.users.CheckoutByReference(ctx, ev.Reference); cerr == nil && co.Status != store.CheckoutCompleted {
			if ev.UserID != "" && ev.UserID != co.UserID {
				log.Printf("billing: Paystack charge %s metadata user does not match checkout owner; not binding", ev.Reference)
			} else if ev.CustomerCode != "" {
				if _, err := h.completePaystackCheckout(ctx, co, ev.CustomerCode, ev.Reference, ev.Domain, ev.EventTime); err != nil {
					if errors.Is(err, store.ErrPurchaseOwned) {
						log.Printf("billing: Paystack charge %s: customer already linked to another account", ev.Reference)
					} else {
						log.Printf("billing: could not complete checkout %s from webhook: %v", ev.Reference, err)
						httpx.WriteError(w, http.StatusInternalServerError, "could not record the notification")
						return
					}
				}
			}
		}
	}

	// A refund of an earlier payment must not end the period a later renewal
	// paid for. Only a refund of the current transaction revokes.
	if ev.Event == "refund.processed" && ev.Applies && ev.CustomerCode != "" {
		if owner, found, oerr := h.users.SubscriptionOwnerFor(ctx, paystack.Provider, ev.CustomerCode, ""); oerr == nil && found {
			if rec, rerr := h.users.SubscriptionRecord(ctx, owner); rerr == nil && rec != nil &&
				ev.Reference != "" && rec.ProviderTransactionID != "" && rec.ProviderTransactionID != ev.Reference {
				ev.Applies = false
				ev.Detail = "refund of earlier payment " + ev.Reference + "; current period (" + rec.ProviderTransactionID + ") unaffected"
			}
		}
	}

	plan := ""
	if ev.Applies && (ev.State == models.SubscriptionActive || ev.State == models.SubscriptionGrace) {
		plan = entitlements.PlanPremium
	}
	expires := ""
	if !ev.ExpiresAt.IsZero() {
		expires = ev.ExpiresAt.UTC().Format(time.RFC3339)
	}
	outcome, err := h.users.ApplyStoreNotification(ctx, store.StoreNotification{
		Provider:              paystack.Provider,
		NotificationID:        ev.NotificationID,
		NotificationType:      ev.Event,
		OriginalTransactionID: ev.CustomerCode,
		PurchaseToken:         ev.SubscriptionCode,
		EventTime:             ev.EventTime.UTC().Format(time.RFC3339),
		Applies:               ev.Applies,
		Plan:                  plan,
		State:                 ev.State,
		ExpiresAt:             expires,
		TransactionID:         ev.Reference,
		ProductID:             ev.PlanID,
		Environment:           ev.Domain,
		AutoRenew:             ev.AutoRenew,
		Detail:                ev.Detail,
	})
	if err != nil {
		log.Printf("billing: could not record Paystack notification %s: %v", ev.NotificationID, err)
		httpx.WriteError(w, http.StatusInternalServerError, "could not record the notification")
		return
	}
	logNotification(paystack.Provider, ev.NotificationID, ev.Event, outcome)
	h.recordSubscriptionCancellation(ctx, paystack.Provider, outcome)
	httpx.WriteJSON(w, http.StatusOK, notificationResponse{Provider: paystack.Provider, Status: outcome.Status, Detail: outcome.Detail})
}

// trackBilling records a server-side funnel event; failures never fail the
// request that earned them.
func (h *Handler) trackBilling(ctx context.Context, userID, name string, props map[string]any) {
	if h.analytics == nil {
		return
	}
	if err := h.analytics.Record(ctx, analytics.Event{Name: name, UserID: userID, Props: props}); err != nil {
		log.Printf("billing: analytics %s not recorded: %v", name, err)
	}
}
