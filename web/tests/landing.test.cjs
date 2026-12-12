// Where a successful sign-in lands. Run with: npm run test:landing
const test = require("node:test");
const assert = require("node:assert/strict");
const { landingFor, withAdminRole } = require("../node_modules/.cache/landing-test/auth-client.js");

test("an admin with no ?next= opens the console", () => {
  assert.equal(landingFor("", "/app", "super_admin"), "/admin");
  assert.equal(landingFor("?foo=1", "/app", "moderator"), "/admin");
});

test("a listener with no ?next= opens the app", () => {
  assert.equal(landingFor("", "/app", undefined), "/app");
  assert.equal(landingFor("", "/app", ""), "/app");
});

test("an explicit ?next= wins for everyone", () => {
  assert.equal(landingFor("?next=/app/favorites", "/app/favorites", "super_admin"), "/app/favorites");
  assert.equal(landingFor("?next=/admin/users", "/admin/users", undefined), "/admin/users");
});

test("withAdminRole sets and clears the role hint", () => {
  const u = { id: "1", email: "a@b.c", display_name: "A", status: "active", email_verified: true };
  assert.equal(withAdminRole(u, "auditor").admin_role, "auditor");
  assert.equal("admin_role" in withAdminRole({ ...u, admin_role: "auditor" }, undefined), false);
  assert.equal("admin_role" in withAdminRole(u, 42), false);
});
