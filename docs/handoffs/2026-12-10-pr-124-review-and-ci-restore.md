# Handoff — PR #124: whole-repo review, CI restore, review fixes

**Date:** 2026-12-10 · **Branch:** `claude/project-thread-3ryort` · **Commits:** `9171916`…`60ad252` (+ this) · **PR:** https://github.com/Teamthy/i-confess/pull/124

## Goal

Review everything built so far and fix what is not done well. The audio
system / voice orchestrator is owned by a separate thread and was not touched
here (no edits under `voice-engine/`, `server/internal/voice*`, audio code or
web player/sound code). Web UI files are owned by the redesign thread
(`claude/project-thread-49evrt`); only `web/eslint.config.mjs` and
`web/package*.json` were changed.

## What changed

- **CI was not running at all since PR #120 (2026-12-03).** Its DIAG commits
  dedented the Test step, making `ci.yml` invalid YAML; GitHub ran no checks on
  main or on PRs (#119, #122 merged unchecked). Restored `go test -race ./...`.
- Two tests that were failing under it: `TestE2EStagingCriticalPath` read
  `id` from `GET /me` (it is `user.id`); `TestPostgresSchemaLoads` was set
  to 129/165 by hand in #120, real schema is 124 tables / 160 FKs.
- **Rate-limit bypass:** `clientIP` used the leftmost `X-Forwarded-For`
  entry, which the client controls, and every per-IP auth limit keys on it.
  Now trusted only from private/loopback peers, entry chosen by
  `TRUSTED_PROXY_HOPS` (default 1). `server/internal/api/handlers_auth.go`.
- **CORS** reflected any origin with `Allow-Credentials: true`. Production now
  admits only `PUBLIC_BASE_URL` + `CORS_ALLOWED_ORIGINS`; no credentials
  header. `security_headers.go`, `config.go`, `cmd/server/main.go`.
- `RequirePermission` / `RequireAnyPermission` now require an MFA-verified
  session like `RequireRoleWithSessions` (unused by routes today).
- Web lint: `eslint-plugin-react-hooks` installed (disable comments referred
  to it, rules never ran); debt moved to warnings; 0 errors; `|| true`
  removed so lint blocks.
- `trivy-action@master` pinned to the v0.36.0 commit in `ci.yml` and
  `publish.yml` (CVE-2026-33634 tag hijack). `publish.yml` now scans before
  pushing instead of after.
- **Feature flags never loaded.** \`featureflags.NewDBStore\` scanned the
  nullable \`min_version\` into a string; every seeded row is NULL, so every
  row failed and was silently skipped and all flags read as disabled. Fixed
  with \`sql.NullString\` and a log line. \`TestDBStoreLoadsSeedFlags\` used a
  hard-coded passwordless DSN on the shared database (skips in CI, passes or
  fails locally by accident); it now uses \`dbtest.New\` and fails without the
  fix. No handler reads the flag store yet, so no user-visible effect today.
  Reported by the voice orchestrator thread.
- Docs: new env vars in `docs/PLATFORM_SERVICES.md`; its stale "still
  outstanding" list corrected.

## Verification

- Go 1.26.0 (auto toolchain), PostgreSQL 16, Redis 7: `go test -race ./...`
  all packages pass; `go vet` and `gofmt -l` clean. New tests:
  `TestClientIPIgnoresSpoofedForwardedFor`, `TestCORSOnlyAdmitsListedOriginsInProduction`.
- Web: `npm ci`, typecheck, transcript/sound/safe-next tests, `next build`
  pass; `eslint .` 0 errors, 120 warnings.
- Not run locally: golangci-lint, govulncheck, Flutter, Dart, docker/trivy,
  `publish.yml` (runs only on a tag; the build→scan→push order is untested).
  CI on PR #124 covers all but publish.

## Open items

- **Owner:** enable branch protection on `main` requiring the CI checks.
  The token here cannot (404/403). Without it this outage can recur.
- **Owner:** confirm production has exactly one proxy hop (ingress-nginx
  behind an L4 load balancer). If there is a CDN/L7 LB in front too, set
  `TRUSTED_PROXY_HOPS=2`, or all users share one rate-limit bucket.
- 19 open dependabot PRs; several were red only because of the broken CI.
  Re-run after #124 merges (merge main into each, or let dependabot rebase).
- Still open from earlier: never deployed to staging; Bible not loaded in any
  environment; repo is public; decisions on breached-password source,
  /voice-sessions, PRIVACY.md legal review, voice licensing, Partners/Family.
- Web: no CSP on the Next.js app while the bearer token sits in localStorage
  (`ic_token`); `next.config` still has `eslint.ignoreDuringBuilds`.

## Picking it up

Merge #124 once its checks are green, enable branch protection, then rebase
the dependabot PRs onto main and triage which still fail.
