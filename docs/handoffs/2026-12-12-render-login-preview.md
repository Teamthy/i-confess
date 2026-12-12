# Handoff — API on Render as a login preview

**Date:** 2026-12-12 · **Branch:** `claude/project-thread-d8o2h0` · **PR:** see branch

## Goal

Get real sign-in working on the Vercel site by deploying the Go API on Render
against the Supabase database. The owner chose a "login preview first" over
setting up R2 media and Postmark email now.

## What changed

- `server/internal/config/config.go`: `STAGING_PREVIEW=true` (ENV=staging
  only, refused elsewhere) allows `STORAGE_PROVIDER=local` and
  `EMAIL_PROVIDER=log`. All other staging checks still apply.
- Bug fix: `REDIS_TLS` was documented and used by the Redis clients but never
  loaded from the environment, so TLS-only Redis (Upstash) could not connect.
- `server/cmd/server/main.go`: loud boot warning when the preview is on.
- Tests in `internal/config/security_defaults_test.go` for both.
- `render.yaml`: Blueprint for `iconfess-api` (Docker, Frankfurt, free) and a
  free Render Key Value `iconfess-redis` wired to `REDIS_ADDR`.
- `docs/RENDER.md`: what the preview relaxes, first deploy steps, moving to
  the full setup.

## Verification

- `go build ./...`, `go vet ./internal/config ./cmd/server`,
  `go test ./internal/config ./internal/ratelimit`: pass.
- Not run: a Render deploy (the Render connector's tools weren't loaded in
  this session), the full DB-backed Go suite (left to CI), `TRUSTED_PROXY_HOPS`
  against Render's real X-Forwarded-For.

## Open items

- Owner applies the Blueprint, enters `DATABASE_URL` (Supabase session pooler,
  values in project file supabase/connection.md) and `PUBLIC_BASE_URL`, then sets
  `IC_API_URL` on Vercel project iconfessmain and redeploys.
- Free plan sleeps after 15 minutes; first request after that may hit the web
  form's 15 s timeout.

## Picking it up

Check `/health/ready` on the Render service, then log in with a seed account.
