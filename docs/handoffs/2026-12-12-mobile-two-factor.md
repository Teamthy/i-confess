# Handoff — Mobile two-factor screens

**Date:** 2026-12-12 · **Branch:** `claude/mobile-2fa-1797078075` · **PR:** see branch

## Goal

Bring the admin/member two-factor flow from PR 159 (web + API) to the Flutter
app: setup with QR / key / authenticator link, the code step at sign-in,
recovery codes at sign-in, viewing and regenerating recovery codes, and
"trust this device".

## What changed

- **Dart client** (`clients/dart`):
  - `endpoints.dart`: `postAuthMfaRecoveryCodes`, `deleteAuthMfaTrustedDevices`.
  - `repository.dart`: `AuthRepository.signIn` takes `trustDevice` (sent only with a code)
    and `deviceToken`; `SignedIn` carries `deviceToken`/`deviceTrustedUntil`;
    `MfaRequired.deviceTokenRejected` says a sent token was refused.
  - New `two_factor.dart`: `TwoFactorRepository` (status, begin, confirm, regenerate,
    forget devices, disable), models, and `QrModules.parse`, which reads the
    server-drawn `qr_svg` (one path of `M{x} {y}h1v1h-1z` squares) so the app needs no
    QR or SVG package. Confirm with the password stores the upgraded MFA session.
- **Mobile** (`apps/mobile`):
  - `features/auth/trusted_device_store.dart`: device tokens in the keystore, one per
    account, keyed by a hash of the address; expired ones dropped locally.
  - `auth_controller.dart`: sends the stored device token, saves a new one, forgets a
    refused one.
  - `sign_in_screen.dart`: code step has "Trust this device for 7 days" and a switch to
    a recovery-code field (text keyboard) vs. authenticator code (number keyboard).
    Help sheet copy no longer says browsing works without an account.
  - New `features/settings/two_factor_screen.dart` at `/settings/security` (that route
    was linked from Settings but never registered, so it was a dead link). Settings
    tile renamed "Two-factor sign-in".
  - `url_launcher` added for "Open in authenticator app" (`otpauth://`);
    AndroidManifest `<queries>` entry for the `otpauth` scheme.

## Verification

- `dart analyze` (clients/dart): only the existing info in models.dart. `dart test`: 95 passed.
- `python3 scripts/check_dart_symbols.py`: 140/140.
- `flutter analyze --no-fatal-infos`: no errors or warnings (infos are the existing set
  plus the local SDK's material.dart deprecation on every file).
- `flutter test`: 261 passed, including new `test/features/settings/two_factor_screen_test.dart`
  (3) and three new sign-in tests in `auth_flow_test.dart`.
- Screenshots rendered in a throwaway widget test at 1170x2532 (project files
  `mobile-2fa/`). The QR from the setup screenshot was decoded with OpenCV and gave back
  the exact otpauth URI.
- CI's design-token check refused `Colors.white`/`Colors.black` in the QR painter; it now
  uses `IConfess.colorNeutral0`/`colorNeutral950`. `design/test_design.py`, `generate.py --check`
  and `test_ia.py` pass locally.
- Not run: a real device or simulator (none here), so the authenticator deep link and
  iOS keychain behaviour are unverified on hardware.

## Open items

- iOS: `launchUrl` works without `LSApplicationQueriesSchemes`; add it only if a
  `canLaunchUrl` check is ever introduced.
- The 7-day wording matches the server default `MFA_TRUSTED_DEVICE_TTL`; if that env
  changes, the label should read the returned `device_trusted_until` instead.
- WebAuthn/passkeys still not built (web or mobile).

## Picking it up

Try the flow on a device against staging: Settings → Two-factor sign-in → Open in
authenticator app, then sign out and in with "Trust this device".
