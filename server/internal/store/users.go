package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/Teamthy/i-confess/internal/db"

	"github.com/Teamthy/i-confess/internal/models"
	"github.com/google/uuid"
)

var ErrNotFound = errors.New("not found")

func now() string { return time.Now().UTC().Format(time.RFC3339) }

func newID() string { return uuid.NewString() }

// UserStore manages users, subscriptions, and admin roles.
type UserStore struct{ db *db.DB }

func NewUserStore(db *db.DB) *UserStore { return &UserStore{db: db} }

func (s *UserStore) Create(ctx context.Context, email, hash, name, tz string) (*models.User, error) {
	u := &models.User{ID: newID(), Email: email, DisplayName: name, Timezone: tz, Status: "active", CreatedAt: now()}
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO users (id, email, password_hash, display_name, timezone, status, created_at, updated_at)
		 VALUES (?,?,?,?,?,?,?,?)`,
		u.ID, u.Email, hash, u.DisplayName, u.Timezone, u.Status, u.CreatedAt, u.CreatedAt)
	if err != nil {
		return nil, err
	}
	// Every user gets a free subscription and default session preferences.
	_, _ = s.db.ExecContext(ctx,
		`INSERT INTO subscriptions (id, user_id, plan, status, created_at) VALUES (?,?,?,?,?)`,
		newID(), u.ID, "free", "active", now())
	_, _ = s.db.ExecContext(ctx,
		`INSERT INTO session_preferences (user_id, default_duration_seconds, updated_at) VALUES (?,1800,?)`,
		u.ID, now())
	return u, nil
}

func (s *UserStore) ByEmail(ctx context.Context, email string) (*models.User, string, error) {
	var u models.User
	var hash string
	err := s.db.QueryRowContext(ctx,
		`SELECT id, email, password_hash, COALESCE(display_name,''), timezone, status, created_at
		 FROM users WHERE email = ?`, email).
		Scan(&u.ID, &u.Email, &hash, &u.DisplayName, &u.Timezone, &u.Status, &u.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, "", ErrNotFound
	}
	if err != nil {
		return nil, "", err
	}
	return &u, hash, nil
}

func (s *UserStore) ByID(ctx context.Context, id string) (*models.User, error) {
	var u models.User
	err := s.db.QueryRowContext(ctx,
		`SELECT id, email, COALESCE(display_name,''), timezone, status, created_at FROM users WHERE id = ?`, id).
		Scan(&u.ID, &u.Email, &u.DisplayName, &u.Timezone, &u.Status, &u.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &u, nil
}

func (s *UserStore) AdminRole(ctx context.Context, userID string) (string, error) {
	var role string
	err := s.db.QueryRowContext(ctx,
		`SELECT role FROM admin_users WHERE user_id = ?`, userID).Scan(&role)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return role, err
}

func (s *UserStore) SetAdminRole(ctx context.Context, userID, role string) error {
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO admin_users (id, user_id, role, created_at) VALUES (?,?,?,?)
		 ON CONFLICT(user_id) DO UPDATE SET role = excluded.role`,
		newID(), userID, role, now())
	return err
}

// Subscription returns the plan a user is entitled to right now (IC-003).
//
// Entitlement is decided by the row's status *and* its clock: a subscription
// whose paid period has ended grants nothing even though the status column may
// still read active. The previous implementation filtered on status alone and
// therefore kept a lapsed subscriber premium indefinitely, because nothing
// rewrites the row at the instant a period ends.
func (s *UserStore) Subscription(ctx context.Context, userID string) (string, error) {
	sub, err := s.SubscriptionRecord(ctx, userID)
	if err != nil {
		return "", err
	}
	if sub == nil || !sub.Entitled(time.Now().UTC()) {
		return "free", nil
	}
	return sub.Plan, nil
}

// SubscriptionRecord returns the user's current subscription row, or nil when
// the user has none.
func (s *UserStore) SubscriptionRecord(ctx context.Context, userID string) (*models.Subscription, error) {
	var (
		sub        models.Subscription
		startedAt  sql.NullString
		endsAt     sql.NullString
		updatedAt  sql.NullString
		provider   sql.NullString
		providerTX sql.NullString
		originalTX sql.NullString
		productID  sql.NullString
		storeEnv   sql.NullString
		autoRenew  sql.NullBool
		verifiedAt sql.NullString
		token      sql.NullString
	)
	err := s.db.QueryRowContext(ctx,
		`SELECT id, user_id, plan, status, started_at, ends_at, created_at, updated_at,
		        provider, provider_transaction_id, original_transaction_id, product_id,
		        store_environment, auto_renew, last_verified_at, purchase_token
		   FROM subscriptions WHERE user_id = ? ORDER BY created_at DESC LIMIT 1`,
		userID).Scan(
		&sub.ID, &sub.UserID, &sub.Plan, &sub.Status, &startedAt, &endsAt, &sub.CreatedAt, &updatedAt,
		&provider, &providerTX, &originalTX, &productID, &storeEnv, &autoRenew, &verifiedAt, &token)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	sub.StartedAt = startedAt.String
	sub.EndsAt = endsAt.String
	sub.UpdatedAt = updatedAt.String
	sub.Provider = provider.String
	sub.ProviderTransactionID = providerTX.String
	sub.OriginalTransactionID = originalTX.String
	sub.ProductID = productID.String
	sub.StoreEnvironment = storeEnv.String
	sub.LastVerifiedAt = verifiedAt.String
	sub.PurchaseToken = token.String
	if autoRenew.Valid {
		value := autoRenew.Bool
		sub.AutoRenew = &value
	}
	return &sub, nil
}

