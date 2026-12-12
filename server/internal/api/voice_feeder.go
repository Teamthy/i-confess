package api

// The minister voice feeder engine.
//
// The feeder makes the voice pipeline observable and keeps one minister's
// voice fixed across every confession script:
//
//   - Intake runs follow one source recording from upload through audio
//     extraction, segmentation, the speaker check, transcription and sync to
//     human review, with live progress read from the worker while it digests.
//   - Script runs follow one confession script through preparation, the
//     locked-profile check, synthesis, verification and a confidence score.
//   - A voice profile pins the exact model, engine revision, reference clip
//     and delivery settings. A script is never rendered with anything else:
//     if the voice has drifted (a new promotion, a new reference) the run is
//     held until someone deliberately re-locks.
//
// Every retry happens in place: the same run row counts attempts and keeps
// one log, whether the queue retries a transient failure on its own or an
// admin retries a held or failed run. The hooks called from the intake and
// render paths never fail those paths; feeder bookkeeping errors are logged.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/Teamthy/i-confess/internal/httpx"
	"github.com/Teamthy/i-confess/internal/jobs"
	"github.com/Teamthy/i-confess/internal/store"
	"github.com/Teamthy/i-confess/internal/voicedata"
	"github.com/Teamthy/i-confess/internal/voiceengine"
	"github.com/Teamthy/i-confess/internal/voicefeeder"
	"github.com/Teamthy/i-confess/internal/voicegov"
)

// JobFeederScript prepares one script run, checks it against the locked
// voice profile and queues its render.
const JobFeederScript = "voice.feeder.script"

// maxFeederScripts bounds one request; larger catalogues go in several.
const maxFeederScripts = 500

// ---------------------------------------------------------------- bookkeeping

func ptr[T any](v T) *T { return &v }

// feed applies an update and appends a log line. Failures are logged only:
// the feeder observes the pipeline and must never break it.
func (h *Handler) feed(ctx context.Context, run *store.FeederRun, u store.FeederRunUpdate, level, msg string) {
	if run == nil || h.vplat == nil {
		return
	}
	ctx = context.WithoutCancel(ctx)
	if u.Stage != nil {
		run.Stage = *u.Stage
	}
	if u.Status != nil {
		run.Status = *u.Status
	}
	if u.Attempt != nil {
		run.Attempt = *u.Attempt
	}
	if u.Progress == nil && (u.Stage != nil || u.Status != nil) {
		within := 0.0
		if run.Status == voicefeeder.StatusSucceeded {
			within = 1
		}
		u.Progress = ptr(voicefeeder.Progress(run.Kind, run.Stage, within))
	}
	if u.Progress != nil {
		run.Progress = *u.Progress
	}
	if err := h.vplat.UpdateFeederRun(ctx, run.ID, u); err != nil {
		log.Printf("feeder: update %s: %v", run.ID, err)
	}
	if msg == "" {
		return
	}
	if err := h.vplat.AppendFeederEvent(ctx, store.FeederEvent{RunID: run.ID, Stage: run.Stage, Level: level, Message: msg,
		Progress: ptr(run.Progress), Attempt: run.Attempt}); err != nil {
		log.Printf("feeder: log %s: %v", run.ID, err)
	}
}

func (h *Handler) feedLog(ctx context.Context, run *store.FeederRun, level, msg string) {
	h.feed(ctx, run, store.FeederRunUpdate{}, level, msg)
}

func attemptText(attempt, max int) string {
	if max > 0 {
		return fmt.Sprintf("attempt %d of %d", attempt, max)
	}
	return fmt.Sprintf("attempt %d", attempt)
}

// ---------------------------------------------------------------- intake hooks

func (h *Handler) feederIntakeUploaded(ctx context.Context, rec *store.Recording, size int, ext string) {
	run := &store.FeederRun{VoiceID: rec.VoiceID, Kind: voicefeeder.KindIntake, SubjectID: rec.ID, Label: rec.Title,
		Stage: voicefeeder.StageUpload, Status: voicefeeder.StatusRunning, CreatedBy: rec.UploadedBy}
	run.Progress = voicefeeder.Progress(voicefeeder.KindIntake, voicefeeder.StageQueued, 0)
	if err := h.vplat.CreateFeederRun(ctx, run); err != nil {
		log.Printf("feeder: create intake run for %s: %v", rec.ID, err)
		return
	}
	h.feedLog(ctx, run, "info", fmt.Sprintf("Received %q (%s, %.1f MB), SHA-256 %s…, stored privately", rec.Title,
		strings.TrimPrefix(ext, "."), float64(size)/(1<<20), rec.SHA256[:12]))
	if !rec.ProcessingPermission {
		h.feed(ctx, run, store.FeederRunUpdate{Stage: ptr(voicefeeder.StageQueued), Status: ptr(voicefeeder.StatusHeld),
			Error: ptr("the recording's licence does not permit processing")}, "warn",
			"Held: the recording's licence does not permit processing, so it will not be digested")
	}
}

func (h *Handler) feederIntakeQueued(ctx context.Context, rec *store.Recording, jobID string, enqueueErr error) {
	run, err := h.vplat.LatestIntakeRun(ctx, rec.ID)
	switch {
	case errors.Is(err, store.ErrIntakeNotFound):
		// Uploaded before the feeder existed: start its run now.
		run = &store.FeederRun{VoiceID: rec.VoiceID, Kind: voicefeeder.KindIntake, SubjectID: rec.ID, Label: rec.Title,
			Stage: voicefeeder.StageQueued, Status: voicefeeder.StatusQueued, CreatedBy: rec.UploadedBy}
		if err := h.vplat.CreateFeederRun(ctx, run); err != nil {
			log.Printf("feeder: create intake run for %s: %v", rec.ID, err)
			return
		}
	case err != nil:
		log.Printf("feeder: load intake run for %s: %v", rec.ID, err)
		return
	}
	u := store.FeederRunUpdate{Stage: ptr(voicefeeder.StageQueued), Status: ptr(voicefeeder.StatusQueued), JobID: ptr(jobID),
		Attempt: ptr(0), Error: ptr("")}
	msg := "Queued for digestion"
	if run.Stage != voicefeeder.StageUpload && run.Stage != voicefeeder.StageQueued {
		// A re-digestion reuses the run: same row, next cycle, one history.
		u.Cycle, u.ClearScore = ptr(run.Cycle+1), true
		msg = fmt.Sprintf("Re-digestion requested: retrying in place (cycle %d)", run.Cycle+1)
	}
	if enqueueErr != nil {
		u.Status, u.Error = ptr(voicefeeder.StatusFailed), ptr("could not queue digestion")
		h.feed(ctx, run, u, "error", "Could not queue digestion: "+enqueueErr.Error())
		return
	}
	h.feed(ctx, run, u, "info", msg)
}

