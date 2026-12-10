package voiceengine

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// scripted is a VoiceProvider whose Generate answers from a queue of errors
// (nil = success) and can block until released, to hold a slot.
type scripted struct {
	mu       sync.Mutex
	answers  []error
	calls    int32
	inFlight int32
	maxSeen  int32
	block    chan struct{}
	capsErr  error
}

func (s *scripted) next() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.answers) == 0 {
		return nil
	}
	e := s.answers[0]
	s.answers = s.answers[1:]
	return e
}

func (s *scripted) Generate(ctx context.Context, _ GenerateRequest) (*GenerateResult, error) {
	atomic.AddInt32(&s.calls, 1)
	n := atomic.AddInt32(&s.inFlight, 1)
	defer atomic.AddInt32(&s.inFlight, -1)
	for {
		m := atomic.LoadInt32(&s.maxSeen)
		if n <= m || atomic.CompareAndSwapInt32(&s.maxSeen, m, n) {
			break
		}
	}
	if s.block != nil {
		select {
		case <-s.block:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	if err := s.next(); err != nil {
		return nil, err
	}
	return &GenerateResult{Audio: []byte("RIFF"), Engine: EngineCosyVoice, EngineVersion: "rev"}, nil
}
func (s *scripted) Clone(context.Context, CloneRequest) (*CloneResult, error) { return nil, nil }
func (s *scripted) Health(context.Context) error                              { return nil }
func (s *scripted) Capabilities(ctx context.Context) (ProviderCapabilities, error) {
	if s.capsErr != nil {
		return ProviderCapabilities{}, s.capsErr
	}
	<-ctx.Done() // a hung worker: only the control timeout ends this
	return ProviderCapabilities{}, &Error{Class: ClassTransient, Msg: ctx.Err().Error()}
}

func busyErr() error  { return &Error{Class: ClassTransient, Busy: true, Msg: "synthesis worker busy"} }
func faultErr() error { return &Error{Class: ClassTransient, Msg: "connection refused"} }

type clock struct {
	mu sync.Mutex
	t  time.Time
}

func (c *clock) now() time.Time { c.mu.Lock(); defer c.mu.Unlock(); return c.t }
func (c *clock) advance(d time.Duration) {
	c.mu.Lock()
	c.t = c.t.Add(d)
	c.mu.Unlock()
}

func testCfg(c *clock) ResilienceConfig {
	return ResilienceConfig{MaxConcurrent: 1, BusyWait: time.Minute, ControlTimeout: 50 * time.Millisecond,
		BreakerThreshold: 3, BreakerCooldown: 30 * time.Second, now: c.now,
		sleep: func(ctx context.Context, d time.Duration) error { c.advance(d); return ctx.Err() }}
}

// A busy worker is waited for and retried, never surfaced as a failure while
// the wait budget lasts, and never counted against the breaker.
func TestBusyWorkerIsRetriedNotFailed(t *testing.T) {
	c := &clock{t: time.Unix(0, 0)}
	inner := &scripted{answers: []error{busyErr(), busyErr(), busyErr(), busyErr(), nil}}
	p := NewResilientProvider(EngineCosyVoice, inner, testCfg(c))
	if _, err := p.Generate(context.Background(), GenerateRequest{}); err != nil {
		t.Fatalf("busy worker surfaced as failure: %v", err)
	}
	st := p.Status()
	if st.BusyRetries != 4 || st.Breaker != BreakerClosed || st.ConsecutiveFailures != 0 {
		t.Fatalf("status = %+v", st)
	}
}

// Once the wait budget is spent the caller gets a transient, busy error the
// queue retries later - not a permanent failure.
func TestBusyBeyondBudgetIsTransient(t *testing.T) {
	c := &clock{t: time.Unix(0, 0)}
	answers := make([]error, 200)
	for i := range answers {
		answers[i] = busyErr()
	}
	cfg := testCfg(c)
	cfg.BusyWait = 10 * time.Second
	p := NewResilientProvider(EngineCosyVoice, &scripted{answers: answers}, cfg)
	_, err := p.Generate(context.Background(), GenerateRequest{})
	if err == nil || Classify(err) != ClassTransient || !isBusy(err) {
		t.Fatalf("err = %v", err)
	}
	if p.Status().Breaker != BreakerClosed {
		t.Fatal("busy opened the breaker")
	}
}

// The bulkhead: with capacity 1, a second render waits for the first instead
// of reaching the worker (which would answer busy).
func TestConcurrencyIsCappedPerPool(t *testing.T) {
	inner := &scripted{block: make(chan struct{})}
	p := NewResilientProvider(EngineCosyVoice, inner, ResilienceConfig{MaxConcurrent: 2, BusyWait: 5 * time.Second})
	var wg sync.WaitGroup
	for i := 0; i < 6; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := p.Generate(context.Background(), GenerateRequest{}); err != nil {
				t.Error(err)
			}
		}()
	}
	deadline := time.Now().Add(2 * time.Second)
	for p.Status().Waiting != 4 && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	if st := p.Status(); st.InFlight != 2 || st.Waiting != 4 {
		t.Fatalf("status = %+v", st)
	}
	close(inner.block)
	wg.Wait()
	if inner.maxSeen != 2 || inner.calls != 6 {
		t.Fatalf("max concurrent at worker = %d, calls = %d", inner.maxSeen, inner.calls)
	}
	if p.Status().InFlight != 0 {
		t.Fatal("slot leaked")
	}
}

