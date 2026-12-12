# Handoff — media upload system + Voice Studio restyle

**Date:** 2026-12-12 · **Branch:** `claude/project-thread-rzvf81` · **PR:** https://github.com/Teamthy/i-confess/pull/164

## Goal

Fix the broken admin Minister voices "Rights terms" screen (overlapping checkboxes)
and build a proper media upload system: formats, direct multipart uploads,
progress UI, processing queue with retries, transcoding, checksums, signed
delivery, R2 behind a config switch, wired into Voice Studio intake and the feeder.

## What changed

- **Rights screen cause:** `.adm-check` in `web/app/globals.css` is an 18px tick-box
  style; Voice Studio put it on the `<label>`s, squashing each label to 18px.
  New namespaced form styles in `web/app/admin/admin-forms.css` (`.vs-*`, `.mu-*`);
  `web/components/voice-studio.tsx` rebuilt with labelled fields, grouped
  capabilities (select all / clear per group), status facts, evaluation tags.
  Magenta dots from the owner's screenshot were not reproduced (likely a browser extension).
- **Uploads:** `server/internal/storage/multipart.go` (S3/R2 presigned parts; local
  stand-in at signed `PUT /media/_uploads/{id}/{part}`), `server/internal/mediaupload/`
  (format rules, magic-byte sniffing, verify/probe/transcode pipeline via ffmpeg),
  `server/internal/store/media_uploads.go` + migration `0047_media_uploads.sql`,
  API `server/internal/api/media_uploads.go` (`/admin/media/*`, job `media.process`,
  15-min sweeper for abandoned uploads). Routes answer 503 until `SetMediaUploads` runs.
- **Voice tie-in:** a voice recording upload re-checks rights, creates the recording
  and starts a feeder run (held when `VOICE_WORKER_URL` is unset). Rights documents
  are now uploaded files with server-computed SHA-256 (`GET /admin/voices/{id}/rights-documents`).
- **Web:** `web/components/media-uploader.tsx` (resumable engine: 4 parallel parts,
  retries, pause/resume/cancel), `media-library.tsx`, page `/admin/media`, nav entry.
- `server/Dockerfile` installs ffmpeg. `docs/MEDIA-UPLOADS.md` has formats, flow and the owner's R2 checklist.
- Migration renumbered to 0047 because main took 0045 and PR #160 takes 0046. Table/FK counts 138/171.

## Verification

- `go vet ./...`, gofmt clean; `go test` for api, db, storage, mediaupload, store pass
  after merging main (Postgres 16 + Redis locally). Earlier full `go test ./...` run: only
  api failed (route matrix nil handler, stale openapi/routes), all fixed and re-run.
- `npx tsc --noEmit` clean; `design/test_ia.py` passes.
- Manual: local API (ENV=development, local storage) + Next dev, Playwright as super admin:
  rights PDF filed with SHA, sermon.mp4 uploaded → recording created → feeder run held
  ("no intake worker"); /admin/media WAV upload → probe + loudnorm AAC copy → ready;
  fake WAV rejected; content_admin refused voice uploads. Screens: project files `media-uploads/`.
- CI golangci-lint flagged goimports grouping (3 files) and two prealloc hints; fixed in a follow-up commit.
- **Not run:** golangci-lint (local binary built with Go 1.25, can't load 1.26 config; CI runs it),
  `next build`, real R2 (no bucket/credentials), Render/Vercel.

## Open items

- Owner must create the R2 bucket, CORS (ExposeHeaders ETag), lifecycle rule, API token,
  then set Render env (`STORAGE_PROVIDER=s3`, `S3_*`) — see docs/MEDIA-UPLOADS.md.
  On `STORAGE_PROVIDER=local` (current Render), uploads go through the API and are lost on redeploy.
- Processed audio is not yet published into `audio_assets` automatically.
- Browser SHA-256 pre-check only for files ≤256 MB; larger files rely on the server checksum.

## Picking it up

Watch CI on the PR; once R2 exists, upload one file on staging and confirm direct mode.