// SubscriptionState returns the user's active plan and its status.
//
// Subscription deliberately returns only the plan, which is enough for an
// entitlement check but not for a client that has to say whether the plan is
// live. Showing "Premium" over an expired row is worse than showing nothing,
// because the user then reports the app as broken rather than lapsed.
func (s *UserStore) SubscriptionState(ctx context.Context, userID string) (plan, status string, err error) {
	sub, err := s.SubscriptionRecord(ctx, userID)
	if err != nil {
		return "", "", err
	}
	if sub == nil {
		return "free", "none", nil
	}
	// The effective status, not the stored one: a row whose period has ended is
	// reported as expired even while the column still reads active, because the
	// status column is what the store last said and nothing rewrites it when a
	// period lapses.
	return sub.Plan, sub.EffectiveStatus(time.Now().UTC()), nil
}

// SetSubscription is the administrative override: an operator decides an
// account is premium, and it stays that way until someone decides otherwise.
//
// It clears ends_at deliberately. A store-verified expiry left in place would
// silently re-expire the plan the operator just granted, which is the kind of
// bug that gets diagnosed as "the admin panel does not work".
func (s *UserStore) SetSubscription(ctx context.Context, userID, plan, status string) error {
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO subscriptions (id, user_id, plan, status, created_at, updated_at)
		 VALUES (?,?,?,?,?,?)
		 ON CONFLICT (user_id) DO UPDATE SET
		     plan = excluded.plan,
		     status = excluded.status,
		     ends_at = NULL,
		     updated_at = excluded.updated_at`,
		newID(), userID, plan, status, now(), now())
	return err
}

// VerifiedSubscription is what a store told us about a user's subscription.
//
// It mirrors the fields of a verified receipt rather than anything the client
// supplied: the handler that calls SaveVerifiedSubscription has already checked
// a signature or asked the store's API.
type VerifiedSubscription struct {
	Plan                  string
	Status                string
	ExpiresAt             string // RFC3339, empty when the store gave none
	Provider              string
	ProviderTransactionID string
	OriginalTransactionID string
	ProductID             string
	StoreEnvironment      string
	AutoRenew             *bool
	// PurchaseToken is Play's identifier for the subscription. Stored because
	// every later notification about this purchase carries the token and
	// nothing else that names the purchase.
	PurchaseToken string
}

// SaveVerifiedSubscription writes the result of a verified purchase.
//
// Upsert on user_id, which the unique index from migration 0010 makes
// well-defined. started_at is preserved on conflict so it records when the
// subscription first began rather than when it was last refreshed: a renewal
// must not reset the anniversary.
func (s *UserStore) SaveVerifiedSubscription(ctx context.Context, userID string, in VerifiedSubscription) error {
	ts := now()
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO subscriptions
		     (id, user_id, plan, status, started_at, ends_at, created_at, updated_at,
		      provider, provider_transaction_id, original_transaction_id, product_id,
		      store_environment, auto_renew, last_verified_at, purchase_token)
		 VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)
		 ON CONFLICT (user_id) DO UPDATE SET
		     plan = excluded.plan,
		     status = excluded.status,
		     ends_at = excluded.ends_at,
		     updated_at = excluded.updated_at,
		     provider = excluded.provider,
		     provider_transaction_id = excluded.provider_transaction_id,
		     original_transaction_id = excluded.original_transaction_id,
		     product_id = excluded.product_id,
		     store_environment = excluded.store_environment,
		     auto_renew = excluded.auto_renew,
		     last_verified_at = excluded.last_verified_at,
		     purchase_token = COALESCE(excluded.purchase_token, subscriptions.purchase_token),
		     started_at = COALESCE(subscriptions.started_at, excluded.started_at)`,
		newID(), userID, in.Plan, in.Status, ts, nullableString(in.ExpiresAt), ts, ts,
		nullableString(in.Provider), nullableString(in.ProviderTransactionID),
		nullableString(in.OriginalTransactionID), nullableString(in.ProductID),
		nullableString(in.StoreEnvironment), in.AutoRenew, ts, nullableString(in.PurchaseToken))
	return err
}

// SubscriptionOwner returns the user id a store purchase is already bound to.
//
// A receipt is a bearer token: presenting it proves the purchase happened, not
// that the presenter made it. Binding the store's original transaction id to
// one account is what stops the same genuine purchase from being redeemed by
// every account that obtains a copy of the string.
func (s *UserStore) SubscriptionOwner(ctx context.Context, provider, originalTransactionID string) (string, bool, error) {
	return s.SubscriptionOwnerFor(ctx, provider, originalTransactionID, "")
}

