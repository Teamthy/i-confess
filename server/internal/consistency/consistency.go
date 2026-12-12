// Package consistency is the decision logic of the consistency engine: what
// counts as a day of practice, how a streak grows, survives a missed day or
// breaks, which rank a listener has reached and what each rank unlocks.
//
// It holds no storage and no HTTP. The store applies these rules to the
// ledger, and the API exposes the results; keeping the rules here means the
// scheduler, an admin backfill or a test can reach the same answer without a
// server.
//
// Two product choices shape it:
//
//   - Ranks are earned, not rented. A rank is reached when the listener's best
//     streak (and, optionally, total days) meets its threshold, and it is never
//     taken away when a streak breaks. The current streak is shown next to it,
//     but missing a morning costs the streak, not the rank. That keeps the
//     ladder motivating without the streak guilt the product has always said
//     it avoids.
//   - Streak freezes are automatic. A missed day is covered by a freeze if one
//     is available, up to a limit of consecutive covered days, without the
//     listener having to remember to "use" one.
package consistency

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"
)

// DayLayout is the format of a day key: a calendar date in the listener's
// pinned time zone.
const DayLayout = "2006-01-02"

// Perk keys are the special-access rewards a rank can unlock. They are a fixed
// catalogue so the server knows how to apply each one; admins choose which
// ranks grant which perks and how much.
const (
	// PerkPremiumVoices unlocks premium (minister) voices for a free listener,
	// for as long as the rank is held, which is for good.
	PerkPremiumVoices = "premium_voices"
	// PerkPremiumDays grants Amount days of complimentary Premium, once. It is
	// skipped for an account that already pays, so it never hides or
	// overwrites a store or Paystack subscription.
	PerkPremiumDays = "premium_days"
	// PerkStreakFreeze adds Amount freezes that do not expire monthly.
	PerkStreakFreeze = "streak_freeze"
	// PerkEarlyAccess marks the account for early access to new features.
	// Clients read it from the profile; the server does not gate on it yet.
	PerkEarlyAccess = "early_access"
	// PerkProfileFrame shows the rank's colour as a frame on leaderboards.
	PerkProfileFrame = "profile_frame"
)

// PerkInfo describes a perk for the admin console.
type PerkInfo struct {
	Key         string `json:"key"`
	Label       string `json:"label"`
	Description string `json:"description"`
	HasAmount   bool   `json:"has_amount"`
	AmountLabel string `json:"amount_label,omitempty"`
}

// PerkCatalog lists every perk the server knows how to apply.
var PerkCatalog = []PerkInfo{
	{Key: PerkPremiumVoices, Label: "Premium minister voices", Description: "Free listeners can play premium voices from this rank on."},
	{Key: PerkPremiumDays, Label: "Premium days", Description: "Complimentary Premium, granted once. Skipped for paying subscribers.", HasAmount: true, AmountLabel: "days"},
	{Key: PerkStreakFreeze, Label: "Extra streak freezes", Description: "Freezes that never expire, on top of the monthly allowance.", HasAmount: true, AmountLabel: "freezes"},
	{Key: PerkEarlyAccess, Label: "Early access", Description: "First to try new features."},
	{Key: PerkProfileFrame, Label: "Leaderboard frame", Description: "The rank's colour frames the listener's name on leaderboards."},
}

// KnownPerk reports whether key is in the catalogue.
func KnownPerk(key string) (PerkInfo, bool) {
	for _, p := range PerkCatalog {
		if p.Key == key {
			return p, true
		}
	}
	return PerkInfo{}, false
}

// Perk is one special-access reward attached to a rank.
type Perk struct {
	Key    string `json:"key"`
	Amount int    `json:"amount,omitempty"`
}

// Tier is one rung of the ladder.
type Tier struct {
	Rank          int      `json:"rank"`
	Slug          string   `json:"slug"`
	Name          string   `json:"name"`
	Description   string   `json:"description,omitempty"`
	MinStreakDays int      `json:"min_streak_days"`
	MinTotalDays  int      `json:"min_total_days"`
	Color         string   `json:"color,omitempty"`
	RewardPoints  int      `json:"reward_points"`
	Gifts         []string `json:"gifts"`
	Perks         []Perk   `json:"perks"`
}

