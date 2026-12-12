# Handoff — Consistency engine (streaks, rank ladder, rewards, leaderboards)

**Date:** 2026-12-12 · **Branch:** `claude/project-thread-tq2hjh` · **Commits:** see PR · **PR:** opened from this branch

## Goal

Owner asked for a consistency engine that tracks daily confession streaks, a ladder of
12-13 ranks up to "Master Confessor", leaderboards (incl. per category), and rewards at
higher ranks (gifts, points, special access). Read "Top layer cannot have gifts or
points" as voice-to-text for "top layers can have gifts or points".

## What changed

- Server-side engine replaces client-derived streaks: `internal/consistency` (rules),
  `store/consistency.go`, `api/consistency.go`, migration `0042_consistency.sql`
  (6 tables, 4 FKs; table/FK counts now 134/169). Credit hooks in `completeSession`
  (heard items, capped by elapsed time) and `recordPlayback` (sessionless confession
  listens). Rank perks layered into `entitlementsFor`. Deletion policy erases the 4
  per-user tables.
- Admin console `/admin/consistency`: ladder editor, rules, gift queue, flagged/hidden
  profiles with audited actions. Nav entry in `web/lib/admin-nav.ts`.
- Web `/app/streaks` now shows the server data (practice, ladder, leaderboard tabs); the
  old local view remains for signed-out users. New `gift` icon in `components/ui.tsx`.
- Mobile: Activity card uses the server streak and rank (navy gradient), new
  `/activity/consistency` and `/activity/leaderboard`. Dart client `consistency.dart`.
- `design/ia.json` screens `activity/consistency`, `activity/leaderboard`;
  `design/routes.json` and `contracts/openapi.json` regenerated. Docs: `docs/CONSISTENCY.md`.
- Owner chose faith-style rank names (Seeker ... Master Confessor) over skill-style ones.

## Verification

- `go test ./...` against local PostgreSQL 16 + Redis: all packages pass. New tests:
  `internal/consistency/consistency_test.go`, `internal/api/consistency_test.go`
  (streak/rank/points/freeze, capped and unverified listens, opt-in privacy, category
  opt-in, premium days for free vs paying listener, premium voices perk, gifts once,
  admin roles, rules validation, flagging, session completion credit).
- golangci-lint v2.13: 0 issues. `python3 design/test_ia.py`, `design/test_design.py`,
  `scripts/check_dart_symbols.py` pass.
- Web: `tsc --noEmit` clean, `npm run lint` 0 errors, `next build` succeeds.
- Mobile (Flutter 3.50.3 cloned here): `flutter analyze` no errors or warnings (only the
  repo-wide material.dart deprecation infos), `flutter test` 255 passed.
- Not done: no screenshots or click-through of the new web/mobile screens; not run on
  staging; no mobile category-board picker (web has it; API supports it).

## Open items

- Points have no redemption store yet; `early_access` is a flag only.
- Admin dashboard counts "active today" over the last 2 UTC days (time zones).
- Stored streaks go stale until the next listen; boards recompute liveness at read time.

## Picking it up

Seed a few listeners on staging, play sessions over several days, and check the
admin console and the leaderboards with real data.
