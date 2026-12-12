package auth

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/Teamthy/i-confess/internal/httpx"
	"github.com/golang-jwt/jwt/v5"
	"golang.org/x/crypto/bcrypt"
)

var ErrUnauthorized = errors.New("unauthorized")

// Claims are the JWT claims issued to authenticated users and admins.
type Claims struct {
	Sub   string `json:"sub"`
	Email string `json:"email"`
	Role  string `json:"role,omitempty"` // admin role if present, else ""
	// SessionID binds the token to a server-side session row so it can be
	// revoked. Without it a signed token is valid until expiry no matter what
	// the user or an admin does (S28, S54).
	SessionID string `json:"sid,omitempty"`
	jwt.RegisteredClaims
}

// hashCost is the bcrypt work factor.
//
// Production uses bcrypt.DefaultCost (10). Tests lower it because the suite
// hashes hundreds of passwords and the cost is deliberately slow — at default
// cost the race-enabled run takes over five minutes, which is long enough that
// people stop running it. The reduction is confined to tests; a test cannot
// change what production uses because nothing exported sets it.
var hashCost = bcrypt.DefaultCost

// SetHashCostForTesting lowers the bcrypt work factor. Test-only: production
// never calls it, and the default remains bcrypt.DefaultCost.
func SetHashCostForTesting(cost int) { hashCost = cost }

func HashPassword(pw string) (string, error) {
	b, err := bcrypt.GenerateFromPassword([]byte(pw), hashCost)
	return string(b), err
}

func CheckPassword(hash, pw string) bool {
	return bcrypt.CompareHashAndPassword([]byte(hash), []byte(pw)) == nil
}

// SignToken issues an access token. Prefer SignSessionToken: a token with no
// session id cannot be revoked.
func SignToken(secret, ttl, sub, email, role string) (string, error) {
	return SignSessionToken(secret, ttl, sub, email, role, "")
}

// SignSessionToken issues an access token bound to a server-side session.
// fallbackTokenTTL is used when a token TTL cannot be parsed. Short on purpose.
const FallbackTokenTTL = 15 * time.Minute

func SignSessionToken(secret, ttl, sub, email, role, sessionID string) (string, error) {
	d, err := time.ParseDuration(ttl)
	if err != nil {
		// Fail short, never long. This path means TOKEN_TTL was unparseable;
		// issuing a 30-day token because a config value had a typo in it turns a
		// configuration mistake into a month-long window on a stolen token.
		// config.Validate rejects an unparseable value at boot, so reaching here
		// at all is already a bug.
		d = FallbackTokenTTL
	}
	return SignSessionTokenFor(secret, d, sub, email, role, sessionID)
}

// SignSessionTokenFor is SignSessionToken with the lifetime as a duration.
// Sign-in uses it to make the access token end no later than its session.
func SignSessionTokenFor(secret string, d time.Duration, sub, email, role, sessionID string) (string, error) {
	if d <= 0 {
		d = time.Second
	}
	claims := Claims{
		Sub:       sub,
		Email:     email,
		Role:      role,
		SessionID: sessionID,
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   sub,
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(d)),
			IssuedAt:  jwt.NewNumericDate(time.Now()),
			Issuer:    "i-confess",
		},
	}
	return jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString([]byte(secret))
}

func ParseToken(secret, tokenStr string) (*Claims, error) {
	token, err := jwt.ParseWithClaims(tokenStr, &Claims{}, func(t *jwt.Token) (any, error) {
		if _, ok := t.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, errors.New("unexpected signing method")
		}
		return []byte(secret), nil
	})
	if err != nil || !token.Valid {
		return nil, ErrUnauthorized
	}
	claims, ok := token.Claims.(*Claims)
	if !ok {
		return nil, ErrUnauthorized
	}
	return claims, nil
}

// ParseTokenIgnoringExpiry checks a token's signature and signing method but
// not its expiry. It exists for one caller: refreshing a "Remember me"
// session whose short-lived access token has aged out while the session
// itself is still live. The caller must then confirm the session server-side;
// an expired token alone authorises nothing.
func ParseTokenIgnoringExpiry(secret, tokenStr string) (*Claims, error) {
	token, err := jwt.ParseWithClaims(tokenStr, &Claims{}, func(t *jwt.Token) (any, error) {
		if _, ok := t.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, errors.New("unexpected signing method")
		}
		return []byte(secret), nil
	}, jwt.WithoutClaimsValidation())
	if err != nil || !token.Valid {
		return nil, ErrUnauthorized
	}
	claims, ok := token.Claims.(*Claims)
	if !ok || claims.SessionID == "" {
		return nil, ErrUnauthorized
	}
	return claims, nil
}

