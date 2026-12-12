package api

import (
	"errors"
	"log"
	"net"
	"net/http"
	"strings"
	"sync/atomic"
	"time"

	"github.com/Teamthy/i-confess/internal/auth"
	"github.com/Teamthy/i-confess/internal/httpx"
	"github.com/Teamthy/i-confess/internal/models"
	"github.com/Teamthy/i-confess/internal/ratelimit"
	"github.com/Teamthy/i-confess/internal/store"
)

func (h *Handler) userID(r *http.Request) string {
	if c := auth.FromContext(r); c != nil {
		return c.Sub
	}
	if token := strings.TrimSpace(r.Header.Get("Authorization")); strings.HasPrefix(token, "Bearer ") {
		claims, err := auth.ParseToken(h.cfg.JWTSecret, strings.TrimPrefix(token, "Bearer "))
		if err == nil && claims != nil {
			return claims.Sub
		}
	}
	return ""
}

// ---------- Auth ----------

func (h *Handler) register(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Email    string `json:"email"`
		Password string `json:"password"`
		Name     string `json:"display_name"`
		Timezone string `json:"timezone"`
		Remember *bool  `json:"remember"`
	}
	if err := httpx.DecodeJSON(r, &req); err != nil {
		writeCode(w, http.StatusBadRequest, "AUTH_VALIDATION_FAILED", "invalid request body")
		return
	}
	req.Email = strings.ToLower(strings.TrimSpace(req.Email))
	if req.Email == "" {
		writeCode(w, http.StatusBadRequest, "AUTH_VALIDATION_FAILED", "email is required")
		return
	}
	// One policy, applied at every point a password is set. It used to be an
	// inline length check duplicated per handler, which meant a new entry point
	// could be added without it and nothing would notice.
	if st := h.checkPassword(r.Context(), req.Password, auth.PasswordHints{Email: req.Email, Name: req.Name}); !st.Acceptable {
		writePasswordRejected(w, st)
		return
	}
	// An existing address must not be confirmed to the caller (S65). Instead of
	// 409 (which turns registration into a membership oracle), the response is
	// indistinguishable from a fresh signup and the real owner is emailed that
	// someone tried to register with their address.
	if existing, _, err := h.users.ByEmail(r.Context(), req.Email); err == nil && existing != nil {
		h.notifySecurityEvent(existing.Email,
			"Someone tried to create an account with your email",
			"If this was you, you already have an account and can sign in or reset your password.")
		httpx.WriteJSON(w, http.StatusOK, map[string]any{
			"message": "Check your email to continue setting up your account.",
			"pending": true,
		})
		return
	}

	hash, err := auth.HashPassword(req.Password)
	if err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "failed to hash password")
		return
	}
	tz := req.Timezone
	if tz == "" {
		tz = "UTC"
	}
	u, err := h.users.Create(r.Context(), req.Email, hash, req.Name, tz)
	if err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "failed to create account")
		return
	}

	// Issue and send the verification link. Failure to create the token must
	// not fail registration: the account exists and "resend" can recover it.
	if plaintext, hashed, terr := auth.NewOneTimeToken(); terr == nil {
		if err := h.users.CreateVerificationToken(r.Context(), u.ID, "email", hashed, 60); err == nil {
			h.deliverToken("email_verification", u.Email, plaintext)
		} else {
			log.Printf("auth: failed to store verification token for %s: %v", u.ID, err)
		}
	}

	// A fresh registration has no second factor enrolled, so no factor was
	// satisfied. That only matters for admin routes (see issueToken).
	h.issueToken(w, r, u, false, rememberChoice(req.Remember))
}

