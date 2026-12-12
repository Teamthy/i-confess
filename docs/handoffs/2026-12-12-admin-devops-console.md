# Handoff — Admin and DevOps console

**Date:** 2026-12-12 · **Branch:** `claude/project-thread-64yy11` · **PR:** see branch

## Goal

Build a solid admin console shell and DevOps views, restyle admin to the
current wireframe look (navy kept), leave clean slots for the subscription,
minister feeder and Bible engines being built in parallel, and fix the admin
gaps found on the way (notably: no way to use 2FA on the web, so the console
could not be reached once 2FA mattered).

## What changed

**Admin 2FA, end to end**
- Server: a session is MFA-verified only when an enrolled factor was satisfied,
  when `ADMIN_MFA_REQUIRED` is on (default everywhere except development/test).
  Before, an admin with no factor got a "verified" session, so admin 2FA was
  never actually required. `issueToken` (`handlers_auth.go`), `social.go`,
  `config.go`, `cmd/server/main.go`. Login now returns `mfa_verified` and, for
  an admin without a factor, `mfa_enrolment_required`.
- Web: sign-in has a code step (`components/auth.tsx`); new Settings > Security
  page enrols 2FA, shows recovery codes, turns it off
  (`components/security-settings.tsx`). An admin without 2FA is sent there
  after sign-in, then signs in again with a code (enrolling never upgrades the
  old session, by design).
- Web bug fixed: a 5xx at sign-in matched the "couldn't reach the service"
  text and opened a fake local demo session. Only status 0 does that now.

**API (`server/internal/api/admin_console.go`)**
- `GET /admin/me` (any user): role, permissions, 2FA state, and `access`
  (`granted | no_role | mfa_enrol | mfa_signin`) with the reason. Replaces the
  console's old trick of searching the user list for its own email.
- `GET /admin/ops/overview` (super_admin, auditor): build identity, process,
  dependency checks, queue counts + last 20 failed/parked jobs, last 50 server
  errors (new in-memory ring fed by `logRequests`), latency, cache, rate-limit
  rules and backend, counters, flags.
- `GET /admin/ops/flags`, `PUT /admin/ops/flags/{key}` (write super_admin,
  audited; applies on restart, shown as pending).
- Build stamping: Dockerfile build args + `-ldflags -X`, passed by
  `publish.yml`; falls back to env and Go's VCS stamp.
- `adminListUsers` now logs its error (a single unreproduced 500 was seen).

**Web console**
- `web/lib/admin-nav.ts`: one registry for sidebar, overview tiles and slots,
  with per-section roles mirroring the server.
- `components/admin-shell.tsx`: sidebar (active state, role-filtered, phone
  drawer), top bar with role and 2FA badge, shared `/admin/me` context.
- `AdminGate` rewritten around `/admin/me` with one clear state per refusal.
- `components/admin-ops.tsx`: Service status, Feature flags, Rate limits,
  role-aware overview (non-super admins see their sections), `AdminSlot`.
- Slots: `/admin/feeder`, `/admin/subscriptions`. Redirects: `/admin/system` →
  `/admin/ops`, `/admin/super` → `/admin`, `/admin/billing` → `/admin/pricing`.
- Audio page called a non-existent `GET /admin/audio`; now reads
  `/admin/audio/jobs`. Emoji headings and a "Total users = categories"
  fallback removed from the overview.
- Wireframe CSS pass at the end of `globals.css` (old ≤900px admin block
  replaced). Docs: `docs/ADMIN_CONSOLE.md`, `docs/PLATFORM_SERVICES.md`.

## Verification

- `make test` (PostgreSQL 16 + Redis locally): all packages pass, including new
  `admin_console_test.go` (full enrol → re-sign-in path with the requirement
  on, dev behaviour with it off, `/admin/me` for a listener, ops overview,
  flags write/validation, auditor read-only, error ring).
- `go vet ./...` clean. `make lint` did not run: the installed golangci-lint is
  built with Go 1.25 and refuses the 1.26 module. CI ran it and flagged one prealloc in `dependencyChecks`, fixed in a follow-up commit.
- `contracts/openapi.json` and `design/routes.json` regenerated;
  `design/test_ia.py` and `design/test_design.py` pass.
- Web: `tsc --noEmit` clean, `eslint .` 0 errors / 120 warnings (unchanged),
  `next build` succeeds.
- Walked in Chromium against the real Go server (`ENV=development`,
  `ADMIN_MFA_REQUIRED=true`): sign-in → sent to Security → enrol with a real
  TOTP → recovery codes → `/admin` refuses the old session → sign in with code
  → console. Screenshots in project files `admin-console/` (the 9000% cache
  figure in `7-ops.png` was a display bug fixed after the shot).
- Not verified: staging/production, Docker image build with the new args (CI
  builds it), mobile app (unchanged; it already had a code step).

## Open items

- Deploying this to production means every existing admin must turn on 2FA and
  sign in with a code before admin routes work. Set `ADMIN_MFA_REQUIRED=false`
  only as a temporary escape hatch.
- No QR code on the enrolment page (the web app has no QR dependency); it shows
  an `otpauth://` link and the grouped setup key.
- DevOps numbers are per instance; a cross-replica view needs Prometheus.
- Flag partial rollouts are stored but served off (no rollout engine yet).
- Web still has no account deletion (mobile does); out of scope here.

## Picking it up

Engine threads: read `docs/ADMIN_CONSOLE.md`, then replace `<AdminSlot/>` in
`web/app/admin/feeder/page.tsx` or `web/app/admin/subscriptions/page.tsx` and
drop the entry's `slot` field in `web/lib/admin-nav.ts`.