// SubscriptionOwnerFor is SubscriptionOwner with the provider's own purchase
// identifier as well.
//
// Play needs the second identifier: a first-time Play purchase has no linked
// purchase token, so the Apple-shaped check (original transaction id alone)
// finds nothing and would let a shared Play receipt be redeemed twice. The
// purchase token is the value Google repeats on every later notification, and
// it is unique per purchase.
func (s *UserStore) SubscriptionOwnerFor(ctx context.Context, provider, originalTransactionID, purchaseToken string) (string, bool, error) {
	if provider == "" {
		return "", false, nil
	}
	if originalTransactionID == "" && purchaseToken == "" {
		return "", false, nil
	}
	var userID string
	err := s.db.QueryRowContext(ctx,
		`SELECT user_id FROM subscriptions
		  WHERE provider = ?
		    AND ((? <> '' AND original_transaction_id = ?)
		      OR (? <> '' AND purchase_token = ?))`,
		provider, originalTransactionID, originalTransactionID,
		purchaseToken, purchaseToken).Scan(&userID)
	if errors.Is(err, sql.ErrNoRows) {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	return userID, true, nil
}

// nullableString maps an empty string to SQL NULL.
//
// The distinction is load-bearing for ends_at: NULL means "no clock", and the
// empty string would parse as an unparsable timestamp, which readers would have
// to special-case.
func nullableString(s string) any {
	if strings.TrimSpace(s) == "" {
		return nil
	}
	return s
}

// UpdatePassword updates a user's password hash.
func (s *UserStore) UpdatePassword(ctx context.Context, userID, newHash string) error {
	_, err := s.db.ExecContext(ctx,
		`UPDATE users SET password_hash = ?, updated_at = ? WHERE id = ?`,
		newHash, now(), userID)
	return err
}

// SetStatus updates a user's account status (active, suspended, deleted, etc).
func (s *UserStore) SetStatus(ctx context.Context, userID, status string) error {
	_, err := s.db.ExecContext(ctx,
		`UPDATE users SET status = ?, updated_at = ? WHERE id = ?`,
		status, now(), userID)
	return err
}

// RemoveAdminRole removes a user's admin privileges.
func (s *UserStore) RemoveAdminRole(ctx context.Context, userID string) error {
	_, err := s.db.ExecContext(ctx,
		`DELETE FROM admin_users WHERE user_id = ?`, userID)
	return err
}

// ListAdminsByRole returns all admins with a specific role.
func (s *UserStore) ListAdminsByRole(ctx context.Context, role string, limit int) ([]*models.User, error) {
	if limit <= 0 {
		limit = 100
	}
	rows, err := s.db.QueryContext(ctx,
		`SELECT u.id, u.email, COALESCE(u.display_name,''), u.timezone, u.status, u.created_at
		 FROM users u INNER JOIN admin_users a ON u.id = a.user_id
		 WHERE a.role = ? LIMIT ?`, role, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var users []*models.User
	for rows.Next() {
		var u models.User
		if err := rows.Scan(&u.ID, &u.Email, &u.DisplayName, &u.Timezone, &u.Status, &u.CreatedAt); err != nil {
			return nil, err
		}
		users = append(users, &u)
	}
	return users, rows.Err()
}

// ListAllAdmins returns all admin users.
func (s *UserStore) ListAllAdmins(ctx context.Context, limit int) ([]*models.User, error) {
	if limit <= 0 {
		limit = 100
	}
	rows, err := s.db.QueryContext(ctx,
		`SELECT u.id, u.email, COALESCE(u.display_name,''), u.timezone, u.status, u.created_at
		 FROM users u INNER JOIN admin_users a ON u.id = a.user_id
		 LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var users []*models.User
	for rows.Next() {
		var u models.User
		if err := rows.Scan(&u.ID, &u.Email, &u.DisplayName, &u.Timezone, &u.Status, &u.CreatedAt); err != nil {
			return nil, err
		}
		users = append(users, &u)
	}
	return users, rows.Err()
}

func (s *UserStore) UpsertProfile(ctx context.Context, userID, displayName, username, bio, avatarURL, timezone, locale, countryCode string) error {
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO user_profiles (id, user_id, display_name, username, bio, avatar_url, timezone, locale, country_code, created_at, updated_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		 ON CONFLICT(user_id) DO UPDATE SET display_name = excluded.display_name, username = excluded.username, bio = excluded.bio, avatar_url = excluded.avatar_url, timezone = excluded.timezone, locale = excluded.locale, country_code = excluded.country_code, updated_at = excluded.updated_at`,
		newID(), userID, displayName, username, bio, avatarURL, timezone, locale, countryCode, now(), now())
	return err
}

func (s *UserStore) GetProfile(ctx context.Context, userID string) (map[string]any, error) {
	row := s.db.QueryRowContext(ctx,
		`SELECT display_name, username, bio, avatar_url, timezone, locale, country_code, created_at, updated_at FROM user_profiles WHERE user_id = ?`, userID)
	var displayName, username, bio, avatarURL, timezone, locale, countryCode, createdAt, updatedAt string
	if err := row.Scan(&displayName, &username, &bio, &avatarURL, &timezone, &locale, &countryCode, &createdAt, &updatedAt); err != nil {
		return nil, err
	}
	return map[string]any{
		"user_id":      userID,
		"display_name": displayName,
		"username":     username,
		"bio":          bio,
		"avatar_url":   avatarURL,
		"timezone":     timezone,
		"locale":       locale,
		"country_code": countryCode,
		"created_at":   createdAt,
		"updated_at":   updatedAt,
	}, nil
}

func (s *UserStore) UpsertPreference(ctx context.Context, userID, key, value string) error {
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO user_preferences (id, user_id, default_duration, default_voice_id, autoplay, preferred_quality, download_over_wifi, notifications_enabled, recommendations_enabled, personalization_enabled, language, theme, updated_at)
		 VALUES (?, ?, COALESCE((SELECT default_duration FROM user_preferences WHERE user_id = ?), 1800), COALESCE((SELECT default_voice_id FROM user_preferences WHERE user_id = ?), ''), COALESCE((SELECT autoplay FROM user_preferences WHERE user_id = ?), 1), COALESCE((SELECT preferred_quality FROM user_preferences WHERE user_id = ?), 'standard'), COALESCE((SELECT download_over_wifi FROM user_preferences WHERE user_id = ?), 1), COALESCE((SELECT notifications_enabled FROM user_preferences WHERE user_id = ?), 1), COALESCE((SELECT recommendations_enabled FROM user_preferences WHERE user_id = ?), 1), COALESCE((SELECT personalization_enabled FROM user_preferences WHERE user_id = ?), 1), COALESCE((SELECT language FROM user_preferences WHERE user_id = ?), 'en'), COALESCE((SELECT theme FROM user_preferences WHERE user_id = ?), 'system'), ?)
		 ON CONFLICT(user_id) DO UPDATE SET `+key+` = excluded.`+key+`, updated_at = excluded.updated_at`,
		newID(), userID, userID, userID, userID, userID, userID, userID, userID, userID, userID, userID, now())
	return err
}

func (s *UserStore) GetPreferences(ctx context.Context, userID string) (map[string]any, error) {
	row := s.db.QueryRowContext(ctx,
		`SELECT default_duration, default_voice_id, autoplay, preferred_quality, download_over_wifi, notifications_enabled, recommendations_enabled, personalization_enabled, language, theme, updated_at FROM user_preferences WHERE user_id = ?`, userID)
	var defaultDuration int
	var defaultVoiceID, preferredQuality, language, theme, updatedAt sql.NullString
	var autoplay, downloadOverWifi, notificationsEnabled, recommendationsEnabled, personalizationEnabled int
	if err := row.Scan(&defaultDuration, &defaultVoiceID, &autoplay, &preferredQuality, &downloadOverWifi, &notificationsEnabled, &recommendationsEnabled, &personalizationEnabled, &language, &theme, &updatedAt); err != nil {
		return nil, err
	}
	return map[string]any{
		"user_id":                 userID,
		"default_duration":        defaultDuration,
		"default_voice_id":        defaultVoiceID.String,
		"autoplay":                autoplay == 1,
		"preferred_quality":       preferredQuality.String,
		"download_over_wifi":      downloadOverWifi == 1,
		"notifications_enabled":   notificationsEnabled == 1,
		"recommendations_enabled": recommendationsEnabled == 1,
		"personalization_enabled": personalizationEnabled == 1,
		"language":                language.String,
		"theme":                   theme.String,
		"updated_at":              updatedAt.String,
	}, nil
}

func (s *UserStore) UpsertInterest(ctx context.Context, userID, categoryID string, weight float64, source string) error {
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO user_interests (id, user_id, category_id, weight, source, created_at, updated_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?)
		 ON CONFLICT(user_id, category_id, source) DO UPDATE SET weight = excluded.weight, updated_at = excluded.updated_at`,
		newID(), userID, categoryID, weight, source, now(), now())
	return err
}

func (s *UserStore) ListInterests(ctx context.Context, userID string) ([]map[string]any, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT category_id, weight, source, created_at, updated_at FROM user_interests WHERE user_id = ? ORDER BY updated_at DESC`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []map[string]any
	for rows.Next() {
		var categoryID, source, createdAt, updatedAt string
		var weight float64
		if err := rows.Scan(&categoryID, &weight, &source, &createdAt, &updatedAt); err != nil {
			return nil, err
		}
		out = append(out, map[string]any{"category_id": categoryID, "weight": weight, "source": source, "created_at": createdAt, "updated_at": updatedAt})
	}
	return out, rows.Err()
}

func (s *UserStore) SetDefaultVoicePreference(ctx context.Context, userID, voiceID string) error {
	if _, err := s.db.ExecContext(ctx, `INSERT INTO user_voice_preferences (id, user_id, voice_id, is_default, created_at) VALUES (?, ?, ?, 1, ?) ON CONFLICT(user_id, voice_id) DO UPDATE SET is_default = 1`, newID(), userID, voiceID, now()); err != nil {
		return err
	}
	_, err := s.db.ExecContext(ctx, `UPDATE user_voice_preferences SET is_default = CASE WHEN voice_id = ? THEN 1 ELSE 0 END WHERE user_id = ?`, voiceID, userID)
	return err
}

func (s *UserStore) GetDefaultVoicePreference(ctx context.Context, userID string) (string, error) {
	var voiceID string
	err := s.db.QueryRowContext(ctx,
		`SELECT voice_id FROM user_voice_preferences WHERE user_id = ? AND is_default = 1 LIMIT 1`, userID).Scan(&voiceID)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrNotFound
	}
	return voiceID, err
}

func (s *UserStore) SetEmailVerified(ctx context.Context, userID string, verified bool) error {
	v := 0
	if verified {
		v = 1
	}
	_, err := s.db.ExecContext(ctx,
		`UPDATE users SET email_verified = ?, updated_at = ? WHERE id = ?`, v, now(), userID)
	return err
}

func (s *UserStore) CreateVerificationToken(ctx context.Context, userID, purpose, token string, minutes int) error {
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO email_verification_tokens (id, user_id, purpose, token, expires_at, created_at)
		 VALUES (?, ?, ?, ?, ?, ?)`, newID(), userID, purpose, token, time.Now().Add(time.Duration(minutes)*time.Minute).UTC().Format(time.RFC3339), now())
	return err
}

