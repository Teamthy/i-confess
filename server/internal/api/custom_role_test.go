package api

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Teamthy/i-confess/internal/auth"
	"github.com/Teamthy/i-confess/internal/db/dbtest"
)

// TestCustomRoleRulebook holds levelPermissions to the rules its comment
// states, against the live route table.
func TestCustomRoleRulebook(t *testing.T) {
	h := NewHandler(Config{JWTSecret: "test-secret-value", TokenTTL: "24h"}, dbtest.New(t))
	h.BuildEngine()
	h.Routes()

	used := map[string]bool{}
	writes := map[string]bool{}
	for _, r := range h.RouteTable() {
		level := strings.ToLower(strings.TrimSpace(r.Auth))
		if level == "" || level == AuthPublic || level == AuthUser {
			continue
		}
		used[level] = true
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			writes[level] = true
		}
	}

	if rule := levelRule(AuthAdmin); len(rule.Read)+len(rule.Write) != 0 {
		t.Fatalf("the super-admin level admits custom roles: %+v", rule)
	}
	for level := range used {
		if level == AuthAdmin {
			continue
		}
		rule := levelRule(level)
		if len(rule.Read) == 0 || len(rule.Write) == 0 {
			t.Errorf("level %q has no custom-role permissions", level)
			continue
		}
		for _, role := range rule.Roles {
			if !auth.GrantsAny(auth.GetPermissionsForRole(role), rule.Read) {
				t.Errorf("level %q names %s, which does not hold its read permission %v", level, role, rule.Read)
			}
		}
		if writes[level] {
			holder := false
			for _, role := range rule.Roles {
				holder = holder || auth.GrantsAny(auth.GetPermissionsForRole(role), rule.Write)
			}
			if !holder {
				t.Errorf("level %q: no role it names holds its write permission %v", level, rule.Write)
			}
		}
	}
	for level := range levelPermissions {
		if !used[level] {
			t.Errorf("levelPermissions has %q, which no route declares", level)
		}
	}
}

// TestRouteRefusesALevelMissingFromTheRulebook: a new role level must say
// what a custom role needs, or the server does not start.
func TestRouteRefusesALevelMissingFromTheRulebook(t *testing.T) {
	h := &Handler{routes: &routeRecorder{}}
	defer func() {
		if recover() == nil {
			t.Fatal("a role level with no rulebook entry was accepted")
		}
	}()
	h.route(http.NewServeMux(), "GET /admin/x", "auditor,moderator", "admin", "x", nil, func(http.ResponseWriter, *http.Request) {})
}

