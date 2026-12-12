package auth

import (
	"context"
	"net/http"
	"strings"

	"github.com/Teamthy/i-confess/internal/httpx"
)

// Server-side session validation (§3, §22, §28, §29, §54, §56, §80).
//
// A signed JWT proves only that we issued it at some point. It does not prove
// the session is still honoured, that the account is still active, or that the
// user has not logged out. Treating signature validity as authority is what
// makes "log out all devices" a lie and leaves a stolen token working until it
// expires.
//
// Every authenticated request therefore consults a SessionValidator. The cost
// is one indexed lookup; the alternative is tokens that cannot be revoked.

// SessionState is the outcome of validating a token's session.
type SessionState struct {
	Valid bool
	// Reason is a stable machine-readable code the client maps to a message.
	Reason string
	// Role is the authoritative admin role, read at request time rather than
	// trusted from the token: a demoted admin must lose access immediately (§56).
	Role string
	// MFAVerified reports whether this session was created after the account's
	// enrolled second factor (if any) was satisfied. Privileged routes refuse
	// sessions that are not MFA-verified (§41, §42).
	MFAVerified bool
}

// Stable reason codes (§49).
const (
	ReasonSessionRevoked   = "AUTH_SESSION_REVOKED"
	ReasonSessionExpired   = "AUTH_SESSION_EXPIRED"
	ReasonAccountSuspended = "AUTH_ACCOUNT_SUSPENDED"
	ReasonAccountDeleted   = "AUTH_ACCOUNT_DELETED"
	ReasonTokenInvalid     = "AUTH_TOKEN_INVALID"
	// ReasonTokenReused signals that a rotated session was presented again,
	// which indicates the token was copied (PRD S49).
	ReasonTokenReused = "AUTH_TOKEN_REUSED"
)

// SessionValidator answers whether a token's session is still honoured.
//
// Implementations must be cheap: this runs on every authenticated request.
type SessionValidator interface {
	// ValidateSession checks the session id and account status for a user.
	// An empty sessionID means the token predates session binding.
	ValidateSession(ctx context.Context, userID, sessionID string) SessionState
}

// MiddlewareWithSessions authenticates a request and confirms the session is
// still live. This should be preferred over Middleware everywhere.
func MiddlewareWithSessions(secret string, v SessionValidator) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			c, err := fromRequest(secret, r)
			if err != nil {
				unauthorized(w, ReasonTokenInvalid, "unauthorized")
				return
			}
			if v != nil {
				state := v.ValidateSession(r.Context(), c.Sub, c.SessionID)
				if !state.Valid {
					unauthorized(w, state.Reason, reasonMessage(state.Reason))
					return
				}
				// The database is authoritative for role, not the token.
				c.Role = state.Role
			}
			next.ServeHTTP(w, withClaims(r, c))
		})
	}
}

// PermissionSource supplies the permissions an account holds through custom
// roles (roles a super admin defined in the console, stored in the database).
//
// A SessionValidator may also implement it. When it does, a route level can
// admit an account by what its custom roles grant, not only by the built-in
// role names the level lists.
type PermissionSource interface {
	CustomPermissions(ctx context.Context, userID string) []Permission
}

// LevelRule is one entry of the route rulebook: the built-in roles a level
// names, and the permission (any one of) that admits a custom role there.
// Read applies to GET and HEAD, Write to every other method. A rule with no
// permissions admits no custom role (super-admin-only levels).
type LevelRule struct {
	Roles []string
	Read  []Permission
	Write []Permission
}

// Needs returns the permissions, any one of which admits a custom role to a
// request with this method.
func (r LevelRule) Needs(method string) []Permission {
	switch method {
	case http.MethodGet, http.MethodHead, http.MethodOptions:
		return r.Read
	}
	return r.Write
}

// GrantsAny reports whether granted covers any one of need, honouring the
// "*" and "prefix:*" forms the same way HasPermission does for built-in roles.
func GrantsAny(granted, need []Permission) bool {
	for _, n := range need {
		for _, g := range granted {
			if g == PermSuperAll || g == n {
				return true
			}
			if strings.HasSuffix(string(g), ":*") && strings.HasPrefix(string(n), strings.TrimSuffix(string(g), "*")) {
				return true
			}
		}
	}
	return false
}

// RequireRoleWithSessions restricts access to named roles and validates the
// session, so a revoked or demoted admin loses access immediately.
//
// SUPER_ADMIN is admitted everywhere; every other role must be listed.
func RequireRoleWithSessions(secret string, v SessionValidator, allowed ...string) func(http.Handler) http.Handler {
	return RequireLevel(secret, v, LevelRule{Roles: allowed})
}