func (h *Handler) login(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Email    string `json:"email"`
		Password string `json:"password"`
		// Code carries the second factor when the client already has it, so a
		// user with MFA can sign in with one round trip.
		Code string `json:"code"`
		// Remember is the "Remember me" box. See rememberChoice.
		Remember *bool `json:"remember"`
		// TrustDevice asks, with a correct code, to skip the code on this
		// browser for MFA_TRUSTED_DEVICE_TTL. DeviceToken is what such a
		// browser sends back on later sign-ins.
		TrustDevice bool   `json:"trust_device"`
		DeviceToken string `json:"device_token"`
	}
	if err := httpx.DecodeJSON(r, &req); err != nil {
		writeCode(w, http.StatusBadRequest, "AUTH_VALIDATION_FAILED", "invalid request body")
		return
	}
	req.Email = strings.ToLower(strings.TrimSpace(req.Email))

	// Throttle per account as well as per IP. Keying on the account stops a
	// distributed attack spreading guesses across many addresses; keying on the
	// address stops one host grinding through many accounts. Neither ever locks
	// the account, which would let anyone lock anyone else out (S20, S21).
	acctKey := "login:acct:" + req.Email
	if ok, retry := h.limiter.Allow(acctKey, ratelimit.LoginPerAccount); !ok {
		ratelimit.TooManyRequests(w, retry)
		return
	}

	u, hash, err := h.users.ByEmail(r.Context(), req.Email)
	if err != nil || !auth.CheckPassword(hash, req.Password) {
		h.metrics.Inc(MetricLoginFailure)
		// One generic message for both "no such account" and "wrong password",
		// so the endpoint cannot be used to discover who has an account (S19).
		writeCode(w, http.StatusUnauthorized, "AUTH_INVALID_CREDENTIALS", "invalid credentials")
		return
	}
	// pending_deletion must still be able to sign in, otherwise the grace
	// period is meaningless: the owner of an account someone else scheduled for
	// deletion could never get back in to cancel it.
	if u.Status != "active" && u.Status != "pending_deletion" {
		// Deliberately vague: moderation state is not the caller's business (S80).
		writeCode(w, http.StatusForbidden, "AUTH_ACCOUNT_UNAVAILABLE", "this account is not available")
		return
	}

	// A successful sign-in clears the counter, so a user who finally remembers
	// their password is not left throttled.
	h.limiter.Reset(acctKey)
	h.metrics.Inc(MetricLoginSuccess)

	// Second factor, if enrolled. The password alone must not yield a session
	// (S41): everything below this point requires the factor to be satisfied.
	//
	// A failure to read the enrolment is refused, not ignored. The previous form
	// was "mErr == nil && enrolment.Enabled", which meant any error - a dropped
	// connection, a timeout, a failed query - evaluated the whole condition to
	// false and issued a session with the second factor silently skipped. That
	// turns an availability incident into an authentication bypass, and it fails
	// in the direction an attacker would choose. A user who cannot sign in
	// during an outage is inconvenienced; a user whose 2FA vanished is
	// compromised.
	//
	// ErrNotFound means "not enrolled", which is a normal answer and not a
	// failure. Every other error is refused. Collapsing the two - as
	// "mErr == nil && enrolment.Enabled" did - is what let a database error
	// skip the second factor entirely.
	enrolment, mErr := h.getMFAEnrolment(r.Context(), u.ID)
	if mErr != nil && !errors.Is(mErr, store.ErrNotFound) {
		log.Printf("auth: cannot read MFA enrolment for %s, refusing sign-in: %v", u.ID, mErr)
		writeCode(w, http.StatusServiceUnavailable, "AUTH_UNAVAILABLE", "sign-in is temporarily unavailable, try again")
		return
	}
	var extra map[string]any
	trustedDevice := false
	if mErr == nil && enrolment.Enabled && req.Code == "" && req.DeviceToken != "" {
		// A browser trusted after an earlier correct code. Only the token's
		// hash is stored; a forgotten, expired or foreign token just falls
		// through to asking for the code.
		if ok, terr := h.users.TrustedDeviceValid(r.Context(), u.ID, auth.HashToken(req.DeviceToken)); terr == nil && ok {
			trustedDevice = true
		}
	}
	if mErr == nil && enrolment.Enabled && !trustedDevice {
		if req.Code == "" {
			// Signals the client to prompt. Deliberately not an error: the
			// credentials were correct, the login is simply incomplete.
			h.metrics.Inc(MetricMFAChallenge)
			httpx.WriteJSON(w, http.StatusOK, map[string]any{
				"mfa_required": true,
				"message":      "Enter the code from your authenticator app.",
			})
			return
		}
		if ok, retry := h.limiter.Allow("mfa:login:"+u.ID, mfaAttemptRule); !ok {
			ratelimit.TooManyRequests(w, retry)
			return
		}
		usedRecovery, ok := h.verifySecondFactor(r, u.ID, enrolment, req.Code)
		if !ok {
			h.metrics.Inc(MetricMFAFailure)
			httpx.WriteJSON(w, http.StatusUnauthorized, map[string]string{
				"error": "that code is not valid", "code": "MFA_CODE_INVALID",
			})
			return
		}
		h.limiter.Reset("mfa:login:" + u.ID)
		if usedRecovery {
			// Using a recovery code means the authenticator is probably gone,
			// which is worth telling the owner about.
			h.notifySecurityEvent(u.Email, "A recovery code was used to sign in",
				"If this was not you, change your password and review your devices.")
		}
		if req.TrustDevice {
			if plaintext, hashed, terr := auth.NewOneTimeToken(); terr == nil {
				if until, derr := h.users.TrustDevice(r.Context(), u.ID, hashed, r.UserAgent(), h.cfg.TrustedDeviceLifetime()); derr == nil {
					extra = map[string]any{"device_token": plaintext, "device_trusted_until": until.Format(time.RFC3339)}
				} else {
					log.Printf("auth: could not trust a device for %s: %v", u.ID, derr)
				}
			}
		}
	}

	// The password check passed and, if a second factor is enrolled, it was
	// satisfied above.
	h.issueTokenWith(w, r, u, mErr == nil && enrolment.Enabled, rememberChoice(req.Remember), extra)
}