// Rules are the admin-configurable settings of the engine.
type Rules struct {
	// MinSecondsPerDay is how much verified listening makes a day count.
	MinSecondsPerDay int `json:"min_seconds_per_day"`
	// MaxCreditPerListenSeconds caps what one playback record can credit, so
	// a client reporting an absurd duration cannot fill a day by itself.
	MaxCreditPerListenSeconds int `json:"max_credit_per_listen_seconds"`
	// MaxCreditPerDaySeconds caps a day's credited listening.
	MaxCreditPerDaySeconds int `json:"max_credit_per_day_seconds"`
	// GraceHours moves the day boundary past midnight: listening before this
	// hour counts for the previous day (night owls keep their streak).
	GraceHours int `json:"grace_hours"`
	// FreezesPerMonth is the monthly allowance of automatic streak freezes.
	FreezesPerMonth int `json:"freezes_per_month"`
	// PremiumExtraFreezes is added to the monthly allowance for Premium
	// listeners: part of the special access a subscription carries.
	PremiumExtraFreezes int `json:"premium_extra_freezes"`
	// MaxConsecutiveFreezes is the longest gap freezes can bridge.
	MaxConsecutiveFreezes int `json:"max_consecutive_freezes"`
	// PointsPerDay is earned for each qualified day.
	PointsPerDay int `json:"points_per_day"`
	// StreakBonusEvery/StreakBonusPoints: a bonus each time the streak
	// reaches a multiple of StreakBonusEvery days. 0 disables it.
	StreakBonusEvery  int `json:"streak_bonus_every"`
	StreakBonusPoints int `json:"streak_bonus_points"`
	// LeaderboardsEnabled turns every board on or off.
	LeaderboardsEnabled bool `json:"leaderboards_enabled"`
	// CategoryBoardsEnabled turns the per-category boards on or off.
	CategoryBoardsEnabled bool `json:"category_boards_enabled"`
	// LeaderboardMinDays keeps brand-new accounts off the boards.
	LeaderboardMinDays int `json:"leaderboard_min_days"`
	// RequireVerifiedEmail keeps unverified accounts off the boards.
	RequireVerifiedEmail bool `json:"require_verified_email"`
	// ExcludedCategories never get a board (sensitive topics). Category ids.
	ExcludedCategories []string `json:"excluded_categories"`
	// FlagListensPerDay flags an account that logs more completed listens in
	// one day than any person plausibly could. Flagged accounts keep their
	// streak but leave the boards until an admin clears them.
	FlagListensPerDay int `json:"flag_listens_per_day"`
	// TimezoneCooldownDays is how often a time-zone change is adopted.
	// Without it, hopping time zones could manufacture two days in one.
	TimezoneCooldownDays int `json:"timezone_cooldown_days"`
	// PerksEnabled switches rank rewards (points, gifts, perks) on or off.
	PerksEnabled bool `json:"perks_enabled"`
}

// DefaultRules are used until an admin saves their own.
func DefaultRules() Rules {
	return Rules{
		MinSecondsPerDay:          120,
		MaxCreditPerListenSeconds: 45 * 60,
		MaxCreditPerDaySeconds:    4 * 3600,
		GraceHours:                3,
		FreezesPerMonth:           2,
		PremiumExtraFreezes:       1,
		MaxConsecutiveFreezes:     2,
		PointsPerDay:              10,
		StreakBonusEvery:          7,
		StreakBonusPoints:         25,
		LeaderboardsEnabled:       true,
		CategoryBoardsEnabled:     true,
		LeaderboardMinDays:        3,
		RequireVerifiedEmail:      true,
		ExcludedCategories:        []string{},
		FlagListensPerDay:         150,
		TimezoneCooldownDays:      7,
		PerksEnabled:              true,
	}
}

