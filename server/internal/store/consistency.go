package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/Teamthy/i-confess/internal/consistency"
	"github.com/Teamthy/i-confess/internal/db"
	"github.com/lib/pq"
)

// ConsistencyStore owns the consistency ledger, the running profile and the
// reward ledger. It is the only writer of all three: every credited listen
// goes through Credit, so the streak a listener sees and the one leaderboards
// rank are the same number.
type ConsistencyStore struct {
	db *db.DB
}

func NewConsistencyStore(database *db.DB) *ConsistencyStore {
	return &ConsistencyStore{db: database}
}

// ErrAliasTaken is returned when another listener already uses an alias.
var ErrAliasTaken = errors.New("alias already in use")

// ConsistencyProfile is the stored running state plus leaderboard settings.
type ConsistencyProfile struct {
	UserID string `json:"user_id"`
	consistency.State
	TierRank         int    `json:"tier_rank"`
	PointsBalance    int    `json:"points_balance"`
	PointsEarned     int    `json:"points_earned"`
	Timezone         string `json:"timezone"`
	LeaderboardOptIn bool   `json:"leaderboard_opt_in"`
	CategoryBoards   bool   `json:"category_boards"`
	Alias            string `json:"alias,omitempty"`
	Hidden           bool   `json:"hidden"`
	Flagged          bool   `json:"flagged"`
	FlagReason       string `json:"flag_reason,omitempty"`
	UpdatedAt        string `json:"updated_at,omitempty"`
}

// ConsistencyDay is one ledger row.
type ConsistencyDay struct {
	Day     string `json:"day"`
	Seconds int    `json:"seconds"`
	Listens int    `json:"listens"`
	Status  string `json:"status"`
}

// ConsistencyReward is one reward ledger row.
type ConsistencyReward struct {
	ID          string `json:"id"`
	UserID      string `json:"user_id,omitempty"`
	TierRank    int    `json:"tier_rank"`
	Kind        string `json:"kind"`
	Item        string `json:"item"`
	Amount      int    `json:"amount"`
	Status      string `json:"status"`
	Detail      string `json:"detail,omitempty"`
	CreatedAt   string `json:"created_at"`
	FulfilledAt string `json:"fulfilled_at,omitempty"`
	// Set on admin lists only.
	Email string `json:"email,omitempty"`
	Alias string `json:"alias,omitempty"`
}

// Reward statuses and kinds, mirrored by CHECK constraints in 0042.
const (
	RewardGranted   = "granted"
	RewardPending   = "pending"
	RewardFulfilled = "fulfilled"
	RewardSkipped   = "skipped"

	RewardPoints = "points"
	RewardGift   = "gift"
	RewardPerk   = "perk"
)

// ---------- Configuration ----------

// Config returns the rules and the ladder, falling back to the built-in
// defaults for whichever an admin has not saved.
func (s *ConsistencyStore) Config(ctx context.Context) (consistency.Rules, []consistency.Tier, error) {
	rules := consistency.DefaultRules()
	var raw string
	err := s.db.QueryRowContext(ctx, `SELECT rules FROM consistency_settings WHERE id = 'default'`).Scan(&raw)
	switch {
	case errors.Is(err, sql.ErrNoRows):
	case err != nil:
		return rules, nil, err
	default:
		// Unmarshal over the defaults, so a field added after the row was
		// saved takes its default rather than zero.
		if err := json.Unmarshal([]byte(raw), &rules); err != nil {
			return consistency.DefaultRules(), nil, fmt.Errorf("consistency: stored rules unreadable: %w", err)
		}
	}
	if rules.ExcludedCategories == nil {
		rules.ExcludedCategories = []string{}
	}
	tiers, err := s.tiers(ctx)
	if err != nil {
		return rules, nil, err
	}
	if len(tiers) == 0 {
		tiers = consistency.DefaultTiers()
	}
	return rules, tiers, nil
}

func (s *ConsistencyStore) tiers(ctx context.Context) ([]consistency.Tier, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT rank, slug, name, COALESCE(description,''), min_streak_days, min_total_days, COALESCE(color,''), reward_points, gifts, perks
		   FROM consistency_tiers WHERE deleted_at IS NULL ORDER BY rank`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []consistency.Tier
	for rows.Next() {
		var t consistency.Tier
		var gifts, perks string
		if err := rows.Scan(&t.Rank, &t.Slug, &t.Name, &t.Description, &t.MinStreakDays, &t.MinTotalDays, &t.Color, &t.RewardPoints, &gifts, &perks); err != nil {
			return nil, err
		}
		_ = json.Unmarshal([]byte(gifts), &t.Gifts)
		_ = json.Unmarshal([]byte(perks), &t.Perks)
		out = append(out, t)
	}
	return consistency.Normalize(out), rows.Err()
}

// SaveRules stores validated rules.
func (s *ConsistencyStore) SaveRules(ctx context.Context, r consistency.Rules, by string) error {
	if err := r.Validate(); err != nil {
		return err
	}
	if r.ExcludedCategories == nil {
		r.ExcludedCategories = []string{}
	}
	b, _ := json.Marshal(r)
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO consistency_settings (id, rules, updated_at, updated_by) VALUES ('default', ?, ?, ?)
		 ON CONFLICT (id) DO UPDATE SET rules = excluded.rules, updated_at = excluded.updated_at,
		     updated_by = excluded.updated_by, row_version = consistency_settings.row_version + 1`,
		string(b), now(), nullIfEmpty(by))
	return err
}

