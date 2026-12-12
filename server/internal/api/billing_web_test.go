package api

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Teamthy/i-confess/internal/auth"
	"github.com/Teamthy/i-confess/internal/billing"
	"github.com/Teamthy/i-confess/internal/paystack"
	"github.com/Teamthy/i-confess/internal/store"
)

// fakePaystack is a stand-in for api.paystack.co. It records initialised
// transactions and answers verify with whatever status the test sets.
type fakePaystack struct {
	mu       sync.Mutex
	srv      *httptest.Server
	txStatus map[string]string // reference -> status
	customer string
	planCode string
	currency string
	userMeta map[string]string // reference -> metadata user_id
}

func newFakePaystack(t *testing.T) *fakePaystack {
	f := &fakePaystack{txStatus: map[string]string{}, userMeta: map[string]string{}, customer: "CUS_test1", planCode: "PLN_monthly_ngn", currency: "NGN"}
	f.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer sk_test_abc" {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"status":false,"message":"Invalid key"}`))
			return
		}
		f.mu.Lock()
		defer f.mu.Unlock()
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/transaction/initialize":
			var body map[string]any
			_ = json.NewDecoder(r.Body).Decode(&body)
			ref, _ := body["reference"].(string)
			f.txStatus[ref] = "abandoned"
			if md, ok := body["metadata"].(map[string]any); ok {
				f.userMeta[ref], _ = md["user_id"].(string)
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"status": true, "message": "ok", "data": map[string]any{
				"authorization_url": "https://checkout.paystack.com/" + ref, "access_code": "ac_" + ref, "reference": ref}})
		case r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, "/transaction/verify/"):
			ref := strings.TrimPrefix(r.URL.Path, "/transaction/verify/")
			st, ok := f.txStatus[ref]
			if !ok {
				w.WriteHeader(http.StatusBadRequest)
				_, _ = w.Write([]byte(`{"status":false,"message":"Transaction reference not found"}`))
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"status": true, "message": "ok", "data": map[string]any{
				"id": 991, "reference": ref, "status": st, "amount": 150000, "currency": f.currency,
				"paid_at": time.Now().UTC().Format(time.RFC3339), "plan": f.planCode, "domain": "test",
				"customer": map[string]any{"customer_code": f.customer, "email": "x@test.com"},
				"metadata": map[string]any{"user_id": f.userMeta[ref]},
			}})
		case r.Method == http.MethodGet && strings.HasSuffix(r.URL.Path, "/manage/link"):
			_ = json.NewEncoder(w).Encode(map[string]any{"status": true, "message": "ok", "data": map[string]any{"link": "https://paystack.com/manage/xyz"}})
		default:
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(`{"status":false,"message":"not found"}`))
		}
	}))
	t.Cleanup(f.srv.Close)
	return f
}

func (f *fakePaystack) set(ref, status string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.txStatus[ref] = status
}

type billingHarness struct {
	*mfaHarness
	ps    *fakePaystack
	users *store.UserStore
}

func newBillingHarness(t *testing.T) *billingHarness {
	m := newMFAHarness(t)
	ps := newFakePaystack(t)
	m.h.SetPaystack(&paystack.Client{
		SecretKey: "sk_test_abc",
		BaseURL:   ps.srv.URL,
		Plans:     paystack.PlanCodes{"monthly": {"NGN": "PLN_monthly_ngn"}, "annual": {"NGN": "PLN_annual_ngn"}},
		HTTP:      ps.srv.Client(),
	})
	return &billingHarness{mfaHarness: m, ps: ps, users: store.NewUserStore(m.db)}
}

