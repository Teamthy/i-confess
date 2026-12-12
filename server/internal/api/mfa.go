package api

import (
	"context"
	"errors"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/Teamthy/i-confess/internal/auth"
	"github.com/Teamthy/i-confess/internal/httpx"
	"github.com/Teamthy/i-confess/internal/mfa"
	"github.com/Teamthy/i-confess/internal/ratelimit"
	"github.com/Teamthy/i-confess/internal/store"
)

// Multi-factor authentication (§41, §42, §81).
//
// Enrolment is two-step on purpose: the server issues a secret, and the factor
// only becomes active once the user proves they can generate a code from it.
// A one-step "enable" would let someone lock themselves out with a mis-scanned
// QR code, which turns a security feature into a support burden.

// getMFAEnrolment loads and decrypts the user's second-factor state.
func (h *Handler) getMFAEnrolment(ctx context.Context, userID string) (*store.MFAEnrolment, error) {
	e, err := h.users.MFAEnrolmentFor(ctx, userID)
	if err != nil {
		return nil, err
	}
	if e.Secret != "" {
		decrypted, decErr := mfa.DecryptSecret(e.Secret, h.cfg.JWTSecret)
		if decErr == nil {
			e.Secret = decrypted
		}
	}
	return e, nil
}

// beginMFAEnrolment issues a new secret and its provisioning URI.
//
// The secret is generated server-side. The previous implementation accepted a
// client-supplied secret, which meant an attacker could enrol a factor they
// controlled onto someone else's account.
func (h *Handler) beginMFAEnrolment(w http.ResponseWriter, r *http.Request) {
	userID := h.userID(r)

	// Re-enrolling while enabled would silently invalidate the working factor
	// if the new one is never confirmed.
	if e, err := h.getMFAEnrolment(r.Context(), userID); err == nil && e.Enabled {
		writeCode(w, http.StatusConflict, "MFA_ALREADY_ENABLED",
			"two-factor authentication is already on; turn it off first to re-enrol")
		return
	}

	secret, err := mfa.GenerateSecret()
	if err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "failed to start enrolment")
		return
	}
	encSecret, err := mfa.EncryptSecret(secret, h.cfg.JWTSecret)
	if err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "failed to secure enrolment secret")
		return
	}
	if err := h.users.BeginMFAEnrolment(r.Context(), userID, encSecret); err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "failed to start enrolment")
		return
	}

	email := ""
	if c := auth.FromContext(r); c != nil {
		email = c.Email
	}
	uri := mfa.ProvisioningURI(secret, email, h.mailCfg.AppName)
	// Drawn here rather than in each client, so no client needs a QR library
	// and the secret never goes to an online QR generator.
	qrSVG, qrErr := mfa.QRCodeSVG(uri)
	if qrErr != nil {
		log.Printf("mfa: could not draw the QR code, the manual key still works: %v", qrErr)
	}

	httpx.WriteJSON(w, http.StatusOK, map[string]any{
		"secret":            secret,
		"provisioning_uri":  uri,
		"qr_svg":            qrSVG,
		"digits":            mfa.Digits,
		"period_seconds":    int(mfa.Period.Seconds()),
		"next":              "Scan the QR code, then confirm with a code to finish turning this on.",
		"recovery_codes_at": "confirm",
	})
}

