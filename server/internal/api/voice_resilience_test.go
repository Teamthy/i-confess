package api

import (
	"context"
	"testing"
	"time"

	"github.com/Teamthy/i-confess/internal/jobs"
	"github.com/Teamthy/i-confess/internal/voiceengine"
)

// With the production wrapper in place, a worker that is only busy (another
// replica holds its slot) is waited for inside the same job attempt: the
// render completes on attempt 1 and no queue retry is spent on it.
func TestBusyWorkerDoesNotSpendQueueAttempts(t *testing.T) {
	h := newVoicePlatformHarness(t)
	reg := voiceengine.NewRegistry(false)
	if err := reg.Register(voiceengine.EngineCosyVoice, voiceengine.NewResilientProvider(voiceengine.EngineCosyVoice,
		voiceengine.NewCosyVoiceProvider(h.ws.URL, "tok"), voiceengine.ResilienceConfig{BusyWait: 10 * time.Second})); err != nil {
		t.Fatal(err)
	}
	h.h.SetVoiceOrchestrator(&voiceengine.Orchestrator{Registry: reg})
	h.worker.busyThrough.Store(2)
	genID, _ := h.submitRender(t, h.onboard(t))
	if err := h.queue.ProcessNext(context.Background()); err != nil {
		t.Fatalf("busy worker failed the job: %v", err)
	}
	if g := h.generation(t, genID); g.Status != "COMPLETED" || h.queue.List()[0].Attempts != 1 {
		t.Fatalf("generation %s after %d attempt(s)", g.Status, h.queue.List()[0].Attempts)
	}
	st := reg.Status()
	if len(st) != 1 || st[0].BusyRetries != 2 || st[0].Breaker != voiceengine.BreakerClosed {
		t.Fatalf("engine status = %+v", st)
	}
	// The pool's state is visible to operators.
	out := h.must(t, 200, "GET", "/v1/admin/voice-metrics", nil, h.admin)
	if engines, _ := out["engines"].([]any); len(engines) != 1 {
		t.Fatalf("metrics engines = %v", out["engines"])
	}
}

// A render that overruns the job deadline is ended and left retryable,
// instead of running on until the stale-claim sweep hands it to a second
// worker and it is rendered twice.
func TestVoiceJobDeadlineLeavesRenderRetryable(t *testing.T) {
	h := newVoicePlatformHarness(t)
	release := make(chan struct{})
	t.Cleanup(func() { close(release) })
	h.worker.beforeAudio = func() { <-release }
	h.h.SetVoiceJobTimeout(150 * time.Millisecond)
	genID, _ := h.submitRender(t, h.onboard(t))
	start := time.Now()
	err := h.queue.ProcessNext(context.Background())
	if err == nil || jobs.IsPermanent(err) {
		t.Fatalf("overrun render: %v", err)
	}
	if d := time.Since(start); d > 5*time.Second {
		t.Fatalf("deadline not enforced: took %s", d)
	}
	if g := h.generation(t, genID); g.Status != "QUEUED" || g.StorageKey != "" {
		t.Fatalf("generation after overrun: %s key=%q", g.Status, g.StorageKey)
	}
}