// SaveTiers replaces the whole ladder in one transaction.
func (s *ConsistencyStore) SaveTiers(ctx context.Context, tiers []consistency.Tier) error {
	tiers = consistency.Normalize(tiers)
	if err := consistency.ValidateTiers(tiers); err != nil {
		return err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx, `DELETE FROM consistency_tiers`); err != nil {
		return err
	}
	ts := now()
	for _, t := range tiers {
		gifts, _ := json.Marshal(t.Gifts)
		perks, _ := json.Marshal(t.Perks)
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO consistency_tiers (rank, slug, name, description, min_streak_days, min_total_days, color, reward_points, gifts, perks, updated_at)
			 VALUES (?,?,?,?,?,?,?,?,?,?,?)`,
			t.Rank, t.Slug, t.Name, nullIfEmpty(t.Description), t.MinStreakDays, t.MinTotalDays, nullIfEmpty(t.Color),
			t.RewardPoints, string(gifts), string(perks), ts); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// ---------- Crediting ----------

// CreditInput is one verified listen to apply.
type CreditInput struct {
	UserID string
	At     time.Time
	// Seconds is the listened duration as recorded; Credit caps it.
	Seconds     int
	CategoryIDs []string
	// Premium listeners get extra monthly freezes.
	Premium bool
	// Timezone is the account's current time zone (users.timezone).
	Timezone string
}

// CreditResult reports what a listen changed.
type CreditResult struct {
	Day       string              `json:"day"`
	Qualified bool                `json:"qualified"` // the day counts (now or already)
	NewDay    bool                `json:"new_day"`   // this listen made it count
	Outcome   consistency.Outcome `json:"-"`
	Profile   ConsistencyProfile  `json:"profile"`
	NewRanks  []consistency.Tier  `json:"new_ranks,omitempty"`
	Rewards   []ConsistencyReward `json:"rewards,omitempty"`
	Flagged   bool                `json:"flagged"`
	Rules     consistency.Rules   `json:"-"`
	Tiers     []consistency.Tier  `json:"-"`
}

const profileColumns = `user_id, current_streak, longest_streak, total_days, COALESCE(last_day,''), tier_rank,
	points_balance, points_earned, freezes_available, bonus_freezes, COALESCE(freeze_month,''), timezone,
	COALESCE(timezone_set_at,''), leaderboard_opt_in, category_boards, COALESCE(alias,''), hidden, flagged,
	COALESCE(flag_reason,''), updated_at`

type rowScanner interface{ Scan(dest ...any) error }

func scanConsistencyProfile(row rowScanner, p *ConsistencyProfile, tzSetAt *string) error {
	var optIn, catBoards, hidden, flagged int
	err := row.Scan(&p.UserID, &p.CurrentStreak, &p.LongestStreak, &p.TotalDays, &p.LastDay, &p.TierRank,
		&p.PointsBalance, &p.PointsEarned, &p.FreezesAvailable, &p.BonusFreezes, &p.FreezeMonth, &p.Timezone,
		tzSetAt, &optIn, &catBoards, &p.Alias, &hidden, &flagged, &p.FlagReason, &p.UpdatedAt)
	p.LeaderboardOptIn, p.CategoryBoards, p.Hidden, p.Flagged = optIn == 1, catBoards == 1, hidden == 1, flagged == 1
	return err
}

// Credit applies one verified listen: adds capped seconds to the day (and
// its categories), qualifies the day once it reaches the minimum, advances
// the streak, awards points, and grants every newly reached rank's rewards.
// Premium-day perks are recorded as pending perks; the caller applies them
// against the subscription and settles the row (ApplyPremiumDays).
//
// It runs in one transaction with the profile row locked, so two listens
// finishing at once cannot both "start" the same day.
func (s *ConsistencyStore) Credit(ctx context.Context, in CreditInput) (*CreditResult, error) {
	if in.UserID == "" {
		return nil, errors.New("consistency: user required")
	}
	if in.At.IsZero() {
		in.At = time.Now().UTC()
	}
	rules, tiers, err := s.Config(ctx)
	if err != nil {
		return nil, err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()

	ts := now()
	tz := in.Timezone
	if tz == "" || consistency.LoadLocation(tz).String() != tz {
		tz = "UTC"
	}
	if _, err := tx.ExecContext(ctx,
		`INSERT INTO consistency_profiles (user_id, timezone, timezone_set_at, created_at, updated_at)
		 VALUES (?,?,?,?,?) ON CONFLICT (user_id) DO NOTHING`, in.UserID, tz, ts, ts, ts); err != nil {
		return nil, err
	}
	var p ConsistencyProfile
	var tzSetAt string
	if err := scanConsistencyProfile(tx.QueryRowContext(ctx,
		`SELECT `+profileColumns+` FROM consistency_profiles WHERE user_id = ? FOR UPDATE`, in.UserID), &p, &tzSetAt); err != nil {
		return nil, err
	}

	// Time-zone pinning: a change is adopted at most once per cooldown, so
	// flipping zones cannot manufacture an extra day.
	if tz != p.Timezone {
		set, perr := time.Parse(time.RFC3339, tzSetAt)
		if perr != nil || in.At.Sub(set) >= time.Duration(rules.TimezoneCooldownDays)*24*time.Hour {
			p.Timezone, tzSetAt = tz, ts
		}
	}
	loc := consistency.LoadLocation(p.Timezone)
	day := consistency.DayKey(in.At, loc, rules.GraceHours)

	credit := max(0, min(in.Seconds, rules.MaxCreditPerListenSeconds))
	var secs, listens int
	var status string
	if err := tx.QueryRowContext(ctx,
		`INSERT INTO consistency_days (user_id, day, seconds, listens, status, created_at, updated_at)
		 VALUES (?,?,LEAST(CAST(? AS INTEGER), CAST(? AS INTEGER)),1,'partial',?,?)
		 ON CONFLICT (user_id, day) DO UPDATE SET
		     seconds = LEAST(consistency_days.seconds + excluded.seconds, CAST(? AS INTEGER)),
		     listens = consistency_days.listens + 1,
		     status = CASE WHEN consistency_days.status = 'frozen' THEN 'partial' ELSE consistency_days.status END,
		     updated_at = excluded.updated_at
		 RETURNING seconds, listens, status`,
		in.UserID, day, credit, rules.MaxCreditPerDaySeconds, ts, ts, rules.MaxCreditPerDaySeconds).Scan(&secs, &listens, &status); err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	for _, c := range in.CategoryIDs {
		if c == "" || seen[c] {
			continue
		}
		seen[c] = true
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO consistency_category_days (user_id, category_id, day, seconds, created_at)
			 VALUES (?,?,?,LEAST(CAST(? AS INTEGER), CAST(? AS INTEGER)),?)
			 ON CONFLICT (user_id, category_id, day) DO UPDATE SET
			     seconds = LEAST(consistency_category_days.seconds + excluded.seconds, CAST(? AS INTEGER))`,
			in.UserID, c, day, credit, rules.MaxCreditPerDaySeconds, ts, rules.MaxCreditPerDaySeconds); err != nil {
			return nil, err
		}
	}

	res := &CreditResult{Day: day, Rules: rules, Tiers: tiers}
	if listens > rules.FlagListensPerDay && !p.Flagged {
		p.Flagged = true
		p.FlagReason = fmt.Sprintf("%d listens on %s (limit %d)", listens, day, rules.FlagListensPerDay)
		res.Flagged = true
	}

	if status == "qualified" {
		res.Qualified = true
	} else if secs >= rules.MinSecondsPerDay {
		if _, err := tx.ExecContext(ctx,
			`UPDATE consistency_days SET status = 'qualified', updated_at = ? WHERE user_id = ? AND day = ?`,
			ts, in.UserID, day); err != nil {
			return nil, err
		}
		res.Qualified = true
		out := p.Qualify(day, rules, in.Premium)
		res.Outcome = out
		if out.Advanced {
			res.NewDay = true
			p.State = out.State
			for _, fd := range out.Frozen {
				if _, err := tx.ExecContext(ctx,
					`INSERT INTO consistency_days (user_id, day, seconds, listens, status, created_at, updated_at)
					 VALUES (?,?,0,0,'frozen',?,?)
					 ON CONFLICT (user_id, day) DO UPDATE SET status = 'frozen', updated_at = excluded.updated_at
					 WHERE consistency_days.status = 'partial'`,
					in.UserID, fd, ts, ts); err != nil {
					return nil, err
				}
			}
			daily, bonus := rules.PointsFor(p.CurrentStreak)
			if daily > 0 {
				if err := s.addReward(ctx, tx, &p, res, ConsistencyReward{Kind: RewardPoints, Item: "daily", Amount: daily, Status: RewardGranted, Detail: day}); err != nil {
					return nil, err
				}
			}
			if bonus > 0 {
				if err := s.addReward(ctx, tx, &p, res, ConsistencyReward{Kind: RewardPoints, Item: "streak_bonus", Amount: bonus, Status: RewardGranted, Detail: fmt.Sprintf("%d-day streak", p.CurrentStreak)}); err != nil {
					return nil, err
				}
			}
		}
	}

	// Ranks: grant every rung newly reached, in order.
	newRank := consistency.RankFor(tiers, p.LongestStreak, p.TotalDays)
	for _, t := range tiers {
		if t.Rank <= p.TierRank || t.Rank > newRank {
			continue
		}
		res.NewRanks = append(res.NewRanks, t)
		if !rules.PerksEnabled {
			continue
		}
		if err := s.grantTier(ctx, tx, &p, res, t); err != nil {
			return nil, err
		}
	}
	if newRank > p.TierRank {
		p.TierRank = newRank
	}

	if _, err := tx.ExecContext(ctx,
		`UPDATE consistency_profiles SET current_streak=?, longest_streak=?, total_days=?, last_day=?, tier_rank=?,
		     points_balance=?, points_earned=?, freezes_available=?, bonus_freezes=?, freeze_month=?, timezone=?,
		     timezone_set_at=?, flagged=?, flag_reason=?, updated_at=?, row_version = row_version + 1
		 WHERE user_id=?`,
		p.CurrentStreak, p.LongestStreak, p.TotalDays, nullIfEmpty(p.LastDay), p.TierRank,
		p.PointsBalance, p.PointsEarned, p.FreezesAvailable, p.BonusFreezes, nullIfEmpty(p.FreezeMonth), p.Timezone,
		nullIfEmpty(tzSetAt), boolInt(p.Flagged), nullIfEmpty(p.FlagReason), ts, in.UserID); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	p.UpdatedAt = ts
	res.Profile = p
	return res, nil
}

