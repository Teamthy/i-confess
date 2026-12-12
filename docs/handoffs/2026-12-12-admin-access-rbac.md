# Handoff — Admin access and RBAC hardening

**Date:** 2026-12-12 · **Branch:** `claude/project-thread-0effzt` · **Commits:** see PR · **PR:** https://github.com/Teamthy/i-confess/pull/143

## Goal

The owner signed in as `super-admin@iconfess.dev` and landed in the listener
app instead of the admin console. Find out why, make each admin role land in
its console with the right sections, and audit authentication, authorization
and RBAC end to end.

## Cause

Not the data: on Supabase every seed account holds the expected role
(checked with a read-only query). The web app never learned the role. The
login response carried no role, `signIn` always sent people to `?next=` or
`/app`, and the listener app had no link to `/admin`. So every admin landed in
`/app` and could only reach the console by typing the URL.

## What changed

- Landing: `POST /auth/login` and `GET /me` return `admin_role` beside `user`
  (routing hint only). `web/lib/auth-client.ts` `landingFor` sends admins to
  `/admin` unless `?next=` says otherwise; `components/auth.tsx` uses it (one
  line, no UI change). `lib/auth-context.tsx` re-reads `/me` when a stored
  session is restored (picks up role changes; a 401 clears the session).
  `components/app.tsx`: "Admin console" link in the sidebar and on Profile
  for admins.
- One source of truth for route roles: admin routes in `router.go`,
  `voice_platform.go`, `voice_intake.go` no longer pass role wrappers; the
  declared level is enforced. `routetable.go` panics at startup if a
  role-level route passes a wrapper or names an unknown role. Drift this
  removed: subscriptions documented support_admin but also admitted
  analytics_admin; moderation appeals and confession QA admitted more roles
  than declared; legacy role `admin` was admitted on content/moderation/user
  routes (no account holds it on Supabase). After merging main, the new
  consistency-engine admin routes (PR #141) had the same drift (declared
  support_admin, wrapper also admitted analytics/content admin); their levels
  now name all three readers, matching the console nav.
- Role fixes (server levels + `web/lib/admin-nav.ts`): Bible editorial routes
  (plans, verse of the day, cross-references, audio, rights, catalog sync)
  were super-admin only although the console shows Bible to bible_admin; now
  bible_admin (content_admin drafts, theological_reviewer reviews). auditor
  and analytics_admin read the audit log and ops pages; analytics_admin reads
  security, stats, queue, metrics, system health, plans and subscribers.
  v1 `users/admins` and `users/status` match their unversioned twins.
- `internal/seed/seed.go`: first-boot demo `admin@` (super admin) and `demo@`
  get random passwords printed once, not fixed strings in the public repo.
- `ratelimit.TokenRedeem` (10 per 10 min per IP) on verify-email and
  reset-password (both prefixes); they had no limit.
- Tests: `admin_role_matrix_test.go` (every built-in role × every role-level
  route = 1,410 pairs must match the declared level; wrapper and unknown-role
  guards; login/me `admin_role`). `web/tests/landing.test.cjs` +
  `npm run test:landing` (added to CI). `design/routes.json` regenerated.
  Docs: `docs/ADMIN_CONSOLE.md` (Access and roles), `docs/SEED_USERS.md`.

## Verification

- Local PG16 + Redis: `gofmt -l` clean, `go vet ./...` clean,
  `go test ./... -count=1` all packages pass. `make routes` regenerated.
- Web: `npx tsc --noEmit` clean, eslint on changed files 0 errors (existing
  warnings only), `npm run test:landing` 4/4.
- End to end locally (API ENV=development on a fresh local DB, `seed-users`,
  `next dev`, Playwright): super-admin lands on `/admin` with all 19
  sections; moderator lands on `/admin` with Overview + Moderation; free user
  lands on `/app` with no admin link; super-admin with `?next=/app` sees the
  "Admin console" link. Screenshots: project files `admin-access/`.
- Not run: `golangci-lint` (installed binary built with Go 1.25, module needs
  1.26); `go test -race` (CI runs it); nothing against Supabase (no TCP route
  from the session); the production 2FA path in a browser.

## Open items

- With `ADMIN_MFA_REQUIRED` on (default outside dev/test) the Supabase seed
  admins have no 2FA enrolled, so sign-in sends them to
  `/app/settings/security?next=/admin` to enrol, then sign in again with a
  code. That page is inside the listener app shell, which can look like "the
  user portal" again. Consider an admin-branded enrolment page.
- Custom roles created under /admin/rbac show in `/admin/me` but grant no
  server access: routes check only the single `admin_users.role`.
- Routes check role names, not the permission model in `auth/rbac.go`.
  Moving levels to permissions (`RequirePermission`) is the next step; the
  matrix test makes that refactor safe.
- Tokens live in localStorage (XSS exposure); no Content-Security-Policy
  header in `web/next.config.mjs`. Moving to an httpOnly cookie needs CSRF
  protection added at the same time.

## Picking it up

Merge the PR, then sign in on the deployed web app as super-admin: expect the
2FA enrolment page first (see above), then the console.
