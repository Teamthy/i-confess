package api

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/Teamthy/i-confess/internal/consistency"
	"github.com/Teamthy/i-confess/internal/store"
)

// consistencyHarness drives the engine through the public API with a fake
// clock, the way a listener would over several days.
type consistencyHarness struct {
	*billingHarness
	clock time.Time
}

func newConsistencyHarness(t *testing.T) *consistencyHarness {
	b := newBillingHarness(t)
	c := &consistencyHarness{billingHarness: b, clock: time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)}
	prev := consistencyNow
	consistencyNow = func() time.Time { return c.clock }
	t.Cleanup(func() { consistencyNow = prev })
	ctx := context.Background()
	for _, cat := range []struct{ id, slug, name string }{{"cat-faith", "faith", "Faith"}, {"cat-healing", "healing", "Healing"}} {
		if _, err := b.db.ExecContext(ctx,
			`INSERT INTO categories (id,name,slug,description,icon,premium,status,sort_order,created_at,updated_at)
			 VALUES (?,?,?,'d','i',0,'published',1,'2026-01-01','2026-01-01')`, cat.id, cat.name, cat.slug); err != nil {
			t.Fatal(err)
		}
		if _, err := b.db.ExecContext(ctx,
			`INSERT INTO confessions (id,category_id,title,short_text,intensity,language,status,author,version,created_at,updated_at)
			 VALUES (?,?,?,'short',1,'en','published','test',1,'2026-01-01','2026-01-01')`, "conf-"+cat.slug, cat.id, cat.name+" confession"); err != nil {
			t.Fatal(err)
		}
	}
	return c
}

func (c *consistencyHarness) verified(t *testing.T, email string) (string, string) {
	t.Helper()
	tok, id := c.listener(t, email)
	if _, err := c.db.ExecContext(context.Background(), `UPDATE users SET email_verified = 1 WHERE id = ?`, id); err != nil {
		t.Fatal(err)
	}
	return tok, id
}

func (c *consistencyHarness) listen(t *testing.T, tok, confession string, seconds int) {
	t.Helper()
	code, body := c.do(http.MethodPost, "/me/history", tok, map[string]any{"confession_id": confession, "duration_seconds": seconds, "completed": true})
	if code != http.StatusCreated {
		t.Fatalf("record playback = %d %v", code, body)
	}
}

func (c *consistencyHarness) me(t *testing.T, tok string) map[string]any {
	t.Helper()
	code, body := c.do(http.MethodGet, "/v1/me/consistency", tok, nil)
	if code != http.StatusOK {
		t.Fatalf("me/consistency = %d %v", code, body)
	}
	return body
}

func num(v any) int {
	f, _ := v.(float64)
	return int(f)
}

func TestConsistencyStreakRankAndPoints(t *testing.T) {
	c := newConsistencyHarness(t)
	tok, _ := c.verified(t, "streak@test.com")

	// Below the daily minimum (120 s): the day does not count yet.
	c.listen(t, tok, "conf-faith", 60)
	me := c.me(t, tok)
	if st := me["streak"].(map[string]any); num(st["streak"]) != 0 {
		t.Fatalf("partial day counted: %v", st)
	}
	// Reaching it qualifies the day: first rank, daily points + rank points.
	c.listen(t, tok, "conf-faith", 90)
	me = c.me(t, tok)
	if num(me["streak"].(map[string]any)["streak"]) != 1 || me["rank"].(map[string]any)["slug"] != "seeker" {
		t.Fatalf("day 1: %v", me)
	}
	if pts := me["points"].(map[string]any); num(pts["balance"]) != 10+10 {
		t.Fatalf("day 1 points = %v", pts)
	}
	// Day 2 and 3: Listener (3 days).
	for i := 1; i <= 2; i++ {
		c.clock = c.clock.AddDate(0, 0, 1)
		c.listen(t, tok, "conf-healing", 300)
	}
	me = c.me(t, tok)
	if num(me["streak"].(map[string]any)["streak"]) != 3 || me["rank"].(map[string]any)["slug"] != "listener" {
		t.Fatalf("day 3: %v", me["rank"])
	}
	prog := me["progress"].(map[string]any)
	if num(prog["days_to_next"]) != 4 || prog["next"].(map[string]any)["slug"] != "believer" {
		t.Fatalf("progress: %v", prog)
	}
	ladder := me["ladder"].([]any)
	if len(ladder) != 13 || ladder[1].(map[string]any)["reached"] != true || ladder[2].(map[string]any)["reached"] != false {
		t.Fatalf("ladder: %v", ladder[:3])
	}

	// Miss a day: a freeze covers it, the streak survives and the gap is frozen.
	c.clock = c.clock.AddDate(0, 0, 2)
	c.listen(t, tok, "conf-faith", 300)
	me = c.me(t, tok)
	if num(me["streak"].(map[string]any)["streak"]) != 4 {
		t.Fatalf("after freeze: %v", me["streak"])
	}
	frozen := 0
	for _, d := range me["calendar"].([]any) {
		if d.(map[string]any)["status"] == "frozen" {
			frozen++
		}
	}
	if frozen != 1 || num(me["freezes"].(map[string]any)["available"]) != 1 {
		t.Fatalf("frozen days = %d, freezes = %v", frozen, me["freezes"])
	}
}

