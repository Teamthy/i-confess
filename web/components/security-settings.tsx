"use client";

/* Two-factor authentication on the web.
 *
 * Until this page existed, nothing on the web (or mobile) called
 * /auth/mfa/begin or /auth/mfa/confirm, and production refuses admin routes to
 * any session that did not pass a second factor. So an admin could not turn
 * 2FA on, and without it could not open the console. This is that path:
 * start, add the key to an authenticator, confirm with a code, keep the
 * recovery codes, then sign in again with a code.
 *
 * Enrolling does not upgrade the session it runs in (the server refuses to),
 * so the last step is a fresh sign-in. That is deliberate: someone holding a
 * stolen password-only session must still know the password. */

import React, { useCallback, useEffect, useState } from "react";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { Icon } from "./ui";
import { useAuth } from "@/lib/auth-context";

type Status = { enabled: boolean; pending: boolean; recovery_codes_remaining?: number };
type Begin = { secret: string; provisioning_uri: string; digits: number; period_seconds: number };

async function call<T>(path: string, token: string | null, method = "GET", body?: unknown): Promise<{ ok: boolean; status: number; data: T; error: string }> {
  try {
    const res = await fetch(`/api${path}`, {
      method,
      cache: "no-store",
      headers: {
        accept: "application/json",
        ...(token ? { authorization: `Bearer ${token}` } : {}),
        ...(body ? { "content-type": "application/json" } : {}),
      },
      ...(body ? { body: JSON.stringify(body) } : {}),
    });
    const data = (await res.json().catch(() => ({}))) as T & { error?: string };
    return { ok: res.ok, status: res.status, data, error: typeof data.error === "string" ? data.error : res.ok ? "" : "That didn't work. Try again." };
  } catch {
    return { ok: false, status: 0, data: {} as T, error: "We couldn't reach the service." };
  }
}

/** Groups a base32 key in fours so it can be typed into an authenticator. */
const grouped = (s: string) => s.replace(/(.{4})/g, "$1 ").trim();

