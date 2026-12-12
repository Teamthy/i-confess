"use client";

/* Two-factor authentication on the web.
 *
 * Until this page existed, nothing on the web (or mobile) called
 * /auth/mfa/begin or /auth/mfa/confirm, and production refuses admin routes to
 * any session that did not pass a second factor. So an admin could not turn
 * 2FA on, and without it could not open the console. This is that path:
 * start, add the key to an authenticator, confirm with a code, keep the
 * recovery codes.
 *
 * The same component runs on the member security page and on the admin
 * console's own setup page (/admin/two-factor):
 * - The QR code is drawn by the API (qr_svg), so the secret never goes to a
 *   third-party QR service. The setup key is shown beside it for typing in.
 * - Confirming with the account password as well upgrades this sign-in to a
 *   two-factor session on the spot, so an admin goes straight to the console.
 *   Without the password the server refuses to upgrade (a stolen session alone
 *   must not be enough), and the last step is a fresh sign-in with a code.
 * - Recovery codes are shown once, to copy, download or print, and can be
 *   replaced with a new set using a current code.
 * - "Forget trusted devices" ends "Trust this device" on every browser. */

import React, { useCallback, useEffect, useState } from "react";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { Icon } from "./ui";
import { useAuth } from "@/lib/auth-context";
import { storedSession } from "@/lib/session-token";
import { forgetDeviceToken } from "@/lib/trusted-device";

type Status = { enabled: boolean; pending: boolean; recovery_codes_remaining?: number; trusted_devices?: number };
type Begin = { secret: string; provisioning_uri: string; qr_svg?: string; digits: number; period_seconds: number };
type Confirmed = { recovery_codes: string[]; token?: string; mfa_verified?: boolean };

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
  return (
    <div className="wf-settings sec-settings">
      <TwoFactorManager />
      <div className="wf-gap" />
      <Link className="wf-line" href="/app/settings/account">
        Account
        <Icon n="chevR" s={16} />
      </Link>
    </div>
  );
}

/** Two-factor set-up and upkeep. `next` is where to go once a two-factor
 * session exists (the admin page passes "/admin"); otherwise it is read from
 * ?next= when that points into the console. */
