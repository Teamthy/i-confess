package paystack

import (
	"errors"
	"net/http"
	"testing"
	"time"

	"github.com/Teamthy/i-confess/internal/models"
)

func testPaystack() *Client {
	return &Client{
		SecretKey: "sk_test_abc",
		Plans:     PlanCodes{"monthly": {"NGN": "PLN_m"}, "annual": {"NGN": "PLN_a"}},
	}
}

func monthly(string) string { return "month" }

func TestPaystackLegacySignature(t *testing.T) {
	p := testPaystack()
	body := []byte(`{"event":"charge.success"}`)
	h := http.Header{}
	h.Set("X-Paystack-Signature", SignLegacy("sk_test_abc", body))
	if err := p.VerifySignature(h, body, time.Now()); err != nil {
		t.Fatalf("valid legacy signature refused: %v", err)
	}
	if err := p.VerifySignature(h, []byte(`{"event":"tampered"}`), time.Now()); !errors.Is(err, ErrSignature) {
		t.Fatalf("tampered body accepted: %v", err)
	}
}

func TestPaystackTimestampedSignature(t *testing.T) {
	p := testPaystack()
	p.WebhookSecret = "whsec_test"
	body := []byte(`{"event":"charge.success"}`)
	now := time.Now()
	h := http.Header{}
	h.Set("Paystack-Signature", SignTimestamped("whsec_test", "key1", body, now))
	if err := p.VerifySignature(h, body, now); err != nil {
		t.Fatalf("valid signature refused: %v", err)
	}
	if err := p.VerifySignature(h, body, now.Add(10*time.Minute)); !errors.Is(err, ErrSignature) {
		t.Fatalf("stale signature accepted: %v", err)
	}
	// With a webhook secret configured, the replayable legacy header alone is
	// no longer enough.
	legacy := http.Header{}
	legacy.Set("X-Paystack-Signature", SignLegacy("sk_test_abc", body))
	if err := p.VerifySignature(legacy, body, now); !errors.Is(err, ErrSignature) {
		t.Fatalf("legacy header accepted while webhook secret is set: %v", err)
	}
}

func TestPaystackPlansFromEnv(t *testing.T) {
	got := plansFromEnv([]string{
		"PAYSTACK_PLAN_MONTHLY_NGN=PLN_m",
		"PAYSTACK_PLAN_ANNUAL_NGN=PLN_a",
		"PAYSTACK_PLAN_FAMILY_ANNUAL_USD=PLN_f",
		"PAYSTACK_PLAN_BROKEN=",
		"PAYSTACK_SECRET_KEY=sk",
	})
	if c, _ := got.Code("monthly", "ngn"); c != "PLN_m" {
		t.Fatalf("monthly NGN = %q", c)
	}
	if c, _ := got.Code("family_annual", "USD"); c != "PLN_f" {
		t.Fatalf("multi-word plan = %q", c)
	}
	if plan, cur, ok := got.Lookup("PLN_a"); !ok || plan != "annual" || cur != "NGN" {
		t.Fatalf("lookup = %v %v %v", plan, cur, ok)
	}
	if len(got.Offers()) != 3 {
		t.Fatalf("offers = %v", got.Offers())
	}
}

func TestPaystackParseEventLifecycle(t *testing.T) {
	p := testPaystack()
	received := time.Date(2026, 12, 12, 9, 0, 0, 0, time.UTC)

	charge := []byte(`{"event":"charge.success","data":{"id":42,"reference":"ic_1","status":"success","amount":150000,
		"currency":"NGN","paid_at":"2026-12-12T08:00:00.000Z","plan":{"plan_code":"PLN_m"},
		"customer":{"customer_code":"CUS_1"},"metadata":{"user_id":"u1"}}}`)
	ev, err := p.ParseEvent(charge, monthly, received)
	if err != nil {
		t.Fatal(err)
	}
	if !ev.Applies || ev.State != models.SubscriptionActive || ev.PlanID != "monthly" || ev.UserID != "u1" || ev.CustomerCode != "CUS_1" {
		t.Fatalf("charge = %+v", ev)
	}
	if want := time.Date(2027, 1, 14, 8, 0, 0, 0, time.UTC); !ev.ExpiresAt.Equal(want) {
		t.Fatalf("expires = %v, want %v (one month + renewal slack)", ev.ExpiresAt, want)
	}
	if ev.NotificationID != "charge.success:42" {
		t.Fatalf("id = %q", ev.NotificationID)
	}

	oneOff := []byte(`{"event":"charge.success","data":{"id":43,"reference":"x","status":"success","customer":{"customer_code":"CUS_1"}}}`)
	if ev, _ := p.ParseEvent(oneOff, monthly, received); ev.Applies {
		t.Fatal("a charge with no plan must not change entitlement")
	}

	notRenew := []byte(`{"event":"subscription.not_renew","data":{"subscription_code":"SUB_1","status":"non-renewing",
		"next_payment_date":"2027-01-12T08:00:00.000Z","customer":{"customer_code":"CUS_1"}}}`)
	ev, _ = p.ParseEvent(notRenew, monthly, received)
	if !ev.Applies || ev.State != models.SubscriptionCancelled || ev.AutoRenew == nil || *ev.AutoRenew {
		t.Fatalf("not_renew = %+v", ev)
	}

	failed := []byte(`{"event":"invoice.payment_failed","data":{"invoice_code":"INV_1","subscription":{"subscription_code":"SUB_1"},
		"customer":{"customer_code":"CUS_1"},"created_at":"2027-01-12T08:00:00.000Z"}}`)
	ev, _ = p.ParseEvent(failed, monthly, received)
	if !ev.Applies || ev.State != models.SubscriptionGrace || ev.ExpiresAt.Sub(ev.EventTime) != paystackFailedPaymentGrace {
		t.Fatalf("payment_failed = %+v", ev)
	}

	disable := []byte(`{"event":"subscription.disable","data":{"subscription_code":"SUB_1","status":"complete","customer":{"customer_code":"CUS_1"}}}`)
	ev, _ = p.ParseEvent(disable, monthly, received)
	if !ev.Applies || ev.State != models.SubscriptionExpired {
		t.Fatalf("disable = %+v", ev)
	}

	other := []byte(`{"event":"transfer.success","data":{"id":1}}`)
	ev, _ = p.ParseEvent(other, monthly, received)
	if ev.Applies || ev.NotificationID == "" {
		t.Fatalf("unrelated event = %+v", ev)
	}
}

func TestPaystackConfigProblems(t *testing.T) {
	t.Setenv(EnvSecretKey, "sk_test_x")
	if got := ConfigProblems("production"); len(got) != 1 {
		t.Fatalf("test key in production = %v", got)
	}
	t.Setenv(EnvSecretKey, "sk_live_x")
	if got := ConfigProblems("staging"); len(got) != 1 {
		t.Fatalf("live key in staging = %v", got)
	}
	if got := ConfigProblems("production"); len(got) != 0 {
		t.Fatalf("live key in production = %v", got)
	}
}
