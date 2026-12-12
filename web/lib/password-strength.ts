"use client";

/**
 * The password meter's data: the API's verdict, not a browser guess.
 *
 * POST /api/auth/password/strength runs the same check that register, reset
 * and change-password run before they accept a password (common and breached
 * list in the database, the person's own name and email, guessability), so
 * the meter can never call a password fine that the server will refuse. The
 * request is debounced while typing and the password is never stored.
 * When the API cannot be reached the meter shows nothing rather than a
 * made-up verdict.
 */
import { useEffect, useState } from "react";
import type { PasswordStrength } from "./auth-client";
import { storedToken } from "./session-token";

export type StrengthHints = { email?: string; name?: string };

export function usePasswordStrength(password: string, hints: StrengthHints = {}, enabled = true): PasswordStrength | null {
  const [verdict, setVerdict] = useState<PasswordStrength | null>(null);
  const { email = "", name = "" } = hints;
  useEffect(() => {
    if (!enabled || !password) { setVerdict(null); return; }
    const ctl = new AbortController();
    const timer = setTimeout(async () => {
      try {
        const token = storedToken();
        const res = await fetch("/api/auth/password/strength", {
          method: "POST",
          cache: "no-store",
          signal: ctl.signal,
          headers: { "content-type": "application/json", accept: "application/json", ...(token ? { authorization: `Bearer ${token}` } : {}) },
          body: JSON.stringify({ password, email, display_name: name }),
        });
        if (!res.ok) { setVerdict(null); return; }
        const data = (await res.json()) as PasswordStrength;
        if (typeof data?.score === "number") setVerdict(data);
      } catch {
        // aborted by the next keystroke, or no API: show no verdict
      }
    }, 250);
    return () => { clearTimeout(timer); ctl.abort(); };
  }, [password, email, name, enabled]);
  return verdict;
}
