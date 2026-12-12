# Handoff — fixes from the docs-vs-code audit

**Date:** 2026-12-12 · **Branch:** `claude/project-thread-mv6hki` · **Commits:** `8339e07`…(this handoff) · **PR:** see the branch's PR

## Goal

The owner asked to "fix all" after the 12 Dec audit
([I CONFESS: what's left to do](https://claude.ai/artifact/FzXdNDKXEsWhmgs6mJTu9q)). Other threads
own the Bible load (PR 158), R2/media, auth/2FA/roles and UI/design, so this branch takes the
remaining code and doc items and turns the rest into an owner checklist.

## What changed

- **Mobile API address:** the default was `https://api.i-confess.app`, which has no DNS record.
  It is now the Render service (`defaultApiBaseUrl` in `apps/mobile/lib/src/core/di/providers.dart`);
  `--dart-define=ICONFESS_API_URL` still overrides. `apps/mobile/README.md` documents it.
- **Web Delete account:** `web/components/delete-account.tsx` on Settings › Privacy, using
  `GET/POST/DELETE /me/deletion` (preview, password + typed DELETE, sign-out, "Keep my account"
  during the grace period). The Account page link jumps to it. The "Monthly auto-export" switch
  is removed: nothing on the server read it.
- **Security:** `web/next.config.mjs` sends a Content-Security-Policy (same-origin scripts and
  `connect-src`, no framing; `'unsafe-inline'` scripts stay because of Next's inline bootstrap and
  the theme script) and HSTS in production. ESLint now runs in `next build`.
  Migration `0045_function_search_path.sql` pins `search_path` (FROM CURRENT) on the five Bible
  trigger functions flagged by Supabase's advisor.
- **Legal:** the privacy policy and terms moved to `server/internal/legal/{privacy,terms}.md`
  (one copy; `docs/legal/*` point there) and were rewritten for the running system: Paystack web
  billing, the real processors, both deletion paths, minimum age, rights, contact. Each file opens
  with an HTML comment of what the owner/lawyer must confirm; `legal.Get` strips it.
  `GET /site/legal/{kind}` serves them; `/privacy` and `/terms` render that
  (`web/components/legal-document.tsx`) instead of the summaries in `marketing.tsx`.
- **Docs:** `OPEN-WORK-RECONCILIATION.md` rebuilt from the audit with statuses, owners and the
  owner checklist; README "where it runs today"; docs index; AWS-path banners on DEPLOYMENT and
  STAGING-RUNBOOK; live-setup gaps in DISASTER-RECOVERY, OBSERVABILITY, SECURITY; PROJECT-STATUS
  and AUTH_DEFINITION_OF_DONE marked historical; DELETION_AND_MFA's outstanding list corrected.

## Verification

- Go: `go vet ./...`, `gofmt -l` clean; `go test ./... -count=1` against local PostgreSQL 16 +
  Redis (result in the PR description). New `internal/legal` tests.
- Route table re-exported, `contracts/openapi.json` regenerated, `design/test_ia.py` passes
  (175 endpoints), `design/test_design.py` passes.
- Web: `tsc`, `lint` (0 errors), the six `test:*` suites, `next build` (with lint) pass.
- Ran the real Go server (dev mode) + `next start` and drove it with Playwright: `/`, `/privacy`,
  `/terms` render with the CSP on and no CSP violations in the console; signed in as the demo
  user, scheduled deletion, was signed out, signed back in, saw "Deletion scheduled", cancelled.
- **Not run:** Flutter analyze/test (no Flutter SDK here; the change is one constant and no test
  references the old URL); nothing deployed; CSP not tested against R2-signed audio (it allows any
  https media origin for that reason).

## Open items

- Custom admin roles (audit item 12) left to the auth thread, which owns roles.
- Migration 0045 applies on Render's next boot (`DB_SCHEMA_MODE=migrate`); check the Supabase
  security advisor afterwards.
- Legal text is a draft. Do not treat it as reviewed.
- Everything that needs the owner's accounts or decisions is the checklist at the end of
  `docs/OPEN-WORK-RECONCILIATION.md`.

## Picking it up

Work down `docs/OPEN-WORK-RECONCILIATION.md`: P0 items 2 to 6 need the owner's accounts first.