// listener creates an ordinary account and returns its token and id.
func (b *billingHarness) listener(t *testing.T, email string) (string, string) {
	t.Helper()
	hash, _ := auth.HashPassword("test-passphrase-2026")
	u, err := b.users.Create(context.Background(), email, hash, "Listener", "UTC")
	if err != nil {
		t.Fatal(err)
	}
	sid, err := b.users.CreateAuthSession(context.Background(), u.ID, "web", "test", "127.0.0.1", time.Hour, false)
	if err != nil {
		t.Fatal(err)
	}
	tok, err := auth.SignSessionToken(b.h.cfg.JWTSecret, "24h", u.ID, u.Email, "", sid)
	if err != nil {
		t.Fatal(err)
	}
	return tok, u.ID
}

func (b *billingHarness) webhook(t *testing.T, payload map[string]any) (int, map[string]any) {
	t.Helper()
	body, _ := json.Marshal(payload)
	req := httptest.NewRequest(http.MethodPost, "/v1/subscriptions/webhooks/paystack", bytes.NewReader(body))
	req.Header.Set("X-Paystack-Signature", paystack.SignLegacy("sk_test_abc", body))
	rec := httptest.NewRecorder()
	b.router.ServeHTTP(rec, req)
	var out map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	return rec.Code, out
}

func TestPaystackCheckoutConfirmGrantsPremium(t *testing.T) {
	b := newBillingHarness(t)
	tok, _ := b.listener(t, "payer@test.com")

	code, body := b.do(http.MethodPost, "/v1/subscriptions/checkout", tok, map[string]any{"plan_id": "monthly", "currency": "NGN"})
	if code != http.StatusOK {
		t.Fatalf("checkout = %d %v", code, body)
	}
	ref, _ := body["reference"].(string)
	if !strings.HasPrefix(body["authorization_url"].(string), "https://checkout.paystack.com/") || ref == "" {
		t.Fatalf("unexpected checkout body %v", body)
	}

	// Not paid yet: pending, not premium.
	code, body = b.do(http.MethodPost, "/v1/subscriptions/checkout/"+ref+"/confirm", tok, nil)
	if code != http.StatusOK || body["verified"] != false {
		t.Fatalf("unpaid confirm = %d %v", code, body)
	}
	_, ent := b.do(http.MethodGet, "/v1/entitlements", tok, nil)
	if ent["plan"] != "free" {
		t.Fatalf("plan before payment = %v", ent["plan"])
	}

	b.ps.set(ref, "success")
	code, body = b.do(http.MethodPost, "/v1/subscriptions/checkout/"+ref+"/confirm", tok, nil)
	if code != http.StatusOK || body["verified"] != true || body["first_time"] != true {
		t.Fatalf("paid confirm = %d %v", code, body)
	}
	_, ent = b.do(http.MethodGet, "/v1/entitlements", tok, nil)
	if ent["plan"] != "premium" {
		t.Fatalf("plan after payment = %v", ent["plan"])
	}
	// Idempotent.
	code, body = b.do(http.MethodPost, "/v1/subscriptions/checkout/"+ref+"/confirm", tok, nil)
	if code != http.StatusOK || body["first_time"] != false {
		t.Fatalf("second confirm = %d %v", code, body)
	}
	_, sub := b.do(http.MethodGet, "/v1/subscription", tok, nil)
	if sub["provider"] != "paystack" || sub["plan_id"] != "monthly" || sub["ends_at"] == "" {
		t.Fatalf("subscription = %v", sub)
	}
	// Already subscribed: a second checkout is refused.
	code, _ = b.do(http.MethodPost, "/v1/subscriptions/checkout", tok, map[string]any{"plan_id": "annual"})
	if code != http.StatusConflict {
		t.Fatalf("second checkout = %d, want 409", code)
	}
}

