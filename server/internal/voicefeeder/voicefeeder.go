// Package voicefeeder is the pure logic of the minister voice feeder engine:
// the fixed stage plan of every feeder run, how far along a run is, the
// confidence score of what it produced, and the locked voice profile that
// keeps one minister's voice identical across every confession script.
//
// Nothing here touches the database, the queue or a worker. The API layer
// (internal/api/voice_feeder.go) records runs and events and calls into this
// package to decide progress, confidence and drift, so those decisions are
// deterministic and unit-tested.
package voicefeeder

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"math"
	"strconv"
	"strings"
)

// Kind is what a feeder run feeds.
type Kind string

const (
	// KindIntake digests one licensed source recording into reviewable,
	// transcribed, speaker-checked segments.
	KindIntake Kind = "intake"
	// KindScript renders one confession script in a minister's locked voice.
	KindScript Kind = "script"
)

// Status is where a run stands overall. The set is closed and mirrored by
// the CHECK constraint in migration 0040.
type Status string

const (
	StatusQueued      Status = "queued"
	StatusRunning     Status = "running"
	StatusRetrying    Status = "retrying" // an attempt failed transiently; the same run is retried in place
	StatusNeedsReview Status = "needs_review"
	StatusHeld        Status = "held" // stopped on purpose: rights, licence, or voice profile drift
	StatusSucceeded   Status = "succeeded"
	StatusFailed      Status = "failed"
)

// Active reports whether a run can still move on its own.
func (s Status) Active() bool {
	return s == StatusQueued || s == StatusRunning || s == StatusRetrying
}

// Stage is one fixed step of a run.
type Stage string

// Intake stages, in order.
const (
	StageUpload     Stage = "upload"
	StageQueued     Stage = "queued"
	StageExtract    Stage = "extract_audio"
	StageSegment    Stage = "segment"
	StageTranscribe Stage = "transcribe"
	StageSpeaker    Stage = "speaker_match"
	StageSync       Stage = "sync"
	StageReview     Stage = "review"
	StageReady      Stage = "ready"
)

// Script stages, in order (StageQueued and StageReady are shared).
const (
	StagePrepare    Stage = "prepare"
	StageProfile    Stage = "profile_check"
	StageSynthesize Stage = "synthesize"
	StageVerify     Stage = "verify"
	StageScore      Stage = "score"
)

// StageInfo describes one stage for the console and for progress weighting.
type StageInfo struct {
	Stage  Stage   `json:"stage"`
	Label  string  `json:"label"`
	Detail string  `json:"detail"`
	Weight float64 `json:"weight"`
}

// IntakeStages is the fixed digestion plan of one source recording. The
// weights reflect where wall-clock time goes on a GPU worker: transcription
// dominates, then segmentation and the speaker check.
var IntakeStages = []StageInfo{
	{StageUpload, "Upload", "File received, hashed and stored privately", 5},
	{StageQueued, "Queued", "Waiting for a digestion worker", 2},
	{StageExtract, "Extract audio", "Audio track decoded (ffmpeg for video and compressed media) and cleaned", 8},
	{StageSegment, "Segment", "Speech found and cut into utterances (voice activity detection)", 10},
	{StageTranscribe, "Transcribe", "Speech recognised for every utterance", 40},
	{StageSpeaker, "Speaker match", "Each utterance compared with the minister's verified reference", 10},
	{StageSync, "Sync", "Transcripts aligned to utterance timestamps and quality scored", 10},
	{StageReview, "Human review", "A reviewer verifies each transcript and approves or rejects it", 15},
	{StageReady, "Ready", "Approved utterances are available to the minister's dataset", 0},
}

// ScriptStages is the fixed render plan of one confession script.
var ScriptStages = []StageInfo{
	{StagePrepare, "Prepare script", "Safety check, normalisation, word count and expected length", 5},
	{StageProfile, "Voice profile check", "Model, engine revision and reference must match the locked profile", 5},
	{StageQueued, "Queued", "Waiting for a GPU render slot", 5},
	{StageSynthesize, "Synthesize", "The minister's locked voice renders the script", 60},
	{StageVerify, "Verify", "Rendered identity, pacing and audio health are checked", 15},
	{StageScore, "Confidence", "Signals are combined into one confidence score", 10},
	{StageReady, "Ready for QA", "Waiting for a producer to approve it for listeners", 0},
}

// Stages returns the plan for kind.
func Stages(k Kind) []StageInfo {
	if k == KindScript {
		return ScriptStages
	}
	return IntakeStages
}

