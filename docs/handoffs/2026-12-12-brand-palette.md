# 2026-12-12 — Official brand palette

## What was asked
The owner sent the official palette as two images: five primary swatches and four secondary ones. The ask was to apply it across web, admin and mobile, including the mobile gradients.

## Sampled values
- Primary: #00072C, #061651, #0A2373, #123498, #DDE2F6. The first four match brand-900/800/600/500 already in
  `design/tokens.json` to within one step of screenshot noise, so those stay as they are. The lavender tint is new:
  brand-100 is now `#DDE2F6`, and brand-50 is `#EEF1FB`, a lighter step of the same hue.
- Secondary (new `color.secondary.*`): cobalt `#1A43BF`, electric `#0D34E9`, ultramarine `#0A0BA4`, ink `#01011D`.
- Neutrals were green-grey (hue about 165°). They are re-tinted to cool navy greys (hue 228°) at the same lightness,
  so text contrast is unchanged and the greys sit with the brand.

## Where it's applied
- Tokens are regenerated: `design/generated/*` and `apps/mobile/lib/src/core/theme/tokens.dart`.
- Web/admin: `globals.css` hex values follow the tokens, and new `--cobalt/--electric/--ultra/--ink` variables are added.
  `refine.css` uses electric for focus rings (tint2 in dark mode), cobalt/ultramarine for in-text links, cobalt
  for the active bottom tab and the info toast icon.
- Mobile: `AppGradients.brand` runs ink → brand-700 → cobalt and `.premium` runs brand-800 → ultramarine. Focused fields
  use electric in light mode (primary in dark mode, where electric would fall under 3:1).

## Verification
- `python3 design/test_design.py` passed (AA contrast, parity), `npx tsc --noEmit` clean.
- `flutter analyze` 0 errors/warnings; `flutter test` 255 pass after regenerating `test/goldens/welcome.png`
  (the neutral change moved 1.5% of pixels).
- Before/after sheets: project files `ui-redesign/round8-palette/`.
- Not checked: real devices.

## Follow-up in the same session: categories, icons, home, sidebars, logo

- **Category detail** (website `CategoryDetail`, web app `AppCategory`, both in `components/*`): shared
  `CategoryHero` (photo + navy scrim, category icon, facts, actions), guided sessions, scripture list,
  related categories. Mobile `category_detail_screen.dart` gets a photo hero with icon and count.
- **Per-category icons:** web `lib/category-icons.ts` (Lucide, ISC, copied from lucide-static) and the
  `CatIcon` component in `ui.tsx`. Mobile `core/widgets/category_icon.dart` (Material). Shown on category cards,
  tiles, the hero and rows.
- **Bug:** `sessionBySlug` only knew the first 12 categories, so Start session did nothing on the other 27.
  It now builds any `<slug>-<5|10|15>-min` session.
- **Images:** `cat-destiny.jpg` had a dreamstime watermark, now replaced with the owned coastal-path photo.
  `cat-business.jpg` showed a Craftsman logo, now the desk photo. `cat-leadership.jpg` was clip art, now the
  people photo. Mobile copies are updated too. Still weak, but this sandbox can't reach a stock photo source
  (unsplash/pexels blocked): confidence (clip art), identity, overcoming-fear (sketch), forgiveness, discipline.
- **Home:** the hero uses `marketing/hero.jpg` instead of the abstract chrome video. The band card is stacked.
  The voice section is rebuilt as `.trust-cards`. The app phones sit side by side. Hover/focus states are
  consistent on cards.
- **Sidebars:** the web app sidebar has collapsible Library / My practice / Account / Recently played sections
  (state saved in localStorage as `ic-side-groups`), and the tour card is now a compact link. Admin sidebar
  groups collapse (`ic-adm-groups`). Only the `Sidebar` function in `admin-shell.tsx` changed; RBAC logic is untouched.
- **Logo:** the mobile wordmark now uses bundled Montserrat 600 (OFL), matching the lockup. The admin wordmark
  matches too. The welcome golden was regenerated.
- **Checks:** tsc clean, eslint 0 errors, design check passed, flutter analyze 0 errors/warnings, flutter test
  255 pass. Screens are in project files `ui-redesign/round9-categories/`.
