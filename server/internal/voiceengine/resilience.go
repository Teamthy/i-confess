package voiceengine

import (
	"context"
	"errors"
	"io"
	"math/rand/v2"
	"sync"
	"time"
)

// Production resilience for one GPU worker pool.
//
// The worker serves one synthesis at a time and answers a second request with
// an immediate 503 "synthesis worker busy" (voice-engine/icf_worker/server.py:
// "the Go job queue owns the backlog"). The Go queue, though, runs
// QUEUE_WORKERS goroutines with no idea which engine each job will hit, so
// before this wrapper a batch of renders against a one-GPU pool turned most
// jobs into busy refusals. Each refusal used up one of four queue attempts and
// counted as an infrastructure fault, which made the orchestrator substitute a
// fallback engine for a voice that was only busy.
//
// ResilientProvider sits between the orchestrator and an HTTPProvider and adds:
//
//   - a bulkhead: at most MaxConcurrent renders in flight per pool from this
//     process, and callers wait (bounded) for a slot instead of being refused;
//   - busy handling: a worker that still answers busy (another API replica
//     holds its slot) is retried with jittered backoff inside the same wait
//     budget, and a busy answer is never counted as the engine failing;
//   - a circuit breaker: after BreakerThreshold consecutive infrastructure
//     failures the pool is skipped for BreakerCooldown, so a dead worker costs
//     one fast refusal rather than a connect timeout on every request, and a
//     single probe decides when it is back;
//   - a control-plane timeout: /v1/capabilities and /v1/health are cheap
//     questions and are now bounded by ControlTimeout instead of inheriting the
//     five-minute synthesis timeout, which an interactive request would
//     otherwise sit through when a worker hangs.
//
// It changes no rights, identity or content decision: every error it returns
// is classified with the existing classes, and identity, content and rights
// errors from the worker pass through untouched.

// ResilienceConfig bounds one pool. Zero values take the defaults below.
type ResilienceConfig struct {
	// MaxConcurrent is how many renders this process sends the pool at once.
	// Set it to the pool's replica count (each worker renders one at a time).
	MaxConcurrent int
	// BusyWait is the longest a render waits for capacity, counting both the
	// local slot and retries against a busy worker.
	BusyWait time.Duration
	// ControlTimeout bounds capabilities and health calls.
	ControlTimeout time.Duration
	// BreakerThreshold is how many consecutive infrastructure failures open
	// the breaker. Busy answers and caller cancellations do not count.
	BreakerThreshold int
	// BreakerCooldown is how long the breaker stays open before one probe.
	BreakerCooldown time.Duration

	now   func() time.Time
	sleep func(context.Context, time.Duration) error
}

// Defaults for ResilienceConfig.
const (
	DefaultMaxConcurrent    = 1
	DefaultBusyWait         = 2 * time.Minute
	DefaultControlTimeout   = 10 * time.Second
	DefaultBreakerThreshold = 5
	DefaultBreakerCooldown  = 30 * time.Second
)

func (c ResilienceConfig) withDefaults() ResilienceConfig {
	if c.MaxConcurrent <= 0 {
		c.MaxConcurrent = DefaultMaxConcurrent
	}
	if c.BusyWait <= 0 {
		c.BusyWait = DefaultBusyWait
	}
	if c.ControlTimeout <= 0 {
		c.ControlTimeout = DefaultControlTimeout
	}
	if c.BreakerThreshold <= 0 {
		c.BreakerThreshold = DefaultBreakerThreshold
	}
	if c.BreakerCooldown <= 0 {
		c.BreakerCooldown = DefaultBreakerCooldown
	}
	if c.now == nil {
		c.now = time.Now
	}
	if c.sleep == nil {
		c.sleep = sleepCtx
	}
	return c
}

func sleepCtx(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}

// Breaker states.
const (
	BreakerClosed   = "closed"
	BreakerOpen     = "open"
	BreakerHalfOpen = "half_open"
)

// EngineStatus is a point-in-time view of one pool, for metrics.
type EngineStatus struct {
	Engine              Engine `json:"engine"`
	Breaker             string `json:"breaker"`
	ConsecutiveFailures int    `json:"consecutiveFailures"`
	Capacity            int    `json:"capacity"`
	InFlight            int    `json:"inFlight"`
	Waiting             int    `json:"waiting"`
	BusyRetries         int64  `json:"busyRetries"`
	CapacityTimeouts    int64  `json:"capacityTimeouts"`
	ShortCircuited      int64  `json:"shortCircuited"`
	BreakerOpened       int64  `json:"breakerOpened"`
}

// StatusReporter is implemented by providers that can describe their health.
type StatusReporter interface {
	Status() EngineStatus
}