func TestConsistencyRefusesUnverifiedPractice(t *testing.T) {
	c := newConsistencyHarness(t)
	tok, _ := c.verified(t, "gamer@test.com")
	// Unknown confession, skipped listens and zero durations credit nothing.
	c.listen(t, tok, "conf-does-not-exist", 600)
	code, _ := c.do(http.MethodPost, "/me/history", tok, map[string]any{"confession_id": "conf-faith", "duration_seconds": 600, "skipped": true})
	if code != http.StatusCreated {
		t.Fatal(code)
	}
	if me := c.me(t, tok); num(me["today"].(map[string]any)["seconds"]) != 0 {
		t.Fatalf("unverified listens credited: %v", me["today"])
	}
	// An absurd duration is capped per listen (45 min) and per day (4 h).
	for i := 0; i < 8; i++ {
		c.listen(t, tok, "conf-faith", 1_000_000)
	}
	if s := num(c.me(t, tok)["today"].(map[string]any)["seconds"]); s != 4*3600 {
		t.Fatalf("credited seconds = %d, want the 4 h cap", s)
	}
	// One counted day earns its points once, however many listens follow.
	if pts := num(c.me(t, tok)["points"].(map[string]any)["earned"]); pts != 20 {
		t.Fatalf("points after many listens = %d", pts)
	}
}

func TestConsistencyLeaderboardIsOptInAndPrivate(t *testing.T) {
	c := newConsistencyHarness(t)
	tokA, _ := c.verified(t, "ada@test.com")
	tokB, _ := c.verified(t, "bayo@test.com")
	tokC, _ := c.listener(t, "unverified@test.com") // email never verified
	for day := 0; day < 4; day++ {
		for _, tok := range []string{tokA, tokB, tokC} {
			c.listen(t, tok, "conf-faith", 300)
		}
		c.listen(t, tokA, "conf-healing", 300)
		c.clock = c.clock.AddDate(0, 0, 1)
	}
	c.clock = c.clock.AddDate(0, 0, -1) // still "today" for the last listen

	// Nobody opted in: empty board, but each caller sees their own number.
	code, body := c.do(http.MethodGet, "/v1/consistency/leaderboard", tokA, nil)
	if code != http.StatusOK || len(body["entries"].([]any)) != 0 || num(body["me"].(map[string]any)["value"]) != 4 {
		t.Fatalf("board before opt-in = %d %v", code, body)
	}
	// Aliases are validated and unique.
	if code, _ := c.do(http.MethodPut, "/v1/me/consistency/leaderboard", tokA, map[string]any{"opt_in": true, "alias": "ada@test.com"}); code != http.StatusBadRequest {
		t.Fatalf("email alias = %d", code)
	}
	for _, x := range []struct {
		tok, alias string
		cats       bool
	}{{tokA, "Grace A", true}, {tokB, "Faith Walker", false}, {tokC, "Unverified One", true}} {
		if code, body := c.do(http.MethodPut, "/v1/me/consistency/leaderboard", x.tok, map[string]any{"opt_in": true, "alias": x.alias, "category_boards": x.cats}); code != http.StatusOK {
			t.Fatalf("opt in %s = %d %v", x.alias, code, body)
		}
	}
	if code, _ := c.do(http.MethodPut, "/v1/me/consistency/leaderboard", tokB, map[string]any{"opt_in": true, "alias": "grace a"}); code != http.StatusConflict {
		t.Fatalf("duplicate alias = %d", code)
	}

	rec := c.request(http.MethodGet, "/v1/consistency/leaderboard?metric=streak", tokB)
	raw := rec.Body.String()
	for _, leak := range []string{"@test.com", "user_id", "conf-", "Faith confession"} {
		if strings.Contains(raw, leak) {
			t.Fatalf("leaderboard leaks %q: %s", leak, raw)
		}
	}
	var board struct {
		Entries []map[string]any `json:"entries"`
		Me      map[string]any   `json:"me"`
	}
	_ = json.Unmarshal([]byte(raw), &board)
	if len(board.Entries) != 2 || board.Me["listed"] != true {
		t.Fatalf("streak board = %s", raw)
	}
	for _, e := range board.Entries {
		if e["alias"] == "Unverified One" {
			t.Fatal("unverified account listed")
		}
	}

	// Category board: needs the second opt-in. B opted out of category boards.
	code, body = c.do(http.MethodGet, "/v1/consistency/leaderboard?category=healing", tokB, nil)
	entries := body["entries"].([]any)
	if code != http.StatusOK || len(entries) != 1 || entries[0].(map[string]any)["alias"] != "Grace A" {
		t.Fatalf("healing board = %d %v", code, body)
	}
	code, body = c.do(http.MethodGet, "/v1/consistency/leaderboard?category=faith", tokA, nil)
	if code != http.StatusOK || len(body["entries"].([]any)) != 1 {
		t.Fatalf("faith board = %d %v", code, body)
	}
}

