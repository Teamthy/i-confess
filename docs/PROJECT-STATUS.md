> **Historical snapshot (last verified 29 September 2026).** Kept because code and later docs
> cite it. It predates the Render/Supabase deployment, Paystack billing, the admin console, the
> consistency engine and 60+ migrations' worth of schema (135+ tables now, not 70). For what is
> open today, read [OPEN-WORK-RECONCILIATION.md](OPEN-WORK-RECONCILIATION.md).

**Last verified:** 2026-09-29, ledger 67. The full Go race suite passed with
PostgreSQL 17.10 and Redis 7.4; all packages were `ok` or `[no test files]`.
`go build -modfile=/tmp/local.mod ./...` and `go vet -modfile=/tmp/local.mod
./...` also passed. Ledger 67 closes G-52: deletion policy tables/columns are
preflighted before mutation, and the first runtime statement failure is
attributed to its actual policy. Ledger 66 closes G-7 with request-path Redis
and storage outage tests, plus existing limiter and voice-provider recovery
coverage. Ledger 65 closes G-49: a startup recovery sweep and a 15-minute
periodic sweep expire due trials whether or not their owners return; row-locked
transitions update entitlements and emit expiry analytics once. Ledger 63 closes
G-53: Settings supports block/appeal management, rejected confessions have an
in-context appeal action, and community stories have a contextual block action
without exposing author IDs. Author resolution belongs to
`internal/community.Store`; signed-in feeds apply private block boundaries.
Ledger 64 closes G-56: Home displays plain-language recommendation reasons,
listen-again context, and suggested duration without calling empty-signal picks
personalized. Design checks passed: `design/test_ia.py` (40 screens, 8 entry
points, 163 endpoints), `design/generate.py --check`, `design/test_design.py`
(132 tokens), and `check_dart_symbols.py` (140/140). B1 is commit `38b50eb`, B2
is recorded in ledger 59, B3 in ledger 60, B4 in ledger 61, B5 in commit
`ddbc7ff`, B6 in `1384faf`, B7 in `e3b6df8`, B8 in `08e84f9`, and B9 in
`c521cab`.

The branch is the fixed session branch `arena/01a0ee4f-i-confess`, based on
`251f906`. The supplied handoff branch and unpushed commits are absent; G-52
has now been implemented and fully verified in this checkout rather than
restored verbatim. PR #82's first CI run found a Safety-screen syntax/import
error and Go lint debt; a follow-up fixed those, and the next CI run passed Go
build/vet/tests, lint, Dart client, web, container checks, and Flutter analysis.
Flutter tests then found one stale drift guard still reading pre-refactor
`handlers.go`; it now reads `handlers_sessions.go`. PR #82 was merged at `379ebb3` before this final guard
fix was pushed as `e80bbc1`; follow-up PR #83 verifies the correction. All PR
#83 checks now pass: Go build/vet/tests, lint, Flutter analyze/tests, Dart
client, web build, and container/deployment checks. Flutter/Dart SDKs and
`golangci-lint` remain unavailable locally.

**Previously verified:** 2026-09-25, at ledger 50 (`docs/50-CACHE-INVALIDATION.md`
— the content caches now have an invalidation path, closing G-10. Two copies of
the server binary over one PostgreSQL and one Redis 7.4: a category published on
instance A was visible on instance B on its next request, in both directions,
and a third instance with no `REDIS_ADDR` kept its cached copy, which is the
control that shows the bus and not a cold cache is doing the work. The instance
that handles the write also stopped serving its own stale copy, which was the
half nobody had noticed. Proving commands: `go test -race ./... -count=1` with
`TEST_DATABASE_URL` and `REDIS_ADDR` set (all `ok`), `go test ./internal/cache/
-count=1 -v` (12/12), `go build`, `go vet`, `gofmt -l`, the live two-instance
run above, and `GET /metrics` showing `cache.invalidations`. `make lint` could
not run: the golangci-lint release CDN is unreachable from this sandbox, so that
one is owed to CI. The ledger 45 record below is unchanged and still describes
`apps/web`.)

**Web surfaces (2026-09-28, ledger 54):** there is now exactly one Next.js
application — `web/` — serving the public site, the authenticated app, the
Bible platform and the admin console at `/admin`. `apps/web` and `apps/admin`
were folded into it and deleted; their API, auth, analytics and Media Session
player layers moved to `web/lib`. The Go binary's embedded fallback SPAs
(`internal/webapp`, `internal/adminui`) are unchanged. CI now typechecks and
builds the web app, which nothing did while two projects existed. See
`docs/54-WEB-CONSOLIDATION.md`.