// ValidStage reports whether s belongs to kind's plan.
func ValidStage(k Kind, s Stage) bool {
	for _, st := range Stages(k) {
		if st.Stage == s {
			return true
		}
	}
	return false
}

// Progress is the overall percentage (0..100) of a run that is at stage
// current, with within (0..1) of that stage done. Every earlier stage counts
// as complete. Ready is always 100.
func Progress(k Kind, current Stage, within float64) float64 {
	plan := Stages(k)
	var total, done float64
	found := false
	for _, st := range plan {
		total += st.Weight
		if found {
			continue
		}
		if st.Stage == current {
			found = true
			done += st.Weight * clamp01(within)
			continue
		}
		done += st.Weight
	}
	if !found || total == 0 {
		return 0
	}
	if current == StageReady {
		return 100
	}
	return round1(100 * done / total)
}

// ---------------------------------------------------------------- confidence

// Confidence levels.
const (
	LevelHigh   = "high"
	LevelMedium = "medium"
	LevelLow    = "low"
)

// Thresholds for the confidence levels. A script render at or above High is
// ready for QA; between Medium and High it is flagged for a closer listen;
// below Medium it needs review before anyone should approve it.
const (
	HighConfidence   = 0.80
	MediumConfidence = 0.60
)

// Signal is one measured (or explicitly unmeasured) input to a confidence
// score. Score is nil when the signal could not be measured, and then it
// carries no weight: an unmeasured signal is reported, never guessed.
type Signal struct {
	Name   string   `json:"name"`
	Label  string   `json:"label"`
	Score  *float64 `json:"score"`
	Weight float64  `json:"weight"`
	// Gate signals veto: a gate scoring below 0.5 sets the whole score to 0.
	Gate bool   `json:"gate,omitempty"`
	Note string `json:"note,omitempty"`
}

// Confidence is a combined score with the evidence behind it.
type Confidence struct {
	Score float64 `json:"score"`
	Level string  `json:"level"`
	// Coverage is the share of the intended weight that was actually
	// measured. A 0.9 score with 0.4 coverage is weaker evidence than it looks.
	Coverage float64  `json:"coverage"`
	Vetoed   bool     `json:"vetoed,omitempty"`
	Signals  []Signal `json:"signals"`
}

// Combine weights the measured signals. Gates veto.
func Combine(signals []Signal) Confidence {
	var sum, w, intended float64
	vetoed := false
	for _, s := range signals {
		intended += s.Weight
		if s.Score == nil {
			continue
		}
		v := clamp01(*s.Score)
		if s.Gate && v < 0.5 {
			vetoed = true
		}
		sum += v * s.Weight
		w += s.Weight
	}
	c := Confidence{Signals: signals, Vetoed: vetoed}
	if w > 0 {
		c.Score = round3(sum / w)
	}
	if intended > 0 {
		c.Coverage = round3(w / intended)
	}
	if vetoed {
		c.Score = 0
	}
	c.Level = Level(c.Score)
	// Thin evidence cannot be high confidence: with under 60% of the
	// intended weight measured, the score is at most "medium" however good
	// the measured part looks.
	if c.Level == LevelHigh && c.Coverage < MinCoverageForHigh {
		c.Level = LevelMedium
	}
	return c
}

// MinCoverageForHigh is the measured share a "high" level needs.
const MinCoverageForHigh = 0.6

// Level names a score.
func Level(score float64) string {
	switch {
	case score >= HighConfidence:
		return LevelHigh
	case score >= MediumConfidence:
		return LevelMedium
	default:
		return LevelLow
	}
}

func f(v float64) *float64 { return &v }

// SegmentEvidence summarises what a digestion produced for one recording.
type SegmentEvidence struct {
	DurationMS        int
	Segments          int
	KeptSegments      int // not auto-rejected by the screen
	KeptMS            int
	SpeakerConfidence []float64 // measured values only
	ASRConfidence     []float64
	Quality           []float64
	LossySource       bool
	ReferenceUsed     bool
}

