package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"

	"github.com/Teamthy/i-confess/internal/voicefeeder"
)

// ErrNoActiveProfile is returned when a voice has no locked profile.
var ErrNoActiveProfile = errors.New("no voice profile is locked for this minister")

// ---------------------------------------------------------------- profiles

const profileCols = `id, voice_id, version, model_id, model_version, engine, engine_version, COALESCE(reference_id,''), style,
	language, COALESCE(locale,''), speed, pitch, COALESCE(words_per_minute,0), profile_hash, status, COALESCE(note,''),
	COALESCE(locked_by,''), created_at`

func scanProfile(sc interface{ Scan(...any) error }) (*voicefeeder.Profile, error) {
	var p voicefeeder.Profile
	err := sc.Scan(&p.ID, &p.VoiceID, &p.Version, &p.ModelID, &p.ModelVersion, &p.Engine, &p.EngineVersion, &p.ReferenceID,
		&p.Style, &p.Language, &p.Locale, &p.Speed, &p.Pitch, &p.WordsPerMinute, &p.Hash, &p.Status, &p.Note, &p.LockedBy, &p.CreatedAt)
	if err != nil {
		return nil, err
	}
	return &p, nil
}

// ActiveProfile returns the voice's locked profile or ErrNoActiveProfile.
func (s *VoicePlatformStore) ActiveProfile(ctx context.Context, voiceID string) (*voicefeeder.Profile, error) {
	p, err := scanProfile(s.db.QueryRowContext(ctx, `SELECT `+profileCols+` FROM voice_profiles
		WHERE voice_id = ? AND status = 'active' AND deleted_at IS NULL`, voiceID))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNoActiveProfile
	}
	return p, err
}

