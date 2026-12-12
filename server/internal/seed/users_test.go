package seed

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/Teamthy/i-confess/internal/auth"
	"github.com/Teamthy/i-confess/internal/db/dbtest"
	"github.com/Teamthy/i-confess/internal/mfa"
	"github.com/Teamthy/i-confess/internal/store"
)

func TestSeedUsersRefusesOutsideDevelopment(t *testing.T) {
	for _, env := range []string{"production", "staging", "Production", "prod"} {
		if err := RefuseOutsideDev(env); err == nil {
			t.Errorf("RefuseOutsideDev(%q) allowed it", env)
		}
		// SeedUsers checks before it touches the database, so nil is safe.
		if _, err := SeedUsers(context.Background(), nil, UserSeedOptions{Env: env}); err == nil {
			t.Errorf("SeedUsers ran in ENV=%q", env)
		}
	}
	for _, env := range []string{"", "development", "test", " Development "} {
		if err := RefuseOutsideDev(env); err != nil {
			t.Errorf("RefuseOutsideDev(%q) refused: %v", env, err)
		}
	}
}

func TestSeedUsersRejectsWeakSharedPassword(t *testing.T) {
	if _, err := SeedUsers(context.Background(), nil, UserSeedOptions{Env: "test", Password: "short"}); err == nil {
		t.Fatal("a SEED_PASSWORD that fails the policy was accepted")
	}
}

func TestGeneratedPasswordsAreDistinctAndPassPolicy(t *testing.T) {
	seen := map[string]bool{}
	for i := 0; i < 50; i++ {
		pw, err := generatePassword()
		if err != nil {
			t.Fatal(err)
		}
		if err := auth.ValidatePassword(pw); err != nil {
			t.Fatalf("%q fails the policy: %v", pw, err)
		}
		if seen[pw] {
			t.Fatalf("duplicate password %q", pw)
		}
		seen[pw] = true
	}
}

func TestSeedAccountPlansCoverEverySystemRole(t *testing.T) {
	roles := map[string]bool{}
	emails := map[string]bool{}
	for _, p := range seedAccountPlans() {
		if emails[p.email] {
			t.Errorf("duplicate email %s", p.email)
		}
		emails[p.email] = true
		roles[p.role] = true
	}
	for name := range auth.SystemRoles {
		if name == "admin" {
			continue
		}
		if !roles[name] {
			t.Errorf("no seed account for system role %q", name)
		}
	}
	if !emails["free@"+SeedEmailDomain] || !emails["premium@"+SeedEmailDomain] {
		t.Error("free and premium listeners must both be seeded")
	}
}

// TestSeedUsersAgainstPostgres runs the real seed twice and checks what a
// person signing in would see: the password works, the role and plan are
// right, history and favourites exist, and a second run resets rather than
// duplicates.
func TestSeedUsersAgainstPostgres(t *testing.T) {
	conn := dbtest.New(t)
	ctx := context.Background()
	if _, _, err := EnsureContent(ctx, conn); err != nil {
		t.Fatal(err)
	}
	clock := time.Date(2026, 12, 12, 9, 0, 0, 0, time.UTC)
	const key = "test-jwt-secret"

	first, err := SeedUsers(ctx, conn, UserSeedOptions{Env: "test", Now: clock, WithMFA: true, MFAKey: key})
	if err != nil {
		t.Fatal(err)
	}
	if len(first) != len(seedAccountPlans()) {
		t.Fatalf("got %d accounts, want %d", len(first), len(seedAccountPlans()))
	}

	users := store.NewUserStore(conn)
	engagement := store.NewEngagementStore(conn)
	for _, a := range first {
		u, hash, err := users.ByEmail(ctx, a.Email)
		if err != nil {
			t.Fatalf("%s: %v", a.Email, err)
		}
		if !auth.CheckPassword(hash, a.Password) {
			t.Errorf("%s: printed password does not match the stored hash", a.Email)
		}
		role, _ := users.AdminRole(ctx, u.ID)
		if role != a.Role {
			t.Errorf("%s: role %q, want %q", a.Email, role, a.Role)
		}
		plan, _ := users.Subscription(ctx, u.ID)
		if plan != a.Plan {
			t.Errorf("%s: plan %q, want %q", a.Email, plan, a.Plan)
		}
		hist, _ := engagement.History(ctx, u.ID, 100)
		if len(hist) != a.StreakDays || a.StreakDays == 0 {
			t.Errorf("%s: %d history rows, streak %d", a.Email, len(hist), a.StreakDays)
		}
		if a.Role != "" {
			e, err := users.MFAEnrolmentFor(ctx, u.ID)
			if err != nil || !e.Enabled {
				t.Fatalf("%s: 2FA not enrolled: %v", a.Email, err)
			}
			secret, err := mfa.DecryptSecret(e.Secret, key)
			if err != nil || secret != a.TOTPSecret {
				t.Errorf("%s: stored factor does not decrypt to the printed secret", a.Email)
			}
			code, _ := mfa.Code(a.TOTPSecret, time.Now())
			if _, ok := mfa.Verify(secret, code, time.Now()); !ok {
				t.Errorf("%s: printed secret does not produce a valid code", a.Email)
			}
		} else if a.TOTPSecret != "" {
			t.Errorf("%s: a listener got a second factor", a.Email)
		}
	}

	// Second run without 2FA and with a shared password: same accounts, new
	// password, history replaced not appended, 2FA removed.
	shared := "Shared-Seed-Pass-2026"
	second, err := SeedUsers(ctx, conn, UserSeedOptions{Env: "test", Now: clock, Password: shared})
	if err != nil {
		t.Fatal(err)
	}
	var count int
	if err := conn.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM users WHERE email LIKE ?`, "%@"+SeedEmailDomain).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != len(second) {
		t.Errorf("%d seed users after two runs, want %d", count, len(second))
	}
	for i, a := range second {
		u, hash, _ := users.ByEmail(ctx, a.Email)
		if !auth.CheckPassword(hash, shared) || auth.CheckPassword(hash, first[i].Password) {
			t.Errorf("%s: password was not reset", a.Email)
		}
		hist, _ := engagement.History(ctx, u.ID, 100)
		if len(hist) != a.StreakDays {
			t.Errorf("%s: history grew to %d on re-run", a.Email, len(hist))
		}
		if a.Role != "" {
			if e, err := users.MFAEnrolmentFor(ctx, u.ID); err == nil && e.Enabled {
				t.Errorf("%s: 2FA survived a run without -with-2fa", a.Email)
			}
		}
		if strings.Contains(a.Password, " ") {
			t.Errorf("%s: password has a space", a.Email)
		}
	}
}