func (s *UserStore) VerifyEmailToken(ctx context.Context, userID, token string) (bool, error) {
	var expiresAt string
	var usedAt sql.NullString
	err := s.db.QueryRowContext(ctx,
		`SELECT expires_at, used_at FROM email_verification_tokens WHERE user_id = ? AND token = ? AND (used_at IS NULL)`, userID, token).
		Scan(&expiresAt, &usedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if time.Now().UTC().After(func() time.Time { t, _ := time.Parse(time.RFC3339, expiresAt); return t }()) {
		return false, nil
	}
	if _, err := s.db.ExecContext(ctx,
		`UPDATE email_verification_tokens SET used_at = ? WHERE user_id = ? AND token = ?`, now(), userID, token); err != nil {
		return false, err
	}
	if err := s.SetEmailVerified(ctx, userID, true); err != nil {
		return false, err
	}
	return true, nil
}

func (s *UserStore) CreatePasswordReset(ctx context.Context, userID, token string, minutes int) error {
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO password_reset_tokens (id, user_id, token, expires_at, created_at)
		 VALUES (?, ?, ?, ?, ?)`, newID(), userID, token, time.Now().Add(time.Duration(minutes)*time.Minute).UTC().Format(time.RFC3339), now())
	return err
}

func (s *UserStore) ResetPassword(ctx context.Context, userID, token, newHash string) error {
	var expiresAt string
	err := s.db.QueryRowContext(ctx,
		`SELECT expires_at FROM password_reset_tokens WHERE user_id = ? AND token = ? AND used_at IS NULL`, userID, token).Scan(&expiresAt)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	if time.Now().UTC().After(func() time.Time { t, _ := time.Parse(time.RFC3339, expiresAt); return t }()) {
		return errors.New("reset token expired")
	}
	if err := s.UpdatePassword(ctx, userID, newHash); err != nil {
		return err
	}
	_, err = s.db.ExecContext(ctx,
		`UPDATE password_reset_tokens SET used_at = ? WHERE user_id = ? AND token = ?`, now(), userID, token)
	return err
}

func (s *UserStore) UserIDByPasswordResetToken(ctx context.Context, token string) (string, error) {
	var userID string
	err := s.db.QueryRowContext(ctx,
		`SELECT user_id FROM password_reset_tokens WHERE token = ? AND used_at IS NULL`, token).Scan(&userID)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrNotFound
	}
	return userID, err
}

func (s *UserStore) UserIDByVerificationToken(ctx context.Context, token string) (string, error) {
	var userID string
	err := s.db.QueryRowContext(ctx,
		`SELECT user_id FROM email_verification_tokens WHERE token = ? AND used_at IS NULL`, token).Scan(&userID)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrNotFound
	}
	return userID, err
}

func (s *UserStore) RevokeAllSessions(ctx context.Context, userID string) error {
	_, err := s.db.ExecContext(ctx,
		`UPDATE refresh_tokens SET revoked_at = ? WHERE user_id = ? AND revoked_at IS NULL`, now(), userID)
	return err
}

func (s *UserStore) TrackDevice(ctx context.Context, userID, deviceID, platform, userAgent string) error {
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO user_devices (id, user_id, device_id, platform, user_agent, last_seen_at, created_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?)
		 ON CONFLICT(user_id, device_id) DO UPDATE SET platform = excluded.platform, user_agent = excluded.user_agent, last_seen_at = excluded.last_seen_at`,
		newID(), userID, deviceID, platform, userAgent, now(), now())
	return err
}