// confirmMFAEnrolment activates the factor and returns recovery codes.
func (h *Handler) confirmMFAEnrolment(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Code string `json:"code"`
		// Password, when given and correct, upgrades this sign-in to a
		// two-factor session straight away (see below).
		Password string `json:"password"`
	}
	if err := httpx.DecodeJSON(r, &req); err != nil || req.Code == "" {
		writeCode(w, http.StatusBadRequest, "MFA_CODE_REQUIRED", "a verification code is required")
		return
	}
	userID := h.userID(r)

	enrolment, err := h.getMFAEnrolment(r.Context(), userID)
	if errors.Is(err, store.ErrNotFound) {
		writeCode(w, http.StatusConflict, "MFA_NOT_STARTED", "start enrolment first")
		return
	}
	if err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "failed to load enrolment")
		return
	}
	if enrolment.Enabled {
		writeCode(w, http.StatusConflict, "MFA_ALREADY_ENABLED", "two-factor authentication is already on")
		return
	}

	// Throttle: without a limit, six digits is 10^6 and a script would walk it.
	if ok, retry := h.limiter.Allow("mfa:confirm:"+userID, mfaAttemptRule); !ok {
		writeRetry(w, retry)
		return
	}

	counter, ok := mfa.Verify(enrolment.Secret, req.Code, time.Now())
	if !ok {
		writeCode(w, http.StatusUnauthorized, "MFA_CODE_INVALID", "that code is not valid")
		return
	}

	plaintext, hashes, err := mfa.GenerateRecoveryCodes()
	if err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "failed to generate recovery codes")
		return
	}
	if err := h.users.ConfirmMFA(r.Context(), userID, hashes, counter); err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "failed to enable two-factor authentication")
		return
	}
	h.limiter.Reset("mfa:confirm:" + userID)

	if c := auth.FromContext(r); c != nil {
		h.notifySecurityEvent(c.Email, "Two-factor authentication was turned on",
			"If you did not do this, change your password immediately.")
	}

	out := map[string]any{
		"enabled": true,
		// Shown exactly once. They are stored only as hashes, so the platform
		// genuinely cannot show them again.
		"recovery_codes": plaintext,
		"warning": "Save these recovery codes now. They are shown once and cannot be retrieved later. " +
			"Each can be used once if you lose your authenticator.",
	}
	// With the password as well, this sign-in is upgraded to a two-factor
	// session at once, so an admin goes straight on to the console instead of
	// signing out and in again. The old session is retired and an
	// MFA-verified one replaces it, keeping the Remember me choice.
	//
	// Without the password it is not upgraded. A session token on its own
	// (copied from a browser, say) must not be enough to enrol an attacker's
	// authenticator and walk into the console; with the password too, it is
	// exactly what signing in again with a code would prove.
	if req.Password != "" && h.passwordMatches(r, userID, req.Password) {
		if tok, end, ok := h.upgradeToMFASession(r, userID); ok {
			out["token"] = tok
			out["mfa_verified"] = true
			out["session_expires_at"] = end.Format(time.RFC3339)
		}
	} else {
		out["mfa_verified"] = false
		out["next"] = "Sign in again with a code from your authenticator app."
	}
	httpx.WriteJSON(w, http.StatusOK, out)
}

// passwordMatches checks the account's current password.
func (h *Handler) passwordMatches(r *http.Request, userID, password string) bool {
	u, err := h.users.ByID(r.Context(), userID)
	if err != nil || u == nil {
		return false
	}
	_, hash, err := h.users.ByEmail(r.Context(), u.Email)
	return err == nil && hash != "" && auth.CheckPassword(hash, password)
}

// upgradeToMFASession replaces the caller's session with an MFA-verified one
// and returns its access token.
func (h *Handler) upgradeToMFASession(r *http.Request, userID string) (string, time.Time, bool) {
	c := auth.FromContext(r)
	if c == nil || c.SessionID == "" {
		return "", time.Time{}, false
	}
	remember := true
	if st, err := h.users.AuthSessionStatus(r.Context(), c.SessionID); err == nil && st.Exists {
		remember = st.Remember
	}
	lifetime := h.cfg.SessionLifetime(remember)
	sessionID, err := h.users.OpenAuthSession(r.Context(), userID,
		r.Header.Get("X-Platform"), r.UserAgent(), clientIP(r), lifetime, true, remember)
	if err != nil {
		log.Printf("mfa: could not open the upgraded session for %s: %v", userID, err)
		return "", time.Time{}, false
	}
	end := time.Now().UTC().Add(lifetime)
	role, _ := h.users.AdminRole(r.Context(), userID)
	tok, err := auth.SignSessionTokenFor(h.cfg.JWTSecret, h.accessTokenLife(end), userID, c.Email, role, sessionID)
	if err != nil {
		return "", time.Time{}, false
	}
	if err := h.users.RevokeAuthSession(r.Context(), userID, c.SessionID); err != nil {
		log.Printf("mfa: could not retire the pre-2FA session for %s: %v", userID, err)
	}
	return tok, end, true
}