func TestPaystackConfirmRefusesAnotherAccountsReference(t *testing.T) {
	b := newBillingHarness(t)
	tokA, _ := b.listener(t, "a@test.com")
	tokB, _ := b.listener(t, "b@test.com")
	_, body := b.do(http.MethodPost, "/v1/subscriptions/checkout", tokA, map[string]any{"plan_id": "monthly"})
	ref := body["reference"].(string)
	b.ps.set(ref, "success")
	code, _ := b.do(http.MethodPost, "/v1/subscriptions/checkout/"+ref+"/confirm", tokB, nil)
	if code != http.StatusNotFound {
		t.Fatalf("other account's confirm = %d, want 404", code)
	}
	_, ent := b.do(http.MethodGet, "/v1/entitlements", tokB, nil)
	if ent["plan"] != "free" {
		t.Fatal("B became premium from A's payment")
	}
}

func TestPaystackCheckoutRejectsUnsellablePlans(t *testing.T) {
	b := newBillingHarness(t)
	tok, _ := b.listener(t, "c@test.com")
	if code, _ := b.do(http.MethodPost, "/v1/subscriptions/checkout", tok, map[string]any{"plan_id": "monthly", "currency": "USD"}); code != http.StatusBadRequest {
		t.Fatalf("USD (no Paystack plan) = %d, want 400", code)
	}
	if code, _ := b.do(http.MethodPost, "/v1/subscriptions/checkout", tok, map[string]any{"plan_id": "nope"}); code != http.StatusBadRequest {
		t.Fatalf("unknown plan = %d, want 400", code)
	}
	if code, _ := b.do(http.MethodPost, "/v1/subscriptions/checkout", "", map[string]any{"plan_id": "monthly"}); code != http.StatusUnauthorized {
		t.Fatalf("anonymous checkout = %d, want 401", code)
	}
}

func TestPaystackWebhookBindsCheckoutThenAppliesLifecycle(t *testing.T) {
	b := newBillingHarness(t)
	tok, uid := b.listener(t, "hook@test.com")
	_, body := b.do(http.MethodPost, "/v1/subscriptions/checkout", tok, map[string]any{"plan_id": "monthly"})
	ref := body["reference"].(string)

	paid := time.Now().UTC().Add(-time.Minute)
	charge := map[string]any{"event": "charge.success", "data": map[string]any{
		"id": 5001, "reference": ref, "status": "success", "amount": 150000, "currency": "NGN",
		"paid_at": paid.Format(time.RFC3339), "plan": map[string]any{"plan_code": "PLN_monthly_ngn"},
		"customer": map[string]any{"customer_code": "CUS_hook", "email": "hook@test.com"},
		"metadata": map[string]any{"user_id": uid}, "domain": "test",
	}}
	code, out := b.webhook(t, charge)
	if code != http.StatusOK || out["status"] != store.NotificationApplied {
		t.Fatalf("charge.success = %d %v", code, out)
	}
	_, ent := b.do(http.MethodGet, "/v1/entitlements", tok, nil)
	if ent["plan"] != "premium" {
		t.Fatalf("webhook did not grant premium: %v", ent)
	}
	// Replay is a duplicate.
	if _, out = b.webhook(t, charge); out["status"] != store.NotificationDuplicate {
		t.Fatalf("replay = %v", out)
	}

	next := time.Now().UTC().AddDate(0, 1, 0)
	_, out = b.webhook(t, map[string]any{"event": "subscription.create", "data": map[string]any{
		"subscription_code": "SUB_hook", "status": "active", "next_payment_date": next.Format(time.RFC3339),
		"createdAt": time.Now().UTC().Format(time.RFC3339), "plan": map[string]any{"plan_code": "PLN_monthly_ngn"},
		"customer": map[string]any{"customer_code": "CUS_hook"},
	}})
	if out["status"] != store.NotificationApplied {
		t.Fatalf("subscription.create = %v", out)
	}
	code, man := b.do(http.MethodGet, "/v1/subscription/manage", tok, nil)
	if code != http.StatusOK || man["url"] != "https://paystack.com/manage/xyz" {
		t.Fatalf("manage = %d %v", code, man)
	}

	// Cancelled: still premium until the period ends.
	_, out = b.webhook(t, map[string]any{"event": "subscription.not_renew", "data": map[string]any{
		"subscription_code": "SUB_hook", "status": "non-renewing", "next_payment_date": next.Format(time.RFC3339),
		"updatedAt": time.Now().UTC().Add(time.Second).Format(time.RFC3339),
		"customer":  map[string]any{"customer_code": "CUS_hook"},
	}})
	if out["status"] != store.NotificationApplied {
		t.Fatalf("not_renew = %v", out)
	}
	_, ent = b.do(http.MethodGet, "/v1/entitlements", tok, nil)
	if ent["plan"] != "premium" {
		t.Fatal("cancellation revoked the paid period")
	}

	// A refund of an older payment does not revoke the current one.
	_, out = b.webhook(t, map[string]any{"event": "refund.processed", "data": map[string]any{
		"id": 77, "transaction_reference": "old_ref", "status": "processed", "currency": "NGN",
		"customer": map[string]any{"customer_code": "CUS_hook"}, "updated_at": time.Now().UTC().Add(2 * time.Second).Format(time.RFC3339),
	}})
	if out["status"] != store.NotificationIgnored {
		t.Fatalf("old refund = %v", out)
	}
	// A refund of the current payment does.
	_, out = b.webhook(t, map[string]any{"event": "refund.processed", "data": map[string]any{
		"id": 78, "transaction_reference": ref, "status": "processed", "currency": "NGN",
		"customer": map[string]any{"customer_code": "CUS_hook"}, "updated_at": time.Now().UTC().Add(3 * time.Second).Format(time.RFC3339),
	}})
	if out["status"] != store.NotificationApplied {
		t.Fatalf("current refund = %v", out)
	}
	_, ent = b.do(http.MethodGet, "/v1/entitlements", tok, nil)
	if ent["plan"] != "free" {
		t.Fatalf("refund did not revoke: %v", ent)
	}
}