export function TwoFactorManager({ next: forcedNext }: { next?: string } = {}) {
  const { token, user, logout, setToken } = useAuth();
  const router = useRouter();
  const [status, setStatus] = useState<Status | null>(null);
  const [error, setError] = useState("");
  const [begin, setBegin] = useState<Begin | null>(null);
  const [codes, setCodes] = useState<string[] | null>(null);
  const [busy, setBusy] = useState(false);
  const [disabling, setDisabling] = useState(false);
  const [next, setNext] = useState(forcedNext || "");
  const [upgraded, setUpgraded] = useState(false);
  const [regenerating, setRegenerating] = useState(false);
  const [note, setNote] = useState("");

  useEffect(() => {
    if (forcedNext) return;
    const n = new URLSearchParams(window.location.search).get("next") || "";
    setNext(n.startsWith("/admin") ? n : "");
  }, [forcedNext]);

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
    const fd = new FormData(e.currentTarget);
    const code = String(fd.get("code") || "").replace(/\s/g, "");
    const password = String(fd.get("password") || "");
    setBusy(true);
    setError("");
    const r = await call<Confirmed>("/auth/mfa/confirm", token, "POST", { code, ...(password ? { password } : {}) });
    setBusy(false);
    if (!r.ok) {
      setError(r.status === 401 ? "That code didn't match. Check the time on your phone and try the newest code." : r.error);
      return;
    }
    // With the password, the server swapped this sign-in for a two-factor
    // one. Keep the new token; the old one no longer works.
    if (r.data.token && user) {
      setToken(r.data.token, user, storedSession()?.remember ?? true);
      setUpgraded(true);
    }
    setCodes(r.data.recovery_codes || []);
    setBegin(null);
    void load();
  };

  const regenerate = async (e: React.FormEvent<HTMLFormElement>) => {
    e.preventDefault();
    const code = String(new FormData(e.currentTarget).get("code") || "").replace(/\s/g, "");
    setBusy(true);
    setError("");
    const r = await call<{ recovery_codes: string[] }>("/auth/mfa/recovery-codes", token, "POST", { code });
    setBusy(false);
    if (!r.ok) {
      setError(r.status === 401 ? "That code didn't match. Use the newest code from your app." : r.error);
      return;
    }
    setRegenerating(false);
    setUpgraded(true); // no sign-in step: this session is unchanged
    setCodes(r.data.recovery_codes || []);
    void load();
  };

  const forgetDevices = async () => {
    setBusy(true);
    setError("");
    const r = await call("/auth/mfa/trusted-devices", token, "DELETE");
    setBusy(false);
    if (!r.ok) { setError(r.error); return; }
    forgetDeviceToken();
    setNote("Every trusted device will ask for a code at its next sign-in.");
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
    const blob = new Blob([codesText(codes, user?.email)], { type: "text/plain" });
    const a = document.createElement("a");
    a.href = URL.createObjectURL(blob);
    a.download = "i-confess-recovery-codes.txt";
    a.click();
    URL.revokeObjectURL(a.href);
  };

  const print = () => {
    if (!codes) return;
    const w = window.open("", "_blank", "noopener=no,width=480,height=640");
    if (!w) return;
    const doc = w.document;
    doc.title = "I CONFESS recovery codes";
    const pre = doc.createElement("pre");
    pre.style.font = "16px/1.8 monospace";
    pre.textContent = codesText(codes, user?.email);
    doc.body.appendChild(pre);
    w.focus();
    w.print();
  };

  if (!token) {
    return <p className="small">Sign in to manage two-factor authentication.</p>;
  }

  return (
    <div className="sec-manager">
      {next && !status?.enabled && !codes && (
        <div className="sec-callout">
          <Icon n="shield" s={18} />
          <p>
            <b>The admin console needs two-factor authentication.</b> It takes about a minute. Enter your password when you confirm and you go straight to the console.
          </p>
        </div>
      )}

      {error && (
        <p className="sec-error" role="alert">
          {error}
        </p>
      )}
      {note && (
        <p className="small" role="status">
          {note}
        </p>
      )}

      <div className="wf-field">
        <span>Two-factor authentication</span>
        <b>{status == null ? "Checking…" : status.enabled ? "On" : status.pending ? "Started, not confirmed" : "Off"}</b>
      </div>
      {status?.enabled && typeof status.recovery_codes_remaining === "number" && (
        <div className="wf-field">
          <span>Recovery codes left</span>
          <b>{status.recovery_codes_remaining}{status.recovery_codes_remaining <= 3 ? " (running low: make a new set)" : ""}</b>
        </div>
      )}
      {status?.enabled && typeof status.trusted_devices === "number" && (
        <div className="wf-field">
          <span>Trusted devices</span>
          <b>{status.trusted_devices}</b>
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
            <button className="btn btn-ghost btn-sm" type="button" onClick={print}>
              Print
            </button>
          </div>
          {upgraded ? (
            <>
              <div className="sec-callout">
                <Icon n="check" s={18} />
                <p>
                  Two-factor is on{next ? ", and this sign-in already uses it" : ""}. Keep these codes somewhere safe before you go on.
                </p>
              </div>
              {next ? (
                <button className="btn btn-primary" type="button" onClick={() => router.push(next)}>
                  I&apos;ve saved them, open the console
                </button>
              ) : (
                <button className="btn btn-primary" type="button" onClick={() => setCodes(null)}>
                  I&apos;ve saved them
                </button>
              )}
            </>
          ) : (
            <>
              <div className="sec-callout">
                <Icon n="lock" s={18} />
                <p>
                  Two-factor is on. <b>Sign in again with a code</b> to use it on this device{next ? " and open the admin console" : ""}.
                </p>
              </div>
              <button className="btn btn-primary" type="button" onClick={signInAgain}>
                Sign in again
              </button>
            </>
          )}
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
          {begin.qr_svg && (
            // Drawn by the API from the setup URI. Shown as an image, never
            // injected as markup.
            <img className="sec-qr" src={`data:image/svg+xml;charset=utf-8,${encodeURIComponent(begin.qr_svg)}`} alt="QR code to scan with your authenticator app" width={196} height={196} />
          )}
          <ol className="sec-list">
            <li>
              Scan the QR code with your authenticator app. On this phone, <a href={begin.provisioning_uri}>open it in your authenticator</a> instead. Can&apos;t scan? Choose
              &ldquo;enter a setup key&rdquo; in the app and type this key:
              <code className="sec-key" aria-label="Setup key">
                {grouped(begin.secret)}
              </code>
              <span className="small">
                Time based, {begin.digits} digits, every {begin.period_seconds} seconds.
              </span>
            </li>
            <li>Enter the code the app shows now, and your password to carry on without signing in again.</li>
          </ol>
          <form onSubmit={(e) => void confirm(e)} className="sec-form">
            <div className="field">
              <label htmlFor="sec-code">Code</label>
              <input id="sec-code" name="code" inputMode="numeric" autoComplete="one-time-code" pattern="[0-9 ]{6,8}" required />
            </div>
            <div className="field">
              <label htmlFor="sec-cpw">Password</label>
              <input id="sec-cpw" name="password" type="password" autoComplete="current-password" />
            </div>
            <button className="btn btn-primary" type="submit" disabled={busy}>
              {busy ? "Checking…" : "Confirm"}
            </button>
          </form>
        </section>
      )}

      {status?.enabled && !codes && (
        <>
          {next && !upgraded && (
            <div className="sec-callout">
              <Icon n="lock" s={18} />
              <p>Two-factor is on. Sign in again with a code to open the admin console.</p>
              <button className="btn btn-primary btn-sm" type="button" onClick={signInAgain}>
                Sign in again
              </button>
            </div>
          )}
          {!regenerating ? (
            <button className="wf-textlink" type="button" onClick={() => setRegenerating(true)}>
              Make new recovery codes
            </button>
          ) : (
            <form onSubmit={(e) => void regenerate(e)} className="sec-form">
              <p className="small">Your current recovery codes stop working as soon as the new ones are made.</p>
              <div className="field">
                <label htmlFor="sec-rcode">Code from your app</label>
                <input id="sec-rcode" name="code" inputMode="numeric" autoComplete="one-time-code" required />
              </div>
              <div className="sec-actions">
                <button className="btn btn-ghost btn-sm" type="button" onClick={() => setRegenerating(false)}>
                  Cancel
                </button>
                <button className="btn btn-primary btn-sm" type="submit" disabled={busy}>
                  Make new codes
                </button>
              </div>
            </form>
          )}
          {!!status.trusted_devices && (
            <button className="wf-textlink" type="button" onClick={() => void forgetDevices()} disabled={busy}>
              Forget trusted devices
            </button>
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
    </div>
  );
}

function codesText(codes: string[], email?: string) {
  return `I CONFESS recovery codes${email ? ` for ${email}` : ""}\nEach works once, in place of a code from your authenticator app.\nMade ${new Date().toISOString().slice(0, 10)}.\n\n${codes.join("\n")}\n`;
}
