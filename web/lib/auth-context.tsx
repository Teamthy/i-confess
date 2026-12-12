"use client";

/**
 * Client-side auth state for the whole site.
 *
 * The token lives in memory and is mirrored to browser storage so a page
 * reload survives: localStorage for a "Remember me" sign-in, sessionStorage
 * otherwise (lib/session-token.ts). It is never placed in a URL and never read by a server component
 * (server pages pass only through /api with a bearer header or render their
 * signed-out state). Mounted in the root layout so /login and /register can
 * establish the session that every /app page then consumes.
 *
 * The access token is refreshed shortly before it expires, and on load when a
 * remembered sign-in comes back after its token has aged out. The server
 * decides whether the session may continue: a session-only sign-in ends at
 * its fixed time, a remembered one after 30 days unused. When the API answers
 * 401, callers render their re-sign-in state. There is no client-side "premium flag"
 * anywhere in this provider, because the server decides entitlement and a
 * client copy of that decision could only ever be wrong or misleading.
 */

import {
  createContext,
  useCallback,
  useContext,
  useEffect,
  useMemo,
  useRef,
  useState,
  type ReactNode,
} from "react";
import { authFetch, withAdminRole, type AuthUser } from "./auth-client";
import { deviceTokenFor, forgetDeviceToken, rememberDeviceToken } from "./trusted-device";
import { clearStoredSession, storeSession, storeUser, storedSession, storedToken, tokenExpiry } from "./session-token";

export type { AuthUser };

export type LoginOutcome = {
  ok: boolean;
  /** HTTP status; 0 means the API could not be reached at all. */
  status?: number;
  /** Machine code from authFetch, e.g. "unreachable" when no API answered. */
  code?: string;
  error?: string;
  /** Credentials were right; the account wants its second-factor code. */
  mfaRequired?: boolean;
  /** Signed in, but an admin role needs 2FA turned on before it works. */
  mfaEnrolmentRequired?: boolean;
  user?: AuthUser;
};

type AuthState = {
  user: AuthUser | null;
  token: string | null;
  loading: boolean;
  login: (email: string, password: string, code?: string, remember?: boolean, trustDevice?: boolean) => Promise<LoginOutcome>;
  logout: () => void;
  /** remember defaults to true: the server's default for a client that does
   * not send the box (sign-up has no box). */
  setToken: (token: string, user: AuthUser, remember?: boolean) => void;
};

const AuthCtx = createContext<AuthState>({
  user: null,
  token: null,
  loading: true,
  login: async () => ({ ok: false, error: "Not initialized" }),
  logout: () => {},
  setToken: () => {},
});

/**
 * A presence flag, not a credential: web/middleware.ts reads it to send a
 * signed-out visitor to /login before any member page renders. It holds no
 * token, so forging it opens nothing; every member API call still needs the
 * bearer token, and a stale flag is cleared on the first 401.
 */
export const SESSION_COOKIE = "ic_signed_in";
/** A remembered sign-in keeps the flag for 30 days (the server's
 * REMEMBER_TTL); one that was not remembered gets a browser-session cookie,
 * gone when the browser closes, like the token in sessionStorage. */
function setSessionCookie(on: boolean, remember = true) {
  try {
    const secure = typeof location !== "undefined" && location.protocol === "https:" ? "; Secure" : "";
    const life = remember ? `; Max-Age=${60 * 60 * 24 * 30}` : "";
    document.cookie = on
      ? `${SESSION_COOKIE}=1; Path=/${life}; SameSite=Lax${secure}`
      : `${SESSION_COOKIE}=; Path=/; Max-Age=0; SameSite=Lax${secure}`;
  } catch {
    // no document (server render) or cookies blocked
  }
}

