// Which pages need sign-in. Run with: npm run test:member-gate
const test = require("node:test");
const assert = require("node:assert/strict");
const { requiresMember, loginFor } = require("../node_modules/.cache/member-gate-test/member-gate.js");

test("member areas need sign-in", () => {
  for (const p of ["/app", "/app/explore", "/app/categories/peace", "/app/player", "/app/search", "/app/history", "/bible", "/bible/JHN/3", "/bible/search"]) {
    assert.equal(requiresMember(p), true, p);
  }
});

test("marketing home and section pages stay open", () => {
  for (const p of ["/", "/explore", "/categories", "/categories/destiny", "/confessions/an-expected-end", "/premium", "/pricing", "/faq", "/download", "/how-it-works", "/login", "/register", "/admin"]) {
    assert.equal(requiresMember(p), false, p);
  }
});

test("look-alike paths are not member areas, and old share links stay open", () => {
  assert.equal(requiresMember("/application"), false);
  assert.equal(requiresMember("/bibles"), false);
  assert.equal(requiresMember("/app/shared/sh-grace"), false);
});

test("loginFor returns to the page", () => {
  assert.equal(loginFor("/app/history?x=1"), "/login?next=%2Fapp%2Fhistory%3Fx%3D1");
});
