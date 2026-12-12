# Handoff — Vercel production deploys failing

**Date:** 2026-12-12 · **Branch:** `claude/project-thread-jf4dt9` · **PR:** see branch

## Goal

Every iconfessmain Production deploy on Vercel has failed since 2026-11-18
(last good one 2026-10-06) while Previews pass. Find why and get main live.

## What changed

- Cause: the Vercel project has `IC_API_URL` set for **Production only**
  (added Sep 29, sensitive). Its host does not answer, so the prerender of
  `/pricing` (a server component fetching `/subscriptions/plans`) waited
  60 s x 3 and `next build` exited 1 ("Export encountered an error on
  /(marketing)/pricing/page"). Previews have no `IC_API_URL`, so the fetch hit
  127.0.0.1, was refused at once and the page rendered its "unreachable" state.
- `web/app/(marketing)/pricing/page.tsx`: `dynamic = "force-dynamic"` so the
  build never calls the API; fetch has an 8 s timeout.
- `web/lib/api.ts`, `web/app/t/[token]/page.tsx`: 8 s fetch timeout.

## Verification

- Reproduced at 6ee9216: `IC_API_URL=<listener that never answers> next build`
  fails exactly as on Vercel after 3x60 s.
- With the fix (on PR 148's head and on this branch): same command builds,
  `/pricing` is dynamic. `tsc --noEmit` passes.
- Not run: a real Vercel production deploy (happens on merge).

## Open items

- main's web build is also broken by the PR 145/147 merge collision; PRs 148
  and 152 fix that. Production stays red until those merge too.
- `IC_API_URL` on Vercel Production must be changed to the Render API URL once
  the Render service exists (no iconfess-api service on Render yet). Until then
  login and live data do not work in production.

## Picking it up

Check the production deployment for the merge commit on GitHub
(`repos/Teamthy/i-confess/deployments?environment=Production`).
