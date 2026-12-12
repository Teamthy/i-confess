package api

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/Teamthy/i-confess/internal/consistency"
	"github.com/Teamthy/i-confess/internal/entitlements"
	"github.com/Teamthy/i-confess/internal/httpx"
	"github.com/Teamthy/i-confess/internal/models"
	"github.com/Teamthy/i-confess/internal/store"
)

// Consistency engine: daily practice, streaks, ranks, rewards, leaderboards.
//
// Only the server credits practice. Two paths feed it, both already guarded
// against forged playback: a session completion (the state machine refuses to
// complete a session that never played) and a direct confession listen
// recorded through /me/history (the confession must exist; the duration is
// capped per listen and per day). A client never sends a streak, a day or a
// rank. See internal/consistency for the rules.

// consistencyNow is swappable in tests.
var consistencyNow = func() time.Time { return time.Now().UTC() }

// creditConsistency applies one verified listen. Best effort: practice
// bookkeeping must never fail the playback the listener actually did.
func (h *Handler) creditConsistency(ctx context.Context, userID string, seconds int, categoryIDs []string) *store.CreditResult {
	if h.consist == nil || userID == "" || seconds <= 0 {
		return nil
	}
	tz := "UTC"
	if u, err := h.users.ByID(ctx, userID); err == nil && u != nil && u.Timezone != "" {
		tz = u.Timezone
	}
	plan, _ := h.users.Subscription(ctx, userID)
	res, err := h.consist.Credit(ctx, store.CreditInput{
		UserID: userID, At: consistencyNow(), Seconds: seconds, CategoryIDs: categoryIDs,
		Premium: plan == entitlements.PlanPremium, Timezone: tz,
	})
	if err != nil {
		log.Printf("consistency: credit %s: %v", userID, err)
		return nil
	}
	h.settlePremiumDays(ctx, userID)
	return res
}

// premiumDayPoints is what one day of Premium is worth in points when the
// listener already pays and the days cannot be applied.
const premiumDayPoints = 5

// settlePremiumDays applies pending "premium days" rewards to the
// subscription. Rules, in line with the admin grant in PR 132:
//   - an account that pays through a store or Paystack, or is on its trial,
//     is never touched: the days become points instead;
//   - an existing complimentary grant with an end date is extended;
//   - a grant without an end date already covers it (skipped, no points);
//   - otherwise a complimentary grant starts now.
func (h *Handler) settlePremiumDays(ctx context.Context, userID string) {
	pending, err := h.consist.PendingPremiumDays(ctx, userID)
	if err != nil || len(pending) == 0 {
		return
	}
	for _, rw := range pending {
		nowT := time.Now().UTC()
		rec, err := h.users.SubscriptionRecord(ctx, userID)
		if err != nil {
			log.Printf("consistency: premium days for %s: %v", userID, err)
			return
		}
		entitled := rec != nil && rec.Plan == entitlements.PlanPremium && rec.Entitled(nowT)
		switch {
		case entitled && (paidAndLive(rec.Provider, true) || rec.Status == models.SubscriptionTrial):
			_ = h.consist.SettleReward(ctx, rw.ID, store.RewardSkipped,
				fmt.Sprintf("already subscribed; %d points instead", rw.Amount*premiumDayPoints), rw.Amount*premiumDayPoints)
		case entitled && strings.TrimSpace(rec.EndsAt) == "":
			_ = h.consist.SettleReward(ctx, rw.ID, store.RewardSkipped, "complimentary premium without an end date already active", 0)
		default:
			start := nowT
			if entitled {
				if t, ok := rec.ExpiresAt(); ok && t.After(nowT) {
					start = t
				}
			}
			ends := start.AddDate(0, 0, rw.Amount)
			if err := h.users.GrantSubscription(ctx, userID, &ends); err != nil {
				log.Printf("consistency: grant premium days to %s: %v", userID, err)
				return
			}
			_ = h.consist.SettleReward(ctx, rw.ID, store.RewardGranted, "premium until "+ends.Format("2006-01-02"), 0)
			if err := h.audio.RecordAudit(ctx, "consistency-engine", "consistency_premium_days", "user", userID,
				fmt.Sprintf("days=%d rank=%d ends=%s", rw.Amount, rw.TierRank, ends.Format(time.RFC3339)), "ok"); err != nil {
				log.Printf("audit: consistency premium days: %v", err)
			}
		}
	}
}

