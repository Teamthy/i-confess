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

## Second follow-up: lockup, app pages, Explore moments

- **Logo:** new `Lockup` in `web/components/ui.tsx` (mark, Montserrat 600 wordmark, tagline set to the
  wordmark's width), the same lockup as the mobile splash and `design/brand/source-lockup.jpg`. It is used by
  `Logo` (footer, app sidebar, final CTA), the site header and both logo links in `app/(auth)/layout.tsx`.
  Sizing lives in `refine.css` under "Official lockup". The auth thread was told about the layout.tsx change.
- **Stray icon in the app sidebar:** it was the Next.js dev indicator ("N") over the account avatar.
  `devIndicators: false` in `next.config.mjs`. Production never showed it.
- **App pages:** `web/components/app-pages.tsx` (styles: `refine.css` "App pages", prefix `.ap-`) replaces
  Home, Explore, Search, Categories, Sessions, the session detail, Downloads, History and Favorites.
  `WfCard`, `WfTile`, `Head` and `HandoffCard` are now exported from `app.tsx` for it (a circular import, which is
  fine for render-time use). Old `ExploreWf`, `AppHome`, `SearchPage`, `DownloadsPage`, `AppSession` and
  their helpers were removed.
  - Explore moments are photo cards (`MomentCard`, photos and icons in `MOMENT_META`). Mood cards follow, then session cards.
  - Search is an in-page search: confessions, areas, sessions and Scripture by book/chapter, with tab filters,
    recent and suggested searches, and an empty state. The query is kept in `?q=`.
  - Sessions show one card per area with 5/10/15 length pickers, instead of three rows per area.
  - `MixBtn` gained `small` and `light` props.
- **Bible home** inside the app shell: hero on the prayer photo, sections aligned to the page column (CSS only).
- **Mobile:** `core/widgets/moment_card.dart` (the same four moments) as a rail on Explore. A tap opens the
  lead area, because mobile has no mix queue yet. Search is restyled (filters, suggestions, result cards, empty
  and error states). Downloads has a gradient hero with a slot meter and a proper empty state.
- **Go build:** main was red with `undefined: admin` in router.go. That fix belongs to PR 146 (auth thread),
  so it is not on this branch.
- **Checks:** tsc clean, eslint 0 errors, design and IA checks passed, flutter analyze 0 errors/warnings,
  flutter test 255 pass. Screens: project files `ui-redesign/round10-app-pages/`. Not checked: real devices,
  and the mobile screens with real images (the test harness doesn't render assets).
- **Header fix (PR 152):** on `/` the header always used white links and a white logo, so when the API was
  down and the page showed "Content is unavailable", the header disappeared on white. The header now switches to
  light-on-dark only while an element with `data-dark-hero` (the home `.dhero`) is on the page (watched with a
  MutationObserver, because the hero mounts after the catalogue loads). The hidden skip
  link's shadow no longer shows over the logo. I checked with the fixture API, which has no `/site/catalogue`, so
  it reproduces the unavailable state.

## Sidebar v2 and full-width app pages (after PR 152)

- **Owner ask:** the sidebar looked congested, there were too many icons, icons need hover labels, and the signed-in home should fill the width.
- **Sidebar** (`web/components/app.tsx`, styles in `refine.css` "Sidebar v2"):
  - The top block holds New session, Home, Explore, Bible, Search (with a `/` key hint) and Admin.
  - Three groups follow: Library (Categories, Sessions, Voices), My practice (Favorites, History, Journal, Schedule, Downloads) and Account (Profile, Subscription, Settings, Support).
  - Routines was dropped from the nav because it duplicates Schedule. The route still exists.
  - The collapsed rail is now 8 icons, down from about 15. Each group icon opens a flyout on hover or focus. Every other icon shows a `data-tip` tooltip.
  - The `.side-scroll` fade mask is turned off in rail mode, because it clipped the flyout.
- **Width:** `.app-main` and `.ap-page` no longer have a max-width. The grids use auto-fill, so wide screens add columns instead of leaving space on the right.
- **Admin:** nav items get a native `title` tooltip with the label and blurb. There are no other admin changes.
- **Checks:** tsc clean, eslint 0 errors, design and IA checks passed. Screenshots at 1440 and 1910 px are in `ui-redesign/round11-sidebar/`. Mobile was not changed, because its tab bar already shows labels. Touch devices get no hover tooltips, so the expanded sidebar (with labels) is the touch path.

## Mobile responsive pass (after PR 157)

- **Owner report:** a Chrome devtools Pixel 9 Pro (427 px) screenshot with the home hero cut off, captioned "its not mobile responsive yet".
- **What I could reproduce:** at 427 px, the local dev and production builds render the page correctly. In the owner's screenshot every element is uniformly about 2x larger, which fits a zoomed-in view, for example from a double tap. I couldn't reach the live site from here to confirm.
- **Fixes, in `refine.css` under "Mobile responsive pass":**
  - `touch-action: manipulation` stops accidental double-tap zoom. Pinch zoom still works.
  - Text size adjust is fixed at 100%.
  - Long words in text break instead of widening the page. Media is capped at 100% width.
  - The app section (`.app-show-in`) overflowed at 320 px. Fixed with `minmax(0,1fr)`.
  - Hero stats now sit in 3 columns, Bible stats in a 2x2 grid, and the hero buttons are full width on phones.
- **Header:** one menu button on phones. The grid shortcut became an "Open the app" button inside the menu. The menu links are smaller, so the whole menu fits on a 320 px screen.
- **Overflow audit:** a script lists any element wider than the viewport. It came back clean for 31 public and Bible pages at 320, 390 and 768 px, and for 37 signed-in app pages at 320 and 390 px. Admin pages were not audited, because they need an MFA-verified admin session. Screens are in `ui-redesign/round12-mobile/`.

## Person cards (minister / narration voices)

- **Owner reference:** a tall portrait card. The photo fades into a dark base, which holds the name, a one-line bio, a meta row with an icon and a white "Follow +" pill. The brand navy replaces the reference's charcoal.
- **Web:** `components/person-card.tsx` provides `PersonCard`, with styles in `refine.css` under "Person card".
  - Variants: `full` (photo fills the card) and `inset` (photo inside a navy card). Both use a white pill.
  - Photo lookup goes `photo_url` from the API (an optional field on `Voice`), then the shipped portrait (`VOICE_PHOTOS`, only Grace so far), then a navy monogram portrait.
  - Used by the voice library (public `/voices` and `/app/voices`) and the Grace card on the home page.
  - The pill is "Use voice", not "Follow", because the app has no follow feature. The sample play control is a round button on the photo.
- **Mobile:** `core/widgets/person_card.dart` provides `PersonCard`, with the same design and white values from tokens (the design check forbids `Colors.white`).
  - The Minister voices list uses it.
  - `MinisterVoice.photoUrl` reads `photoUrl` or `photo_url` when the server sends one; otherwise the card shows a monogram.
- **No server change.** Portraits for real minister voices need a cleared photo field on the server, which is a follow-up.
- **Checks:** tsc, eslint (0 errors), design check, flutter analyze (no new issues) and flutter test (261 pass). Screens are in `ui-redesign/round13-person-cards/`.

## Mobile navbar and auth pages on phones

- **Navbar bug:** once the page had scrolled at all, the header turned into a glass pill (`backdrop-filter`). That made the header the containing block of the `position:fixed` mobile menu, so the open menu was clipped inside the pill.
  - `.mobile-menu` now renders as a sibling after `</header>`, as a dialog with Escape to close and the body scroll locked.
  - Its buttons style themselves in `refine.css`.
  - The scrolled header on phones is almost opaque, so hero text no longer shows through it.
- **Auth on phones (≤600px, `app/(auth)/auth.css`):**
  - A navy gradient band holds the white logo and a pill-shaped "Back to site".
  - The form sits on a white sheet with rounded top corners. The footer follows the sheet.
  - Spacing is tighter. Inputs are 48px tall with 16px text, which stops iOS zooming into a field on focus.
- **Markup change:** one line in `components/auth.tsx`. On register, "Forgot password?" now sits on its own line (`.ax-switch-alt`).
- **Checks:** tsc clean, no overflow at 320px. Screens are in `ui-redesign/round14-nav-auth/`.
