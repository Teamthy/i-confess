package api

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/Teamthy/i-confess/internal/auth"
	"github.com/Teamthy/i-confess/internal/mfa"
	"github.com/Teamthy/i-confess/internal/store"
)

// createAdminWithPassword makes an account that signs in with a password and
// holds the given admin role.
func createAdminWithPassword(t *testing.T, m *mfaHarness, email, role string) string {
	t.Helper()
	users := store.NewUserStore(m.db)
	hash, err := auth.HashPassword("test-passphrase-2026")
	if err != nil {
		t.Fatal(err)
	}
	u, err := users.Create(context.Background(), email, hash, "Admin", "UTC")
	if err != nil {
		t.Fatal(err)
	}
	if err := users.SetAdminRole(context.Background(), u.ID, role); err != nil {
		t.Fatal(err)
	}
	return u.ID
}

// With admin MFA required (the production default), an admin who never
// enrolled is told so at sign-in, refused by admin routes, and let in only
// after enrolling and signing in again with a code. This is the path the web
// console now walks.
func TestAdminMFARequiredEnrolmentPath(t *testing.T) {
	m := newMFAHarness(t)
	m.h.SetAdminMFARequired(true)
	createAdminWithPassword(t, m, "owner@test.com", auth.RoleSuperAdmin)

	code, out := m.do("POST", "/auth/login", "", map[string]string{"email": "owner@test.com", "password": "test-passphrase-2026"})
	if code != http.StatusOK || out["token"] == nil {
		t.Fatalf("login = %d %v", code, out)
	}
	if out["mfa_enrolment_required"] != true || out["mfa_verified"] != false {
		t.Fatalf("login did not flag missing enrolment: %v", out)
	}
	tok := out["token"].(string)

	if code, out := m.do("GET", "/admin/stats", tok, nil); code != http.StatusForbidden || out["code"] != "AUTH_MFA_REQUIRED" {
		t.Fatalf("admin route without a factor = %d %v, want 403 AUTH_MFA_REQUIRED", code, out)
	}
	if code, out := m.do("GET", "/admin/me", tok, nil); code != http.StatusOK || out["access"] != "mfa_enrol" {
		t.Fatalf("/admin/me = %d %v, want access mfa_enrol", code, out)
	}

	// Enrol from the same (unverified) session: that is a user route.
	code, begin := m.do("POST", "/auth/mfa/begin", tok, nil)
	if code != http.StatusOK {
		t.Fatalf("begin = %d %v", code, begin)
	}
	secret := begin["secret"].(string)
	now, _ := mfa.Code(secret, time.Now())
	if code, out := m.do("POST", "/auth/mfa/confirm", tok, map[string]string{"code": now}); code != http.StatusOK {
		t.Fatalf("confirm = %d %v", code, out)
	}

	// Enrolling without the password does not upgrade the session it ran in:
	// someone holding a stolen password-only session must still know the
	// password. (With the password, see admin_2fa_test.go.)
	if code, _ := m.do("GET", "/admin/stats", tok, nil); code != http.StatusForbidden {
		t.Fatalf("enrolment upgraded the old session: %d", code)
	}
	if _, out := m.do("GET", "/admin/me", tok, nil); out["access"] != "mfa_signin" {
		t.Fatalf("/admin/me after enrol = %v, want mfa_signin", out["access"])
	}

	next, _ := mfa.Code(secret, time.Now().Add(30*time.Second))
	code, out = m.do("POST", "/auth/login", "", map[string]string{"email": "owner@test.com", "password": "test-passphrase-2026", "code": next})
	if code != http.StatusOK || out["mfa_verified"] != true {
		t.Fatalf("login with code = %d %v", code, out)
	}
	tok = out["token"].(string)
	if code, out := m.do("GET", "/admin/stats", tok, nil); code != http.StatusOK {
		t.Fatalf("admin route after code sign-in = %d %v", code, out)
	}
	if _, out := m.do("GET", "/admin/me", tok, nil); out["access"] != "granted" || out["super_admin"] != true {
		t.Fatalf("/admin/me after code sign-in = %v", out)
	}
}