// ProfileByID loads one profile version.
func (s *VoicePlatformStore) ProfileByID(ctx context.Context, id string) (*voicefeeder.Profile, error) {
	p, err := scanProfile(s.db.QueryRowContext(ctx, `SELECT `+profileCols+` FROM voice_profiles WHERE id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrIntakeNotFound
	}
	return p, err
}

// Profiles lists every profile version of a voice, newest first.
func (s *VoicePlatformStore) Profiles(ctx context.Context, voiceID string) ([]voicefeeder.Profile, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+profileCols+` FROM voice_profiles WHERE voice_id = ? AND deleted_at IS NULL
		ORDER BY version DESC LIMIT 50`, voiceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []voicefeeder.Profile{}
	for rows.Next() {
		p, err := scanProfile(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *p)
	}
	return out, rows.Err()
}

// LockProfile supersedes the active profile (if any) and makes p the active
// version. Rows are never edited in place, so a render's profile version
// always describes the voice it was rendered with.
func (s *VoicePlatformStore) LockProfile(ctx context.Context, p *voicefeeder.Profile) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback() //nolint:errcheck
	var last sql.NullInt64
	if err := tx.QueryRowContext(ctx, `SELECT MAX(version) FROM voice_profiles WHERE voice_id = ?`, p.VoiceID).Scan(&last); err != nil {
		return err
	}
	now := tsNow()
	if _, err := tx.ExecContext(ctx, `UPDATE voice_profiles SET status = 'superseded', updated_at = ?, row_version = row_version + 1
		WHERE voice_id = ? AND status = 'active'`, now, p.VoiceID); err != nil {
		return err
	}
	p.ID, p.Version, p.Status, p.CreatedAt = "vpf_"+uuid.NewString(), int(last.Int64)+1, "active", now
	p.Hash = p.ComputeHash()
	var wpm any
	if p.WordsPerMinute > 0 {
		wpm = p.WordsPerMinute
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO voice_profiles (id, voice_id, version, model_id, model_version, engine,
		engine_version, reference_id, style, language, locale, speed, pitch, words_per_minute, profile_hash, status, note,
		locked_by, created_at, updated_at) VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		p.ID, p.VoiceID, p.Version, p.ModelID, p.ModelVersion, p.Engine, p.EngineVersion, nullIfEmpty(p.ReferenceID), p.Style,
		p.Language, nullIfEmpty(p.Locale), p.Speed, p.Pitch, wpm, p.Hash, p.Status, nullIfEmpty(p.Note),
		nullIfEmpty(p.LockedBy), now, now); err != nil {
		return err
	}
	if err := appendAudit(ctx, tx, RightsAuditEntry{VoiceID: p.VoiceID, Actor: p.LockedBy, Action: "VOICE_PROFILE_LOCKED",
		ModelID: p.ModelID, Decision: "n/a", Detail: fmt.Sprintf("profile v%d %s ref=%s style=%s", p.Version, p.Hash[:12],
			p.ReferenceID, p.Style)}); err != nil {
		return err
	}
	return tx.Commit()
}

// SpeechSample is approved, verified speech for one voice.
type SpeechSample struct {
	Words    int
	SpeechMS int
}

// ApprovedSpeech totals verified transcripts and their duration, which is the
// minister's own speaking rate for pacing checks.
func (s *VoicePlatformStore) ApprovedSpeech(ctx context.Context, voiceID string) (SpeechSample, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT COALESCE(verified_transcript,''), end_ms - start_ms FROM voice_dataset_segments
		WHERE voice_id = ? AND status = 'approved' AND deleted_at IS NULL AND verified_transcript IS NOT NULL LIMIT 5000`, voiceID)
	if err != nil {
		return SpeechSample{}, err
	}
	defer rows.Close()
	var out SpeechSample
	for rows.Next() {
		var text string
		var ms int
		if err := rows.Scan(&text, &ms); err != nil {
			return out, err
		}
		out.Words += len(strings.Fields(text))
		out.SpeechMS += ms
	}
	return out, rows.Err()
}

// ---------------------------------------------------------------- runs

// FeederRun is one observable unit of feeder work.
type FeederRun struct {
	ID             string                  `json:"id"`
	VoiceID        string                  `json:"voiceId"`
	Kind           voicefeeder.Kind        `json:"kind"`
	SubjectID      string                  `json:"subjectId,omitempty"`
	Label          string                  `json:"label"`
	ScriptText     string                  `json:"scriptText,omitempty"`
	ProfileID      string                  `json:"profileId,omitempty"`
	ProfileVersion int                     `json:"profileVersion,omitempty"`
	Stage          voicefeeder.Stage       `json:"stage"`
	Status         voicefeeder.Status      `json:"status"`
	Progress       float64                 `json:"progress"`
	Attempt        int                     `json:"attempt"`
	MaxAttempts    int                     `json:"maxAttempts"`
	Cycle          int                     `json:"cycle"`
	Confidence     *float64                `json:"confidence"`
	Detail         *voicefeeder.Confidence `json:"confidenceDetail,omitempty"`
	GenerationID   string                  `json:"generationId,omitempty"`
	JobID          string                  `json:"jobId,omitempty"`
	Error          string                  `json:"error,omitempty"`
	CreatedBy      string                  `json:"createdBy,omitempty"`
	CreatedByID    string                  `json:"-"`
	CreatedAt      string                  `json:"createdAt"`
	UpdatedAt      string                  `json:"updatedAt"`
	FinishedAt     string                  `json:"finishedAt,omitempty"`
}

const feederRunCols = `id, voice_id, kind, COALESCE(subject_id,''), label, COALESCE(script_text,''), COALESCE(profile_id,''),
	COALESCE(profile_version,0), stage, status, progress, attempt, max_attempts, cycle, confidence, COALESCE(confidence_detail,''),
	COALESCE(generation_id,''), COALESCE(job_id,''), COALESCE(error_message,''), COALESCE(created_by,''),
	COALESCE(created_by_id,''), created_at, updated_at, COALESCE(finished_at,'')`

func scanFeederRun(sc interface{ Scan(...any) error }) (*FeederRun, error) {
	var r FeederRun
	var conf sql.NullFloat64
	var detail string
	err := sc.Scan(&r.ID, &r.VoiceID, &r.Kind, &r.SubjectID, &r.Label, &r.ScriptText, &r.ProfileID, &r.ProfileVersion, &r.Stage,
		&r.Status, &r.Progress, &r.Attempt, &r.MaxAttempts, &r.Cycle, &conf, &detail, &r.GenerationID, &r.JobID, &r.Error,
		&r.CreatedBy, &r.CreatedByID, &r.CreatedAt, &r.UpdatedAt, &r.FinishedAt)
	if err != nil {
		return nil, err
	}
	if conf.Valid {
		v := conf.Float64
		r.Confidence = &v
	}
	if detail != "" {
		var c voicefeeder.Confidence
		if json.Unmarshal([]byte(detail), &c) == nil {
			r.Detail = &c
		}
	}
	return &r, nil
}

// CreateFeederRun inserts a run.
func (s *VoicePlatformStore) CreateFeederRun(ctx context.Context, r *FeederRun) error {
	now := tsNow()
	r.ID, r.CreatedAt, r.UpdatedAt = "fdr_"+uuid.NewString(), now, now
	if r.Cycle == 0 {
		r.Cycle = 1
	}
	var pv any
	if r.ProfileVersion > 0 {
		pv = r.ProfileVersion
	}
	_, err := s.db.ExecContext(ctx, `INSERT INTO voice_feeder_runs (id, voice_id, kind, subject_id, label, script_text, profile_id,
		profile_version, stage, status, progress, attempt, max_attempts, cycle, error_message, created_by, created_by_id,
		created_at, updated_at) VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		r.ID, r.VoiceID, string(r.Kind), nullIfEmpty(r.SubjectID), r.Label, nullIfEmpty(r.ScriptText), nullIfEmpty(r.ProfileID), pv,
		string(r.Stage), string(r.Status), r.Progress, r.Attempt, r.MaxAttempts, r.Cycle, nullIfEmpty(r.Error),
		nullIfEmpty(r.CreatedBy), nullIfEmpty(r.CreatedByID), now, now)
	return err
}

// FeederRunByID loads one run.
func (s *VoicePlatformStore) FeederRunByID(ctx context.Context, id string) (*FeederRun, error) {
	r, err := scanFeederRun(s.db.QueryRowContext(ctx, `SELECT `+feederRunCols+` FROM voice_feeder_runs WHERE id = ? AND deleted_at IS NULL`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrIntakeNotFound
	}
	return r, err
}

// FeederRunFilter narrows FeederRuns.
type FeederRunFilter struct {
	VoiceID string
	Kind    voicefeeder.Kind
	Status  voicefeeder.Status
	Limit   int
}

// FeederRuns lists runs newest first.
func (s *VoicePlatformStore) FeederRuns(ctx context.Context, f FeederRunFilter) ([]FeederRun, error) {
	q := `SELECT ` + feederRunCols + ` FROM voice_feeder_runs WHERE deleted_at IS NULL`
	args := []any{}
	if f.VoiceID != "" {
		q += ` AND voice_id = ?`
		args = append(args, f.VoiceID)
	}
	if f.Kind != "" {
		q += ` AND kind = ?`
		args = append(args, string(f.Kind))
	}
	if f.Status != "" {
		q += ` AND status = ?`
		args = append(args, string(f.Status))
	}
	if f.Limit <= 0 || f.Limit > 500 {
		f.Limit = 100
	}
	q += ` ORDER BY created_at DESC, id DESC LIMIT ?`
	args = append(args, f.Limit)
	return s.queryRuns(ctx, q, args...)
}

func (s *VoicePlatformStore) queryRuns(ctx context.Context, q string, args ...any) ([]FeederRun, error) {
	rows, err := s.db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []FeederRun{}
	for rows.Next() {
		r, err := scanFeederRun(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *r)
	}
	return out, rows.Err()
}

// FeederRunsForGeneration returns the open script runs waiting on a render.
// Several runs can share one render when the same script is queued twice.
func (s *VoicePlatformStore) FeederRunsForGeneration(ctx context.Context, genID string) ([]FeederRun, error) {
	return s.queryRuns(ctx, `SELECT `+feederRunCols+` FROM voice_feeder_runs WHERE generation_id = ? AND deleted_at IS NULL
		AND status IN ('queued','running','retrying')`, genID)
}

// LatestIntakeRun returns the newest intake run for a recording.
func (s *VoicePlatformStore) LatestIntakeRun(ctx context.Context, recordingID string) (*FeederRun, error) {
	r, err := scanFeederRun(s.db.QueryRowContext(ctx, `SELECT `+feederRunCols+` FROM voice_feeder_runs WHERE subject_id = ? AND kind = 'intake'
		AND deleted_at IS NULL ORDER BY created_at DESC, id DESC LIMIT 1`, recordingID))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrIntakeNotFound
	}
	return r, err
}

// RunUpdate changes selected fields of a run. Nil fields are left alone.
type FeederRunUpdate struct {
	Stage        *voicefeeder.Stage
	Status       *voicefeeder.Status
	Progress     *float64
	Attempt      *int
	MaxAttempts  *int
	Cycle        *int
	Confidence   *voicefeeder.Confidence
	ClearScore   bool
	GenerationID *string
	JobID        *string
	Error        *string
	ProfileID    *string
	ProfileVer   *int
}

// UpdateFeederRun applies u. A terminal status stamps finished_at; moving
// back to an active status clears it.
func (s *VoicePlatformStore) UpdateFeederRun(ctx context.Context, id string, u FeederRunUpdate) error {
	sets := []string{"updated_at = ?", "row_version = row_version + 1"}
	now := tsNow()
	args := []any{now}
	add := func(col string, v any) {
		sets = append(sets, col+" = ?")
		args = append(args, v)
	}
	if u.Stage != nil {
		add("stage", string(*u.Stage))
	}
	if u.Status != nil {
		add("status", string(*u.Status))
		if u.Status.Active() {
			sets = append(sets, "finished_at = NULL")
		} else {
			add("finished_at", now)
		}
	}
	if u.Progress != nil {
		add("progress", *u.Progress)
	}
	if u.Attempt != nil {
		add("attempt", *u.Attempt)
	}
	if u.MaxAttempts != nil {
		add("max_attempts", *u.MaxAttempts)
	}
	if u.Cycle != nil {
		add("cycle", *u.Cycle)
	}
	if u.Confidence != nil {
		b, _ := json.Marshal(u.Confidence)
		add("confidence", u.Confidence.Score)
		add("confidence_detail", string(b))
	} else if u.ClearScore {
		sets = append(sets, "confidence = NULL", "confidence_detail = NULL")
	}
	if u.GenerationID != nil {
		add("generation_id", nullIfEmpty(*u.GenerationID))
	}
	if u.JobID != nil {
		add("job_id", nullIfEmpty(*u.JobID))
	}
	if u.Error != nil {
		add("error_message", nullIfEmpty(*u.Error))
	}
	if u.ProfileID != nil {
		add("profile_id", nullIfEmpty(*u.ProfileID))
	}
	if u.ProfileVer != nil {
		add("profile_version", *u.ProfileVer)
	}
	args = append(args, id)
	_, err := s.db.ExecContext(ctx, `UPDATE voice_feeder_runs SET `+strings.Join(sets, ", ")+` WHERE id = ?`, args...)
	return err
}

// ---------------------------------------------------------------- events

// FeederEvent is one line of a run's log.
type FeederEvent struct {
	ID        int64             `json:"id"`
	RunID     string            `json:"runId"`
	Stage     voicefeeder.Stage `json:"stage"`
	Level     string            `json:"level"`
	Message   string            `json:"message"`
	Progress  *float64          `json:"progress,omitempty"`
	Attempt   int               `json:"attempt"`
	CreatedAt string            `json:"createdAt"`
}

// maxEventMessage bounds one log line; worker errors can be long.
const maxEventMessage = 2000

// AppendFeederEvent adds a log line.
func (s *VoicePlatformStore) AppendFeederEvent(ctx context.Context, e FeederEvent) error {
	if len(e.Message) > maxEventMessage {
		e.Message = e.Message[:maxEventMessage] + "…"
	}
	switch e.Level {
	case "info", "progress", "warn", "error":
	default:
		e.Level = "info"
	}
	var p any
	if e.Progress != nil {
		p = *e.Progress
	}
	_, err := s.db.ExecContext(ctx, `INSERT INTO voice_feeder_events (run_id, stage, level, message, progress, attempt, created_at)
		VALUES (?,?,?,?,?,?,?)`, e.RunID, string(e.Stage), e.Level, e.Message, p, e.Attempt, tsNow())
	return err
}

// FeederEvents returns a run's log after event id `after`, oldest first.
func (s *VoicePlatformStore) FeederEvents(ctx context.Context, runID string, after int64, limit int) ([]FeederEvent, error) {
	if limit <= 0 || limit > 1000 {
		limit = 500
	}
	rows, err := s.db.QueryContext(ctx, `SELECT id, run_id, stage, level, message, progress, attempt, created_at
		FROM voice_feeder_events WHERE run_id = ? AND id > ? AND deleted_at IS NULL ORDER BY id LIMIT ?`, runID, after, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []FeederEvent{}
	for rows.Next() {
		var e FeederEvent
		var p sql.NullFloat64
		if err := rows.Scan(&e.ID, &e.RunID, &e.Stage, &e.Level, &e.Message, &p, &e.Attempt, &e.CreatedAt); err != nil {
			return nil, err
		}
		if p.Valid {
			v := p.Float64
			e.Progress = &v
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// ---------------------------------------------------------------- summaries

// ReviewStats counts one recording's segments for the review stage.
type ReviewStats struct {
	Total        int `json:"total"`
	AutoRejected int `json:"autoRejected"`
	Pending      int `json:"pending"`
	Approved     int `json:"approved"`
	Rejected     int `json:"rejected"`
	ApprovedMS   int `json:"approvedMs"`
}

// Reviewable is how many segments need a human decision.
func (r ReviewStats) Reviewable() int { return r.Total - r.AutoRejected }

// Fraction is the share of reviewable segments decided.
func (r ReviewStats) Fraction() float64 {
	if r.Reviewable() == 0 {
		return 1
	}
	return float64(r.Approved+r.Rejected) / float64(r.Reviewable())
}

// RecordingReviewStats counts a recording's segments by review outcome.
func (s *VoicePlatformStore) RecordingReviewStats(ctx context.Context, recordingID string) (ReviewStats, error) {
	var r ReviewStats
	err := s.db.QueryRowContext(ctx, `SELECT COUNT(*),
		COALESCE(SUM(CASE WHEN status = 'rejected' AND reject_reason = 'auto_screen' THEN 1 ELSE 0 END),0),
		COALESCE(SUM(CASE WHEN status = 'pending' THEN 1 ELSE 0 END),0),
		COALESCE(SUM(CASE WHEN status = 'approved' THEN 1 ELSE 0 END),0),
		COALESCE(SUM(CASE WHEN status = 'rejected' AND COALESCE(reject_reason,'') <> 'auto_screen' THEN 1 ELSE 0 END),0),
		COALESCE(SUM(CASE WHEN status = 'approved' THEN end_ms - start_ms ELSE 0 END),0)
		FROM voice_dataset_segments WHERE recording_id = ? AND deleted_at IS NULL`, recordingID).
		Scan(&r.Total, &r.AutoRejected, &r.Pending, &r.Approved, &r.Rejected, &r.ApprovedMS)
	return r, err
}

// FeederVoiceSummary is the overview row of one minister.
type FeederVoiceSummary struct {
	IntakeByStatus map[string]int `json:"intakeByStatus"`
	ScriptByStatus map[string]int `json:"scriptByStatus"`
	AvgConfidence  *float64       `json:"avgScriptConfidence"`
	ApprovedMS     int            `json:"approvedSpeechMs"`
	PendingReview  int            `json:"segmentsAwaitingReview"`
	LastActivity   string         `json:"lastActivity,omitempty"`
}

// FeederSummaries returns one summary per voice that has feeder activity or
// segments.
func (s *VoicePlatformStore) FeederSummaries(ctx context.Context) (map[string]*FeederVoiceSummary, error) {
	out := map[string]*FeederVoiceSummary{}
	get := func(id string) *FeederVoiceSummary {
		if out[id] == nil {
			out[id] = &FeederVoiceSummary{IntakeByStatus: map[string]int{}, ScriptByStatus: map[string]int{}}
		}
		return out[id]
	}
	err := s.eachRow(ctx, func(sc func(...any) error) error {
		var voice, kind, status, last string
		var n int
		if err := sc(&voice, &kind, &status, &n, &last); err != nil {
			return err
		}
		v := get(voice)
		if kind == string(voicefeeder.KindScript) {
			v.ScriptByStatus[status] += n
		} else {
			v.IntakeByStatus[status] += n
		}
		if last > v.LastActivity {
			v.LastActivity = last
		}
		return nil
	}, `SELECT voice_id, kind, status, COUNT(*), MAX(updated_at) FROM voice_feeder_runs
		WHERE deleted_at IS NULL GROUP BY voice_id, kind, status`)
	if err != nil {
		return nil, err
	}
	err = s.eachRow(ctx, func(sc func(...any) error) error {
		var voice string
		var avg float64
		if err := sc(&voice, &avg); err != nil {
			return err
		}
		get(voice).AvgConfidence = &avg
		return nil
	}, `SELECT voice_id, AVG(confidence) FROM voice_feeder_runs
		WHERE kind = 'script' AND confidence IS NOT NULL AND deleted_at IS NULL GROUP BY voice_id`)
	if err != nil {
		return nil, err
	}
	err = s.eachRow(ctx, func(sc func(...any) error) error {
		var voice string
		var ms, pending int
		if err := sc(&voice, &ms, &pending); err != nil {
			return err
		}
		v := get(voice)
		v.ApprovedMS, v.PendingReview = ms, pending
		return nil
	}, `SELECT voice_id,
		COALESCE(SUM(CASE WHEN status = 'approved' THEN end_ms - start_ms ELSE 0 END),0),
		COALESCE(SUM(CASE WHEN status = 'pending' AND dataset_id IS NULL THEN 1 ELSE 0 END),0)
		FROM voice_dataset_segments WHERE deleted_at IS NULL GROUP BY voice_id`)
	if err != nil {
		return nil, err
	}
	return out, nil
}

// eachRow runs q and calls fn with a scanner for every row.
func (s *VoicePlatformStore) eachRow(ctx context.Context, fn func(scan func(...any) error) error, q string, args ...any) error {
	rows, err := s.db.QueryContext(ctx, q, args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		if err := fn(rows.Scan); err != nil {
			return err
		}
	}
	return rows.Err()
}

// CoverageCell is the latest script run for one confession and minister.
type CoverageCell struct {
	SubjectID  string             `json:"confessionId"`
	Label      string             `json:"label"`
	VoiceID    string             `json:"voiceId"`
	RunID      string             `json:"runId"`
	Status     voicefeeder.Status `json:"status"`
	Confidence *float64           `json:"confidence"`
	Profile    int                `json:"profileVersion,omitempty"`
}

// ScriptCoverage returns, for each confession and minister pair that has
// been fed, the newest run. It is how an admin sees that one minister covers
// many confessions and one confession can be offered in many voices.
func (s *VoicePlatformStore) ScriptCoverage(ctx context.Context, limit int) ([]CoverageCell, error) {
	if limit <= 0 || limit > 5000 {
		limit = 2000
	}
	rows, err := s.db.QueryContext(ctx, `SELECT subject_id, label, voice_id, id, status, confidence, COALESCE(profile_version,0)
		FROM (SELECT r.*, ROW_NUMBER() OVER (PARTITION BY subject_id, voice_id ORDER BY created_at DESC, id DESC) AS rn
		      FROM voice_feeder_runs r WHERE kind = 'script' AND subject_id IS NOT NULL AND deleted_at IS NULL) latest
		WHERE rn = 1 ORDER BY label, voice_id LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []CoverageCell{}
	for rows.Next() {
		var c CoverageCell
		var conf sql.NullFloat64
		if err := rows.Scan(&c.SubjectID, &c.Label, &c.VoiceID, &c.RunID, &c.Status, &conf, &c.Profile); err != nil {
			return nil, err
		}
		if conf.Valid {
			v := conf.Float64
			c.Confidence = &v
		}
		out = append(out, c)
	}
	return out, rows.Err()
}
