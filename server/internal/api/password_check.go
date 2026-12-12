package api

import (
	"context"
	"log"
	"net/http"
	"strings"

	"github.com/Teamthy/i-confess/internal/auth"
	"github.com/Teamthy/i-confess/internal/httpx"
)

// checkPassword is the one place the API decides whether a password may be
// set. Register, reset and change call it before they accept a password, and
// POST /auth/password/strength returns its verdict to the meter, so what the
// meter shows and what the server accepts cannot disagree.
//
// It adds two things the plain auth.ScorePassword cannot do: the
// password_blocklist table (migration 0044) and the account's own name and
// email. If the table cannot be read, the embedded list still applies and the
// failure is logged; refusing every sign-up during a database blip would not
// make anyone safer.
func (h *Handler) checkPassword(ctx context.Context, pw string, hints auth.PasswordHints) auth.Strength {
	blocked := false
	if h.users != nil && pw != "" {
		b, err := h.users.PasswordBlocked(ctx, auth.PasswordCandidates(pw))
		if err != nil {
			log.Printf("auth: password blocklist lookup failed, using the embedded list only: %v", err)
		}
		blocked = b
	}
	return auth.ScorePassword(pw, hints, blocked)
}

// writePasswordRejected answers a refused password with the reasons and the
// full verdict, so a client can show the same meter state it would have shown
// from the strength endpoint.
func writePasswordRejected(w http.ResponseWriter, st auth.Strength) {
	msg := "password is not acceptable"
	if len(st.Reasons) > 0 {
		msg = st.Reasons[0]
	}
	httpx.WriteJSON(w, http.StatusBadRequest, map[string]any{
		"error":    msg,
		"code":     "AUTH_VALIDATION_FAILED",
		"strength": st,
	})
}

// passwordStrength scores a candidate password for the meter on the sign-up,
// reset and change-password screens.
//
// It is public because sign-up and reset have no session. It never stores or
// logs the password, and it is rate-limited per address so it cannot be used
// to test the blocklist at speed. When the caller is signed in, the account's
// own name and email are added to the hints, so the change-password meter
// refuses them just as the change itself will.
func (h *Handler) passwordStrength(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Password string `json:"password"`
		Email    string `json:"email"`
		Name     string `json:"display_name"`
	}
	if err := httpx.DecodeJSON(r, &req); err != nil {
		writeCode(w, http.StatusBadRequest, "AUTH_VALIDATION_FAILED", "invalid request body")
		return
	}
	if len(req.Password) > 4*auth.MaxPasswordLength {
		writeCode(w, http.StatusBadRequest, "AUTH_VALIDATION_FAILED", auth.ReasonTooLong)
		return
	}
	hints := auth.PasswordHints{Email: strings.TrimSpace(req.Email), Name: req.Name}
	if raw := auth.BearerToken(r); raw != "" {
		if c, err := auth.ParseToken(h.cfg.JWTSecret, raw); err == nil && c.Sub != "" {
			if u, uerr := h.users.ByID(r.Context(), c.Sub); uerr == nil && u != nil {
				hints = auth.PasswordHints{Email: u.Email, Name: u.DisplayName}
			}
		}
	}
	httpx.WriteJSON(w, http.StatusOK, h.checkPassword(r.Context(), req.Password, hints))
}
