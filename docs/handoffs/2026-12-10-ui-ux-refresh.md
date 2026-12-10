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

---

## Round 2 and 3 (same day): every page, the reference home, dock and auth screens

The owner said pages were not all up to standard, then sent a reference (a mobile shop UI: rounded
hero banner with dots, a row of icon chips with the first filled dark, a card rail, a dark rounded
bottom bar with a raised centre button). Asked for: home and all navigation in that style with the
brand kept; responsive, nothing cut off by notches or rounded corners; load, login and sign-up
screens; sign-up stateful with modals. "Hot screens" was read as these app/auth screens.

**Web** (commit `e85942e`)
- Home: `HomeHero` carousel (3 slides, swipe, dots, 7s rotate paused on hover/reduced motion),
  `QuickChips`, `TopPicks` rail, avatar greeting. Phone dock: dark navy, icons only (labels kept as
  visually hidden text), active dot, raised 62px centre Create button.
- `viewport-fit=cover` + safe-area insets; `html,body{overflow-x:clip}`; fixed a pre-existing bug
  where `.section.container` pages (journal, confessions, sessions) touched the screen edge.
- Auth: `(auth)/layout.tsx` is a split brand panel + form (brand band on phones). New
  `components/modal.tsx` (portalled to body, focus trap-lite, Escape, bottom sheet on phones):
  sign-in failure, consent "What this means", sign-up error and "You're all set" success.
- `BrandLoader` + `loading.tsx` for root, app and auth.
- Rebuilt: footer, legal pages, contact, pricing (no hard-coded prices), mission, help, profile,
  settings (side nav), achievements, empty states.

**Mobile**
- `app_shell.dart`: dark navy dock, icons only with semantics labels and tooltips, active dot, raised
  centre circle ringed in the page colour. Still keyed `app-shell-bar`, 5 InkWells ≥44pt.
- `home_hero.dart` (new): swipeable hero carousel + quick chips; home greeting has a brand avatar.
  The old `_DailySessionCard` and Bible button are now hero slides.
- Splash and welcome on a navy `BrandBackdrop`; `AuthScaffold` now has a navy header band with
  the form on an overlapping rounded sheet (applies to every auth screen).
- Modals: `showAuthSheet` + `SheetPoint`. Sign-in "Trouble signing in?" sheet; sign-up
  "What happens to my data?" sheet. Form errors stay in the inline banner on purpose (tests and
  accessibility rely on it).
- Tests: tab lookups moved from visible text to semantics labels scoped to the dock
  (`navigation_test`, `auth_flow_test`). Golden re-rendered and checked by eye.

**Verification (round 3):** web `tsc` ok, `next build` ok, `npx eslint .` 0 errors / 120 warnings;
Playwright screenshots of `/app`, auth screens and modals, pricing, contact, privacy, mission,
profile, settings, achievements at 1280 and 390. Flutter: analyze 0 errors/warnings, test 251/251.
Mobile screens previewed via temporary golden renders (test font shows icons as boxes). Not run on
a real device. Screenshots: project files `ui-redesign/round3/`.

## Round 4: real images, fitting icons, less generic look

Owner asked for best-fit icons and images and a UI that "should not look AI-ish".
- Web: the sparkle icon had been reused for streaks, routines, subscription, feedback and "For you".
  Added flame, repeat, card, msg, mail, star, layers, headphones to `Icon` and used them
  (admin billing too). Login/sign-up brand panel is now a full photo (`immersive.jpg`) with a navy
  wash instead of numbered bullets and glow blobs. Home banner photo fills the right side and fades
  into navy (was a floating blob). Primary buttons are solid navy (v8 block at the end of
  globals.css overrides v7 gradients/glows); modal icons are flat tinted circles. Top Picks shows
  one confession per category first so photos don't repeat.
- Mobile: bundled 4 photos from web/public/assets, resized (~250 KB total) in
  `apps/mobile/assets/images/`, declared in pubspec. Used on the hero slides (faded right side),
  the auth header band and the welcome screen. Removed gradients/glows from the dock, chips,
  avatar, sheets and splash; slide CTA icons match their action.
- Checks: web tsc, next build, eslint 0 errors; Flutter analyze 0 errors/warnings, 251/251 tests,
  welcome golden re-rendered and reviewed.

## Round 5: phone bugs, then the owner's two wireframes

