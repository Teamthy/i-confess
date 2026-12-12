package api

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"

	"github.com/Teamthy/i-confess/internal/auth"
)

const rememberSecret = "test-secret-remember"

func rememberHandler(t *testing.T) (*Handler, http.Handler) {
	t.Helper()
	conn := setupTestDB(t)
	t.Cleanup(func() { conn.Close() })
	h := NewHandler(Config{JWTSecret: rememberSecret, TokenTTL: "24h"}, conn)
	h.BuildEngine()
	return h, h.Routes()
}

func rmPost(t *testing.T, router http.Handler, path, token string, body any) (int, map[string]any) {
	t.Helper()
	b, _ := json.Marshal(body)
	req := httptest.NewRequest(http.MethodPost, path, bytes.NewReader(b))
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)
	out := map[string]any{}
	_ = json.Unmarshal(w.Body.Bytes(), &out)
	return w.Code, out
}

func rmSignIn(t *testing.T, router http.Handler, email, pw string, remember *bool) map[string]any {
	t.Helper()
	body := map[string]any{"email": email, "password": pw}
	if remember != nil {
		body["remember"] = *remember
	}
	code, out := rmPost(t, router, "/auth/login", "", body)
	if code != http.StatusOK {
		t.Fatalf("login: %d %v", code, out)
	}
	return out
}

func sessionEnd(t *testing.T, out map[string]any) time.Time {
	t.Helper()
	s, _ := out["session_expires_at"].(string)
	end, err := time.Parse(time.RFC3339, s)
	if err != nil {
		t.Fatalf("session_expires_at %q: %v", s, err)
	}
	return end
}

func near(a, b time.Time) bool { d := a.Sub(b); return d > -time.Minute && d < time.Minute }

// expiredTokenFor signs a token for the session that expired an hour ago, as
// a phone or browser returning after a day away would present it.
func expiredTokenFor(t *testing.T, token string) string {
	t.Helper()
	c, err := auth.ParseToken(rememberSecret, token)
	if err != nil {
		t.Fatal(err)
	}
	c.ExpiresAt = jwt.NewNumericDate(time.Now().Add(-time.Hour))
	c.IssuedAt = jwt.NewNumericDate(time.Now().Add(-25 * time.Hour))
	s, err := jwt.NewWithClaims(jwt.SigningMethodHS256, c).SignedString([]byte(rememberSecret))
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func registerAccount(t *testing.T, router http.Handler, email string) {
	t.Helper()
	code, out := rmPost(t, router, "/auth/register", "", map[string]any{
		"email": email, "password": "quiet-river-lantern-41", "display_name": "Remember Tester",
	})
	if code != http.StatusOK {
		t.Fatalf("register: %d %v", code, out)
	}
}

func TestSessionWithoutRememberMeEndsAtAFixedTime(t *testing.T) {
	_, router := rememberHandler(t)
	registerAccount(t, router, "session-only@test.com")
	no := false
	out := rmSignIn(t, router, "session-only@test.com", "quiet-river-lantern-41", &no)

	if out["remember"] != false {
		t.Fatalf("remember = %v, want false", out["remember"])
	}
	end := sessionEnd(t, out)
	if !near(end, time.Now().Add(defaultSessionTTL)) {
		t.Fatalf("session ends %v, want about %v from now", end, defaultSessionTTL)
	}
	// The access token must not outlive its session.
	c, err := auth.ParseToken(rememberSecret, out["token"].(string))
	if err != nil {
		t.Fatal(err)
	}
	if c.ExpiresAt.After(end.Add(time.Second)) {
		t.Fatalf("token expires %v, after its session ends %v", c.ExpiresAt.Time, end)
	}

	// Refreshing does not stretch it.
	code, ref := rmPost(t, router, "/auth/refresh", out["token"].(string), nil)
	if code != http.StatusOK {
		t.Fatalf("refresh: %d %v", code, ref)
	}
	if got := sessionEnd(t, ref); !got.Equal(end) {
		t.Fatalf("refresh moved a session-only end from %v to %v", end, got)
	}

	// And once its token has aged out, it cannot be revived.
	code, _ = rmPost(t, router, "/auth/refresh", expiredTokenFor(t, ref["token"].(string)), nil)
	if code != http.StatusUnauthorized {
		t.Fatalf("expired session-only token refreshed: %d, want 401", code)
	}
}

func TestRememberMeSessionSurvivesAnExpiredAccessToken(t *testing.T) {
	_, router := rememberHandler(t)
	registerAccount(t, router, "remembered@test.com")
	yes := true
	out := rmSignIn(t, router, "remembered@test.com", "quiet-river-lantern-41", &yes)

	if out["remember"] != true {
		t.Fatalf("remember = %v, want true", out["remember"])
	}
	if end := sessionEnd(t, out); !near(end, time.Now().Add(defaultRememberTTL)) {
		t.Fatalf("remembered session ends %v, want about %v from now", end, defaultRememberTTL)
	}

	// Back after a day away: the access token has expired, the session has not.
	code, ref := rmPost(t, router, "/auth/refresh", expiredTokenFor(t, out["token"].(string)), nil)
	if code != http.StatusOK {
		t.Fatalf("refresh with an expired token on a remembered session: %d %v", code, ref)
	}
	if ref["remember"] != true {
		t.Fatalf("rotation dropped the remember choice: %v", ref)
	}
	// The new token works on member routes.
	req := httptest.NewRequest(http.MethodGet, "/me", nil)
	req.Header.Set("Authorization", "Bearer "+ref["token"].(string))
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("GET /me with the refreshed token: %d", w.Code)
	}

	// The retired session cannot be refreshed again: that is replay.
	code, _ = rmPost(t, router, "/auth/refresh", expiredTokenFor(t, out["token"].(string)), nil)
	if code != http.StatusUnauthorized {
		t.Fatalf("replayed remembered session refreshed: %d, want 401", code)
	}
}