func (s *UserStore) ListDevices(ctx context.Context, userID string) ([]map[string]string, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT device_id, platform, user_agent, last_seen_at, revoked_at FROM user_devices WHERE user_id = ? ORDER BY last_seen_at DESC`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []map[string]string
	for rows.Next() {
		var deviceID, platform, userAgent, lastSeen, revoked sql.NullString
		if err := rows.Scan(&deviceID, &platform, &userAgent, &lastSeen, &revoked); err != nil {
			return nil, err
		}
		entry := map[string]string{
			"device_id":    deviceID.String,
			"platform":     platform.String,
			"user_agent":   userAgent.String,
			"last_seen_at": lastSeen.String,
			"revoked_at":   revoked.String,
		}
		out = append(out, entry)
	}
	return out, rows.Err()
}

func (s *UserStore) RecordSecurityEvent(ctx context.Context, userID, eventType, ip, userAgent string, metadata map[string]string) error {
	jsonMeta := "{}"
	if len(metadata) > 0 {
		b, err := json.Marshal(metadata)
		if err != nil {
			return err
		}
		jsonMeta = string(b)
	}
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO security_events (id, user_id, event_type, ip_address, user_agent, metadata, created_at) VALUES (?, ?, ?, ?, ?, ?, ?)`,
		newID(), userID, eventType, ip, userAgent, jsonMeta, now())
	return err
}

func (s *UserStore) RecordConsent(ctx context.Context, userID, category, version, ip, userAgent string, granted bool) error {
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO consent_records (id, user_id, category, granted, version, ip_address, user_agent, created_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?)`, newID(), userID, category, boolToInt(granted), version, ip, userAgent, now())
	return err
}

func (s *UserStore) EnableMFA(ctx context.Context, userID, secret string) error {
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO mfa_secrets (user_id, secret, enabled, updated_at) VALUES (?, ?, 1, ?)
		 ON CONFLICT(user_id) DO UPDATE SET secret = excluded.secret, enabled = 1, updated_at = excluded.updated_at`,
		userID, secret, now())
	if err != nil {
		return err
	}
	_, err = s.db.ExecContext(ctx, `UPDATE users SET mfa_enabled = 1, updated_at = ? WHERE id = ?`, now(), userID)
	return err
}

func boolToInt(v bool) int {
	if v {
		return 1
	}
	return 0
}

// ---------------------------------------------------------------------------
// Auth sessions (PRD S22, S28, S29, S54)
// ---------------------------------------------------------------------------

// Note on refresh_tokens: the column is named token_hash but it holds a session
// identifier, not a hash. That is safe for the live mechanism - CreateAuthSession
// and RotateSession - because the identifier is embedded in a signed JWT and
// grants nothing on its own. It is not safe for a bearer token.
//
// Three functions that did store bearer tokens there in plaintext
// (CreateRefreshToken, RotateRefreshToken, RevokeRefreshToken) were removed.
// They had no production caller and were exercised only by tests, but their
// names invited exactly the mistake they embodied: wire one up and every refresh
// token becomes readable from a database dump or a leaked backup. If a bearer
// refresh token is ever introduced, store a hash of it and look it up by hash.

// CreateAuthSession opens a server-side session and returns its id, which is
// embedded in the access token so the token can later be revoked.
//
// mfaVerified records whether this session was created after the account's
// enrolled second factor (if any) was satisfied. Privileged routes refuse
// sessions that are not mfa_verified.
func (s *UserStore) CreateAuthSession(ctx context.Context, userID, platform, userAgent, ip string, ttl time.Duration, mfaVerified bool) (string, error) {
	return s.OpenAuthSession(ctx, userID, platform, userAgent, ip, ttl, mfaVerified, false)
}