// rememberChoice reads the "Remember me" box. A client that sends nothing
// keeps the long-lived session every client had before the box existed: the
// mobile app stays signed in, as phone apps are expected to. The web sign-in
// form always sends the box's state.
func rememberChoice(v *bool) bool {
	return v == nil || *v
}

// issueToken opens a server-side session and returns an access token bound to
// it. The binding is what makes logout, suspension and password changes able to
// invalidate a token that has already been handed out (PRD S22, S28, S54).
//
// mfaVerified records whether the session passed a second factor. Privileged
// routes refuse sessions that are not mfa_verified.
//
// factorSatisfied is true only when the caller checked an enrolled second
// factor. When admin MFA is required (production default), that is the only
// way to get an MFA-verified session, so an admin who never enrolled cannot
// reach admin routes until they do. When it is not required, an account with
// nothing enrolled is treated as verified, which is the development default.
//
// remember is the "Remember me" choice. It sets how long the session lives
// (REMEMBER_TTL, sliding, or SESSION_TTL, fixed; see config.SessionLifetime and
// store.RotateAuthSession). The access token never outlives the session.
func (h *Handler) issueToken(w http.ResponseWriter, r *http.Request, u *models.User, factorSatisfied, remember bool) {
	h.issueTokenWith(w, r, u, factorSatisfied, remember, nil)
}

