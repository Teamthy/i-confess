package seed

// Seed users: one sign-in per kind of account, for local development.
//
// The repository is public, so no password lives in it. Each run either
// generates a fresh random password per account or uses SEED_PASSWORD for all
// of them, and the caller prints the result to the person running it. Running
// it again resets the same accounts to the new passwords rather than creating
// duplicates, so a lost credential is fixed by running it once more.
//
// It refuses to run outside ENV=development or ENV=test, the same rule the demo
// catalogue seed follows, because a known-role account with a password printed
// to a terminal is exactly what production must never contain.

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"math/big"
	"sort"
	"strings"
	"time"

	"github.com/Teamthy/i-confess/internal/auth"
	"github.com/Teamthy/i-confess/internal/db"
	"github.com/Teamthy/i-confess/internal/mfa"
	"github.com/Teamthy/i-confess/internal/models"
	"github.com/Teamthy/i-confess/internal/store"
)

// SeedEmailDomain is the domain every seeded account uses. .dev is a real TLD
// owned by Google, but iconfess.dev is ours and these addresses never receive
// mail in development (the mailer logs instead of sending).
const SeedEmailDomain = "iconfess.dev"

// SeedAccount is one account the seed created or reset, with the credentials
// to sign in as it. It is returned to the caller and never stored.
type SeedAccount struct {
	Email    string
	Name     string
	Kind     string // "listener" or "admin"
	Plan     string // free | premium (listeners)
	Role     string // admin role, empty for listeners
	Password string

	// Set only when the seed enrolled a second factor (UserSeedOptions.WithMFA).
	TOTPSecret    string
	OTPAuthURI    string
	RecoveryCodes []string

	Favourites int
	StreakDays int
}

// UserSeedOptions controls SeedUsers.
type UserSeedOptions struct {
	// Env is the deployment environment. Anything other than development,
	// test or empty is refused.
	Env string
	// Password, when set, is used for every account. It must pass the same
	// policy as a real registration. Empty means generate one per account.
	Password string
	// WithMFA enrols an authenticator (TOTP) factor for every admin account so
	// the production sign-in path (ADMIN_MFA_REQUIRED=true) can be exercised
	// locally. Without it, admin 2FA is removed from the seeded admins, which
	// is what development needs: ADMIN_MFA_REQUIRED is off there by default.
	WithMFA bool
	// MFAKey encrypts the stored TOTP secret. It must be the API's JWT_SECRET,
	// or the API cannot decrypt the factor at sign-in.
	MFAKey string
	// Now is the clock for listening history. Zero means time.Now().
	Now time.Time
}

// RefuseOutsideDev returns an error unless env is development, test or empty
// (empty is what config treats as development).
func RefuseOutsideDev(env string) error {
	switch strings.ToLower(strings.TrimSpace(env)) {
	case "", "development", "test":
		return nil
	}
	return fmt.Errorf("seed users: refused in ENV=%q; seeded logins exist only for development and test", env)
}

type accountPlan struct {
	email, name, kind, plan, role, tz string
	favourites, streak                int
}

// seedAccountPlans is the fixed list of accounts: two listeners and one admin
// per system role (the legacy broad "admin" role is left out on purpose).
func seedAccountPlans() []accountPlan {
	roles := make([]string, 0, len(auth.SystemRoles))
	for name := range auth.SystemRoles {
		if name == "admin" {
			continue
		}
		roles = append(roles, name)
	}
	// Most powerful first, then by name, so the printed table is stable.
	sort.Slice(roles, func(i, j int) bool {
		li, lj := auth.SystemRoles[roles[i]].Level, auth.SystemRoles[roles[j]].Level
		if li != lj {
			return li > lj
		}
		return roles[i] < roles[j]
	})
	plans := make([]accountPlan, 0, 2+len(roles))
	plans = append(plans,
		accountPlan{email: "free@" + SeedEmailDomain, name: "Free Listener", kind: "listener", plan: "free", tz: "Africa/Lagos", favourites: 4, streak: 3},
		accountPlan{email: "premium@" + SeedEmailDomain, name: "Premium Listener", kind: "listener", plan: "premium", tz: "Africa/Lagos", favourites: 8, streak: 12},
	)
	for _, r := range roles {
		def := auth.SystemRoles[r]
		plans = append(plans, accountPlan{
			email: strings.ReplaceAll(r, "_", "-") + "@" + SeedEmailDomain,
			name:  def.DisplayName,
			kind:  "admin", plan: "free", role: r, tz: "Africa/Lagos",
			favourites: 2, streak: 1,
		})
	}
	return plans
}

