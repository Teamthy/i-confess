package api

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Teamthy/i-confess/internal/db/dbtest"
)

// TestScriptureReadsNeedASession pins the owner's Dec 2026 rule: the Bible
// reader is a member surface. Scripture text, audio, plans and search refuse
// an anonymous caller; licensing metadata stays public.
func TestScriptureReadsNeedASession(t *testing.T) {
	conn := dbtest.New(t)
	defer conn.Close()
	h := NewHandler(Config{JWTSecret: "test-secret-value", TokenTTL: "24h"}, conn)
	h.SetLimiter(allowAllRateLimiter{})
	srv := httptest.NewServer(h.Routes())
	defer srv.Close()

	public := map[string]bool{
		"/bible/structure": true, "/bible/languages": true,
		"/bible/translations": true, "/bible/translations/{id}": true,
		"/bible/registry": true, // translation catalogue, same class as /bible/translations
	}
	checked := 0
	for _, r := range h.RouteTable() {
		if r.Method != http.MethodGet || !strings.HasPrefix(r.Path, "/bible/") {
			continue
		}
		path := strings.NewReplacer("{translation}", "kjv", "{book}", "JHN", "{chapter}", "3", "{verse}", "16", "{slug}", "x").Replace(fillPathParams(r.Path))
		status, body := doRequest(t, srv, http.MethodGet, path, "", "")
		if public[r.Path] {
			if r.Auth != AuthPublic {
				t.Errorf("%s should stay public, declares %q", r.Path, r.Auth)
			}
			continue
		}
		if r.Auth != AuthUser || status != http.StatusUnauthorized {
			t.Errorf("anonymous GET %s: declares %q, got %d %s", r.Path, r.Auth, status, truncateBody(body))
		}
		checked++
	}
	if checked < 10 {
		t.Fatalf("checked only %d scripture routes", checked)
	}
}