// applyConsistencyPerks layers rank perks over plan entitlements.
func (h *Handler) applyConsistencyPerks(ctx context.Context, userID string, ent entitlements.Entitlements) entitlements.Entitlements {
	if h.consist == nil || userID == "" || ent.CanAccessPremiumVoices {
		return ent
	}
	perks, err := h.consist.ActivePerks(ctx, userID)
	if err != nil {
		return ent
	}
	if perks[consistency.PerkPremiumVoices] {
		ent.CanAccessPremiumVoices = true
	}
	return ent
}

// ---------- Listener endpoints ----------

type ladderRung struct {
	consistency.Tier
	Reached bool `json:"reached"`
}

func ladderView(tiers []consistency.Tier, rank int) []ladderRung {
	out := make([]ladderRung, len(tiers))
	for i, t := range tiers {
		out[i] = ladderRung{Tier: t, Reached: t.Rank <= rank}
	}
	return out
}

func rulesView(r consistency.Rules) map[string]any {
	return map[string]any{
		"min_seconds_per_day":     r.MinSecondsPerDay,
		"grace_hours":             r.GraceHours,
		"freezes_per_month":       r.FreezesPerMonth,
		"premium_extra_freezes":   r.PremiumExtraFreezes,
		"max_consecutive_freezes": r.MaxConsecutiveFreezes,
		"points_per_day":          r.PointsPerDay,
		"streak_bonus_every":      r.StreakBonusEvery,
		"streak_bonus_points":     r.StreakBonusPoints,
		"leaderboards_enabled":    r.LeaderboardsEnabled,
		"category_boards_enabled": r.CategoryBoardsEnabled,
		"leaderboard_min_days":    r.LeaderboardMinDays,
	}
}

// getLadder is the public ladder: every rank, its threshold and rewards.
func (h *Handler) getLadder(w http.ResponseWriter, r *http.Request) {
	rules, tiers, err := h.consist.Config(r.Context())
	if err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "could not load the ladder")
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"tiers": tiers, "rules": rulesView(rules), "perks": consistency.PerkCatalog})
}

