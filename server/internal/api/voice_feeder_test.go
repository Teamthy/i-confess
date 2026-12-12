package api

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Teamthy/i-confess/internal/voiceengine"
)

// feederClock lets a test step past queue backoff instead of sleeping.
type feederClock struct {
	mu  sync.Mutex
	off time.Duration
}

func (c *feederClock) now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return time.Now().UTC().Add(c.off)
}

func (c *feederClock) advance(d time.Duration) {
	c.mu.Lock()
	c.off += d
	c.mu.Unlock()
}

// drainAll runs queued work, stepping past backoff, until nothing is left.
// Handler errors are expected (that is what a retry is) and are returned so a
// test can assert on them.
func (h *voicePlatformHarness) drainAll(t *testing.T, clk *feederClock) []error {
	t.Helper()
	var errs []error
	for i := 0; i < 40; i++ {
		if err := h.queue.ProcessNext(context.Background()); err != nil {
			errs = append(errs, err)
		}
		clk.advance(time.Hour)
	}
	return errs
}

func feederRuns(t *testing.T, h *voicePlatformHarness, voiceID, kind string) []map[string]any {
	t.Helper()
	out := h.must(t, 200, "GET", "/v1/admin/voices/"+voiceID+"/feeder/runs?kind="+kind, nil, h.admin)
	raw := out["runs"].([]any)
	runs := make([]map[string]any, 0, len(raw))
	for _, r := range raw {
		runs = append(runs, r.(map[string]any))
	}
	return runs
}

func feederRun(t *testing.T, h *voicePlatformHarness, id string) (map[string]any, []string) {
	t.Helper()
	out := h.must(t, 200, "GET", "/v1/admin/feeder/runs/"+id, nil, h.admin)
	evs := out["events"].([]any)
	lines := make([]string, 0, len(evs))
	for _, e := range evs {
		lines = append(lines, e.(map[string]any)["message"].(string))
	}
	return out["run"].(map[string]any), lines
}

func hasLine(lines []string, sub string) bool {
	for _, l := range lines {
		if strings.Contains(l, sub) {
			return true
		}
	}
	return false
}

// progressWorker serves live digestion progress and holds the ingest open
// until the API has polled it, as a long sermon on a real worker would.
type progressWorker struct {
	next   http.Handler
	polls  atomic.Int32
	busy   atomic.Int32 // fail the first N ingest calls as busy
	ingest atomic.Int32
}

func (p *progressWorker) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	switch {
	case strings.HasPrefix(r.URL.Path, "/v1/ingest/") && strings.HasSuffix(r.URL.Path, "/progress"):
		n := p.polls.Add(1)
		stage := "transcribe"
		if n == 1 {
			stage = "segment"
		}
		json.NewEncoder(w).Encode(voiceengine.IngestProgress{Stage: stage, Fraction: 0.5, Done: 6, Total: 12,
			Message: "whisper on 12 utterances", State: "running"})
	case r.URL.Path == "/v1/ingest":
		if p.ingest.Add(1) <= p.busy.Load() {
			w.WriteHeader(http.StatusServiceUnavailable)
			w.Write([]byte(`{"error":{"class":"transient","message":"intake worker busy"}}`))
			return
		}
		deadline := time.Now().Add(5 * time.Second)
		for p.polls.Load() < 3 && time.Now().Before(deadline) {
			time.Sleep(5 * time.Millisecond)
		}
		p.next.ServeHTTP(w, r)
	default:
		p.next.ServeHTTP(w, r)
	}
}

