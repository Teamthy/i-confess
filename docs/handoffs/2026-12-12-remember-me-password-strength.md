# Handoff — Remember me and server-checked password strength

**Date:** 2026-12-12 · **Branch:** `claude/remember-me-password-strength-1797075861` · **PR:** see the PR for this branch

## Goal

The owner asked for:

- a working "Forgot password?" on the login and sign-up pages;
- a "Remember me" option that the server enforces;
- a password strength meter that the server checks, including against a stored common-password list.

This was done as a follow-up after PR 150 merged. The login page's look belongs to the login redesign thread, so no styles were changed. Only existing classes (`ax-check`, `ax-meter`) were used.

## What changed

**Remember me, enforced by the API**
- Migration `0044_remember_me_password_blocklist.sql` adds `refresh_tokens.remember`.
- Login, register and social sign-in accept `remember`. When it is absent, the session is remembered, so the mobile app is unchanged.
- How long a session lasts:
  - Without Remember me: `SESSION_TTL` (12h) from sign-in. Refreshing does not extend it.
  - With Remember me: `REMEMBER_TTL` (30 days). Each refresh moves the end forward (`store.RotateAuthSession`).
- The access token is cut so it never outlives its session.
- `POST /auth/refresh` accepts an expired access token, but only for a live remembered session (`Handler.refreshAuthed`). Before this, the Dart client's refresh-on-401 could never work once the token had expired.
- Config: `SESSION_TTL` and `REMEMBER_TTL` are validated in production, and `REMEMBER_TTL` is capped at 90 days.

**Password strength**
- `auth.ScorePassword` gives a score from 0 to 4, a label, `acceptable`, reasons and suggestions. It counts:
  - guessability, discounting repeats, runs and keyboard rows;
  - the common-password list, after undoing letter swaps and stripping trailing digits;
  - the account's own name or email, which are scored as if absent.
- `Handler.checkPassword` adds the `password_blocklist` table (317 entries).
- Register, reset and change all use it. Change also refuses the current password.
- New public endpoint `POST /auth/password/strength`, rate-limited to 60 per minute per IP.
- `ValidatePassword` (used by seeding) now applies the same scorer.

**Web**
- `lib/session-token.ts`: a remembered token is kept in localStorage, a session-only one in sessionStorage. Every token reader now goes through `storedToken()` (store.ts and bible.ts were changed to do so).
- `lib/auth-context.tsx`:
  - refreshes the token 5 minutes before it expires, and on load for an expired remembered token;
  - sets the `ic_signed_in` cookie as a browser-session cookie when the sign-in is not remembered.
- `lib/password-strength.ts`: the meter calls the API and shows its label and first reason. The old client-only guess is removed.
- `components/auth.tsx`:
  - a "Remember me on this device" checkbox on login;
  - "Forgot password?" on sign-up (login already had it);
  - the sign-up meter receives the name and email.
- There is no change-password form on the web yet. The API part works, but nothing on the web calls it.

## Verification

- `go vet ./...`: clean.
- `go test` passes in `internal/api`, `internal/auth` and `internal/db`. A full `go test ./...` ran before the last two adjustments, and only those two packages failed then.
- New tests:
  - `auth_remember_test.go`: session-only end is fixed; remembered session survives an expired token; replay is refused; signed-out session is refused; clients that send no field stay remembered; DB list is consulted; embedded list ⊂ DB list; change to the same password is refused.
  - `password_strength_test.go`.
- OpenAPI and routes regenerated. `design/ia.json` lists the new endpoint.
- Web: `tsc` is clean, lint shows 0 errors, and `npm run test:session-token` passes (5 tests, added to CI).
- Browser check (local API + next dev + Playwright):
  - "Jesus2026!" shows Very weak with the breach-list reason, and "violet canyon harmonica" shows Strong.
  - Login without the box puts the token in sessionStorage with a session cookie. With the box, it goes to localStorage with a 30-day cookie.
  - Screenshots are in project files `remember-me/`.
- Flutter: CI caught that the mobile mirror of the common-password list (`apps/mobile/lib/src/features/auth/validators.dart`, guarded by `auth_validators_test.dart`) still read the old map. The test now parses `CommonPasswordList`, and the device copy is synced. `flutter test test/auth_validators_test.dart` passes (33) and `flutter analyze` is clean on both files.
- Not run and golangci-lint (the binary here is too old for Go 1.26).

## Open items

- Migration 0044 is not applied on Supabase. Neither are 0042 and 0043.
- G-33 (full breach corpus such as HIBP) is still the owner's decision.
- The mobile app has no Remember me box or strength meter. It is always remembered.
- The login redesign thread will touch `components/auth.tsx`. Expect a small merge around the login form and `PasswordField`.

## Picking it up

Apply migrations 0042–0044 on Supabase (`make migrate-sql AFTER=0041 ...`). Then confirm that sign-in on the deployed site returns `session_expires_at`.
