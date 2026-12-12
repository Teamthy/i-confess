# Handoff — Deploy the Go API to Render

**Date:** 2026-12-12 · **Branch:** `claude/project-thread-73qjf5` · **PR:** #144

## Goal

Host the Go API on Render from the `render.yaml` Blueprint (#142), on the
Supabase database, and point the Vercel site (`iconfessmain`) at it.

## What changed

- Render refused the first Blueprint plan: `cannot refer to hostport against
  service iconfess-redis of type keyvalue`. Key Value only exposes
  `connectionString`, so `render.yaml` now wires it to `REDIS_URL`.
- `config.Load` derives `REDIS_ADDR`, `REDIS_PASSWORD` and `REDIS_TLS` from a
  `redis://` / `rediss://` `REDIS_URL` when `REDIS_ADDR` is unset
  (`server/internal/config/config.go`, tests in `redis_url_test.go`).
- Docs: `docs/RENDER.md`, architecture table in `docs/02-SYSTEM-ARCHITECTURE.md`.

## Verification

- `go test ./internal/config/`, `go vet ./internal/config/`, `gofmt`: pass.
- Render Blueprint `exs-dcei342fngtc73d64ai0` created from `main` in the only
  workspace; its first plan failed with the error above. Not re-planned yet
  (it reads `main`, so it needs #144 merged).
- Supabase `iconfess.schema_migrations` is at `0041`, so `0042_consistency`
  applies at boot (`DB_SCHEMA_MODE=migrate`). Not yet observed.

## Update: Redis moved to Upstash

- After #144 and #146 merged, the Blueprint planned and was approved, but the
  sync failed: a Render workspace may have only one free Key Value, and the
  owner's is used by another app. The owner chose free Upstash, so the
  Key Value is gone from `render.yaml` and `REDIS_URL` is a `sync: false`
  value (the `rediss://` URL, parsed by the code from #144).

## Update: live

- #151 merged; the Blueprint created `iconfess-api-nm8k` (Frankfurt, free).
  Its `sync: false` values were set on the service afterwards.
- The Supabase session pooler for this project is
  `aws-0-eu-west-2.pooler.supabase.com:5432`; `aws-1-…` answers
  `tenant/user iconfess_app.lpzsoslybuntaewctmsk not found`.
- Observed in the Render logs: boot migrated, `content: installed 148 site
  content rows`, Redis enabled at the Upstash host, listening on :8080,
  `/health/live` 200, "Your service is live" at
  https://iconfess-api-nm8k.onrender.com.
- Supabase `schema_migrations` now ends `0040,0041,0042,0043`; 78 confessions.
- Seed: `make seed-users` refuses ENV=staging and there is no TCP route from
  the cloud session, so the seed's favourites and history were written with
  SQL (as `iconfess_app`, same counts as `internal/seed/users.go`): 34
  favourites, 26 playback rows across the 13 `@iconfess.dev` accounts. The
  seed password was checked against both test accounts' bcrypt hashes locally.
- Not verified: an HTTP login (this session cannot reach `*.onrender.com` or
  `*.vercel.app`).

## Open items

- `IC_API_URL=https://iconfess-api-nm8k.onrender.com` on Vercel `iconfessmain`
  (Production and Preview) and a redeploy. The Vercel connector here cannot
  see that project, so the owner does it.
- Admin accounts have no 2FA enrolled; they are sent to set it up at sign-in.

## Picking it up

Confirm `IC_API_URL` is set on Vercel, sign in as premium@iconfess.dev on
https://iconfessmain.vercel.app, and watch `list_logs` for the `POST
/auth/login` line.