func TestFeederIntakeShowsLiveDigestionRetriesInPlaceAndTracksReview(t *testing.T) {
	h, fw := newIntakeHarness(t)
	clk := &feederClock{}
	h.queue.WithClock(clk.now)
	pw := &progressWorker{next: fw}
	pw.busy.Store(1)
	h.ws.Config.Handler = pw
	h.h.feederPoll = 5 * time.Millisecond
	id := h.onboard(t, "can_train", "can_fine_tune")

	rec := h.upload(t, id, map[string]string{"sourceType": "authorized_archive", "title": "Sunday sermon", "rightsDocumentId": h.docID,
		"processingPermission": "true", "trainingAllowed": "true", "sourceAttestation": "true"})
	if rec.Code != http.StatusCreated {
		t.Fatalf("upload %d %s", rec.Code, rec.Body.String())
	}
	runs := feederRuns(t, h, id, "intake")
	if len(runs) != 1 || runs[0]["status"] != "queued" || runs[0]["stage"] != "queued" {
		t.Fatalf("after upload: %v", runs)
	}
	runID := runs[0]["id"].(string)

	// Attempt 1: the worker is busy. The same run shows the retry.
	if err := h.queue.ProcessNext(context.Background()); err == nil {
		t.Fatal("busy worker should fail the first attempt")
	}
	run, lines := feederRun(t, h, runID)
	if run["status"] != "retrying" || run["attempt"].(float64) != 1 || !hasLine(lines, "Retrying in place") {
		t.Fatalf("after busy attempt: %v\n%v", run, lines)
	}

	// Attempt 2 digests, with live progress read while it runs.
	clk.advance(time.Hour)
	if err := h.queue.ProcessNext(context.Background()); err != nil {
		t.Fatalf("attempt 2: %v", err)
	}
	run, lines = feederRun(t, h, runID)
	if run["status"] != "needs_review" || run["stage"] != "review" || run["attempt"].(float64) != 2 {
		t.Fatalf("after digestion: %v\n%v", run, strings.Join(lines, "\n"))
	}
	for _, want := range []string{"Received \"Sunday sermon\"", "Attempt 2 of 3: digestion started", "Transcribing utterances: whisper on 12 utterances",
		"Found 13 speech segments", "Speech recognition did not run", "Synced 13 segments", "12 kept for review", "too_short ×1",
		"Digestion confidence"} {
		if !hasLine(lines, want) {
			t.Fatalf("log lacks %q:\n%s", want, strings.Join(lines, "\n"))
		}
	}
	if run["confidence"] == nil || run["confidenceDetail"] == nil {
		t.Fatalf("no confidence: %v", run)
	}
	if p := run["progress"].(float64); p < 80 || p >= 100 {
		t.Fatalf("progress at review start = %v", p)
	}

	// Review moves the run; finishing review completes it.
	segs := h.must(t, 200, "GET", "/v1/admin/voices/"+id+"/segments?status=pending", nil, h.admin)["segments"].([]any)
	for i, s := range segs {
		sid := s.(map[string]any)["id"].(string)
		body := map[string]any{"approve": true, "verifiedTranscript": "Be still and know that I am God.", "style": "reflection"}
		if i == 0 {
			body = map[string]any{"approve": false, "reason": "cough"}
		}
		h.must(t, 200, "POST", "/v1/admin/segments/"+sid+"/review", body, h.admin)
		if i == 5 {
			mid, _ := feederRun(t, h, runID)
			if mid["status"] != "needs_review" || mid["progress"].(float64) <= run["progress"].(float64) {
				t.Fatalf("review progress did not move: %v", mid)
			}
		}
	}
	run, lines = feederRun(t, h, runID)
	if run["status"] != "succeeded" || run["stage"] != "ready" || run["progress"].(float64) != 100 ||
		!hasLine(lines, "Review complete: 11 approved") {
		t.Fatalf("after review: %v\n%s", run, strings.Join(lines, "\n"))
	}

	// A manual retry re-digests on the same run, next cycle.
	h.must(t, 202, "POST", "/v1/admin/feeder/runs/"+runID+"/retry", nil, h.admin)
	h.must(t, 409, "POST", "/v1/admin/feeder/runs/"+runID+"/retry", nil, h.admin)
	h.drainAll(t, clk)
	run, lines = feederRun(t, h, runID)
	if run["cycle"].(float64) != 2 || !hasLine(lines, "retrying in place (cycle 2)") {
		t.Fatalf("manual retry: %v\n%s", run, strings.Join(lines, "\n"))
	}
	if n := len(feederRuns(t, h, id, "intake")); n != 1 {
		t.Fatalf("retry created a new run: %d runs", n)
	}
}

func TestFeederIntakeWithoutProcessingLicenceIsHeld(t *testing.T) {
	h, _ := newIntakeHarness(t)
	id := h.onboard(t)
	rec := h.upload(t, id, map[string]string{"sourceType": "upload", "title": "Archive only", "rightsDocumentId": h.docID,
		"processingPermission": "false", "sourceAttestation": "true"})
	if rec.Code != http.StatusCreated {
		t.Fatalf("upload %d", rec.Code)
	}
	runs := feederRuns(t, h, id, "intake")
	if len(runs) != 1 || runs[0]["status"] != "held" {
		t.Fatalf("%v", runs)
	}
}