func (h *Handler) feederIntakeHeld(ctx context.Context, recID, why string) {
	run, err := h.vplat.LatestIntakeRun(ctx, recID)
	if err != nil {
		return
	}
	h.feed(ctx, run, store.FeederRunUpdate{Status: ptr(voicefeeder.StatusHeld), Error: ptr(why)}, "warn", "Held: "+why)
}

func (h *Handler) feederIntakeStarted(ctx context.Context, rec *store.Recording, job *jobs.Job, withRef bool) *store.FeederRun {
	run, err := h.vplat.LatestIntakeRun(ctx, rec.ID)
	if err != nil {
		return nil
	}
	ref := "the recording's majority voice (no verified reference clip yet)"
	if withRef {
		ref = "the minister's verified reference clip"
	}
	h.feed(ctx, run, store.FeederRunUpdate{Stage: ptr(voicefeeder.StageExtract), Status: ptr(voicefeeder.StatusRunning),
		Attempt: ptr(job.Attempts), MaxAttempts: ptr(job.MaxAttempts), Error: ptr("")}, "info",
		fmt.Sprintf("%s: digestion started on the worker; speaker check against %s",
			capitalize(attemptText(job.Attempts, job.MaxAttempts)), ref))
	return run
}

var workerStageLabels = map[voicefeeder.Stage]string{
	voicefeeder.StageExtract:    "Extracting and cleaning the audio track",
	voicefeeder.StageSegment:    "Finding speech and cutting utterances",
	voicefeeder.StageSpeaker:    "Matching each utterance to the minister",
	voicefeeder.StageTranscribe: "Transcribing utterances",
	voicefeeder.StageSync:       "Aligning transcripts and scoring quality",
}

// watchIngestProgress polls the worker for live digestion progress until
// stop is called. It writes a log line on each stage change and at every
// 25% within a stage, so the log reads as a story rather than a flood.
func (h *Handler) watchIngestProgress(ctx context.Context, run *store.FeederRun, recID string) (stop func()) {
	if run == nil || h.vworker == nil {
		return func() {}
	}
	every := h.feederPoll
	if every <= 0 {
		every = 2 * time.Second
	}
	wctx, cancel := context.WithCancel(ctx)
	done := make(chan struct{})
	go func() {
		defer close(done)
		t := time.NewTicker(every)
		defer t.Stop()
		lastStage, lastBucket, noted := voicefeeder.StageExtract, -1, false
		for {
			select {
			case <-wctx.Done():
				return
			case <-t.C:
			}
			pctx, pcancel := context.WithTimeout(wctx, 5*time.Second)
			p, err := h.vworker.IngestProgress(pctx, recID)
			pcancel()
			if wctx.Err() != nil {
				return
			}
			if err != nil {
				if !noted {
					noted = true
					h.feedLog(ctx, run, "info", "This worker does not report live progress for this recording; stages are filled in when digestion finishes")
				}
				continue
			}
			st := voicefeeder.Stage(p.Stage)
			if !voicefeeder.ValidStage(voicefeeder.KindIntake, st) || p.State != "running" {
				continue
			}
			u := store.FeederRunUpdate{Stage: ptr(st), Progress: ptr(voicefeeder.Progress(voicefeeder.KindIntake, st, p.Fraction))}
			bucket := int(p.Fraction * 4)
			switch {
			case st != lastStage:
				msg := workerStageLabels[st]
				if p.Message != "" {
					msg += ": " + p.Message
				}
				h.feed(ctx, run, u, "info", msg)
				lastStage, lastBucket = st, bucket
			case bucket != lastBucket && p.Total > 0:
				h.feed(ctx, run, u, "progress", fmt.Sprintf("%s: %d of %d", workerStageLabels[st], p.Done, p.Total))
				lastBucket = bucket
			default:
				h.feed(ctx, run, u, "", "")
			}
		}
	}()
	return func() { cancel(); <-done }
}

func (h *Handler) feederIntakeAttemptFailed(ctx context.Context, run *store.FeederRun, job *jobs.Job, class voiceengine.ErrorClass, cause error) {
	if run == nil {
		return
	}
	if class.Retryable() && job.Attempts < job.MaxAttempts {
		h.feed(ctx, run, store.FeederRunUpdate{Status: ptr(voicefeeder.StatusRetrying), Error: ptr(cause.Error())}, "warn",
			fmt.Sprintf("%s failed (%s): %v. Retrying in place with backoff", capitalize(attemptText(job.Attempts, job.MaxAttempts)), class, cause))
		return
	}
	h.feed(ctx, run, store.FeederRunUpdate{Status: ptr(voicefeeder.StatusFailed), Error: ptr(cause.Error())}, "error",
		fmt.Sprintf("Digestion failed on %s (%s): %v", attemptText(job.Attempts, job.MaxAttempts), class, cause))
}