// Validate refuses settings that would break the engine or make it trivially
// gameable.
func (r Rules) Validate() error {
	var errs []string
	check := func(ok bool, msg string) {
		if !ok {
			errs = append(errs, msg)
		}
	}
	check(r.MinSecondsPerDay >= 30 && r.MinSecondsPerDay <= 3*3600, "min_seconds_per_day must be between 30 and 10800")
	check(r.MaxCreditPerListenSeconds >= 60 && r.MaxCreditPerListenSeconds <= 4*3600, "max_credit_per_listen_seconds must be between 60 and 14400")
	check(r.MaxCreditPerDaySeconds >= r.MinSecondsPerDay && r.MaxCreditPerDaySeconds <= 24*3600, "max_credit_per_day_seconds must be at least the daily minimum and at most 86400")
	check(r.GraceHours >= 0 && r.GraceHours <= 6, "grace_hours must be between 0 and 6")
	check(r.FreezesPerMonth >= 0 && r.FreezesPerMonth <= 10, "freezes_per_month must be between 0 and 10")
	check(r.PremiumExtraFreezes >= 0 && r.PremiumExtraFreezes <= 10, "premium_extra_freezes must be between 0 and 10")
	check(r.MaxConsecutiveFreezes >= 0 && r.MaxConsecutiveFreezes <= 7, "max_consecutive_freezes must be between 0 and 7")
	check(r.PointsPerDay >= 0 && r.PointsPerDay <= 1000, "points_per_day must be between 0 and 1000")
	check(r.StreakBonusEvery >= 0 && r.StreakBonusEvery <= 365, "streak_bonus_every must be between 0 and 365")
	check(r.StreakBonusPoints >= 0 && r.StreakBonusPoints <= 10000, "streak_bonus_points must be between 0 and 10000")
	check(r.LeaderboardMinDays >= 0 && r.LeaderboardMinDays <= 365, "leaderboard_min_days must be between 0 and 365")
	check(r.FlagListensPerDay >= 20 && r.FlagListensPerDay <= 5000, "flag_listens_per_day must be between 20 and 5000")
	check(r.TimezoneCooldownDays >= 0 && r.TimezoneCooldownDays <= 90, "timezone_cooldown_days must be between 0 and 90")
	if len(errs) > 0 {
		return errors.New(strings.Join(errs, "; "))
	}
	return nil
}

// DefaultTiers is the built-in ladder of thirteen ranks, from a first day to
// a full year. Admins can rename, re-threshold and re-reward every rung.
func DefaultTiers() []Tier {
	t := func(rank int, slug, name, desc string, streak, points int, color string, gifts []string, perks []Perk) Tier {
		if gifts == nil {
			gifts = []string{}
		}
		if perks == nil {
			perks = []Perk{}
		}
		return Tier{Rank: rank, Slug: slug, Name: name, Description: desc, MinStreakDays: streak, Color: color, RewardPoints: points, Gifts: gifts, Perks: perks}
	}
	return []Tier{
		t(1, "seeker", "Seeker", "Your first day of confessing the Word.", 1, 10, "#8FA3C7", nil, nil),
		t(2, "listener", "Listener", "Three days in a row.", 3, 25, "#7189B8", nil, nil),
		t(3, "believer", "Believer", "A full week of daily confession.", 7, 50, "#5A74A8", []string{"Believer phone wallpaper pack"}, []Perk{{Key: PerkStreakFreeze, Amount: 1}}),
		t(4, "faithful", "Faithful", "Two weeks of faithfulness.", 14, 75, "#4A6498", nil, []Perk{{Key: PerkProfileFrame}}),
		t(5, "steadfast", "Steadfast", "Three weeks without wavering.", 21, 100, "#3D5688", []string{"Steadfast digital certificate"}, nil),
		t(6, "devoted", "Devoted", "A month of daily devotion.", 30, 150, "#334A7A", nil, []Perk{{Key: PerkPremiumDays, Amount: 7}}),
		t(7, "watchman", "Watchman", "Forty-five days on the wall.", 45, 200, "#2B406C", nil, []Perk{{Key: PerkStreakFreeze, Amount: 2}}),
		t(8, "intercessor", "Intercessor", "Two months of standing in the gap.", 60, 300, "#23375F", []string{"Personalised confession card"}, []Perk{{Key: PerkEarlyAccess}}),
		t(9, "overcomer", "Overcomer", "Ninety days. An overcomer's habit.", 90, 500, "#1C2E52", nil, []Perk{{Key: PerkPremiumVoices}, {Key: PerkPremiumDays, Amount: 30}}),
		t(10, "pillar", "Pillar", "Four months. A pillar in the house.", 120, 650, "#162646", []string{"I CONFESS journal"}, nil),
		t(11, "elder", "Elder", "Half a year of daily confession.", 180, 900, "#111F3B", nil, []Perk{{Key: PerkPremiumDays, Amount: 60}}),
		t(12, "ambassador", "Ambassador", "Nine months representing the Word.", 270, 1200, "#0C1830", []string{"Ambassador gift box"}, nil),
		t(13, "master-confessor", "Master Confessor", "A full year. The top of the ladder.", 365, 2000, "#C9A227", []string{"Master Confessor plaque", "Signed thank-you letter from the team"}, []Perk{{Key: PerkPremiumDays, Amount: 365}}),
	}
}