// IntakeConfidence scores one digested recording.
func IntakeConfidence(e SegmentEvidence) Confidence {
	sig := make([]Signal, 0, 4)
	speaker := Signal{Name: "speaker_match", Label: "Speaker match", Weight: 0.35, Gate: true}
	if m, ok := mean(e.SpeakerConfidence); ok {
		speaker.Score = f(m)
		if !e.ReferenceUsed {
			speaker.Note = "compared with the recording's majority voice, not a verified reference clip"
		}
	} else {
		speaker.Note = "not measured by the worker"
	}
	sig = append(sig, speaker)

	asr := Signal{Name: "transcription", Label: "Transcription confidence", Weight: 0.25}
	if m, ok := mean(e.ASRConfidence); ok {
		asr.Score = f(m)
	} else {
		asr.Note = "speech recognition did not report a confidence; reviewers transcribe by ear"
	}
	sig = append(sig, asr)

	q := Signal{Name: "audio_quality", Label: "Audio quality (SNR, clipping, level)", Weight: 0.25}
	if m, ok := mean(e.Quality); ok {
		q.Score = f(m)
		if e.LossySource {
			q.Note = "compressed source media: codec artefacts can carry into the voice"
		}
	}
	sig = append(sig, q)

	usable := Signal{Name: "usable_speech", Label: "Usable speech share", Weight: 0.15}
	if e.DurationMS > 0 {
		// A sermon is rarely more than ~60% clean solo speech (music,
		// congregation, pauses), so 60% usable counts as full marks.
		share := float64(e.KeptMS) / float64(e.DurationMS)
		usable.Score = f(math.Min(1, share/0.6))
		usable.Note = fmt.Sprintf("%.0f%% of the recording kept for review", 100*share)
	}
	sig = append(sig, usable)
	return Combine(sig)
}

// ScriptEvidence is everything known about one finished render.
type ScriptEvidence struct {
	Profile *Profile
	// Rendered identity, as the worker and the plan reported it.
	ModelID       string
	EngineVersion string
	ReferenceID   string
	FellBack      bool
	// ModelScore is the model's evaluated ICF_VOICE_SCORE (0 when unknown).
	ModelScore float64
	// Words is the spoken word count of the normalised script.
	Words      int
	DurationMS int
	Audio      *AudioStats // nil when the master could not be analysed
}

// ScriptConfidence scores one rendered confession script.
func ScriptConfidence(e ScriptEvidence) Confidence {
	sig := make([]Signal, 0, 5)

	id := Signal{Name: "voice_identity", Label: "Locked voice identity", Weight: 0.30, Gate: true}
	switch drift := e.Profile.Drift(e.ModelID, e.EngineVersion, e.ReferenceID); {
	case e.FellBack:
		id.Score, id.Note = f(0), "a fallback model rendered this script, not the locked profile"
	case drift != "":
		id.Score, id.Note = f(0), drift
	default:
		id.Score, id.Note = f(1), fmt.Sprintf("profile v%d: model, engine revision and reference all match", e.Profile.Version)
	}
	sig = append(sig, id)

	mq := Signal{Name: "model_quality", Label: "Voice model evaluation (ICF voice score)", Weight: 0.25}
	if e.ModelScore > 0 {
		mq.Score = f(e.ModelScore)
		mq.Note = "golden-set evaluation of the locked model, including speaker similarity"
	} else {
		mq.Note = "the locked model has no recorded evaluation"
	}
	sig = append(sig, mq)

	pace := Signal{Name: "pacing", Label: "Pacing against the minister's own speech rate", Weight: 0.20}
	if exp := ExpectedDurationMS(e.Words, e.Profile.WordsPerMinute, e.Profile.Speed); exp > 0 && e.DurationMS > 0 {
		ratio := float64(e.DurationMS) / float64(exp)
		pace.Score = f(math.Max(0, 1-math.Abs(ratio-1)/0.5))
		pace.Note = fmt.Sprintf("rendered %s, expected about %s (%.2fx)", fmtDur(e.DurationMS), fmtDur(exp), ratio)
		if e.Profile.WordsPerMinute <= 0 {
			pace.Note += "; baseline is a default rate because no approved transcripts exist yet"
		}
	} else {
		pace.Note = "duration or word count unavailable"
	}
	sig = append(sig, pace)

	ah := Signal{Name: "audio_health", Label: "Audio health (clipping, silence, level)", Weight: 0.15}
	if e.Audio != nil {
		ah.Score = f(e.Audio.Health())
		ah.Note = e.Audio.Summary()
	} else {
		ah.Note = "the master could not be analysed"
	}
	sig = append(sig, ah)

	// Honest about what is not measured yet: per-render speaker similarity
	// needs a licensed speaker-embedding model (docs/14, voice-bench -scorer).
	sig = append(sig, Signal{Name: "speaker_similarity", Label: "Speaker similarity of this render", Weight: 0.10,
		Note: "not measured: needs a licensed speaker-embedding model; the blind test is the evidence until then"})
	return Combine(sig)
}

// DefaultWordsPerMinute is used for pacing until the minister has approved
// transcripts to measure their own rate from.
const DefaultWordsPerMinute = 150