// issueTokenWith is issueToken with extra response fields (a new trusted
// device token).
func (h *Handler) issueTokenWith(w http.ResponseWriter, r *http.Request, u *models.User, factorSatisfied, remember bool, extra map[string]any) {
	role, _ := h.users.AdminRole(r.Context(), u.ID)
	mfaVerified := factorSatisfied || !h.adminMFARequired

	lifetime := h.cfg.SessionLifetime(remember)
	sessionID, err := h.users.OpenAuthSession(r.Context(), u.ID,
		r.Header.Get("X-Platform"), r.UserAgent(), clientIP(r), lifetime, mfaVerified, remember)
	if err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "failed to create session")
		return
	}
	sessionEnd := time.Now().UTC().Add(lifetime)

	tok, err := auth.SignSessionTokenFor(h.cfg.JWTSecret, h.accessTokenLife(sessionEnd), u.ID, u.Email, role, sessionID)
	if err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "failed to issue token")
		return
	}
	out := map[string]any{
		"token":              tok,
		"user":               u,
		"mfa_verified":       mfaVerified,
		"remember":           remember,
		"session_expires_at": sessionEnd.Format(time.RFC3339),
	}
	for k, v := range extra {
		out[k] = v
	}
	if hint := h.consoleRole(r.Context(), u.ID); hint != "" {
		role = hint
		// The client uses this to land admins in the console rather than the
		// listener app. It is a routing hint only: every admin route re-reads
		// the role from the session server-side, so a forged value opens
		// nothing.
		out["admin_role"] = role
		// Tell the client up front that this admin's session will be refused
		// by every admin route, so it can send them to enrolment instead of a
		// 403.
		if !mfaVerified {
			out["mfa_enrolment_required"] = true
		}
	}
	httpx.WriteJSON(w, http.StatusOK, out)
}

// accessTokenLife is TOKEN_TTL, cut short so the token ends with its session.
func (h *Handler) accessTokenLife(sessionEnd time.Time) time.Duration {
	d, err := time.ParseDuration(h.cfg.TokenTTL)
	if err != nil {
		d = auth.FallbackTokenTTL
	}
	if left := time.Until(sessionEnd); left < d {
		d = left
	}
	return d
}

// trustedProxyHops is how many reverse proxies in front of the service append
// to X-Forwarded-For (ingress-nginx in production: 1). Set from
// TRUSTED_PROXY_HOPS through Handler.SetTrustedProxyHops.
var trustedProxyHops = func() *atomic.Int32 { v := new(atomic.Int32); v.Store(1); return v }()

// clientIP is the caller address used for per-IP rate limits on the auth
// endpoints and for session and audit metadata.
//
// X-Forwarded-For is client-controlled except for the entries our own proxies
// append, which are on the right. Taking the leftmost entry (as this used to)
// let anyone pick a fresh "IP" per request and walk straight past the login
// and password-reset limits. So: the header is read only when the direct peer
// is a private or loopback address (i.e. one of our proxies), and the entry
// taken is the one written by the outermost trusted proxy.
func clientIP(r *http.Request) string {
	peer, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		peer = r.RemoteAddr
	}
	hops := int(trustedProxyHops.Load())
	xff := r.Header.Get("X-Forwarded-For")
	if hops == 0 || xff == "" || !isProxyPeer(peer) {
		return peer
	}
	parts := strings.Split(xff, ",")
	i := len(parts) - hops
	if i < 0 {
		i = 0
	}
	if ip := strings.TrimSpace(parts[i]); net.ParseIP(ip) != nil {
		return ip
	}
	return peer
}

func isProxyPeer(addr string) bool {
	ip := net.ParseIP(addr)
	return ip != nil && (ip.IsLoopback() || ip.IsPrivate())
}

func (h *Handler) me(w http.ResponseWriter, r *http.Request) {
	u, err := h.users.ByID(r.Context(), h.userID(r))
	if err != nil {
		httpx.WriteError(w, http.StatusNotFound, "user not found")
		return
	}
	plan, _ := h.users.Subscription(r.Context(), u.ID)
	out := map[string]any{"user": u, "plan": plan}
	// Same routing hint as sign-in, so a client restoring a stored session
	// learns about a role granted or revoked since it signed in.
	if role := h.consoleRole(r.Context(), u.ID); role != "" {
		out["admin_role"] = role
	}
	httpx.WriteJSON(w, http.StatusOK, out)
}

