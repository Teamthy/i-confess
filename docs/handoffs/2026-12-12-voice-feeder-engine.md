# Handoff — minister voice feeder engine

**Date:** 2026-12-12 · **Branch:** `claude/project-thread-5dy4bi` · **Commits:** see the branch · **PR:** see the branch's PR

## Goal

The owner asked for a rigid "minister feeder engine" in the admin console. It should show, live, how each uploaded minister recording is being digested: upload, audio extraction, segmentation, transcription, the speaker check, sync and review. It should also show how each confession script is being rendered: which step it is on, retries happening in place, and a confidence score for every result. One minister's voice must stay consistent across many confession scripts, and a confession can be offered in several ministers' voices.

## What changed

- **Pure engine: `server/internal/voicefeeder/`** (new).
  - Fixed stage plans for intake runs and script runs, with weighted progress.
  - Confidence scoring:
    - Signals are combined with weights.
    - A signal that was not measured carries no weight and is reported as not measured.
    - Gate signals veto the whole score.
    - Less than 60% of the evidence measured caps the level at "medium".
  - The `Profile` (locked voice) type, with its fingerprint and drift explanation.
  - A WAV analyser for clipping, silence, longest pause and level.
- **Schema: `0040_voice_feeder.sql`.**
  - `voice_profiles`: versioned. One row is active per voice. Rows are superseded, never edited.
  - `voice_feeder_runs`: one row per run. Retries reuse the row, with `attempt` and `cycle` counting up.
  - `voice_feeder_events`: the log of each run.
  - Table count is now 127 and foreign keys 164. `conn_test.go` and `retention_test.go` are updated to match.
- **Store: `server/internal/store/voice_feeder.go`.** Profiles, runs, events, review stats, per-voice summaries, and coverage (newest run per confession and minister).
- **API: `server/internal/api/voice_feeder.go`.** Routes, each also under `/v1`:
  - `GET /admin/feeder/overview`
  - `GET /admin/feeder/coverage`
  - `GET /admin/feeder/runs/{id}?after=`
  - `POST /admin/feeder/runs/{id}/retry`
  - `GET /admin/voices/{id}/feeder/runs`
  - `POST /admin/voices/{id}/feeder/scripts`
  - `GET|POST /admin/voices/{id}/profile` (locking needs `voice_manager`)
- **Hooks into the existing paths.** None of them can fail those paths; feeder errors are only logged.
  - Recording upload, `enqueueIngest`, `runVoiceIngest` and segment review: `voice_intake.go`.
  - Render attempt start, failure and completion in `runVoiceGeneration`: `voice_platform.go`.
- **Script runs: new job `voice.feeder.script`.**
  - It prepares the script (safety check, word count, expected length).
  - It refuses to queue when the voice has drifted from the locked profile: a different production model, engine revision or reference, or a fallback model. The run is held instead.
  - Otherwise it queues the render through the ordinary rights-checked `queueVoiceGeneration`, using the profile's style, speed, pitch and locale.
  - After the render, it checks identity against the profile, analyses the master and scores pacing against the minister's own words-per-minute (measured from approved transcripts, or 150 by default).
  - Speaker similarity is shown as **not measured**, because it needs a licensed embedding model.
- **Live digestion progress.**
  - The worker now records per-recording progress in `ingest.py` and serves it at `GET /v1/ingest/{recording_id}/progress` in `server.py`.
  - The API polls it while the synchronous ingest runs (`WorkerClient.IngestProgress`, every 2 s).
  - With several worker replicas, a poll can land on another replica. It then gets 404, and the log says live progress is unavailable.
- **Admin UI.**
  - New page `web/app/admin/feeder/page.tsx` and component `web/components/feeder-engine.tsx`.
  - One nav line added in `web/app/admin/layout.tsx`, and a `fdr-*` CSS block added before the responsive pass in `globals.css`.
  - Views:
    - Ministers, with drift warnings.
    - Scripts and Digestion tables. Each row has stage, progress, status, attempt and confidence, and opens a detail view with the stage rail, the confidence breakdown, a live log and "Retry in place".
    - The Voice profile view: lock, re-lock and history.
    - A Coverage matrix of confessions by minister.
- `contracts/openapi.json` and `design/routes.json` are regenerated.

## Verification

- **Go (1.26.12, PostgreSQL 16, Redis):**
  - `go test -race ./...` passed in every package.
  - After the last edits, the affected packages were re-run: `voicefeeder`, `store`, `db`, and `api` with `-run 'OpenAPI|RouteExport|Feeder|Intake'`. All pass.
  - golangci-lint v2.13 (built with Go 1.26) with `--new-from-merge-base=main`: 0 issues. gofmt is clean.
- **New tests:**
  - `voicefeeder_test.go`: progress, combining signals, vetoes, drift, pacing, hash coverage, WAV analysis.
  - `voice_feeder_test.go`:
    - Live intake progress, then a busy worker retried in place, then review progress, then completion, then a manual retry as cycle 2 on the same row.
    - A recording whose licence forbids processing is held.
    - Scripts: 409 without a profile. A transient render failure is retried in place. A repeated script shares one render. Drift after a new promotion holds the run. Re-locking and retrying renders with v2.
    - Unsafe or empty scripts are refused.
- **Worker:** 93/93 pytest pass, including 2 new progress tests.
- **Web:**
  - `tsc --noEmit` passes. eslint reports 0 errors and no warnings in the new files.
  - `design/test_design.py` and `design/test_ia.py` pass.
- **Screenshots:**
  - Taken in `next dev` with Playwright. API responses were captured from the real Go handlers in the test harness and served through route interception.
  - No console errors after fixing a duplicate-log-key bug.
  - Copies are in project files `voice-feeder/`.
- **Not run:** no real GPU or intake worker, and no staging. The live-progress poll was tested against a fake worker and the Python unit tests only.

## Open items

- A render's confidence is only as good as its signals. Per-render speaker similarity still needs a licensed speaker-embedding model, which is the same blocker as before.
- Listener-side choice of minister per confession: the data model already supports it (`audio_assets` is keyed by content and voice, and coverage shows the pairs). The app's picker and publishing feeder renders into `audio_assets` after QA are not built here.
- With identical inputs, a script retried in place returns the cached render. That is how the voice stays consistent. A re-render happens only when an input changes, such as a new profile or a pronunciation fix.
- Another thread is building the admin console shell. Its edits to `layout.tsx` may conflict with the one nav line added here; it is trivial to resolve.

## Picking it up

On staging with a real intake worker, upload a sermon and watch `/admin/feeder` Digestion. Then lock a profile and feed 3 catalogue confessions. Check the stage timings and the pacing baseline against real renders.

## Update: merged main (PRs #129, #130)

- Merged origin/main into the branch (no rebase, no force-push). Conflicts resolved: router.go keeps both
  `registerVoiceFeederRoutes` and `registerAdminConsoleRoutes`; admin layout now uses main's `AdminShell`;
  `/admin/feeder` keeps the real feeder page and the `slot` placeholder entry was dropped from `web/lib/admin-nav.ts`;
  `contracts/openapi.json` and `design/routes.json` regenerated.
- Re-ran: `go vet`, `go test -race ./...` (all ok), golangci-lint (0 issues), gofmt, web typecheck/eslint/build,
  design generate --check, test_design, test_ia. All passed.
- PR #132 (subscriptions) also adds migration 0040; it will renumber after this PR merges.
