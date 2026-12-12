# Handoff — Me tab crash and streak card

**Date:** 2026-12-12 · **Branch:** `claude/project-thread-eizpi6` · **PR:** see branch

## Goal

The owner asked for screenshots of the mobile app as it looks on an iPhone 13 Pro. Rendering the
Me tab with a loaded profile turned up a layout crash; the owner then asked for a PR that fixes it
and drops the 🔥 emoji on the Activity streak card.

## What changed

- **Me tab no longer crashes once the profile loads.** `MeScreen`'s body is a `ListView`, and
  `AppScaffold` wraps its body in a `SingleChildScrollView` unless `scrollable: false`. The nested
  viewport got unbounded height ("Vertical viewport was given unbounded height"), so every
  signed-in listener saw a grey page in release builds. Fix: `scrollable: false` in
  `apps/mobile/lib/src/features/me/me_screen.dart`, matching Activity, Library and Community.
- **Streak card:** removed the trailing 🔥 emoji in `activity_screen.dart`. The card already shows
  a flame icon on the left, so the emoji was a duplicate.
- **Test:** `apps/mobile/test/me_screen_test.dart` pumps `MeScreen` with a loaded bootstrap at
  iPhone 13 Pro size and asserts no layout exception. It fails on main and passes with the fix.

## Verification

Run here with Flutter 3.50.3 (stable):
- `flutter test test/me_screen_test.dart`: fails without the fix (unbounded height), passes with it.
- `flutter test` in `apps/mobile`: 255 pass.
- `flutter analyze --no-fatal-infos`: exit 0. No errors or warnings; the infos are the SDK-wide
  `material.dart` deprecation notice that every file already gets.

Not run: no physical iPhone or iOS simulator here. The screenshots (project files
`ui-redesign/iphone13pro/`) are widget renders of the real app at 1170×2532 with safe-area padding,
with notch and status bar drawn on afterwards; they use demo data and Roboto as the font.

## Open items

- None from this change. A separate thread is restyling the mobile pages; this PR touches two
  lines in screens that thread may also edit, so expect a trivial conflict at most.

## Picking it up

Merge the PR. If the restyle thread rewrites `me_screen.dart`, keep `scrollable: false` (or stop
using a ListView as the body); `me_screen_test.dart` will catch a regression.