// getMyConsistency is the listener's own dashboard.
func (h *Handler) getMyConsistency(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	uid := h.userID(r)
	rules, tiers, err := h.consist.Config(ctx)
	if err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "could not load consistency settings")
		return
	}
	p, err := h.consist.Profile(ctx, uid)
	if err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "could not load your consistency")
		return
	}
	// Settle anything left pending (for example a grant that failed earlier).
	h.settlePremiumDays(ctx, uid)

	tz := p.Timezone
	if p.UpdatedAt == "" { // no profile yet: use the account's zone
		if u, err := h.users.ByID(ctx, uid); err == nil && u != nil {
			tz = u.Timezone
		}
	}
	loc := consistency.LoadLocation(tz)
	nowT := consistencyNow()
	today := consistency.DayKey(nowT, loc, rules.GraceHours)
	plan, _ := h.users.Subscription(ctx, uid)
	premium := plan == entitlements.PlanPremium
	standing := p.Standing(today, rules, premium)

	from := consistency.AddDays(today, -34)
	days, err := h.consist.Days(ctx, uid, from, today)
	if err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "could not load your calendar")
		return
	}
	todaySeconds, todayStatus := 0, ""
	for _, d := range days {
		if d.Day == today {
			todaySeconds, todayStatus = d.Seconds, d.Status
		}
	}
	rewards, err := h.consist.Rewards(ctx, uid)
	if err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "could not load your rewards")
		return
	}
	perks, _ := h.consist.ActivePerks(ctx, uid)
	perkKeys := []string{}
	for k := range perks {
		perkKeys = append(perkKeys, k)
	}

	// Rank shown is what the ladder says now (admins may have moved
	// thresholds); rewards are granted on the next counted day.
	rank := max(p.TierRank, consistency.RankFor(tiers, p.LongestStreak, p.TotalDays))
	if rank > len(tiers) {
		rank = len(tiers)
	}
	var current any
	if rank > 0 {
		current = tiers[rank-1]
	}
	freezes := p.FreezesAvailable
	if len(today) >= 7 && p.FreezeMonth != today[:7] {
		freezes = rules.MonthlyFreezes(premium)
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{
		"today": map[string]any{
			"day": today, "seconds": todaySeconds, "needed_seconds": rules.MinSecondsPerDay,
			"qualified": todayStatus == "qualified",
		},
		"streak":         standing,
		"longest_streak": p.LongestStreak,
		"total_days":     p.TotalDays,
		"rank":           current,
		"progress":       consistency.ProgressFor(tiers, rank, standing.Streak, p.TotalDays),
		"ladder":         ladderView(tiers, rank),
		"points":         map[string]int{"balance": p.PointsBalance, "earned": p.PointsEarned},
		"freezes": map[string]any{
			"available": freezes, "bonus": p.BonusFreezes, "monthly": rules.MonthlyFreezes(premium),
			"max_consecutive": rules.MaxConsecutiveFreezes, "premium_extra": rules.PremiumExtraFreezes,
		},
		"calendar": days,
		"rewards":  rewards,
		"perks":    perkKeys,
		"premium":  premium,
		"leaderboard": map[string]any{
			"opt_in": p.LeaderboardOptIn, "alias": p.Alias, "category_boards": p.CategoryBoards,
			"hidden": p.Hidden || p.Flagged,
		},
		"rules":    rulesView(rules),
		"timezone": tz,
	})
}

// putMyLeaderboard sets the listener's opt-in and alias.
func (h *Handler) putMyLeaderboard(w http.ResponseWriter, r *http.Request) {
	var req struct {
		OptIn          bool   `json:"opt_in"`
		Alias          string `json:"alias"`
		CategoryBoards bool   `json:"category_boards"`
	}
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	alias := ""
	if strings.TrimSpace(req.Alias) != "" || req.OptIn {
		a, err := consistency.ValidAlias(req.Alias)
		if err != nil {
			httpx.WriteJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error(), "code": "INVALID_ALIAS"})
			return
		}
		alias = a
	}
	p, err := h.consist.SetLeaderboard(r.Context(), h.userID(r), req.OptIn, req.CategoryBoards, alias)
	if errors.Is(err, store.ErrAliasTaken) {
		httpx.WriteJSON(w, http.StatusConflict, map[string]any{"error": "someone already uses that alias", "code": "ALIAS_TAKEN"})
		return
	}
	if err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "could not save your leaderboard settings")
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{
		"opt_in": p.LeaderboardOptIn, "alias": p.Alias, "category_boards": p.CategoryBoards,
	})
}

