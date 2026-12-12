# Handoff — every piece of front-end content served by the API

**Date:** 2026-12-12 · **Branch:** `claude/project-thread-coyy3y` · **Commits:** `61bbe82`…(this handoff) · **PR:** see branch

## Goal

The owner asked that no data live only in a front end: confessions, categories,
the Bible, plans, voices, editorial copy and so on must come from the API.
Audit web and mobile for bundled data, fixtures and mock fallbacks and move them
behind endpoints. Keep genuine UI strings and assets client-side.

## What changed

Server
- Migration `0043_site_content.sql` (merged as 0042, renamed in the follow-up): `categories.tagline` (backfilled for the
  39 canonical categories) and a `site_content` table (kind, slug, position,
  JSONB body, published) for article, faq, moment, mood, pack, session and
  curation rows.
- `seed.EnsureSiteContent` (boot, after `EnsureContent`) inserts the canonical
  rows with `ON CONFLICT DO NOTHING`, so DB edits survive deploys. Data of
  record: `internal/seed/site_content_canonical.go` (moved verbatim from
  `web/lib/data.ts` and `web/components/app.tsx` / `marketing.tsx`).
- `GET /site/catalogue` (+ `/v1`): categories with taglines, the published
  library, voices, plans + web checkout offers, journal, FAQ, moments, moods,
  packs, ready sessions (all 39 categories x 5/10/15 min, first 12 featured),
  curations (daily-morning, daily-evening, starter-interests, care-note).
- `GET /v1/bible/registry` (+ unversioned): the reviewed translation registry.
- `GET /sessions/options` (+ `/v1`): builder presets, strategies with copy,
  default, min/max seconds, straight from the engine.
- Category tagline now in `models.Category`, store queries, `CreateCategory`,
  the dev seed and the admin create-category body.
- `ops/runtime-smoke-grants.sql`: SELECT, INSERT on `site_content`.

Web
- Deleted `web/lib/cats.json`, `confs.json`, `versions.json`. `lib/data.ts` is
  now a cache of the catalogue: ES-module live bindings filled by
  `hydrateCatalogue()`.
- Root layout is `force-dynamic` and awaits `loadSiteCatalogue()`
  (`lib/catalogue-server.ts`, fetch cache 60 s); `CatalogueProvider` hydrates
  client components. Each content page under `(marketing)` awaits the catalogue
  itself and renders `ContentUnavailable` when the API is down; the app shell is
  wrapped in `CatalogueGate`. Legal/status pages stay ungated.
- `billing.tsx`: no local price list fallback. `auth.tsx`: no demo session when
  the API is unreachable, no local-only practice save. `bible-pages.tsx`:
  registry from the API. `voices.tsx`, `bible.ts`: no module-scope reads of
  content.

## Verification

- Go: `go vet ./...`, gofmt clean; `go test` for `internal/api`, `internal/seed`,
  `internal/db`, `cmd/server` pass against local PG16 + Redis (full `./...` run
  earlier passed except the route export, since regenerated). New tests:
  catalogue contents, edits survive re-seed, unpublish hides a row, session
  options match the engine, registry served.
- Web: `npm run typecheck`, `npm run lint` (0 errors, same 116 warnings as
  main), `npm run build` all pass.
- End to end: real Go server (fresh DB, dev seed) + `next start`. 20 pages
  return 200 with server content (taglines, journal, FAQ, plans, sessions);
  Playwright saw no page errors. With the API stopped, content pages show
  "Content is unavailable", privacy/terms/login still render.
- Not run: Flutter (no SDK here), the Vercel preview (it has no API, so content
  pages there will now show the unavailable state), Supabase (migration 0042 is
  not applied there).

## Open items

- Apply 0042 on Supabase (`make migrate-sql AFTER=0041 ...`) before deploying
  this server, and grant `site_content` to the runtime role where roles are split.
- Mobile was already API-driven for content. The session builder ladder and
  strategy copy (`apps/mobile/lib/src/features/confess/session_builder.dart`)
  are still compiled in (test-locked to Go); switch them to `GET /sessions/options`
  in a session with the Flutter SDK.
- Still client-side by design: `web/lib/canon.json` (Bible book/chapter
  structure, no text, generated from Go with a drift test; used for reference
  parsing, sitemap and metadata), category photos, UI copy (plan feature
  bullets, achievements rules), streak computation (consistency-engine thread).
- `scripts/dev-api.mjs` (the no-Go dev fixture) has no `/site/catalogue`, so
  previews wired to it show the unavailable state.
- Every first HTML load now carries the catalogue (~230 KB raw, ~58 KB gzip).
  If that matters, split per-page payloads.
- No admin UI yet to edit `site_content`; edits are SQL for now.

## Picking it up

Apply migrations 0042 (consistency) and 0043 (site content) to Supabase, then switch the mobile builder to
`GET /sessions/options` with the Flutter SDK available.

## Follow-up (same day): fixing the merge of PR #147

PR #147 was merged after a GitHub-side merge of main that kept main's side of
the conflicts. Main then had two `0042_*` migrations, table-count tests at 134,
the `STATIC_DEMO` demo session back in `auth.tsx`, hard-coded daily pools,
starter interests and `HEAVY` in `app.tsx` / `marketing.tsx`, and a duplicate
`ALL_SESSIONS` in `web/lib/data.ts` (web typecheck failed). The follow-up PR
(branch `claude/content-merge-fix-179707237714644`):

- renames the migration to `0043_site_content.sql` and sets the counts to 135;
- removes `STATIC_DEMO` and its demo paths again;
- reads the pools, starter interests and care-note categories from
  `CURATIONS` (served by `/site/catalogue`);
- removes the duplicate `ALL_SESSIONS`.

Verified: `go vet`, gofmt, `go test ./...` pass (local PG16 + Redis);
`npm run typecheck`, `lint` (0 errors), `test:landing`, `build` pass; real Go
server + `next start` serve content pages with server data.

## Follow-up 2 (PR 154)

PR 148 merged at eedd305, before its IA fix was pushed, so main's Go job failed
at `design/test_ia.py` (three new endpoints with no screen). PR 154 adds
coverage exceptions in `design/ia.json` and takes PR 152's `sessionBySlug` in
`web/lib/data.ts`. Ran: test_ia.py pass, go vet/gofmt/go test ./... pass
(PG16 + Redis), web tsc/lint/build pass. With 154 merged, PR 152's only
conflict with main is `web/components/app.tsx` (keep 152's islands import and
search line, main's CURATIONS-based recommendations/daily lines and data import).
