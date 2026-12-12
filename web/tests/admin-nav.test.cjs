// Which console sections an admin sees. Run with: npm run test:admin-nav
const test = require("node:test");
const assert = require("node:assert/strict");
const { ALL_SECTIONS, canOpen } = require("../node_modules/.cache/admin-nav-test/admin-nav.js");

const byHref = (href) => ALL_SECTIONS.find((s) => s.href === href);

test("built-in roles open what their role lists, super admin opens everything", () => {
  assert.equal(canOpen(byHref("/admin/users"), "support_admin"), true);
  assert.equal(canOpen(byHref("/admin/users"), "analytics_admin"), false);
  assert.equal(canOpen(byHref("/admin/rbac"), "super_admin"), true);
});

test("a custom role opens the sections its permissions match, and nothing super-admin only", () => {
  const perms = ["moderation:read", "moderation:decide"];
  assert.equal(canOpen(byHref("/admin/moderation"), "custom", perms), true);
  assert.equal(canOpen(byHref("/admin"), "custom", perms), true);
  assert.equal(canOpen(byHref("/admin/users"), "custom", perms), false);
  for (const s of ALL_SECTIONS.filter((x) => x.roles.length === 0)) {
    assert.equal(canOpen(s, "custom", ["user:read", "system:metrics", "billing:read"]), false, s.href);
  }
});

test("a built-in role's own permissions do not open other roles' sections", () => {
  // analytics_admin holds user:read, but /admin/users is support_admin's: only
  // custom-role permissions count for the perms check.
  assert.equal(canOpen(byHref("/admin/users"), "analytics_admin", []), false);
  assert.equal(canOpen(byHref("/admin/users"), "analytics_admin", ["user:read"]), true);
});

test("no access, no sections", () => {
  assert.equal(canOpen(byHref("/admin"), null), false);
  assert.equal(canOpen(byHref("/admin"), "custom", []), false);
});