func capitalize(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

// feederIntakeDigested writes the per-stage story from the worker's report
// and segments, scores the recording and moves it to human review.
func (h *Handler) feederIntakeDigested(ctx context.Context, run *store.FeederRun, rec *store.Recording, res *voiceengine.IngestResult,
	kept, rejected int, withRef bool) {
	if run == nil {
		return
	}
	var report map[string]any
	_ = json.Unmarshal(res.Report, &report)
	str := func(k string) string { s, _ := report[k].(string); return s }

	ev := voicefeeder.SegmentEvidence{DurationMS: res.DurationMS, Segments: len(res.Segments), ReferenceUsed: withRef}
	flags := map[string]int{}
	for _, sg := range res.Segments {
		if f := voicedata.Screen(sg, h.vintake.Thresholds); len(f) > 0 {
			for _, fl := range f {
				flags[strings.SplitN(fl, ":", 2)[0]]++
			}
			continue
		}
		ev.KeptSegments++
		ev.KeptMS += sg.EndMS - sg.StartMS
		if sg.SpeakerConfidence != nil {
			ev.SpeakerConfidence = append(ev.SpeakerConfidence, *sg.SpeakerConfidence)
		}
		if sg.ASRConfidence != nil {
			ev.ASRConfidence = append(ev.ASRConfidence, *sg.ASRConfidence)
		}
		ev.Quality = append(ev.Quality, sg.Quality)
	}
	src := "lossless master"
	if sm, ok := report["source_media"].(map[string]any); ok {
		ev.LossySource = sm["lossy"] == true
		src = fmt.Sprintf("%v via %v (compressed source)", sm["container"], sm["decoder"])
	}
	stage := func(st voicefeeder.Stage, level, msg string) {
		h.feed(ctx, run, store.FeederRunUpdate{Stage: ptr(st), Progress: ptr(voicefeeder.Progress(voicefeeder.KindIntake, st, 1))}, level, msg)
	}
	rate := ""
	if v, ok := report["source_sample_rate"].(float64); ok {
		rate = fmt.Sprintf(", %.0f Hz", v)
	}
	stage(voicefeeder.StageExtract, "info", fmt.Sprintf("Audio extracted: %s, %s%s", fmtMS(res.DurationMS), src, rate))
	vad := str("vad")
	if vad == "" {
		vad = "worker default"
	}
	stage(voicefeeder.StageSegment, "info", fmt.Sprintf("Found %d speech segments (%s VAD)", len(res.Segments), vad))
	asr := str("asr")
	trMsg := "Transcribed with " + orDash(asr)
	level := "info"
	if asr == "" || asr == "not_run" || asr == "none" {
		trMsg, level = "Speech recognition did not run; reviewers will transcribe by ear", "warn"
	} else if m, ok := meanOf(ev.ASRConfidence); ok {
		trMsg += fmt.Sprintf(", mean confidence %.0f%%", 100*m)
	}
	stage(voicefeeder.StageTranscribe, level, trMsg)
	sp := str("speaker_check")
	if sp == "" {
		sp = str("diarization")
	}
	spMsg := "Speaker check: " + orDash(sp)
	if m, ok := meanOf(ev.SpeakerConfidence); ok {
		spMsg += fmt.Sprintf(", mean match %.0f%%", 100*m)
	}
	level = "info"
	if note := str("speaker_check_note"); note != "" {
		spMsg += ". " + note
		level = "warn"
	}
	stage(voicefeeder.StageSpeaker, level, spMsg)
	syncMsg := fmt.Sprintf("Synced %d segments to their timestamps; %d kept for review (%s of speech), %d auto-rejected",
		len(res.Segments), kept, fmtMS(ev.KeptMS), rejected)
	if len(flags) > 0 {
		parts := []string{}
		for k, n := range flags {
			parts = append(parts, fmt.Sprintf("%s ×%d", k, n))
		}
		syncMsg += " (" + strings.Join(sortedStrings(parts), ", ") + ")"
	}
	stage(voicefeeder.StageSync, "info", syncMsg)

	conf := voicefeeder.IntakeConfidence(ev)
	u := store.FeederRunUpdate{Stage: ptr(voicefeeder.StageReview), Status: ptr(voicefeeder.StatusNeedsReview), Confidence: &conf, Error: ptr("")}
	msg := fmt.Sprintf("Digestion confidence %.0f%% (%s, %.0f%% of signals measured). Waiting for human review of %d segments",
		100*conf.Score, conf.Level, 100*conf.Coverage, kept)
	level = "info"
	if conf.Vetoed {
		msg = "Speaker check vetoed this recording: most speech does not match the minister. " + msg
		level = "warn"
	}
	if kept == 0 {
		msg, level = "No usable speech was found in this recording; nothing to review", "warn"
	}
	h.feed(ctx, run, u, level, msg)
	if kept == 0 {
		return
	}
	h.feederIntakeReviewed(ctx, rec.ID) // a re-digestion may already be decided
}

// feederIntakeReviewed tracks review progress and closes the run when every
// reviewable segment is decided.
func (h *Handler) feederIntakeReviewed(ctx context.Context, recordingID string) {
	run, err := h.vplat.LatestIntakeRun(ctx, recordingID)
	if err != nil || run.Stage != voicefeeder.StageReview {
		return
	}
	st, err := h.vplat.RecordingReviewStats(ctx, recordingID)
	if err != nil || st.Reviewable() == 0 {
		return
	}
	if st.Pending > 0 {
		h.feed(ctx, run, store.FeederRunUpdate{Progress: ptr(voicefeeder.Progress(voicefeeder.KindIntake, voicefeeder.StageReview, st.Fraction()))}, "", "")
		return
	}
	h.feed(ctx, run, store.FeederRunUpdate{Stage: ptr(voicefeeder.StageReady), Status: ptr(voicefeeder.StatusSucceeded)}, "info",
		fmt.Sprintf("Review complete: %d approved (%s of verified speech), %d rejected. Ready for the dataset",
			st.Approved, fmtMS(st.ApprovedMS), st.Rejected))
}

// ---------------------------------------------------------------- script runs

type feederScriptItem struct {
	Label        string `json:"label"`
	Text         string `json:"text"`
	ConfessionID string `json:"confessionId"`
}

// adminQueueFeederScripts queues confession scripts for one minister. Each
// becomes a script run rendered with the minister's locked profile.
func (h *Handler) adminQueueFeederScripts(w http.ResponseWriter, r *http.Request) {
	if h.vorch == nil || h.queue == nil {
		httpx.WriteError(w, http.StatusServiceUnavailable, "voice engine is not configured on this server")
		return
	}
	voiceID := r.PathValue("id")
	var req struct {
		Items         []feederScriptItem `json:"items"`
		ConfessionIDs []string           `json:"confessionIds"`
		Length        string             `json:"length"` // short | medium | long, for confessionIds
	}
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if n := len(req.Items) + len(req.ConfessionIDs); n == 0 || n > maxFeederScripts {
		httpx.WriteError(w, http.StatusBadRequest, fmt.Sprintf("send between 1 and %d scripts", maxFeederScripts))
		return
	}
	if req.Length == "" {
		req.Length = "medium"
	}
	if req.Length != "short" && req.Length != "medium" && req.Length != "long" {
		httpx.WriteError(w, http.StatusBadRequest, "length must be short, medium or long")
		return
	}
	if _, ok := h.authorizeVoice(w, r, voiceID, voicegov.Request{Action: voicegov.ActionGenerate, Purpose: voicegov.PurposeConfession}); !ok {
		return
	}
	prof, err := h.vplat.ActiveProfile(r.Context(), voiceID)
	if errors.Is(err, store.ErrNoActiveProfile) {
		httpx.WriteError(w, http.StatusConflict, "lock this minister's voice profile first, so every script is rendered with the same voice")
		return
	}
	if err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "failed to load voice profile")
		return
	}
	items := append([]feederScriptItem{}, req.Items...)
	for _, cid := range req.ConfessionIDs {
		it := feederScriptItem{ConfessionID: cid, Label: cid}
		if h.cont != nil {
			if c, err := h.cont.ConfessionByID(r.Context(), cid); err == nil && c != nil {
				it.Label = c.Title
				switch req.Length {
				case "short":
					it.Text = firstNonEmpty(c.ShortText, c.MediumText, c.LongText)
				case "long":
					it.Text = firstNonEmpty(c.LongText, c.MediumText, c.ShortText)
				default:
					it.Text = firstNonEmpty(c.MediumText, c.ShortText, c.LongText)
				}
			}
		}
		items = append(items, it)
	}
	userID, email := actorOf(r)
	runs := make([]store.FeederRun, 0, len(items))
	for i, it := range items {
		label := strings.TrimSpace(it.Label)
		if label == "" {
			label = fmt.Sprintf("Script %d", i+1)
		}
		run := &store.FeederRun{VoiceID: voiceID, Kind: voicefeeder.KindScript, SubjectID: it.ConfessionID, Label: label,
			ScriptText: it.Text, ProfileID: prof.ID, ProfileVersion: prof.Version, Stage: voicefeeder.StagePrepare,
			Status: voicefeeder.StatusQueued, CreatedBy: email, CreatedByID: userID}
		verr := voiceengine.ValidateScript(it.Text, false)
		if strings.TrimSpace(it.Text) == "" {
			verr = errors.New("no script text (unknown confession id, or the confession has no text at this length)")
		}
		if verr != nil {
			run.Status, run.Error = voicefeeder.StatusFailed, verr.Error()
		}
		if err := h.vplat.CreateFeederRun(r.Context(), run); err != nil {
			httpx.WriteError(w, http.StatusInternalServerError, "failed to record script run")
			return
		}
		if verr != nil {
			h.feedLog(r.Context(), run, "error", "Script refused before rendering: "+verr.Error())
		} else {
			h.feedLog(r.Context(), run, "info", fmt.Sprintf("Queued by %s for %s with voice profile v%d", email, label, prof.Version))
			h.enqueueFeederScript(r.Context(), run)
		}
		runs = append(runs, *run)
	}
	httpx.WriteJSON(w, http.StatusAccepted, map[string]any{"runs": runs, "profile": prof})
}