// Consecutive faults open the breaker; while open, calls fail fast without
// reaching the worker; after the cooldown one probe decides.
func TestBreakerOpensFailsFastAndRecovers(t *testing.T) {
	c := &clock{t: time.Unix(0, 0)}
	inner := &scripted{answers: []error{faultErr(), faultErr(), faultErr()}}
	p := NewResilientProvider(EngineCosyVoice, inner, testCfg(c))
	for i := 0; i < 3; i++ {
		if _, err := p.Generate(context.Background(), GenerateRequest{}); err == nil {
			t.Fatal("expected fault")
		}
	}
	if st := p.Status(); st.Breaker != BreakerOpen || st.BreakerOpened != 1 {
		t.Fatalf("status = %+v", st)
	}
	_, err := p.Generate(context.Background(), GenerateRequest{})
	if err == nil || !strings.Contains(err.Error(), "circuit open") || Classify(err) != ClassTransient {
		t.Fatalf("open breaker err = %v", err)
	}
	if inner.calls != 3 {
		t.Fatalf("open breaker reached worker: %d calls", inner.calls)
	}
	// Capabilities is short-circuited too, so planning moves on immediately.
	if _, err := p.Capabilities(context.Background()); err == nil || !strings.Contains(err.Error(), "circuit open") {
		t.Fatalf("capabilities while open = %v", err)
	}
	c.advance(31 * time.Second)
	if _, err := p.Generate(context.Background(), GenerateRequest{}); err != nil {
		t.Fatalf("probe: %v", err)
	}
	if st := p.Status(); st.Breaker != BreakerClosed || st.ConsecutiveFailures != 0 {
		t.Fatalf("after probe = %+v", st)
	}
}

// A failed probe reopens the breaker for another full cooldown.
func TestFailedProbeReopens(t *testing.T) {
	c := &clock{t: time.Unix(0, 0)}
	inner := &scripted{answers: []error{faultErr(), faultErr(), faultErr(), faultErr()}}
	p := NewResilientProvider(EngineCosyVoice, inner, testCfg(c))
	for i := 0; i < 3; i++ {
		_, _ = p.Generate(context.Background(), GenerateRequest{})
	}
	c.advance(31 * time.Second)
	if _, err := p.Generate(context.Background(), GenerateRequest{}); err == nil {
		t.Fatal("probe should fail")
	}
	if st := p.Status(); st.Breaker != BreakerOpen || st.BreakerOpened != 2 {
		t.Fatalf("status = %+v", st)
	}
}