// getLeaderboard returns a board. Entries carry an alias, a rank and a number;
// never a user id, email, real name or anything listened to.
func (h *Handler) getLeaderboard(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	rules, tiers, err := h.consist.Config(ctx)
	if err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "could not load leaderboards")
		return
	}
	if !rules.LeaderboardsEnabled {
		httpx.WriteJSON(w, http.StatusOK, map[string]any{"enabled": false, "entries": []any{}})
		return
	}
	q := r.URL.Query()
	metric := q.Get("metric")
	switch metric {
	case store.MetricStreak, store.MetricDays, store.MetricPoints:
	case "":
		metric = store.MetricStreak
	default:
		httpx.WriteError(w, http.StatusBadRequest, "metric must be streak, days or points")
		return
	}
	var category *models.Category
	if c := strings.TrimSpace(q.Get("category")); c != "" {
		if !rules.CategoryBoardsEnabled {
			httpx.WriteError(w, http.StatusNotFound, "category leaderboards are off")
			return
		}
		cats, err := h.cont.ListCategories(ctx, false)
		if err != nil {
			httpx.WriteError(w, http.StatusInternalServerError, "could not load categories")
			return
		}
		for i := range cats {
			if cats[i].ID == c || cats[i].Slug == c {
				category = &cats[i]
				break
			}
		}
		if category == nil {
			httpx.WriteError(w, http.StatusNotFound, "category not found")
			return
		}
		for _, ex := range rules.ExcludedCategories {
			if ex == category.ID || ex == category.Slug {
				httpx.WriteError(w, http.StatusNotFound, "this category has no leaderboard")
				return
			}
		}
		metric = store.MetricDays
	}
	bq := store.BoardQuery{Metric: metric, Limit: queryInt(r, "limit", 50), Now: consistencyNow()}
	if category != nil {
		bq.CategoryID = category.ID
	}
	entries, me, err := h.consist.Leaderboard(ctx, bq, h.userID(r))
	if err != nil {
		log.Printf("consistency: leaderboard: %v", err)
		httpx.WriteError(w, http.StatusInternalServerError, "could not load the leaderboard")
		return
	}
	names := map[int]string{}
	for _, t := range tiers {
		names[t.Rank] = t.Name
	}
	type row struct {
		store.BoardEntry
		TierName string `json:"tier_name,omitempty"`
	}
	rows := make([]row, len(entries))
	for i, e := range entries {
		rows[i] = row{BoardEntry: e, TierName: names[e.TierRank]}
	}
	out := map[string]any{"enabled": true, "metric": metric, "entries": rows, "me": me, "window_days": 30}
	if category != nil {
		out["category"] = map[string]string{"id": category.ID, "slug": category.Slug, "name": category.Name}
	}
	httpx.WriteJSON(w, http.StatusOK, out)
}

// ---------- Admin endpoints ----------

func (h *Handler) adminGetConsistency(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	rules, tiers, err := h.consist.Config(ctx)
	if err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "could not load consistency settings")
		return
	}
	sum, err := h.consist.Summary(ctx, consistencyNow())
	if err != nil {
		log.Printf("admin: consistency summary: %v", err)
		httpx.WriteError(w, http.StatusInternalServerError, "could not summarise consistency")
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{
		"rules": rules, "tiers": tiers, "summary": sum,
		"perk_catalog": consistency.PerkCatalog, "default_rules": consistency.DefaultRules(),
		"default_tiers": consistency.DefaultTiers(),
	})
}

func (h *Handler) adminPutConsistencyRules(w http.ResponseWriter, r *http.Request) {
	rules := consistency.DefaultRules()
	if err := httpx.DecodeJSON(r, &rules); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if err := h.consist.SaveRules(r.Context(), rules, actorID(r)); err != nil {
		h.recordAudit(r, "consistency_rules_update", "consistency", "rules", "refused: "+err.Error(), "denied")
		httpx.WriteJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error(), "code": "INVALID_RULES"})
		return
	}
	h.recordAudit(r, "consistency_rules_update", "consistency", "rules",
		fmt.Sprintf("min=%ds grace=%dh freezes=%d/%d points=%d boards=%v", rules.MinSecondsPerDay, rules.GraceHours,
			rules.FreezesPerMonth, rules.MaxConsecutiveFreezes, rules.PointsPerDay, rules.LeaderboardsEnabled), "ok")
	h.adminGetConsistency(w, r)
}

func (h *Handler) adminPutConsistencyTiers(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Tiers []consistency.Tier `json:"tiers"`
	}
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if err := h.consist.SaveTiers(r.Context(), req.Tiers); err != nil {
		h.recordAudit(r, "consistency_tiers_update", "consistency", "tiers", "refused: "+err.Error(), "denied")
		httpx.WriteJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error(), "code": "INVALID_TIERS"})
		return
	}
	names := make([]string, len(req.Tiers))
	for i, t := range req.Tiers {
		names[i] = fmt.Sprintf("%s@%d", t.Slug, t.MinStreakDays)
	}
	h.recordAudit(r, "consistency_tiers_update", "consistency", "tiers", strings.Join(names, ","), "ok")
	h.adminGetConsistency(w, r)
}

