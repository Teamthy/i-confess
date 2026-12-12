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

## Open items

- After #144 merges: `plan_blueprint`, then approve with `DATABASE_URL`
  (Supabase session pooler, port 5432, from the project file
  `supabase/connection.md`; never in the repo) and `PUBLIC_BASE_URL`.
- The Vercel connector cannot see project `iconfessmain` (only `foray-web`), so
  `IC_API_URL` must be set by the owner or after access is granted.
- Every `iconfessmain` Production deploy since 2026-12-10 has failed while
  Previews of the same commits pass; the build logs were not readable from here.

## Picking it up

Check whether #144 is merged, then re-plan the Blueprint and read
`list_logs` for the first boot (migration 0042, Redis, DB connection).
