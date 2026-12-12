# Handoff — professional pass on the remaining pages (web + mobile)

**Date:** 2026-12-12 · **Branch:** `claude/project-thread-n394eb` · **Commits:** see PR · **PR:** opened from this branch

## Goal

Owner: sub pages, auth (login, sign-up, reset) and other pages still looked "childish, toyish and AI-ish".
Bring every remaining page to a mature standard on web and mobile, following the round 5 wireframes
(flat white pages, light tinted blocks, 12px corners, hairlines, real photos, best-fit icons). Later
asks in the same thread: fix the home page sections, use the correct logo on the home page, fix contrast,
and give "The I CONFESS app — carry the practice with you" section a real mobile UI.

## What changed

- **`web/app/refine.css`** (new, imported after `globals.css` in `app/layout.tsx`): one layer for the public
  site, auth screens and status pages. 10px rectangular buttons, 8px chips, 12px flat blocks, no glow blobs,
  washes, glass or hover lifts, one-colour headlines (no two-tone accent words), eyebrows as plain labels,
  readable small text on navy, solid navy footer. Kept in its own file so it does not conflict with open PRs
  that append to `globals.css`.
- **Logo**: the wordmark now uses Montserrat 600 with wide tracking, matching `design/brand/source-lockup.jpg`
  (it was Space Grotesk bold). The old circle-asterisk mark that still appeared in the newsletter block and the
  journal app card is gone.
- **`web/components/marketing.tsx`**:
  - Home: hero badge, orb button and scroll mouse removed; facts row (categories, confessions, minutes) instead of
    faint letter-spaced words; numbered 01/02/03 pillars replaced by icons; category panel is a light block.
  - New `AppShowcase` section (home and `/download`): real phone screenshots of the web app's phone layout
    (`web/public/assets/app/app-home.jpg`, `app-confession.jpg`, captured from this branch), feature list,
    web app button and store badges.
  - `TCard` category cards: photo, name, count and a square arrow (the blob/halo SVG shapes are no longer used).
  - Categories page: plain page head instead of the navy panel. Category detail: copy beside a photo.
  - `CtaBand`: light tinted block with one button. How it works: icons instead of the venn glyphs.
    Community/legal: no numbered steps. Premium: asterisk orb removed. Help: card icon for Subscription.
  - `StatusPage` component used by 404, maintenance, offline and 500.
- **Mobile** (`apps/mobile`): auth form on the plain page under the photo band (no 28px overlapping sheet), white
  fields with a hairline on auth screens, welcome action area flat, auth sheets 16px corners with square icon
  chips, completion/empty-state icons in 12px squares, splash halo removed, category card arrow is a square.
  `test/goldens/welcome.png` regenerated and checked by eye.

## Verification

- Web against the local fixture API (`npm run dev:api` + `npm run dev`): screenshots of all 38 public/auth routes
  at 1280 and 390 wide, before and after; full-page home before/after. Sheets in project files
  `ui-redesign/round7/`.
- `npx tsc --noEmit` clean; `npx eslint .` 0 errors (pre-existing warnings only); `python3 design/test_design.py` passed.
- Mobile (Flutter 3.50.2): `flutter analyze` no errors or warnings (infos only, pre-existing); `flutter test` all
  pass after regenerating the welcome golden. Auth screens rendered to PNG through a throwaway widget test (not
  committed); Material icons render as boxes in that harness, which is expected.
- Not checked: real iOS/Android devices, dark theme screenshots of the new web layer (rules were written for it).

## Follow-up in the same session (fonts, gradients, toasts)

- **Mobile font**: Inter (400/500/600/700) and Source Serif 4 (400, italic, 600) are bundled in
  `apps/mobile/assets/fonts/` with their OFL licences, declared in `pubspec.yaml`; `ThemeData.fontFamily` is
  Inter, so the app no longer falls back to Roboto. Tests load both through `test/flutter_test_config.dart`.
  Ripple is `InkRipple` instead of the sparkle.
- **Mobile gradients** (owner asked for gradients on mobile only): `core/theme/gradients.dart` (`AppGradients.brand`,
  `.premium`, navy only). Used on the home banner, the Premium header card and the yearly plan card. Premium price
  line shows a small muted "Loading store price…" instead of the big metric style; feature checks use the theme
  primary so they show in dark mode.
- **Toasts**: mobile `core/widgets/toast.dart` (`ToastTone` success/error/info, `messenger.toast(...)`, which
  replaces the current snackbar instead of queueing); 30 call sites moved. `me_screen.dart` left alone (PR 134).
  Snackbar theme is an inverse navy surface, floating, 10px corners. Web `lib/ui.tsx` toast takes a tone
  (`toast(msg, "error")`), guesses one from the wording when none is given, shows an icon and a dismiss button,
  errors stay 6s; styles at the end of `refine.css`. `components/app.tsx` not edited (PR 132) and relies on the guess.
- Verified: web toast on the phone layout (screenshot `ui-redesign/round7/web-toast-phone.png`), tsc clean,
  eslint 0 errors; `flutter analyze` 0 errors/warnings, `flutter test` 254 pass, welcome golden regenerated for
  Inter; banner, toasts and Premium (light/dark) rendered through a throwaway widget test (`mobile-*.png` in round7).

## Open items

- `web/lib/card-shapes.ts` and the `CardShapeDefs` SVG defs are now unused by category cards; safe to delete in a cleanup.
- Folding `globals.css` version layers and `refine.css` into one pass is still a worthwhile cleanup once the look is approved.

## Picking it up

Look at `ui-redesign/round7/` with the owner; anything they still call childish goes into `refine.css` or the component.