// BearerToken returns the raw bearer token from a request, or "".
func BearerToken(r *http.Request) string {
	h := r.Header.Get("Authorization")
	if !strings.HasPrefix(h, "Bearer ") {
		return ""
	}
	return strings.TrimPrefix(h, "Bearer ")
}

// WithClaims returns r carrying c, as the auth middleware does.
func WithClaims(r *http.Request, c *Claims) *http.Request { return withClaims(r, c) }

// Middleware returns an http middleware that requires a valid bearer token.
func Middleware(secret string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			c, err := fromRequest(secret, r)
			if err != nil {
				httpx.WriteJSON(w, http.StatusUnauthorized, map[string]string{"error": "unauthorized"})
				return
			}
			next.ServeHTTP(w, withClaims(r, c))
		})
	}
}

// AdminMiddleware requires a valid token AND an admin role.
func AdminMiddleware(secret string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			c, err := fromRequest(secret, r)
			if err != nil || c.Role == "" {
				httpx.WriteJSON(w, http.StatusForbidden, map[string]string{"error": "admin access required"})
				return
			}
			next.ServeHTTP(w, withClaims(r, c))
		})
	}
}

func fromRequest(secret string, r *http.Request) (*Claims, error) {
	h := r.Header.Get("Authorization")
	if !strings.HasPrefix(h, "Bearer ") {
		return nil, ErrUnauthorized
	}
	return ParseToken(secret, strings.TrimPrefix(h, "Bearer "))
}

type ctxKey int

const ClaimsKey ctxKey = 0

func withClaims(r *http.Request, c *Claims) *http.Request {
	return r.WithContext(context.WithValue(r.Context(), ClaimsKey, c))
}

// FromContext returns the claims attached by the middleware (nil if absent).
func FromContext(r *http.Request) *Claims {
	c, _ := r.Context().Value(ClaimsKey).(*Claims)
	return c
}

// RoleBasedMiddleware restricts access to specific admin roles.
func RoleBasedMiddleware(secret string, allowedRoles ...string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			c, err := fromRequest(secret, r)
			if err != nil || c.Role == "" {
				httpx.WriteJSON(w, http.StatusForbidden, map[string]string{"error": "admin access required"})
				return
			}

			// SUPER_ADMIN is admitted everywhere. Without this, a super admin
			// would be locked out of every role-scoped route, which in an
			// incident is exactly when full access is needed.
			allowed := c.Role == RoleSuperAdmin
			for _, role := range allowedRoles {
				if c.Role == role {
					allowed = true
					break
				}
			}

			if !allowed {
				httpx.WriteJSON(w, http.StatusForbidden, map[string]string{"error": "insufficient permissions"})
				return
			}

			next.ServeHTTP(w, withClaims(r, c))
		})
	}
}

// IsAdmin checks if the claims indicate an admin user.
func IsAdmin(c *Claims) bool {
	return c != nil && c.Role != ""
}

// HasRole checks if the claims have a specific admin role.
func HasRole(c *Claims, role string) bool {
	return c != nil && c.Role == role
}

// HasAnyRole checks if the claims have any of the specified admin roles.
func HasAnyRole(c *Claims, roles ...string) bool {
	if c == nil || c.Role == "" {
		return false
	}
	for _, r := range roles {
		if c.Role == r {
			return true
		}
	}
	return false
}

// List of valid admin roles for reference.
const (
	RoleSuperAdmin     = "super_admin"
	RoleContentAdmin   = "content_admin"
	RoleAudioProducer  = "audio_producer"
	RoleTheologicalRev = "theological_reviewer"
	RoleSupportAdmin   = "support_admin"
	RoleAnalyticsAdmin = "analytics_admin"
	// RoleVoiceManager administers voice rights: the highest-consequence
	// permission in the product, held separately from content and audio roles.
	RoleVoiceManager = "voice_manager"
	// RoleMLEngineer freezes datasets and runs training (§65). It cannot touch
	// rights: a training run still needs a grant that voice_manager approved.
	RoleMLEngineer = "ml_engineer"
	// RoleAuditor reads voice audit logs, metrics and models, and changes nothing.
	RoleAuditor = "auditor"
)
