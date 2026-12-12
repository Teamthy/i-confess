package api

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sort"
	"strings"
	"testing"

	"github.com/Teamthy/i-confess/internal/auth"
	"github.com/Teamthy/i-confess/internal/db/dbtest"
)

// TestEveryRoleGetsExactlyItsDeclaredRoutes checks that the level each admin
// route declares is the policy that actually runs, for every built-in role.
//
// Admin routes used to pass their own role wrapper beside a declared level,
// and the two had drifted: a route documented as "support_admin" also
// admitted analytics_admin, one documented as "content_admin" also admitted
// bible_admin and theological_reviewer. Handler.route now refuses a wrapper
// on role-level routes; this sweep proves the result route by route. A role
// named in the level must get past the role check, and every other role must
// be refused by it (super_admin is admitted everywhere by design and is not
// swept).
func TestEveryRoleGetsExactlyItsDeclaredRoutes(t *testing.T) {
	dbConn := dbtest.New(t)
	defer dbConn.Close()

	h := NewHandler(Config{JWTSecret: "test-secret-value", TokenTTL: "24h"}, dbConn)
	h.SetLimiter(allowAllRateLimiter{})
	h.BuildEngine()
	srv := httptest.NewServer(h.Routes())
	defer srv.Close()

	roles := make([]string, 0, len(auth.SystemRoles))
	for name := range auth.SystemRoles {
		if name != auth.RoleSuperAdmin && name != "admin" {
			roles = append(roles, name)
		}
	}
	sort.Strings(roles)

	tokens := map[string]string{}
	for _, role := range roles {
		email := fmt.Sprintf("matrix-%s@example.com", strings.ReplaceAll(role, "_", "-"))
		registerAndSignIn(t, srv, email, "a-strong-enough-passphrase")
		if err := h.users.SetAdminRole(context.Background(), userIDForEmail(t, h, email), role); err != nil {
			t.Fatalf("grant %s: %v", role, err)
		}
		tokens[role] = signIn(t, srv, email, "a-strong-enough-passphrase")
	}

	checked := 0
	for _, r := range h.RouteTable() {
		level := strings.ToLower(strings.TrimSpace(r.Auth))
		if level == "" || level == AuthPublic || level == AuthUser || strings.HasPrefix(r.Path, "/v1/") {
			continue
		}
		allowed := map[string]bool{}
		for _, role := range rolesFor(level) {
			allowed[role] = true
		}
		path := fillPathParams(r.Path)
		for _, role := range roles {
			status, body := doRequest(t, srv, r.Method, path, tokens[role], "")
			refusedByRole := status == http.StatusForbidden && strings.Contains(body, "AUTH_INSUFFICIENT_PERMISSION")
			switch {
			case allowed[role] && refusedByRole:
				t.Errorf("%s %s declares %q but refused %s: %s", r.Method, r.Path, r.Auth, role, truncateBody(body))
			case !allowed[role] && !refusedByRole:
				t.Errorf("%s %s declares %q but let %s through (%d): %s", r.Method, r.Path, r.Auth, role, status, truncateBody(body))
			}
			checked++
		}
	}
	if checked == 0 {
		t.Fatal("swept no role-level routes")
	}
	t.Logf("%d role/route pairs matched their declared level", checked)
}

// TestRoleRouteRefusesItsOwnWrapper pins the guard in Handler.route.
func TestRoleRouteRefusesItsOwnWrapper(t *testing.T) {
	h := &Handler{routes: &routeRecorder{}}
	defer func() {
		if recover() == nil {
			t.Fatal("a role-level route with its own wrapper was accepted")
		}
	}()
	mw := func(next http.Handler) http.Handler { return next }
	h.route(http.NewServeMux(), "GET /admin/x", "support_admin", "admin", "x", mw, func(http.ResponseWriter, *http.Request) {})
}

// TestRoleRouteRefusesAnUnknownRole: a misspelt role would admit only super
// admins and look like a deliberate restriction.
func TestRoleRouteRefusesAnUnknownRole(t *testing.T) {
	h := &Handler{routes: &routeRecorder{}}
	defer func() {
		if recover() == nil {
			t.Fatal("a level naming an unknown role was accepted")
		}
	}()
	h.route(http.NewServeMux(), "GET /admin/x", "voice_manger", "admin", "x", nil, func(http.ResponseWriter, *http.Request) {})
}

// TestLoginTellsTheClientAboutAnAdminRole: the web app lands admins in the
// console from this field. A listener's response must not carry it.
func TestLoginTellsTheClientAboutAnAdminRole(t *testing.T) {
	dbConn := dbtest.New(t)
	defer dbConn.Close()

	h := NewHandler(Config{JWTSecret: "test-secret-value", TokenTTL: "24h"}, dbConn)
	h.SetLimiter(allowAllRateLimiter{})
	srv := httptest.NewServer(h.Routes())
	defer srv.Close()

	login := func(email string) string {
		_, body := doRequest(t, srv, http.MethodPost, "/auth/login", "", fmt.Sprintf(`{"email":%q,"password":"a-strong-enough-passphrase"}`, email))
		return body
	}

	registerAndSignIn(t, srv, "listener@example.com", "a-strong-enough-passphrase")
	if body := login("listener@example.com"); strings.Contains(body, "admin_role") {
		t.Fatalf("listener login carries admin_role: %s", truncateBody(body))
	}

	tok := registerAndSignIn(t, srv, "boss@example.com", "a-strong-enough-passphrase")
	if err := h.users.SetAdminRole(context.Background(), userIDForEmail(t, h, "boss@example.com"), auth.RoleSuperAdmin); err != nil {
		t.Fatal(err)
	}
	if role, _ := jsonField(login("boss@example.com"), "admin_role"); role != auth.RoleSuperAdmin {
		t.Fatalf("admin login admin_role = %q, want super_admin", role)
	}
	// GET /me reports a role granted after the token was issued.
	_, body := doRequest(t, srv, http.MethodGet, "/me", tok, "")
	if role, _ := jsonField(body, "admin_role"); role != auth.RoleSuperAdmin {
		t.Fatalf("/me admin_role = %q, want super_admin: %s", role, truncateBody(body))
	}
}