// OpenAuthSession is CreateAuthSession with the "Remember me" choice. ttl is
// how long the session lives from now: the caller picks REMEMBER_TTL or
// SESSION_TTL. remember decides what a refresh does later (see
// RotateAuthSession).
func (s *UserStore) OpenAuthSession(ctx context.Context, userID, platform, userAgent, ip string, ttl time.Duration, mfaVerified, remember bool) (string, error) {
	id := uuid.New().String()
	expires := time.Now().UTC().Add(ttl).Format(time.RFC3339)
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO refresh_tokens (id, user_id, token_hash, platform, user_agent, ip_address, expires_at, created_at, last_used_at, mfa_verified, remember)
		VALUES (?,?,?,?,?,?,?,?,?,?,?)`,
		id, userID, id, nullIfEmpty(platform), nullIfEmpty(userAgent), nullIfEmpty(ip),
		expires, now(), now(), boolInt(mfaVerified), boolInt(remember))
	return id, err
}

// SessionStatus reports whether a session row is live and whether it passed
// a second factor.
type SessionStatus struct {
	Exists      bool
	Revoked     bool
	Expired     bool
	MFAVerified bool
	// Remember is the "Remember me" choice made at sign-in.
	Remember bool
	// ExpiresAt is when the session ends.
	ExpiresAt time.Time
}

// AuthSessionStatus looks up a single session.
func (s *UserStore) AuthSessionStatus(ctx context.Context, sessionID string) (SessionStatus, error) {
	var revokedAt sql.NullString
	var expiresAt string
	var mfaVerified, remember int
	err := s.db.QueryRowContext(ctx,
		`SELECT revoked_at, expires_at, COALESCE(mfa_verified, 0), COALESCE(remember, 0) FROM refresh_tokens WHERE id = ?`, sessionID).
		Scan(&revokedAt, &expiresAt, &mfaVerified, &remember)
	if errors.Is(err, sql.ErrNoRows) {
		return SessionStatus{}, nil
	}
	if err != nil {
		return SessionStatus{}, err
	}
	st := SessionStatus{Exists: true, Revoked: revokedAt.Valid && revokedAt.String != "", MFAVerified: mfaVerified == 1, Remember: remember == 1}
	if t, perr := time.Parse(time.RFC3339, expiresAt); perr == nil {
		st.ExpiresAt = t
		st.Expired = time.Now().UTC().After(t)
	}
	return st, nil
}

// RevokeAuthSession revokes one session, used for "sign out this device".
func (s *UserStore) RevokeAuthSession(ctx context.Context, userID, sessionID string) error {
	// Scoped by user_id so one user cannot revoke another's session (S71).
	_, err := s.db.ExecContext(ctx,
		`UPDATE refresh_tokens SET revoked_at = ? WHERE id = ? AND user_id = ? AND revoked_at IS NULL`,
		now(), sessionID, userID)
	return err
}

// RevokeSessionsExcept revokes every session but one, for "log out everywhere
// else" after a password change.
func (s *UserStore) RevokeSessionsExcept(ctx context.Context, userID, keepSessionID string) error {
	_, err := s.db.ExecContext(ctx,
		`UPDATE refresh_tokens SET revoked_at = ? WHERE user_id = ? AND id != ? AND revoked_at IS NULL`,
		now(), userID, keepSessionID)
	return err
}

// ListAuthSessions returns a user's live sessions for the security screen (S31).
func (s *UserStore) ListAuthSessions(ctx context.Context, userID string) ([]models.AuthSession, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT id, COALESCE(platform,''), COALESCE(user_agent,''), COALESCE(last_used_at,''), created_at, expires_at
		 FROM refresh_tokens
		 WHERE user_id = ? AND revoked_at IS NULL
		 ORDER BY created_at DESC`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []models.AuthSession{}
	for rows.Next() {
		var a models.AuthSession
		if err := rows.Scan(&a.ID, &a.Platform, &a.UserAgent, &a.LastUsedAt, &a.CreatedAt, &a.ExpiresAt); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

// AccountState is the authoritative account status plus admin role, read fresh
// on every authenticated request.
type AccountState struct {
	Status string
	Role   string
}

// AccountStateFor loads status and role in one query. This runs on the hot
// path, so it is a single indexed lookup rather than two round trips.
func (s *UserStore) AccountStateFor(ctx context.Context, userID string) (AccountState, error) {
	var st AccountState
	var role sql.NullString
	err := s.db.QueryRowContext(ctx,
		`SELECT u.status, (SELECT role FROM admin_users WHERE user_id = u.id LIMIT 1)
		 FROM users u WHERE u.id = ?`, userID).Scan(&st.Status, &role)
	if errors.Is(err, sql.ErrNoRows) {
		return AccountState{Status: "deleted"}, nil
	}
	if err != nil {
		return AccountState{}, err
	}
	st.Role = role.String
	return st, nil
}

// ---------------------------------------------------------------------------
// Federated identities (PRD S5, S36, S37, S38)
// ---------------------------------------------------------------------------

// UserIDByIdentity finds the account linked to a provider subject.
//
// The lookup is by (provider, subject), never by email: emails change hands and
// Apple issues per-app relay addresses, so keying on email would eventually
// merge two different people into one account.
func (s *UserStore) UserIDByIdentity(ctx context.Context, provider, subject string) (string, error) {
	var userID string
	err := s.db.QueryRowContext(ctx,
		`SELECT user_id FROM user_identities WHERE provider = ? AND subject = ?`,
		provider, subject).Scan(&userID)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrNotFound
	}
	return userID, err
}

// LinkIdentity attaches a provider identity to an account.
func (s *UserStore) LinkIdentity(ctx context.Context, userID, provider, subject, email string, verified bool) error {
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO user_identities (id,user_id,provider,subject,email,email_verified,created_at)
		 VALUES (?,?,?,?,?,?,?)
		 ON CONFLICT(provider, subject) DO UPDATE SET
		   email = excluded.email, email_verified = excluded.email_verified`,
		uuid.New().String(), userID, provider, subject, nullIfEmpty(email), boolInt(verified), now())
	return err
}

// UnlinkIdentity removes a provider identity from an account.
func (s *UserStore) UnlinkIdentity(ctx context.Context, userID, provider string) error {
	_, err := s.db.ExecContext(ctx,
		`DELETE FROM user_identities WHERE user_id = ? AND provider = ?`, userID, provider)
	return err
}

// Identity is a linked provider account.
type Identity struct {
	Provider      string `json:"provider"`
	Email         string `json:"email,omitempty"`
	EmailVerified bool   `json:"email_verified"`
	CreatedAt     string `json:"created_at"`
}

// ListIdentities returns a user's linked providers.
func (s *UserStore) ListIdentities(ctx context.Context, userID string) ([]Identity, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT provider, COALESCE(email,''), email_verified, created_at
		 FROM user_identities WHERE user_id = ? ORDER BY created_at`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []Identity{}
	for rows.Next() {
		var i Identity
		if err := rows.Scan(&i.Provider, &i.Email, &i.EmailVerified, &i.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, i)
	}
	return out, rows.Err()
}

// HasPassword reports whether an account can sign in with a password.
//
// Used to refuse unlinking a user's last credential, which would lock them out
// of their own account.
func (s *UserStore) HasPassword(ctx context.Context, userID string) (bool, error) {
	var hash sql.NullString
	err := s.db.QueryRowContext(ctx,
		`SELECT password_hash FROM users WHERE id = ?`, userID).Scan(&hash)
	if errors.Is(err, sql.ErrNoRows) {
		return false, ErrNotFound
	}
	if err != nil {
		return false, err
	}
	return hash.Valid && hash.String != "", nil
}

// CreateFederated creates an account that has no password, for a user whose
// first sign-in is through a provider.
func (s *UserStore) CreateFederated(ctx context.Context, email, name, tz string, emailVerified bool) (*models.User, error) {
	u := &models.User{
		ID: uuid.New().String(), Email: email, DisplayName: name,
		Timezone: tz, Status: "active", CreatedAt: now(),
	}
	// password_hash is stored empty, which is what marks the account as
	// federated. CheckPassword can never match an empty bcrypt hash, so this
	// cannot be signed into with a password (asserted by a test).
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO users (id,email,password_hash,display_name,timezone,status,email_verified,created_at,updated_at)
		 VALUES (?,?,?,?,?,?,?,?,?)`,
		u.ID, u.Email, "", u.DisplayName, u.Timezone, u.Status,
		boolInt(emailVerified), u.CreatedAt, u.CreatedAt)
	if err != nil {
		return nil, err
	}
	return u, nil
}

// ---------------------------------------------------------------------------
// MFA (PRD S41, S81)
// ---------------------------------------------------------------------------

// MFAEnrolment is a user's second-factor state.
type MFAEnrolment struct {
	Secret         string
	Enabled        bool
	RecoveryHashes []string
	LastCounter    uint64
	ConfirmedAt    string
}

// BeginMFAEnrolment stores a pending secret.
//
// The secret is generated server-side and stored unconfirmed: enrolment is only
// complete once the user proves they can produce a code, which is what stops
// someone locking themselves out with a mis-scanned QR code.
func (s *UserStore) BeginMFAEnrolment(ctx context.Context, userID, secret string) error {
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO mfa_secrets (user_id, secret, enabled, recovery_hashes, last_counter, updated_at)
		 VALUES (?,?,0,'',0,?)
		 ON CONFLICT(user_id) DO UPDATE SET
		   secret = excluded.secret, enabled = 0, recovery_hashes = '',
		   last_counter = 0, confirmed_at = NULL, updated_at = excluded.updated_at`,
		userID, secret, now())
	return err
}