func (c *consistencyHarness) request(method, path, tok string) *struct{ Body *strings.Builder } {
	_, body := c.do(method, path, tok, nil)
	b, _ := json.Marshal(body)
	sb := &strings.Builder{}
	sb.Write(b)
	return &struct{ Body *strings.Builder }{Body: sb}
}

func TestConsistencyRewardsPremiumDaysAndVoices(t *testing.T) {
	c := newConsistencyHarness(t)
	admin, _ := c.issueAdminSession(t, "super_admin", true)
	tiers := consistency.DefaultTiers()
	tiers[0].Perks = []consistency.Perk{{Key: consistency.PerkPremiumDays, Amount: 7}, {Key: consistency.PerkPremiumVoices}}
	tiers[0].Gifts = []string{"Welcome card"}
	if code, body := c.do(http.MethodPut, "/v1/admin/consistency/tiers", admin, map[string]any{"tiers": tiers}); code != http.StatusOK {
		t.Fatalf("save tiers = %d %v", code, body)
	}

	// A free listener reaches rank 1: seven days of Premium and premium voices.
	tok, _ := c.verified(t, "free@test.com")
	c.listen(t, tok, "conf-faith", 300)
	_, ent := c.do(http.MethodGet, "/v1/entitlements", tok, nil)
	if ent["plan"] != "premium" || ent["premium_voices"] != true {
		t.Fatalf("entitlements after rank 1 = %v", ent)
	}
	_, sub := c.do(http.MethodGet, "/v1/subscription", tok, nil)
	if sub["provider"] != "admin" {
		t.Fatalf("subscription = %v", sub)
	}

	// A paying listener is never touched: the days become points.
	payTok, payID := c.verified(t, "payer@test.com")
	ends := time.Now().UTC().AddDate(0, 1, 0).Format(time.RFC3339)
	if _, err := c.db.ExecContext(context.Background(),
		`UPDATE subscriptions SET plan='premium', status='active', ends_at=?, provider='paystack' WHERE user_id=?`, ends, payID); err != nil {
		t.Fatal(err)
	}
	c.listen(t, payTok, "conf-faith", 300)
	_, sub = c.do(http.MethodGet, "/v1/subscription", payTok, nil)
	if sub["provider"] != "paystack" {
		t.Fatalf("paid subscription overwritten: %v", sub)
	}
	me := c.me(t, payTok)
	if num(me["points"].(map[string]any)["earned"]) != 10+10+7*premiumDayPoints {
		t.Fatalf("payer points = %v", me["points"])
	}

	// The gift waits for the team; support can mark it sent.
	code, body := c.do(http.MethodGet, "/v1/admin/consistency/gifts", admin, nil)
	gifts := body["gifts"].([]any)
	if code != http.StatusOK || len(gifts) != 2 {
		t.Fatalf("gifts = %d %v", code, body)
	}
	id := gifts[0].(map[string]any)["id"].(string)
	if code, _ := c.do(http.MethodPost, "/v1/admin/consistency/gifts/"+id+"/fulfil", admin, map[string]any{"note": "posted"}); code != http.StatusOK {
		t.Fatalf("fulfil = %d", code)
	}
	if code, _ := c.do(http.MethodPost, "/v1/admin/consistency/gifts/"+id+"/fulfil", admin, map[string]any{}); code != http.StatusNotFound {
		t.Fatalf("second fulfil = %d", code)
	}
	// A second counted day does not grant rank 1 again.
	c.clock = c.clock.AddDate(0, 0, 1)
	c.listen(t, tok, "conf-faith", 300)
	rewards, _ := store.NewConsistencyStore(c.db).Rewards(context.Background(), mustUserID(t, c, "free@test.com"))
	gift := 0
	for _, rw := range rewards {
		if rw.Kind == store.RewardGift {
			gift++
		}
	}
	if gift != 1 {
		t.Fatalf("gift granted %d times", gift)
	}
}

