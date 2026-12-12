# Admin and DevOps console

The console lives in the web app under `/admin` (Next.js, `web/app/admin`).
The API decides every permission; the console only hides what a role cannot open.

## Access

1. `GET /admin/me` (any signed-in user) returns the role, permissions, 2FA state
   and `access`: `granted`, `no_role`, `mfa_enrol` or `mfa_signin`.
2. `AdminGate` (`web/components/admin.tsx`) renders the page only on `granted`;
   otherwise it explains the state and links to the fix.
3. With `ADMIN_MFA_REQUIRED` on (the production default), an admin's first
   sign-in lands on `/admin/two-factor`. That page is admin-branded and not
   behind `AdminGate`. The admin:
   - scans the QR code (drawn by the API as `qr_svg`), or types the setup key;
   - enters a code and their password, which upgrades the sign-in to an
     MFA-verified session on the spot (the old session is retired);
   - saves the recovery codes (copy, download or print) and goes straight to
     the console.

   Without the password, confirming does not upgrade the session: a stolen
   session token alone must not be enough. The admin then signs in again
   with a code.

### Two-factor upkeep (Dec 2026)

- `POST /auth/mfa/recovery-codes {code}` replaces every recovery code. The
  old set stops working at once.
- "Trust this device" on the sign-in code step returns a device token, which
  is stored hashed in `mfa_trusted_devices` (migration 0045). For
  `MFA_TRUSTED_DEVICE_TTL` (default 7 days, max 30) the password alone signs
  in on that browser.
  - Trusted devices are forgotten on a password change or reset, on 2FA
    disable or reset, and on `DELETE /auth/mfa/trusted-devices`.
- `POST /admin/users/{id}/mfa/reset {reason}`: super admin only, never on
  one's own account. The reason (at least 10 characters) goes into
  `audit_logs` as `mfa_reset`. The reset also ends every session and trusted
  device of that account, and emails its owner. The button is on Users &
  Access.
- Not done: WebAuthn or passkeys as a second factor, and 2FA screens in the
  mobile app.

## Sections and extension slots

`web/lib/admin-nav.ts` is the one registry for the sidebar, the overview tiles
and placeholder pages. Each entry has a path, label, icon and the roles that can
open it (super_admin opens everything, as on the server).

Engines being built in parallel have a reserved slot:

| Path | Engine | Page file |
| --- | --- | --- |
| `/admin/feeder` | Minister feeder engine (digestion, script generation, confidence) | `web/app/admin/feeder/page.tsx` |
| `/admin/subscriptions` | Subscription engine | `web/app/admin/subscriptions/page.tsx` |
| `/admin/consistency` | Consistency engine (streaks, rank ladder, rewards, leaderboards) | `web/app/admin/consistency/page.tsx` |
| `/admin/bible` | Bible engine (existing page, extend in place) | `web/app/admin/bible/page.tsx` |

To land an engine: replace `<AdminSlot href=…/>` in its page with the engine's
component wrapped in `<AdminGate>`, delete the entry's `slot` field, and adjust
`roles` if the server's route level differs. Keep the path.

Building blocks to reuse: `useAdminResource(path)` / `adminApi(path, token)`
for API calls, `useAdminMe()` for the signed-in admin, and the `adm-*` / `ops-*`
classes in `globals.css` (stats row, cards, tables, pills, banners).

## DevOps

- `GET /admin/ops/overview` (super_admin, auditor, analytics_admin): build and process, dependency
  checks (PostgreSQL, Redis, queue, email, media signing, cache bus), queue
  counts and the last 20 failed or parked jobs, the last 50 server errors on this
  instance, latency p50/p95/p99, cache, rate-limit rules and backend, counters,
  feature flags.
- `GET /admin/ops/flags`, `PUT /admin/ops/flags/{key}` (write: super_admin,
  audited). Flags load at instance start, so a saved change shows "Changes on
  next restart" until the next deploy.
- Numbers are per API instance. Behind several replicas each page load may hit a
  different one; Prometheus (`/metrics`) is the cross-instance view.

## Access and roles

- **Landing.** Sign-in returns `admin_role` beside `user` when the account
  holds an admin role (`GET /me` returns it too). The web app sends such
  accounts to `/admin` unless `?next=` names somewhere else, and shows an
  "Admin console" link in the app sidebar and on Profile. The field is a
  routing hint only; every admin route re-reads the role from the session.
- **One source of truth.** The level passed to `h.route` (third argument) is
  the policy that runs. Role-level routes must pass a nil wrapper; `h.route`
  panics at startup if one passes its own wrapper or names an unknown role.
  `TestEveryRoleGetsExactlyItsDeclaredRoutes` signs in as every built-in role
  and checks each admin route admits exactly the roles its level names.
- **Nav.** `roles` in `web/lib/admin-nav.ts` mirrors those levels so people
  only see sections they can open. Change both together.
- Read-only oversight: `auditor` and `analytics_admin` read service status,
  flags, limits and the audit log; `analytics_admin` also reads security,
  queue, stats and billing. Bible editorial routes admit `bible_admin`
  (content admins draft, theological reviewers review cross-references).