// SeedUsers creates or resets every seed account and returns the credentials.
// The canonical catalogue must already exist (EnsureContent) for favourites
// and history to have something to point at; with an empty catalogue the
// accounts are still created, just with no listening data.
func SeedUsers(ctx context.Context, conn *db.DB, opts UserSeedOptions) ([]SeedAccount, error) {
	if err := RefuseOutsideDev(opts.Env); err != nil {
		return nil, err
	}
	if opts.Password != "" {
		if err := auth.ValidatePassword(opts.Password); err != nil {
			return nil, fmt.Errorf("SEED_PASSWORD rejected by the password policy: %w", err)
		}
	}
	if opts.WithMFA && opts.MFAKey == "" {
		return nil, errors.New("seed users: enrolling 2FA needs the API's JWT_SECRET to encrypt the factor")
	}
	clock := opts.Now
	if clock.IsZero() {
		clock = time.Now()
	}

	confessions, err := publishedConfessionIDs(ctx, conn, 40)
	if err != nil {
		return nil, err
	}
	categories, err := firstCategoryIDs(ctx, conn, 3)
	if err != nil {
		return nil, err
	}

	users := store.NewUserStore(conn)
	engagement := store.NewEngagementStore(conn)

	var out []SeedAccount
	for _, p := range seedAccountPlans() {
		pw := opts.Password
		if pw == "" {
			if pw, err = generatePassword(); err != nil {
				return nil, err
			}
		}
		hash, err := auth.HashPassword(pw)
		if err != nil {
			return nil, err
		}

		u, _, err := users.ByEmail(ctx, p.email)
		switch {
		case errors.Is(err, store.ErrNotFound):
			if u, err = users.Create(ctx, p.email, hash, p.name, p.tz); err != nil {
				return nil, fmt.Errorf("create %s: %w", p.email, err)
			}
		case err != nil:
			return nil, err
		default:
			// Reset: new password, active, and every old session revoked so a
			// token issued under the previous password stops working.
			if err := users.UpdatePassword(ctx, u.ID, hash); err != nil {
				return nil, err
			}
			if err := users.SetStatus(ctx, u.ID, "active"); err != nil {
				return nil, err
			}
			if err := users.RevokeAllSessions(ctx, u.ID); err != nil {
				return nil, err
			}
		}
		if err := users.SetEmailVerified(ctx, u.ID, true); err != nil {
			return nil, err
		}

		acct := SeedAccount{Email: p.email, Name: p.name, Kind: p.kind, Plan: p.plan, Role: p.role, Password: pw}

		// Role.
		if p.role != "" {
			if err := users.SetAdminRole(ctx, u.ID, p.role); err != nil {
				return nil, err
			}
		} else if err := users.RemoveAdminRole(ctx, u.ID); err != nil {
			return nil, err
		}

		// Plan. An admin override row (no expiry, provider empty) is what the
		// admin console writes for a comp, so it is the honest shape here too.
		if err := users.SetSubscription(ctx, u.ID, p.plan, "active"); err != nil {
			return nil, err
		}

		// Second factor (admins only).
		if p.role != "" {
			if opts.WithMFA {
				if err := enrolTOTP(ctx, users, u.ID, opts.MFAKey, &acct); err != nil {
					return nil, fmt.Errorf("enrol 2FA for %s: %w", p.email, err)
				}
			} else if err := users.DisableMFA(ctx, u.ID); err != nil {
				return nil, err
			}
		}

		// Interests, favourites and listening history.
		for i, cid := range categories {
			if err := users.UpsertInterest(ctx, u.ID, cid, 1.0-float64(i)*0.2, "EXPLICIT_SELECTION"); err != nil {
				return nil, err
			}
		}
		for i := 0; i < p.favourites && i < len(confessions); i++ {
			if _, err := engagement.AddFavorite(ctx, u.ID, "confession", confessions[i]); err != nil {
				return nil, err
			}
			acct.Favourites++
		}
		if len(confessions) > 0 {
			if err := seedHistory(ctx, conn, engagement, u.ID, confessions, p.streak, clock); err != nil {
				return nil, err
			}
			acct.StreakDays = p.streak
		}

		out = append(out, acct)
	}
	return out, nil
}