// grantTier records a rank's rewards. The unique index makes each one-time.
func (s *ConsistencyStore) grantTier(ctx context.Context, tx *db.Tx, p *ConsistencyProfile, res *CreditResult, t consistency.Tier) error {
	if t.RewardPoints > 0 {
		if err := s.addReward(ctx, tx, p, res, ConsistencyReward{TierRank: t.Rank, Kind: RewardPoints, Item: "rank_reward", Amount: t.RewardPoints, Status: RewardGranted, Detail: t.Name}); err != nil {
			return err
		}
	}
	for _, g := range t.Gifts {
		if err := s.addReward(ctx, tx, p, res, ConsistencyReward{TierRank: t.Rank, Kind: RewardGift, Item: g, Status: RewardPending, Detail: t.Name}); err != nil {
			return err
		}
	}
	for _, pk := range t.Perks {
		st := RewardGranted
		if pk.Key == consistency.PerkPremiumDays {
			// Settled by the caller against the subscription.
			st = RewardPending
		}
		if err := s.addReward(ctx, tx, p, res, ConsistencyReward{TierRank: t.Rank, Kind: RewardPerk, Item: pk.Key, Amount: pk.Amount, Status: st, Detail: t.Name}); err != nil {
			return err
		}
	}
	return nil
}