func (h *Handler) adminListConsistencyProfiles(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	rows, err := h.consist.AdminProfiles(r.Context(), q.Get("filter"), q.Get("q"), queryInt(r, "limit", 50))
	if err != nil {
		log.Printf("admin: consistency profiles: %v", err)
		httpx.WriteError(w, http.StatusInternalServerError, "could not list profiles")
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"profiles": rows})
}

func (h *Handler) adminModerateConsistency(w http.ResponseWriter, r *http.Request) {
	userID := r.PathValue("userID")
	var req struct {
		Hidden      *bool  `json:"hidden"`
		ClearFlag   bool   `json:"clear_flag"`
		ResetStreak bool   `json:"reset_streak"`
		Reason      string `json:"reason"`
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
	ctx := r.Context()
	found := false
	if req.Hidden != nil || req.ClearFlag {
		ok, err := h.consist.SetModeration(ctx, userID, req.Hidden, req.ClearFlag)
		if err != nil {
			httpx.WriteError(w, http.StatusInternalServerError, "could not update the profile")
			return
		}
		found = found || ok
	}
	if req.ResetStreak {
		ok, err := h.consist.ResetStreak(ctx, userID)
		if err != nil {
			httpx.WriteError(w, http.StatusInternalServerError, "could not reset the streak")
			return
		}
		found = found || ok
	}
	if !found {
		httpx.WriteError(w, http.StatusNotFound, "no consistency profile for that user")
		return
	}
	hidden := "unchanged"
	if req.Hidden != nil {
		hidden = fmt.Sprint(*req.Hidden)
	}
	h.recordAudit(r, "consistency_moderate", "user", userID,
		fmt.Sprintf("hidden=%s clear_flag=%v reset_streak=%v reason=%s", hidden, req.ClearFlag, req.ResetStreak, req.Reason), "ok")
	p, _ := h.consist.Profile(ctx, userID)
	httpx.WriteJSON(w, http.StatusOK, p)
}

func (h *Handler) adminListConsistencyGifts(w http.ResponseWriter, r *http.Request) {
	status := r.URL.Query().Get("status")
	switch status {
	case "", store.RewardPending, store.RewardFulfilled:
	default:
		httpx.WriteError(w, http.StatusBadRequest, "status must be pending or fulfilled")
		return
	}
	rows, err := h.consist.Gifts(r.Context(), status, queryInt(r, "limit", 100))
	if err != nil {
		log.Printf("admin: consistency gifts: %v", err)
		httpx.WriteError(w, http.StatusInternalServerError, "could not list gifts")
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"gifts": rows})
}

func (h *Handler) adminFulfilConsistencyGift(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var req struct {
		Note string `json:"note"`
	}
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	note := strings.TrimSpace(req.Note)
	if len(note) > 300 {
		httpx.WriteError(w, http.StatusBadRequest, "note must be at most 300 characters")
		return
	}
	ok, err := h.consist.FulfilGift(r.Context(), id, adminActorLabel(r), note)
	if err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "could not update the gift")
		return
	}
	if !ok {
		httpx.WriteError(w, http.StatusNotFound, "no pending gift with that id")
		return
	}
	h.recordAudit(r, "consistency_gift_fulfilled", "consistency_reward", id, note, "ok")
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"id": id, "status": store.RewardFulfilled})
}

// consistencySummary is the small block a completion response carries, so the
// player can celebrate a counted day or a new rank without another request.
func consistencySummary(res *store.CreditResult) map[string]any {
	if res == nil {
		return nil
	}
	ranks := make([]map[string]any, 0, len(res.NewRanks))
	for _, t := range res.NewRanks {
		ranks = append(ranks, map[string]any{"rank": t.Rank, "name": t.Name, "slug": t.Slug})
	}
	return map[string]any{
		"day": res.Day, "qualified": res.Qualified, "new_day": res.NewDay,
		"streak": res.Profile.CurrentStreak, "longest_streak": res.Profile.LongestStreak,
		"points_balance": res.Profile.PointsBalance, "new_ranks": ranks,
		"frozen_days": len(res.Outcome.Frozen),
	}
}