// changePassword updates the user's password.
func (h *Handler) changePassword(w http.ResponseWriter, r *http.Request) {
	var req struct {
		CurrentPassword string `json:"current_password"`
		NewPassword     string `json:"new_password"`
	}
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	userID := h.userID(r)
	if userID == "" {
		httpx.WriteError(w, http.StatusUnauthorized, "authentication required")
		return
	}

	u, err := h.users.ByID(r.Context(), userID)
	if err != nil {
		httpx.WriteError(w, http.StatusNotFound, "user not found")
		return
	}

	_, hash, err := h.users.ByEmail(r.Context(), u.Email)
	if err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "failed to verify current password")
		return
	}

	if !auth.CheckPassword(hash, req.CurrentPassword) {
		httpx.WriteError(w, http.StatusUnauthorized, "current password is incorrect")
		return
	}

	if st := h.checkPassword(r.Context(), req.NewPassword, auth.PasswordHints{Email: u.Email, Name: u.DisplayName}); !st.Acceptable {
		writePasswordRejected(w, st)
		return
	}
	if auth.CheckPassword(hash, req.NewPassword) {
		writeCode(w, http.StatusBadRequest, "AUTH_VALIDATION_FAILED", "Choose a password different from your current one.")
		return
	}

	newHash, err := auth.HashPassword(req.NewPassword)
	if err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "failed to hash new password")
		return
	}

	if err := h.users.UpdatePassword(r.Context(), userID, newHash); err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "failed to update password")
		return
	}

	// The usual reason to change a password is that someone else may have it,
	// so every other session is ended. The caller keeps theirs, to avoid the
	// hostile UX of being signed out of the device they just used (§34, §35).
	sessionID := ""
	if c := auth.FromContext(r); c != nil {
		sessionID = c.SessionID
	}
	if err := h.users.RevokeSessionsExcept(r.Context(), userID, sessionID); err != nil {
		log.Printf("auth: failed to revoke sessions after password change for %s: %v", userID, err)
	}
	// A trusted device skips the code, so whoever had the old password and a
	// trusted browser would otherwise still get in.
	if err := h.users.ForgetTrustedDevices(r.Context(), userID); err != nil {
		log.Printf("auth: failed to forget trusted devices after password change for %s: %v", userID, err)
	}

	h.notifySecurityEvent(u.Email, "Your password was changed",
		"If you made this change, no action is needed. You have been signed out on all other devices.")

	httpx.WriteJSON(w, http.StatusOK, map[string]string{
		"message": "password updated successfully",
		"note":    "You have been signed out on all other devices.",
	})
}

// refreshToken rotates the session and issues a new access token (PRD S23).
//
// Rotation, not renewal: the presented session is retired and replaced. That is
// what makes theft detectable — if the retired session is ever presented again,
// someone kept a copy, and ValidateSession revokes the whole family.
func (h *Handler) refreshToken(w http.ResponseWriter, r *http.Request) {
	claims := auth.FromContext(r)
	if claims == nil {
		httpx.WriteError(w, http.StatusUnauthorized, "authentication required")
		return
	}

	// Role is re-read rather than copied from the old token: a demoted admin
	// must not be able to refresh their way into keeping privileges (S56).
	role, _ := h.users.AdminRole(r.Context(), claims.Sub)

	// A token without a session id predates session binding; it gets a token
	// of the usual length and nothing to rotate.
	sessionEnd := time.Now().UTC().Add(h.cfg.SessionLifetime(false))
	sessionID := claims.SessionID
	remember := false
	if sessionID != "" {
		rotated, rerr := h.users.RotateAuthSession(r.Context(), claims.Sub, sessionID,
			r.Header.Get("X-Platform"), r.UserAgent(), clientIP(r), h.cfg.SessionLifetime(true))
		if rerr != nil {
			httpx.WriteError(w, http.StatusInternalServerError, "failed to rotate session")
			return
		}
		sessionID, sessionEnd, remember = rotated.ID, rotated.ExpiresAt, rotated.Remember
	}

	tok, err := auth.SignSessionTokenFor(h.cfg.JWTSecret, h.accessTokenLife(sessionEnd),
		claims.Sub, claims.Email, role, sessionID)
	if err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "failed to issue token")
		return
	}

	httpx.WriteJSON(w, http.StatusOK, map[string]any{
		"token":              tok,
		"remember":           remember,
		"session_expires_at": sessionEnd.Format(time.RFC3339),
	})
}