func (h *Handler) enqueueFeederScript(ctx context.Context, run *store.FeederRun) {
	jobID, err := h.queue.Enqueue(ctx, jobs.Job{Type: JobFeederScript, MaxAttempts: 3,
		IdempotencyKey: fmt.Sprintf("feeder:%s:%d", run.ID, run.Cycle),
		Payload:        map[string]any{"run_id": run.ID, "cycle": float64(run.Cycle)}})
	if err != nil && !errors.Is(err, jobs.ErrDuplicateJob) {
		h.feed(ctx, run, store.FeederRunUpdate{Status: ptr(voicefeeder.StatusFailed), Error: ptr("could not queue")}, "error",
			"Could not queue the script: "+err.Error())
		return
	}
	h.feed(ctx, run, store.FeederRunUpdate{JobID: ptr(jobID)}, "", "")
}

// runFeederScript prepares the script, checks the locked profile and queues
// the render. The render itself is the ordinary voice generation job, whose
// progress the render hooks below write back to this run.
func (h *Handler) runFeederScript(ctx context.Context, job *jobs.Job) error {
	id, _ := job.Payload["run_id"].(string)
	cycle, _ := job.Payload["cycle"].(float64)
	run, err := h.vplat.FeederRunByID(ctx, id)
	if err != nil {
		if errors.Is(err, store.ErrIntakeNotFound) {
			return jobs.Permanent(err)
		}
		return err
	}
	if !run.Status.Active() || run.Cycle != int(cycle) || run.GenerationID != "" {
		return nil // superseded by a retry, or already handed to the renderer
	}
	h.feed(ctx, run, store.FeederRunUpdate{Stage: ptr(voicefeeder.StagePrepare), Status: ptr(voicefeeder.StatusRunning)}, "", "")

	// Prepare.
	segs, perr := voiceengine.ParseMarkup(run.ScriptText)
	if perr == nil {
		perr = voiceengine.ValidateScript(run.ScriptText, false)
	}
	if perr != nil {
		h.feed(ctx, run, store.FeederRunUpdate{Status: ptr(voicefeeder.StatusFailed), Error: ptr(perr.Error())}, "error", "Script refused: "+perr.Error())
		return nil
	}
	prof, err := h.vplat.ProfileByID(ctx, run.ProfileID)
	if err != nil {
		return h.feederScriptTransient(ctx, run, job, fmt.Errorf("load voice profile: %w", err))
	}
	words := voicefeeder.WordCount(voiceengine.PlainText(segs))
	pauses := 0
	for _, s := range segs {
		if s.PauseMS > 0 {
			pauses++
		}
	}
	rateNote := fmt.Sprintf("the minister's measured %.0f wpm", prof.WordsPerMinute)
	if prof.WordsPerMinute <= 0 {
		rateNote = fmt.Sprintf("a default %d wpm until approved transcripts exist", voicefeeder.DefaultWordsPerMinute)
	}
	h.feed(ctx, run, store.FeederRunUpdate{Stage: ptr(voicefeeder.StageProfile)}, "info",
		fmt.Sprintf("Prepared: %d words, %d marked pauses; expected about %s at %s", words, pauses,
			fmtMS(voicefeeder.ExpectedDurationMS(words, prof.WordsPerMinute, prof.Speed)), rateNote))

	// Locked profile check, before anything is queued.
	active, err := h.vplat.ActiveProfile(ctx, run.VoiceID)
	if errors.Is(err, store.ErrNoActiveProfile) || (err == nil && active.ID != prof.ID) {
		now := "no profile is locked now"
		if active != nil {
			now = fmt.Sprintf("v%d is locked now", active.Version)
		}
		h.feederHold(ctx, run, fmt.Sprintf("voice profile changed after this script was queued (queued with v%d, %s); retry to render with the current profile", prof.Version, now))
		return nil
	}
	if err != nil {
		return h.feederScriptTransient(ctx, run, job, err)
	}
	vreq := voiceengine.Request{VoiceID: run.VoiceID, Markup: run.ScriptText, Language: prof.Language, Locale: prof.Locale,
		Style: prof.Style, Purpose: voicegov.PurposeConfession, Speed: prof.Speed, Pitch: prof.Pitch, CacheOwnerID: run.CreatedByID}
	plan, err := h.resolveVoicePlan(ctx, vreq)
	if err != nil {
		return h.feederPlanError(ctx, run, job, err)
	}
	refID := ""
	if plan.Reference != nil {
		refID = plan.Reference.ID
	}
	if plan.FellBack {
		h.feederHold(ctx, run, "the production model is unavailable and a fallback would render this script; the locked profile allows only its own model")
		return nil
	}
	if drift := prof.Drift(plan.Model.ID, plan.Model.EngineVersion, refID); drift != "" {
		h.feederHold(ctx, run, drift+"; re-lock the profile to accept the new voice, then retry")
		return nil
	}
	h.feedLog(ctx, run, "info", fmt.Sprintf("Profile v%d matches: model %s (%s %s), reference %s, style %s",
		prof.Version, plan.Model.ModelVersion, plan.Model.Engine, shortRev(plan.Model.EngineVersion), orDash(refID), prof.Style))

	// Queue the render through the ordinary, rights-checked path.
	gen, qplan, err := h.queueVoiceGeneration(ctx, voiceQueueInput{
		Req: generateVoiceRequest{VoiceID: run.VoiceID, Text: run.ScriptText, Language: prof.Language, Locale: prof.Locale,
			Style: prof.Style, Purpose: string(voicegov.PurposeConfession), Speed: prof.Speed, Pitch: prof.Pitch},
		Purpose: voicegov.PurposeConfession, UserID: run.CreatedByID, Actor: run.CreatedBy, Editorial: true,
		Priority: voiceengine.PriorityBatch,
	})
	if err != nil {
		if qplan == nil {
			return h.feederPlanError(ctx, run, job, err)
		}
		return h.feederScriptTransient(ctx, run, job, err)
	}
	u := store.FeederRunUpdate{Stage: ptr(voicefeeder.StageQueued), Status: ptr(voicefeeder.StatusQueued), GenerationID: ptr(gen.ID)}
	if gen.Status == string(voiceengine.GenCompleted) {
		h.feed(ctx, run, u, "info", "This exact script was already rendered with this exact profile; reusing that render. Identical inputs give identical audio, which is what keeps the voice consistent")
		h.feederScoreCached(ctx, run, gen, prof, words)
		return nil
	}
	h.feed(ctx, run, u, "info", fmt.Sprintf("Render queued on the %s queue (generation %s)", gen.Queue, gen.ID))
	return nil
}