// RequireLevel enforces one rulebook entry.
//
// SUPER_ADMIN is admitted everywhere. A built-in role is admitted when the
// level names it. Otherwise, when the validator can say what the account's
// custom roles grant, the account is admitted if they grant the permission the
// rule asks for this method. Either way, privileged work then needs a session
// that passed a second factor.
func RequireLevel(secret string, v SessionValidator, rule LevelRule) func(http.Handler) http.Handler {
	permitted := make(map[string]bool, len(rule.Roles)+1)
	permitted[RoleSuperAdmin] = true
	for _, role := range rule.Roles {
		permitted[role] = true
	}
	source, _ := v.(PermissionSource)
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			c, err := fromRequest(secret, r)
			if err != nil {
				forbidden(w, "admin access required")
				return
			}
			role := c.Role
			var state SessionState
			if v != nil {
				state = v.ValidateSession(r.Context(), c.Sub, c.SessionID)
				if !state.Valid {
					unauthorized(w, state.Reason, reasonMessage(state.Reason))
					return
				}
				role = state.Role
			}
			admitted := role != "" && permitted[role]
			if !admitted && source != nil {
				if need := rule.Needs(r.Method); len(need) > 0 {
					admitted = GrantsAny(source.CustomPermissions(r.Context(), c.Sub), need)
				}
			}
			if !admitted {
				// Deliberately does not reveal which roles would suffice.
				forbidden(w, "your role does not permit this action")
				return
			}
			// Every privileged role requires a session that passed a second
			// factor. A password-only or federated session that skipped the
			// enrolled factor is refused here, before any admin work runs.
			if v != nil && !state.MFAVerified {
				forbiddenCode(w, "AUTH_MFA_REQUIRED", "this action requires a second factor")
				return
			}
			c.Role = role
			next.ServeHTTP(w, withClaims(r, c))
		})
	}
}

// RequirePermission checks that the authenticated role grants a specific permission.
// Super admin bypasses all permission checks.
func RequirePermission(secret string, v SessionValidator, perm Permission) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			c, err := fromRequest(secret, r)
			if err != nil {
				forbidden(w, "admin access required")
				return
			}
			role := c.Role
			if v != nil {
				state := v.ValidateSession(r.Context(), c.Sub, c.SessionID)
				if !state.Valid {
					unauthorized(w, state.Reason, reasonMessage(state.Reason))
					return
				}
				role = state.Role
				// Same rule as RequireRoleWithSessions: privileged work
				// needs a session that passed a second factor.
				if role != "" && !state.MFAVerified {
					forbiddenCode(w, "AUTH_MFA_REQUIRED", "this action requires a second factor")
					return
				}
			}
			if role == "" {
				forbidden(w, "admin access required")
				return
			}
			if !HasPermission(role, perm) {
				forbidden(w, "your role does not permit this action: "+string(perm))
				return
			}
			c.Role = role
			next.ServeHTTP(w, withClaims(r, c))
		})
	}
}

// RequireAnyPermission checks that role has any of the given permissions.
func RequireAnyPermission(secret string, v SessionValidator, perms ...Permission) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			c, err := fromRequest(secret, r)
			if err != nil {
				forbidden(w, "admin access required")
				return
			}
			role := c.Role
			if v != nil {
				state := v.ValidateSession(r.Context(), c.Sub, c.SessionID)
				if !state.Valid {
					unauthorized(w, state.Reason, reasonMessage(state.Reason))
					return
				}
				role = state.Role
				// Same rule as RequireRoleWithSessions: privileged work
				// needs a session that passed a second factor.
				if role != "" && !state.MFAVerified {
					forbiddenCode(w, "AUTH_MFA_REQUIRED", "this action requires a second factor")
					return
				}
			}
			if role == "" {
				forbidden(w, "admin access required")
				return
			}
			if !HasAnyPermission(role, perms...) {
				forbidden(w, "your role does not permit this action")
				return
			}
			c.Role = role
			next.ServeHTTP(w, withClaims(r, c))
		})
	}
}

func unauthorized(w http.ResponseWriter, code, msg string) {
	if code == "" {
		code = ReasonTokenInvalid
	}
	httpx.WriteJSON(w, http.StatusUnauthorized, map[string]string{
		"error": msg, "code": code,
	})
}

func forbidden(w http.ResponseWriter, msg string) {
	httpx.WriteJSON(w, http.StatusForbidden, map[string]string{
		"error": msg, "code": "AUTH_INSUFFICIENT_PERMISSION",
	})
}

// forbiddenCode writes a 403 with a stable machine-readable code, so clients
// can distinguish "wrong role" from "missing second factor".
func forbiddenCode(w http.ResponseWriter, code, msg string) {
	httpx.WriteJSON(w, http.StatusForbidden, map[string]string{
		"error": msg, "code": code,
	})
}

// reasonMessage maps a code to a message safe to show a user. It never
// discloses moderation detail (§80).
func reasonMessage(code string) string {
	switch code {
	case ReasonSessionRevoked:
		return "your session has ended, please sign in again"
	case ReasonSessionExpired:
		return "your session has expired, please sign in again"
	case ReasonTokenReused:
		return "you were signed out for security, please sign in again"
	case ReasonAccountSuspended:
		return "this account is not available"
	case ReasonAccountDeleted:
		return "this account is not available"
	default:
		return "unauthorized"
	}
}