// MFAEnrolmentFor loads a user's enrolment, if any.
func (s *UserStore) MFAEnrolmentFor(ctx context.Context, userID string) (*MFAEnrolment, error) {
	var e MFAEnrolment
	var hashes, confirmed sql.NullString
	err := s.db.QueryRowContext(ctx,
		`SELECT secret, enabled, COALESCE(recovery_hashes,''), last_counter, confirmed_at
		 FROM mfa_secrets WHERE user_id = ?`, userID).
		Scan(&e.Secret, &e.Enabled, &hashes, &e.LastCounter, &confirmed)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if hashes.String != "" {
		e.RecoveryHashes = strings.Split(hashes.String, ",")
	}
	e.ConfirmedAt = confirmed.String
	return &e, nil
}

// ConfirmMFA activates a verified enrolment and stores recovery hashes.
func (s *UserStore) ConfirmMFA(ctx context.Context, userID string, recoveryHashes []string, counter uint64) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	if _, err := tx.ExecContext(ctx,
		`UPDATE mfa_secrets SET enabled = 1, recovery_hashes = ?, last_counter = ?,
		        confirmed_at = ?, updated_at = ?
		 WHERE user_id = ?`,
		strings.Join(recoveryHashes, ","), counter, now(), now(), userID); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx,
		`UPDATE users SET mfa_enabled = 1, updated_at = ? WHERE id = ?`, now(), userID); err != nil {
		return err
	}
	return tx.Commit()
}

// RecordMFACounter advances the replay guard.
func (s *UserStore) RecordMFACounter(ctx context.Context, userID string, counter uint64) error {
	_, err := s.db.ExecContext(ctx,
		`UPDATE mfa_secrets SET last_counter = ?, updated_at = ? WHERE user_id = ?`,
		counter, now(), userID)
	return err
}

// ConsumeRecoveryCode removes a used recovery code so it cannot serve twice.
func (s *UserStore) ConsumeRecoveryCode(ctx context.Context, userID string, remaining []string) error {
	_, err := s.db.ExecContext(ctx,
		`UPDATE mfa_secrets SET recovery_hashes = ?, updated_at = ? WHERE user_id = ?`,
		strings.Join(remaining, ","), now(), userID)
	return err
}

// DisableMFA removes the second factor entirely.
func (s *UserStore) DisableMFA(ctx context.Context, userID string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	if _, err := tx.ExecContext(ctx, `DELETE FROM mfa_secrets WHERE user_id = ?`, userID); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx,
		`UPDATE users SET mfa_enabled = 0, updated_at = ? WHERE id = ?`, now(), userID); err != nil {
		return err
	}
	return tx.Commit()
}

// ---------------------------------------------------------------------------
// Refresh rotation and reuse detection (PRD S23)
// ---------------------------------------------------------------------------

// SessionFamily groups the sessions descended from one original login.
//
// Rotation replaces a session with a successor and records the link. If a
// superseded session is ever presented again, the original token was stolen —
// either the attacker or the legitimate user is replaying it, and there is no
// way to tell which. The only safe response is to revoke the whole family.
type SessionFamily struct {
	ID         string
	UserID     string
	ReplacedBy string
	Revoked    bool
}

