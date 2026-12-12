package api

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/Teamthy/i-confess/internal/auth"
	"github.com/Teamthy/i-confess/internal/mfa"
)

const adminPW = "test-passphrase-2026"

// enrolAdmin signs an admin in without a factor, enrols one and returns the
// secret, the confirm response and the pre-enrolment token.
func enrolAdmin(t *testing.T, m *mfaHarness, email string, confirmBody map[string]string) (string, map[string]any, string) {
	t.Helper()
	code, out := m.do("POST", "/auth/login", "", map[string]string{"email": email, "password": adminPW})
	if code != http.StatusOK {
		t.Fatalf("login = %d %v", code, out)
	}
	tok := out["token"].(string)
	code, begin := m.do("POST", "/auth/mfa/begin", tok, nil)
	if code != http.StatusOK {
		t.Fatalf("begin = %d %v", code, begin)
	}
	secret := begin["secret"].(string)
	now, _ := mfa.Code(secret, time.Now())
	body := map[string]string{"code": now}
	for k, v := range confirmBody {
		body[k] = v
	}
	code, conf := m.do("POST", "/auth/mfa/confirm", tok, body)
	if code != http.StatusOK {
		t.Fatalf("confirm = %d %v", code, conf)
	}
	return secret, conf, tok
}

func TestEnrolmentReturnsAScannableQRCode(t *testing.T) {
	m := newMFAHarness(t)
	createAdminWithPassword(t, m, "qr@test.com", auth.RoleSuperAdmin)
	_, out := m.do("POST", "/auth/login", "", map[string]string{"email": "qr@test.com", "password": adminPW})
	_, begin := m.do("POST", "/auth/mfa/begin", out["token"].(string), nil)
	svg, _ := begin["qr_svg"].(string)
	if !strings.HasPrefix(svg, "<svg") {
		t.Fatalf("begin returned no QR code: %v", begin)
	}
}

func TestConfirmingWithThePasswordOpensTheConsoleStraightAway(t *testing.T) {
	m := newMFAHarness(t)
	m.h.SetAdminMFARequired(true)
	createAdminWithPassword(t, m, "first@test.com", auth.RoleSuperAdmin)

	_, conf, oldTok := enrolAdmin(t, m, "first@test.com", map[string]string{"password": adminPW})
	newTok, _ := conf["token"].(string)
	if newTok == "" || conf["mfa_verified"] != true {
		t.Fatalf("confirm with password did not upgrade the sign-in: %v", conf)
	}
	if code, out := m.do("GET", "/admin/stats", newTok, nil); code != http.StatusOK {
		t.Fatalf("console with the upgraded session = %d %v", code, out)
	}
	if _, out := m.do("GET", "/admin/me", newTok, nil); out["access"] != "granted" {
		t.Fatalf("/admin/me after upgrade = %v", out)
	}
	// The password-only session it replaced is retired.
	if code, _ := m.do("GET", "/me", oldTok, nil); code != http.StatusUnauthorized {
		t.Fatalf("pre-2FA session still works after the upgrade: %d", code)
	}
}

func TestConfirmingWithAWrongPasswordDoesNotUpgrade(t *testing.T) {
	m := newMFAHarness(t)
	m.h.SetAdminMFARequired(true)
	createAdminWithPassword(t, m, "wrongpw@test.com", auth.RoleSuperAdmin)
	_, conf, oldTok := enrolAdmin(t, m, "wrongpw@test.com", map[string]string{"password": "not-the-password"})
	if conf["token"] != nil || conf["mfa_verified"] != false {
		t.Fatalf("a wrong password upgraded the session: %v", conf)
	}
	if code, _ := m.do("GET", "/admin/stats", oldTok, nil); code != http.StatusForbidden {
		t.Fatalf("console opened without a verified session: %d", code)
	}
}

func TestTrustedDeviceSkipsTheCodeUntilForgotten(t *testing.T) {
	m := newMFAHarness(t)
	m.h.SetAdminMFARequired(true)
	createAdminWithPassword(t, m, "trust@test.com", auth.RoleSuperAdmin)
	secret, _, _ := enrolAdmin(t, m, "trust@test.com", nil)

	next, _ := mfa.Code(secret, time.Now().Add(30*time.Second))
	code, out := m.do("POST", "/auth/login", "", map[string]any{"email": "trust@test.com", "password": adminPW, "code": next, "trust_device": true})
	if code != http.StatusOK {
		t.Fatalf("login with code = %d %v", code, out)
	}
	device, _ := out["device_token"].(string)
	if device == "" || out["device_trusted_until"] == nil {
		t.Fatalf("trust_device returned no device token: %v", out)
	}
	tok := out["token"].(string)

	code, out = m.do("POST", "/auth/login", "", map[string]any{"email": "trust@test.com", "password": adminPW, "device_token": device})
	if code != http.StatusOK || out["mfa_verified"] != true || out["token"] == nil {
		t.Fatalf("trusted device still asked for a code or got an unverified session: %d %v", code, out)
	}
	// A made-up token is just ignored: the code is asked for.
	_, out = m.do("POST", "/auth/login", "", map[string]any{"email": "trust@test.com", "password": adminPW, "device_token": "made-up"})
	if out["mfa_required"] != true {
		t.Fatalf("an unknown device token skipped the code: %v", out)
	}
	if code, _ := m.do("DELETE", "/auth/mfa/trusted-devices", tok, nil); code != http.StatusOK {
		t.Fatalf("forget devices = %d", code)
	}
	_, out = m.do("POST", "/auth/login", "", map[string]any{"email": "trust@test.com", "password": adminPW, "device_token": device})
	if out["mfa_required"] != true {
		t.Fatalf("a forgotten device skipped the code: %v", out)
	}
}

