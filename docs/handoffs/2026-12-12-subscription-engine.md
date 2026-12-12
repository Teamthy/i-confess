# Handoff — Subscription engine (Paystack web checkout + admin subscribers)

**Date:** 2026-12-12 · **Branch:** `claude/project-thread-vepa44` · **Commits:** see PR · **PR:** opened from this branch

## Goal

Build out the subscription engine: plans, entitlements, billing provider
integration, webhooks and an admin view of subscribers. Apple/Google receipt
verification, store webhooks, the trial and entitlement gating already
existed; this change adds what was missing.

## What changed

- **Paystack web checkout** (`server/internal/paystack`, `server/internal/api/billing_web.go`):
  `POST /subscriptions/checkout`, `POST /subscriptions/checkout/{reference}/confirm`,
  `GET /subscription/manage`, `POST /subscriptions/webhooks/paystack` (HMAC-SHA512,
  new timestamped `Paystack-Signature` and legacy `x-paystack-signature`). Webhook
  events go through the existing `store_notifications` ledger (idempotent, ordered).
  Mapping table in `docs/BILLING.md`.
- **Checkouts table** `0041_billing_checkouts.sql` (owner binding, idempotency,
  funnel); deletion policy retains it as a financial record. Table count tests
  bumped to 125 / FK 161.
- **Admin API** (`server/internal/api/admin_subscriptions.go`, `store/billing.go`):
  list/filter subscribers by effective status, summary (counts, Paystack MRR,
  checkout funnel, webhook outcomes, payment rail setup), one subscriber with
  checkouts + notifications, audited complimentary grant/revoke (refused over a
  paid subscription), plan archive. `adminSetSubscription` and plan saves now audit.
- **Plans**: `Plan.Validate` checks interval, trial days and positive prices;
  `Plan.Normalize` formats display prices; `/subscriptions/plans` returns
  `web_checkout`. `/subscription` now returns provider, plan_id, ends_at, auto_renew.
- **Boot**: refuses a Paystack test key in production or a live key in other
  non-dev environments.
- **Web**: the Subscribers console (`components/billing-admin.tsx`) fills the console's reserved `/admin/subscriptions` slot (readable by support and analytics admins);
  `/admin/pricing` uses the existing `AdminPricing` editor (edit, archive,
  features, all intervals). The old `BillingConsole` sent `price_cents`, which
  the API always rejected; removed. App subscription page reads plans from the
  API and offers "Pay with Paystack" where configured, plus a callback page and
  a manage card (`components/billing.tsx`). Trial card hidden for paying users.
- `design/ia.json` exceptions, `design/routes.json`, `contracts/openapi.json` regenerated.

## Verification

- `go vet ./...` and `go test -race ./...` against local PostgreSQL 16 + Redis: all
  packages pass (one arch failure found and fixed by moving the HTTP client out
  of `internal/billing`; affected packages re-run).
- golangci-lint v2.13 (CI version): 0 issues.
- New tests: `internal/paystack/paystack_test.go`, `internal/billing/pricing_test.go`,
  `internal/api/billing_web_test.go` (checkout, confirm, ownership, webhook
  lifecycle incl. refund rules, signature rejection, admin grant/revoke, plan editor).
- `python3 design/test_ia.py` passes. Web: `tsc --noEmit` clean, `npm run lint` 0 errors,
  `next build` succeeds.
- End to end: real Go server + PostgreSQL + a local fake Paystack + `next start`;
  Playwright clicked Pay → fake Paystack → callback → "Premium is on", manage
  card, admin console. Screenshots in project files `subscriptions/`.
- Not verified: real Paystack (no keys here); the exact live payload field names
  for `refund.processed` and invoice events are from Paystack docs, not a live
  capture. Flutter app untouched (stores remain the mobile rail).

## Open items

- Owner: create Paystack plans (monthly/annual NGN), set the env vars in
  `server/.env.example`, point the Paystack webhook at `/v1/subscriptions/webhooks/paystack`.
- Flutterwave not added; `internal/paystack` is self-contained so a second web rail
  can follow the same checkout table and ledger.
- Migration renumbered to 0041 because PR #131 (voice feeder) uses 0040. Table-count tests (db/conn_test.go, db/retention_test.go) count the live schema, so whichever of #131/#132 merges second must add the other's tables to those counts.
- Admin nav labels changed in `web/app/admin/layout.tsx`; the parallel admin console
  work may touch the same file.

## Picking it up

Run a Paystack test-mode purchase on staging with real test keys and compare the
ledger rows on `/admin/billing` with the Paystack dashboard.