// RotateSession issues a successor and marks the old session replaced. ttl is
// how far a remembered session slides forward; see RotateAuthSession.
func (s *UserStore) RotateSession(ctx context.Context, userID, oldSessionID, platform, userAgent, ip string, ttl time.Duration) (string, error) {
	r, err := s.RotateAuthSession(ctx, userID, oldSessionID, platform, userAgent, ip, ttl)
	return r.ID, err
}

// RotatedSession is the successor RotateAuthSession created.
type RotatedSession struct {
	ID        string
	ExpiresAt time.Time
	Remember  bool
}

// RotateAuthSession issues a successor and marks the old session replaced.
//
// The successor keeps the original's second-factor state and "Remember me"
// choice. Its end depends on that choice: a remembered session slides to
// now+slide, so it ends only after that long unused; a session that was not
// remembered keeps the original end, so refreshing cannot stretch a
// session-only sign-in past the time it was given at sign-in.
//
// Both writes happen in one transaction: a rotation that revoked the old
// session without creating the new one would sign the user out mid-request.
func (s *UserStore) RotateAuthSession(ctx context.Context, userID, oldSessionID, platform, userAgent, ip string, slide time.Duration) (RotatedSession, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return RotatedSession{}, err
	}
	defer tx.Rollback()

	newID := uuid.New().String()
	nowT := time.Now().UTC()

	// Preserve the second-factor state: a rotated session must not lose the
	// MFA verification the original login established, or refresh would quietly
	// demote an admin session back to password-only.
	var oldMFA, oldRemember int
	var oldExpires string
	_ = tx.QueryRowContext(ctx, `SELECT COALESCE(mfa_verified, 0), COALESCE(remember, 0), expires_at FROM refresh_tokens WHERE id = ? AND user_id = ?`,
		oldSessionID, userID).Scan(&oldMFA, &oldRemember, &oldExpires)

	expires := nowT.Add(slide)
	if oldRemember != 1 {
		// Fixed end. An unreadable or missing end falls back to the slide,
		// never to something longer.
		if t, perr := time.Parse(time.RFC3339, oldExpires); perr == nil && t.Before(expires) {
			expires = t
		}
	}

	if _, err := tx.ExecContext(ctx,
		`INSERT INTO refresh_tokens (id,user_id,token_hash,platform,user_agent,ip_address,expires_at,created_at,last_used_at,mfa_verified,remember)
		VALUES (?,?,?,?,?,?,?,?,?,?,?)`,
		newID, userID, newID, nullIfEmpty(platform), nullIfEmpty(userAgent),
		nullIfEmpty(ip), expires.Format(time.RFC3339), now(), now(), oldMFA, oldRemember); err != nil {
		return RotatedSession{}, err
	}

	// The old session is revoked and linked to its successor. The link is what
	// makes reuse detectable: a replaced-but-presented session is proof of
	// replay, not merely an expired one.
	if _, err := tx.ExecContext(ctx,
		`UPDATE refresh_tokens SET revoked_at = ?, replaced_by = ? WHERE id = ? AND user_id = ?`,
		now(), newID, oldSessionID, userID); err != nil {
		return RotatedSession{}, err
	}
	if err := tx.Commit(); err != nil {
		return RotatedSession{}, err
	}
	return RotatedSession{ID: newID, ExpiresAt: expires, Remember: oldRemember == 1}, nil
}

// PasswordBlocked reports whether any of the candidate forms of a password
// is in the password_blocklist table (migration 0044).
func (s *UserStore) PasswordBlocked(ctx context.Context, candidates []string) (bool, error) {
	if len(candidates) == 0 {
		return false, nil
	}
	args := make([]any, len(candidates))
	marks := make([]string, len(candidates))
	for i, c := range candidates {
		args[i] = c
		marks[i] = "?"
	}
	var n int
	err := s.db.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM password_blocklist WHERE value IN (`+strings.Join(marks, ",")+`)`, args...).Scan(&n)
	return n > 0, err
}

// SessionRotationState reports whether a session was superseded by rotation.
func (s *UserStore) SessionRotationState(ctx context.Context, sessionID string) (replacedBy string, revoked bool, err error) {
	var rb, ra sql.NullString
	err = s.db.QueryRowContext(ctx,
		`SELECT replaced_by, revoked_at FROM refresh_tokens WHERE id = ?`, sessionID).Scan(&rb, &ra)
	if errors.Is(err, sql.ErrNoRows) {
		return "", false, ErrNotFound
	}
	if err != nil {
		return "", false, err
	}
	return rb.String, ra.Valid && ra.String != "", nil
}

// RevokeSessionFamily revokes every session descended from one login.
//
// Called when a superseded refresh token is replayed. Walking the chain rather
// than revoking all of a user's sessions is deliberate: a compromise on one
// device should not sign the user out of every other device they own.
func (s *UserStore) RevokeSessionFamily(ctx context.Context, userID, sessionID string) (int, error) {
	// Walk forward through replaced_by to the newest descendant, revoking as
	// we go. Bounded to avoid looping forever on corrupt data.
	revoked := 0
	current := sessionID
	for i := 0; i < 100 && current != ""; i++ {
		res, err := s.db.ExecContext(ctx,
			`UPDATE refresh_tokens SET revoked_at = ? WHERE id = ? AND user_id = ? AND revoked_at IS NULL`,
			now(), current, userID)
		if err != nil {
			return revoked, err
		}
		if n, _ := res.RowsAffected(); n > 0 {
			revoked += int(n)
		}
		var next sql.NullString
		if err := s.db.QueryRowContext(ctx,
			`SELECT replaced_by FROM refresh_tokens WHERE id = ?`, current).Scan(&next); err != nil {
			break
		}
		current = next.String
	}
	return revoked, nil
}
