# PHASE 14 — VOICE PLATFORM

## OBJECTIVE

Voice registry, provider abstraction, provider adapters, voice rights,
generation requests, generation status, audio versioning, QA workflow.
**No unauthorized voice generation.**

## INPUTS

`internal/voice/` (provider, pipeline, ElevenLabs adapter), `internal/rights/`,
`internal/store/voice_rights.go`, `internal/api/admin_voice.go`, and eleven
schema tables that existed but had never been written to.

## DEPENDENCIES

PHASE 07 (schema), PHASE 09 (roles), PHASE 11–12 (content and lifecycle),
PHASE 13 (audio inspection and object storage).

---

## Findings

The registry, the provider interface, the rights evaluator and the generation
chokepoint were all in good shape. **What was missing was everything that had to
persist**, and one of those gaps made the rights gate unsatisfiable.

### 1. Voice rights could not store the flags the gate reads

`models.VoiceRights` has carried `CommercialUse`, `AIGenerationAllowed`,
`MarketingAllowed`, `ProviderVoiceID`, `RevocationTerms` and friends since it
was written. `rights.Evaluate` reads them:

```go
case UseSynthesis:
    if !lic.AIGenerationAllowed {
        return deny(ReasonNoAIGeneration, "...")
```

`voice_rights` had **twelve columns and none of those fields were among them.**
`Create` and `Update` wrote twelve columns and dropped the rest; `ByVoiceID`
read back zero values.

The chain, end to end: `PUT /admin/voices/{id}/rights` accepted
`ai_generation_allowed: true`, verified the signed-agreement attestation,
returned **200** and wrote an audit entry — and the grant did not exist. Every
licence read as forbidding AI generation and forbidding commercial use, and no
sequence of writes could make it otherwise.

The gate was not too permissive. **It was unsatisfiable.**

### 2. Generated audio could never leave QA

Generated audio has always entered `processing`, with a comment saying so (§31).
But the codebase contained **no `UPDATE audio_assets` statement at all** — status
was only ever set at INSERT. So a render sat in QA forever and could never be
served. The only escape was re-posting the whole asset through
`POST /admin/audio` with `status: "ready"`, which recorded neither reviewer nor
reason. "Who approved this voice?" was unanswerable.

### 3. `audio_generation_jobs` had never been written to

The table has existed since the baseline schema with `status`, `attempt_count`,
`max_attempts`, `error_code`, `error_message` and a `UNIQUE idempotency_key`.
**Zero code references.** A generation was a synchronous provider call inside an
HTTP request: no record of what was asked for, no status to poll, nothing to
retry, and a double-submitted form billed the provider twice.

`voice.Backoff()` — exponential backoff with a cap — was defined at
`provider.go:82` and **never called.**

### 4. `UpsertAsset`'s conflict target could never fire

The table's real uniqueness is
`UNIQUE (content_id, content_version_id, voice_id, asset_type, quality_tier)`.
The upsert said `ON CONFLICT(id)`, and `id` is a fresh UUID on every call — so
the branch never fired. A second render for the same confession, version and
voice hit the real constraint and returned **500** instead of replacing the
asset. Regenerating audio was impossible.

### 5. Pulled audio kept playing

`audio_access.go` passed the literal `"ready"` to the entitlement check, with a
comment arguing the engine only selects ready assets so the gate was harmless.
The engine does filter at selection — but **a session queue is a snapshot**, so
an asset pulled afterwards stays referenced forever, and asserting a constant
means the gate cannot fail however the catalogue changes.

Proven before fixing: archiving every asset left **2 of 2 items serving signed
audio.**

### 6. `content_versions` was unwired

`audio_generation_jobs.content_version_id` is `NOT NULL` with a foreign key onto
`content_versions`, and nothing wrote that table — so recording a generation
request was structurally impossible.

### 7. A client disconnect threw paid audio away

`pipeline.Generate(r.Context(), …)`: bound to the request context, a closed
laptop or a proxy timeout on a long render cancelled both the provider call and
the upload. The provider was billed and the audio was discarded, with no record
of either.

---

### 8. GPU spend had no ceiling and no measurement

A batch of 10,000 confessions was a request the API accepted without saying what
it would cost or checking whether it could be paid for, and `audio_generations`
recorded no duration or seconds at all: the cost of the whole voice programme was
unknowable after the fact as well as before it. There is now an estimate gate in
front of queueing and measured cost behind it, with the price kept separate from
the seconds so that an unagreed rate never turns into a rate of zero.

