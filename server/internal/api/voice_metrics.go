package api

import (
	"fmt"
	"net/http"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/Teamthy/i-confess/internal/httpx"
	"github.com/Teamthy/i-confess/internal/voiceengine"
)

// voiceMetricsSet is the in-process voice telemetry (§58, §82). It is
// deliberately small: counters and latency summaries per engine that an
// operator can scrape (Prometheus text) or read as JSON in the admin UI.
// Every API/worker process keeps its own; aggregation is the scraper's job.
type voiceMetricsSet struct {
	mu sync.Mutex

	cacheHits, cacheMisses int64
	rightsRefusals         int64
	contentRefusals        int64
	fallbacks              int64
	streams                int64

	generated map[string]*latency // by engine: synthesis+upload time
	queueWait latency             // enqueue -> worker start
	firstByte latency             // stream request -> first audio byte
	failed    map[string]int64    // by error class

	// Measured cost (VE-017). Seconds are summed from what workers reported,
	// not from a model: a deployment whose workers report nothing keeps these at
	// zero and sees `metered: 0` alongside, which is the difference between
	// "this is cheap" and "nobody measured it".
	infSeconds, workSeconds, audioSeconds float64
	metered                               int64
	costMicros                            int64
	budgetRefusals                        int64
}

type latency struct {
	N         int64   `json:"n"`
	SumMS     float64 `json:"sumMs"`
	MaxMS     float64 `json:"maxMs"`
	bucketsMS [len(latencyBuckets) + 1]int64
}

// latencyBuckets are upper bounds in ms for the histogram.
var latencyBuckets = [...]float64{250, 500, 1000, 2500, 5000, 10000, 30000, 60000, 300000}

func (l *latency) observe(ms float64) {
	l.N++
	l.SumMS += ms
	if ms > l.MaxMS {
		l.MaxMS = ms
	}
	i := sort.SearchFloat64s(latencyBuckets[:], ms)
	l.bucketsMS[i]++
}

func (l *latency) meanMS() float64 {
	if l.N == 0 {
		return 0
	}
	return l.SumMS / float64(l.N)
}

var voiceMetrics = &voiceMetricsSet{generated: map[string]*latency{}, failed: map[string]int64{}}

func (m *voiceMetricsSet) cache(miss bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if miss {
		m.cacheMisses++
	} else {
		m.cacheHits++
	}
}

func (m *voiceMetricsSet) generatedIn(engine string, d time.Duration, fellBack bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	l := m.generated[engine]
	if l == nil {
		l = &latency{}
		m.generated[engine] = l
	}
	l.observe(float64(d.Milliseconds()))
	if fellBack {
		m.fallbacks++
	}
}

func (m *voiceMetricsSet) failure(class string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.failed[class]++
	if class == "rights" {
		m.rightsRefusals++
	}
}

func (m *voiceMetricsSet) refusedContent() {
	m.mu.Lock()
	m.contentRefusals++
	m.mu.Unlock()
}

func (m *voiceMetricsSet) refusedRights() {
	m.mu.Lock()
	m.rightsRefusals++
	m.mu.Unlock()
}

func (m *voiceMetricsSet) queued(wait time.Duration) {
	m.mu.Lock()
	m.queueWait.observe(float64(wait.Milliseconds()))
	m.mu.Unlock()
}

func (m *voiceMetricsSet) streamStarted(ttfb time.Duration) {
	m.mu.Lock()
	m.streams++
	m.firstByte.observe(float64(ttfb.Milliseconds()))
	m.mu.Unlock()
}

// cost records one completed render's measured cost. micros is nil when the
// deployment has no GPU price configured, which keeps "unpriced" distinct from
// "free" in every view of these numbers.
func (m *voiceMetricsSet) cost(inferenceSeconds, workerSeconds, audioSeconds float64, micros *int64) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if inferenceSeconds > 0 {
		m.metered++
	}
	m.infSeconds += inferenceSeconds
	m.workSeconds += workerSeconds
	m.audioSeconds += audioSeconds
	if micros != nil {
		m.costMicros += *micros
	}
}

func (m *voiceMetricsSet) budgetRefused() {
	m.mu.Lock()
	m.budgetRefusals++
	m.mu.Unlock()
}

