# Handoff — Load the Bible into production

**Date:** 2026-12-12 · **Branch:** `claude/project-thread-3xmb2c` · **PR:** see branch

## Goal

The live Bible page said "No approved translation". Find out why and load the
20 registry translations into the Supabase database behind the Render API.

## What changed

- Cause: the live database had 0 rows in `bible_versions` and 0 verses; the
  importer had never run there. "Approved" in code is `status='active'` plus
  `api_exposure_allowed` (`internal/api/bible.go`), which the importer writes
  from the registry. No admin approval was missing.
- A Render cron job could not be created (workspace has no payment card), so
  the owner chose loading from the free API service: `BIBLE_LOAD_ON_BOOT`
  makes the server run `iconfess-bible-import fetch/verify/load` per
  translation in the background, skipping loaded ones, and keeps the free
  instance awake via `RENDER_EXTERNAL_URL`. Files:
  `server/cmd/server/bible_boot_load.go` (+ test), `cmd/server/main.go`,
  `docs/RENDER.md` ("Loading the Bible").

## Verification

- `go build ./...`, `go vet ./cmd/server`, `go test ./cmd/server -run TestBibleBootSelection`: pass.
- Local end-to-end against a scratch PostgreSQL 16: server with
  `BIBLE_LOAD_ON_BOOT=kjv,web` loaded 31102 + 31098 verses and
  `/v1/bible/translations` listed both. ebible.org sources (yoruba, igbo,
  hausa, kiswahili, lsg, ...) were not tested here: the sandbox cannot reach
  ebible.org.
- Production result: see Open items (filled in after the deploy, if run).

## Open items

- After merge and deploy, read the `bible-boot-load:` lines in the Render logs;
  remove `BIBLE_LOAD_ON_BOOT` when `failed=[]`.
- Any checksum mismatch means upstream changed a file: review and re-pin.

## Picking it up

Check `select count(*) from iconfess.bible_verses` on Supabase and the Render
logs for `bible-boot-load: done`.
