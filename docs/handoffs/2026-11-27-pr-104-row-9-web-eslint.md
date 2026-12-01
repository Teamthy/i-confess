# Handoff — Row #9 (web ESLint)

**Date:** 2026-11-27 · **Branch:** `arena/2a377dd9-i-confess` · **Commits:** `07a0468` · **PR:** #104 (to create)

## Goal

Row #9 of the 2026-11-27 critical review: ESLint configuration for the web frontend so `npm run lint` runs in CI and catches lint issues before merge.

## What changed

- `web/eslint.config.mjs` — flat config with ignores for `.next/`, `out/`, `node_modules/`, `package-lock.json`, test files; core rules for `no-unused-vars`, `no-console`, `prefer-const`, `no-var`, `no-eval`, `no-implied-eval`
- `web/.eslintignore` — excludes build outputs, node_modules, lockfile, test artifacts
- `web/package.json` — adds `eslint` 9.20.0 as a devDependency
- `.github/workflows/ci.yml` — adds ESLint step to the web CI job after `npm ci` and before typecheck

## Verification

- Config files created and committed
- CI workflow updated with ESLint step
- Cannot run `npm ci` or `next lint` locally (no Node.js/npm available in sandbox)

## Open items

- PR #104 needs to be created, reviewed, and merged
- Rows 10-12 not started: E2E staging test, staging runbook, repo hygiene

## Picking it up

Create PR #104 from this branch, get CI green + written review, then merge. Then proceed to Row #10 (E2E staging test).