**Previously verified:** 2026-09-21, at ledger 45 (master-plan PHASE 38 — the
public marketing website. `apps/web` was rebuilt in place against the PHASE 05
design system: `styles/tokens.css` is a symlink to `design/generated/tokens.css`,
so the site consumes the generated tokens directly and cannot drift. All 20
public pages plus the 5 auth screens (real `/auth/*` endpoints through a
same-origin `/api` proxy) render from server components with ISR; the homepage
follows the PAUSE→FEEL→UNDERSTAND→EXPERIENCE→BELIEVE→BEGIN journey with all 12
required sections; the category bookcase rail is the signature interaction
(desktop accordion spines, keyboard-walkable, mobile snap carousel). Real 404
statuses on dynamic routes, sitemap/robots/JSON-LD generated from the live
API, and zero fabricated content — the hero quotes a real confession, pricing
comes from `GET /subscriptions/plans`, and the download page admits the store
listings are pending. Recorded finding: the repository's only "logo" files are
the unmodified Flutter template icons, so the site ships a restrained
typographic wordmark fallback pending an approved brand asset. Proving
commands: `npm run build` (71 routes, clean), `npx tsc --noEmit`, a DOM audit
of 20 pages (single h1, landmarks, alt/aria, canonical/OG present),
`python3 design/test_ia.py` (113 wired), `python3 design/test_design.py`,
`design/generate.py --check`, `gofmt -l` + `go vet`, `go test ./internal/api
./internal/seed`, `scripts/check_dart_symbols.py` (133/133), and the live
preview (Go API on :8080, site on :3000, both 0.0.0.0). Browser screenshot QA
was NOT runnable — the Chrome download CDNs are unreachable from this sandbox;
the DOM audit stands in and visual browser QA is owed to CI/local. See
`docs/44-WEB-PLATFORM-AUDIT.md` (the entry-gate audit) and
`docs/45-PHASE-38-MARKETING-SITE.md`). At PHASE 43 (personalization — the seven
listener signals of master-plan item 34. `GET /recommendations` ranked on
explicit interests alone and claimed `personalized: true` for it; it now reads
what the listener did — categories listened to, completion rate, time of day in
the listener's own timezone, session duration, favourites, skips and repeat
listening as a count — through a read-only `SignalStore` and ranks with
deterministic constants in a pure `internal/personalization` package, each
signal proven on its own to move the result. The response keeps its v1 shape
and adds `signals`, `reasons`, `listen_again` and `suggested_duration_seconds`;
both listener switches are enforced server-side. Gap G-55 closed; no route,
schema or contract change. Note on provenance: this phase was first built in a
previous session as commits `e32fb2c`/`3c878f0` with `docs/HANDOFF-AFTER-43.md`,
none of which reached the remote; it was rebuilt from the plan and the code.
PHASE 42 (moderation completeness — user blocking and appeals, G-50 and G-51
closed) stands as verified. The schema stays at 70 tables / 83 foreign keys; the
API stays at 320 routes / 250 paths / 320 operations. PHASE 35 Conditions
remain unavailable in this checkout: `docs/35-TRIAL-LIFECYCLE.md` is absent, so
no claim is made that they were read. Previous phase reconciliation still
applies — see `docs/31-MODERATION.md`, `docs/33-AUDIT-COVERAGE.md`,
`docs/34-LIBRARY-GESTURES.md`, `docs/36-BILLING-TRIAL.md`,
`docs/37-CONTENT-LIFECYCLE.md`, `docs/38-RETENTION-VERSIONING.md`,
`docs/39-CANONICAL-AUDIO.md`, `docs/40-THEOLOGICAL-REVIEW.md`,
`docs/41-TRIAL-ENGAGEMENT.md`, `docs/42-MODERATION-BLOCKING-APPEALS.md`,
`docs/43-PERSONALIZATION-SIGNALS.md`).

This file supersedes `docs/archive/MASTER-PROMPT-COMPLETION.md`,
`docs/archive/CONTENT-DOMAIN-COMPLETION.md`, `docs/archive/AUDIO-PLATFORM-STATUS.md`, `docs/archive/SESSION-NOTES.md`
and `docs/archive/README-COMPLETE.md`. Those documents claim the system is complete and
production-ready. It is not, and the claims are contradicted by specific defects
found in PHASE 00–04. They are kept as a record of what was believed, not as a
description of the system.

The rule this file follows: **nothing is listed as done unless a command proves
it.** Every claim below was produced by running something.

## Verified working

| Claim | Evidence |
|---|---|
| Backend builds | `make build` |
| 35 Go packages with tests pass against PostgreSQL 17 | `go test -race -count=1 ./...` → zero FAIL |
| No data races | `make race` |
| Lint clean, 10 linters | `make lint` → 0 issues |
| Schema loads 70 tables, 83 foreign keys | `internal/db` tests (`TestPostgresSchemaLoads`, retention audit) |
| Session lifecycle: 11 states, no forged completions | `internal/sessions`, 16 tests |
| Session queues are snapshots | `internal/store/snapshot_test.go` |
| Account erasure covers every user table | `internal/deletion` |
| All 39 categories seed | `internal/seed` |
| Production refuses stub payment receipts | `internal/billing/verify_prod_test.go` |
| Cache invalidation reaches every instance | `internal/api/cache_invalidation_test.go` (two Handlers, one database, shared bus), `internal/cache` Redis pub/sub tests, live two-instance run in `docs/50` |
| Cache metrics are real, not just computable | `GET /metrics` → `cache.{hits,misses,stale,hit_rate,invalidations}`, asserted by `TestCacheInvalidationIsCountedForMetrics` |

## Not done

| Area | State |
|---|---|
| **Content** | **Done in PHASES 39–40** — 78 canonical confessions, 312 object-backed audio fixtures, explicit theological-review metadata, and provenance-neutral authorship. |
| **Mobile app** | Playback dependencies and services are present; navigation labels comply with §12. Handwritten hex colors and Material palette choices now use generated tokens, guarded by `design/test_design.py` (G-16 closed in ledger 61). Flutter analyze/test was not run locally and remains CI-only. |
| **Website / admin** | Consolidated into the single Next.js app in `web/`; `apps/web` and `apps/admin` are deleted (ledger 54). |
| **Payments** | **Done in PHASE 36** — production uses the Apple signed-transaction verifier or Google Play Developer API and fails closed without configuration; `TestProductionRefusesStubReceipts` remains green. |
| **Trial lifecycle** | **Done in PHASE 36** — persistent `trials` row, explicit six-state graph, one-time start, expiry/conversion, and Premium projection tests. |
| **UGC `PUBLIC` readers** | **Done in PHASE 32** — `GET /community/confessions` public, anonymous, newest-first, mobile 2-tab + web both-feeds. Was G-40. |
| **Soft delete / versioning** | **Done in PHASE 38** — all 66 application tables carry `deleted_at` and `row_version`; retention writes are tombstoned and versioned. |
| **Cache** | **Closed in ledger 50** — still per-process, but writes now invalidate locally and publish to every other instance over Redis pub/sub. Was G-10. |
| **Design system** | 132 tokens are generated and consumed by mobile; `design/test_design.py` checks generated parity and every hex-valued custom property in web `globals.css` against `design/tokens.json` (G-57 closed in ledger 59). |
| **Navigation** | 39 screens specified and validated by `design/test_ia.py`; mobile has the shell plus real home, explore, category, confession, builder, activity, and production player surfaces; remaining secondary surfaces continue in subsequent phases. |
| **Observability** | `cache.hit_rate` and `cache.invalidations` are exposed and asserted (ledger 50). The claim about a missing hit-rate metric was stale since PHASE 07. Runtime dependency failure remains untested outside the busy-path and reconnect cases. |

