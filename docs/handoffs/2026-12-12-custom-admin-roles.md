# Handoff — Custom admin roles grant their permissions

**Date:** 2026-12-12 · **Branch:** `claude/custom-admin-roles-1797079494` · **PR:** see branch

## Goal

The doc audit found custom admin roles granted nothing: they could be created
and assigned in the console, but every admin route admitted only built-in role
names. Make custom roles grant their configured permissions through the same
single rulebook (router level declarations + auth).

## What changed

- `server/internal/auth/session.go`: `LevelRule`, `RequireLevel`, `GrantsAny`,
  `PermissionSource`. `RequireRoleWithSessions` is now `RequireLevel` with names
  only. A built-in role is admitted by name as before; otherwise custom-role
  permissions are checked against the rule (read for GET/HEAD, write for the rest).
  The MFA requirement applies the same way.
- `server/internal/api/route_auth.go`: `levelPermissions`, one entry per role level
  (23). `admin` (super admin only) never admits a custom role.
- `server/internal/api/routetable.go`: startup panics on a role level with no entry.
- `server/internal/store/rbac.go`: `CustomPermissions` (custom roles only, drops
  `*` and unknown names). `sessionValidator` implements `PermissionSource`. It is
  only queried when the built-in role isn't named, so normal admin traffic pays nothing.
- `/admin/me`: custom-role-only accounts get `access: granted`, `custom_role`,
  `custom_permissions`. Login and `/me` return `admin_role: "custom"` as the routing hint
  (the JWT role is unchanged).
- Web: `admin-nav.ts` sections carry `perms`. `canOpen(section, role, customPerms)`.
  The sidebar, the overview tiles and the role badge handle custom roles. New
  `tests/admin-nav.test.cjs` + CI step.
- Docs: `docs/46-SUPER-ADMIN-RBAC.md` section "Custom roles: what they open".

## Verification

- `go vet ./...` clean. `go test ./...` with local Postgres: all pass, including new
  `custom_role_test.go` (rulebook properties, missing-entry panic, a sweep of all 149
  role-level routes with a custom role (16 opened for moderation+user:read),
  immediate revoke, forged `*` grants nothing). The existing per-role matrix still passes.
- Web: `tsc --noEmit` clean, `next lint` 0 errors, `npm run test:admin-nav` 4 passed.
- Not run: a browser walk-through of the console as a custom-role user.

## Open items

- In-handler extras keyed on built-in names still need the built-in role:
  `isVoiceAdmin` (generation priority, licence detail on refusal), impersonation.
- The RBAC console doesn't yet show which pages each permission opens. The table
  is `levelPermissions`.
- `CanAssignRole` only lets super admins assign custom roles (unchanged).

## Picking it up

Create a custom role in /admin/rbac with e.g. Moderation read + decide, assign it
to a test account, and sign in as that account: it should land on /admin and see
Overview, Your two-factor and Moderation only.
