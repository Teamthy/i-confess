package store

import (
	"context"
	"strings"
	"time"

	"github.com/google/uuid"
)

// Trusted devices for two-factor sign-in (migration 0045).
//
// Only the SHA-256 of a device token is stored; the token itself is shown to
// the browser once. A device is valid while it is neither revoked nor past
// expires_at.

// TrustDevice records a device token hash for a user.
func (s *UserStore) TrustDevice(ctx context.Context, userID, tokenHash, label string, ttl time.Duration) (time.Time, error) {
	expires := time.Now().UTC().Add(ttl)
	if len(label) > 200 {
		label = label[:200]
	}
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO mfa_trusted_devices (id, user_id, token_hash, label, created_at, expires_at)
		 VALUES (?,?,?,?,?,?)`,
		uuid.New().String(), userID, tokenHash, strings.TrimSpace(label), now(), expires.Format(time.RFC3339))
	return expires, err
}

// TrustedDeviceValid reports whether a device token hash is live for the user,
// and marks it used.
func (s *UserStore) TrustedDeviceValid(ctx context.Context, userID, tokenHash string) (bool, error) {
	res, err := s.db.ExecContext(ctx,
		`UPDATE mfa_trusted_devices SET last_used_at = ?
		 WHERE user_id = ? AND token_hash = ? AND revoked_at IS NULL AND expires_at > ?`,
		now(), userID, tokenHash, time.Now().UTC().Format(time.RFC3339))
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n > 0, err
}

// CountTrustedDevices counts a user's live trusted devices.
func (s *UserStore) CountTrustedDevices(ctx context.Context, userID string) (int, error) {
	var n int
	err := s.db.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM mfa_trusted_devices WHERE user_id = ? AND revoked_at IS NULL AND expires_at > ?`,
		userID, time.Now().UTC().Format(time.RFC3339)).Scan(&n)
	return n, err
}

// ForgetTrustedDevices revokes every trusted device of a user.
func (s *UserStore) ForgetTrustedDevices(ctx context.Context, userID string) error {
	_, err := s.db.ExecContext(ctx,
		`UPDATE mfa_trusted_devices SET revoked_at = ? WHERE user_id = ? AND revoked_at IS NULL`,
		now(), userID)
	return err
}

// ReplaceRecoveryCodes swaps the whole set of recovery code hashes, so every
// code from the old set stops working at once.
func (s *UserStore) ReplaceRecoveryCodes(ctx context.Context, userID string, hashes []string) error {
	_, err := s.db.ExecContext(ctx,
		`UPDATE mfa_secrets SET recovery_hashes = ?, updated_at = ? WHERE user_id = ? AND enabled = 1`,
		strings.Join(hashes, ","), now(), userID)
	return err
}
