-- 0047: direct media uploads and their processing queue.
--
-- One row per file an admin uploads. The browser sends the bytes straight to
-- object storage in parts (Cloudflare R2 or S3 multipart, or the API's local
-- stand-in in development), so this row is the only place the API tracks an
-- upload: who started it, what it is for, the declared size and checksum, the
-- storage key, the provider's multipart upload id, and then each processing
-- step (verify, probe, transcode, publish) with its result.
--
-- status: pending (session created, nothing sent) -> uploading (parts being
-- sent) -> processing (upload completed, queued or running) -> ready, or
-- failed (retryable from the console), cancelled (aborted by an admin) or
-- expired (abandoned; the sweeper aborted the multipart upload).
--
-- purpose decides the formats, limits and what "publish" does: a
-- voice_recording becomes a voice_recordings row (result_ref) and is handed to
-- the voice feeder; a rights_document is filed in voice_rights_documents with
-- the SHA-256 the server computed; audio and image stay in the media library.
CREATE TABLE IF NOT EXISTS media_uploads (
    id                  TEXT PRIMARY KEY,
    purpose             TEXT NOT NULL CHECK (purpose IN ('voice_recording','rights_document','audio','image')),
    kind                TEXT NOT NULL CHECK (kind IN ('audio','video','image','document')),
    status              TEXT NOT NULL CHECK (status IN ('pending','uploading','processing','ready','failed','cancelled','expired')),
    stage               TEXT NOT NULL DEFAULT 'upload',
    filename            TEXT NOT NULL,
    ext                 TEXT NOT NULL,
    content_type        TEXT NOT NULL,
    size_bytes          BIGINT NOT NULL CHECK (size_bytes > 0),
    part_size           BIGINT NOT NULL,
    part_count          INTEGER NOT NULL CHECK (part_count >= 1),
    storage_key         TEXT NOT NULL UNIQUE,
    provider_upload_id  TEXT,
    upload_mode         TEXT NOT NULL DEFAULT 'direct',
    declared_sha256     TEXT,
    sha256              TEXT,
    voice_id            TEXT REFERENCES voices(id),
    metadata            TEXT NOT NULL DEFAULT '{}',  -- JSON: purpose-specific fields (title, rights document, attestation...)
    probe               TEXT,                        -- JSON: mediaupload.Probe
    derivatives         TEXT,                        -- JSON: []mediaupload.Derivative
    steps               TEXT,                        -- JSON: []mediaupload.Step
    result_ref          TEXT,                        -- e.g. the voice_recordings id
    job_id              TEXT,
    attempts            INTEGER NOT NULL DEFAULT 0,
    error_message       TEXT,
    created_by          TEXT,
    created_by_email    TEXT,
    created_at          TEXT NOT NULL,
    updated_at          TEXT NOT NULL,
    completed_at        TEXT,
    expires_at          TEXT NOT NULL,
    deleted_at          TEXT,
    row_version         INTEGER NOT NULL DEFAULT 1
);
CREATE INDEX IF NOT EXISTS idx_media_uploads_recent ON media_uploads(created_at DESC);
CREATE INDEX IF NOT EXISTS idx_media_uploads_voice ON media_uploads(voice_id, created_at DESC) WHERE voice_id IS NOT NULL;
CREATE INDEX IF NOT EXISTS idx_media_uploads_open ON media_uploads(expires_at) WHERE status IN ('pending','uploading');
