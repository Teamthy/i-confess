# Handoff — Sign-in required for member pages

**Date:** 2026-12-12 · **Branch:** `claude/gate-user-pages-1797071750` · **PR:** https://github.com/Teamthy/i-confess/pull/150 (built on PR #146)

## Goal

Owner rule: only the marketing home and its section pages are public. Every
internal user page needs sign-in, enforced on the API too; section pages must
not give access to user pages.

## What changed

- Web: `lib/member-gate.ts` (list), `middleware.ts` (redirect with `?next=`
  using the `ic_signed_in` presence cookie), `components/member-gate.tsx`
  (client guard on `/app` and `/bible` layouts), `lib/auth-context.tsx` sets
  and clears the cookie, `components/bible-layout.tsx` is members-only,
  `lib/bible.ts` sends the bearer token, `components/islands.tsx` member
  actions ask signed-out visitors to sign in. `next.config.mjs`:
  `devIndicators: false` (the "N" badge in `next dev` the owner asked about).
- API: Bible reading/audio/plans/search routes are `user` level; only
  structure, languages and translations stay public. Bible tests sign in.
  `contracts/openapi.json` and `design/routes.json` regenerated.
- Mobile: `AppRoutes.openWithoutSession` allow-list replaces `requiresAuth`
  set; welcome loses "Just look around for now"; navigation test and welcome
  golden updated.
- Docs: `docs/MEMBER_ACCESS.md`.

## Verification

- Go: `go vet`, `gofmt`, `go test ./... -count=1` all pass (local PG16 +
  Redis), incl. new `TestScriptureReadsNeedASession`.
- Web: `tsc --noEmit` clean, `npm run lint` 0 errors, `npm run
  test:member-gate` 4/4.
- Browser (local API + `next dev` + Playwright): signed out, `/app`,
  `/app/explore`, `/app/search`, `/bible` redirect to `/login?next=…`;
  `/categories/destiny` stays open and its Play button goes to login and
  back; signing in from `/app/history` returns there; `/bible` opens signed
  in; a leftover cookie with no token is redirected by the client guard.
- Mobile: Flutter 3.50.3 installed here: `flutter analyze` no errors or
  warnings, `flutter test` all pass after regenerating the welcome golden
  (the old golden matched this machine before the change, so the new one
  should match CI).
- Dart client: `dart test` 85 pass; `check_dart_symbols.py` 140/140.

## Open items

- `/search` API stays public (marketing global search reads the public
  library); the `/app/search` page itself is members-only.
- Minister voice previews on the public voices page still play samples.
- Supabase-backed deployment not exercised from here.

## Picking it up

Merge PR #146 first (main does not build without it), then this PR.