// refreshAuthed admits a request to POST /auth/refresh.
//
// A live access token is handled exactly as on every other member route. An
// expired one is admitted only when its session was opened with "Remember
// me" and is still live server-side (not revoked, not replaced, not past its
// end): that is what lets a remembered sign-in survive a day or more away,
// when the 24-hour access token has long since aged out. A session-only
// sign-in, a revoked session or a replayed one is refused as before.
func (h *Handler) refreshAuthed(authed func(http.Handler) http.Handler) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		live := authed(next)
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			raw := auth.BearerToken(r)
			if raw == "" {
				live.ServeHTTP(w, r)
				return
			}
			if _, err := auth.ParseToken(h.cfg.JWTSecret, raw); err == nil {
				live.ServeHTTP(w, r)
				return
			}
			c, err := auth.ParseTokenIgnoringExpiry(h.cfg.JWTSecret, raw)
			if err != nil {
				live.ServeHTTP(w, r) // answers 401 with the usual body
				return
			}
			st, serr := h.users.AuthSessionStatus(r.Context(), c.SessionID)
			if serr != nil || !st.Remember {
				writeCode(w, http.StatusUnauthorized, auth.ReasonSessionExpired, "your session has ended, sign in again")
				return
			}
			// Revocation, replay, account status and the session's own end are
			// all checked by the same validator every member route uses.
			state := sessionValidator{h}.ValidateSession(r.Context(), c.Sub, c.SessionID)
			if !state.Valid {
				writeCode(w, http.StatusUnauthorized, state.Reason, "your session has ended, sign in again")
				return
			}
			c.Role = state.Role
			next.ServeHTTP(w, auth.WithClaims(r, c))
		})
	}
}
func (h *Handler) verifyEmail(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Token string `json:"token"`
	}
	if err := httpx.DecodeJSON(r, &req); err != nil || req.Token == "" {
		writeCode(w, http.StatusBadRequest, "AUTH_TOKEN_INVALID", "invalid verification token")
		return
	}
	// Look up by hash: only hashes are stored.
	hashed := auth.HashToken(req.Token)
	userID, err := h.users.UserIDByVerificationToken(r.Context(), hashed)
	if err != nil || userID == "" {
		writeCode(w, http.StatusUnauthorized, "AUTH_TOKEN_INVALID", "invalid or expired verification token")
		return
	}
	if ok, err := h.users.VerifyEmailToken(r.Context(), userID, hashed); err != nil || !ok {
		writeCode(w, http.StatusBadRequest, "AUTH_TOKEN_INVALID", "verification failed")
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]string{"message": "email verified"})
}

func (h *Handler) resendVerification(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Email string `json:"email"`
	}
	if err := httpx.DecodeJSON(r, &req); err != nil || req.Email == "" {
		writeCode(w, http.StatusBadRequest, "AUTH_VALIDATION_FAILED", "email is required")
		return
	}

	// Always answer identically, whether or not the address is known. Any
	// difference in status, body or wording is an account-enumeration oracle
	// (S17, S65).
	const neutral = "If an account exists for that email, a verification link has been sent."

	user, _, err := h.users.ByEmail(r.Context(), strings.ToLower(strings.TrimSpace(req.Email)))
	if err != nil || user == nil {
		httpx.WriteJSON(w, http.StatusOK, map[string]string{"message": neutral})
		return
	}

	plaintext, hash, err := auth.NewOneTimeToken()
	if err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "failed to create verification token")
		return
	}
	if err := h.users.CreateVerificationToken(r.Context(), user.ID, "email", hash, 60); err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "failed to create verification token")
		return
	}

	// The link is delivered by email. In development the token is logged so the
	// flow is testable; it must never appear in the HTTP response, which would
	// hand it to anyone who can guess an address.
	h.deliverToken("email_verification", user.Email, plaintext)

	httpx.WriteJSON(w, http.StatusOK, map[string]string{"message": neutral})
}