func TestPaystackWebhookRejectsBadSignature(t *testing.T) {
	b := newBillingHarness(t)
	req := httptest.NewRequest(http.MethodPost, "/subscriptions/webhooks/paystack", strings.NewReader(`{"event":"charge.success","data":{}}`))
	req.Header.Set("X-Paystack-Signature", "deadbeef")
	rec := httptest.NewRecorder()
	b.router.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("bad signature = %d, want 401", rec.Code)
	}
}

func TestPlansAdvertiseWebCheckout(t *testing.T) {
	b := newBillingHarness(t)
	code, body := b.do(http.MethodGet, "/v1/subscriptions/plans", "", nil)
	if code != http.StatusOK {
		t.Fatalf("plans = %d", code)
	}
	offers, _ := body["web_checkout"].([]any)
	if len(offers) != 2 {
		t.Fatalf("web_checkout = %v, want monthly+annual NGN", body["web_checkout"])
	}
}

func TestAdminSubscribersConsole(t *testing.T) {
	b := newBillingHarness(t)
	adminTok, _ := b.issueAdminSession(t, "super_admin", true)
	tok, uid := b.listener(t, "comp@test.com")

	// Grant needs a reason.
	if code, _ := b.do(http.MethodPost, "/v1/admin/subscriptions/"+uid+"/grant", adminTok, map[string]any{"days": 30}); code != http.StatusBadRequest {
		t.Fatalf("grant without reason = %d", code)
	}
	code, body := b.do(http.MethodPost, "/v1/admin/subscriptions/"+uid+"/grant", adminTok, map[string]any{"days": 30, "reason": "pastor partner"})
	if code != http.StatusOK || body["entitled"] != true {
		t.Fatalf("grant = %d %v", code, body)
	}
	_, ent := b.do(http.MethodGet, "/v1/entitlements", tok, nil)
	if ent["plan"] != "premium" {
		t.Fatal("grant did not entitle")
	}

	code, list := b.do(http.MethodGet, "/v1/admin/subscriptions?provider=admin&entitled=1", adminTok, nil)
	if code != http.StatusOK || list["total"].(float64) != 1 {
		t.Fatalf("list = %d %v", code, list)
	}
	code, sum := b.do(http.MethodGet, "/v1/admin/subscriptions/summary", adminTok, nil)
	if code != http.StatusOK {
		t.Fatalf("summary = %d %v", code, sum)
	}
	if s := sum["summary"].(map[string]any); s["entitled"].(float64) != 1 {
		t.Fatalf("summary entitled = %v", s["entitled"])
	}

	code, body = b.do(http.MethodPost, "/v1/admin/subscriptions/"+uid+"/revoke", adminTok, map[string]any{"reason": "ended"})
	if code != http.StatusOK || body["entitled"] != false {
		t.Fatalf("revoke = %d %v", code, body)
	}

	// A paid subscription cannot be overwritten by a grant or revoked here.
	payTok, payID := b.listener(t, "paid@test.com")
	_, co := b.do(http.MethodPost, "/v1/subscriptions/checkout", payTok, map[string]any{"plan_id": "monthly"})
	ref := co["reference"].(string)
	b.ps.mu.Lock()
	b.ps.customer = "CUS_paid"
	b.ps.mu.Unlock()
	b.ps.set(ref, "success")
	if code, body := b.do(http.MethodPost, "/v1/subscriptions/checkout/"+ref+"/confirm", payTok, nil); code != http.StatusOK {
		t.Fatalf("confirm = %d %v", code, body)
	}
	if code, _ := b.do(http.MethodPost, "/v1/admin/subscriptions/"+payID+"/grant", adminTok, map[string]any{"reason": "x"}); code != http.StatusConflict {
		t.Fatalf("grant over paid = %d, want 409", code)
	}
	if code, _ := b.do(http.MethodPost, "/v1/admin/subscriptions/"+payID+"/revoke", adminTok, map[string]any{"reason": "x"}); code != http.StatusConflict {
		t.Fatalf("revoke paid = %d, want 409", code)
	}
	code, detail := b.do(http.MethodGet, "/v1/admin/subscriptions/"+payID, adminTok, nil)
	if code != http.StatusOK || len(detail["checkouts"].([]any)) != 1 {
		t.Fatalf("detail = %d %v", code, detail)
	}

	// A listener cannot read the console.
	if code, _ := b.do(http.MethodGet, "/v1/admin/subscriptions", tok, nil); code != http.StatusForbidden && code != http.StatusUnauthorized {
		t.Fatalf("listener read admin list = %d", code)
	}
}