## Phase progress

PHASE 00 Product Source of Truth — **PASS**
PHASE 01 Domain Model — **PASS**
PHASE 02 System Architecture — **PASS**
PHASE 03 Technology Decisions — **PASS**
PHASE 04 Repository Bootstrap — **PASS**
PHASE 05 Design System — **PASS**
PHASE 06 UX / Information Architecture — **PASS**
PHASE 07 Database Foundation — **PASS**
PHASE 08 Go Backend — **PASS**
PHASE 09 Auth — **PASS WITH CONDITIONS**
PHASE 10 Users & Account Surface — **PASS WITH CONDITIONS**
PHASE 11 Content Engine — **PASS WITH CONDITIONS**
PHASE 12 Content Governance — **PASS WITH CONDITIONS**
PHASE 13 Audio Infrastructure — **PASS WITH CONDITIONS**
PHASE 14 Voice Platform — **PASS WITH CONDITIONS**
PHASE 15 Session Engine — **PASS WITH CONDITIONS** (groundwork shipped early as PR #22 while the
    numbering was wrong, filed then as "PHASE 13 — SESSION ENGINE"; the audit in `docs/15` closes
    PHASE 14's C-1 and appends the earlier work as an appendix)
PHASE 16 Queue / Worker — **PASS WITH CONDITIONS** (durable PostgreSQL queue, worker pool, shared
    exponential backoff, idempotency, dead letters; closes PHASE 14 C-3 and C-4)
PHASE 17 Session APIs — **PASS WITH CONDITIONS** (delete added as a soft delete that cancels a live
    session first, keyset pagination on history, the full twelve-operation surface asserted against
    the live route table)
PHASE 18 Mobile Foundation — **PASS WITH CONDITIONS** (Flutter 3.47 / Riverpod 3 / go_router;
    two visual modes from generated tokens, mapped error recovery, keystore-backed tokens,
    analytics vocabulary with a PII blocklist)
PHASE 19 Mobile Authentication & Onboarding — **PASS WITH CONDITIONS** (splash, welcome,
    three-slide onboarding, sign in with in-place MFA, sign up, forgot password, verification,
    reset, completion; client-side validation that mirrors `password_policy.go` and is guarded
    against drift by a test that reads the Go source)

PHASE 20 Mobile Home — **PASS WITH CONDITIONS** (signed-in dashboard: greeting,
    daily-session CTA into the builder, continue-listening and recent activity
    split by the server's session states, category carousel; rails degrade
    independently and never cache session lists)

PHASE 21 Mobile Explore — **PASS WITH CONDITIONS** (search, featured rail,
    category grid, per-category confession list with horizontal emphasis motion
    that settles under pumpAndSettle)

PHASE 22 Mobile Confession Experience — **PASS WITH CONDITIONS** (confession
    detail: full texts, variants, scripture anchors, intensity, tags, favourite
    toggle and build-session action; confess tab now a real category-selection
    surface; category rows navigate to detail)

PHASE 23 Mobile Session Builder — **PASS WITH CONDITIONS** (the builder walk
    is real end to end: duration step with the engine's ladder, a bounds-
    enforcing custom field, the BALANCED-defaulted strategy selector and a
    live `POST /sessions/preview` card; voice step filtering the catalogue to
    `status == 'active'` with "no preference" as a first-class choice; review
    step that creates the session — asserting the exact request body — shows
    the composition with locked items and no play button, and offers the shape
    as a template per §5.4; "Build a session with this" hands the confession
    into the builder with its category pre-selected and announced; drift-guard
    test reads `planner.go` and `handlers.go` so the client's mirrored
    constants cannot rot; `contracts/openapi.json` regenerated from the live
    route table after the audit found it 146 paths stale)

PHASE 24 Mobile Player — **PASS** (immersive player above tab bar, queue
    snapshot G-1, real signed audio URLs via AudioSigner, Session Engine
    lifecycle ownership, progress sync via POST /sessions/{id}/progress,
    transparent URL refresh preserving position, deterministic local/cloud
    conflict resolution, audio focus and route change interruption handling,
    server-authoritative completion validation, locked items show upgrade
    affordance, 100% test pass on Go + race and Flutter suites)

PHASE 24 Activity — **PASS** (activity tab: streak card, 3 tabs Continue/History/Schedules,
    continue from ACTIVE/PAUSED/INTERRUPTED/READY/STARTING, history from COMPLETED,
    schedules from GET /schedules, empty states with CTA, session tiles with
    play/check icons)

PHASE 25 Me / Profile — **PASS** (Me shows real bootstrap: avatar, display name,
    completion progress, entitlements summary, library entry points, edit profile
    via PATCH /me/profile, interests, premium, settings, sign-out clears cache
    and token)

PHASE 26 Templates — **PASS** (templates list from GET /templates, detail shows
    shape and can start via POST /templates/{id}/start, share via GET /t/{token}
    renders for signed-out per IA, delete/update)

PHASE 27 Library — **PASS WITH CONDITIONS** (re-audited 2026-09-20; the earlier
    PASS was not true. 8 defects found and fixed: duplicate favourite rows —
    ON CONFLICT(id) on a freshly generated id could never fire, no uniqueness
    constraint existed; favourites rendered raw UUIDs, now hydrated server-side
    with titles and a `missing` flag; My Confessions decoded editorial
    Confession instead of UserConfession so every row was blank; isFavorite
    matched the favourite row's own id against a confession id; writes never
    invalidated the 30-minute read cache; the tabs would have thrown on layout
    under scrollable:true; /library/collection/:id had no IA entry so test_ia.py
    never checked it; unknown ?type= answered 200 empty. Migration 0013.
    36 new tests. Conditions: flutter analyze/test owed to CI (no SDK in the
    sandbox — mitigated by scripts/check_dart_symbols.py, 49 assertions, now
    gating in CI); reorder + add-to-collection have endpoints but no gesture
    (G-43); cover_url has no writer (G-44). See docs/27-LIBRARY.md)

PHASE 28 Downloads — **PASS** (offline licences from GET /me/downloads,
    DownloadLibrary with used/limit/offlineHoursAllowed, expiringWithin 3d banner,
    renew via POST /me/downloads/{id}/refresh, remove via DELETE, empty state)

PHASE 29 Search — **PASS** (full-text search via GET /search with q, type, limit,
    SearchResult model, SearchRepository, type FilterChips, results navigate to
    confession/category detail, server SearchStore LIKE-based MVP)

PHASE 30 Premium — **PASS** (paywall with regional pricing NGN/USD/GBP/EUR/PHP
    from GET /subscriptions/plans, Plan.priceFor, entitlements chips, trial
    journey from GET /subscriptions/trial, current plan card, server-side
    verification via POST /subscriptions/verify, no hard-coded prices)

PHASE 31 Moderation — **PASS WITH CONDITIONS** (the last three 501s are real:
    user reporting with per-entity dedupe, a per-account throttle and a
    decidable outcome; the moderation queue (UGC + reports + editorial
    pending, oldest-first) that drains as work is done; author submission
    draft→submitted; moderator review that publishes only what the author
    offered publicly and never rejects without a reason; the §75 QA gate as
    the one enforced editorial edge audio_qa→approved with the checklist
    persisted pass or fail; canonical status changes finally write
    content_moderation_history, preserve published_at and 404 a phantom id;
    all vocabularies parity-tested against the live CHECK constraints; three
    fault injections confirmed caught. Conditions: G-40 published UGC has no
    reader yet, G-41 audit_logs still does not cover content/moderation
    actions, G-42 the seeded demo catalogue fails its own voices_licensed
    gate)

PHASE 32 Community UGC Reader — **PASS** (G-40 closed: `GET /community/confessions`
    and `/v1/community/confessions` public, anonymous projection `id,title,text,category_id,visibility,status,published_at,created_at`
    ordered newest-first, filtered in SQL to `visibility=public AND status=published` — shared/private/draft/submitted/approved excluded;
    typed Dart `getCommunityConfessions` and `CommunityRepository.confessions` returning `List<UserConfession>`;
    mobile community screen now two tabs Stories (existing `community_posts` feed) + Testimonies (published UGC) with
    RefreshIndicator, loading/empty/retry, reaction chips preserved;
    web community page fetches both feeds in parallel, renders Testimonies then Stories, anonymous;
    `design/ia.json` extended, `design/routes.json` 300 routes, `contracts/openapi.json` regenerated;
    `scripts/check_dart_symbols.py` now 59 assertions; Go suite api+store+community PASS, vet/build clean)

PHASE 33 Audit coverage for content and moderation — **PASS** (G-41 closed:
    `audit_logs` now records every moderation and editorial action through the
    one `Handler.recordAudit` sink — report_created (once per real filing, not
    per retry), user_confession_submitted/_approved/_rejected (result carries
    the state actually reached, published vs approved), report_resolved/_dismissed,
    confession_qa_passed/_failed (fail records the failing check names), and
    confession_status_{status} for the canonical PATCH.
    `UpdateConfessionStatusAudited` returns the state read under its own lock
    so `ok` vs `unchanged` cannot disagree with the history row; refusals
    (400/404/409) leave no trail. `TestAuditLogsCoverContentAndModeration`;
    see docs/33-AUDIT-COVERAGE.md)

PHASE 34 Library gestures and licence seeding — **PASS** (G-42 closed: seed
    writes an active `voice_rights` row for Grace, so the demo catalogue passes
    the `voices_licensed` gate it enforces — `TestSeedVoicesAreLicensed`.
    G-43 closed: `ReorderableListView.builder` with an explicit drag grip in
    collection detail, sending the complete order to PATCH reorder; the
    confession page gained `_AddToCollectionButton` → bottom sheet → POST
    membership. G-44 closed: `cover_url` writable on POST/PATCH
    (`validCollectionCover`: http(s) or same-origin path, ≤2048; empty
    clears, omission preserves — `TestCollectionCoverUrlWriter`); menu
    "Set cover image" dialog. G-45 closed: favourites navigate all four kinds
    (confession→detail, category→category detail, session→player, voice→the
    builder's voice step); a `missing` favourite still navigates nowhere.
    `check_dart_symbols.py` 59→73 assertions; no routes/endpoints changed —
    routes.json and openapi.json regenerate byte-identical. See
    docs/34-LIBRARY-GESTURES.md)

PHASE 36 Billing and trial lifecycle — **PASS** (G-29 closed: Apple receipts
    are accepted only after ES256 JWS verification against the pinned Apple
    certificate chain and Google purchases are fetched and evaluated through
    the Play Developer API; production/staging never fall back to the Noop
    verifier, and `TestProductionRefusesStubReceipts` remains in the suite.
    `trials` is now persistent with `ELIGIBLE→STARTED→ACTIVE→EXPIRING→EXPIRED`
    or `CONVERTED`; `TestTrialTransitions` names the explicit edge-table test,
    `TestTrialLifecycle` covers clock boundaries, and `TrialStore` is the only
    trial projection writer (`premium/trial` while running, fail-closed on
    terminal states). The API adds the start/status/convert surface under both
    prefixes; the typed client and IA are synchronized. Migration 0014 moves
    the live schema to 66 tables / 77 foreign keys. Proving commands: `go test
    ./internal/billing ./internal/trial ./internal/store ./internal/api`,
    `python3 design/test_ia.py`, `python3 scripts/check_dart_symbols.py`, and
    route export plus genspec (306 routes / 240 paths / 306 operations). See
    docs/36-BILLING-TRIAL.md)

PHASE 37 Content lifecycle enforcement — **PASS** (G-37/G-38/G-39 closed:
    `content.Edges` is the explicit forward-only graph, including the two
    published withdrawal edges and terminal archived state; the audited admin
    status writer rejects every backward, skipped, or fabricated move with
    HTTP 409; `TestContentTransitions` is the named state-machine test;
    `TestContentVocabularyParityAgainstConstraint` reads the live `confessions`
    CHECK; and `TestDatabaseVocabularyMatchesGoConstants` now audits all 23
    constrained status columns, with `TestTrialVocabularyParityAgainstConstraint`
    covering the trial `state` CHECK. Deprecated content remains playable only
    through existing snapshots and is excluded from new session building.
    Proving commands: `go test ./internal/content ./internal/db ./internal/store
    ./internal/api -count=1`, `gofmt -l internal cmd`, and `go vet ./...`. See
    docs/37-CONTENT-LIFECYCLE.md)

PHASE 38 Retention and row versioning — **PASS** (G-21/G-22 closed:
    migration 0015 adds nullable `deleted_at` and `row_version` to all 66
    application tables without changing table or foreign-key counts. The
    generic retention store validates identifiers, soft-deletes and restores
    rows idempotently, and advances the row version; content and audio reads
    exclude tombstoned rows. `TestEveryApplicationTableHasRetentionAndVersionColumns`,
    `TestSoftDeleteAndRestoreAdvanceRowVersion`, and the safe-default checks
    prove the installed PostgreSQL schema and write behavior. Proving commands:
    `go test ./internal/db ./internal/retention ./internal/store -count=1`,
    `gofmt -l internal cmd`, and `go vet ./...`. See
    docs/38-RETENTION-VERSIONING.md)

PHASE 39 Canonical audio coverage — **PASS** (G-34 and G-36 closed:
    `EnsureCanonicalAudio` runs after the all-environment content bootstrap,
    snapshots each confession's text, uploads four object-backed bootstrap
    fixtures for each of the 78 canonical confessions, records `audio_source`
    provenance, and is idempotent. Migration 0016 adds the provenance CHECK;
    startup now fails closed on content or audio bootstrap errors. The seed and
    production path no longer rely on a development-only audio side effect.
    Proving commands: `go test ./internal/seed ./internal/store ./internal/db
    ./internal/api -count=1`, `gofmt -l internal cmd`, and `go vet ./...`. See
    docs/39-CANONICAL-AUDIO.md)

PHASE 40 Canonical theological review — **PASS** (G-35 closed:
    migration 0017 adds the constrained `unreviewed|reviewed|needs_revision`
    vocabulary and review provenance columns. `EnsureCanonicalTheology` checks
    every corpus item has complete text and explicit Scripture references,
    records an internal editorial review without claiming clergy or church
    endorsement, and normalizes the old `i-confess content team` author to
    `Canonical corpus`. `EnsureCanonicalAudio` refuses an unreviewed canonical
    row, so review is a real prerequisite rather than documentation. The named
    seed tests prove 78 reviewed rows and zero overstated authors; live CHECK
    parity covers the new vocabulary. Proving commands: `go test ./internal/db
    ./internal/seed ./internal/store ./internal/api -count=1`, `gofmt -l
    internal cmd`, and `go vet ./...`. See docs/40-THEOLOGICAL-REVIEW.md)

PHASE 41 Trial engagement and the seven-day journey — **PASS** (master-plan 37
    remainder; G-46 and G-47 closed. The journey was six categories and a
    summary, so it never showed the personalization, the Premium voice or the
    custom builder that the paywall charges for: each day now carries an
    `Intent` and the flags that make it true — Day 2 asks for two sessions,
    Day 3 resolves the listener's own interests, Day 4 is the longest of the
    week, Day 5 a Premium voice, Day 6 the builder, Day 7 the review — asserted
    verbatim by `TestTrialJourneyMatchesSpec` against the seeded catalogue.
    `trial_day_completions` makes a day completable only through a real session
    completion: the sole writer is `TrialStore.CompleteDay`, called only from
    `completeSession`, with the day number taken from the trial row rather than
    the caller, and `trial_day_completed` is not on the batch allowlist
    (`TestTrialDayCompletionCannotBeAssertedByAClient`). `analytics_events`
    persists what `POST /analytics/batch` acknowledged — the handler's only sink
    was a no-op, so `202 {"accepted": n}` was a receipt for data the system did
    not hold. Expiry, conversion and cancellation funnel events are emitted by
    the store, because expiry is a clock fact no handler reliably observes.
    `GET /subscriptions/trial/engagement` reports days completed and the funnel;
    the paywall renders the progress and each day's call to action, which the
    typed client had declared and the server never sent. Schema 68 tables /
    81 foreign keys; API 308 routes / 242 paths / 308 operations. A
    backward-clock reading turned `Refresh` into a 500 and was fixed with a
    regression test. Proving commands: `go test -modfile=/tmp/local.mod
    -count=1 ./...` (34 ok, zero FAIL), `python3 design/test_ia.py` (108 wired),
    `python3 scripts/check_dart_symbols.py` (105/105), route export plus
    genspec. See docs/41-TRIAL-ENGAGEMENT.md)

PHASE 42 Moderation completeness: blocking and appeals — **PASS** (master-plan
    32 remainder; G-50 and G-51 closed. PHASE 31 could report and decide but
    could not be answered, and had no self-service boundary: `grep -rn "appeal"
    server/internal/ --include=*.go` returned nothing, and
    `ReportableEntityTypes` could not even name a user. `user_blocks` makes a
    block a boundary rather than a punishment — it deletes nothing, penalises
    nobody and is not shown to the blocked account — with two effects enforced
    server-side and tested: a blocked author's testimony leaves the blocker's
    public reader (filtered in SQL, so the limit still means rows the reader may
    see) and a reaction is refused in both directions, because honouring only
    one would let a listener keep contacting someone who asked not to hear from
    them. `moderation_appeals` gives a dismissed report or rejected confession an
    explicit `submitted→under_review→upheld|overturned` lifecycle that is heard
    once, refuses to appeal a decision nobody made or one belonging to a
    stranger, and on an overturn reopens the work instead of granting the
    opposite decision — `TestAppealOfARejectedConfessionDoesNotPublish` keeps it
    from becoming a publication back door. Appeals are in the moderation queue
    and in the audit log. Two real defects found and fixed: `parentTableFor`
    did not know `user_blocks.blocker_id` is a direct user reference, so the
    erasure generated a subquery against a column that does not exist, the error
    was tolerated as a missing table, the transaction was left aborted, and an
    innocent later table reported it; and the reopen wrote a `reports.updated_at`
    that does not exist. Proving commands: `go test -modfile=/tmp/local.mod
    -count=1 ./...` (34 ok, zero FAIL), the state-machine trio plus five
    live-constraint parity tests, `python3 design/test_ia.py` (113 wired),
    `python3 scripts/check_dart_symbols.py` (130/130), route export plus genspec
    (320/250/320). Schema 70 tables / 83 foreign keys. See
    docs/42-MODERATION-BLOCKING-APPEALS.md)

PHASE 43 Personalization: the seven listener signals — **PASS** (master-plan
    34; G-55 closed. `recommendations` in `home.go` ranked on explicit interests
    and left the behavioural signals as a comment about "future versions";
    `grep -rn repeat server/internal/api server/internal/store` returned
    nothing. `internal/personalization` is a pure package: `Signals` is the
    evidence, `Rank` applies named constants — categories listened to (+1 per
    completion, capped), completion rate over ≥3 items (steps the suggested
    duration up at ≥0.9, down and halves category boosts at <0.5), time of day
    as a listener-local daypart, session duration snapped to the 5–60 minute
    ladder, favourites by kind, skips as a capped penalty with a two-skip sink,
    and repeat listening as the number of distinct completed sessions per
    confession, ≥2, feeding a `listen_again` rail with the count. Every tie
    breaks on catalogue order then id. `store.SignalStore` reads session_items ⋈
    live sessions ⋈ confessions, only COMPLETED/SKIPPED after
    `NormalizeItemStatus`, the last 200 completed durations and the favourites;
    it writes nothing, so there is no second ledger to drift. The endpoint moves
    to `internal/api/recommendations.go`, keeps the v1 shape, reports
    `personalized` true only when a behavioural signal had evidence, and adds
    `signals` (present list plus quantities), per-id `reasons`, `listen_again`,
    `suggested_duration_seconds`, `daypart` and `preferences`;
    `personalization_enabled=false` means the signals are not read at all and
    `recommendations_enabled=false` means catalogue order with no reasons. Proving
    commands: `go test -race -count=1 ./...` (35 ok, zero FAIL),
    `TestSevenListenerSignalsAreTheProductContract` (each signal alone moves the
    ranking), `TestRankingIsDeterministic`,
    `TestSignalStoreReadsDecidedItemsOfLiveSessions`,
    `TestRecommendationsRankOnWhatTheListenerDid` (three real completions, one
    skip, one favourite through the playback endpoints → Healing overtakes Peace,
    `completion_rate` 0.75, `repeat_listening` 1, `times` 3, and the switch
    empties `present`), `python3 scripts/check_dart_symbols.py` (133/133), route
    export plus genspec unchanged at 320/250/320. Typed client decodes the new
    fields and still decodes a v1 payload. See
    docs/43-PERSONALIZATION-SIGNALS.md)

Open gaps carried forward (reconciled against the supplied ledger 57; this
checkout does not contain `docs/57-GAP-LEDGER-RECONCILIATION.md`): **G-14,
G-15, G-19, G-24, G-28, G-33, G-48.** G-7 was closed in ledger 66 with runtime
Redis and object-storage request-path tests, alongside reviewed Redis limiter
and voice-provider recovery coverage (details: `docs/66-RUNTIME-DEPENDENCY-OUTAGES.md`).
G-9 was removed after the handler's healthy and 503 paths were exercised by
`go test -modfile=/tmp/local.mod -race -count=1 ./internal/health` (details:
`docs/58-HEALTH-CHECK-FAILURE-TEST.md`). G-57 was removed after
`design/test_design.py` enforced web custom-property color parity with
`design/tokens.json` (details: `docs/59-WEB-DESIGN-TOKEN-PARITY.md`). G-25 was
removed after the 1,656-line handler file was decomposed and the full Go race
suite passed (details: `docs/60-API-HANDLER-COMPOSITION-REFACTOR.md`). The
reconciled ledger reports G-12, G-13, G-17, G-18, G-20, G-23, G-26 and G-27 as
closed; ledgers 58–67 additionally close G-7, G-9, G-16, G-25, G-49, G-52,
G-53, G-54, G-56 and G-57. The supplied handoff commits are still absent from
this branch, but G-52 is independently fixed and verified here; see
`docs/67-DELETION-FAILURE-ATTRIBUTION.md`.

Closed: **G-1** (queues are snapshots), **G-2** (23/23 status columns constrained),
**G-8** (route parity), **G-11** (clients/dart is not a Flutter app),
**G-30** (one password policy replaces three inline `len < 8` checks),
**G-31** (session rotation already links successors; the three dead
plaintext-token functions were removed),
**G-32** (all 44 admin routes asserted to reject a non-admin),
**G-40** (published public UGC now has a public anonymous reader — `GET /community/confessions` + mobile 2-tab + web both-feeds).
**G-41** (PHASE 33: `audit_logs` covers content/moderation — one sink, `recordAudit`, every moderation and status action; refusals record nothing).
**G-42** (PHASE 34: the seed installs Grace's active licence; the demo catalogue passes its own `voices_licensed` gate).
**G-43** (PHASE 34: drag-reorder with a grip in collection detail; add-to-collection from the confession page).
**G-44** (PHASE 34: `cover_url` written by POST/PATCH, cleared by empty, refused unless http(s)/same-origin).
**G-45** (PHASE 34: favourites navigate all four entity kinds).
**G-29** (PHASE 36: production receipt verification is real Apple/Google
provider verification, and unconfigured deployments refuse rather than grant).
**G-3** (PHASE 36: the persistent six-state trial lifecycle and its one
Premium projection writer are implemented).
**G-37** (PHASE 37: the content lifecycle is an explicit forward-only edge table,
enforced by the audited status writer and covered by `TestContentTransitions`).
**G-38** (PHASE 37: `IsServedToNewSessions` is the session-building authority;
deprecated content is excluded from new queues while existing snapshots remain
playable).
**G-39** (PHASE 37: all 23 constrained status columns are vocabulary-audited in
both directions against live PostgreSQL CHECK constraints, with the trial state
covered separately).
**G-21** (PHASE 38: all 66 application tables carry a nullable deletion
 tombstone and the retention writer preserves a reversible row).
**G-22** (PHASE 38: all 66 application tables carry the uniform `row_version`
 concurrency field, and delete/restore writes advance it).
**G-34** (PHASE 39: all 78 canonical confessions have four object-backed
bootstrap audio assets, each linked to a content version and storage key).
**G-36** (PHASE 39: content and canonical-audio bootstrap failures are fatal at
startup, so a healthy process cannot hide an empty or partial catalogue).
**G-35** (PHASE 40: every canonical confession has explicit bounded editorial
review metadata, and `Author` is provenance-neutral rather than an unsupported
team or church claim).
**G-33** is new: the 24-entry blocklist is a floor, not a breach corpus.

New in PHASE 41: **G-46** (the trial could be displayed but not measured — no
day-completion record, and `POST /analytics/batch` acknowledged events into a
no-op sink, so a conversion funnel had no denominator), and **G-47** (the
seven-day journey taught six categories and a summary, never the
personalization, Premium voice or custom builder that the paywall charges for).
Both were **closed in PHASE 41**.

Raised in PHASE 41 and carried open:

**G-48 — The journey declares behaviour it does not perform.** `TrialDay` now
carries `PremiumVoice`, `Custom` and `SessionCount`, but no server code selects
a Premium voice for Day 5, opens the builder for Day 6, or creates the second
session Day 2 asks for; and nothing builds a session *for* a journey day at all
— the engine is reached through the normal builder. The flags are contract for
the client, which is a real improvement over advertising nothing, but it is not
the same as the journey running itself.

New in PHASE 42: **G-50** (a listener being harassed had one tool - file a
report and wait for a human - and no self-service boundary), and **G-51** (every
moderation decision was terminal; the person it was made about could not
answer). Both were **closed in PHASE 42**.

Raised in PHASE 42 and carried open:

**Closed in ledger 67: G-52 — Deletion failure attribution.** The old
`isMissingTable` substring check could mistake a missing-column error for a
missing table, swallow it, and continue inside PostgreSQL's already-aborted
transaction. Deletion now preflights all policy table/column references before
mutation and stops on the first execution error with its policy table named.
PostgreSQL tests cover missing schema objects, no partial deletion on preflight
failure, and stopping before a later policy can mask the original cause. Full Go
race suite, build and vet passed. See
`docs/67-DELETION-FAILURE-ATTRIBUTION.md`.

**Closed in ledger 63: G-53.** The Settings safety screen lists and unblocks
accounts, and displays/submits appeals. Rejected personal confessions expose an
in-context appeal action in My Confessions; community story cards expose an
in-context block action. The feed still omits author IDs: the new authenticated
block-by-post endpoint resolves the author inside `internal/community.Store`,
then writes the block boundary without disclosing identity. Authenticated
community feeds apply each listener's blocks. Full Go race/build/vet and design
checks passed; Flutter/Dart tests and analysis are owed to CI because those
SDKs are unavailable. See `docs/63-MOBILE-SAFETY-UI.md`.

New in PHASE 43: **G-55** (the recommendations endpoint read explicit interests
only and claimed `personalized: true` for it; none of the seven behavioural
signals of master-plan 34 was read and repeat listening did not exist in the
server). **Closed in PHASE 43.**

Raised in PHASE 43 and carried open:

**Closed in ledger 64: G-56.** The Home screen now renders category and
confession recommendation reasons in plain language, plus listen-again counts
and the suggested session duration. Empty-signal recommendations are presented
as starting points rather than as personalized results. A separate provider
keeps a recommendation failure from blanking the rest of Home. See
`docs/64-HOME-RECOMMENDATION-REASONS.md`; Flutter widget tests remain CI-only.

**Closed in ledger 61: G-16.** The reported 92 raw color occurrences included 91
generated constants; the only handwritten hex literal and the named Material
palette references were replaced by generated `IConfess` tokens. `design/test_design.py`
now fails on either kind of bypass, excluding the generated token file and
`Colors.transparent`. See `docs/61-MOBILE-COLOR-TOKEN-CLEANUP.md`. Flutter
analyze/test remain CI-only and are not claimed green locally.

**Closed in ledger 60: G-25.** `server/internal/api/handlers.go` is now 247
lines (from 1,656); its 61 functions were moved without loss into eight
cohesive files, and `TestRouteParityBetweenPrefixes` plus the full Go race suite
passed. See `docs/60-API-HANDLER-COMPOSITION-REFACTOR.md`.

**Closed in ledger 59: G-57.** `design/test_design.py` checks every hex-valued
custom property in `web/app/globals.css` against the color values in
`design/tokens.json`. The current palette includes the 12 web colors that the
reconciliation first found missing; `python3 design/test_design.py` passed, and
a temporary unknown-color probe failed as intended. See
`docs/59-WEB-DESIGN-TOKEN-PARITY.md`.

**Closed in ledger 58: G-9.** `internal/health/health_test.go` now exercises the
handler's database-healthy 200 and database-unavailable 503 responses, including
the JSON status and database error. `go test -modfile=/tmp/local.mod -race
-count=1 ./internal/health` passed. This closes only the specific
`internal/health.Checker.Handler` gap, not every deployment-level probe.
**Closed in ledger 62: G-54.** Reports now accept a `user` target in addition
to `confession` and `community_post`; the store rejects missing and deleted
accounts, the API disallows self-reports, and the existing report/case queue and
decision lifecycle handles the person-level case. The Dart client exposes a
typed `ReportableEntityType.user`. PostgreSQL API/store tests passed; Dart tests
remain CI-only. See `docs/62-REPORT-A-PERSON.md`.

**Closed in ledger 65: G-49.** A startup recovery pass and 15-minute trial
expiry sweep advance due trials even when their owners never return. The bounded
store sweep delegates to the row-locked lifecycle transition, returns the
subscription projection to free, and emits the expiry funnel event once. A
partial due-date index supports the scan. Store race tests cover batching,
future rows and overlapping sweepers. See `docs/65-TRIAL-EXPIRY-SWEEP.md`.

Recorded in PHASE 11: **G-34** (canonical audio coverage), **G-35**
(canonical content has had no theological review; `Author` overstates its
provenance), and **G-36** (an `EnsureContent` failure booted silently). G-34
and G-36 were closed in PHASE 39; G-35 was closed in PHASE 40. PHASE 11 also
fixed a launch blocker that had no gap number: production came up with an empty
catalogue because content was classed as dev-only seed data.

Closed in PHASE 12: **G-4** (`public` visibility added end to end), **G-5** (one
editorial lifecycle, enforced in both the database and the code, parity-tested
against the live constraint), **G-6** (`deprecated` added, distinct from
`archived` because §9 forbids mutating an existing session's queue). G-5 turned
out to be three vocabularies, not two: five of the eight documented governance
states could not be persisted at all and returned a 500.

New in PHASE 12: **G-37** (no enforced transition graph, only a vocabulary),
**G-38** (`deprecated` is defined but nothing reads it), **G-39** (the other 20
constrained `status` columns were not audited).

New in the PHASE 27 re-audit: **G-43** (collection reordering and in-app
"add to collection" have endpoints and typed client methods but no gesture, so
reordering is API-only), **G-44** (`cover_url` is rendered but nothing can set
it — no upload path for collection artwork, so every collection shows the
monogram fallback), **G-45** (the favourites tab lists all four entity kinds,
but only confessions navigate; a favourited voice or session renders and can be
removed yet does nothing when tapped, because no detail surface exists).
Each is described in the phase document that raised it.

**Closed in ledger 66: G-7.** Runtime request-path tests now cover Redis
invalidation publishing failing after startup (the committed write and writer's
local cache remain healthy; remote cache copies can remain stale to TTL), and
object-storage signing failing while sessions are served (the response remains
usable but contains no audio URLs or raw keys, then signing recovers). Existing
coverage was reviewed for Redis limiter fallback/recovery, Redis pub/sub
reconnection, storage error classification, and voice-provider retry queued
once and completed after recovery. Full Go race suite, build, and vet passed.
The phase deliberately did not claim API-level coverage of `URLGenerator` or
the playback resolver: both are initialized at startup but neither is called by
an API route; their different signing-failure behavior is recorded in
`docs/66-RUNTIME-DEPENDENCY-OUTAGES.md`.

**Closed in ledger 67: G-52.** Deletion now validates its schema before running
policies and attributes the first failed statement without continuing an aborted
transaction. Missing-table/column preflight tests, no-partial-deletion coverage,
and a failure-order test passed. The full Go race suite, build, and vet are green.
See `docs/67-DELETION-FAILURE-ATTRIBUTION.md`.

## How the phases are gated

Interrelated phases now run as a **group**: back to back, one evidence report per
group, but still one commit, one document and one delivery script per phase. The
first group is the mobile block (PHASE 19–21). A phase that fails stops the
group; a condition that would invalidate the next phase stops it and asks. The
full process — conception, audit, build, verify, deliver — is in
`docs/ENGINEERING-PIPELINE.md`.

## Reproducing any of this

```
make verify      # fmt-check, design-check, build, vet, lint, test
```

Requires Go 1.26+ and a PostgreSQL 17 reachable at `TEST_DATABASE_URL`.
Tests fail rather than skip without a database — a green suite always means a
real database was exercised.