### 9. The benchmark could not fail

`voice-bench` rendered the golden set, printed numbers, and exited 0 whatever it
heard - including three seconds of audio for a ninety-second reading. A report
nobody can act on is a costume around an absent test, so expectations now live in
the golden set itself (`expect` blocks) and are checked against the bytes and the
text actually sent to the engine, with `-strict` turning a failed expectation into
exit 2. What this can judge is signal-level: truncation, silence, clipping,
runaway length, a broken normaliser. Speaker similarity against the minister still
needs a model, and the report says which of the two it measured.

## IMPLEMENTATION

### One authority for the asset lifecycle

`internal/audio/lifecycle.go` — seven statuses, `ServedStatuses()`, and a
deliberately narrow transition graph. Both the selection query and the
entitlement gate now read it, so they cannot disagree. That also closes a
vocabulary split: the schema's CHECK permitted `published`, but selection and
entitlement both demanded exactly `ready`, so a `published` asset could never be
selected or played and nothing compared the two lists.

The graph is narrow on purpose — **reaching a listener requires a human step**:

```
uploading  → processing | failed
processing → ready | qa_rejected | failed
ready      → published | archived | failed
published  → archived
failed     → processing | archived      (regenerate)
qa_rejected→ processing | archived      (re-render after a fix)
archived   → (terminal)
```

`processing → published` does not exist: it would skip approval.

### Voice rights, actually persisted

Migration `0004` adds the nine missing columns; `Create`, `Update` and
`ByVoiceID` write and read all of them. `boolInt` follows the schema's existing
`INTEGER 0/1` convention.

### Content versioning

`ContentStore.EnsureVersion` snapshots the confession's text before synthesis and
**reuses the version when the text is unchanged**, so regenerating does not
inflate history. A reviewer approves a render against the words that were spoken,
not against whatever the confession says later. `audio_assets.content_version_id`
records which text each render speaks.

### Generation requests and status

`AudioStore` gains `CreateJob` / `JobByID` / `Jobs` / `StartJob` / `RequeueJob` /
`CompleteJob` / `FailJob`. Every status change goes through one
`transitionJob`, so the lifecycle cannot be bypassed by writing the column.

- **Idempotency:** `sha256(confession ‖ variant ‖ voice ‖ language ‖ version)` in
  the `UNIQUE idempotency_key` column. A repeated request returns the existing
  job and does not reach the provider. `force` produces a distinct key on
  purpose.
- **Retries:** a failed job is requeued (`failed → queued → processing`) while
  attempts remain, then refused at `max_attempts` with 409.
- **Failures are explained:** `error_code` plus `error_message`, and a refusal on
  rights grounds is recorded on the job rather than only returned.

### QA workflow

`admin_audio_qa.go`: approve, reject, publish, archive — each with the transition
validated, an illegal move answered **409** naming the current state and what is
allowed, and the reviewer and note recorded on the asset. **A rejection requires
a note**, because a rejection with no reason cannot be acted on.

### Execution detached from the request

`context.WithoutCancel(r.Context())` keeps the request's values but drops its
cancellation, so a client disconnect no longer destroys a render the provider was
paid for. The job record makes any loss visible.

### Twelve new routes

`GET /admin/audio/jobs`, `GET /admin/audio/jobs/{id}`, and
`POST /admin/audio/{id}/{qa/approve,qa/reject,publish,archive}` — each registered
under both `/` and `/v1/`, as the route-parity test requires.

---

### Cost ceiling, and what a price means

`internal/api/voice_cost.go` estimates a batch before queueing it: characters
converted to audio-seconds at 132 wpm (or, once history exists, at the engine's
measured GPU-seconds per audio-second), then checked against
`VOICE_BATCH_GPU_BUDGET_SECONDS` (per batch, default 3600) and
`VOICE_GPU_DAILY_BUDGET_SECONDS` (per UTC day, default unlimited). A refusal is
422 with `code: "voice_budget_exceeded"`, `refused: "before_queueing"`, the
budget, the estimate, how many items would have fit, and a `next` sentence - never
a partial queue with a warning. After a render, the worker's
`X-Inference-Seconds` / `X-Worker-Seconds` are stored on the generation; a worker
that reports nothing leaves those columns NULL, and NULL stays distinct from 0 in
every aggregate. Dollars require `VOICE_GPU_SECOND_COST_USD`; unset means
"unpriced", so the response says `priced: false` and no USD figure is invented.