func TestRememberedSessionEndsWhenSignedOut(t *testing.T) {
	_, router := rememberHandler(t)
	registerAccount(t, router, "signed-out@test.com")
	yes := true
	out := rmSignIn(t, router, "signed-out@test.com", "quiet-river-lantern-41", &yes)
	tok := out["token"].(string)
	if code, _ := rmPost(t, router, "/auth/logout", tok, nil); code != http.StatusOK && code != http.StatusNoContent {
		t.Fatalf("logout: %d", code)
	}
	if code, _ := rmPost(t, router, "/auth/refresh", expiredTokenFor(t, tok), nil); code != http.StatusUnauthorized {
		t.Fatalf("signed-out remembered session refreshed: %d, want 401", code)
	}
}

func TestClientsThatDoNotSendRememberStayRemembered(t *testing.T) {
	_, router := rememberHandler(t)
	registerAccount(t, router, "mobile@test.com")
	out := rmSignIn(t, router, "mobile@test.com", "quiet-river-lantern-41", nil)
	if out["remember"] != true {
		t.Fatalf("a client that sends no remember field got remember=%v; the mobile app would be signed out daily", out["remember"])
	}
}

func TestPasswordStrengthIsTheServersVerdict(t *testing.T) {
	h, router := rememberHandler(t)

	code, out := rmPost(t, router, "/auth/password/strength", "", map[string]any{"password": "Password123!"})
	if code != http.StatusOK {
		t.Fatalf("strength: %d %v", code, out)
	}
	if out["acceptable"] != false || out["label"] == "" {
		t.Fatalf("Password123! judged acceptable: %v", out)
	}

	code, out = rmPost(t, router, "/auth/password/strength", "", map[string]any{"password": "violet canyon harmonica"})
	if code != http.StatusOK || out["acceptable"] != true || out["score"].(float64) < 3 {
		t.Fatalf("a long passphrase should be acceptable and at least Good: %d %v", code, out)
	}

	// The stored list is consulted, not only the copy compiled into the API.
	if _, err := h.db.ExecContext(context.Background(),
		`INSERT INTO password_blocklist (value, source) VALUES (?, 'test')`, "violet canyon harmonica"); err != nil {
		t.Fatal(err)
	}
	_, out = rmPost(t, router, "/auth/password/strength", "", map[string]any{"password": "violet canyon harmonica"})
	if out["acceptable"] != false {
		t.Fatalf("a password in password_blocklist was accepted: %v", out)
	}
	code, out = rmPost(t, router, "/auth/register", "", map[string]any{
		"email": "blocked@test.com", "password": "violet canyon harmonica",
	})
	if code != http.StatusBadRequest {
		t.Fatalf("register with a listed password: %d %v", code, out)
	}
	if _, ok := out["strength"].(map[string]any); !ok {
		t.Fatalf("refusal carries no strength verdict for the meter: %v", out)
	}
}

func TestEveryEmbeddedCommonPasswordIsInTheDatabaseList(t *testing.T) {
	h, _ := rememberHandler(t)
	for _, v := range auth.CommonPasswordList {
		blocked, err := h.users.PasswordBlocked(context.Background(), []string{v})
		if err != nil {
			t.Fatal(err)
		}
		if !blocked {
			t.Errorf("%q is in the embedded list but not in password_blocklist (migration 0044)", v)
		}
	}
}

func TestChangePasswordRefusesTheCurrentPassword(t *testing.T) {
	_, router := rememberHandler(t)
	registerAccount(t, router, "same@test.com")
	out := rmSignIn(t, router, "same@test.com", "quiet-river-lantern-41", nil)
	code, body := rmPost(t, router, "/auth/change-password", out["token"].(string), map[string]any{
		"current_password": "quiet-river-lantern-41", "new_password": "quiet-river-lantern-41",
	})
	if code != http.StatusBadRequest {
		t.Fatalf("changing to the same password: %d %v", code, body)
	}
}