// addReward inserts a ledger row and applies its effect to the profile. A
// duplicate one-time reward is silently ignored (and has no effect).
func (s *ConsistencyStore) addReward(ctx context.Context, tx *db.Tx, p *ConsistencyProfile, res *CreditResult, rw ConsistencyReward) error {
	rw.ID, rw.UserID, rw.CreatedAt = newID(), p.UserID, now()
	q := `INSERT INTO consistency_rewards (id, user_id, tier_rank, kind, item, amount, status, detail, created_at)
	      VALUES (?,?,?,?,?,?,?,?,?)`
	if rw.TierRank > 0 {
		q += ` ON CONFLICT (user_id, tier_rank, kind, item) WHERE tier_rank > 0 DO NOTHING`
	}
	r, err := tx.ExecContext(ctx, q, rw.ID, rw.UserID, rw.TierRank, rw.Kind, rw.Item, rw.Amount, rw.Status, nullIfEmpty(rw.Detail), rw.CreatedAt)
	if err != nil {
		return err
	}
	if n, _ := r.RowsAffected(); n == 0 {
		return nil
	}
	switch {
	case rw.Kind == RewardPoints:
		p.PointsBalance += rw.Amount
		p.PointsEarned += rw.Amount
	case rw.Kind == RewardPerk && rw.Item == consistency.PerkStreakFreeze:
		p.BonusFreezes += rw.Amount
	}
	res.Rewards = append(res.Rewards, rw)
	return nil
}

// SettleReward marks a pending perk granted or skipped. When skipped with
// points > 0 (premium days for someone already paying), those points are
// credited instead, so the reward is never simply lost.
func (s *ConsistencyStore) SettleReward(ctx context.Context, id, status, detail string, points int) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	var userID string
	if err := tx.QueryRowContext(ctx,
		`UPDATE consistency_rewards SET status = ?, detail = ?, row_version = row_version + 1
		  WHERE id = ? AND status = 'pending' RETURNING user_id`, status, nullIfEmpty(detail), id).Scan(&userID); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil
		}
		return err
	}
	if points > 0 {
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO consistency_rewards (id, user_id, tier_rank, kind, item, amount, status, detail, created_at)
			 VALUES (?,?,0,'points','premium_days_converted',?,'granted',?,?)`,
			newID(), userID, points, "in place of premium days", now()); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx,
			`UPDATE consistency_profiles SET points_balance = points_balance + ?, points_earned = points_earned + ? WHERE user_id = ?`,
			points, points, userID); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// ---------- Reads ----------

// Profile returns the stored profile; a listener with none gets a zero one.
func (s *ConsistencyStore) Profile(ctx context.Context, userID string) (ConsistencyProfile, error) {
	var p ConsistencyProfile
	var tzSetAt string
	err := scanConsistencyProfile(s.db.QueryRowContext(ctx, `SELECT `+profileColumns+` FROM consistency_profiles WHERE user_id = ?`, userID), &p, &tzSetAt)
	if errors.Is(err, sql.ErrNoRows) {
		return ConsistencyProfile{UserID: userID, Timezone: "UTC"}, nil
	}
	return p, err
}

// Days returns ledger rows between two day keys inclusive, oldest first.
func (s *ConsistencyStore) Days(ctx context.Context, userID, from, to string) ([]ConsistencyDay, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT day, seconds, listens, status FROM consistency_days
		  WHERE user_id = ? AND day >= ? AND day <= ? ORDER BY day`, userID, from, to)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ConsistencyDay{}
	for rows.Next() {
		var d ConsistencyDay
		if err := rows.Scan(&d.Day, &d.Seconds, &d.Listens, &d.Status); err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

func scanRewards(rows *sql.Rows, withUser bool) ([]ConsistencyReward, error) {
	defer rows.Close()
	out := []ConsistencyReward{}
	for rows.Next() {
		var rw ConsistencyReward
		dest := []any{&rw.ID, &rw.UserID, &rw.TierRank, &rw.Kind, &rw.Item, &rw.Amount, &rw.Status, &rw.Detail, &rw.CreatedAt, &rw.FulfilledAt}
		if withUser {
			dest = append(dest, &rw.Email, &rw.Alias)
		}
		if err := rows.Scan(dest...); err != nil {
			return nil, err
		}
		out = append(out, rw)
	}
	return out, rows.Err()
}

const rewardColumns = `r.id, r.user_id, r.tier_rank, r.kind, r.item, r.amount, r.status, COALESCE(r.detail,''), r.created_at, COALESCE(r.fulfilled_at,'')`

// Rewards lists a listener's rank rewards (not daily points), newest first.
func (s *ConsistencyStore) Rewards(ctx context.Context, userID string) ([]ConsistencyReward, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT `+rewardColumns+` FROM consistency_rewards r
		  WHERE r.user_id = ? AND (r.tier_rank > 0 OR r.item = 'premium_days_converted') ORDER BY r.created_at DESC, r.tier_rank DESC LIMIT 200`, userID)
	if err != nil {
		return nil, err
	}
	return scanRewards(rows, false)
}

// PendingPremiumDays lists a listener's unsettled premium-day perks.
func (s *ConsistencyStore) PendingPremiumDays(ctx context.Context, userID string) ([]ConsistencyReward, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT `+rewardColumns+` FROM consistency_rewards r
		  WHERE r.user_id = ? AND r.kind = 'perk' AND r.item = ? AND r.status = 'pending' ORDER BY r.tier_rank`,
		userID, consistency.PerkPremiumDays)
	if err != nil {
		return nil, err
	}
	return scanRewards(rows, false)
}