`GET /v1/admin/voice-metrics` (JSON, or `?format=prometheus` for `icf_voice_*`)
exposes seconds, metered vs unmetered render counts, cost micros and budget
refusals. `server/k8s/deployment-prod.yaml` carries the ceilings; the price is
left commented out on purpose.

### The benchmark gate

```
go run ./cmd/voice-bench -engine cosyvoice=$ICF_WORKER_URL -runs 2 \
  -set ../docs/voice/golden_set.json -out /tmp/bench -strict
```

Exit 0 is "every check that could run, passed"; exit 1 is "the harness could not
judge anything" (bad flags, unreachable worker); exit 2 is "audio came back and an
expectation on it failed". Keeping 1 and 2 distinct is the point: a CI box with no
worker token must not read as a pass, and must not read as a truncated reading
either. The worker-side half of the same gate is `voice-engine/tests/golden/`,
which asserts the mastering chain's signal properties with tolerances rather than
byte hashes, so it runs on a laptop with no GPU and no model weights.

## TESTING

21 new test functions across four files.

| Area | Coverage |
|---|---|
| `internal/audio/lifecycle_test.go` | vocabulary matches the migration; only ready/published served, including the empty-status case; every legal and forbidden transition; `qa_rejected → ready` refused; job lifecycle |
| `internal/store/audio_jobs_test.go` | job recorded and observable; idempotency prevents a second job; failure records why; a job cannot exist without a content version; `EnsureVersion` idempotent per text; QA approve/reject/re-render/archive; archived is terminal |
| `internal/api/audio_lifecycle_test.go` | pulled audio stops serving, for archived / qa_rejected / failed / processing; `published` is served |
| `internal/api/audio_generation_test.go` | generation records a job, enters QA, and is invisible to session building; unlicensed voice → 451 and never reaches the provider; QA transitions enforced over HTTP including 409 on overriding a rejection; repeat request is not billed twice while `force` is; **rights grant survives a round trip**; an update can withdraw the grant |

**Defect injection, all three verified:**

- Restoring `AssetStatus: "ready"` → `TestPulledAudioStopsServingInExistingSessions` fails.
- Forcing `vr.AIGenerationAllowed = false` → `TestGenerationRecordsAJobAndEntersQA` fails.
- Restoring `ON CONFLICT(id)` → `TestRepeatGenerationIsNotBilledTwice` fails.

Full suite **26 packages, 0 failures.** `make verify`: all checks passed, 0 issues.

---

## SECURITY REVIEW

- **No unauthorized voice generation:** `rights.Evaluate` is the single chokepoint
  above every adapter, `nil` licence denies, and an unlicensed voice never reaches
  a provider — asserted with `synth.calls == 0`.
- Rights writes are `voice_manager` only; generation and QA are
  `audio_producer,voice_manager`. AI grants still require a recorded attestation.
- A human rejection cannot be overridden; archived is terminal.
- Provider credentials remain server-side (§14).

## DOCUMENTATION

This file. `docs/PROJECT-STATUS.md` updated.

---

## EXIT CRITERIA

| Directive item | Status |
|---|---|
| voice registry | PASS — existed, verified |
| provider abstraction | PASS — existed, verified |
| provider adapters | **CONDITIONAL** — ElevenLabs only |
| voice rights | PASS — now actually persisted |
| generation requests | PASS — new |
| generation status | PASS — new, pollable |
| audio versioning | PASS — new |
| QA workflow | PASS — new |
| No unauthorized voice generation | PASS — gate verified, and now satisfiable |

## CONDITIONS

- **C-1** **The engine does not prefer the asset matching a confession's current
  version.** Once versions exist, a session can still select a render made from
  superseded text. Both renders are approved, so nothing is unauthorized — but
  version-aware selection belongs in the session engine (PHASE 15).
- **C-2** Only the ElevenLabs adapter exists. The schema comment names
  `google-tts | azure-tts | openai | aws-polly | human-recording`.
- **C-3** Execution is still synchronous. The job record now exists, so moving it
  to a worker is mechanical — but that move is PHASE 16 (queue/workers).