// ResilientProvider wraps a VoiceProvider for one engine pool.
type ResilientProvider struct {
	inner  VoiceProvider
	engine Engine
	cfg    ResilienceConfig
	slots  chan struct{}

	mu          sync.Mutex
	consecutive int
	openUntil   time.Time
	probing     bool
	waiting     int
	busyRetries int64
	capTimeouts int64
	shorted     int64
	opened      int64
}

// NewResilientProvider wraps inner, which serves engine e.
func NewResilientProvider(e Engine, inner VoiceProvider, cfg ResilienceConfig) *ResilientProvider {
	cfg = cfg.withDefaults()
	return &ResilientProvider{inner: inner, engine: e.Canonical(), cfg: cfg, slots: make(chan struct{}, cfg.MaxConcurrent)}
}

// Status implements StatusReporter.
func (p *ResilientProvider) Status() EngineStatus {
	p.mu.Lock()
	defer p.mu.Unlock()
	state := BreakerClosed
	switch {
	case p.probing:
		state = BreakerHalfOpen
	case !p.openUntil.IsZero() && p.cfg.now().Before(p.openUntil):
		state = BreakerOpen
	case !p.openUntil.IsZero():
		state = BreakerHalfOpen // cooldown elapsed; the next call probes
	}
	return EngineStatus{
		Engine: p.engine, Breaker: state, ConsecutiveFailures: p.consecutive,
		Capacity: cap(p.slots), InFlight: len(p.slots), Waiting: p.waiting,
		BusyRetries: p.busyRetries, CapacityTimeouts: p.capTimeouts, ShortCircuited: p.shorted, BreakerOpened: p.opened,
	}
}

// admit reports whether a call may reach the worker. In the half-open state
// exactly one caller is let through as the probe.
func (p *ResilientProvider) admit() (probe bool, err error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.openUntil.IsZero() {
		return false, nil
	}
	if p.probing || p.cfg.now().Before(p.openUntil) {
		p.shorted++
		return false, &Error{Class: ClassTransient, Engine: p.engine, Msg: "worker pool unavailable (circuit open)"}
	}
	p.probing = true
	return true, nil
}

// record feeds one outcome to the breaker. Only infrastructure faults count:
// a busy worker is healthy, a cancelled caller says nothing about the worker,
// and content, rights and identity errors prove the worker answered.
func (p *ResilientProvider) record(ctx context.Context, probe bool, err error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if probe {
		p.probing = false
	}
	// A caller whose own deadline or cancellation ended the call learned
	// nothing about the worker (the job deadline is not the worker's fault).
	if err != nil && ctx.Err() != nil {
		return
	}
	if err == nil || !countsAgainstWorker(err) {
		if err == nil || probe {
			// A probe that got any real answer from the worker closes the
			// breaker; the worker is reachable even if it refused this input.
			p.consecutive, p.openUntil = 0, time.Time{}
		}
		return
	}
	p.consecutive++
	if probe || p.consecutive >= p.cfg.BreakerThreshold {
		if p.openUntil.IsZero() || probe {
			p.opened++
		}
		p.openUntil = p.cfg.now().Add(p.cfg.BreakerCooldown)
	}
}

func countsAgainstWorker(err error) bool {
	if errors.Is(err, context.Canceled) || isBusy(err) {
		return false
	}
	var e *Error
	if errors.As(err, &e) && e.Msg == "cancelled" {
		return false
	}
	switch Classify(err) {
	case ClassTransient, ClassGPU:
		return true
	}
	return false
}

func isBusy(err error) bool {
	var e *Error
	return errors.As(err, &e) && e.Busy
}

// acquire takes a render slot, waiting at most until deadline.
func (p *ResilientProvider) acquire(ctx context.Context, deadline time.Time) error {
	select {
	case p.slots <- struct{}{}:
		return nil
	default:
	}
	p.mu.Lock()
	p.waiting++
	p.mu.Unlock()
	defer func() {
		p.mu.Lock()
		p.waiting--
		p.mu.Unlock()
	}()
	wctx, cancel := context.WithDeadline(ctx, deadline)
	defer cancel()
	select {
	case p.slots <- struct{}{}:
		return nil
	case <-wctx.Done():
		if ctx.Err() != nil {
			return ctx.Err()
		}
		p.mu.Lock()
		p.capTimeouts++
		p.mu.Unlock()
		return &Error{Class: ClassTransient, Engine: p.engine, Busy: true, Msg: "no synthesis capacity within the wait budget"}
	}
}

func (p *ResilientProvider) release() { <-p.slots }