// ActivePerks returns the perk keys a listener holds.
func (s *ConsistencyStore) ActivePerks(ctx context.Context, userID string) (map[string]bool, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT DISTINCT item FROM consistency_rewards WHERE user_id = ? AND kind = 'perk' AND status = 'granted'`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]bool{}
	for rows.Next() {
		var k string
		if err := rows.Scan(&k); err != nil {
			return nil, err
		}
		out[k] = true
	}
	return out, rows.Err()
}

// SetLeaderboard updates a listener's board settings. Opting in needs an
// alias; opting out keeps it so turning back on is one tap.
func (s *ConsistencyStore) SetLeaderboard(ctx context.Context, userID string, optIn, categoryBoards bool, alias string) (ConsistencyProfile, error) {
	ts := now()
	if _, err := s.db.ExecContext(ctx,
		`INSERT INTO consistency_profiles (user_id, created_at, updated_at) VALUES (?,?,?) ON CONFLICT (user_id) DO NOTHING`,
		userID, ts, ts); err != nil {
		return ConsistencyProfile{}, err
	}
	_, err := s.db.ExecContext(ctx,
		`UPDATE consistency_profiles SET leaderboard_opt_in = ?, category_boards = ?, alias = ?, updated_at = ?,
		     row_version = row_version + 1 WHERE user_id = ?`,
		boolInt(optIn), boolInt(optIn && categoryBoards), nullIfEmpty(alias), ts, userID)
	var pqErr *pq.Error
	if errors.As(err, &pqErr) && pqErr.Code == "23505" {
		return ConsistencyProfile{}, ErrAliasTaken
	}
	if err != nil {
		return ConsistencyProfile{}, err
	}
	return s.Profile(ctx, userID)
}

// ---------- Leaderboards ----------

// Leaderboard metrics.
const (
	MetricStreak = "streak" // current streak, alive today
	MetricDays   = "days"   // qualified days in the last 30
	MetricPoints = "points" // points earned, all time
)

// BoardQuery selects a board.
type BoardQuery struct {
	Metric     string
	CategoryID string // set for a category board (days metric only)
	Limit      int
	Now        time.Time
}

// BoardEntry is one public row. It carries no user id, email or content.
type BoardEntry struct {
	Rank     int    `json:"rank"`
	Alias    string `json:"alias"`
	TierRank int    `json:"tier_rank"`
	Value    int    `json:"value"`
	Frame    bool   `json:"frame"`
	IsMe     bool   `json:"is_me,omitempty"`
	userID   string
}

// BoardMe is the caller's own standing, shown to them only.
type BoardMe struct {
	Value  int  `json:"value"`
	Rank   int  `json:"rank,omitempty"` // 0 = not ranked (not opted in or not eligible)
	Listed bool `json:"listed"`
}

func (s *ConsistencyStore) eligibleWhere(rules consistency.Rules, category bool) string {
	w := `p.leaderboard_opt_in = 1 AND p.hidden = 0 AND p.flagged = 0 AND p.alias IS NOT NULL
	      AND u.status = 'active' AND p.total_days >= ` + fmt.Sprint(rules.LeaderboardMinDays)
	if rules.RequireVerifiedEmail {
		w += ` AND u.email_verified = 1`
	}
	if category {
		w += ` AND p.category_boards = 1`
	}
	return w
}

// Leaderboard returns the top entries and the caller's own standing.
func (s *ConsistencyStore) Leaderboard(ctx context.Context, q BoardQuery, callerID string) ([]BoardEntry, BoardMe, error) {
	rules, tiers, err := s.Config(ctx)
	if err != nil {
		return nil, BoardMe{}, err
	}
	if q.Limit <= 0 || q.Limit > 100 {
		q.Limit = 50
	}
	if q.Now.IsZero() {
		q.Now = time.Now().UTC()
	}
	frameFrom := 0
	for _, t := range tiers {
		for _, pk := range t.Perks {
			if pk.Key == consistency.PerkProfileFrame && (frameFrom == 0 || t.Rank < frameFrom) {
				frameFrom = t.Rank
			}
		}
	}
	// Day keys differ by time zone; a 30-day window measured in UTC with a
	// day of slack either side is fair to everyone and cheap to index.
	cutoff := q.Now.AddDate(0, 0, -30).Format(consistency.DayLayout)
	var entries []BoardEntry
	switch {
	case q.CategoryID != "":
		rows, err := s.db.QueryContext(ctx,
			`SELECT p.user_id, p.alias, p.tier_rank, count(*) AS v
			   FROM consistency_category_days c
			   JOIN consistency_profiles p ON p.user_id = c.user_id
			   JOIN users u ON u.id = p.user_id
			  WHERE c.category_id = ? AND c.day >= ? AND c.seconds >= 60 AND `+s.eligibleWhere(rules, true)+`
			  GROUP BY p.user_id, p.alias, p.tier_rank
			  ORDER BY v DESC, p.tier_rank DESC, p.alias LIMIT ?`, q.CategoryID, cutoff, q.Limit)
		if err != nil {
			return nil, BoardMe{}, err
		}
		entries, err = scanBoard(rows)
		if err != nil {
			return nil, BoardMe{}, err
		}
	case q.Metric == MetricDays:
		rows, err := s.db.QueryContext(ctx,
			`SELECT p.user_id, p.alias, p.tier_rank, count(*) AS v
			   FROM consistency_days d
			   JOIN consistency_profiles p ON p.user_id = d.user_id
			   JOIN users u ON u.id = p.user_id
			  WHERE d.status = 'qualified' AND d.day >= ? AND `+s.eligibleWhere(rules, false)+`
			  GROUP BY p.user_id, p.alias, p.tier_rank
			  ORDER BY v DESC, p.tier_rank DESC, p.alias LIMIT ?`, cutoff, q.Limit)
		if err != nil {
			return nil, BoardMe{}, err
		}
		entries, err = scanBoard(rows)
		if err != nil {
			return nil, BoardMe{}, err
		}
	case q.Metric == MetricPoints:
		rows, err := s.db.QueryContext(ctx,
			`SELECT p.user_id, p.alias, p.tier_rank, p.points_earned
			   FROM consistency_profiles p JOIN users u ON u.id = p.user_id
			  WHERE p.points_earned > 0 AND `+s.eligibleWhere(rules, false)+`
			  ORDER BY p.points_earned DESC, p.alias LIMIT ?`, q.Limit)
		if err != nil {
			return nil, BoardMe{}, err
		}
		entries, err = scanBoard(rows)
		if err != nil {
			return nil, BoardMe{}, err
		}
	default: // streak
		// Stored streaks can be stale (a broken streak is only rewritten on
		// the next listen), so read extra candidates and keep the ones still
		// alive today in their own time zone.
		staleBefore := q.Now.AddDate(0, 0, -(rules.MaxConsecutiveFreezes + 3)).Format(consistency.DayLayout)
		rows, err := s.db.QueryContext(ctx,
			`SELECT p.user_id, p.alias, p.tier_rank, `+profileStateCols+`
			   FROM consistency_profiles p JOIN users u ON u.id = p.user_id
			  WHERE p.current_streak > 0 AND p.last_day >= ? AND `+s.eligibleWhere(rules, false)+`
			  ORDER BY p.current_streak DESC, p.longest_streak DESC LIMIT ?`, staleBefore, q.Limit*3)
		if err != nil {
			return nil, BoardMe{}, err
		}
		defer rows.Close()
		for rows.Next() {
			var e BoardEntry
			var st consistency.State
			var tz string
			if err := rows.Scan(&e.userID, &e.Alias, &e.TierRank, &st.CurrentStreak, &st.LongestStreak, &st.LastDay, &st.FreezesAvailable, &st.BonusFreezes, &st.FreezeMonth, &tz); err != nil {
				return nil, BoardMe{}, err
			}
			today := consistency.DayKey(q.Now, consistency.LoadLocation(tz), rules.GraceHours)
			if v := st.Standing(today, rules, false).Streak; v > 0 {
				e.Value = v
				entries = append(entries, e)
			}
		}
		if err := rows.Err(); err != nil {
			return nil, BoardMe{}, err
		}
		sort.SliceStable(entries, func(i, j int) bool { return entries[i].Value > entries[j].Value })
		if len(entries) > q.Limit {
			entries = entries[:q.Limit]
		}
	}

	me := BoardMe{}
	prev, rank := -1, 0
	for i := range entries {
		if entries[i].Value != prev {
			rank, prev = i+1, entries[i].Value
		}
		entries[i].Rank = rank
		entries[i].Frame = frameFrom > 0 && entries[i].TierRank >= frameFrom
		if entries[i].userID == callerID && callerID != "" {
			entries[i].IsMe = true
			me = BoardMe{Value: entries[i].Value, Rank: rank, Listed: true}
		}
	}
	if !me.Listed && callerID != "" {
		me.Value, me.Rank, err = s.myStanding(ctx, q, rules, callerID, cutoff)
		if err != nil {
			return nil, BoardMe{}, err
		}
	}
	if entries == nil {
		entries = []BoardEntry{}
	}
	return entries, me, nil
}

const profileStateCols = `p.current_streak, p.longest_streak, COALESCE(p.last_day,''), p.freezes_available, p.bonus_freezes, COALESCE(p.freeze_month,''), p.timezone`

func scanBoard(rows *sql.Rows) ([]BoardEntry, error) {
	defer rows.Close()
	var out []BoardEntry
	for rows.Next() {
		var e BoardEntry
		if err := rows.Scan(&e.userID, &e.Alias, &e.TierRank, &e.Value); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// myStanding computes the caller's value, and their rank when they are
// eligible, for a caller outside the returned top list.
func (s *ConsistencyStore) myStanding(ctx context.Context, q BoardQuery, rules consistency.Rules, userID, cutoff string) (int, int, error) {
	var value int
	var err error
	switch {
	case q.CategoryID != "":
		err = s.db.QueryRowContext(ctx, `SELECT count(*) FROM consistency_category_days WHERE user_id = ? AND category_id = ? AND day >= ? AND seconds >= 60`,
			userID, q.CategoryID, cutoff).Scan(&value)
	case q.Metric == MetricDays:
		err = s.db.QueryRowContext(ctx, `SELECT count(*) FROM consistency_days WHERE user_id = ? AND status = 'qualified' AND day >= ?`,
			userID, cutoff).Scan(&value)
	case q.Metric == MetricPoints:
		err = s.db.QueryRowContext(ctx, `SELECT COALESCE((SELECT points_earned FROM consistency_profiles WHERE user_id = ?),0)`, userID).Scan(&value)
	default:
		p, perr := s.Profile(ctx, userID)
		if perr != nil {
			return 0, 0, perr
		}
		today := consistency.DayKey(q.Now, consistency.LoadLocation(p.Timezone), rules.GraceHours)
		value = p.Standing(today, rules, false).Streak
	}
	if err != nil {
		return 0, 0, err
	}
	var eligible bool
	if err := s.db.QueryRowContext(ctx,
		`SELECT EXISTS (SELECT 1 FROM consistency_profiles p JOIN users u ON u.id = p.user_id WHERE p.user_id = ? AND `+
			s.eligibleWhere(rules, q.CategoryID != "")+`)`, userID).Scan(&eligible); err != nil {
		return 0, 0, err
	}
	if !eligible || value == 0 {
		return value, 0, nil
	}
	// Rank outside the top list: one more than everyone eligible with more.
	var ahead int
	switch {
	case q.CategoryID != "":
		err = s.db.QueryRowContext(ctx, `SELECT count(*) FROM (SELECT c.user_id FROM consistency_category_days c
			JOIN consistency_profiles p ON p.user_id = c.user_id JOIN users u ON u.id = p.user_id
			WHERE c.category_id = ? AND c.day >= ? AND c.seconds >= 60 AND `+s.eligibleWhere(rules, true)+`
			GROUP BY c.user_id HAVING count(*) > ?) x`, q.CategoryID, cutoff, value).Scan(&ahead)
	case q.Metric == MetricDays:
		err = s.db.QueryRowContext(ctx, `SELECT count(*) FROM (SELECT d.user_id FROM consistency_days d
			JOIN consistency_profiles p ON p.user_id = d.user_id JOIN users u ON u.id = p.user_id
			WHERE d.status = 'qualified' AND d.day >= ? AND `+s.eligibleWhere(rules, false)+`
			GROUP BY d.user_id HAVING count(*) > ?) x`, cutoff, value).Scan(&ahead)
	case q.Metric == MetricPoints:
		err = s.db.QueryRowContext(ctx, `SELECT count(*) FROM consistency_profiles p JOIN users u ON u.id = p.user_id
			WHERE p.points_earned > ? AND `+s.eligibleWhere(rules, false), value).Scan(&ahead)
	default:
		// Approximate: stored streaks, which may include a few stale ones.
		err = s.db.QueryRowContext(ctx, `SELECT count(*) FROM consistency_profiles p JOIN users u ON u.id = p.user_id
			WHERE p.current_streak > ? AND p.last_day >= ? AND `+s.eligibleWhere(rules, false),
			value, q.Now.AddDate(0, 0, -(rules.MaxConsecutiveFreezes+3)).Format(consistency.DayLayout)).Scan(&ahead)
	}
	if err != nil {
		return 0, 0, err
	}
	return value, ahead + 1, nil
}

// ---------- Admin ----------

// ConsistencySummary is the admin overview.
type ConsistencySummary struct {
	Profiles     int            `json:"profiles"`
	ActiveToday  int            `json:"active_today"`
	ActiveWeek   int            `json:"active_week"`
	OptedIn      int            `json:"opted_in"`
	Flagged      int            `json:"flagged"`
	Hidden       int            `json:"hidden"`
	PendingGifts int            `json:"pending_gifts"`
	PointsIssued int64          `json:"points_issued"`
	ByRank       map[int]int    `json:"by_rank"`
	TopStreaks   []AdminProfile `json:"top_streaks"`
}

// AdminProfile is a profile row for operators; it includes the email.
type AdminProfile struct {
	ConsistencyProfile
	Email       string `json:"email"`
	DisplayName string `json:"display_name,omitempty"`
}

const adminProfileCols = `p.user_id, p.current_streak, p.longest_streak, p.total_days, COALESCE(p.last_day,''), p.tier_rank,
	p.points_balance, p.points_earned, p.freezes_available, p.bonus_freezes, COALESCE(p.freeze_month,''), p.timezone,
	COALESCE(p.timezone_set_at,''), p.leaderboard_opt_in, p.category_boards, COALESCE(p.alias,''), p.hidden, p.flagged,
	COALESCE(p.flag_reason,''), p.updated_at, u.email, COALESCE(u.display_name,'')`

func scanAdminProfiles(rows *sql.Rows) ([]AdminProfile, error) {
	defer rows.Close()
	out := []AdminProfile{}
	for rows.Next() {
		var a AdminProfile
		var tz string
		var optIn, cat, hidden, flagged int
		if err := rows.Scan(&a.UserID, &a.CurrentStreak, &a.LongestStreak, &a.TotalDays, &a.LastDay, &a.TierRank,
			&a.PointsBalance, &a.PointsEarned, &a.FreezesAvailable, &a.BonusFreezes, &a.FreezeMonth, &a.Timezone,
			&tz, &optIn, &cat, &a.Alias, &hidden, &flagged, &a.FlagReason, &a.UpdatedAt, &a.Email, &a.DisplayName); err != nil {
			return nil, err
		}
		a.LeaderboardOptIn, a.CategoryBoards, a.Hidden, a.Flagged = optIn == 1, cat == 1, hidden == 1, flagged == 1
		out = append(out, a)
	}
	return out, rows.Err()
}

// Summary reports engine-wide numbers for the admin console.
func (s *ConsistencyStore) Summary(ctx context.Context, nowT time.Time) (ConsistencySummary, error) {
	var sum ConsistencySummary
	week := nowT.UTC().AddDate(0, 0, -6).Format(consistency.DayLayout)
	if err := s.db.QueryRowContext(ctx, `SELECT count(*),
		    COALESCE(sum(leaderboard_opt_in),0), COALESCE(sum(flagged),0), COALESCE(sum(hidden),0), COALESCE(sum(points_earned),0)
		  FROM consistency_profiles`).Scan(&sum.Profiles, &sum.OptedIn, &sum.Flagged, &sum.Hidden, &sum.PointsIssued); err != nil {
		return sum, err
	}
	// Today in UTC, with yesterday too: listeners west of UTC are still on it.
	if err := s.db.QueryRowContext(ctx, `SELECT count(DISTINCT user_id) FROM consistency_days WHERE status='qualified' AND day >= ?`,
		nowT.UTC().AddDate(0, 0, -1).Format(consistency.DayLayout)).Scan(&sum.ActiveToday); err != nil {
		return sum, err
	}
	if err := s.db.QueryRowContext(ctx, `SELECT count(DISTINCT user_id) FROM consistency_days WHERE status='qualified' AND day >= ?`, week).Scan(&sum.ActiveWeek); err != nil {
		return sum, err
	}
	if err := s.db.QueryRowContext(ctx, `SELECT count(*) FROM consistency_rewards WHERE kind='gift' AND status='pending'`).Scan(&sum.PendingGifts); err != nil {
		return sum, err
	}
	sum.ByRank = map[int]int{}
	rows, err := s.db.QueryContext(ctx, `SELECT tier_rank, count(*) FROM consistency_profiles GROUP BY tier_rank`)
	if err != nil {
		return sum, err
	}
	for rows.Next() {
		var r, n int
		if err := rows.Scan(&r, &n); err != nil {
			_ = rows.Close()
			return sum, err
		}
		sum.ByRank[r] = n
	}
	_ = rows.Close()
	top, err := s.db.QueryContext(ctx, `SELECT `+adminProfileCols+` FROM consistency_profiles p JOIN users u ON u.id = p.user_id
		ORDER BY p.current_streak DESC, p.longest_streak DESC LIMIT 10`)
	if err != nil {
		return sum, err
	}
	sum.TopStreaks, err = scanAdminProfiles(top)
	return sum, err
}

// AdminProfiles lists profiles: flagged, hidden, or a search by email/alias.
func (s *ConsistencyStore) AdminProfiles(ctx context.Context, filter, query string, limit int) ([]AdminProfile, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	where := []string{"1=1"}
	args := []any{}
	switch filter {
	case "flagged":
		where = append(where, "p.flagged = 1")
	case "hidden":
		where = append(where, "p.hidden = 1")
	case "opted_in":
		where = append(where, "p.leaderboard_opt_in = 1")
	}
	if q := strings.TrimSpace(query); q != "" {
		where = append(where, "(lower(u.email) LIKE ? OR lower(COALESCE(p.alias,'')) LIKE ?)")
		like := "%" + strings.ToLower(q) + "%"
		args = append(args, like, like)
	}
	args = append(args, limit)
	rows, err := s.db.QueryContext(ctx, `SELECT `+adminProfileCols+` FROM consistency_profiles p JOIN users u ON u.id = p.user_id
		WHERE `+strings.Join(where, " AND ")+` ORDER BY p.updated_at DESC LIMIT ?`, args...)
	if err != nil {
		return nil, err
	}
	return scanAdminProfiles(rows)
}

// Gifts lists gift rewards by status (pending by default).
func (s *ConsistencyStore) Gifts(ctx context.Context, status string, limit int) ([]ConsistencyReward, error) {
	if status == "" {
		status = RewardPending
	}
	if limit <= 0 || limit > 200 {
		limit = 100
	}
	rows, err := s.db.QueryContext(ctx,
		`SELECT `+rewardColumns+`, u.email, COALESCE(p.alias,'') FROM consistency_rewards r
		   JOIN users u ON u.id = r.user_id LEFT JOIN consistency_profiles p ON p.user_id = r.user_id
		  WHERE r.kind = 'gift' AND r.status = ? ORDER BY r.created_at LIMIT ?`, status, limit)
	if err != nil {
		return nil, err
	}
	return scanRewards(rows, true)
}

// FulfilGift marks a pending gift sent.
func (s *ConsistencyStore) FulfilGift(ctx context.Context, id, by, note string) (bool, error) {
	r, err := s.db.ExecContext(ctx,
		`UPDATE consistency_rewards SET status = 'fulfilled', fulfilled_at = ?, fulfilled_by = ?,
		     detail = CASE WHEN ? = '' THEN detail ELSE ? END, row_version = row_version + 1
		  WHERE id = ? AND kind = 'gift' AND status = 'pending'`, now(), by, note, note, id)
	if err != nil {
		return false, err
	}
	n, _ := r.RowsAffected()
	return n > 0, nil
}

// SetModeration sets hidden and/or clears a flag.
func (s *ConsistencyStore) SetModeration(ctx context.Context, userID string, hidden *bool, clearFlag bool) (bool, error) {
	sets := []string{"updated_at = ?", "row_version = row_version + 1"}
	args := []any{now()}
	if hidden != nil {
		sets = append(sets, "hidden = ?")
		args = append(args, boolInt(*hidden))
	}
	if clearFlag {
		sets = append(sets, "flagged = 0", "flag_reason = NULL")
	}
	args = append(args, userID)
	r, err := s.db.ExecContext(ctx, `UPDATE consistency_profiles SET `+strings.Join(sets, ", ")+` WHERE user_id = ?`, args...)
	if err != nil {
		return false, err
	}
	n, _ := r.RowsAffected()
	return n > 0, nil
}

// ResetStreak sets the current streak to zero (the ledger, best streak, rank
// and rewards stay). Used when a streak was clearly manufactured.
func (s *ConsistencyStore) ResetStreak(ctx context.Context, userID string) (bool, error) {
	r, err := s.db.ExecContext(ctx,
		`UPDATE consistency_profiles SET current_streak = 0, updated_at = ?, row_version = row_version + 1 WHERE user_id = ?`, now(), userID)
	if err != nil {
		return false, err
	}
	n, _ := r.RowsAffected()
	return n > 0, nil
}

// SessionCategories returns the categories of a session's completed items.
func (s *ConsistencyStore) SessionCategories(ctx context.Context, sessionID string) ([]string, error) {
	return s.strings(ctx, `SELECT DISTINCT c.category_id FROM session_items si JOIN confessions c ON c.id = si.confession_id
		WHERE si.session_id = ? AND upper(si.status) = 'COMPLETED'`, sessionID)
}

// ConfessionCategories returns a confession's categories (primary first).
// Empty when the confession does not exist, which callers treat as "do not
// credit": a listen to nothing is not practice.
func (s *ConsistencyStore) ConfessionCategories(ctx context.Context, confessionID string) ([]string, error) {
	return s.strings(ctx, `SELECT category_id FROM confessions WHERE id = ?
		UNION SELECT category_id FROM confession_categories WHERE confession_id = ?`, confessionID, confessionID)
}

func (s *ConsistencyStore) strings(ctx context.Context, q string, args ...any) ([]string, error) {
	rows, err := s.db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var v string
		if err := rows.Scan(&v); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}
