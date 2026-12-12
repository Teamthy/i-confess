package consistency

import (
	"testing"
	"time"
)

func TestDefaultsAreValid(t *testing.T) {
	if err := DefaultRules().Validate(); err != nil {
		t.Fatalf("default rules: %v", err)
	}
	tiers := DefaultTiers()
	if err := ValidateTiers(tiers); err != nil {
		t.Fatalf("default tiers: %v", err)
	}
	if len(tiers) != 13 || tiers[12].Name != "Master Confessor" || tiers[1].MinStreakDays != 3 {
		t.Fatalf("unexpected default ladder: %d tiers, top %q", len(tiers), tiers[len(tiers)-1].Name)
	}
}

func TestValidateTiersRefusesBadLadders(t *testing.T) {
	base := DefaultTiers()
	cases := map[string]func([]Tier){
		"falling threshold": func(ts []Tier) { ts[3].MinStreakDays = 2 },
		"duplicate slug":    func(ts []Tier) { ts[2].Slug = ts[1].Slug },
		"unknown perk":      func(ts []Tier) { ts[0].Perks = []Perk{{Key: "free_money"}} },
		"perk no amount":    func(ts []Tier) { ts[0].Perks = []Perk{{Key: PerkPremiumDays}} },
		"bad rank order":    func(ts []Tier) { ts[4].Rank = 9 },
		"bad colour":        func(ts []Tier) { ts[0].Color = "navy" },
	}
	for name, mutate := range cases {
		ts := append([]Tier(nil), base...)
		mutate(ts)
		if err := ValidateTiers(ts); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

func TestDayKeyGrace(t *testing.T) {
	lagos := LoadLocation("Africa/Lagos")
	// 01:30 in Lagos with 3 grace hours still belongs to the previous day.
	ts := time.Date(2026, 12, 12, 0, 30, 0, 0, time.UTC) // 01:30 WAT
	if got := DayKey(ts, lagos, 3); got != "2026-12-11" {
		t.Fatalf("grace day = %s", got)
	}
	if got := DayKey(ts, lagos, 0); got != "2026-12-12" {
		t.Fatalf("no-grace day = %s", got)
	}
}

func TestQualifyStreakFreezeAndBreak(t *testing.T) {
	r := DefaultRules() // 2 freezes a month, max 2 consecutive
	var s State
	for _, d := range []string{"2026-12-01", "2026-12-02", "2026-12-03"} {
		s = s.Qualify(d, r, false).State
	}
	if s.CurrentStreak != 3 || s.FreezesAvailable != 2 {
		t.Fatalf("after 3 days: %+v", s)
	}
	// Same day again changes nothing.
	if o := s.Qualify("2026-12-03", r, false); o.Advanced || o.State != s {
		t.Fatalf("repeat day advanced: %+v", o)
	}
	// Miss the 4th: one freeze covers it.
	o := s.Qualify("2026-12-05", r, false)
	if o.State.CurrentStreak != 4 || len(o.Frozen) != 1 || o.Frozen[0] != "2026-12-04" || o.State.FreezesAvailable != 1 {
		t.Fatalf("freeze: %+v", o)
	}
	s = o.State
	// Miss two more: only one freeze left, so the streak breaks.
	o = s.Qualify("2026-12-08", r, false)
	if !o.Broken || o.State.CurrentStreak != 1 || o.State.LongestStreak != 4 || o.State.TotalDays != 5 {
		t.Fatalf("break: %+v", o)
	}
	// A new month refills the allowance; bonus freezes are used after it.
	s = o.State
	s.BonusFreezes = 1
	s = s.Qualify("2027-01-01", r, true).State // long gap: breaks, refills to 3 (premium)
	if s.FreezesAvailable != 3 || s.FreezeMonth != "2027-01" {
		t.Fatalf("refill: %+v", s)
	}
}

func TestStanding(t *testing.T) {
	r := DefaultRules()
	s := State{CurrentStreak: 5, LongestStreak: 5, LastDay: "2026-12-10", FreezesAvailable: 1, FreezeMonth: "2026-12"}
	if st := s.Standing("2026-12-10", r, false); !st.DoneToday || st.Streak != 5 {
		t.Fatalf("today: %+v", st)
	}
	if st := s.Standing("2026-12-11", r, false); !st.AtRisk || st.Streak != 5 {
		t.Fatalf("tomorrow: %+v", st)
	}
	if st := s.Standing("2026-12-12", r, false); st.Streak != 5 || st.FreezesNeeded != 1 {
		t.Fatalf("one missed: %+v", st)
	}
	if st := s.Standing("2026-12-13", r, false); st.Streak != 0 {
		t.Fatalf("two missed with one freeze: %+v", st)
	}
}

func TestRankAndProgress(t *testing.T) {
	tiers := DefaultTiers()
	if RankFor(tiers, 0, 0) != 0 || RankFor(tiers, 3, 3) != 2 || RankFor(tiers, 400, 400) != 13 {
		t.Fatal("rank thresholds")
	}
	p := ProgressFor(tiers, 2, 5, 5) // Listener, streak 5, next Believer at 7
	if p.Next == nil || p.Next.Slug != "believer" || p.DaysToNext != 2 || p.PercentToNext != 50 {
		t.Fatalf("progress: %+v", p)
	}
	if p := ProgressFor(tiers, 13, 400, 400); p.Next != nil || p.PercentToNext != 100 {
		t.Fatalf("top progress: %+v", p)
	}
}

func TestPoints(t *testing.T) {
	r := DefaultRules()
	if d, b := r.PointsFor(6); d != 10 || b != 0 {
		t.Fatal("day 6")
	}
	if d, b := r.PointsFor(14); d != 10 || b != 25 {
		t.Fatal("day 14 bonus")
	}
}

func TestValidAlias(t *testing.T) {
	for _, ok := range []string{"Grace", "Ada O.", "faith_walker", "Tobi  22"} {
		if _, err := ValidAlias(ok); err != nil {
			t.Errorf("%q refused: %v", ok, err)
		}
	}
	for _, bad := range []string{"a", "x@y.com", "08031234567", "Admin Joe", "  ", "<script>"} {
		if _, err := ValidAlias(bad); err == nil {
			t.Errorf("%q accepted", bad)
		}
	}
}
