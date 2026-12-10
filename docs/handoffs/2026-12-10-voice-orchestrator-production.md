# Handoff — voice orchestrator production hardening and media intake

**Date:** 2026-12-10 · **Branch:** `claude/project-thread-mgatdf` · **Commits:** `28aac8e`…(this commit) · **PR:** see the branch's PR

## Goal

Make the audio system and voice orchestrator production ready, building on the existing design (docs/14). Also, at the owner's request, let admins build a minister's voice from media the minister already has (sermon videos, podcasts), not only studio WAV/FLAC.

## What changed

- **Worker pools under load.** `internal/voiceengine/resilience.go` (new) wraps every pool in `buildVoiceOrchestrator`. It adds:
  - a per-pool concurrency limit, with waiting instead of busy refusals
  - a bounded retry when the worker says it is busy (busy never counts as a fault)
  - a circuit breaker with a half-open probe
  - a 10 s timeout on capabilities and health calls

  Before this, a one-GPU pool turned a batch into busy refusals. Those burned queue attempts and triggered engine fallback. A hung worker held interactive requests for 5 minutes.
- **Job deadline.** `runVoiceGeneration` bounds the render, all fallbacks included, with `VOICE_JOB_TIMEOUT_SECONDS`. The value is lowered automatically below `JOB_STALE_AFTER_MINUTES`, so a slow render is never reclaimed and rendered twice. An overrun is transient and goes back to the queue.
- **Busy signal.** The worker's busy 503 now carries `Retry-After: 1` (`voice-engine/icf_worker/server.py`). Go decodes it as `Error.Busy` (`http_provider.go`). Older workers are recognised by the message.
- **Nil-result guard.** A provider that returns `(nil, nil)` is now an error, not a panic (`orchestrator.go`).
- **Metrics.** `/v1/admin/voice-metrics` returns `engines`, and the Prometheus output adds `icf_voice_engine_*` series.
- **Config.** New `VOICE_ENGINE_*` and `VOICE_JOB_TIMEOUT_SECONDS` settings, documented in `server/k8s/deployment-prod.yaml` and in docs/14's appendix.
- **Media intake.**
  - The API accepts mp4/mov/mkv/webm/mp3/m4a/aac/ogg/opus (`voice_intake.go`).
  - The worker extracts the first audio track with ffmpeg (`ingest.decode_media`), refuses files with no audio track, and flags the source as lossy in the report.
  - The speaker check against the reference clip still runs.
  - The admin console upload (`web/components/voice-studio.tsx`) accepts the new formats. The report column shows the lossy-source flag and the speaker note.
  - The source attestation is still required. Its wording now allows the rights holder's own exports, for example from YouTube Studio.
- Fixed an existing eslint error (unused catch binding) in `voice-studio.tsx`.
- Owner decision, 2026-12-10: keep `/voice-sessions` as is, unused, for later.

## Verification

- **Go 1.26.0 with PostgreSQL 16 and Redis:**
  - `go build`, `go vet` and golangci-lint v2.13 all pass (0 issues).
  - `go test -race ./...`: every package passes except 3 tests that also fail on `main`. `TestE2EStagingCriticalPath` and `TestPostgresSchemaLoads` are fixed by PR #124 from the review thread. `TestDBStoreLoadsSeedFlags` also fails on a clean `main` checkout; it was not investigated here.
  - New tests:
    - `resilience_test.go`: busy retry, budget exhaustion, bulkhead, breaker open/fast-fail/probe/reopen, non-faults, control timeout, stream slot release, busy decoding, nil result
    - `voice_resilience_test.go`: a busy worker completes on attempt 1 through the real queue path and shows in metrics; a job deadline leaves the render QUEUED
    - `TestIntakeAcceptsRightsHolderMedia`
    - `TestVoiceJobTimeoutStaysBelowStaleThreshold`
- **Worker (Python 3.13 venv):**
  - 91/91 tests pass.
  - New tests: real mp3/m4a/mp4 files encoded with ffmpeg are ingested, and the other speaker is still flagged; a video with no audio track is refused.
- **Web:** `tsc --noEmit` passes. eslint on `voice-studio.tsx` reports 0 errors and 1 existing warning.
- **Not run:**
  - No real GPU worker or engine weights here, and no staging. The pool settings need tuning against real replica counts.
  - CI is broken on `main` until PR #124 merges, so a green PR before then means nothing.

## Open items

- Minister-voice licensing and `production_allowed: false` in `docs/model_licenses.json` are still release blockers. They are legal decisions, not code.
- Automated speaker-similarity scoring needs a licensed speaker-embedding model (`voice-bench -scorer`). Until then, "sounds like the minister" is decided by the blind test.
- Set `VOICE_ENGINE_CONCURRENCY` to ceil(GPU worker replicas ÷ backend replicas) at deploy time.
- `TestDBStoreLoadsSeedFlags` fails on `main`; it belongs to the review thread.

## Picking it up

After PR #124 merges, merge `main` into this branch and confirm CI is green. Then run one render on staging with a real worker and check `/v1/admin/voice-metrics` `engines`.