func (h *Handler) requestPasswordReset(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Email string `json:"email"`
	}
	if err := httpx.DecodeJSON(r, &req); err != nil || req.Email == "" {
		writeCode(w, http.StatusBadRequest, "AUTH_VALIDATION_FAILED", "email is required")
		return
	}

	// Identical response either way (S33, S65). Previously an unknown address
	// returned 404, which confirmed which emails were registered.
	const neutral = "If an account exists for that email, a reset link has been sent."

	user, _, err := h.users.ByEmail(r.Context(), strings.ToLower(strings.TrimSpace(req.Email)))
	if err != nil || user == nil {
		httpx.WriteJSON(w, http.StatusOK, map[string]string{"message": neutral})
		return
	}

	// Cryptographically random, stored only as a hash. The previous token was
	// "reset-" + user id: guessable by anyone who learned an id, which made
	// password reset an account-takeover primitive (S34).
	plaintext, hash, err := auth.NewOneTimeToken()
	if err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "failed to create reset token")
		return
	}
	if err := h.users.CreatePasswordReset(r.Context(), user.ID, hash, 30); err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "failed to create reset token")
		return
	}

	h.deliverToken("password_reset", user.Email, plaintext)

	httpx.WriteJSON(w, http.StatusOK, map[string]string{"message": neutral})
}

// deliverToken hands a one-time token to the delivery channel.
//
// Delivery is asynchronous (S58): the queue accepts the message and returns
// immediately, so SMTP latency never becomes authentication latency. The token
// is never written to a production log and never returned in a response.
func (h *Handler) deliverToken(purpose, email_, token string) {
	// Test hook, when set, takes precedence so suites can assert on tokens
	// without a provider.
	if h.devTokenSink != nil {
		h.devTokenSink(purpose, email_, token)
		return
	}
	if h.mail == nil {
		log.Printf("auth: %s token issued for %s (email delivery not configured)",
			purpose, maskEmail(email_))
		return
	}
	switch purpose {
	case "email_verification":
		h.mail.Enqueue(h.mailCfg.VerificationMessage(email_, token))
	case "password_reset":
		h.mail.Enqueue(h.mailCfg.PasswordResetMessage(email_, token))
	default:
		log.Printf("auth: unknown token purpose %q, not sending", purpose)
	}
}

// notifySecurityEvent tells a user about a meaningful account change (S52).
//
// Failures are ignored on purpose: the action already succeeded, and a mail
// outage must not roll back a password change.
func (h *Handler) notifySecurityEvent(addr, event, detail string) {
	if h.mail == nil || addr == "" {
		return
	}
	h.mail.Enqueue(h.mailCfg.SecurityAlertMessage(addr, event, detail))
}

// maskEmail redacts an address for logs (S70).
func maskEmail(email string) string {
	at := strings.IndexByte(email, '@')
	if at <= 1 {
		return "***"
	}
	return email[:1] + "***" + email[at:]
}

func (h *Handler) resetPassword(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Token    string `json:"token"`
		Password string `json:"password"`
	}
	if err := httpx.DecodeJSON(r, &req); err != nil || req.Token == "" {
		writeCode(w, http.StatusBadRequest, "AUTH_TOKEN_INVALID", "token is required")
		return
	}
	// A password that fails on its own is refused before the token is looked
	// at, so the answer for it does not depend on whether the token is good.
	if st := h.checkPassword(r.Context(), req.Password, auth.PasswordHints{}); !st.Acceptable {
		writePasswordRejected(w, st)
		return
	}
	// Only hashes are stored, so hash the presented token before lookup.
	hashed := auth.HashToken(req.Token)
	userID, err := h.users.UserIDByPasswordResetToken(r.Context(), hashed)
	if err != nil || userID == "" {
		writeCode(w, http.StatusUnauthorized, "AUTH_TOKEN_INVALID", "invalid or expired reset token")
		return
	}
	// Checked again with the account's own name and email, now that the token
	// says whose account this is. The lookup above does not use the token up.
	hints := auth.PasswordHints{}
	if u, uerr := h.users.ByID(r.Context(), userID); uerr == nil && u != nil {
		hints = auth.PasswordHints{Email: u.Email, Name: u.DisplayName}
	}
	if st := h.checkPassword(r.Context(), req.Password, hints); !st.Acceptable {
		writePasswordRejected(w, st)
		return
	}
	newHash, err := auth.HashPassword(req.Password)
	if err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "failed to hash password")
		return
	}
	if err := h.users.ResetPassword(r.Context(), userID, hashed, newHash); err != nil {
		// Do not surface the store error: it can distinguish "already used"
		// from "expired", which leaks token state.
		writeCode(w, http.StatusBadRequest, "AUTH_TOKEN_INVALID", "invalid or expired reset token")
		return
	}

	// A reset is a recovery action: whoever held the old password may be an
	// attacker, so every existing session is ended (S34).
	if err := h.users.RevokeAllSessions(r.Context(), userID); err != nil {
		log.Printf("auth: failed to revoke sessions after password reset for %s: %v", userID, err)
	}
	if err := h.users.ForgetTrustedDevices(r.Context(), userID); err != nil {
		log.Printf("auth: failed to forget trusted devices after password reset for %s: %v", userID, err)
	}

	httpx.WriteJSON(w, http.StatusOK, map[string]string{
		"message": "password reset successfully",
		"note":    "You have been signed out on all devices.",
	})
}