// ExpectedDurationMS estimates spoken length.
func ExpectedDurationMS(words int, wpm, speed float64) int {
	if words <= 0 {
		return 0
	}
	if wpm <= 0 {
		wpm = DefaultWordsPerMinute
	}
	if speed <= 0 {
		speed = 1
	}
	return int(float64(words) / (wpm * speed) * 60000)
}

// WordCount counts spoken words in plain text.
func WordCount(plain string) int { return len(strings.Fields(plain)) }

// ---------------------------------------------------------------- profile

// Profile is the locked voice of one minister: the exact model, engine
// revision, reference clip and delivery settings every confession script is
// rendered with. Locking is what keeps one voice consistent across scripts:
// a promotion or a new reference does not silently change renders, it shows
// as drift and stops new renders until someone re-locks deliberately.
type Profile struct {
	ID             string  `json:"id"`
	VoiceID        string  `json:"voiceId"`
	Version        int     `json:"version"`
	ModelID        string  `json:"modelId"`
	ModelVersion   string  `json:"modelVersion"`
	Engine         string  `json:"engine"`
	EngineVersion  string  `json:"engineVersion"`
	ReferenceID    string  `json:"referenceId,omitempty"`
	Style          string  `json:"style"`
	Language       string  `json:"language"`
	Locale         string  `json:"locale,omitempty"`
	Speed          float64 `json:"speed"`
	Pitch          float64 `json:"pitch"`
	WordsPerMinute float64 `json:"wordsPerMinute,omitempty"`
	Hash           string  `json:"hash"`
	Status         string  `json:"status"`
	Note           string  `json:"note,omitempty"`
	LockedBy       string  `json:"lockedBy,omitempty"`
	CreatedAt      string  `json:"createdAt"`
}

// ComputeHash fingerprints everything that changes how the voice sounds.
// The pacing baseline is excluded: it describes the minister, not the render.
func (p *Profile) ComputeHash() string {
	parts := []string{"icf:voice-profile:v1", p.VoiceID, p.ModelID, p.ModelVersion, strings.ToLower(p.Engine), p.EngineVersion,
		p.ReferenceID, strings.ToLower(p.Style), p.Language, p.Locale,
		strconv.FormatFloat(p.Speed, 'f', 3, 64), strconv.FormatFloat(p.Pitch, 'f', 3, 64)}
	sum := sha256.Sum256([]byte(strings.Join(parts, "\x00")))
	return hex.EncodeToString(sum[:])
}

// Drift explains how a render's identity differs from the profile, or "".
func (p *Profile) Drift(modelID, engineVersion, referenceID string) string {
	if p == nil {
		return "no voice profile is locked for this minister"
	}
	var d []string
	if modelID != p.ModelID {
		d = append(d, fmt.Sprintf("model %s instead of %s", short(modelID), short(p.ModelID)))
	}
	if engineVersion != "" && engineVersion != p.EngineVersion {
		d = append(d, fmt.Sprintf("engine revision %s instead of %s", short(engineVersion), short(p.EngineVersion)))
	}
	if p.ReferenceID != "" && referenceID != p.ReferenceID {
		d = append(d, fmt.Sprintf("reference %s instead of %s", short(referenceID), short(p.ReferenceID)))
	}
	if len(d) == 0 {
		return ""
	}
	return "voice drifted from locked profile v" + strconv.Itoa(p.Version) + ": " + strings.Join(d, ", ")
}

// SpeechRate measures words per minute from verified transcripts. It needs
// at least 30 seconds of approved speech to say anything.
func SpeechRate(words int, speechMS int) float64 {
	if speechMS < 30000 || words == 0 {
		return 0
	}
	return round1(float64(words) / (float64(speechMS) / 60000))
}

// ---------------------------------------------------------------- helpers

func mean(v []float64) (float64, bool) {
	if len(v) == 0 {
		return 0, false
	}
	var s float64
	for _, x := range v {
		s += x
	}
	return s / float64(len(v)), true
}

func clamp01(v float64) float64 {
	if math.IsNaN(v) || v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func round1(v float64) float64 { return math.Round(v*10) / 10 }
func round3(v float64) float64 { return math.Round(v*1000) / 1000 }

func short(s string) string {
	if s == "" {
		return "(none)"
	}
	if len(s) > 18 {
		return s[:18] + "…"
	}
	return s
}

func fmtDur(ms int) string {
	s := ms / 1000
	if s < 60 {
		return fmt.Sprintf("%.1fs", float64(ms)/1000)
	}
	return fmt.Sprintf("%dm%02ds", s/60, s%60)
}