// regenerateRecoveryCodes replaces every recovery code with a new set.
//
// It needs a current code from the authenticator (or one recovery code): a
// stolen session alone must not be able to mint a fresh set of ways in.
func (h *Handler) regenerateRecoveryCodes(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Code string `json:"code"`
	}
	if err := httpx.DecodeJSON(r, &req); err != nil || req.Code == "" {
		writeCode(w, http.StatusBadRequest, "MFA_CODE_REQUIRED", "a code from your authenticator app is required")
		return
	}
	userID := h.userID(r)
	enrolment, err := h.getMFAEnrolment(r.Context(), userID)
	if errors.Is(err, store.ErrNotFound) || (err == nil && !enrolment.Enabled) {
		writeCode(w, http.StatusConflict, "MFA_NOT_ENABLED", "two-factor authentication is not on")
		return
	}
	if err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "failed to load enrolment")
		return
	}
	if ok, retry := h.limiter.Allow("mfa:recovery:"+userID, mfaAttemptRule); !ok {
		writeRetry(w, retry)
		return
	}
	if _, ok := h.verifySecondFactor(r, userID, enrolment, req.Code); !ok {
		writeCode(w, http.StatusUnauthorized, "MFA_CODE_INVALID", "that code is not valid")
		return
	}
	plaintext, hashes, err := mfa.GenerateRecoveryCodes()
	if err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "failed to generate recovery codes")
		return
	}
	if err := h.users.ReplaceRecoveryCodes(r.Context(), userID, hashes); err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "failed to save recovery codes")
		return
	}
	h.limiter.Reset("mfa:recovery:" + userID)
	if c := auth.FromContext(r); c != nil {
		h.notifySecurityEvent(c.Email, "New recovery codes were created",
			"Your old recovery codes no longer work. If you did not do this, change your password immediately.")
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{
		"recovery_codes": plaintext,
		"warning":        "Your old recovery codes no longer work. Save these now: they are shown once.",
	})
}

// forgetTrustedDevices ends "Trust this device" on every browser at once.
func (h *Handler) forgetTrustedDevices(w http.ResponseWriter, r *http.Request) {
	if err := h.users.ForgetTrustedDevices(r.Context(), h.userID(r)); err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "failed to forget trusted devices")
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]string{"message": "every device will ask for a code at the next sign-in"})
}

// adminResetMFA turns off another admin's (or member's) two-factor
// authentication, for someone who has lost both their authenticator and their
// recovery codes. Super admin only, never on one's own account (that is what
// disable is for), and it needs a written reason that goes into the audit log.
//
// It also ends every session and trusted device of that account, so the next
// sign-in starts clean: an admin will be asked to set up two-factor again
// before the console opens.
func (h *Handler) adminResetMFA(w http.ResponseWriter, r *http.Request) {
	target := r.PathValue("id")
	var req struct {
		Reason string `json:"reason"`
	}
	_ = httpx.DecodeJSON(r, &req)
	req.Reason = strings.TrimSpace(req.Reason)
	if len(req.Reason) < 10 {
		writeCode(w, http.StatusBadRequest, "MFA_RESET_REASON_REQUIRED", "say why, in at least 10 characters; it goes into the audit log")
		return
	}
	if len(req.Reason) > 500 {
		req.Reason = req.Reason[:500]
	}
	if c := auth.FromContext(r); c != nil && c.Sub == target {
		writeCode(w, http.StatusBadRequest, "MFA_RESET_SELF", "you can't reset your own two-factor here; turn it off from your security settings")
		return
	}
	u, err := h.users.ByID(r.Context(), target)
	if err != nil || u == nil {
		httpx.WriteError(w, http.StatusNotFound, "user not found")
		return
	}
	if _, err := h.getMFAEnrolment(r.Context(), target); errors.Is(err, store.ErrNotFound) {
		writeCode(w, http.StatusConflict, "MFA_NOT_ENABLED", "this account has no two-factor set up")
		return
	}
	if err := h.users.DisableMFA(r.Context(), target); err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "failed to reset two-factor authentication")
		return
	}
	if err := h.users.ForgetTrustedDevices(r.Context(), target); err != nil {
		log.Printf("mfa: reset for %s could not forget trusted devices: %v", target, err)
	}
	if err := h.users.RevokeAllSessions(r.Context(), target); err != nil {
		log.Printf("mfa: reset for %s could not end sessions: %v", target, err)
	}
	h.recordAudit(r, "mfa_reset", "user", target, req.Reason, "ok")
	h.notifySecurityEvent(u.Email, "Your two-factor authentication was reset by an administrator",
		"You have been signed out everywhere. Set up two-factor again at your next sign-in. If you did not ask for this, contact support.")
	httpx.WriteJSON(w, http.StatusOK, map[string]string{
		"message": "two-factor reset; the account was signed out everywhere and will set it up again at the next sign-in",
	})
}