func shortRev(s string) string {
	if len(s) > 24 {
		return s[:24] + "…"
	}
	return s
}

func (h *Handler) feederHold(ctx context.Context, run *store.FeederRun, why string) {
	h.feed(ctx, run, store.FeederRunUpdate{Status: ptr(voicefeeder.StatusHeld), Error: ptr(why)}, "warn", "Held: "+why)
}

func (h *Handler) feederScriptTransient(ctx context.Context, run *store.FeederRun, job *jobs.Job, err error) error {
	if job.Attempts < job.MaxAttempts {
		h.feed(ctx, run, store.FeederRunUpdate{Status: ptr(voicefeeder.StatusRetrying), Error: ptr(err.Error())}, "warn",
			fmt.Sprintf("Preparation %s failed: %v. Retrying in place", attemptText(job.Attempts, job.MaxAttempts), err))
		return err
	}
	h.feed(ctx, run, store.FeederRunUpdate{Status: ptr(voicefeeder.StatusFailed), Error: ptr(err.Error())}, "error",
		fmt.Sprintf("Preparation failed after %d attempts: %v", job.Attempts, err))
	return jobs.Permanent(err)
}

func (h *Handler) feederPlanError(ctx context.Context, run *store.FeederRun, job *jobs.Job, err error) error {
	var denied *voiceengine.ErrRightsDenied
	if errors.As(err, &denied) {
		h.feederHold(ctx, run, "rights do not permit this render: "+orDash(denied.Decision.Detail))
		return nil
	}
	if errors.Is(err, store.ErrVoiceNotFound) {
		h.feed(ctx, run, store.FeederRunUpdate{Status: ptr(voicefeeder.StatusFailed), Error: ptr("voice not found")}, "error", "Voice not found")
		return nil
	}
	if voiceengine.Classify(err).Retryable() {
		return h.feederScriptTransient(ctx, run, job, err)
	}
	h.feed(ctx, run, store.FeederRunUpdate{Status: ptr(voicefeeder.StatusFailed), Error: ptr(err.Error())}, "error", "Cannot render: "+err.Error())
	return nil
}

// ---------------------------------------------------------------- render hooks

func (h *Handler) feederRenderStarted(ctx context.Context, genID string, job *jobs.Job) {
	runs, err := h.vplat.FeederRunsForGeneration(ctx, genID)
	if err != nil {
		return
	}
	for i := range runs {
		msg := fmt.Sprintf("Render %s started", attemptText(job.Attempts, job.MaxAttempts))
		if job.Attempts > 1 {
			msg += " (retrying in place)"
		}
		h.feed(ctx, &runs[i], store.FeederRunUpdate{Stage: ptr(voicefeeder.StageSynthesize), Status: ptr(voicefeeder.StatusRunning),
			Attempt: ptr(job.Attempts), MaxAttempts: ptr(job.MaxAttempts), Error: ptr("")}, "info", msg)
	}
}

func (h *Handler) feederRenderFailed(ctx context.Context, genID string, job *jobs.Job, class voiceengine.ErrorClass, cause error) {
	runs, err := h.vplat.FeederRunsForGeneration(ctx, genID)
	if err != nil {
		return
	}
	var denied *voiceengine.ErrRightsDenied
	for i := range runs {
		run := &runs[i]
		switch {
		case errors.As(cause, &denied):
			h.feederHold(ctx, run, "rights changed during the render: "+orDash(denied.Decision.Detail))
		case class.Retryable() && job.Attempts < job.MaxAttempts:
			h.feed(ctx, run, store.FeederRunUpdate{Status: ptr(voicefeeder.StatusRetrying), Error: ptr(cause.Error())}, "warn",
				fmt.Sprintf("Render %s failed (%s): %v. Retrying in place with backoff", attemptText(job.Attempts, job.MaxAttempts), class, cause))
		default:
			h.feed(ctx, run, store.FeederRunUpdate{Status: ptr(voicefeeder.StatusFailed), Error: ptr(cause.Error())}, "error",
				fmt.Sprintf("Render failed on %s (%s): %v", attemptText(job.Attempts, job.MaxAttempts), class, cause))
		}
	}
}

