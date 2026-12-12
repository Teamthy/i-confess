package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/Teamthy/i-confess/internal/db"
	"github.com/Teamthy/i-confess/internal/mediaupload"
	"github.com/google/uuid"
)

// Media upload statuses (media_uploads.status).
const (
	MediaPending    = "pending"
	MediaUploading  = "uploading"
	MediaProcessing = "processing"
	MediaReady      = "ready"
	MediaFailed     = "failed"
	MediaCancelled  = "cancelled"
	MediaExpired    = "expired"
)

// MediaStatuses is the vocabulary of media_uploads.status.
func MediaStatuses() []string {
	return []string{MediaPending, MediaUploading, MediaProcessing, MediaReady, MediaFailed, MediaCancelled, MediaExpired}
}

// ErrMediaNotFound is returned for an unknown upload.
var ErrMediaNotFound = errors.New("upload not found")

// ErrMediaState is returned when an upload is not in a state that allows the
// requested change.
var ErrMediaState = errors.New("upload is not in a state that allows this")

// MediaUpload is one row of media_uploads.
type MediaUpload struct {
	ID               string                   `json:"id"`
	Purpose          string                   `json:"purpose"`
	Kind             string                   `json:"kind"`
	Status           string                   `json:"status"`
	Stage            string                   `json:"stage"`
	Filename         string                   `json:"filename"`
	Ext              string                   `json:"ext"`
	ContentType      string                   `json:"contentType"`
	SizeBytes        int64                    `json:"sizeBytes"`
	PartSize         int64                    `json:"partSize"`
	PartCount        int                      `json:"partCount"`
	StorageKey       string                   `json:"-"`
	ProviderUploadID string                   `json:"-"`
	UploadMode       string                   `json:"uploadMode"`
	DeclaredSHA256   string                   `json:"declaredSha256,omitempty"`
	SHA256           string                   `json:"sha256,omitempty"`
	VoiceID          string                   `json:"voiceId,omitempty"`
	Metadata         map[string]string        `json:"metadata"`
	Probe            *mediaupload.Probe       `json:"probe,omitempty"`
	Derivatives      []mediaupload.Derivative `json:"-"`
	Steps            []mediaupload.Step       `json:"steps"`
	ResultRef        string                   `json:"resultRef,omitempty"`
	JobID            string                   `json:"jobId,omitempty"`
	Attempts         int                      `json:"attempts"`
	Error            string                   `json:"error,omitempty"`
	CreatedBy        string                   `json:"-"`
	CreatedByEmail   string                   `json:"createdBy,omitempty"`
	CreatedAt        string                   `json:"createdAt"`
	UpdatedAt        string                   `json:"updatedAt"`
	CompletedAt      string                   `json:"completedAt,omitempty"`
	ExpiresAt        string                   `json:"expiresAt"`
}

// MediaUploadStore persists media uploads.
type MediaUploadStore struct{ db *db.DB }

// NewMediaUploadStore constructs the store.
func NewMediaUploadStore(d *db.DB) *MediaUploadStore { return &MediaUploadStore{db: d} }

const mediaCols = `id, purpose, kind, status, stage, filename, ext, content_type, size_bytes, part_size, part_count,
	storage_key, COALESCE(provider_upload_id,''), upload_mode, COALESCE(declared_sha256,''), COALESCE(sha256,''),
	COALESCE(voice_id,''), metadata, COALESCE(probe,''), COALESCE(derivatives,''), COALESCE(steps,''),
	COALESCE(result_ref,''), COALESCE(job_id,''), attempts, COALESCE(error_message,''), COALESCE(created_by,''),
	COALESCE(created_by_email,''), created_at, updated_at, COALESCE(completed_at,''), expires_at`

func scanMedia(r rowScanner) (*MediaUpload, error) {
	var m MediaUpload
	var meta, probe, ders, steps string
	if err := r.Scan(&m.ID, &m.Purpose, &m.Kind, &m.Status, &m.Stage, &m.Filename, &m.Ext, &m.ContentType, &m.SizeBytes,
		&m.PartSize, &m.PartCount, &m.StorageKey, &m.ProviderUploadID, &m.UploadMode, &m.DeclaredSHA256, &m.SHA256,
		&m.VoiceID, &meta, &probe, &ders, &steps, &m.ResultRef, &m.JobID, &m.Attempts, &m.Error, &m.CreatedBy,
		&m.CreatedByEmail, &m.CreatedAt, &m.UpdatedAt, &m.CompletedAt, &m.ExpiresAt); err != nil {
		return nil, err
	}
	m.Metadata = map[string]string{}
	_ = json.Unmarshal([]byte(meta), &m.Metadata)
	if probe != "" {
		m.Probe = &mediaupload.Probe{}
		_ = json.Unmarshal([]byte(probe), m.Probe)
	}
	if ders != "" {
		_ = json.Unmarshal([]byte(ders), &m.Derivatives)
	}
	if steps != "" {
		_ = json.Unmarshal([]byte(steps), &m.Steps)
	}
	if m.Steps == nil {
		m.Steps = []mediaupload.Step{}
	}
	return &m, nil
}

