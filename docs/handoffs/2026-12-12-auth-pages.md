# Handoff — Auth pages: silent login fix and redesign

**Date:** 2026-12-12 · **Branch:** `claude/project-thread-d8o2h0` · **Commits:** `faf23d1`…(this handoff) · **PR:** see branch

## Goal

The owner reported "Log In does nothing" on the web login page and asked for the
auth pages (log in, sign up, forgot password) to be redesigned.

## What changed

- `web/lib/auth-client.ts`: 15 s timeout; `code: "unreachable"` when no API
  answers (fetch error, timeout, or the Next `/api` proxy's non-JSON 500/502/503/504).
  Terse server errors are turned into sentences; wrong credentials, 404 and 500
  use our own wording.
- `web/lib/auth-context.tsx`: `LoginOutcome.code` passes that code through.
- `web/components/auth.tsx`: rebuilt login, MFA step, forgot (now with an inline
  "check your email" state), reset, welcome and verify screens; sign-up keeps its
  logic with new markup. Every form: busy spinner, inline error banner, error
  toast (`toast(msg, "error")` from PR 137), field-level validation, Caps Lock
  warning, password strength meter. The local demo session now opens only when
  `NEXT_PUBLIC_STATIC_DEMO=1`. Non-production builds add a developer note when
  the API is unreachable.
- `web/app/(auth)/layout.tsx` + new `web/app/(auth)/auth.css`: namespaced `.ax`
  layout (photo panel with Psalm 107:2 and three facts on desktop, slim brand bar
  on phones, legal footer, dark theme). Colours are CSS custom properties only,
  so the new palette in `design/tokens.json` flows through.

## Diagnosis

The owner's screenshot is an older build (marketing header around a centred
card, "At least 6 characters" hint): that copy was removed in commit 80cd492.
No Vercel project for I CONFESS exists in the connected Vercel team. Wherever it
runs, the Go API is not deployed, so sign-in cannot succeed; the password in the
screenshot is also not the seed password.

## Verification

- `npx tsc --noEmit`, `eslint` on the touched files, `npm run test:safe-next`,
  `next build`: all pass.
- Playwright against `next start` with no API: login shows the "Can't reach
  I CONFESS" banner and toast. Against the dev-api fixture: login succeeds and
  lands on /app. A mocked 401 shows "That email and password don't match an
  account." Screens: project files `ui-redesign/auth-v8/`.
- Not run: the Go API itself (no Go toolchain here), Go tests, mobile app (untouched).

## Open items

- Deploy the Go API (with `DATABASE_URL` → Supabase session pooler, Redis e.g.
  Upstash with `REDIS_TLS=true`, `JWT_SECRET`) and point the web host's
  `IC_API_URL` at it. Until then real sign-in can't work on any hosted build.
- Possible conflict with the palette thread only if it renames CSS variables.

## Picking it up

Once the API is deployed, set `IC_API_URL` on the web host and log in with a
seed account to confirm end to end.