func (h *Handler) feederRendered(ctx context.Context, g *store.Generation, plan *voiceengine.Plan, res *voiceengine.GenerateResult) {
	runs, err := h.vplat.FeederRunsForGeneration(ctx, g.ID)
	if err != nil || len(runs) == 0 {
		return
	}
	stats, _ := voicefeeder.AnalyzeWAV(res.Audio)
	refID := ""
	if plan.Reference != nil {
		refID = plan.Reference.ID
	}
	for i := range runs {
		run := &runs[i]
		prof, err := h.vplat.ProfileByID(ctx, run.ProfileID)
		if err != nil {
			continue
		}
		h.feed(ctx, run, store.FeederRunUpdate{Stage: ptr(voicefeeder.StageVerify)}, "info",
			fmt.Sprintf("Rendered %s with %s %s (model %s)", fmtMS(res.DurationMS), res.Engine, shortRev(res.EngineVersion), plan.Model.ModelVersion))
		h.feederScore(ctx, run, prof, voicefeeder.ScriptEvidence{Profile: prof, ModelID: plan.Model.ID, EngineVersion: res.EngineVersion,
			ReferenceID: refID, FellBack: plan.FellBack, ModelScore: plan.Model.ICFVoiceScore,
			Words: scriptWords(run.ScriptText), DurationMS: res.DurationMS, Audio: stats})
	}
}

// feederScoreCached scores a render that already existed. Identity comes
// from the stored generation; audio health from the stored master when the
// render store can return it.
func (h *Handler) feederScoreCached(ctx context.Context, run *store.FeederRun, g *store.Generation, prof *voicefeeder.Profile, words int) {
	var stats *voicefeeder.AudioStats
	if h.renderStore != nil && g.StorageKey != "" {
		if b, err := h.renderStore.Download(ctx, g.StorageKey); err == nil {
			stats, _ = voicefeeder.AnalyzeWAV(b)
		}
	}
	score := 0.0
	if models, err := h.vplat.Models(ctx, run.VoiceID); err == nil {
		for _, m := range models {
			if m.ID == g.ModelID {
				score = m.ICFVoiceScore
			}
		}
	}
	// The cached row stores the model and engine revision; its reference is
	// pinned by the content hash, which already matched this exact profile.
	h.feed(ctx, run, store.FeederRunUpdate{Stage: ptr(voicefeeder.StageVerify)}, "", "")
	h.feederScore(ctx, run, prof, voicefeeder.ScriptEvidence{Profile: prof, ModelID: g.ModelID, EngineVersion: g.EngineVersion,
		ReferenceID: prof.ReferenceID, FellBack: g.FellBack, ModelScore: score, Words: words, DurationMS: g.DurationMS, Audio: stats})
}

func scriptWords(text string) int {
	return voicefeeder.WordCount(voiceengine.PlainText(mustParse(text)))
}

func (h *Handler) feederScore(ctx context.Context, run *store.FeederRun, prof *voicefeeder.Profile, ev voicefeeder.ScriptEvidence) {
	conf := voicefeeder.ScriptConfidence(ev)
	h.feed(ctx, run, store.FeederRunUpdate{Stage: ptr(voicefeeder.StageScore)}, "", "")
	for _, s := range conf.Signals {
		level, val := "info", "not measured"
		if s.Score != nil {
			val = fmt.Sprintf("%.0f%%", 100**s.Score)
			if *s.Score < 0.5 {
				level = "warn"
			}
		}
		line := fmt.Sprintf("%s: %s", s.Label, val)
		if s.Note != "" {
			line += " — " + s.Note
		}
		h.feedLog(ctx, run, level, line)
	}
	summary := fmt.Sprintf("Confidence %.0f%% (%s), %.0f%% of signals measured", 100*conf.Score, conf.Level, 100*conf.Coverage)
	switch {
	case conf.Vetoed:
		h.feed(ctx, run, store.FeederRunUpdate{Status: ptr(voicefeeder.StatusHeld), Confidence: &conf,
			Error: ptr("rendered voice does not match the locked profile")}, "error",
			summary+". Held: the rendered voice does not match the locked profile, so it must not reach listeners")
	case conf.Level == voicefeeder.LevelHigh:
		h.feed(ctx, run, store.FeederRunUpdate{Stage: ptr(voicefeeder.StageReady), Status: ptr(voicefeeder.StatusSucceeded), Confidence: &conf},
			"info", summary+". Ready for producer QA")
	default:
		h.feed(ctx, run, store.FeederRunUpdate{Status: ptr(voicefeeder.StatusNeedsReview), Confidence: &conf}, "warn",
			summary+". Needs a closer listen before QA approval")
	}
}

// ---------------------------------------------------------------- profile

func (h *Handler) adminLockVoiceProfile(w http.ResponseWriter, r *http.Request) {
	voiceID := r.PathValue("id")
	var req struct {
		Style    string  `json:"style"`
		Speed    float64 `json:"speed"`
		Pitch    float64 `json:"pitch"`
		Language string  `json:"language"`
		Locale   string  `json:"locale"`
		Note     string  `json:"note"`
	}
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if req.Style == "" {
		req.Style = sessionDefaultStyle("CONFESSION")
	}
	if !voiceengine.ValidStyle(req.Style) {
		httpx.WriteError(w, http.StatusBadRequest, "unknown style")
		return
	}
	if req.Speed < 0 || req.Speed > 2 || req.Pitch < -12 || req.Pitch > 12 {
		httpx.WriteError(w, http.StatusBadRequest, "speed must be 0 to 2 (0 = the style's default) and pitch -12 to 12")
		return
	}
	if _, ok := h.authorizeVoice(w, r, voiceID, voicegov.Request{Action: voicegov.ActionGenerate, Purpose: voicegov.PurposeConfession}); !ok {
		return
	}
	v, err := h.vplat.MinisterVoiceByID(r.Context(), voiceID)
	if err != nil {
		httpx.WriteError(w, http.StatusNotFound, "voice not found")
		return
	}
	if req.Language == "" {
		req.Language = v.Language
	}
	if req.Locale == "" {
		req.Locale = v.Locale
	}
	cur, err := h.currentVoiceIdentity(r.Context(), voiceID, req.Style)
	if err != nil {
		httpx.WriteError(w, http.StatusConflict, err.Error())
		return
	}
	sp, err := h.vplat.ApprovedSpeech(r.Context(), voiceID)
	if err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "failed to measure speech rate")
		return
	}
	_, actor := actorOf(r)
	p := &voicefeeder.Profile{VoiceID: voiceID, ModelID: cur.Model.ID, ModelVersion: cur.Model.ModelVersion,
		Engine: string(cur.Model.Engine.Canonical()), EngineVersion: cur.Model.EngineVersion, ReferenceID: cur.ReferenceID,
		Style: req.Style, Language: req.Language, Locale: req.Locale, Speed: req.Speed, Pitch: req.Pitch,
		WordsPerMinute: voicefeeder.SpeechRate(sp.Words, sp.SpeechMS), Note: strings.TrimSpace(req.Note), LockedBy: actor}
	prev, _ := h.vplat.ActiveProfile(r.Context(), voiceID)
	if err := h.vplat.LockProfile(r.Context(), p); err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "failed to lock profile")
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, map[string]any{"profile": p, "previous": prev})
}