export function SecuritySettings() {
  const { token, logout } = useAuth();
  const router = useRouter();
  const [status, setStatus] = useState<Status | null>(null);
  const [error, setError] = useState("");
  const [begin, setBegin] = useState<Begin | null>(null);
  const [codes, setCodes] = useState<string[] | null>(null);
  const [busy, setBusy] = useState(false);
  const [disabling, setDisabling] = useState(false);
  const [next, setNext] = useState("");

  useEffect(() => {
    const n = new URLSearchParams(window.location.search).get("next") || "";
    setNext(n.startsWith("/admin") ? n : "");
  }, []);

  const load = useCallback(async () => {
    const r = await call<Status>("/auth/mfa", token);
    if (r.ok) setStatus(r.data);
    else setError(r.status === 401 ? "Your session has ended. Sign in again." : r.error);
  }, [token]);

  useEffect(() => {
    if (token) void load();
  }, [token, load]);

  const start = async () => {
    setBusy(true);
    setError("");
    const r = await call<Begin>("/auth/mfa/begin", token, "POST");
    setBusy(false);
    if (r.ok) setBegin(r.data);
    else setError(r.error);
  };

  const confirm = async (e: React.FormEvent<HTMLFormElement>) => {
    e.preventDefault();
    const code = String(new FormData(e.currentTarget).get("code") || "").replace(/\s/g, "");
    setBusy(true);
    setError("");
    const r = await call<{ recovery_codes: string[] }>("/auth/mfa/confirm", token, "POST", { code });
    setBusy(false);
    if (!r.ok) {
      setError(r.status === 401 ? "That code didn't match. Check the time on your phone and try the newest code." : r.error);
      return;
    }
    setCodes(r.data.recovery_codes || []);
    setBegin(null);
    void load();
  };

  const disable = async (e: React.FormEvent<HTMLFormElement>) => {
    e.preventDefault();
    const fd = new FormData(e.currentTarget);
    setBusy(true);
    setError("");
    const r = await call("/auth/mfa/disable", token, "POST", { password: String(fd.get("password") || ""), code: String(fd.get("code") || "").replace(/\s/g, "") });
    setBusy(false);
    if (!r.ok) {
      setError(r.error);
      return;
    }
    setDisabling(false);
    void load();
  };

  const signInAgain = () => {
    router.push(`/login?next=${encodeURIComponent(next || "/admin")}`);
    logout();
  };

  const download = () => {
    if (!codes) return;
    const blob = new Blob([`I CONFESS recovery codes\nEach works once.\n\n${codes.join("\n")}\n`], { type: "text/plain" });
    const a = document.createElement("a");
    a.href = URL.createObjectURL(blob);
    a.download = "i-confess-recovery-codes.txt";
    a.click();
    URL.revokeObjectURL(a.href);
  };

  if (!token) {
    return (
      <div className="wf-settings">
        <p className="small">Sign in to manage two-factor authentication.</p>
      </div>
    );
  }

  return (
    <div className="wf-settings sec-settings">
      {next && !status?.enabled && !codes && (
        <div className="sec-callout">
          <Icon n="shield" s={18} />
          <p>
            <b>The admin console needs two-factor authentication.</b> Turn it on here, then sign in again with a code.
          </p>
        </div>
      )}

      {error && (
        <p className="sec-error" role="alert">
          {error}
        </p>
      )}

      <div className="wf-field">
        <span>Two-factor authentication</span>
        <b>{status == null ? "Checking…" : status.enabled ? "On" : status.pending ? "Started, not confirmed" : "Off"}</b>
      </div>
      {status?.enabled && typeof status.recovery_codes_remaining === "number" && (
        <div className="wf-field">
          <span>Recovery codes left</span>
          <b>{status.recovery_codes_remaining}</b>
        </div>
      )}

      {codes && (
        <section className="sec-step" aria-labelledby="sec-codes">
          <h3 id="sec-codes">Save your recovery codes</h3>
          <p className="small">
            They are shown once. Each one signs you in a single time if you lose your phone.
          </p>
          <ul className="sec-codes">
            {codes.map((c) => (
              <li key={c}>
                <code>{c}</code>
              </li>
            ))}
          </ul>
          <div className="sec-actions">
            <button className="btn btn-ghost btn-sm" type="button" onClick={download}>
              Download as text
            </button>
            <button className="btn btn-ghost btn-sm" type="button" onClick={() => void navigator.clipboard?.writeText(codes.join("\n"))}>
              Copy
            </button>
          </div>
          <div className="sec-callout">
            <Icon n="lock" s={18} />
            <p>
              Two-factor is on. <b>Sign in again with a code</b> to use it on this device{next ? " and open the admin console" : ""}.
            </p>
          </div>
          <button className="btn btn-primary" type="button" onClick={signInAgain}>
            Sign in again
          </button>
        </section>
      )}

      {!codes && status && !status.enabled && !begin && (
        <section className="sec-step">
          <p className="small">
            Use an authenticator app (Google Authenticator, 1Password, Authy, Microsoft Authenticator) to make a new
            six-digit code every 30 seconds. You enter it when you sign in.
          </p>
          <button className="btn btn-primary" type="button" onClick={() => void start()} disabled={busy}>
            {busy ? "Starting…" : status.pending ? "Start again" : "Turn on two-factor"}
          </button>
        </section>
      )}

      {begin && (
        <section className="sec-step" aria-labelledby="sec-setup">
          <h3 id="sec-setup">Add I CONFESS to your authenticator</h3>
          <ol className="sec-list">
            <li>
              On this phone, <a href={begin.provisioning_uri}>open it in your authenticator</a>. On a computer, choose
              &ldquo;enter a setup key&rdquo; in the app and type this key:
              <code className="sec-key" aria-label="Setup key">
                {grouped(begin.secret)}
              </code>
              <span className="small">
                Time based, {begin.digits} digits, every {begin.period_seconds} seconds.
              </span>
            </li>
            <li>Enter the code the app shows now.</li>
          </ol>
          <form onSubmit={(e) => void confirm(e)} className="sec-form">
            <div className="field">
              <label htmlFor="sec-code">Code</label>
              <input id="sec-code" name="code" inputMode="numeric" autoComplete="one-time-code" pattern="[0-9 ]{6,8}" required />
            </div>
            <button className="btn btn-primary" type="submit" disabled={busy}>
              {busy ? "Checking…" : "Confirm"}
            </button>
          </form>
        </section>
      )}

      {status?.enabled && !codes && (
        <>
          {next && (
            <div className="sec-callout">
              <Icon n="lock" s={18} />
              <p>Two-factor is on. Sign in again with a code to open the admin console.</p>
              <button className="btn btn-primary btn-sm" type="button" onClick={signInAgain}>
                Sign in again
              </button>
            </div>
          )}
          {!disabling ? (
            <button className="wf-textlink" type="button" onClick={() => setDisabling(true)}>
              Turn off two-factor
            </button>
          ) : (
            <form onSubmit={(e) => void disable(e)} className="sec-form">
              <p className="small">Admin roles stop working until it is turned back on.</p>
              <div className="field">
                <label htmlFor="sec-pw">Password</label>
                <input id="sec-pw" name="password" type="password" autoComplete="current-password" />
              </div>
              <div className="field">
                <label htmlFor="sec-dcode">Code or recovery code</label>
                <input id="sec-dcode" name="code" autoComplete="one-time-code" required />
              </div>
              <div className="sec-actions">
                <button className="btn btn-ghost btn-sm" type="button" onClick={() => setDisabling(false)}>
                  Keep it on
                </button>
                <button className="btn btn-primary btn-sm sec-danger" type="submit" disabled={busy}>
                  Turn off
                </button>
              </div>
            </form>
          )}
        </>
      )}

      <div className="wf-gap" />
      <Link className="wf-line" href="/app/settings/account">
        Account
        <Icon n="chevR" s={16} />
      </Link>
    </div>
  );
}