// TestCustomRoleOpensExactlyWhatItGrants sweeps every role-level route with
// an account whose only admin access is a custom role, and checks the role
// check admits it exactly where its permissions meet the rulebook.
func TestCustomRoleOpensExactlyWhatItGrants(t *testing.T) {
	dbConn := dbtest.New(t)
	defer dbConn.Close()

	h := NewHandler(Config{JWTSecret: "test-secret-value", TokenTTL: "24h"}, dbConn)
	h.SetLimiter(allowAllRateLimiter{})
	h.BuildEngine()
	srv := httptest.NewServer(h.Routes())
	defer srv.Close()
	ctx := context.Background()

	granted := []string{string(auth.PermModerationRead), string(auth.PermModerationDecide), string(auth.PermUserRead)}
	if _, err := h.rbac.CreateCustomRole(ctx, "moderation_desk", "Moderation desk", "", granted, "test"); err != nil {
		t.Fatal(err)
	}
	const email = "desk@example.com"
	registerAndSignIn(t, srv, email, "a-strong-enough-passphrase")
	uid := userIDForEmail(t, h, email)
	if err := h.rbac.AssignRole(ctx, uid, "moderation_desk", "test"); err != nil {
		t.Fatal(err)
	}
	tok := signIn(t, srv, email, "a-strong-enough-passphrase")

	perms := make([]auth.Permission, len(granted))
	for i, p := range granted {
		perms[i] = auth.Permission(p)
	}

	admittedCount, checked := 0, 0
	for _, r := range h.RouteTable() {
		level := strings.ToLower(strings.TrimSpace(r.Auth))
		if level == "" || level == AuthPublic || level == AuthUser || strings.HasPrefix(r.Path, "/v1/") {
			continue
		}
		want := level != AuthAdmin && auth.GrantsAny(perms, levelRule(level).Needs(r.Method))
		status, body := doRequest(t, srv, r.Method, fillPathParams(r.Path), tok, "")
		refused := status == http.StatusForbidden && strings.Contains(body, "AUTH_INSUFFICIENT_PERMISSION")
		switch {
		case want && refused:
			t.Errorf("%s %s (%s): custom role with %v was refused", r.Method, r.Path, r.Auth, granted)
		case !want && !refused:
			t.Errorf("%s %s (%s): custom role with %v got through (%d): %s", r.Method, r.Path, r.Auth, granted, status, truncateBody(body))
		}
		if want {
			admittedCount++
		}
		checked++
	}
	if admittedCount == 0 {
		t.Fatal("the custom role opened nothing; the sweep proves nothing")
	}
	t.Logf("custom role: %d of %d role-level routes open", admittedCount, checked)

	// The console lets the account in, and sign-in routes it there.
	_, body := doRequest(t, srv, http.MethodGet, "/admin/me", tok, "")
	if access, _ := jsonField(body, "access"); access != "granted" {
		t.Fatalf("/admin/me access = %q for a custom role: %s", access, truncateBody(body))
	}
	_, body = doRequest(t, srv, http.MethodPost, "/auth/login", "", fmt.Sprintf(`{"email":%q,"password":"a-strong-enough-passphrase"}`, email))
	if role, _ := jsonField(body, "admin_role"); role != "custom" {
		t.Fatalf("login admin_role = %q, want custom", role)
	}

	// Taking the role away works on the next request, not at token expiry.
	if err := h.rbac.RemoveRole(ctx, uid, "moderation_desk"); err != nil {
		t.Fatal(err)
	}
	status, body := doRequest(t, srv, http.MethodGet, "/admin/moderation/queue", tok, "")
	if status != http.StatusForbidden {
		t.Fatalf("removed custom role still opens the queue (%d): %s", status, truncateBody(body))
	}
}

// TestCustomRoleCannotBecomeSuperAdmin: a hand-edited row holding "*" or an
// unknown permission grants nothing.
func TestCustomRoleCannotBecomeSuperAdmin(t *testing.T) {
	dbConn := dbtest.New(t)
	defer dbConn.Close()

	h := NewHandler(Config{JWTSecret: "test-secret-value", TokenTTL: "24h"}, dbConn)
	h.SetLimiter(allowAllRateLimiter{})
	srv := httptest.NewServer(h.Routes())
	defer srv.Close()
	ctx := context.Background()

	if _, err := h.rbac.CreateCustomRole(ctx, "sneaky", "Sneaky", "", []string{string(auth.PermContentRead)}, "test"); err != nil {
		t.Fatal(err)
	}
	if _, err := dbConn.ExecContext(ctx, `UPDATE rbac_roles SET permissions = ? WHERE name = 'sneaky'`, `["*","user:*x","made:up"]`); err != nil {
		t.Fatal(err)
	}
	registerAndSignIn(t, srv, "sneaky@example.com", "a-strong-enough-passphrase")
	uid := userIDForEmail(t, h, "sneaky@example.com")
	if err := h.rbac.AssignRole(ctx, uid, "sneaky", "test"); err != nil {
		t.Fatal(err)
	}
	if perms, err := h.rbac.CustomPermissions(ctx, uid); err != nil || len(perms) != 0 {
		t.Fatalf("CustomPermissions = %v, %v; want nothing", perms, err)
	}
	tok := signIn(t, srv, "sneaky@example.com", "a-strong-enough-passphrase")
	for _, path := range []string{"/admin/rbac/roles", "/admin/users", "/admin/stats"} {
		if status, body := doRequest(t, srv, http.MethodGet, path, tok, ""); status != http.StatusForbidden {
			t.Errorf("GET %s with a forged custom role: %d %s", path, status, truncateBody(body))
		}
	}
}
