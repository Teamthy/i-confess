# Open work

**Reviewed:** 12 December 2026, against `main` at `22ec4bc` plus the branch that carried this
update. Method: every doc in the repository (and the co-founder handoff PDF) was read and each
promised feature or open item was checked against the code, the live Supabase database and the
Render service configuration. Full audit with evidence:
[I CONFESS: what's left to do](https://claude.ai/artifact/FzXdNDKXEsWhmgs6mJTu9q).

This page replaces the 17 November reconciliation. Item numbers match the audit. The older
ledger IDs (G-xx, VE-xxx) are kept where they apply.

**Where it runs:** Go API on Render (`ENV=staging`, `STAGING_PREVIEW=true`, free plan), database
on Supabase, Redis on Upstash, web on Vercel. See [RENDER.md](RENDER.md) and [SUPABASE.md](SUPABASE.md).

## P0: launch blockers

| # | Item | Status | Owner |
|---|---|---|---|
| 1 | Bible text not in the live database (0 verses on 12 Dec) | `BIBLE_LOAD_ON_BOOT` shipped in PR 158; set it on Render, then remove it when the log says `failed=[]` | Owner sets the variable |
| 2 | Every confession plays a bootstrap tone (`audio_source=bootstrap_fixture`, 312 rows), no licensed voice | Open. Needs the minister-voice licence or a paid narration provider, then a render-and-QA pass of the 78 confessions | Owner decision |
| 3 | Media on the container disk (`STORAGE_PROVIDER=local`), lost on deploy; VE-007 live R2 check never run | In progress in the media/R2 thread | R2 thread + owner account |
| 4 | `EMAIL_PROVIDER=log`: no verification or reset email reaches anyone | Open. Needs Postmark and a sending domain | Owner account |
| 5 | Payments off (`BILLING_VERIFIER=disabled`, no `PAYSTACK_*`) | Open. Code is ready ([BILLING.md](BILLING.md)) | Owner account |
| 6 | Staging preview mode on a free instance that sleeps | Open. Switch list in [RENDER.md](RENDER.md) once 3 to 5 are done | Owner |
| 7 | Privacy policy and terms did not match the system | **Drafted 12 Dec** (`server/internal/legal/`), served to `/privacy` and `/terms`. Not legally reviewed; each file's opening comment lists what to confirm | Owner + lawyer |
| 8 | Mobile app pointed at an unregistered domain; no Firebase files; debug-key release fallback | **Default API fixed 12 Dec** (Render URL, `apps/mobile/README.md`). Firebase and store signing still open | Owner accounts |

## P1: before real users

| # | Item | Status |
|---|---|---|
| 9 | No branch protection on `main` | Owner: Settings › Branches, require the CI checks |
| 10 | Web "Delete account" led to an Export-only page | **Fixed 12 Dec** (`web/components/delete-account.tsx`, uses `/me/deletion`) |
| 11 | No CSP; token in localStorage; lint skipped in builds | **CSP + HSTS added, lint runs in `next build` (12 Dec).** httpOnly-cookie sessions remain a follow-up for the auth thread |
| 12 | Custom admin roles grant nothing; routes check role names, not permissions | **Fixed in PR 163** (custom roles grant their configured permissions) |
| 13 | No admin has 2FA enrolled on the live service; no QR code | QR setup, recovery codes and trusted devices landed in PR 159. Each admin still enrols once on the live service |
| 14 | No backups or recovery runbook for Supabase/Render | Open. [DISASTER-RECOVERY.md](DISASTER-RECOVERY.md) now names the gap; owner picks a paid plan or a scheduled `pg_dump` |
| 15 | G-24: runtime role owns the schema (`DB_SCHEMA_MODE=migrate`) | Open ([MIGRATION-ROLE-SEPARATION.md](MIGRATION-ROLE-SEPARATION.md)) |
| 16 | Minister voice previews play on the public voices page before licensing | Open (design/voice owner) |
| 17 | Supabase `function_search_path_mutable` warnings (5) | **Fixed 12 Dec** by migration 0046 (applies at the next boot) |
| 18 | No error tracking or uptime alerting | Open. Owner picks Sentry/OTel; an uptime check on `/health/ready` is the minimum |
| 19 | 19 dependabot PRs | Open. Merge in batches with CI green |

## P2: promised but unfinished

| # | Item | Status |
|---|---|---|
| 20 | Monthly auto-export toggle saved a setting nothing read | **Toggle removed 12 Dec** until a server job exists |
| 21 | Partners, Family, Seasons, Routines, verse notes, Downloads are browser-only on web | Open. Partners/Family wait on the invitation design decision |
| 22 | Web streak count in most places is computed in the browser, not by the consistency engine | Open (design thread owns those screens) |
| 23 | G-48: trial day-journey flags declared, not executed | Open; needs a product decision on guided vs automatic |
| 24 | Points have no redemption; `early_access` not enforced; "active today" is UTC | Open |
| 25 | Feature flags: partial rollouts served as off. Note: no feature path reads the flags at all; only the admin console does | Open. Decide which features the flags should gate before building percentage rollout |
| 26 | No admin editor for `site_content` | Open |
| 27 | Mobile session-builder ladder compiled in instead of `GET /sessions/options` | Open (needs a session with the Flutter SDK) |
| 28 | Listener choice of minister voice; feeder renders not published to `audio_assets` | Open, after item 2 |
| 29 | Prayer and devotionals (handoff PDF §5 "MVP core") do not exist | Owner decision on launch scope |
| 30 | `/welcome` interest picker linked from nowhere | Design thread |
| 31 | Yorùbá search needs tone marks (`unaccent`) | Open; needs the extension on Supabase |
| 32 | Route/IA drift: new endpoints get coverage exceptions; no web/admin IA (G-19) | Open |
| 33 | Design review items G-15 (motion), G-14 (icons), VE-019 (word timestamps); CSS layer cleanup | Design thread |

Still open from the old ledger: **G-28** (the four-layer architecture text in `08-GO-BACKEND.md`
does not describe the code; decide whether to amend it) and **G-33** (breached-password corpus;
PR 156 added a stored blocklist, the full corpus is the owner's decision).

## Owner checklist

Accounts and settings only the owner can create:

- [ ] Render: set `BIBLE_LOAD_ON_BOOT=all`, watch the log, then remove it.
- [ ] Register the production domain (neither `iconfess.app` nor `i-confess.app` resolves) and point the API and email at it.
- [ ] Postmark (or another email provider): `EMAIL_PROVIDER=postmark`, `POSTMARK_TOKEN`, `EMAIL_FROM`.
- [ ] Paystack: create the NGN plans, set `PAYSTACK_SECRET_KEY`, `PAYSTACK_WEBHOOK_SECRET`, `PAYSTACK_CALLBACK_URL`, `PAYSTACK_PLAN_*`, point the webhook at `/v1/subscriptions/webhooks/paystack`, and set a real `BILLING_VERIFIER`.
- [ ] Firebase projects for Android and iOS; add the config files and `FCM_SERVICE_ACCOUNT` on Render; Apple push key if iOS push is wanted.
- [ ] App Store Connect and Google Play: products, and the Android upload key.
- [ ] GitHub: branch protection on `main`; consider making the repository private.
- [ ] Paid Render instance (no sleep) and a Supabase plan with backups, or a scheduled off-site `pg_dump`.
- [ ] Legal review of the drafted privacy policy and terms; confirm the entity, minimum age and contact address.
- [ ] Decide: minister-voice licence or narration provider; launch scope (Prayer, Devotionals); Partners/Family invitations; breached-password source (G-33).
- [ ] Confirm `TRUSTED_PROXY_HOPS=1` matches what Render sends.