var slugRe = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,39}$`)
var colorRe = regexp.MustCompile(`^#[0-9A-Fa-f]{6}$`)

// MaxTiers bounds the ladder; the owner asked for twelve to thirteen.
const MaxTiers = 20

// ValidateTiers checks a whole ladder: ranks 1..n in order, thresholds that
// strictly rise, unique slugs and names, known perks with sane amounts.
func ValidateTiers(tiers []Tier) error {
	if len(tiers) == 0 {
		return errors.New("the ladder needs at least one rank")
	}
	if len(tiers) > MaxTiers {
		return fmt.Errorf("the ladder can have at most %d ranks", MaxTiers)
	}
	slugs, names := map[string]bool{}, map[string]bool{}
	prevStreak, prevTotal := 0, 0
	for i, t := range tiers {
		where := fmt.Sprintf("rank %d", i+1)
		if t.Rank != i+1 {
			return fmt.Errorf("%s: ranks must be numbered 1..%d in order", where, len(tiers))
		}
		name := strings.TrimSpace(t.Name)
		if name == "" || utf8.RuneCountInString(name) > 40 {
			return fmt.Errorf("%s: name must be 1-40 characters", where)
		}
		if !slugRe.MatchString(t.Slug) {
			return fmt.Errorf("%s: slug must be lowercase letters, digits and dashes", where)
		}
		if slugs[t.Slug] || names[strings.ToLower(name)] {
			return fmt.Errorf("%s: slug and name must be unique", where)
		}
		slugs[t.Slug], names[strings.ToLower(name)] = true, true
		if t.MinStreakDays < 1 || t.MinStreakDays > 3650 {
			return fmt.Errorf("%s: streak threshold must be between 1 and 3650 days", where)
		}
		if i > 0 && t.MinStreakDays <= prevStreak {
			return fmt.Errorf("%s: streak threshold must be higher than the rank below", where)
		}
		if t.MinTotalDays < 0 || t.MinTotalDays > 3650 || t.MinTotalDays < prevTotal {
			return fmt.Errorf("%s: total-days threshold must be 0-3650 and not lower than the rank below", where)
		}
		prevStreak, prevTotal = t.MinStreakDays, t.MinTotalDays
		if t.Color != "" && !colorRe.MatchString(t.Color) {
			return fmt.Errorf("%s: colour must be #RRGGBB", where)
		}
		if t.RewardPoints < 0 || t.RewardPoints > 100000 {
			return fmt.Errorf("%s: reward points must be between 0 and 100000", where)
		}
		if len(t.Gifts) > 5 {
			return fmt.Errorf("%s: at most 5 gifts per rank", where)
		}
		for _, g := range t.Gifts {
			if g = strings.TrimSpace(g); g == "" || utf8.RuneCountInString(g) > 80 {
				return fmt.Errorf("%s: gift names must be 1-80 characters", where)
			}
		}
		seen := map[string]bool{}
		for _, p := range t.Perks {
			info, ok := KnownPerk(p.Key)
			if !ok {
				return fmt.Errorf("%s: unknown perk %q", where, p.Key)
			}
			if seen[p.Key] {
				return fmt.Errorf("%s: perk %q listed twice", where, p.Key)
			}
			seen[p.Key] = true
			if info.HasAmount && (p.Amount < 1 || p.Amount > 3660) {
				return fmt.Errorf("%s: perk %q needs an amount between 1 and 3660", where, p.Key)
			}
			if !info.HasAmount && p.Amount != 0 {
				return fmt.Errorf("%s: perk %q takes no amount", where, p.Key)
			}
		}
	}
	return nil
}

// Normalize trims text fields and fills nil slices so JSON shows [] not null.
func Normalize(tiers []Tier) []Tier {
	out := make([]Tier, len(tiers))
	for i, t := range tiers {
		t.Name = strings.TrimSpace(t.Name)
		t.Description = strings.TrimSpace(t.Description)
		t.Slug = strings.TrimSpace(strings.ToLower(t.Slug))
		gifts := make([]string, 0, len(t.Gifts))
		for _, g := range t.Gifts {
			if g = strings.TrimSpace(g); g != "" {
				gifts = append(gifts, g)
			}
		}
		t.Gifts = gifts
		if t.Perks == nil {
			t.Perks = []Perk{}
		}
		out[i] = t
	}
	return out
}

