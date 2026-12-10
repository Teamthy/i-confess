# Handoff — UI/UX refresh across site, web app and mobile

**Date:** 2026-12-10 · **Branch:** `claude/project-thread-49evrt` · **Commits:** `760aa97` (+ handoff, merge of main c1cb414) · **PR:** [#126](https://github.com/Teamthy/i-confess/pull/126)

## Goal

Review the existing UI and brand, then make the website, web app (including its phone/PWA layout)
and the Flutter app look and feel like a polished, modern product, without changing the brand
colours, theme or logo.

## What changed

**Brand kept as is.** No new colours: every new value is a brand token or a translucent mix of one.
Inter + Space Grotesk on web, the I CONFESS mark, and the navy ramp are unchanged.

**Web (`web/app/globals.css` "v7 — MODERN REFRESH" block at the end, `web/components/app.tsx`, `web/app/layout.tsx`)**
- Primary buttons use a brand-500 → brand-600 → brand-800 gradient with a soft glow and a spring press.
- The site header turns into a floating glass pill once scrolled; nav links get pill hovers.
- Cards, tiles, rows: 20px radius, hairline border, layered shadow, hover lift.
- Inputs: taller, 14px radius, focus ring. Auth pages: glass card over a soft brand wash.
- App shell: gradient sidebar with an active-item marker; the nav list fades out above the tour card.
- Phone layout (≤900px): new sticky glass app bar (mark, search, notifications) and a floating
  bottom dock with a gradient create button.
- App home: new practice strip (day streak, saved, days listened), each linking to its page.
- Player: rounded stage with a slow "breathing" glow (disabled by reduced-motion).
- Bugs fixed: password label sat inline with its input (an old `.password-field{display:flex}` rule);
  `btn-primary` was navy-on-navy inside `.big-tile`; bottom-nav active state ignored nested routes;
  a saved dark theme only applied on pages with the site header (now set in `<head>` before paint).

**Mobile (`design/tokens.json` → generated, `apps/mobile/lib/src/core/theme/theme.dart`, `features/shell/app_shell.dart`)**
- Dark theme moved from neutral near-black to the web's navy family (`web.paperDark` background,
  `web.nightSurface`/`nightBorder` surfaces). Player stays brand-900, so it still differs from discovery.
- Light theme: brand-tinted surface (brand-50), brand-100 borders, brand-900 primary text.
- Pill buttons, 20px cards, bottom sheet/dialog/switch/list-tile themes, Android fade-forwards transitions.
- Floating rounded nav bar, animated selected pill, gradient Confess action.
- Bug fixed: `AppSurfaces` was registered as one light constant, so in dark mode every widget that
  reads `AppSurfaces.of` drew light-mode colours (dark text on dark). Each theme now carries its palette.

## Verification

- `python3 design/test_design.py`: passed (132 tokens; contrast 30/30 AA).
- After merging main (#124, lint now blocking): `npx eslint .` in web/ gives 0 errors, 120 warnings.
- Web: `tsc --noEmit` clean; `next build` succeeds; eslint on touched files reports the same 30
  pre-existing problems before and after.
- Flutter 3.50.2 stable (downloaded into the sandbox): `flutter analyze` 0 errors/warnings;
  `flutter test` 251/251 pass. `test/goldens/welcome.png` was re-rendered here and reviewed by eye;
  if CI's renderer differs, run the "Golden update" workflow.
- Screenshots taken with Playwright against `scripts/dev-api.mjs` (desktop 1440 and phone 390, light
  and dark). Copies are in the project files under `ui-redesign/`.
- Not done: no real iOS/Android device run (no emulator here); admin console and Bible pages were
  only covered by the shared styles, not reviewed screen by screen.

## Open items

- `globals.css` is still a stack of version layers (v3…v7). Folding them into one pass is worth doing
  once this look is approved; it was left alone to keep this change reviewable.
- Mobile home's category grid was empty in the test harness (no categories fixture); check on device.

## Picking it up

Open the PR's screenshots, then run `npm run dev:api` + `IC_API_URL=http://127.0.0.1:8081 npm run dev`
in `web/` and walk `/`, `/app`, `/login` at phone width.
