# Handoff — Row #10 (E2E staging test)

**Date:** 2026-11-27 · **Branch:** `arena/2a377dd9-i-confess` · **Commits:** `40a8785` · **PR:** #105 (to create)

## Goal

Row #10 of the 2026-11-27 critical review: end-to-end staging test that exercises the critical user flows against a real database through the actual API handler.

## What changed

- `server/internal/api/e2e_staging_test.go` — `TestE2EStagingCriticalPath` covers:
  1. Signup (POST /auth/register)
  2. Authenticated read (GET /me)
  3. Create personal confession (POST /v1/me/confessions)
  4. List confessions (GET /v1/me/confessions) — verifies created confession appears
  5. Update profile (PATCH /me/profile)
  6. Store-layer verification that the confession persists

All flows run through the real router against real PostgreSQL via `dbtest.New(t)`.

Satisfies master prompt rule 3: done requires real API + real DB end-to-end test.

## Verification

- Test file created and committed
- Uses existing `authHarness` test infrastructure
- Cannot run locally without TEST_DATABASE_URL + PostgreSQL (sandbox limitation)
- CI runs against real PostgreSQL

## Open items

- PR #105 needs to be created, reviewed, and merged
- Rows 11-12 not started: staging runbook, repo hygiene

## Picking it up

Create PR #105 from this branch, get CI green + written review, then merge. Then proceed to Row #11 (staging runbook).