// seedHistory replaces the account's listening history with one completed play
// per day for the last `days` days, ending a few minutes ago. The web app
// derives the streak from consecutive days of history ending today.
func seedHistory(ctx context.Context, conn *db.DB, engagement *store.EngagementStore, userID string, confessions []string, days int, clock time.Time) error {
	if _, err := conn.ExecContext(ctx, `DELETE FROM playback_history WHERE user_id = ?`, userID); err != nil {
		return err
	}
	at := clock.UTC().Add(-5 * time.Minute)
	for d := 0; d < days; d++ {
		rec := &models.PlaybackRecord{
			UserID:          userID,
			ConfessionID:    confessions[d%len(confessions)],
			DurationSeconds: 60,
			Completed:       true,
			ListenedAt:      at.Add(-time.Duration(d) * 24 * time.Hour).Format(time.RFC3339),
		}
		if err := engagement.RecordPlayback(ctx, rec); err != nil {
			return err
		}
	}
	return nil
}

func enrolTOTP(ctx context.Context, users *store.UserStore, userID, key string, acct *SeedAccount) error {
	secret, err := mfa.GenerateSecret()
	if err != nil {
		return err
	}
	enc, err := mfa.EncryptSecret(secret, key)
	if err != nil {
		return err
	}
	if err := users.BeginMFAEnrolment(ctx, userID, enc); err != nil {
		return err
	}
	codes, hashes, err := mfa.GenerateRecoveryCodes()
	if err != nil {
		return err
	}
	if err := users.ConfirmMFA(ctx, userID, hashes, 0); err != nil {
		return err
	}
	acct.TOTPSecret = secret
	acct.OTPAuthURI = mfa.ProvisioningURI(secret, acct.Email, "I CONFESS (dev)")
	acct.RecoveryCodes = codes
	return nil
}

func publishedConfessionIDs(ctx context.Context, conn *db.DB, limit int) ([]string, error) {
	return ids(ctx, conn,
		`SELECT id FROM confessions WHERE status = 'published' AND deleted_at IS NULL
		 ORDER BY created_at, id LIMIT ?`, limit)
}

func firstCategoryIDs(ctx context.Context, conn *db.DB, limit int) ([]string, error) {
	return ids(ctx, conn,
		`SELECT id FROM categories WHERE status = 'published' ORDER BY sort_order, id LIMIT ?`, limit)
}

func ids(ctx context.Context, conn *db.DB, q string, args ...any) ([]string, error) {
	rows, err := conn.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

// passwordAlphabet leaves out characters people misread (0/O, 1/l/I).
const passwordAlphabet = "abcdefghijkmnpqrstuvwxyzABCDEFGHJKLMNPQRSTUVWXYZ23456789"

// generatePassword returns four groups of five random characters, e.g.
// "Hk7mQ-p2xRt-...": about 116 bits, easy to read off a terminal.
func generatePassword() (string, error) {
	groups := make([]string, 4)
	max := big.NewInt(int64(len(passwordAlphabet)))
	for g := range groups {
		var b strings.Builder
		for i := 0; i < 5; i++ {
			n, err := rand.Int(rand.Reader, max)
			if err != nil {
				return "", err
			}
			b.WriteByte(passwordAlphabet[n.Int64()])
		}
		groups[g] = b.String()
	}
	pw := strings.Join(groups, "-")
	if err := auth.ValidatePassword(pw); err != nil {
		return "", err
	}
	return pw, nil
}
