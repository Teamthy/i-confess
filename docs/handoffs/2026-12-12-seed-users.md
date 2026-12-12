# Handoff — seed users for logging in

**Date:** 2026-12-12 · **Branch:** `claude/project-thread-1bx6d4` · **Commits:** see the branch · **PR:** see the branch's PR

## Goal

The owner asked for seed users and the credentials to sign in with. The repo is
public, so no password may be committed.

## What changed

- **New command `server/cmd/seed-users`, make target `make seed-users`.**
  - Creates or resets 13 accounts at `@iconfess.dev`: `free@`, `premium@`, and one
    admin per system role in `auth.SystemRoles` (legacy `admin` left out).
  - Passwords are random per run (20 chars, policy-checked) or `SEED_PASSWORD`
    for all. Printed once; `-out FILE` writes a 0600 copy (`.seed-logins*.txt`
    is git-ignored).
  - Re-running resets: new password, sessions revoked, status active, history
    rebuilt. No duplicates.
  - Sample data: verified email, 3 category interests, favourites, one
    completed play per day ending now (premium 12-day streak, free 3, admins 1).
    Premium is an `active` subscription row with no expiry.
  - `-with-2fa` enrols a real TOTP factor for every admin, encrypted with the
    API's `JWT_SECRET`, and prints secret, otpauth link and recovery codes.
    Without it, the seeded admins' factor is removed. No 2FA bypass was added.
  - Refuses any `ENV` other than development/test (empty counts as development).
- **Logic in `server/internal/seed/users.go`**, tests in `users_test.go`.
- Docs: `docs/SEED_USERS.md`, a README pointer, the Makefile target.

## Verification

- `go build ./...`, `go vet ./...`: pass.
- `go test ./internal/seed/ -count=1` against local PostgreSQL 16: pass
  (includes a two-run integration test: password, role, plan, history, 2FA
  decrypt and code, reset on re-run, no duplicates).
- Manual, against a locally running API (`ENV=development`):
  - premium login → `/v1/me/bootstrap` plan premium, 12 history rows, 8 favourites.
  - free login → plan free.
  - super-admin → `/admin/me` granted, `/admin/users` 200; moderator → granted with
    moderator permissions only.
  - After a re-run the old password gives `AUTH_INVALID_CREDENTIALS` and the old
    token 401.
  - With `ADMIN_MFA_REQUIRED=true` and `-with-2fa`: password alone returns
    `mfa_required`; password + TOTP code → `/admin/me` granted, session verified.
  - `ENV=production` and `ENV=staging`: refused, exit 1.
- `golangci-lint` v2.13.2 (CI's version, run via `go run ...@v2.13.2` because the
  preinstalled binary is built with Go 1.25): 0 issues after the errcheck and
  prealloc fixes CI caught on the first push. CI's full test suite passed on
  that first push.
- **Not run:** web and mobile were not driven in a browser or device.

## Open items

- The older first-boot demo accounts (`admin@` / `demo@` in `seed.go`) still have
  passwords written in the public repo. They only exist on dev databases, but
  removing or randomising them is a reasonable follow-up.
- Nothing is deployed; there is no staging. These logins work wherever someone
  runs the command against a dev database.

## Picking it up

`export DATABASE_URL=...; make seed-users`, then sign in at the web app.