type voiceIdentity struct {
	Model       voiceengine.Model `json:"model"`
	ReferenceID string            `json:"referenceId,omitempty"`
}

// currentVoiceIdentity is what a render would use right now: the production
// model and, for reference-conditioned models, the reference the
// orchestrator would select for the style.
func (h *Handler) currentVoiceIdentity(ctx context.Context, voiceID, style string) (*voiceIdentity, error) {
	models, err := h.vplat.Models(ctx, voiceID)
	if err != nil {
		return nil, errors.New("failed to load models")
	}
	var prod *voiceengine.Model
	for i := range models {
		if models[i].Status == voiceengine.ModelProduction {
			prod = &models[i]
		}
	}
	if prod == nil {
		return nil, errors.New("promote a model to production before locking a voice profile")
	}
	if !prod.LicenseReviewed {
		return nil, errors.New("the production model's licence is not reviewed")
	}
	out := &voiceIdentity{Model: *prod}
	if prod.Mode != "fine_tuned" {
		refs, err := h.vplat.References(ctx, voiceID)
		if err != nil {
			return nil, errors.New("failed to load references")
		}
		ref, err := voiceengine.SelectReference(refs, voiceID, style)
		if err != nil {
			return nil, fmt.Errorf("no rights-cleared reference clip for style %s or neutral", style)
		}
		out.ReferenceID = ref.ID
	}
	return out, nil
}

func (h *Handler) adminGetVoiceProfile(w http.ResponseWriter, r *http.Request) {
	voiceID := r.PathValue("id")
	history, err := h.vplat.Profiles(r.Context(), voiceID)
	if err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "failed to load profiles")
		return
	}
	out := map[string]any{"profile": nil, "history": history}
	prof, err := h.vplat.ActiveProfile(r.Context(), voiceID)
	if err == nil {
		out["profile"] = prof
		out["drift"] = h.profileDrift(r.Context(), prof)
	}
	httpx.WriteJSON(w, http.StatusOK, out)
}

// profileDrift reports what a render right now would use instead of the
// locked profile, or "" when nothing has moved.
func (h *Handler) profileDrift(ctx context.Context, prof *voicefeeder.Profile) string {
	cur, err := h.currentVoiceIdentity(ctx, prof.VoiceID, prof.Style)
	if err != nil {
		return err.Error()
	}
	return prof.Drift(cur.Model.ID, cur.Model.EngineVersion, cur.ReferenceID)
}

// ---------------------------------------------------------------- reads

func (h *Handler) adminFeederOverview(w http.ResponseWriter, r *http.Request) {
	voices, err := h.vplat.ListMinisterVoices(r.Context(), false)
	if err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "failed to list voices")
		return
	}
	sums, err := h.vplat.FeederSummaries(r.Context())
	if err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "failed to summarise feeder runs")
		return
	}
	type row struct {
		ID           string                    `json:"id"`
		Name         string                    `json:"name"`
		DisplayName  string                    `json:"displayName"`
		Language     string                    `json:"language"`
		RightsStatus voicegov.Status           `json:"rightsStatus"`
		Profile      *voicefeeder.Profile      `json:"profile"`
		Drift        string                    `json:"drift,omitempty"`
		Summary      *store.FeederVoiceSummary `json:"summary"`
	}
	now := time.Now().UTC()
	out := make([]row, 0, len(voices))
	for _, v := range voices {
		rw := row{ID: v.ID, Name: v.Name, DisplayName: v.DisplayName, Language: v.Language, RightsStatus: voicegov.StatusPending,
			Summary: sums[v.ID]}
		if rw.Summary == nil {
			rw.Summary = &store.FeederVoiceSummary{IntakeByStatus: map[string]int{}, ScriptByStatus: map[string]int{}}
		}
		if g, err := h.vplat.Grant(r.Context(), v.ID); err == nil && g != nil {
			rw.RightsStatus = voicegov.EffectiveStatus(g, now)
		}
		if p, err := h.vplat.ActiveProfile(r.Context(), v.ID); err == nil {
			rw.Profile, rw.Drift = p, h.profileDrift(r.Context(), p)
		}
		out = append(out, rw)
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{
		"voices":           out,
		"stages":           map[string]any{"intake": voicefeeder.IntakeStages, "script": voicefeeder.ScriptStages},
		"thresholds":       map[string]float64{"high": voicefeeder.HighConfidence, "medium": voicefeeder.MediumConfidence},
		"workerConfigured": h.vworker != nil, "engineConfigured": h.vorch != nil,
	})
}

func (h *Handler) adminListFeederRuns(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	limit, _ := strconv.Atoi(q.Get("limit"))
	runs, err := h.vplat.FeederRuns(r.Context(), store.FeederRunFilter{VoiceID: r.PathValue("id"), Kind: voicefeeder.Kind(q.Get("kind")),
		Status: voicefeeder.Status(q.Get("status")), Limit: limit})
	if err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "failed to list runs")
		return
	}
	for i := range runs {
		runs[i].ScriptText = "" // the list stays light; the run view has the text
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"runs": runs})
}