func (h *Handler) logout(w http.ResponseWriter, r *http.Request) {
	claims := auth.FromContext(r)
	if claims == nil {
		httpx.WriteError(w, http.StatusUnauthorized, "authentication required")
		return
	}
	// Logout ends this session only; other devices stay signed in. Ending all
	// of them is a separate, explicit action (S28 vs S29).
	if claims.SessionID != "" {
		if err := h.users.RevokeAuthSession(r.Context(), claims.Sub, claims.SessionID); err != nil {
			httpx.WriteError(w, http.StatusInternalServerError, "failed to revoke session")
			return
		}
	} else if err := h.users.RevokeAllSessions(r.Context(), claims.Sub); err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "failed to revoke sessions")
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]string{"message": "logged out"})
}

func (h *Handler) logoutAll(w http.ResponseWriter, r *http.Request) {
	claims := auth.FromContext(r)
	if claims == nil {
		httpx.WriteError(w, http.StatusUnauthorized, "authentication required")
		return
	}
	if err := h.users.RevokeAllSessions(r.Context(), claims.Sub); err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "failed to revoke all sessions")
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]string{"message": "all sessions revoked"})
}

func (h *Handler) recordConsent(w http.ResponseWriter, r *http.Request) {
	claims := auth.FromContext(r)
	if claims == nil {
		httpx.WriteError(w, http.StatusUnauthorized, "authentication required")
		return
	}
	var req struct {
		Category string `json:"category"`
		Granted  bool   `json:"granted"`
		Version  string `json:"version"`
	}
	if err := httpx.DecodeJSON(r, &req); err != nil || req.Category == "" {
		httpx.WriteError(w, http.StatusBadRequest, "category and consent state are required")
		return
	}
	if err := h.users.RecordConsent(r.Context(), claims.Sub, req.Category, req.Version, r.RemoteAddr, r.UserAgent(), req.Granted); err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "failed to record consent")
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]string{"message": "consent recorded"})
}

func (h *Handler) securityEvent(w http.ResponseWriter, r *http.Request) {
	claims := auth.FromContext(r)
	if claims == nil {
		httpx.WriteError(w, http.StatusUnauthorized, "authentication required")
		return
	}
	var req struct {
		EventType string            `json:"event_type"`
		Metadata  map[string]string `json:"metadata"`
	}
	if err := httpx.DecodeJSON(r, &req); err != nil || req.EventType == "" {
		httpx.WriteError(w, http.StatusBadRequest, "event_type is required")
		return
	}
	if err := h.users.RecordSecurityEvent(r.Context(), claims.Sub, req.EventType, r.RemoteAddr, r.UserAgent(), req.Metadata); err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "failed to record security event")
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]string{"message": "security event recorded"})
}

// ---------- Admin User Management ----------

// adminSetUserRole sets or updates a user's admin role.
