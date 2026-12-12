# Handoff — Admin two-factor system

**Date:** 2026-12-12 · **Branch:** `claude/admin-2fa-1797076648` · **PR:** see the PR for this branch

## Goal

The owner asked for a proper 2FA system for the super admin and every other admin:

- a QR code at setup;
- recovery codes;
- the other pieces around them (trusted device, reset, disable);
- an admin-branded setup page;
- a smooth first admin sign-in.

## What changed

**Server**
- QR codes: `mfa.QRCodeSVG` draws the QR on the server, using the new dependency `rsc.io/qr`. `POST /auth/mfa/begin` returns it as `qr_svg`, so the secret never goes to an outside QR service.
- Session upgrade at setup: `POST /auth/mfa/confirm` accepts the password as well. When it is correct, the sign-in is upgraded straight away to an MFA-verified session (`upgradeToMFASession`) and the old session is retired. Without the password the behaviour is unchanged, so a stolen session cannot upgrade itself.
- New recovery codes: `POST /auth/mfa/recovery-codes` needs a current code. The old set stops working at once.
- Trusted devices:
  - Login accepts `trust_device` together with a code, and returns `device_token` once. Only its hash is stored, in `mfa_trusted_devices` (migration 0045).
  - On later sign-ins, `device_token` replaces the code until `MFA_TRUSTED_DEVICE_TTL` (7 days) runs out.
  - Every trusted device is forgotten on a password change or reset, when 2FA is turned off or reset, and on `DELETE /auth/mfa/trusted-devices`.
- Super admin reset: `POST /admin/users/{id}/mfa/reset` (plus a `/v1` copy), at level `admin`, meaning super admin only.
  - It needs a reason of at least 10 characters and refuses the caller's own account.
  - It writes an `audit_logs` entry (`mfa_reset`), ends every session and trusted device of the account, and emails its owner.
- The `/admin/me` wording for the `mfa_enrol` state now points to the setup page.
- `mfa_trusted_devices` has an Erase entry in the account deletion policy.
- Expected table and foreign key counts are now 137 and 170.

**Web**
- `components/security-settings.tsx` now exports `TwoFactorManager`, used on both the member security page and the admin page. It adds:
  - the QR image (a data URL, never injected as markup);
  - a password field when confirming, so setup flows straight on;
  - print, copy and download for recovery codes;
  - making new recovery codes;
  - a trusted-device count with "Forget trusted devices";
  - a warning when recovery codes run low.
- New page `/admin/two-factor` (`components/admin-two-factor.tsx`). Admins are sent there from sign-in and from `AdminGate`. It also has a sidebar entry, "Your two-factor".
- The sign-in code step has a "Trust this device for 7 days" box. The device token is kept per email in `lib/trusted-device.ts`.
- Users & Access has a "Reset two-factor" button. It asks for the reason with the browser's prompt, the same way the page already uses `confirm()`.

## Verification

- `go vet ./...` is clean, and `go test ./...` passes after the deletion-policy fix. The only failure before that fix was `TestEveryUserTableHasAPolicy`, which was then fixed and re-run on its own.
- New tests in `admin_2fa_test.go`:
  - setup returns a QR code;
  - confirming with the password upgrades the session and retires the old one;
  - a wrong password does not upgrade;
  - a trusted device skips the code, an unknown token does not, and a forgotten device does not;
  - making new recovery codes retires the old set;
  - the super admin reset requires a reason, refuses self-reset, refuses a support admin, and writes an audit row.
- `TestQRCodeSVGIsAnImageOfTheURI` passes.
- Web: `tsc` clean, lint 0 errors.
- Browser walk-through with local API (`ADMIN_MFA_REQUIRED=true`), next dev, Playwright and the seeded super-admin@iconfess.dev:
  - sign-in landed on `/admin/two-factor`;
  - the QR code was shown;
  - confirming with a code and the password showed the recovery codes;
  - "open the console" went to `/admin` with the console showing "2FA";
  - signing in again showed the code step with the trust box;
  - signing in after that skipped the code.
  - Screenshots are in project files `admin-2fa/`.
- Not run: Flutter (no mobile code changed), golangci-lint (the local binary is too old).

## Open items

- WebAuthn or passkeys are not built. They need a library (for example go-webauthn), a relying-party ID per domain, and new tables. That is better as its own PR.
- The mobile app has no 2FA setup screens.
- Migration 0045 applies on the next Render deploy, because the API migrates at boot.
- First live sign-in: a super admin signs in, lands on the setup page, scans the QR code, enters a code and their password, saves the codes, and is in the console.

## Picking it up

After deploy, sign in as the real super admin on the live site and enrol. Then use Users & Access to confirm that reset works on a test admin.