// Content, rights and identity errors prove the worker answered; they never
// open the breaker. Nor does the caller's own cancellation.
func TestNonInfrastructureErrorsDoNotTripBreaker(t *testing.T) {
	c := &clock{t: time.Unix(0, 0)}
	inner := &scripted{answers: []error{
		&Error{Class: ClassContent, Msg: "x"}, &Error{Class: ClassIdentity, Msg: "x"},
		&Error{Class: ClassPermanent, Msg: "cancelled"}, &Error{Class: ClassModel, Msg: "x"},
	}}
	p := NewResilientProvider(EngineCosyVoice, inner, testCfg(c))
	for i := 0; i < 4; i++ {
		_, _ = p.Generate(context.Background(), GenerateRequest{})
	}
	if st := p.Status(); st.Breaker != BreakerClosed || st.ConsecutiveFailures != 0 {
		t.Fatalf("status = %+v", st)
	}
}

// A hung worker answers the cheap capabilities question within the control
// timeout, not the five-minute synthesis timeout.
func TestCapabilitiesBoundedByControlTimeout(t *testing.T) {
	p := NewResilientProvider(EngineCosyVoice, &scripted{}, ResilienceConfig{ControlTimeout: 30 * time.Millisecond})
	start := time.Now()
	_, err := p.Capabilities(context.Background())
	if err == nil || time.Since(start) > 2*time.Second {
		t.Fatalf("err=%v after %s", err, time.Since(start))
	}
}

// A stream keeps its slot until the body is closed: the worker holds its GPU
// for the whole stream.
func TestStreamHoldsSlotUntilClosed(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Engine", "cosyvoice")
		w.Header().Set("X-Engine-Version", testPin.Revision)
		_, _ = io.WriteString(w, "RIFFdata")
	}))
	defer srv.Close()
	p := NewResilientProvider(EngineCosyVoice, NewCosyVoiceProvider(srv.URL, ""), ResilienceConfig{MaxConcurrent: 1})
	st, err := p.GenerateStream(context.Background(), GenerateRequest{ExpectedWorker: testPin})
	if err != nil {
		t.Fatal(err)
	}
	if p.Status().InFlight != 1 {
		t.Fatal("stream released its slot before the body was closed")
	}
	_ = st.Body.Close()
	_ = st.Body.Close() // idempotent
	if p.Status().InFlight != 0 {
		t.Fatal("slot not released on close")
	}
}

// The worker's busy answer (503 + Retry-After) is decoded as Busy; a plain
// 503 is a fault.
func TestDecodeBusyFromWorker(t *testing.T) {
	for _, tc := range []struct {
		name       string
		retryAfter string
		msg        string
		busy       bool
	}{
		{"retry-after", "1", "synthesis worker busy", true},
		{"legacy message", "", "synthesis worker busy", true},
		{"plain 503", "", "gpu lost", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if tc.retryAfter != "" {
					w.Header().Set("Retry-After", tc.retryAfter)
				}
				w.WriteHeader(http.StatusServiceUnavailable)
				_, _ = io.WriteString(w, `{"error":{"class":"transient","message":"`+tc.msg+`"}}`)
			}))
			defer srv.Close()
			_, err := NewCosyVoiceProvider(srv.URL, "").Generate(context.Background(),
				GenerateRequest{ExpectedWorker: testPin})
			if isBusy(err) != tc.busy {
				t.Fatalf("busy=%v want %v (%v)", isBusy(err), tc.busy, err)
			}
			if tc.retryAfter == "1" && retryAfterOf(err) != time.Second {
				t.Fatalf("retry-after = %s", retryAfterOf(err))
			}
		})
	}
}

// A provider that returns (nil, nil) must not panic the orchestrator.
func TestNilResultIsAnError(t *testing.T) {
	p := NewResilientProvider(EngineCosyVoice, &nilProvider{}, ResilienceConfig{})
	if _, err := p.Generate(context.Background(), GenerateRequest{}); err == nil {
		t.Fatal("nil result accepted")
	}
}

type nilProvider struct{ scripted }

func (*nilProvider) Generate(context.Context, GenerateRequest) (*GenerateResult, error) {
	return nil, nil
}

var testPin = WorkerIdentity{EngineCosyVoice, "cosyvoice3-0.5b+sha256." + strings.Repeat("a", 64)}
