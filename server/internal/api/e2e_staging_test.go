package api

import (
	"context"
	"net/http"
	"testing"

	"github.com/Teamthy/i-confess/internal/store"
)

// TestE2EStagingCriticalPath exercises the critical user flows end-to-end
// against a real database through the actual API handler. This is the staging
// release check: signup → login → authenticated reads/writes → profile update,
// all through the real router with real PostgreSQL.
//
// It mirrors what a staging smoke test would do against a live deployment,
// but runs in CI against a throwaway database so it is fast and isolated.
func TestE2EStagingCriticalPath(t *testing.T) {
	a := newAuthHarness(t)

	// ── 1. Signup ────────────────────────────────────────────────────────
	email := "e2e-staging@example.com"
	token, userID := a.register(t, email)
	if token == "" || userID == "" {
		t.Fatal("registration did not return a token and user id")
	}

	// ── 2. Authenticated read: /me ───────────────────────────────────────
	code, out := a.do("GET", "/me", token, nil)
	if code != http.StatusOK {
		t.Fatalf("GET /me after signup: %d %v", code, out)
	}
	// GET /me wraps the account as {"user": {...}, "plan": ...}.
	me, _ := out["user"].(map[string]any)
	if uid, _ := me["id"].(string); uid != userID {
		t.Fatalf("/me returned user id %q, want %q", uid, userID)
	}

	// ── 3. Create a personal confession ──────────────────────────────────
	code, out = a.do("POST", "/v1/me/confessions", token, map[string]string{
		"title":      "E2E staging test confession",
		"text":       "This is a private confession created by the E2E staging test to verify the full stack works end to end.",
		"visibility": "private",
	})
	if code != http.StatusCreated {
		t.Fatalf("POST /v1/me/confessions: %d %v", code, out)
	}
	confID, _ := out["id"].(string)
	if confID == "" {
		t.Fatal("create confession did not return an id")
	}

	// ── 4. List confessions: the created one must appear ─────────────────
	code, list := a.doList("GET", "/v1/me/confessions", token)
	if code != http.StatusOK {
		t.Fatalf("GET /v1/me/confessions: %d %v", code, list)
	}
	found := false
	for _, item := range list {
		m, ok := item.(map[string]any)
		if !ok {
			continue
		}
		if id, _ := m["id"].(string); id == confID {
			found = true
			if title, _ := m["title"].(string); title != "E2E staging test confession" {
				t.Fatalf("confession title mismatch: %q", title)
			}
			break
		}
	}
	if !found {
		t.Fatalf("created confession %s not found in list of %d items", confID, len(list))
	}

	// ── 5. Update profile ────────────────────────────────────────────────
	code, out = a.do("PATCH", "/me/profile", token, map[string]any{
		"display_name": "E2E Staging User",
	})
	if code != http.StatusOK {
		t.Fatalf("PATCH /me/profile: %d %v", code, out)
	}

	// ── 6. Verify through the store layer that the confession persists ──
	ucStore := store.NewEngagementStore(a.db)
	confs, err := ucStore.ListUserConfessions(context.Background(), userID)
	if err != nil {
		t.Fatalf("ListUserConfessions via store: %v", err)
	}
	if len(confs) != 1 {
		t.Fatalf("expected 1 confession in store, got %d", len(confs))
	}
	if confs[0].ID != confID {
		t.Fatalf("store confession id %q, want %q", confs[0].ID, confID)
	}
	if confs[0].Title != "E2E staging test confession" {
		t.Fatalf("store confession title %q", confs[0].Title)
	}

	t.Logf("E2E staging critical path verified: user %s, confession %s", userID, confID)
}
