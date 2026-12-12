package api

import (
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/Teamthy/i-confess/internal/billing"
	"github.com/Teamthy/i-confess/internal/httpx"
	"github.com/Teamthy/i-confess/internal/paystack"
	"github.com/Teamthy/i-confess/internal/store"
)

// Admin: subscribers.
//
// Reads (list, summary, one subscriber, webhook health) are open to support
// and super admins, since answering "why am I not premium?" is a support job.
// Writes (complimentary grant, revoke a grant) are super admin only and are
// audited. Neither write can touch a paid store/Paystack subscription: those
// are changed by the provider (refund, cancel) and arrive as notifications, so
// the console never contradicts what the listener was charged.

func queryInt(r *http.Request, key string, def int) int {
	if v, err := strconv.Atoi(r.URL.Query().Get(key)); err == nil {
		return v
	}
	return def
}

func (h *Handler) adminListSubscribers(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	rows, total, err := h.users.ListSubscribers(r.Context(), store.SubscriberFilter{
		Status:   strings.TrimSpace(q.Get("status")),
		Provider: strings.TrimSpace(q.Get("provider")),
		Query:    strings.TrimSpace(q.Get("q")),
		Entitled: q.Get("entitled") == "1" || q.Get("entitled") == "true",
		Limit:    queryInt(r, "limit", 50),
		Offset:   queryInt(r, "offset", 0),
	})
	if err != nil {
		log.Printf("admin: list subscribers: %v", err)
		httpx.WriteError(w, http.StatusInternalServerError, "could not list subscribers")
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"subscribers": rows, "total": total})
}

// revenueLine is an estimate of recurring revenue for one provider/plan/currency.
type revenueLine struct {
	Provider     string `json:"provider"`
	PlanID       string `json:"plan_id"`
	Subscribers  int    `json:"subscribers"`
	Currency     string `json:"currency"`
	MonthlyMinor int64  `json:"monthly_minor"`
}

func (h *Handler) adminSubscriptionSummary(w http.ResponseWriter, r *http.Request) {
	sum, err := h.users.SubscriptionSummary(r.Context())
	if err != nil {
		log.Printf("admin: subscription summary: %v", err)
		httpx.WriteError(w, http.StatusInternalServerError, "could not summarise subscriptions")
		return
	}
	// Monthly recurring revenue estimate. Only Paystack rows name the catalogue
	// plan and are billed in a known currency (NGN); store rows carry a store
	// product id and the store sets the local price, so they are counted but
	// not priced.
	plans := h.catalogue(r.Context())
	var mrr []revenueLine
	for _, pc := range sum.EntitledByPlan {
		if pc.Provider != paystack.Provider {
			continue
		}
		p, ok := findPlan(plans, pc.ProductID)
		if !ok {
			continue
		}
		amt, ok := p.AmountFor("NGN")
		if !ok {
			continue
		}
		monthly := amt.Minor
		switch p.Interval {
		case "year":
			monthly = amt.Minor / 12
		case "week":
			monthly = amt.Minor * 52 / 12
		case "lifetime":
			monthly = 0
		}
		mrr = append(mrr, revenueLine{Provider: pc.Provider, PlanID: p.ID, Subscribers: pc.Count, Currency: "NGN", MonthlyMinor: monthly * int64(pc.Count)})
	}
	if mrr == nil {
		mrr = []revenueLine{}
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{
		"summary":     sum,
		"mrr":         mrr,
		"generated":   time.Now().UTC().Format(time.RFC3339),
		"web_offers":  nonNilOffers(h.webCheckoutOffers(r.Context())),
		"store_setup": billingSetup(h),
	})
}

func nonNilOffers(o []paystack.CheckoutOffer) []paystack.CheckoutOffer {
	if o == nil {
		return []paystack.CheckoutOffer{}
	}
	return o
}

// billingSetup reports which payment rails this deployment can use, without
// exposing any secret.
func billingSetup(h *Handler) map[string]any {
	env := strings.ToLower(strings.TrimSpace(os.Getenv("ENV")))
	rail := map[string]any{"configured": false}
	if ps, err := h.paystackClient(); err == nil {
		mode := "live"
		if strings.HasPrefix(ps.SecretKey, "sk_test_") {
			mode = "test"
		}
		rail = map[string]any{
			"configured":         true,
			"mode":               mode,
			"webhook_secret_set": ps.WebhookSecret != "",
			"callback_url_set":   ps.CallbackURL != "",
		}
	}
	problems := paystack.ConfigProblems(env)
	if problems == nil {
		problems = []string{}
	}
	return map[string]any{
		"store_verifier": strings.TrimSpace(os.Getenv(billing.EnvBillingVerifier)),
		"paystack":       rail,
		"problems":       problems,
	}
}