func (h *Handler) adminGetFeederRun(w http.ResponseWriter, r *http.Request) {
	run, err := h.vplat.FeederRunByID(r.Context(), r.PathValue("id"))
	if err != nil {
		httpx.WriteError(w, http.StatusNotFound, "run not found")
		return
	}
	after, _ := strconv.ParseInt(r.URL.Query().Get("after"), 10, 64)
	events, err := h.vplat.FeederEvents(r.Context(), run.ID, after, 0)
	if err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "failed to load run log")
		return
	}
	out := map[string]any{"run": run, "events": events, "stages": voicefeeder.Stages(run.Kind)}
	if run.Kind == voicefeeder.KindIntake && run.SubjectID != "" {
		if st, err := h.vplat.RecordingReviewStats(r.Context(), run.SubjectID); err == nil {
			out["review"] = st
		}
	}
	httpx.WriteJSON(w, http.StatusOK, out)
}

// adminRetryFeederRun retries a finished, held or failed run in place.
func (h *Handler) adminRetryFeederRun(w http.ResponseWriter, r *http.Request) {
	run, err := h.vplat.FeederRunByID(r.Context(), r.PathValue("id"))
	if err != nil {
		httpx.WriteError(w, http.StatusNotFound, "run not found")
		return
	}
	if run.Status.Active() {
		httpx.WriteError(w, http.StatusConflict, "this run is still in progress; it retries transient failures on its own")
		return
	}
	_, actor := actorOf(r)
	if run.Kind == voicefeeder.KindIntake {
		if !h.requireWorker(w) {
			return
		}
		rec, err := h.vplat.RecordingByID(r.Context(), run.SubjectID)
		if err != nil {
			httpx.WriteError(w, http.StatusNotFound, "recording not found")
			return
		}
		if !rec.ProcessingPermission {
			httpx.WriteError(w, http.StatusForbidden, "this recording's licence does not permit processing")
			return
		}
		if _, ok := h.authorizeVoice(w, r, rec.VoiceID, voicegov.Request{Action: voicegov.ActionIngestRecording}); !ok {
			return
		}
		h.feedLog(r.Context(), run, "info", "Retry requested by "+actor)
		h.enqueueIngest(r.Context(), rec)
	} else {
		if h.vorch == nil || h.queue == nil {
			httpx.WriteError(w, http.StatusServiceUnavailable, "voice engine is not configured on this server")
			return
		}
		if _, ok := h.authorizeVoice(w, r, run.VoiceID, voicegov.Request{Action: voicegov.ActionGenerate, Purpose: voicegov.PurposeConfession}); !ok {
			return
		}
		prof, err := h.vplat.ActiveProfile(r.Context(), run.VoiceID)
		if err != nil {
			httpx.WriteError(w, http.StatusConflict, "lock this minister's voice profile before retrying")
			return
		}
		run.Cycle++
		h.feed(r.Context(), run, store.FeederRunUpdate{Stage: ptr(voicefeeder.StagePrepare), Status: ptr(voicefeeder.StatusQueued),
			Cycle: ptr(run.Cycle), Attempt: ptr(0), ClearScore: true, GenerationID: ptr(""), Error: ptr(""),
			ProfileID: ptr(prof.ID), ProfileVer: ptr(prof.Version)}, "info",
			fmt.Sprintf("Retry requested by %s: retrying in place (cycle %d) with voice profile v%d", actor, run.Cycle, prof.Version))
		run.ProfileID, run.ProfileVersion, run.GenerationID = prof.ID, prof.Version, ""
		h.enqueueFeederScript(r.Context(), run)
	}
	fresh, _ := h.vplat.FeederRunByID(r.Context(), run.ID)
	httpx.WriteJSON(w, http.StatusAccepted, map[string]any{"run": fresh})
}

func (h *Handler) adminFeederCoverage(w http.ResponseWriter, r *http.Request) {
	cells, err := h.vplat.ScriptCoverage(r.Context(), 0)
	if err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "failed to load coverage")
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"cells": cells})
}

func (h *Handler) registerVoiceFeederRoutes(mux *http.ServeMux) {
	for _, pfx := range []string{"", "/v1"} {
		h.route(mux, "GET "+pfx+"/admin/feeder/overview", lvlVoiceRead, "admin-voice", "Feeder engine: every minister with profile, drift, intake and script progress", nil, h.adminFeederOverview)
		h.route(mux, "GET "+pfx+"/admin/feeder/coverage", lvlVoiceRead, "admin-voice", "Latest script run per confession and minister", nil, h.adminFeederCoverage)
		h.route(mux, "GET "+pfx+"/admin/feeder/runs/{id}", lvlVoiceRead, "admin-voice", "One feeder run with its stage plan and log (after= for new lines)", nil, h.adminGetFeederRun)
		h.route(mux, "POST "+pfx+"/admin/feeder/runs/{id}/retry", lvlVoiceAudio, "admin-voice", "Retry a held, failed or finished feeder run in place", nil, h.adminRetryFeederRun)
		h.route(mux, "GET "+pfx+"/admin/voices/{id}/feeder/runs", lvlVoiceRead, "admin-voice", "A minister's feeder runs (kind=intake|script, status=)", nil, h.adminListFeederRuns)
		h.route(mux, "POST "+pfx+"/admin/voices/{id}/feeder/scripts", lvlVoiceAudio, "admin-voice", "Queue confession scripts for rendering with the locked voice profile", nil, h.adminQueueFeederScripts)
		h.route(mux, "GET "+pfx+"/admin/voices/{id}/profile", lvlVoiceRead, "admin-voice", "Locked voice profile, history and live drift", nil, h.adminGetVoiceProfile)
		h.route(mux, "POST "+pfx+"/admin/voices/{id}/profile", lvlVoiceRights, "admin-voice", "Lock the voice profile every confession script renders with", nil, h.adminLockVoiceProfile)
	}
}

// ---------------------------------------------------------------- formatting

func fmtMS(ms int) string {
	s := ms / 1000
	switch {
	case ms < 60000:
		return fmt.Sprintf("%.1fs", float64(ms)/1000)
	case s < 3600:
		return fmt.Sprintf("%dm%02ds", s/60, s%60)
	default:
		return fmt.Sprintf("%dh%02dm", s/3600, (s%3600)/60)
	}
}

func orDash(s string) string {
	if s == "" {
		return "—"
	}
	return s
}

func meanOf(v []float64) (float64, bool) {
	if len(v) == 0 {
		return 0, false
	}
	var s float64
	for _, x := range v {
		s += x
	}
	return s / float64(len(v)), true
}

func sortedStrings(v []string) []string {
	out := append([]string{}, v...)
	for i := 1; i < len(out); i++ {
		for j := i; j > 0 && out[j] < out[j-1]; j-- {
			out[j], out[j-1] = out[j-1], out[j]
		}
	}
	return out
}