func TestRegeneratingRecoveryCodesRetiresTheOldSet(t *testing.T) {
	m := newMFAHarness(t)
	createAdminWithPassword(t, m, "codes@test.com", auth.RoleSuperAdmin)
	secret, conf, tok := enrolAdmin(t, m, "codes@test.com", nil)
	old := conf["recovery_codes"].([]any)[0].(string)

	if code, _ := m.do("POST", "/auth/mfa/recovery-codes", tok, map[string]string{"code": "000000"}); code != http.StatusUnauthorized {
		t.Fatalf("regenerate with a wrong code = %d, want 401", code)
	}
	next, _ := mfa.Code(secret, time.Now().Add(30*time.Second))
	code, out := m.do("POST", "/auth/mfa/recovery-codes", tok, map[string]string{"code": next})
	if code != http.StatusOK || len(out["recovery_codes"].([]any)) == 0 {
		t.Fatalf("regenerate = %d %v", code, out)
	}
	fresh := out["recovery_codes"].([]any)[0].(string)

	if _, out := m.do("POST", "/auth/login", "", map[string]string{"email": "codes@test.com", "password": adminPW, "code": old}); out["token"] != nil {
		t.Fatal("a recovery code from the old set still signs in")
	}
	if code, out := m.do("POST", "/auth/login", "", map[string]string{"email": "codes@test.com", "password": adminPW, "code": fresh}); code != http.StatusOK || out["token"] == nil {
		t.Fatalf("a new recovery code did not sign in: %d %v", code, out)
	}
}

func TestSuperAdminCanResetAnotherAdminsTwoFactor(t *testing.T) {
	m := newMFAHarness(t)
	createAdminWithPassword(t, m, "boss@test.com", auth.RoleSuperAdmin)
	staffID := createAdminWithPassword(t, m, "staff@test.com", auth.RoleSupportAdmin)
	_, _, _ = enrolAdmin(t, m, "staff@test.com", nil)
	_, staffLogin := m.do("POST", "/auth/login", "", map[string]string{"email": "staff@test.com", "password": adminPW})
	if staffLogin["mfa_required"] != true {
		t.Fatalf("precondition: staff has 2FA on: %v", staffLogin)
	}
	_, bossLogin := m.do("POST", "/auth/login", "", map[string]string{"email": "boss@test.com", "password": adminPW})
	bossTok := bossLogin["token"].(string)

	path := "/admin/users/" + staffID + "/mfa/reset"
	if code, out := m.do("POST", path, bossTok, map[string]string{"reason": "short"}); code != http.StatusBadRequest {
		t.Fatalf("reset without a real reason = %d %v", code, out)
	}
	if code, out := m.do("POST", path, bossTok, map[string]string{"reason": "Lost phone and recovery codes, verified on a video call"}); code != http.StatusOK {
		t.Fatalf("reset = %d %v", code, out)
	}
	// Staff signs in with the password alone now, and must enrol again.
	_, out := m.do("POST", "/auth/login", "", map[string]string{"email": "staff@test.com", "password": adminPW})
	if out["mfa_required"] == true || out["token"] == nil {
		t.Fatalf("after reset, sign-in still asks for the old factor: %v", out)
	}
	var n int
	if err := m.db.QueryRowContext(context.Background(),
		`SELECT COUNT(*) FROM audit_logs WHERE action = 'mfa_reset' AND entity_id = ?`, staffID).Scan(&n); err != nil || n != 1 {
		t.Fatalf("reset not audited: n=%d err=%v", n, err)
	}

	// Not on one's own account, and not for anyone but a super admin.
	bossID := ""
	_ = m.db.QueryRowContext(context.Background(), `SELECT id FROM users WHERE email = ?`, "boss@test.com").Scan(&bossID)
	if code, _ := m.do("POST", "/admin/users/"+bossID+"/mfa/reset", bossTok, map[string]string{"reason": "trying to reset myself here"}); code != http.StatusBadRequest {
		t.Fatalf("self reset = %d, want 400", code)
	}
	staffTok := out["token"].(string)
	if code, _ := m.do("POST", "/admin/users/"+bossID+"/mfa/reset", staffTok, map[string]string{"reason": "support admin should not do this"}); code != http.StatusForbidden {
		t.Fatalf("support admin reset someone's 2FA: %d", code)
	}
}