- **C-4** `voice.Backoff()` is still uncalled; the retry loop arrives with the
  worker.
- **C-5** `commercial_use` and `marketing_allowed` are now storable, but no
  surface sets them except the rights API. Admin UI is PHASE 40.

---

## Appendix — Production hardening and media intake (2026-12-10)

### Worker pools under load (`internal/voiceengine/resilience.go`)

Each GPU worker renders one request at a time and answers a second with an
immediate 503 "synthesis worker busy". The Go queue runs `QUEUE_WORKERS`
goroutines per backend replica and never knew which engine a job would hit. A
batch against a one-GPU pool therefore turned most renders into busy refusals.
Each refusal used up one of four queue attempts and counted as an
infrastructure fault, which let the orchestrator substitute a fallback engine
for a voice that was only busy. Separately, `/v1/capabilities` (called while
planning every request, including interactive ones) inherited the five-minute
synthesis timeout, so a hung worker held a listener's request for five minutes.
Nothing bounded a whole render either: primary plus fallbacks could run past
`JOB_STALE_AFTER_MINUTES`, and the stale-claim sweep would then hand it to a
second worker and render it twice.

`buildVoiceOrchestrator` now wraps every pool in a `ResilientProvider`:

| Concern | Behaviour | Setting |
|---|---|---|
| Bulkhead | at most N renders per pool from this process; extra renders wait | `VOICE_ENGINE_CONCURRENCY`, `VOICE_ENGINE_<NAME>_CONCURRENCY` |
| Busy worker | 503 + `Retry-After` (or 429) is `Error.Busy`; retried with jittered backoff inside the wait budget; never counted as a fault | `VOICE_ENGINE_BUSY_WAIT_SECONDS` (120) |
| Circuit breaker | opens after N consecutive transient/GPU faults; refuses fast (transient) while open, including at planning; one probe after the cooldown | `VOICE_ENGINE_BREAKER_THRESHOLD` (5), `VOICE_ENGINE_BREAKER_COOLDOWN_SECONDS` (30) |
| Control timeout | capabilities and health bounded separately from synthesis | `VOICE_ENGINE_CONTROL_TIMEOUT_SECONDS` (10) |
| Synthesis timeout | per-call HTTP timeout, default unchanged at 5 min | `VOICE_ENGINE_TIMEOUT_SECONDS` |
| Job deadline | one render including fallbacks; overrun is transient (queue retries) and the generation goes back to QUEUED | `VOICE_JOB_TIMEOUT_SECONDS` (720, lowered automatically below the stale threshold) |

Streams hold their slot until the body is closed, because the worker holds its
GPU for the whole stream. Content, rights, identity and caller-cancellation
errors never touch the breaker. The worker now sends `Retry-After: 1` on its
busy answer; older workers are recognised by the message.

`GET /v1/admin/voice-metrics` gains `engines` (breaker state, capacity,
in-flight, waiting, busy retries, capacity timeouts, short-circuits, breaker
openings), and the Prometheus format gains the matching `icf_voice_engine_*`
series.

### Voice from existing media

`POST /admin/voices/{id}/recordings` now also takes media the rights holder
already has, such as sermon videos, podcast episodes and broadcast files:
`.mp4 .mov .mkv .webm .mp3 .m4a .aac .ogg .opus`, alongside `.wav`/`.flac`. The
worker (`ingest.decode_media`) extracts the first audio track with ffmpeg at
48 kHz mono and refuses a file with no audio track. It records
`source_media: {container, lossy: true}` in the ingestion report, plus a
`speaker_check_note` when no verified reference clip exists. Everything after
that is the unchanged governed path: VAD → speaker check against the reference
clip (this is what keeps an interviewer, choir or congregation out) → ASR draft
→ human review with a verified transcript → frozen dataset → fine-tune or
zero-shot → evaluation gate → promotion. Each step still requires the grant's
capabilities and the source attestation. The attestation now reads "supplied by
or for the rights holder (their originals, or their own export such as YouTube
Studio), not downloaded from a platform by anyone else".

What this does not do: download from YouTube or any other platform, or promise
an identical voice. Lossy sources carry codec artefacts into training, so an
original master is still better when one exists. Whether a trained model sounds
like the minister is measured by the evaluation gate. Automated
speaker-similarity scoring still needs a licensed speaker-embedding model
(`voice-bench -scorer`), and until then a human blind test is the evidence.
