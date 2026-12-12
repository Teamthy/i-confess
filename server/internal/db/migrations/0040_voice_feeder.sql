-- 0040: minister voice feeder engine.
--
-- voice_profiles pins the exact voice every confession script of a minister
-- is rendered with: model, engine revision, reference clip and delivery
-- settings. One profile is active per voice; locking a new one supersedes
-- the old row (never edits it), so every render can name the profile version
-- it used and a promotion cannot silently change how scripts sound.
--
-- voice_feeder_runs is one observable unit of feeder work: the digestion of
-- one source recording (kind 'intake') or the render of one confession
-- script in a locked voice (kind 'script'). Retries happen in place on the
-- same row: attempt counts up and the history is in voice_feeder_events.
CREATE TABLE IF NOT EXISTS voice_profiles (
    id               TEXT PRIMARY KEY,
    voice_id         TEXT NOT NULL REFERENCES voices(id),
    version          INTEGER NOT NULL,
    model_id         TEXT NOT NULL,
    model_version    TEXT NOT NULL,
    engine           TEXT NOT NULL,
    engine_version   TEXT NOT NULL,
    reference_id     TEXT,
    style            TEXT NOT NULL,
    language         TEXT NOT NULL,
    locale           TEXT,
    speed            DOUBLE PRECISION NOT NULL DEFAULT 1,
    pitch            DOUBLE PRECISION NOT NULL DEFAULT 0,
    words_per_minute DOUBLE PRECISION,
    profile_hash     TEXT NOT NULL,
    status           TEXT NOT NULL CHECK (status IN ('active','superseded')),
    note             TEXT,
    locked_by        TEXT,
    created_at       TEXT NOT NULL,
    updated_at       TEXT NOT NULL,
    deleted_at       TEXT,
    row_version      INTEGER NOT NULL DEFAULT 1,
    UNIQUE (voice_id, version)
);
CREATE UNIQUE INDEX IF NOT EXISTS idx_voice_profiles_one_active ON voice_profiles(voice_id) WHERE status = 'active';

CREATE TABLE IF NOT EXISTS voice_feeder_runs (
    id                TEXT PRIMARY KEY,
    voice_id          TEXT NOT NULL REFERENCES voices(id),
    kind              TEXT NOT NULL CHECK (kind IN ('intake','script')),
    subject_id        TEXT,            -- recording id (intake) or confession id (script), when there is one
    label             TEXT NOT NULL,
    script_text       TEXT,            -- script runs only: the editorial text rendered
    profile_id        TEXT REFERENCES voice_profiles(id),
    profile_version   INTEGER,
    stage             TEXT NOT NULL,
    status            TEXT NOT NULL CHECK (status IN ('queued','running','retrying','needs_review','held','succeeded','failed')),
    progress          DOUBLE PRECISION NOT NULL DEFAULT 0 CHECK (progress >= 0 AND progress <= 100),
    attempt           INTEGER NOT NULL DEFAULT 0,
    max_attempts      INTEGER NOT NULL DEFAULT 0,
    cycle             INTEGER NOT NULL DEFAULT 1, -- bumped by a manual retry of the same run
    confidence        DOUBLE PRECISION CHECK (confidence IS NULL OR (confidence >= 0 AND confidence <= 1)),
    confidence_detail TEXT,            -- JSON: voicefeeder.Confidence
    generation_id     TEXT,
    job_id            TEXT,
    error_message     TEXT,
    created_by        TEXT,
    created_by_id     TEXT,
    created_at        TEXT NOT NULL,
    updated_at        TEXT NOT NULL,
    finished_at       TEXT,
    deleted_at        TEXT,
    row_version       INTEGER NOT NULL DEFAULT 1
);
CREATE INDEX IF NOT EXISTS idx_voice_feeder_runs_voice ON voice_feeder_runs(voice_id, kind, created_at);
CREATE INDEX IF NOT EXISTS idx_voice_feeder_runs_generation ON voice_feeder_runs(generation_id) WHERE generation_id IS NOT NULL;
CREATE INDEX IF NOT EXISTS idx_voice_feeder_runs_subject ON voice_feeder_runs(subject_id, kind) WHERE subject_id IS NOT NULL;

CREATE TABLE IF NOT EXISTS voice_feeder_events (
    id          BIGSERIAL PRIMARY KEY,
    run_id      TEXT NOT NULL REFERENCES voice_feeder_runs(id),
    stage       TEXT NOT NULL,
    level       TEXT NOT NULL CHECK (level IN ('info','progress','warn','error')),
    message     TEXT NOT NULL,
    progress    DOUBLE PRECISION,
    attempt     INTEGER NOT NULL DEFAULT 0,
    created_at  TEXT NOT NULL,
    deleted_at  TEXT,
    row_version INTEGER NOT NULL DEFAULT 1
);
CREATE INDEX IF NOT EXISTS idx_voice_feeder_events_run ON voice_feeder_events(run_id, id);