func mustUserID(t *testing.T, c *consistencyHarness, email string) string {
	t.Helper()
	var id string
	if err := c.db.QueryRowContext(context.Background(), `SELECT id FROM users WHERE email = ?`, email).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

func TestConsistencyAdminRolesAndValidation(t *testing.T) {
	c := newConsistencyHarness(t)
	support, _ := c.issueAdminSession(t, "support_admin", true)
	if code, _ := c.do(http.MethodGet, "/v1/admin/consistency", support, nil); code != http.StatusOK {
		t.Fatalf("support read = %d", code)
	}
	rules := consistency.DefaultRules()
	if code, _ := c.do(http.MethodPut, "/v1/admin/consistency/rules", support, rules); code != http.StatusForbidden {
		t.Fatalf("support write rules = %d, want 403", code)
	}
	tok, uid := c.verified(t, "flag@test.com")
	c.listen(t, tok, "conf-faith", 300)
	if code, _ := c.do(http.MethodPost, "/v1/admin/consistency/profiles/"+uid+"/moderate", support, map[string]any{"hidden": true}); code != http.StatusBadRequest {
		t.Fatalf("moderate without reason = %d", code)
	}
	code, body := c.do(http.MethodPost, "/v1/admin/consistency/profiles/"+uid+"/moderate", support, map[string]any{"hidden": true, "reset_streak": true, "reason": "test"})
	if code != http.StatusOK || body["hidden"] != true || num(body["current_streak"]) != 0 {
		t.Fatalf("moderate = %d %v", code, body)
	}
	if code, _ := c.do(http.MethodGet, "/v1/admin/consistency", tok, nil); code != http.StatusForbidden && code != http.StatusUnauthorized {
		t.Fatalf("listener admin read = %d", code)
	}
}

func TestConsistencyRulesValidationAndFlagging(t *testing.T) {
	c := newConsistencyHarness(t)
	admin, _ := c.issueAdminSession(t, "super_admin", true)
	bad := consistency.DefaultRules()
	bad.MinSecondsPerDay = 1
	if code, _ := c.do(http.MethodPut, "/v1/admin/consistency/rules", admin, bad); code != http.StatusBadRequest {
		t.Fatalf("bad rules = %d", code)
	}
	r := consistency.DefaultRules()
	r.FlagListensPerDay = 20
	if code, body := c.do(http.MethodPut, "/v1/admin/consistency/rules", admin, r); code != http.StatusOK {
		t.Fatalf("save rules = %d %v", code, body)
	}
	tok, _ := c.verified(t, "bot@test.com")
	for i := 0; i < 21; i++ {
		c.listen(t, tok, "conf-faith", 60)
	}
	code, body := c.do(http.MethodGet, "/v1/admin/consistency/profiles?filter=flagged", admin, nil)
	if code != http.StatusOK || len(body["profiles"].([]any)) != 1 {
		t.Fatalf("flagged = %d %v", code, body)
	}
	if me := c.me(t, tok); me["leaderboard"].(map[string]any)["hidden"] != true {
		t.Fatalf("flagged listener not told they are off the boards: %v", me["leaderboard"])
	}
}

// A completed session credits what was heard (completed items), capped by the
// time since playback started. Start-then-complete claims nothing.
func TestConsistencySessionCompletionCreditsHeardTime(t *testing.T) {
	f := newAudioFixture(t)
	ctx := context.Background()

	_, quick := f.createSession(t, f.freeTok, f.voiceStd, 180)
	if code, out := f.call(t, "POST", "/sessions/"+quick.ID+"/start", f.freeTok, nil); code != http.StatusOK {
		t.Fatalf("start: %d %v", code, out)
	}
	code, out := f.call(t, "POST", "/sessions/"+quick.ID+"/complete", f.freeTok, nil)
	if code != http.StatusOK {
		t.Fatalf("complete: %d %v", code, out)
	}
	if c, _ := out["consistency"].(map[string]any); c != nil && c["qualified"] == true {
		t.Fatalf("instant completion qualified a day: %v", c)
	}

	_, sess := f.createSession(t, f.freeTok, f.voiceStd, 600)
	if code, out := f.call(t, "POST", "/sessions/"+sess.ID+"/start", f.freeTok, nil); code != http.StatusOK {
		t.Fatalf("start: %d %v", code, out)
	}
	// Pretend the listener has been playing for an hour.
	if _, err := f.db.ExecContext(ctx, `UPDATE sessions SET started_at = ? WHERE id = ?`,
		time.Now().UTC().Add(-time.Hour).Format(time.RFC3339), sess.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := f.db.ExecContext(ctx, `UPDATE session_items SET status = 'COMPLETED' WHERE session_id = ?`, sess.ID); err != nil {
		t.Fatal(err)
	}
	code, out = f.call(t, "POST", "/sessions/"+sess.ID+"/complete", f.freeTok, nil)
	if code != http.StatusOK {
		t.Fatalf("complete: %d %v", code, out)
	}
	c, _ := out["consistency"].(map[string]any)
	if c == nil || c["qualified"] != true || num(c["streak"]) != 1 {
		t.Fatalf("completed session did not count: %v", out["consistency"])
	}
}