export function AuthProvider({ children }: { children: ReactNode }) {
  const [user, setUser] = useState<AuthUser | null>(null);
  const [token, setTokenState] = useState<string | null>(null);
  const [loading, setLoading] = useState(true);
  const rememberRef = useRef(true);

  const clearSession = useCallback(() => {
    setTokenState(null);
    setUser(null);
    setSessionCookie(false);
    clearStoredSession();
  }, []);

  // Hydrate from browser storage on mount.
  useEffect(() => {
    const stored = storedSession();
    if (stored) {
      rememberRef.current = stored.remember;
      setTokenState(stored.token);
      setUser(stored.user);
      setSessionCookie(true, stored.remember);
    } else {
      clearStoredSession();
      setSessionCookie(false);
    }
    setLoading(false);
  }, []);

  // Keep the access token fresh. A refresh is scheduled a few minutes before
  // the token expires, or straight away when a remembered sign-in comes back
  // with a token that has already aged out. Only a 401 ends the session; an
  // unreachable API is retried a minute later.
  useEffect(() => {
    if (!token) return;
    const exp = tokenExpiry(token);
    if (exp === null) return;
    let cancelled = false;
    let timer: ReturnType<typeof setTimeout> | undefined;
    const refresh = async () => {
      let res: Response;
      try {
        res = await fetch("/api/auth/refresh", { method: "POST", cache: "no-store", headers: { accept: "application/json", authorization: `Bearer ${token}` } });
      } catch {
        if (!cancelled) timer = setTimeout(refresh, 60_000);
        return;
      }
      if (cancelled) return;
      if (res.status === 401) { clearSession(); return; }
      const data = (await res.json().catch(() => null)) as { token?: string; remember?: boolean } | null;
      if (!res.ok || !data?.token) { timer = setTimeout(refresh, 60_000); return; }
      const remember = typeof data.remember === "boolean" ? data.remember : rememberRef.current;
      rememberRef.current = remember;
      setTokenState(data.token);
      setUser((u) => {
        if (u) storeSession(data.token as string, u, remember);
        return u;
      });
      setSessionCookie(true, remember);
    };
    // Five minutes early, or at the halfway point for a token shorter than
    // ten minutes. setTimeout cannot wait longer than about 24.8 days.
    const left = exp - Date.now();
    const delay = Math.min(Math.max(0, left > 10 * 60_000 ? left - 5 * 60_000 : left / 2), 2 ** 31 - 1);
    timer = setTimeout(refresh, delay);
    return () => {
      cancelled = true;
      if (timer) clearTimeout(timer);
    };
  }, [token, clearSession]);

  // Re-read the account once a stored session is restored. The copy in
  // localStorage dates from sign-in, so a role granted or revoked since then
  // (or a session revoked elsewhere) would otherwise go unnoticed until some
  // page happened to get a 401. Only a 401 clears the session: an unreachable
  // API (the no-backend demo deployment) leaves it as it is.
  useEffect(() => {
    if (!token) return;
    // An expired token is the refresh effect's to deal with; asking /me with
    // it would sign a remembered visitor out before the refresh could run.
    const exp = tokenExpiry(token);
    if (exp !== null && exp <= Date.now()) return;
    let cancelled = false;
    fetch("/api/me", { cache: "no-store", headers: { accept: "application/json", authorization: `Bearer ${token}` } })
      .then(async (res) => {
        if (cancelled) return;
        if (res.status === 401) {
          clearSession();
          return;
        }
        if (!res.ok) return;
        const data = (await res.json().catch(() => null)) as { user?: AuthUser; admin_role?: string } | null;
        if (cancelled || !data?.user) return;
        setUser((prev) => {
          const next = withAdminRole({ ...(prev || {}), ...data.user } as AuthUser, data.admin_role);
          storeUser(next);
          return next;
        });
      })
      .catch(() => {});
    return () => {
      cancelled = true;
    };
    // Once per restored or new token, not on every user change.
  }, [token, clearSession]);

  const setToken = useCallback((t: string, u: AuthUser, remember = true) => {
    rememberRef.current = remember;
    setTokenState(t);
    setUser(u);
    setSessionCookie(true, remember);
    storeSession(t, u, remember);
  }, []);

  const logout = useCallback(() => {
    // Ask the server to revoke this session first, with the bearer token it
    // requires; clearing local state then stands even if that request fails.
    try {
      const t = storedToken();
      fetch(`/api/auth/logout`, {
        method: "POST",
        headers: t ? { authorization: `Bearer ${t}` } : {},
      }).catch(() => {});
    } catch {
      // ignore — nothing local is left behind either way
    }
    clearSession();
  }, [clearSession]);

  const login = useCallback(
    async (email: string, password: string, code?: string, remember = false, trustDevice = false) => {
      // A browser trusted after an earlier code sends its device token
      // instead of a code; the server ignores one it no longer honours.
      const device = code ? undefined : deviceTokenFor(email);
      const res = await authFetch("/auth/login", {
        email, password, remember,
        ...(code ? { code, trust_device: trustDevice } : {}),
        ...(device ? { device_token: device } : {}),
      });
      if (res.code === "mfa_required") {
        if (device) forgetDeviceToken(email); // no longer trusted
        return { ok: false, status: res.status, mfaRequired: true, error: res.message };
      }
      if (res.ok && res.deviceToken) rememberDeviceToken(email, res.deviceToken);
      if (!res.ok) return { ok: false, status: res.status, code: res.code, error: res.message ?? "That didn't work." };
      if (res.token && res.user) setToken(res.token, res.user, res.remember ?? remember);
      return { ok: true, status: res.status, user: res.user, mfaEnrolmentRequired: res.mfaEnrolmentRequired };
    },
    [setToken],
  );

  const value = useMemo(
    () => ({ user, token, loading, login, logout, setToken }),
    [user, token, loading, login, logout, setToken],
  );

  return <AuthCtx.Provider value={value}>{children}</AuthCtx.Provider>;
}

export function useAuth() {
  return useContext(AuthCtx);
}
