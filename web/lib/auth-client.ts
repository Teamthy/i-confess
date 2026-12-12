"use client";

/**
 * Browser-side API access for the auth screens.
 *
 * The Go API is reached same-origin via the /api proxy (next.config.mjs), so
 * no API origin is ever embedded in client code and no cross-site request is
 * made. Tokens are held in memory + localStorage by AuthProvider
 * (lib/auth-context.tsx); never in URLs, never in a readable cookie.
 */

export type AuthUser = {
  id: string;
  email: string;
  display_name: string;
  timezone?: string;
  status: string;
  email_verified: boolean;
  mfa_enabled?: boolean;
  avatar_url?: string;
  /** The account's admin role, when it has one. A routing hint for the UI
   * (land in /admin, show the console link); the API re-checks the role from
   * the session on every admin request, so this value grants nothing. */
  admin_role?: string;
};

export type AuthResult =
  | {
      ok: true;
      status: number;
      /** Absent for flows that intentionally return no session (a pending email). */
      token?: string;
      user?: AuthUser;
      /** Server machine code (pending, …) so forms branch on facts, not prose. */
      code?: string;
      message?: string;
      /** An admin signed in without a second factor: admin routes will refuse
       * this session until they enrol and sign in again with a code. */
      mfaEnrolmentRequired?: boolean;
      /** The "Remember me" choice the server applied to this session. */
      remember?: boolean;
      /** When the server will end this session (RFC 3339). */
      sessionExpiresAt?: string;
      /** A new "Trust this device" token, returned once (lib/trusted-device.ts). */
      deviceToken?: string;
    }
  | { ok: false; status: number; code?: string; message: string; strength?: PasswordStrength };

/** The API's verdict on a candidate password (POST /auth/password/strength,
 * and the `strength` field of a refused register, reset or change). */
export type PasswordStrength = {
  score: number;
  label: string;
  acceptable: boolean;
  reasons: string[];
  suggestions: string[];
};

function messageFor(status: number): string {
  if (status === 401) return "That email and password don't match an account.";
  if (status === 403) return "This account is not available.";
  if (status === 404) return "This isn't available on this server yet.";
  if (status === 409) return "An account with this email already exists.";
  if (status === 429) return "Too many attempts. Please wait a minute and try again.";
  if (status >= 500) return "Something went wrong on our side. Please try again shortly.";
  return "That didn't work. Please check the details and try again.";
}

/** The API's errors are terse lower-case phrases ("invalid credentials");
 * turn a safe one into a sentence for display. */
function sentence(raw: string): string {
  const t = raw.trim();
  const c = t.charAt(0).toUpperCase() + t.slice(1);
  return /[.!?]$/.test(c) ? c : c + ".";
}

/** Shown whenever the browser gets no answer from the API itself. */
export const UNREACHABLE_MESSAGE = "We can't reach the I CONFESS server right now. Check your connection and try again.";

/** How long a form waits before giving up and saying so. A request that
 * hangs must never leave the button looking like it did nothing. */
const AUTH_TIMEOUT_MS = 15000;

/**
 * POST a JSON body to one auth endpoint. Errors carry the server's `code`
 * when it supplied one: login uses `mfa_required` to show the second-factor
 * prompt, and registration uses the absence of a token to mean "check your
 * email" (the response for an existing address is deliberately identical to a
 * fresh signup, so the endpoint cannot enumerate accounts).
 *
 * `code: "unreachable"` means the API never answered: the network failed, the
 * request timed out, or the /api proxy had nothing to forward to (Next answers
 * a dead upstream with a bare 500/502/504 that has no JSON body). Status is 0
 * for a browser-side failure and the proxy's status otherwise.
 */
export async function authFetch(
  path: string,
  body: unknown,
  method = "POST",
): Promise<AuthResult> {
  let res: Response;
  const ctl = new AbortController();
  const timer = setTimeout(() => ctl.abort(), AUTH_TIMEOUT_MS);
  try {
    res = await fetch(`/api${path}`, {
      method,
      headers: { "content-type": "application/json", accept: "application/json" },
      body: JSON.stringify(body),
      signal: ctl.signal,
    });
  } catch {
    return { ok: false, status: 0, code: "unreachable", message: UNREACHABLE_MESSAGE };
  } finally {
    clearTimeout(timer);
  }

  const isJSON = (res.headers.get("content-type") || "").includes("application/json");
  const data = (isJSON ? await res.json().catch(() => ({})) : {}) as Record<string, unknown>;

  if (!res.ok) {
    if (!isJSON && (res.status === 500 || res.status === 502 || res.status === 503 || res.status === 504)) {
      return { ok: false, status: res.status, code: "unreachable", message: UNREACHABLE_MESSAGE };
    }
    const code = typeof data.code === "string" ? data.code : undefined;
    const raw = typeof data.error === "string" && data.error.length < 200 && !/sql|stack|internal id/i.test(data.error) ? data.error : "";
    // Wrong credentials, missing routes and 500s get our own words; anything
    // else the server explained (validation, rate limits, outages) keeps its.
    const ours = !raw || code === "AUTH_INVALID_CREDENTIALS" || res.status === 404 || res.status === 500;
    const strength = data.strength && typeof data.strength === "object" ? (data.strength as PasswordStrength) : undefined;
    return { ok: false, status: res.status, code, message: ours ? messageFor(res.status) : sentence(raw), strength };
  }

  // Login with MFA enrolled: 200 + mfa_required. Credentials were correct,
  // the sign-in is incomplete — the form switches to the code step.
  if (data.mfa_required === true) {
    return {
      ok: false,
      status: res.status,
      code: "mfa_required",
      message: typeof data.message === "string" ? data.message : "Enter the code from your authenticator app.",
    };
  }

  const token = typeof data.token === "string" ? data.token : "";
  const user = data.user ? withAdminRole(data.user as AuthUser, data.admin_role) : undefined;
  return {
    ok: true,
    status: res.status,
    token,
    user,
    code: data.pending === true ? "pending" : undefined,
    message: typeof data.message === "string" ? data.message : undefined,
    mfaEnrolmentRequired: data.mfa_enrolment_required === true,
    remember: typeof data.remember === "boolean" ? data.remember : undefined,
    sessionExpiresAt: typeof data.session_expires_at === "string" ? data.session_expires_at : undefined,
    deviceToken: typeof data.device_token === "string" ? data.device_token : undefined,
  };
}

/** Attach the server's `admin_role` (sent beside `user`, not inside it). */
export function withAdminRole(user: AuthUser, role: unknown): AuthUser {
  const out: AuthUser = { ...user };
  if (typeof role === "string" && role) out.admin_role = role;
  else delete out.admin_role;
  return out;
}

/**
 * Where a successful sign-in should land.
 *
 * An explicit `?next=` wins (it was already checked by safeNext). Without one,
 * an account with an admin role opens the console and everyone else opens the
 * listener app. Before this, every sign-in went to /app, so a super admin
 * landed in the listener portal with no way into the console.
 */
export function landingFor(search: string, next: string, adminRole?: string): string {
  const explicit = new URLSearchParams(search).has("next");
  if (explicit) return next;
  return adminRole ? "/admin" : next;
}