func (h *Handler) adminGetSubscriber(w http.ResponseWriter, r *http.Request) {
	userID := r.PathValue("userID")
	user, err := h.users.ByID(r.Context(), userID)
	if errors.Is(err, store.ErrNotFound) {
		httpx.WriteError(w, http.StatusNotFound, "user not found")
		return
	}
	if err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "could not load user")
		return
	}
	rec, err := h.users.SubscriptionRecord(r.Context(), userID)
	if err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "could not load subscription")
		return
	}
	now := time.Now().UTC()
	out := map[string]any{
		"user":         map[string]any{"id": user.ID, "email": user.Email, "display_name": user.DisplayName, "status": user.Status, "created_at": user.CreatedAt},
		"subscription": nil,
		"entitled":     false,
		"status":       "none",
		"entitlements": entitlementView(h.entitlementsFor(r.Context(), userID)),
	}
	ledger := []store.LedgerEntry{}
	if rec != nil {
		out["subscription"] = rec
		out["entitled"] = rec.Entitled(now)
		out["status"] = rec.EffectiveStatus(now)
		out["has_subscription_code"] = rec.PurchaseToken != "" && rec.Provider == paystack.Provider
		if l, err := h.users.NotificationsForSubscription(r.Context(), rec.Provider, rec.OriginalTransactionID, rec.PurchaseToken, 100); err == nil {
			ledger = l
		}
	}
	checkouts, err := h.users.CheckoutsForUser(r.Context(), userID, 50)
	if err != nil {
		checkouts = []store.Checkout{}
	}
	out["notifications"] = ledger
	out["checkouts"] = checkouts
	httpx.WriteJSON(w, http.StatusOK, out)
}

func (h *Handler) adminSubscriptionWebhooks(w http.ResponseWriter, r *http.Request) {
	l, err := h.users.RecentLedger(r.Context(), queryInt(r, "limit", 50))
	if err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "could not load notifications")
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"notifications": l})
}

// paidAndLive reports whether the account has a provider-billed subscription
// that is entitled now.
func paidAndLive(provider string, entitled bool) bool {
	return entitled && provider != "" && provider != "admin"
}

func (h *Handler) adminGrantSubscription(w http.ResponseWriter, r *http.Request) {
	userID := r.PathValue("userID")
	var req struct {
		Days   int    `json:"days"` // 0 = no end date
		Reason string `json:"reason"`
	}
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	req.Reason = strings.TrimSpace(req.Reason)
	if req.Reason == "" {
		httpx.WriteError(w, http.StatusBadRequest, "a reason is required; it goes in the audit log")
		return
	}
	if req.Days < 0 || req.Days > 3660 {
		httpx.WriteError(w, http.StatusBadRequest, "days must be between 0 (no end) and 3660")
		return
	}
	if _, err := h.users.ByID(r.Context(), userID); err != nil {
		httpx.WriteError(w, http.StatusNotFound, "user not found")
		return
	}
	rec, err := h.users.SubscriptionRecord(r.Context(), userID)
	if err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "could not load subscription")
		return
	}
	if rec != nil && paidAndLive(rec.Provider, rec.Entitled(time.Now().UTC())) {
		h.recordAudit(r, "subscription_grant", "user", userID, "refused: paid "+rec.Provider+" subscription is live", "denied")
		httpx.WriteJSON(w, http.StatusConflict, map[string]any{
			"error": "this account already pays through " + rec.Provider + "; a grant would hide that subscription",
			"code":  "PAID_SUBSCRIPTION_LIVE",
		})
		return
	}
	var ends *time.Time
	if req.Days > 0 {
		t := time.Now().UTC().AddDate(0, 0, req.Days)
		ends = &t
	}
	if err := h.users.GrantSubscription(r.Context(), userID, ends); err != nil {
		log.Printf("admin: grant subscription %s: %v", userID, err)
		httpx.WriteError(w, http.StatusInternalServerError, "could not grant premium")
		return
	}
	detail := fmt.Sprintf("days=%d reason=%s", req.Days, req.Reason)
	h.recordAudit(r, "subscription_grant", "user", userID, detail, "ok")
	h.adminGetSubscriber(w, r)
}

func (h *Handler) adminRevokeSubscription(w http.ResponseWriter, r *http.Request) {
	userID := r.PathValue("userID")
	var req struct {
		Reason string `json:"reason"`
	}
	if err := httpx.DecodeJSON(r, &req); err != nil || strings.TrimSpace(req.Reason) == "" {
		httpx.WriteError(w, http.StatusBadRequest, "a reason is required; it goes in the audit log")
		return
	}
	rec, err := h.users.SubscriptionRecord(r.Context(), userID)
	if err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "could not load subscription")
		return
	}
	if rec == nil {
		httpx.WriteError(w, http.StatusNotFound, "this account has no subscription")
		return
	}
	if rec.Provider != "" && rec.Provider != "admin" {
		h.recordAudit(r, "subscription_revoke", "user", userID, "refused: "+rec.Provider+" subscription", "denied")
		httpx.WriteJSON(w, http.StatusConflict, map[string]any{
			"error": "this subscription is billed by " + rec.Provider + "; refund or cancel it there and the change arrives automatically",
			"code":  "PROVIDER_BILLED",
		})
		return
	}
	if _, err := h.users.RevokeGrant(r.Context(), userID); err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "could not revoke")
		return
	}
	h.recordAudit(r, "subscription_revoke", "user", userID, "reason="+strings.TrimSpace(req.Reason), "ok")
	h.adminGetSubscriber(w, r)
}

// adminArchivePlan hides a plan from the catalogue. Existing subscribers keep
// what they bought; the plan just cannot be bought any more.
func (h *Handler) adminArchivePlan(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimSpace(r.PathValue("id"))
	if h.plans == nil || id == "" {
		httpx.WriteError(w, http.StatusBadRequest, "plan id is required")
		return
	}
	found, err := h.plans.Archive(r.Context(), id)
	if err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "could not archive plan")
		return
	}
	if !found {
		httpx.WriteError(w, http.StatusNotFound, "plan not found (built-in default plans are replaced by saving a plan, not archived)")
		return
	}
	h.recordAudit(r, "plan_archived", "plan", id, "", "ok")
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"archived": id})
}
