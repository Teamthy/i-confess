/**
 * Where the browser keeps the session token, and when it runs out.
 *
 * "Remember me" decides the storage. A remembered sign-in goes to
 * localStorage, so it survives closing the browser; the API keeps such a
 * session for REMEMBER_TTL (30 days by default) after its last use. A sign-in
 * that was not remembered goes to sessionStorage, which the browser clears
 * when the tab or window closes; the API ends it at a fixed time after
 * sign-in (SESSION_TTL, 12 hours by default) however often it is refreshed.
 * The server is what enforces the length. The storage choice only stops a
 * shared computer from reopening a session nobody asked it to remember.
 *
 * Every reader of the token goes through storedToken(), so it is found in
 * either place.
 */
import type { AuthUser } from "./auth-client";

export const TOKEN_KEY = "ic_token";
export const USER_KEY = "ic_user";
const REMEMBER_KEY = "ic_remember";

type Stored = { token: string; user: AuthUser; remember: boolean };

function stores(): Storage[] {
  if (typeof window === "undefined") return [];
  const out: Storage[] = [];
  try { out.push(window.sessionStorage); } catch { /* blocked */ }
  try { out.push(window.localStorage); } catch { /* blocked */ }
  return out;
}

/** The current token from either store, or null. */
export function storedToken(): string | null {
  for (const s of stores()) {
    try {
      const t = s.getItem(TOKEN_KEY);
      if (t) return t;
    } catch { /* ignore */ }
  }
  return null;
}

/** The stored session, or null when there is none or it is unreadable. */
export function storedSession(): Stored | null {
  for (const s of stores()) {
    try {
      const token = s.getItem(TOKEN_KEY);
      const user = s.getItem(USER_KEY);
      if (token && user) {
        // A session stored before the box existed has no flag; it lived in
        // localStorage, so it is treated as remembered.
        const flag = s.getItem(REMEMBER_KEY);
        return { token, user: JSON.parse(user) as AuthUser, remember: flag === null ? s === safeLocal() : flag === "1" };
      }
    } catch { /* corrupted: fall through */ }
  }
  return null;
}

function safeLocal(): Storage | null {
  try { return typeof window === "undefined" ? null : window.localStorage; } catch { return null; }
}

/** Keeps the session in the store that matches the remember choice, and
 * removes it from the other. */
export function storeSession(token: string, user: AuthUser, remember: boolean) {
  clearStoredSession();
  let target: Storage | null = null;
  try { target = remember ? window.localStorage : window.sessionStorage; } catch { return; }
  try {
    target.setItem(TOKEN_KEY, token);
    target.setItem(USER_KEY, JSON.stringify(user));
    target.setItem(REMEMBER_KEY, remember ? "1" : "0");
  } catch {
    // storage full or unavailable: the session still works in memory
  }
}

/** Updates the stored user without touching the token or the choice. */
export function storeUser(user: AuthUser) {
  for (const s of stores()) {
    try {
      if (s.getItem(TOKEN_KEY)) s.setItem(USER_KEY, JSON.stringify(user));
    } catch { /* ignore */ }
  }
}

export function clearStoredSession() {
  for (const s of stores()) {
    try {
      s.removeItem(TOKEN_KEY);
      s.removeItem(USER_KEY);
      s.removeItem(REMEMBER_KEY);
    } catch { /* ignore */ }
  }
}

/** When the access token expires, in epoch milliseconds, read from its own
 * payload. Only used to schedule a refresh: the server still decides. */
export function tokenExpiry(token: string): number | null {
  try {
    const part = token.split(".")[1];
    if (!part) return null;
    const json = atob(part.replace(/-/g, "+").replace(/_/g, "/"));
    const exp = (JSON.parse(json) as { exp?: number }).exp;
    return typeof exp === "number" ? exp * 1000 : null;
  } catch {
    return null;
  }
}
