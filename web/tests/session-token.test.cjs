// Where the session token is kept for "Remember me". Run with: npm run test:session-token
const test = require("node:test");
const assert = require("node:assert/strict");

function fakeStorage() {
  const m = new Map();
  return {
    getItem: (k) => (m.has(k) ? m.get(k) : null),
    setItem: (k, v) => m.set(k, String(v)),
    removeItem: (k) => m.delete(k),
    size: () => m.size,
  };
}
global.window = { localStorage: fakeStorage(), sessionStorage: fakeStorage() };
global.atob = (s) => Buffer.from(s, "base64").toString("binary");
const st = require("../node_modules/.cache/session-token-test/session-token.js");
const user = { id: "u1", email: "a@b.c", display_name: "A", status: "active", email_verified: true };

test("a remembered sign-in survives the browser closing (localStorage)", () => {
  st.storeSession("tok-remember", user, true);
  assert.equal(window.localStorage.getItem("ic_token"), "tok-remember");
  assert.equal(window.sessionStorage.getItem("ic_token"), null);
  assert.equal(st.storedSession().remember, true);
  assert.equal(st.storedToken(), "tok-remember");
});

test("a session-only sign-in is kept in sessionStorage and nowhere else", () => {
  st.storeSession("tok-session", user, false);
  assert.equal(window.sessionStorage.getItem("ic_token"), "tok-session");
  assert.equal(window.localStorage.getItem("ic_token"), null, "switching must remove the remembered copy");
  assert.equal(st.storedSession().remember, false);
  assert.equal(st.storedToken(), "tok-session");
});

test("signing out clears both stores", () => {
  st.storeSession("tok", user, true);
  st.clearStoredSession();
  assert.equal(st.storedToken(), null);
  assert.equal(window.localStorage.size() + window.sessionStorage.size(), 0);
});

test("a session stored before the box existed counts as remembered", () => {
  window.localStorage.setItem("ic_token", "legacy");
  window.localStorage.setItem("ic_user", JSON.stringify(user));
  assert.equal(st.storedSession().remember, true);
  st.clearStoredSession();
});

test("token expiry is read from the token's own payload", () => {
  const payload = Buffer.from(JSON.stringify({ exp: 2000000000 })).toString("base64url");
  assert.equal(st.tokenExpiry(`h.${payload}.s`), 2000000000 * 1000);
  assert.equal(st.tokenExpiry("not-a-token"), null);
});
