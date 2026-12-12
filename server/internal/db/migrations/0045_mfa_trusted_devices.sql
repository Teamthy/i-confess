-- 0045: "Trust this device" for two-factor sign-in.
--
-- After a correct second-factor code, the person may tick "Trust this device".
-- The API then returns a random device token once and stores only its SHA-256
-- here. On a later sign-in, the password plus a live device token stands in
-- for the code until expires_at (MFA_TRUSTED_DEVICE_TTL, 7 days by default).
--
-- Every trusted device of an account is forgotten (revoked_at set) when its
-- password is changed or reset, when two-factor is turned off or reset by a
-- super admin, and when the person chooses "Forget trusted devices".
CREATE TABLE IF NOT EXISTS mfa_trusted_devices (
    id           TEXT PRIMARY KEY,
    user_id      TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    token_hash   TEXT NOT NULL UNIQUE,
    label        TEXT NOT NULL DEFAULT '',
    created_at   TEXT NOT NULL,
    expires_at   TEXT NOT NULL,
    last_used_at TEXT,
    revoked_at   TEXT,
    deleted_at   TEXT,
    row_version  INTEGER NOT NULL DEFAULT 1
);

CREATE INDEX IF NOT EXISTS mfa_trusted_devices_user_idx ON mfa_trusted_devices (user_id) WHERE revoked_at IS NULL;