**Phone bugs (owner's Android screenshot of the Bible reader on the Vercel preview).**
- `html{text-size-adjust:100%}`: Chrome on Android was inflating text inside fixed-size controls.
- Bible toolbar is a two-row grid at ≤720px; mini player hides previous/next at ≤560px.
- Admin console stacks at ≤900px (sidebar becomes a top strip with a scrolling section list).
- `.app-main .container*` no longer doubles the phone gutters; single-column grids use `minmax(0,1fr)`.
- `CatalogNotice` is a designed state card (photo, plain words, two actions); user-facing copy no
  longer mentions "the API".
- The round button over "Genesis 2" in the screenshot is not in this codebase (no fixed element
  matches); it is most likely the Vercel preview toolbar. Not verified on the owner's device.
- The preview deployment has no API, so Bible text, admin and real sign-in cannot work there
  (login falls back to a device-only demo session). That is deployment setup, not design.
- Tools used: `/tmp/scripts/overlap.js` and `wide.js` (Playwright, 360px) over all routes; after
  the fixes they report only the home carousel track (expected) — then the carousel was removed.

**Wireframes (owner: "use this exact wireframes ... without drift").** Two references: a
marketplace app (home with search + filter, banner, 2-column product cards; tile grid; detail;
thumbnail list rows; profile with avatar over a stat bar; flat 4-tab bar) and a food app (splash,
stat cards, chips, settings as stacked fields + chevron lines, empty state, flat 5-tab bar).
This supersedes the earlier dark floating dock and hero carousel.
- Web (`components/app.tsx`, "v9 — WIREFRAME LAYOUT" block in globals.css): phone top bar is
  menu + greeting + bell on home, back + centred title + search elsewhere (`barTitle`); the menu
  opens the sidebar as a drawer. New `WfCard`, `WfTile`, `WfRow`. Home = search + filter, banner,
  "Featured confessions" grid. Categories = photo tiles. Category/confessions/saved = card grid.
  Confession detail = photo, words, scripture, related squares, sticky full-width Play.
  Sessions/history = thumbnail rows. Profile = avatar over stat bar + chevron lines. Account
  settings = stacked fields + lines + "Delete account" link. `EmptyState` = big icon, line, button.
  Bottom nav is a flat white bar, five icon + label tabs.
- Mobile: `core/widgets/wf.dart` (`WfCard`, `WfLine`, `WfPhoto`, `categoryPhoto`); 39 category
  photos bundled at 480px (assets/images/cat, ~1 MB total); home = top bar (menu sheet, greeting,
  bell), search + filter, banner, 2-column category grid; flat labelled tab bar; Me header is the
  avatar over a stat bar.
- Not yet converted to the wireframes: web Explore (moments/moods), journal, builder, player,
  community, Bible pages; mobile Explore, category detail, library and settings screens.
- Checks: web tsc, build, eslint 0 errors; design test passes; Flutter analyze clean, 251/251.

**Round 6: remaining screens brought to the wireframes.** Closes the "not yet converted" list above.
- Web: Explore is now chip tabs (Moments, Moods, Categories, Sessions) over thumbnail rows or
  photo tiles (`ExploreWf`; `MomentCard`/`MoodCard` removed). Recommendations is the 2-column card
  grid. A "flat pass" block at the end of globals.css, scoped to `.app-shell`, gives journal,
  session builder, community, player, Bible pages, settings and subscription the same surface:
  12px corners, 1px border, no shadows, 10px fields, 8px chips (navy when selected), eyebrow labels
  hidden, full-width primary buttons and 1 or 2 column grids at phone width.
- Mobile: `WfTile` and `WfRow` added to `core/widgets/wf.dart`. Explore = bordered search, flat
  featured card, photo tile grid. Category detail = thumbnail rows. Theme: cards 12px, buttons and
  inputs 10px rounded rectangles (were pills), list tiles are hairline rows, tab bars are a
  segmented control (library, activity, community lost their per-screen colour overrides).
  `welcome.png` golden regenerated because the button shape changed.
- Follow-up fix: CI caught two analyzer warnings (unused import and variable) left by this round;
  removed. Analyze was re-run after that fix: no warnings or errors.
- Checks run: web tsc, `next build`, eslint (0 errors, 129 warnings); `design/test_design.py`
  passes; 360px Playwright scans of all non-admin routes report no horizontal overflow and only the
  intended overlaps (favourite button on card art, password toggles); Flutter analyze clean,
  251/251 tests.
- Not verified: no run on a real phone or the Flutter app on a device/emulator (widget renders
  only); admin pages were not restyled to the wireframes; mobile settings still shows section
  dividers doubling the row hairlines.
- Leftovers: unused `HomeHero`, `QuickChips`, `TopPicks`, `PracticeStrip` in `components/app.tsx`
  (lint warnings only); globals.css version layers (v3 to v9) should be folded into one pass once
  the look is approved.