// snapshot is the JSON view.
func (m *voiceMetricsSet) snapshot() map[string]any {
	m.mu.Lock()
	defer m.mu.Unlock()
	engines := map[string]any{}
	var ok int64
	for e, l := range m.generated {
		ok += l.N
		engines[e] = map[string]any{"n": l.N, "meanMs": round2(l.meanMS()), "maxMs": l.MaxMS}
	}
	var failed int64
	fails := map[string]int64{}
	for c, n := range m.failed {
		failed += n
		fails[c] = n
	}
	hitRate, successRate := 0.0, 0.0
	if t := m.cacheHits + m.cacheMisses; t > 0 {
		hitRate = float64(m.cacheHits) / float64(t)
	}
	if t := ok + failed; t > 0 {
		successRate = float64(ok) / float64(t)
	}
	// Cost view (VE-017). Every field here is measured by a worker and summed;
	// the one exception is named as an estimate inside the payload.
	cost := map[string]any{
		"inferenceSeconds": round2(m.infSeconds), "workerSeconds": round2(m.workSeconds),
		"audioSeconds": round2(m.audioSeconds), "metered": m.metered,
		"priced": m.costMicros > 0, "budgetRefusals": m.budgetRefusals,
	}
	if m.metered > 0 {
		cost["meanInferenceSeconds"] = round2(m.infSeconds / float64(m.metered))
	}
	if m.metered > 0 && m.audioSeconds > 0 && m.infSeconds > 0 {
		cost["secondsPerAudioSecond"] = round4(m.infSeconds / m.audioSeconds)
		if m.costMicros > 0 {
			usd := float64(m.costMicros) / 1e6
			cost["costUSD"] = round6(usd)
			cost["costPerAudioMinuteUSD"] = round6(usd / m.audioSeconds * 60)
			saved := float64(m.cacheHits) * (m.infSeconds / float64(m.metered))
			cost["estimatedCacheSavingUSD"] = round6(usd * saved / m.infSeconds)
			cost["estimatedCacheSavingBasis"] = "cache hits x mean inference seconds per metered render; an estimate, not a bill"
		}
	}
	return map[string]any{
		"cacheHits": m.cacheHits, "cacheMisses": m.cacheMisses, "cacheHitRate": round2(hitRate),
		"generated": ok, "failed": failed, "failedByClass": fails, "successRate": round2(successRate),
		"byEngine": engines, "fallbacks": m.fallbacks,
		"rightsRefusals": m.rightsRefusals, "contentRefusals": m.contentRefusals,
		"queueWaitMeanMs": round2(m.queueWait.meanMS()), "queueWaitMaxMs": m.queueWait.MaxMS,
		"streams": m.streams, "streamFirstByteMeanMs": round2(m.firstByte.meanMS()),
		"cost": cost,
	}
}

// prometheus renders the Prometheus text exposition format.
func (m *voiceMetricsSet) prometheus() string {
	m.mu.Lock()
	defer m.mu.Unlock()
	var b strings.Builder
	counter := func(name, help string, v int64) {
		fmt.Fprintf(&b, "# HELP %s %s\n# TYPE %s counter\n%s %d\n", name, help, name, name, v)
	}
	counter("icf_voice_cache_hits_total", "Generation requests served from the content-hash cache.", m.cacheHits)
	counter("icf_voice_cache_misses_total", "Generation requests that queued a render.", m.cacheMisses)
	counter("icf_voice_rights_refusals_total", "Requests or jobs refused by the rights check.", m.rightsRefusals)
	counter("icf_voice_content_refusals_total", "Requests refused by the script safety floor.", m.contentRefusals)
	counter("icf_voice_fallbacks_total", "Renders produced by an approved fallback model.", m.fallbacks)
	counter("icf_voice_streams_total", "Live preview streams started.", m.streams)
	// Seconds are counters in float, not int64: truncating a 2.5 s render to 2
	// per scrape would make the sum drift with the number of scrapes, which is
	// a strange property for a number whose only job is to be added up.
	counterF := func(name, help string, v float64) {
		fmt.Fprintf(&b, "# HELP %s %s\n# TYPE %s counter\n%s %g\n", name, help, name, name, v)
	}
	counterF("icf_voice_inference_seconds_total", "Seconds workers reported spending inside the model: measured, not modelled.", m.infSeconds)
	counterF("icf_voice_worker_seconds_total", "Seconds workers spent on synthesis end to end, mastering and encoding included.", m.workSeconds)
	counterF("icf_voice_audio_seconds_total", "Seconds of audio produced.", m.audioSeconds)
	counter("icf_voice_metered_renders_total", "Completed renders whose worker reported inference seconds. Fewer than the total means unmeasured engines, not free ones.", m.metered)
	counter("icf_voice_cost_usd_micros_total", "GPU time allocated to completed renders at the configured price. Absent price means unpriced, not free.", m.costMicros)
	counter("icf_voice_budget_refusals_total", "Bulk requests refused by the GPU budget ceiling before anything was queued.", m.budgetRefusals)

	b.WriteString("# HELP icf_voice_failures_total Failed renders by error class.\n# TYPE icf_voice_failures_total counter\n")
	classes := make([]string, 0, len(m.failed))
	for c := range m.failed {
		classes = append(classes, c)
	}
	sort.Strings(classes)
	for _, c := range classes {
		fmt.Fprintf(&b, "icf_voice_failures_total{class=%q} %d\n", c, m.failed[c])
	}

	hist := func(name, help, labels string, l *latency) {
		fmt.Fprintf(&b, "# HELP %s %s\n# TYPE %s histogram\n", name, help, name)
		var cum int64
		for i, ub := range latencyBuckets {
			cum += l.bucketsMS[i]
			fmt.Fprintf(&b, "%s_bucket{%sle=\"%g\"} %d\n", name, labels, ub/1000, cum)
		}
		cum += l.bucketsMS[len(latencyBuckets)]
		fmt.Fprintf(&b, "%s_bucket{%sle=\"+Inf\"} %d\n", name, labels, cum)
		fmt.Fprintf(&b, "%s_sum{%s} %g\n%s_count{%s} %d\n", name, strings.TrimSuffix(labels, ","), l.SumMS/1000,
			name, strings.TrimSuffix(labels, ","), l.N)
	}
	engines := make([]string, 0, len(m.generated))
	for e := range m.generated {
		engines = append(engines, e)
	}
	sort.Strings(engines)
	for _, e := range engines {
		hist("icf_voice_generation_seconds", "Synthesis plus upload time per render.", fmt.Sprintf("engine=%q,", e), m.generated[e])
	}
	hist("icf_voice_queue_wait_seconds", "Time from enqueue to worker start.", "", &m.queueWait)
	hist("icf_voice_stream_first_byte_seconds", "Time to first audio byte on live preview.", "", &m.firstByte)
	return b.String()
}