// ---------- Days ----------

// DayKey is the practice day an instant belongs to, in loc, with the day
// boundary moved graceHours past midnight.
func DayKey(t time.Time, loc *time.Location, graceHours int) string {
	if loc == nil {
		loc = time.UTC
	}
	return t.In(loc).Add(-time.Duration(graceHours) * time.Hour).Format(DayLayout)
}

// DaysBetween is b minus a in whole days (positive when b is later). Both
// are day keys; an unparseable key counts as very far apart.
func DaysBetween(a, b string) int {
	ta, err1 := time.Parse(DayLayout, a)
	tb, err2 := time.Parse(DayLayout, b)
	if err1 != nil || err2 != nil {
		return 1 << 20
	}
	return int(tb.Sub(ta).Hours() / 24)
}

// AddDays shifts a day key.
func AddDays(day string, n int) string {
	t, err := time.Parse(DayLayout, day)
	if err != nil {
		return day
	}
	return t.AddDate(0, 0, n).Format(DayLayout)
}

// LoadLocation resolves a stored time-zone name, falling back to UTC.
func LoadLocation(name string) *time.Location {
	if name == "" {
		return time.UTC
	}
	loc, err := time.LoadLocation(name)
	if err != nil {
		return time.UTC
	}
	return loc
}

// ---------- Streaks ----------

// State is the running streak state of one listener.
type State struct {
	CurrentStreak    int    `json:"current_streak"`
	LongestStreak    int    `json:"longest_streak"`
	TotalDays        int    `json:"total_days"`
	LastDay          string `json:"last_day,omitempty"`
	FreezesAvailable int    `json:"freezes_available"`
	BonusFreezes     int    `json:"bonus_freezes"`
	FreezeMonth      string `json:"freeze_month,omitempty"`
}

// MonthlyFreezes is the allowance for a month.
func (r Rules) MonthlyFreezes(premium bool) int {
	n := r.FreezesPerMonth
	if premium {
		n += r.PremiumExtraFreezes
	}
	return n
}

// refill tops up the monthly allowance when day falls in a new month.
func (s State) refill(day string, r Rules, premium bool) State {
	if len(day) >= 7 && s.FreezeMonth != day[:7] {
		s.FreezesAvailable = r.MonthlyFreezes(premium)
		s.FreezeMonth = day[:7]
	}
	return s
}

// Outcome is what qualifying a day did.
type Outcome struct {
	State State
	// Frozen lists the missed days a freeze covered.
	Frozen []string
	// Broken is true when the previous streak ended and a new one began.
	Broken bool
	// Advanced is false when the day had already been counted.
	Advanced bool
}

// Qualify applies a newly qualified day to the state. Days must arrive in
// order; a day at or before LastDay changes nothing (it was already counted,
// or is late and cannot rewrite history).
func (s State) Qualify(day string, r Rules, premium bool) Outcome {
	if s.LastDay != "" && DaysBetween(s.LastDay, day) <= 0 {
		return Outcome{State: s}
	}
	s = s.refill(day, r, premium)
	out := Outcome{Advanced: true}
	switch s.LastDay {
	case "":
		s.CurrentStreak = 1
	default:
		gap := DaysBetween(s.LastDay, day) - 1
		if gap == 0 {
			s.CurrentStreak++
			break
		}
		if gap <= r.MaxConsecutiveFreezes && gap <= s.FreezesAvailable+s.BonusFreezes && s.CurrentStreak > 0 {
			for i := 1; i <= gap; i++ {
				out.Frozen = append(out.Frozen, AddDays(s.LastDay, i))
			}
			// Monthly freezes go first: they expire, bonus ones do not.
			use := gap
			fromMonthly := min(use, s.FreezesAvailable)
			s.FreezesAvailable -= fromMonthly
			s.BonusFreezes -= use - fromMonthly
			s.CurrentStreak++
			break
		}
		out.Broken = s.CurrentStreak > 0
		s.CurrentStreak = 1
	}
	s.TotalDays++
	s.LastDay = day
	if s.CurrentStreak > s.LongestStreak {
		s.LongestStreak = s.CurrentStreak
	}
	out.State = s
	return out
}

