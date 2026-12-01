# Handoff — Row #11 (staging runbook)

**Date:** 2026-11-27 · **Branch:** `arena/2a377dd9-i-confess` · **Commits:** `0022b21` · **PR:** #106 (to create)

## Goal

Row #11 of the 2026-11-27 critical review: staging runbook documenting operating procedures for the iconfess-staging environment.

## What changed

- `docs/STAGING-RUNBOOK.md` — comprehensive runbook covering:
  - Environment details (namespace, GitHub environment, required reviewers)
  - Release path (PR → CI → review → merge → deploy → smoke tests)
  - Deploy workflow steps (image build, non-root assertion, k8s validation,
    CFN lint, Trivy scan, migration gate, backend rollout)
  - Migration gate procedure (references MIGRATION-ROLE-SEPARATION.md)
  - Configuration (required env vars, secrets mounting)
  - Smoke tests (health endpoints, OpenAPI, auth flow, confession flow, DB readiness)
  - Rollback procedure
  - Bible text loading
  - Media verification (MEDIA-EDGE-VERIFICATION.md, R2-STAGING-PLAYBACK.md)
  - CI required checks table
  - Related documents

## Verification

- Document created and committed
- Cross-references existing docs (DEPLOYMENT.md, MIGRATION-ROLE-SEPARATION.md,
  MEDIA-EDGE-VERIFICATION.md, R2-STAGING-PLAYBACK.md, OPEN-WORK-RECONCILIATION.md)

## Open items

- PR #106 needs to be created, reviewed, and merged
- Row #12 not started: repo hygiene

## Picking it up

Create PR #106 from this branch, get CI green + written review, then merge. Then proceed to Row #12 (repo hygiene).
