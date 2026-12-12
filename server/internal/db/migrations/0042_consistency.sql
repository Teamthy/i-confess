-- 0042: consistency engine (daily practice, streaks, ranks, rewards, leaderboards).
--
-- Streaks used to be derived on each client from its own copy of the listening
-- history, so the web app, the phone and the server could each disagree, and a
-- client could claim any number it liked. The server is now the source of truth:
--
--   * consistency_days is the ledger. One row per listener per local day: how
--     much verified listening was credited, and whether the day counted
--     (qualified), was covered by a streak freeze (frozen) or fell short
--     (partial). Every number shown to the listener is derived from it.
--   * consistency_category_days is the same per confession category, for the
--     per-category boards.
--   * consistency_profiles is the running state (current/longest streak,
--     total days, rank, points, freezes, leaderboard opt-in and alias). It is a
--     projection of the ledger plus the rules, kept so leaderboards are one
--     indexed read.
--   * consistency_rewards is the reward ledger: points, gifts and special
--     access granted when a rank is reached. UNIQUE(user_id, tier_rank, kind,
--     item) is what makes a rank's rewards one-time even if the same day is
--     credited twice by a retried request.
--   * consistency_tiers and consistency_settings hold what admins configure:
--     the ladder and the rules (minimum minutes, freezes, grace, points,
--     leaderboard switches). When empty, the built-in defaults apply.
--
-- Leaderboards are opt-in. A profile shows nothing on any board until the
-- listener turns it on and picks an alias; category boards need a second
-- opt-in, because "this person listens to the addiction category" is personal.
-- No confession text or title is stored in any of these tables.

CREATE TABLE IF NOT EXISTS consistency_settings (
    id           TEXT PRIMARY KEY,           -- 'default'
    rules        TEXT NOT NULL,              -- JSON, see internal/consistency.Rules
    updated_at   TEXT NOT NULL,
    updated_by   TEXT,
    deleted_at   TEXT,
    row_version  INTEGER NOT NULL DEFAULT 1
);

CREATE TABLE IF NOT EXISTS consistency_tiers (
    rank            INTEGER PRIMARY KEY,     -- 1 = first rung
    slug            TEXT NOT NULL UNIQUE,
    name            TEXT NOT NULL,
    description     TEXT,
    min_streak_days INTEGER NOT NULL,        -- reached when the best streak hits this
    min_total_days  INTEGER NOT NULL DEFAULT 0,
    color           TEXT,
    reward_points   INTEGER NOT NULL DEFAULT 0,
    gifts           TEXT NOT NULL DEFAULT '[]',  -- JSON array of gift item names
    perks           TEXT NOT NULL DEFAULT '[]',  -- JSON array of {key, amount}
    updated_at      TEXT NOT NULL,
    deleted_at      TEXT,
    row_version     INTEGER NOT NULL DEFAULT 1
);

CREATE TABLE IF NOT EXISTS consistency_profiles (
    user_id            TEXT PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
    current_streak     INTEGER NOT NULL DEFAULT 0,
    longest_streak     INTEGER NOT NULL DEFAULT 0,
    total_days         INTEGER NOT NULL DEFAULT 0,
    last_day           TEXT,                 -- YYYY-MM-DD, last qualified day
    tier_rank          INTEGER NOT NULL DEFAULT 0,
    points_balance     INTEGER NOT NULL DEFAULT 0,
    points_earned      INTEGER NOT NULL DEFAULT 0,
    freezes_available  INTEGER NOT NULL DEFAULT 0,
    bonus_freezes      INTEGER NOT NULL DEFAULT 0,  -- from rewards; not reset monthly
    freeze_month       TEXT,                 -- YYYY-MM the monthly freezes were last refilled
    timezone           TEXT NOT NULL DEFAULT 'UTC',
    timezone_set_at    TEXT,
    leaderboard_opt_in INTEGER NOT NULL DEFAULT 0,
    category_boards    INTEGER NOT NULL DEFAULT 0,
    alias              TEXT,
    hidden             INTEGER NOT NULL DEFAULT 0,  -- removed from boards by an admin
    flagged            INTEGER NOT NULL DEFAULT 0,  -- tripped an anti-gaming check
    flag_reason        TEXT,
    created_at         TEXT NOT NULL,
    updated_at         TEXT NOT NULL,
    deleted_at         TEXT,
    row_version        INTEGER NOT NULL DEFAULT 1
);