// Standing is the streak as of today, without writing anything.
type Standing struct {
	Streak int `json:"streak"`
	// DoneToday is true when today already counts.
	DoneToday bool `json:"done_today"`
	// AtRisk is true when the streak is alive only because freezes will cover
	// the missed days, or today still needs listening.
	AtRisk bool `json:"at_risk"`
	// FreezesNeeded is how many freezes the current gap will use.
	FreezesNeeded int `json:"freezes_needed"`
}

// Standing reports whether the stored streak is still alive on today.
func (s State) Standing(today string, r Rules, premium bool) Standing {
	if s.LastDay == "" || s.CurrentStreak == 0 {
		return Standing{}
	}
	gap := DaysBetween(s.LastDay, today)
	switch {
	case gap <= 0:
		return Standing{Streak: s.CurrentStreak, DoneToday: true}
	case gap == 1:
		return Standing{Streak: s.CurrentStreak, AtRisk: true}
	}
	missed := gap - 1
	s = s.refill(today, r, premium)
	if missed <= r.MaxConsecutiveFreezes && missed <= s.FreezesAvailable+s.BonusFreezes {
		return Standing{Streak: s.CurrentStreak, AtRisk: true, FreezesNeeded: missed}
	}
	return Standing{}
}

// PointsFor is what a newly qualified day earns at the given streak.
func (r Rules) PointsFor(streak int) (daily, bonus int) {
	daily = r.PointsPerDay
	if r.StreakBonusEvery > 0 && streak > 0 && streak%r.StreakBonusEvery == 0 {
		bonus = r.StreakBonusPoints
	}
	return daily, bonus
}

// ---------- Ranks ----------

// Reached reports whether a listener with this best streak and total has
// reached tier t.
func (t Tier) Reached(longest, total int) bool {
	return longest >= t.MinStreakDays && total >= t.MinTotalDays
}

// RankFor is the highest rank reached (0 = none yet). Tiers must be ordered.
func RankFor(tiers []Tier, longest, total int) int {
	rank := 0
	for _, t := range tiers {
		if !t.Reached(longest, total) {
			break
		}
		rank = t.Rank
	}
	return rank
}

// Progress describes the way to the next rank.
type Progress struct {
	Next          *Tier `json:"next,omitempty"`
	DaysToNext    int   `json:"days_to_next"`
	PercentToNext int   `json:"percent_to_next"`
}

// ProgressFor measures the current streak against the next rank's threshold:
// the next rank needs a streak that long, so that is the honest distance.
func ProgressFor(tiers []Tier, rank, current, total int) Progress {
	if rank >= len(tiers) {
		return Progress{PercentToNext: 100}
	}
	next := tiers[rank]
	floor := 0
	if rank > 0 {
		floor = tiers[rank-1].MinStreakDays
	}
	need := max(next.MinStreakDays-current, next.MinTotalDays-total, 0)
	span := next.MinStreakDays - floor
	pct := 0
	if span > 0 {
		pct = (min(current, next.MinStreakDays) - floor) * 100 / span
	}
	pct = max(0, min(pct, 99))
	return Progress{Next: &next, DaysToNext: need, PercentToNext: pct}
}

// ---------- Leaderboard aliases ----------

var aliasRe = regexp.MustCompile(`^[\p{L}\p{N}][\p{L}\p{N} ._-]{1,23}$`)

// ValidAlias cleans and checks a leaderboard display name. Aliases are public,
// so anything that looks like contact details is refused.
func ValidAlias(raw string) (string, error) {
	a := strings.Join(strings.Fields(raw), " ")
	if !aliasRe.MatchString(a) {
		return "", errors.New("alias must be 2-24 letters, digits, spaces, dots, dashes or underscores")
	}
	lower := strings.ToLower(a)
	digits := 0
	for _, c := range a {
		if c >= '0' && c <= '9' {
			digits++
		}
	}
	if digits >= 7 {
		return "", errors.New("alias must not contain a phone number")
	}
	for _, bad := range []string{"admin", "i confess", "iconfess", "moderator", "support", "official"} {
		if strings.Contains(lower, bad) {
			return "", errors.New("that alias is reserved")
		}
	}
	return a, nil
}