func round2(f float64) float64 { return float64(int64(f*100+0.5)) / 100 }

// round4 and round6 keep the derived cost figures readable without printing
// float noise: a rate like 0.17 GPU-seconds per audio-second is meaningful,
// 0.17000000000000004 is not.
func round4(f float64) float64 { return float64(int64(f*1e4+0.5)) / 1e4 }
func round6(f float64) float64 { return float64(int64(f*1e6+0.5)) / 1e6 }

// engineStatus is the live state of each worker pool's resilience wrapper:
// breaker, capacity in use and waiting, busy retries and fast refusals.
func (h *Handler) engineStatus() []voiceengine.EngineStatus {
	if h.vorch == nil || h.vorch.Registry == nil {
		return []voiceengine.EngineStatus{}
	}
	return h.vorch.Registry.Status()
}

// enginePrometheus renders the pool gauges and counters.
func enginePrometheus(st []voiceengine.EngineStatus) string {
	var b strings.Builder
	series := func(name, kind, help string, v func(voiceengine.EngineStatus) float64) {
		fmt.Fprintf(&b, "# HELP %s %s\n# TYPE %s %s\n", name, help, name, kind)
		for _, s := range st {
			fmt.Fprintf(&b, "%s{engine=%q} %g\n", name, string(s.Engine), v(s))
		}
	}
	series("icf_voice_engine_circuit_open", "gauge", "1 when the pool's circuit breaker is open or half-open (probing).",
		func(s voiceengine.EngineStatus) float64 {
			if s.Breaker == voiceengine.BreakerClosed {
				return 0
			}
			return 1
		})
	series("icf_voice_engine_capacity", "gauge", "Concurrent renders this process may send the pool.",
		func(s voiceengine.EngineStatus) float64 { return float64(s.Capacity) })
	series("icf_voice_engine_in_flight", "gauge", "Renders this process has in flight on the pool.",
		func(s voiceengine.EngineStatus) float64 { return float64(s.InFlight) })
	series("icf_voice_engine_waiting", "gauge", "Renders waiting for a slot on the pool.",
		func(s voiceengine.EngineStatus) float64 { return float64(s.Waiting) })
	series("icf_voice_engine_busy_retries_total", "counter", "Retries after the worker answered busy.",
		func(s voiceengine.EngineStatus) float64 { return float64(s.BusyRetries) })
	series("icf_voice_engine_capacity_timeouts_total", "counter", "Renders that found no capacity within the busy-wait budget.",
		func(s voiceengine.EngineStatus) float64 { return float64(s.CapacityTimeouts) })
	series("icf_voice_engine_short_circuited_total", "counter", "Calls refused immediately because the breaker was open.",
		func(s voiceengine.EngineStatus) float64 { return float64(s.ShortCircuited) })
	series("icf_voice_engine_breaker_opened_total", "counter", "Times the breaker opened.",
		func(s voiceengine.EngineStatus) float64 { return float64(s.BreakerOpened) })
	return b.String()
}

func (h *Handler) adminVoiceMetrics(w http.ResponseWriter, r *http.Request) {
	if r.URL.Query().Get("format") == "prometheus" {
		w.Header().Set("Content-Type", "text/plain; version=0.0.4")
		_, _ = w.Write([]byte(voiceMetrics.prometheus() + enginePrometheus(h.engineStatus())))
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"metrics": voiceMetrics.snapshot(), "engines": h.engineStatus(),
		"note": "Per-process counters since start. Scrape each instance (format=prometheus) and aggregate."})
}