CREATE INDEX IF NOT EXISTS consistency_profiles_board_idx
    ON consistency_profiles (leaderboard_opt_in, hidden, flagged, current_streak DESC);
CREATE INDEX IF NOT EXISTS consistency_profiles_points_idx
    ON consistency_profiles (points_earned DESC);
CREATE UNIQUE INDEX IF NOT EXISTS consistency_profiles_alias_idx
    ON consistency_profiles (lower(alias)) WHERE alias IS NOT NULL;

CREATE TABLE IF NOT EXISTS consistency_days (
    user_id      TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    day          TEXT NOT NULL,              -- YYYY-MM-DD in the listener's pinned time zone
    seconds      INTEGER NOT NULL DEFAULT 0, -- credited (capped) listening
    listens      INTEGER NOT NULL DEFAULT 0,
    -- partial   - some listening, below the daily minimum
    -- qualified - met the daily minimum; counts toward the streak
    -- frozen    - no listening, covered by a streak freeze
    status       TEXT NOT NULL DEFAULT 'partial',
    created_at   TEXT NOT NULL,
    updated_at   TEXT NOT NULL,
    deleted_at   TEXT,
    row_version  INTEGER NOT NULL DEFAULT 1,
    PRIMARY KEY (user_id, day),
    CONSTRAINT consistency_days_status_check CHECK (status IN ('partial','qualified','frozen'))
);

CREATE INDEX IF NOT EXISTS consistency_days_day_idx ON consistency_days (day, status);

CREATE TABLE IF NOT EXISTS consistency_category_days (
    user_id      TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    category_id  TEXT NOT NULL,
    day          TEXT NOT NULL,
    seconds      INTEGER NOT NULL DEFAULT 0,
    created_at   TEXT NOT NULL,
    deleted_at   TEXT,
    row_version  INTEGER NOT NULL DEFAULT 1,
    PRIMARY KEY (user_id, category_id, day)
);

CREATE INDEX IF NOT EXISTS consistency_category_days_cat_idx ON consistency_category_days (category_id, day);

CREATE TABLE IF NOT EXISTS consistency_rewards (
    id            TEXT PRIMARY KEY,
    user_id       TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    tier_rank     INTEGER NOT NULL DEFAULT 0, -- 0 = not from a rank (daily points, bonus)
    kind          TEXT NOT NULL,              -- points | gift | perk
    item          TEXT NOT NULL,              -- gift name, perk key, or points reason
    amount        INTEGER NOT NULL DEFAULT 0,
    -- granted   - applied (points credited, perk active)
    -- pending   - a gift waiting for the team to send it
    -- fulfilled - a gift the team has sent
    -- skipped   - not applicable (e.g. premium days for a paying subscriber)
    status        TEXT NOT NULL DEFAULT 'granted',
    detail        TEXT,
    created_at    TEXT NOT NULL,
    fulfilled_at  TEXT,
    fulfilled_by  TEXT,
    deleted_at    TEXT,
    row_version   INTEGER NOT NULL DEFAULT 1,
    CONSTRAINT consistency_rewards_status_check CHECK (status IN ('granted','pending','fulfilled','skipped')),
    CONSTRAINT consistency_rewards_kind_check CHECK (kind IN ('points','gift','perk'))
);

CREATE UNIQUE INDEX IF NOT EXISTS consistency_rewards_once_idx
    ON consistency_rewards (user_id, tier_rank, kind, item) WHERE tier_rank > 0;
CREATE INDEX IF NOT EXISTS consistency_rewards_user_idx ON consistency_rewards (user_id, created_at DESC);
CREATE INDEX IF NOT EXISTS consistency_rewards_pending_idx ON consistency_rewards (status, created_at) WHERE status = 'pending';