func jsonText(v any) string {
	b, err := json.Marshal(v)
	if err != nil {
		return "null"
	}
	return string(b)
}

// Create inserts a new upload. ID and timestamps are set here.
func (s *MediaUploadStore) Create(ctx context.Context, m *MediaUpload, ttl time.Duration) error {
	now := time.Now().UTC()
	if m.ID == "" {
		m.ID = "upl_" + uuid.NewString()
	}
	m.Status, m.Stage = MediaPending, "upload"
	m.CreatedAt, m.UpdatedAt = now.Format(tsLayout), now.Format(tsLayout)
	m.ExpiresAt = now.Add(ttl).Format(tsLayout)
	if m.Metadata == nil {
		m.Metadata = map[string]string{}
	}
	m.Steps = initialSteps()
	_, err := s.db.ExecContext(ctx, `INSERT INTO media_uploads (id, purpose, kind, status, stage, filename, ext, content_type,
		size_bytes, part_size, part_count, storage_key, provider_upload_id, upload_mode, declared_sha256, voice_id, metadata,
		steps, created_by, created_by_email, created_at, updated_at, expires_at)
		VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		m.ID, m.Purpose, m.Kind, m.Status, m.Stage, m.Filename, m.Ext, m.ContentType, m.SizeBytes, m.PartSize, m.PartCount,
		m.StorageKey, nullIfEmpty(m.ProviderUploadID), m.UploadMode, nullIfEmpty(m.DeclaredSHA256), nullIfEmpty(m.VoiceID),
		jsonText(m.Metadata), jsonText(m.Steps), nullIfEmpty(m.CreatedBy), nullIfEmpty(m.CreatedByEmail),
		m.CreatedAt, m.UpdatedAt, m.ExpiresAt)
	return err
}

func initialSteps() []mediaupload.Step {
	out := make([]mediaupload.Step, 0, len(mediaupload.StepNames)+1)
	out = append(out, mediaupload.Step{Name: "upload", Status: mediaupload.StepRunning})
	for _, n := range mediaupload.StepNames {
		out = append(out, mediaupload.Step{Name: n, Status: mediaupload.StepPending})
	}
	return out
}

// Get loads one upload.
func (s *MediaUploadStore) Get(ctx context.Context, id string) (*MediaUpload, error) {
	m, err := scanMedia(s.db.QueryRowContext(ctx, `SELECT `+mediaCols+` FROM media_uploads WHERE id = ? AND deleted_at IS NULL`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrMediaNotFound
	}
	return m, err
}

// MediaFilter narrows List.
type MediaFilter struct {
	Purpose string
	Status  string
	VoiceID string
	Limit   int
}

// List returns recent uploads, newest first.
func (s *MediaUploadStore) List(ctx context.Context, f MediaFilter) ([]*MediaUpload, error) {
	q := `SELECT ` + mediaCols + ` FROM media_uploads WHERE deleted_at IS NULL`
	var args []any
	if f.Purpose != "" {
		q += ` AND purpose = ?`
		args = append(args, f.Purpose)
	}
	if f.Status == "active" {
		q += ` AND status IN ('pending','uploading','processing')`
	} else if f.Status != "" {
		q += ` AND status = ?`
		args = append(args, f.Status)
	}
	if f.VoiceID != "" {
		q += ` AND voice_id = ?`
		args = append(args, f.VoiceID)
	}
	if f.Limit <= 0 || f.Limit > 200 {
		f.Limit = 100
	}
	q += fmt.Sprintf(` ORDER BY created_at DESC LIMIT %d`, f.Limit)
	rows, err := s.db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []*MediaUpload{}
	for rows.Next() {
		m, err := scanMedia(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// MediaCounts is the queue summary.
type MediaCounts map[string]int

// Counts returns how many uploads are in each status.
func (s *MediaUploadStore) Counts(ctx context.Context) (MediaCounts, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT status, COUNT(*) FROM media_uploads WHERE deleted_at IS NULL GROUP BY status`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := MediaCounts{}
	for rows.Next() {
		var st string
		var n int
		if err := rows.Scan(&st, &n); err != nil {
			return nil, err
		}
		out[st] = n
	}
	return out, rows.Err()
}

// transition moves an upload between statuses only from the listed ones, so
// two requests racing (complete vs cancel) cannot both win.
func (s *MediaUploadStore) transition(ctx context.Context, id string, from []string, set string, args ...any) error {
	ph := strings.TrimSuffix(strings.Repeat("?,", len(from)), ",")
	q := `UPDATE media_uploads SET ` + set + `, updated_at = ?, row_version = row_version + 1 WHERE id = ? AND status IN (` + ph + `)`
	all := append([]any{}, args...)
	all = append(all, tsNow(), id)
	for _, f := range from {
		all = append(all, f)
	}
	res, err := s.db.ExecContext(ctx, q, all...)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrMediaState
	}
	return nil
}