// Without the requirement (development and test), nothing changes for an
// account with no factor: its session is verified because there is nothing
// to satisfy.
func TestAdminMFANotRequiredKeepsDevBehaviour(t *testing.T) {
	m := newMFAHarness(t)
	createAdminWithPassword(t, m, "dev@test.com", auth.RoleSuperAdmin)
	code, out := m.do("POST", "/auth/login", "", map[string]string{"email": "dev@test.com", "password": "test-passphrase-2026"})
	if code != http.StatusOK || out["mfa_verified"] != true {
		t.Fatalf("login = %d %v", code, out)
	}
	if code, _ := m.do("GET", "/admin/stats", out["token"].(string), nil); code != http.StatusOK {
		t.Fatalf("admin route = %d, want 200", code)
	}
}

func TestAdminMeForListener(t *testing.T) {
	m := newMFAHarness(t)
	code, out := m.do("POST", "/auth/register", "", map[string]string{"email": "listener@test.com", "password": "Correct-Horse-Battery-9", "name": "L"})
	if code != http.StatusOK && code != http.StatusCreated {
		t.Fatalf("register = %d %v", code, out)
	}
	code, me := m.do("GET", "/admin/me", out["token"].(string), nil)
	if code != http.StatusOK || me["access"] != "no_role" {
		t.Fatalf("/admin/me for a listener = %d %v", code, me)
	}
	if code, _ := m.do("GET", "/admin/me", "", nil); code != http.StatusUnauthorized {
		t.Fatalf("/admin/me without a token = %d, want 401", code)
	}
}

func TestOpsOverviewAndFlags(t *testing.T) {
	m := newMFAHarness(t)
	tok, _ := m.issueAdminSession(t, auth.RoleSuperAdmin, true)

	code, out := m.do("GET", "/admin/ops/overview", tok, nil)
	if code != http.StatusOK {
		t.Fatalf("overview = %d %v", code, out)
	}
	for _, k := range []string{"status", "build", "process", "dependencies", "queue", "errors", "rate_limits", "flags"} {
		if _, ok := out[k]; !ok {
			t.Errorf("overview is missing %q", k)
		}
	}
	if out["build"].(map[string]any)["go_version"] == "" {
		t.Error("build has no go_version")
	}

	code, out = m.do("PUT", "/admin/ops/flags/community", tok, map[string]any{"enabled": true})
	if code != http.StatusOK {
		t.Fatalf("set flag = %d %v", code, out)
	}
	var found bool
	for _, f := range out["flags"].([]any) {
		row := f.(map[string]any)
		if row["key"] == "community" {
			found = true
			if row["enabled"] != true || row["pending_restart"] != true || row["live"] != false {
				t.Errorf("community after save = %v; want enabled, pending restart, not live", row)
			}
		}
	}
	if !found {
		t.Fatal("community flag not listed")
	}
	if code, _ := m.do("PUT", "/admin/ops/flags/no_such_flag", tok, map[string]any{"enabled": true}); code != http.StatusNotFound {
		t.Errorf("unknown flag = %d, want 404", code)
	}
	if code, _ := m.do("PUT", "/admin/ops/flags/community", tok, map[string]any{"enabled": true, "rollout_percent": 140}); code != http.StatusBadRequest {
		t.Errorf("rollout 140 = %d, want 400", code)
	}
}

func TestOpsFlagWriteIsSuperAdminOnly(t *testing.T) {
	m := newMFAHarness(t)
	tok, _ := m.issueAdminSession(t, auth.RoleAuditor, true)
	if code, _ := m.do("GET", "/admin/ops/overview", tok, nil); code != http.StatusOK {
		t.Fatalf("auditor overview = %d, want 200", code)
	}
	if code, _ := m.do("PUT", "/admin/ops/flags/community", tok, map[string]any{"enabled": true}); code != http.StatusForbidden {
		t.Fatalf("auditor flag write = %d, want 403", code)
	}
}

func TestErrorRingKeepsNewestFirst(t *testing.T) {
	r := newErrorRing(3)
	for i := 1; i <= 5; i++ {
		r.add(errorEntry{Status: 500 + i})
	}
	got, total := r.snapshot()
	if total != 5 || len(got) != 3 {
		t.Fatalf("total=%d len=%d", total, len(got))
	}
	if got[0].Status != 505 || got[2].Status != 503 {
		t.Fatalf("order = %v", got)
	}
}