func TestFeederScriptsRenderWithTheLockedVoiceAndHoldOnDrift(t *testing.T) {
	h := newVoicePlatformHarness(t)
	clk := &feederClock{}
	h.queue.WithClock(clk.now)
	id := h.onboard(t)
	scripts := map[string]any{"items": []map[string]any{
		{"label": "Peace over anxiety", "confessionId": "conf-peace", "text": "I am not anxious. The peace of God guards my heart and mind."},
		{"label": "Healing", "confessionId": "conf-heal", "text": "By His stripes I am healed. I walk in divine health today."},
		{"label": "Peace again", "confessionId": "conf-peace-2", "text": "I am not anxious. The peace of God guards my heart and mind."},
	}}

	// No profile, no renders: the voice must be pinned first.
	h.must(t, 409, "POST", "/v1/admin/voices/"+id+"/feeder/scripts", scripts, h.admin)
	prof := h.must(t, 201, "POST", "/v1/admin/voices/"+id+"/profile", map[string]any{"style": "reflection"}, h.admin)["profile"].(map[string]any)
	if prof["version"].(float64) != 1 || prof["modelId"] == "" || prof["referenceId"] == "" || prof["hash"] == "" {
		t.Fatalf("profile %v", prof)
	}
	pv := h.must(t, 200, "GET", "/v1/admin/voices/"+id+"/profile", nil, h.admin)
	if pv["drift"] != "" {
		t.Fatalf("fresh profile reports drift: %v", pv["drift"])
	}

	// Transient render failure: retried in place by the queue.
	h.worker.busyThrough.Store(1)
	out := h.must(t, 202, "POST", "/v1/admin/voices/"+id+"/feeder/scripts", scripts, h.admin)
	if len(out["runs"].([]any)) != 3 {
		t.Fatalf("runs %v", out)
	}
	h.drainAll(t, clk)

	runs := feederRuns(t, h, id, "script")
	if len(runs) != 3 {
		t.Fatalf("runs %v", runs)
	}
	gens := map[string]int{}
	for _, r := range runs {
		run, lines := feederRun(t, h, r["id"].(string))
		if run["status"] != "succeeded" && run["status"] != "needs_review" {
			t.Fatalf("%s: %v\n%s", run["label"], run, strings.Join(lines, "\n"))
		}
		if run["profileVersion"].(float64) != 1 || run["confidence"] == nil {
			t.Fatalf("%s: %v", run["label"], run)
		}
		for _, want := range []string{"Prepared:", "Profile v1 matches", "Locked voice identity: 100%",
			"Speaker similarity of this render: not measured", "Confidence "} {
			if !hasLine(lines, want) {
				t.Fatalf("%s log lacks %q:\n%s", run["label"], want, strings.Join(lines, "\n"))
			}
		}
		// The silent test render is analysed, not assumed healthy.
		for _, s := range run["confidenceDetail"].(map[string]any)["signals"].([]any) {
			sig := s.(map[string]any)
			if sig["name"] == "audio_health" && (sig["score"] == nil || sig["score"].(float64) >= 0.5) {
				t.Fatalf("audio health of a silent render: %v", sig)
			}
		}
		gens[run["generationId"].(string)]++
	}
	// The repeated script shares one render: the same words in the same
	// locked voice are the same audio.
	if len(gens) != 2 {
		t.Fatalf("expected 2 renders for 3 scripts (one repeated): %v", gens)
	}
	retried := false
	for _, r := range runs {
		_, lines := feederRun(t, h, r["id"].(string))
		if hasLine(lines, "Retrying in place with backoff") && hasLine(lines, "Render attempt 2 of 4 started (retrying in place)") {
			retried = true
		}
	}
	if !retried {
		t.Fatal("no run shows the transient render failure being retried in place")
	}

	// Coverage: confessions by minister.
	cells := h.must(t, 200, "GET", "/v1/admin/feeder/coverage", nil, h.admin)["cells"].([]any)
	if len(cells) != 3 {
		t.Fatalf("coverage %v", cells)
	}

	// Drift: promoting another model changes the voice. New renders hold.
	m := h.must(t, 201, "POST", "/v1/admin/voices/"+id+"/models", map[string]any{
		"engine": "cosyvoice", "engineVersion": testVoiceRevision, "modelVersion": "zs-2", "mode": "zero_shot",
		"licenseReviewed": true, "checkpointKey": "private/ckpt/zs-2"}, h.admin)["model"].(map[string]any)
	metrics := map[string]float64{}
	for _, d := range []string{"speaker_similarity", "naturalness", "pronunciation", "accent_preservation", "prosody",
		"emotional_consistency", "style_consistency", "long_form_stability", "intelligibility", "text_accuracy", "artifact_score"} {
		metrics[d] = 0.9
	}
	h.must(t, 200, "POST", "/v1/admin/voices/"+id+"/evaluate", map[string]any{"modelId": m["id"], "goldenSet": "golden-v1",
		"metrics": metrics, "humanApproved": true, "blindEvalCompleted": true}, h.admin)
	h.must(t, 200, "POST", "/v1/admin/voices/"+id+"/models/"+m["id"].(string)+"/promote", nil, h.admin)
	if d, _ := h.must(t, 200, "GET", "/v1/admin/voices/"+id+"/profile", nil, h.admin)["drift"].(string); !strings.Contains(d, "drifted") {
		t.Fatalf("drift not reported: %q", d)
	}
	one := map[string]any{"items": []map[string]any{{"label": "Joy", "confessionId": "conf-joy", "text": "The joy of the Lord is my strength."}}}
	held := h.must(t, 202, "POST", "/v1/admin/voices/"+id+"/feeder/scripts", one, h.admin)["runs"].([]any)[0].(map[string]any)
	h.drainAll(t, clk)
	run, lines := feederRun(t, h, held["id"].(string))
	if run["status"] != "held" || run["generationId"] != nil && run["generationId"] != "" || !hasLine(lines, "voice drifted from locked profile v1") {
		t.Fatalf("drifted render not held: %v\n%s", run, strings.Join(lines, "\n"))
	}

	// Re-locking accepts the new voice deliberately; the retry renders on
	// the same run with profile v2.
	p2 := h.must(t, 201, "POST", "/v1/admin/voices/"+id+"/profile", map[string]any{"style": "reflection"}, h.admin)
	if p2["profile"].(map[string]any)["version"].(float64) != 2 || p2["previous"].(map[string]any)["version"].(float64) != 1 {
		t.Fatalf("re-lock %v", p2)
	}
	h.must(t, 202, "POST", "/v1/admin/feeder/runs/"+held["id"].(string)+"/retry", nil, h.admin)
	h.drainAll(t, clk)
	run, lines = feederRun(t, h, held["id"].(string))
	if (run["status"] != "succeeded" && run["status"] != "needs_review") || run["profileVersion"].(float64) != 2 ||
		run["cycle"].(float64) != 2 || !hasLine(lines, "Profile v2 matches") {
		t.Fatalf("retry after re-lock: %v\n%s", run, strings.Join(lines, "\n"))
	}

	// Overview carries every minister with profile and counts.
	ov := h.must(t, 200, "GET", "/v1/admin/feeder/overview", nil, h.admin)
	voices := ov["voices"].([]any)
	found := false
	for _, v := range voices {
		vm := v.(map[string]any)
		if vm["id"] == id {
			found = true
			if vm["profile"].(map[string]any)["version"].(float64) != 2 || vm["drift"] != nil && vm["drift"] != "" {
				t.Fatalf("overview row %v", vm)
			}
			if vm["summary"].(map[string]any)["scriptByStatus"] == nil {
				t.Fatalf("overview summary %v", vm)
			}
		}
	}
	if !found || ov["stages"] == nil {
		t.Fatalf("overview %v", ov)
	}
}

func TestFeederScriptRefusesUnsafeOrEmptyScripts(t *testing.T) {
	h := newVoicePlatformHarness(t)
	id := h.onboard(t)
	h.must(t, 201, "POST", "/v1/admin/voices/"+id+"/profile", map[string]any{"style": "reflection"}, h.admin)
	out := h.must(t, 202, "POST", "/v1/admin/voices/"+id+"/feeder/scripts", map[string]any{
		"confessionIds": []string{"does-not-exist"}}, h.admin)
	r := out["runs"].([]any)[0].(map[string]any)
	if r["status"] != "failed" || !strings.Contains(r["error"].(string), "no script text") {
		t.Fatalf("%v", r)
	}
	h.must(t, 400, "POST", "/v1/admin/voices/"+id+"/feeder/scripts", map[string]any{"items": []any{}}, h.admin)
	h.must(t, 400, "POST", "/v1/admin/voices/"+id+"/profile", map[string]any{"style": "shouting"}, h.admin)
}