// MarkUploading records that parts are being sent.
func (s *MediaUploadStore) MarkUploading(ctx context.Context, id string) error {
	err := s.transition(ctx, id, []string{MediaPending}, `status = ?`, MediaUploading)
	if errors.Is(err, ErrMediaState) {
		return nil // already uploading: idempotent
	}
	return err
}

// MarkCompleted moves an upload whose parts are joined into processing.
func (s *MediaUploadStore) MarkCompleted(ctx context.Context, id string, steps []mediaupload.Step) error {
	return s.transition(ctx, id, []string{MediaPending, MediaUploading}, `status = ?, stage = ?, steps = ?, error_message = NULL`,
		MediaProcessing, mediaupload.StepVerify, jsonText(steps))
}

// MarkRetry moves a failed upload back to processing.
func (s *MediaUploadStore) MarkRetry(ctx context.Context, id string, steps []mediaupload.Step) error {
	return s.transition(ctx, id, []string{MediaFailed}, `status = ?, steps = ?, error_message = NULL`, MediaProcessing, jsonText(steps))
}

// SetJob records the queue job processing the upload.
func (s *MediaUploadStore) SetJob(ctx context.Context, id, jobID string) error {
	_, err := s.db.ExecContext(ctx, `UPDATE media_uploads SET job_id = ?, updated_at = ? WHERE id = ?`, jobID, tsNow(), id)
	return err
}

// Cancel aborts an upload that has not finished uploading, or a failed one.
func (s *MediaUploadStore) Cancel(ctx context.Context, id string) error {
	return s.transition(ctx, id, []string{MediaPending, MediaUploading, MediaFailed}, `status = ?`, MediaCancelled)
}

// Progress records the steps while processing runs.
func (s *MediaUploadStore) Progress(ctx context.Context, id, stage string, steps []mediaupload.Step, attempts int) error {
	_, err := s.db.ExecContext(ctx, `UPDATE media_uploads SET stage = ?, steps = ?, attempts = ?, updated_at = ? WHERE id = ?`,
		stage, jsonText(steps), attempts, tsNow(), id)
	return err
}

// Finish records a successful pipeline.
func (s *MediaUploadStore) Finish(ctx context.Context, id string, res *mediaupload.Result, steps []mediaupload.Step, resultRef string) error {
	now := tsNow()
	var probe any
	if res.Probe != nil {
		probe = jsonText(res.Probe)
	}
	_, err := s.db.ExecContext(ctx, `UPDATE media_uploads SET status = ?, stage = 'done', sha256 = ?, probe = ?, derivatives = ?,
		steps = ?, result_ref = ?, error_message = NULL, completed_at = ?, updated_at = ?, row_version = row_version + 1
		WHERE id = ? AND status = ?`,
		MediaReady, res.SHA256, probe, jsonText(res.Derivatives), jsonText(steps), nullIfEmpty(resultRef), now, now, id, MediaProcessing)
	return err
}

// Fail records a failure. final=false keeps the upload in processing while
// the queue retries it.
func (s *MediaUploadStore) Fail(ctx context.Context, id string, steps []mediaupload.Step, msg string, final bool) error {
	status := MediaProcessing
	if final {
		status = MediaFailed
	}
	_, err := s.db.ExecContext(ctx, `UPDATE media_uploads SET status = ?, steps = ?, error_message = ?, updated_at = ?,
		row_version = row_version + 1 WHERE id = ? AND status = ?`, status, jsonText(steps), msg, tsNow(), id, MediaProcessing)
	return err
}

// Expired returns pending or uploading uploads past their expiry.
func (s *MediaUploadStore) Expired(ctx context.Context, now time.Time, limit int) ([]*MediaUpload, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+mediaCols+` FROM media_uploads
		WHERE status IN ('pending','uploading') AND expires_at <= ? AND deleted_at IS NULL ORDER BY expires_at LIMIT `+fmt.Sprint(limit),
		now.UTC().Format(tsLayout))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*MediaUpload
	for rows.Next() {
		m, err := scanMedia(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// MarkExpired records that an abandoned upload was aborted.
func (s *MediaUploadStore) MarkExpired(ctx context.Context, id string) error {
	return s.transition(ctx, id, []string{MediaPending, MediaUploading}, `status = ?, error_message = ?`, MediaExpired,
		"abandoned: not completed before it expired")
}