func TestAdminPlanEditorValidatesAndArchives(t *testing.T) {
	b := newBillingHarness(t)
	adminTok, _ := b.issueAdminSession(t, "super_admin", true)
	prices := map[string]any{}
	for _, c := range billing.Currencies {
		prices[c] = map[string]any{"minor": 250000}
	}
	plan := map[string]any{"id": "quarterly", "name": "Premium Quarterly", "interval": "month", "trial_days": 7, "prices": prices, "features": []string{"premium_voices"}}
	code, body := b.do(http.MethodPut, "/v1/admin/plans", adminTok, plan)
	if code != http.StatusOK {
		t.Fatalf("save plan = %d %v", code, body)
	}
	p := body["plan"].(map[string]any)
	if got := p["prices"].(map[string]any)["NGN"].(map[string]any)["display"]; got != "₦2,500" {
		t.Fatalf("display = %v", got)
	}
	plan["interval"] = "fortnight"
	if code, _ := b.do(http.MethodPut, "/v1/admin/plans", adminTok, plan); code != http.StatusBadRequest {
		t.Fatalf("bad interval = %d", code)
	}
	if code, _ := b.do(http.MethodDelete, "/v1/admin/plans/quarterly", adminTok, nil); code != http.StatusOK {
		t.Fatalf("archive = %d", code)
	}
}