// disableMFA turns the factor off.
//
// Requires the password and a current code (or a recovery code): removing a
// second factor is exactly what an attacker with a stolen session wants to do
// first.
func (h *Handler) disableMFA(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Password string `json:"password"`
		Code     string `json:"code"`
	}
	if err := httpx.DecodeJSON(r, &req); err != nil {
		writeCode(w, http.StatusBadRequest, "PROFILE_INVALID", "invalid request body")
		return
	}
	userID := h.userID(r)

	u, err := h.users.ByID(r.Context(), userID)
	if err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "failed to load account")
		return
	}
	if hasPassword, _ := h.users.HasPassword(r.Context(), userID); hasPassword {
		_, hash, err := h.users.ByEmail(r.Context(), u.Email)
		if err != nil || !auth.CheckPassword(hash, req.Password) {
			writeCode(w, http.StatusUnauthorized, "AUTH_INVALID_CREDENTIALS", "your password is required")
			return
		}
	}

	enrolment, err := h.getMFAEnrolment(r.Context(), userID)
	if errors.Is(err, store.ErrNotFound) || (err == nil && !enrolment.Enabled) {
		writeCode(w, http.StatusConflict, "MFA_NOT_ENABLED", "two-factor authentication is not on")
		return
	}
	if err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "failed to load enrolment")
		return
	}

	if ok, retry := h.limiter.Allow("mfa:disable:"+userID, mfaAttemptRule); !ok {
		writeRetry(w, retry)
		return
	}
	if _, ok := h.verifySecondFactor(r, userID, enrolment, req.Code); !ok {
		writeCode(w, http.StatusUnauthorized, "MFA_CODE_INVALID", "a valid code is required")
		return
	}

	if err := h.users.DisableMFA(r.Context(), userID); err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "failed to disable two-factor authentication")
		return
	}
	if err := h.users.ForgetTrustedDevices(r.Context(), userID); err != nil {
		log.Printf("mfa: could not forget trusted devices for %s: %v", userID, err)
	}
	h.notifySecurityEvent(u.Email, "Two-factor authentication was turned off",
		"If you did not do this, your account may be compromised. Change your password immediately.")

	httpx.WriteJSON(w, http.StatusOK, map[string]string{"message": "two-factor authentication disabled"})
}

// mfaStatus reports whether the factor is on and how many recovery codes remain.
func (h *Handler) mfaStatus(w http.ResponseWriter, r *http.Request) {
	e, err := h.getMFAEnrolment(r.Context(), h.userID(r))
	if errors.Is(err, store.ErrNotFound) {
		httpx.WriteJSON(w, http.StatusOK, map[string]any{"enabled": false, "pending": false})
		return
	}
	if err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "failed to load status")
		return
	}
	devices, _ := h.users.CountTrustedDevices(r.Context(), h.userID(r))
	httpx.WriteJSON(w, http.StatusOK, map[string]any{
		"enabled":         e.Enabled,
		"trusted_devices": devices,
		// A started-but-unconfirmed enrolment is surfaced so the UI can offer
		// to resume rather than silently starting over.
		"pending":                  !e.Enabled && e.Secret != "",
		"recovery_codes_remaining": len(e.RecoveryHashes),
	})
}

// verifySecondFactor accepts either a TOTP code or a recovery code.
//
// Returns whether the factor was satisfied. Recovery codes are consumed on use
// so each works exactly once.
func (h *Handler) verifySecondFactor(r *http.Request, userID string, e *store.MFAEnrolment, code string) (usedRecovery bool, ok bool) {
	if code == "" {
		return false, false
	}

	if counter, valid := mfa.Verify(e.Secret, code, time.Now()); valid {
		// Reject replay within the same window: a code observed over someone's
		// shoulder stays valid for up to 30 seconds otherwise.
		if counter <= e.LastCounter {
			return false, false
		}
		_ = h.users.RecordMFACounter(r.Context(), userID, counter)
		return false, true
	}

	if idx, matched := mfa.MatchRecoveryCode(code, e.RecoveryHashes); matched {
		remaining := make([]string, 0, len(e.RecoveryHashes)-1)
		remaining = append(remaining, e.RecoveryHashes[:idx]...)
		remaining = append(remaining, e.RecoveryHashes[idx+1:]...)
		_ = h.users.ConsumeRecoveryCode(r.Context(), userID, remaining)
		return true, true
	}
	return false, false
}

// mfaAttemptRule throttles second-factor guesses. Six digits is only 10^6, so
// without a limit a script walks the space; eight tries a minute is generous
// for someone retyping from a phone.
var mfaAttemptRule = ratelimit.Rule{Burst: 8, Window: time.Minute}

// writeRetry emits a throttling response.
func writeRetry(w http.ResponseWriter, retry time.Duration) {
	ratelimit.TooManyRequests(w, retry)
}
