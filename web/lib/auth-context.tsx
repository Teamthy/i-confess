"use client";

/**
 * Client-side auth state for the whole site.
 *
 * The token lives in memory and is mirrored to localStorage so a refresh
 * survives; it is never placed in a URL and never read by a server component
 * (server pages pass only through /api with a bearer header or render their
 * signed-out state). Mounted in the root layout so /login and /register can
 * establish the session that every /app page then consumes.
 *
 * Expiry is reactive, not speculative: when the API answers 401, callers
 * render their re-sign-in state. There is no client-side "premium flag"
 * anywhere in this provider, because the server decides entitlement and a
 * client copy of that decision could only ever be wrong or misleading.
 */

import {
  createContext,
  useCallback,
  useContext,
  useEffect,
  useMemo,
  useState,
  type ReactNode,
} from "react";
import { authFetch, withAdminRole, type AuthUser } from "./auth-client";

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
  login: (email: string, password: string, code?: string) => Promise<LoginOutcome>;
  logout: () => void;
  setToken: (token: string, user: AuthUser) => void;
};

const AuthCtx = createContext<AuthState>({
  user: null,
  token: null,
  loading: true,
  login: async () => ({ ok: false, error: "Not initialized" }),
  logout: () => {},
  setToken: () => {},
});

const TOKEN_KEY = "ic_token";
const USER_KEY = "ic_user";

/**
 * A presence flag, not a credential: web/middleware.ts reads it to send a
 * signed-out visitor to /login before any member page renders. It holds no
 * token, so forging it opens nothing; every member API call still needs the
 * bearer token, and a stale flag is cleared on the first 401.
 */
export const SESSION_COOKIE = "ic_signed_in";
function setSessionCookie(on: boolean) {
  try {
    const secure = typeof location !== "undefined" && location.protocol === "https:" ? "; Secure" : "";
    document.cookie = on
      ? `${SESSION_COOKIE}=1; Path=/; Max-Age=${60 * 60 * 24 * 30}; SameSite=Lax${secure}`
      : `${SESSION_COOKIE}=; Path=/; Max-Age=0; SameSite=Lax${secure}`;
  } catch {
    // no document (server render) or cookies blocked
  }
}

export function AuthProvider({ children }: { children: ReactNode }) {
  const [user, setUser] = useState<AuthUser | null>(null);
  const [token, setTokenState] = useState<string | null>(null);
  const [loading, setLoading] = useState(true);

  // Hydrate from localStorage on mount.
  useEffect(() => {
    try {
      const stored = localStorage.getItem(TOKEN_KEY);
      const storedUser = localStorage.getItem(USER_KEY);
      if (stored && storedUser) {
        setTokenState(stored);
        setUser(JSON.parse(storedUser) as AuthUser);
        setSessionCookie(true);
      } else {
        setSessionCookie(false);
      }
    } catch {
      // corrupted storage — clear it
      localStorage.removeItem(TOKEN_KEY);
      localStorage.removeItem(USER_KEY);
      setSessionCookie(false);
    }
    setLoading(false);
  }, []);

  // Re-read the account once a stored session is restored. The copy in
  // localStorage dates from sign-in, so a role granted or revoked since then
  // (or a session revoked elsewhere) would otherwise go unnoticed until some
  // page happened to get a 401. Only a 401 clears the session: an unreachable
  // API (the no-backend demo deployment) leaves it as it is.
  useEffect(() => {
    if (!token) return;
    let cancelled = false;
    fetch("/api/me", { cache: "no-store", headers: { accept: "application/json", authorization: `Bearer ${token}` } })
      .then(async (res) => {
        if (cancelled) return;
        if (res.status === 401) {
          setTokenState(null);
          setUser(null);
          setSessionCookie(false);
          try {
            localStorage.removeItem(TOKEN_KEY);
            localStorage.removeItem(USER_KEY);
          } catch {
            // ignore
          }
          return;
        }
        if (!res.ok) return;
        const data = (await res.json().catch(() => null)) as { user?: AuthUser; admin_role?: string } | null;
        if (cancelled || !data?.user) return;
        setUser((prev) => {
          const next = withAdminRole({ ...(prev || {}), ...data.user } as AuthUser, data.admin_role);
          try {
            localStorage.setItem(USER_KEY, JSON.stringify(next));
          } catch {
            // ignore
          }
          return next;
        });
      })
      .catch(() => {});
    return () => {
      cancelled = true;
    };
    // Once per restored or new token, not on every user change.
  }, [token]);

  const setToken = useCallback((t: string, u: AuthUser) => {
    setTokenState(t);
    setUser(u);
    setSessionCookie(true);
    try {
      localStorage.setItem(TOKEN_KEY, t);
      localStorage.setItem(USER_KEY, JSON.stringify(u));
    } catch {
      // storage full or unavailable — session still works in memory
    }
  }, []);

  const logout = useCallback(() => {
    // Ask the server to revoke this session first, with the bearer token it
    // requires; clearing local state then stands even if that request fails.
    try {
      const t = localStorage.getItem(TOKEN_KEY);
      fetch(`/api/auth/logout`, {
        method: "POST",
        headers: t ? { authorization: `Bearer ${t}` } : {},
      }).catch(() => {});
    } catch {
      // ignore — nothing local is left behind either way
    }
    setTokenState(null);
    setUser(null);
    setSessionCookie(false);
    try {
      localStorage.removeItem(TOKEN_KEY);
      localStorage.removeItem(USER_KEY);
    } catch {
      // ignore
    }
  }, []);

  const login = useCallback(
    async (email: string, password: string, code?: string) => {
      const res = await authFetch("/auth/login", { email, password, ...(code ? { code } : {}) });
      if (res.code === "mfa_required") return { ok: false, status: res.status, mfaRequired: true, error: res.message };
      if (!res.ok) return { ok: false, status: res.status, code: res.code, error: res.message ?? "That didn't work." };
      if (res.token && res.user) setToken(res.token, res.user);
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