// withCapacity runs call with a slot held, retrying busy answers within the
// wait budget. keep reports whether the slot must stay held after a
// successful call (streaming holds it until the body is closed).
func (p *ResilientProvider) withCapacity(ctx context.Context, call func() error) (held bool, err error) {
	deadline := p.cfg.now().Add(p.cfg.BusyWait)
	if err := p.acquire(ctx, deadline); err != nil {
		return false, err
	}
	backoff := 250 * time.Millisecond
	for {
		probe, err := p.admit()
		if err != nil {
			p.release()
			return false, err
		}
		err = call()
		p.record(ctx, probe, err)
		if err == nil {
			return true, nil
		}
		if !isBusy(err) {
			p.release()
			return false, err
		}
		wait := backoff/2 + rand.N(backoff/2+1)
		if ra := retryAfterOf(err); ra > wait {
			wait = ra
		}
		if p.cfg.now().Add(wait).After(deadline) {
			p.release()
			return false, err
		}
		p.mu.Lock()
		p.busyRetries++
		p.mu.Unlock()
		if serr := p.cfg.sleep(ctx, wait); serr != nil {
			p.release()
			return false, serr
		}
		if backoff < 5*time.Second {
			backoff *= 2
		}
	}
}

func retryAfterOf(err error) time.Duration {
	var e *Error
	if errors.As(err, &e) {
		return e.RetryAfter
	}
	return 0
}

// Generate implements VoiceProvider.
func (p *ResilientProvider) Generate(ctx context.Context, req GenerateRequest) (*GenerateResult, error) {
	var res *GenerateResult
	held, err := p.withCapacity(ctx, func() error {
		var err error
		res, err = p.inner.Generate(ctx, req)
		if err == nil && res == nil {
			err = &Error{Class: ClassModel, Engine: p.engine, Msg: "worker returned no result"}
		}
		return err
	})
	if held {
		p.release()
	}
	if err != nil {
		return nil, err
	}
	return res, nil
}

// GenerateStream implements StreamingProvider. The slot is held until the
// caller closes the body, because the worker holds its GPU for the whole
// stream.
func (p *ResilientProvider) GenerateStream(ctx context.Context, req GenerateRequest) (*Stream, error) {
	sp, ok := p.inner.(StreamingProvider)
	if !ok {
		return nil, &Error{Class: ClassModel, Engine: p.engine, Msg: "engine does not support streaming"}
	}
	var st *Stream
	held, err := p.withCapacity(ctx, func() error {
		var err error
		st, err = sp.GenerateStream(ctx, req)
		if err == nil && (st == nil || st.Body == nil) {
			err = &Error{Class: ClassModel, Engine: p.engine, Msg: "worker returned no stream"}
		}
		return err
	})
	if err != nil {
		return nil, err
	}
	if held {
		st.Body = &releasingBody{ReadCloser: st.Body, release: p.release}
	}
	return st, nil
}

type releasingBody struct {
	io.ReadCloser
	once    sync.Once
	release func()
}

func (b *releasingBody) Close() error {
	err := b.ReadCloser.Close()
	b.once.Do(b.release)
	return err
}

// Clone implements VoiceProvider. Cloning is an admin operation that also
// occupies the worker, so it takes a slot like a render.
func (p *ResilientProvider) Clone(ctx context.Context, req CloneRequest) (*CloneResult, error) {
	var out *CloneResult
	held, err := p.withCapacity(ctx, func() error {
		var err error
		out, err = p.inner.Clone(ctx, req)
		return err
	})
	if held {
		p.release()
	}
	return out, err
}

// Health implements VoiceProvider, bounded by ControlTimeout. It does not
// consult the breaker, so an operator's health check always reaches the
// worker, but a success closes an open breaker early.
func (p *ResilientProvider) Health(ctx context.Context) error {
	cctx, cancel := context.WithTimeout(ctx, p.cfg.ControlTimeout)
	defer cancel()
	err := p.inner.Health(cctx)
	if err == nil {
		p.record(ctx, false, nil)
	}
	return err
}

// Capabilities implements VoiceProvider, bounded by ControlTimeout and
// short-circuited while the breaker is open so planning moves straight to a
// fallback (or reports the pool unavailable) instead of waiting on a dead
// worker.
func (p *ResilientProvider) Capabilities(ctx context.Context) (ProviderCapabilities, error) {
	probe, err := p.admit()
	if err != nil {
		return ProviderCapabilities{}, err
	}
	cctx, cancel := context.WithTimeout(ctx, p.cfg.ControlTimeout)
	defer cancel()
	c, err := p.inner.Capabilities(cctx)
	p.record(ctx, probe, err)
	return c, err
}

var (
	_ VoiceProvider     = (*ResilientProvider)(nil)
	_ StreamingProvider = (*ResilientProvider)(nil)
	_ StatusReporter    = (*ResilientProvider)(nil)
)
