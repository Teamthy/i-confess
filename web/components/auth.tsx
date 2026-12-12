"use client";
import React, { useState } from "react";
import { Modal } from "./modal";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { Icon } from "./ui";
import { useApp, mutate, track } from "@/lib/store";
import { useAuth } from "@/lib/auth-context";
import { authFetch, landingFor } from "@/lib/auth-client";
import { appApi } from "@/lib/app-api";
import { useToast } from "@/lib/ui";
import { CATEGORIES } from "@/lib/data";
import { ALL_DAYS, deviceTimezone } from "@/lib/schedules";
import { safeNext } from "@/lib/safe-next";
import { usePasswordStrength, type StrengthHints } from "@/lib/password-strength";

/** Local and preview builds say what is missing; production stays plain. */
const DEV_HINTS = process.env.NODE_ENV !== "production";
const UNREACHABLE_DEV_HINT = "Developer note: the Go API isn't answering. Start it (cd server && go run ./cmd/server) or set IC_API_URL for this web server.";

const EMAIL_RE = /^[^\s@]+@[^\s@]+\.[^\s@]+$/;

/* ---------- small building blocks, shared by every auth form ---------- */

type FieldProps = React.InputHTMLAttributes<HTMLInputElement> & {
  label: string;
  icon?: string;
  hint?: React.ReactNode;
  error?: string;
  aside?: React.ReactNode;
};

/** A labelled input with a leading icon, an optional link beside the label
 * (Forgot password?), and an inline error that replaces the hint. */
function Field({ label, icon, hint, error, aside, id, children, ...input }: FieldProps & { children?: React.ReactNode }) {
  const gen = React.useId();
  const fid = id || gen;
  const noteId = error || hint ? `${fid}-note` : undefined;
  return (
    <div className={"ax-field" + (error ? " has-error" : "")}>
      <div className="ax-label-row">
        <label htmlFor={fid}>{label}</label>
        {aside}
      </div>
      <div className="ax-control">
        {icon && <span className="ax-lead" aria-hidden="true"><Icon n={icon} s={17} /></span>}
        <input {...input} id={fid} aria-invalid={error ? true : undefined} aria-describedby={noteId} />
        {children}
      </div>
      {error ? <p id={noteId} className="ax-note is-error">{error}</p> : hint ? <p id={noteId} className="ax-note">{hint}</p> : null}
    </div>
  );
}

type PasswordFieldProps = Omit<FieldProps, "type" | "icon"> & {
  meter?: boolean;
  /** The account's email and name, so the meter refuses passwords built from
   * them exactly as the server will. */
  hints?: StrengthHints;
};

/** Passwords stay hidden by default, with a keyboard-accessible reveal
 * control, a Caps Lock warning, and an optional strength meter. The meter
 * shows the API's verdict (lib/password-strength.ts); while it is refused,
 * the server's first reason replaces the hint. */
function PasswordField({ label, meter, hints, onChange, onKeyUp, hint, ...rest }: PasswordFieldProps) {
  const [visible, setVisible] = useState(false);
  const [caps, setCaps] = useState(false);
  const [value, setValue] = useState("");
  const verdict = usePasswordStrength(value, hints, !!meter);
  const reason = meter && value && verdict && !verdict.acceptable ? verdict.reasons[0] : undefined;
  const note = caps ? "Caps Lock is on." : reason || hint;
  return (
    <Field
      {...rest}
      label={label}
      icon="lock"
      type={visible ? "text" : "password"}
      hint={note}
      onChange={(e) => { setValue(e.target.value); onChange?.(e); }}
      onKeyUp={(e) => { setCaps(e.getModifierState?.("CapsLock") ?? false); onKeyUp?.(e); }}
    >
      <button
        className="ax-reveal"
        type="button"
        aria-label={visible ? `Hide ${label.toLowerCase()}` : `Show ${label.toLowerCase()}`}
        aria-pressed={visible}
        onClick={() => setVisible((v) => !v)}
      >
        <Icon n={visible ? "eyeOff" : "eye"} s={17} />
      </button>
      {meter && value && verdict && (
        <div className="ax-meter" data-score={Math.max(1, verdict.score)} data-acceptable={verdict.acceptable} aria-live="polite">
          <span className="ax-meter-bars" aria-hidden="true"><i /><i /><i /><i /></span>
          <span className="ax-meter-label">{verdict.label}</span>
        </div>
      )}
    </Field>
  );
}

/** A banner inside the form. Errors are announced as alerts. */
function Alert({ tone = "error", title, children, action }: { tone?: "error" | "info" | "success"; title: string; children?: React.ReactNode; action?: React.ReactNode }) {
  return (
    <div className={"ax-alert tone-" + tone} role={tone === "error" ? "alert" : "status"}>
      <span className="ax-alert-ic" aria-hidden="true"><Icon n={tone === "success" ? "check" : tone === "info" ? "info" : "info"} s={16} /></span>
      <div className="ax-alert-body">
        <b>{title}</b>
        {children && <div>{children}</div>}
        {action && <div className="ax-alert-action">{action}</div>}
      </div>
    </div>
  );
}

function Submit({ busy, busyLabel, children }: { busy: boolean; busyLabel: string; children: React.ReactNode }) {
  return (
    <button className="ax-btn ax-btn-primary" type="submit" disabled={busy} aria-busy={busy}>
      {busy ? <><span className="ax-spin" aria-hidden="true" />{busyLabel}</> : children}
    </button>
  );
}

function Head({ icon, title, sub }: { icon?: string; title: string; sub?: React.ReactNode }) {
  return (
    <div className="ax-head">
      {icon && <span className="ax-badge" aria-hidden="true"><Icon n={icon} s={22} /></span>}
      <h1>{title}</h1>
      {sub && <p className="sub">{sub}</p>}
    </div>
  );
}

type Problem = { title: string; body: string; unreachable?: boolean } | null;

/** One failure shape for every form: an inline banner (stays put) plus a
 * toast (catches the eye), and a developer hint when no API answered. */
function problemFor(r: { code?: string; message?: string; error?: string }, fallbackTitle: string): NonNullable<Problem> {
  const body = r.message || r.error || "Please try again.";
  if (r.code === "unreachable") return { title: "Can't reach I CONFESS", body, unreachable: true };
  return { title: fallbackTitle, body };
}

function ProblemBanner({ problem, onRetry }: { problem: Problem; onRetry?: () => void }) {
  if (!problem) return null;
  return (
    <Alert title={problem.title} action={problem.unreachable && onRetry ? <button type="button" className="ax-link" onClick={onRetry}>Try again</button> : undefined}>
      {problem.body}
      {problem.unreachable && DEV_HINTS && <p className="ax-dev">{UNREACHABLE_DEV_HINT}</p>}
    </Alert>
  );
}

/* ---------- pages ---------- */

export default function AuthPage({ kind }: { kind: string }) {
  const cards: Record<string, React.ReactNode> = {
    login: <Login />,
    register: <Onboarding />,
    forgot: <Forgot />,
    reset: <Reset />,
    welcome: <Welcome />,
    verifyEmail: <VerifyEmail />,
    verifyPhone: (
      <>
        <Head icon="msg" title="Phone verification" sub="Phone numbers aren't verified on the web yet. Your account works without one." />
        <Link className="ax-btn ax-btn-primary" href="/app/settings">Back to settings</Link>
      </>
    ),
  };
  return <div className={"ax-card" + (kind === "register" || kind === "welcome" ? " is-wide" : "")}>{cards[kind]}</div>;
}

function Login() {
  const router = useRouter(); const toast = useToast();
  const auth = useAuth();
  // The query string is read after mount so server and client render the same markup.
  const [search, setSearch] = useState("");
  React.useEffect(() => { setSearch(window.location.search); }, []);

  // Mirrors the signed-in account into the local UI store. `name` is the
  // display name the server supplied; the email-derived name is a last resort.
  const localSession = (email: string, name?: string) => {
    mutate((s) => { s.user = { name: name?.trim() || email.split("@")[0].replace(/[._]/g, " "), email, plan: "free", interests: s.user?.interests || [] }; });
  };

  const [busy, setBusy] = useState(false);
  const [problem, setProblem] = useState<Problem>(null);
  const [errors, setErrors] = useState<{ email?: string; pw?: string }>({});
  const [last, setLast] = useState<{ email: string; password: string } | null>(null);
  // "Remember me": kept signed in on this browser for 30 days unused, instead
  // of until the browser closes (at most 12 hours). The API enforces both.
  const [remember, setRemember] = useState(false);
  // On the code step: skip the code on this browser for 7 days.
  const [trustDevice, setTrustDevice] = useState(false);
  // Second step of sign-in: the password was right and the account has 2FA.
  // The credentials are held in memory only for the code request.
  const [mfaStep, setMfaStep] = useState<{ email: string; password: string; note: string } | null>(null);

  /**
   * Sign in for real, and fail out loud.
   *
   * The form always calls the API. A wrong password is a wrong password, and
   * the server says so. When no API answers at all, the form says plainly
   * that the server can't be reached: there is no local or demo session to
   * fall back to, because every screen behind sign-in reads the account from
   * the server. The button never silently does nothing.
   */
  const signIn = async (email: string, password: string, code?: string) => {
    setBusy(true); setProblem(null); setLast({ email, password });
    const result = await auth.login(email, password, code, remember, trustDevice);
    setBusy(false);
    if (result.ok) {
      setMfaStep(null);
      localSession(email, result.user?.display_name);
      track("account_created", { type: "login" });
      // Admins land in the console unless a ?next= says otherwise.
      const next = landingFor(window.location.search, safeNext(window.location.search), result.user?.admin_role);
      // An admin with no second factor would be refused by the console, so
      // send them to turn it on first rather than to a wall of 403s.
      if (result.mfaEnrolmentRequired) {
        toast("Admin access needs two-factor authentication", "info");
        router.push("/admin/two-factor");
        return;
      }
      toast("Welcome back", "success");
      router.push(next);
      return;
    }
    if (result.mfaRequired) {
      setMfaStep({ email, password, note: code ? "That code didn't work. Try the newest one, or a recovery code." : "" });
      return;
    }
    if (mfaStep && code && result.code !== "unreachable") {
      setMfaStep({ ...mfaStep, note: result.error || "That code didn't work." });
      return;
    }
    const p = problemFor(result, "We couldn't sign you in");
    setProblem(p);
    toast(p.unreachable ? "Can't reach the I CONFESS server" : p.body, "error");
  };

  const onLogin = (e: React.FormEvent<HTMLFormElement>) => {
    e.preventDefault();
    const fd = new FormData(e.currentTarget);
    const email = String(fd.get("email") || "").trim();
    const pw = String(fd.get("pw") || "");
    const errs: typeof errors = {};
    if (!email) errs.email = "Enter your email address.";
    else if (!EMAIL_RE.test(email)) errs.email = "That doesn't look like an email address.";
    if (!pw) errs.pw = "Enter your password.";
    setErrors(errs);
    if (errs.email || errs.pw) {
      (e.currentTarget.querySelector(errs.email ? "input[name=email]" : "input[name=pw]") as HTMLInputElement | null)?.focus();
      return;
    }
    void signIn(email, pw);
  };

  if (mfaStep) {
    return (
      <>
        <Head icon="shield" title="Enter your code" sub="Open your authenticator app and enter the six-digit code for I CONFESS." />
        <form noValidate onSubmit={(e) => { e.preventDefault(); const c = String(new FormData(e.currentTarget).get("code") || "").replace(/\s/g, ""); if (c) void signIn(mfaStep.email, mfaStep.password, c); }}>
          <ProblemBanner problem={problem} />
          <Field label="Code" name="code" icon="lock" required autoFocus inputMode="numeric" autoComplete="one-time-code"
            className="ax-code" error={mfaStep.note || undefined} hint="Lost your phone? Enter one of your recovery codes instead." />
          <label className="ax-check"><input type="checkbox" name="trust" checked={trustDevice} onChange={(e) => setTrustDevice(e.target.checked)} /> <span>Trust this device for 7 days. Don&apos;t tick this on a shared computer.</span></label>
          <Submit busy={busy} busyLabel="Checking…">Verify and log in</Submit>
        </form>
        <p className="ax-switch"><button className="ax-link" type="button" onClick={() => { setMfaStep(null); setProblem(null); }}>Use a different account</button></p>
      </>
    );
  }

  return (
    <>
      <Head title="Welcome back" sub="Log in to pick up your daily practice where you left it." />
      <form noValidate onSubmit={onLogin} aria-busy={busy}>
        <ProblemBanner problem={problem} onRetry={last ? () => void signIn(last.email, last.password) : undefined} />
        <Field label="Email" name="email" type="email" icon="mail" autoComplete="email" inputMode="email" placeholder="you@example.com"
          error={errors.email} onInput={() => errors.email && setErrors((x) => ({ ...x, email: undefined }))} />
        <PasswordField label="Password" name="pw" autoComplete="current-password" placeholder="Your password"
          error={errors.pw} onInput={() => errors.pw && setErrors((x) => ({ ...x, pw: undefined }))}
          aside={<Link className="ax-link ax-small" href="/forgot-password">Forgot password?</Link>} />
        <label className="ax-check"><input type="checkbox" name="remember" checked={remember} onChange={(e) => setRemember(e.target.checked)} /> <span>Remember me on this device</span></label>
        <Submit busy={busy} busyLabel="Logging in…">Log in</Submit>
      </form>
      <p className="ax-switch">New to I CONFESS? <Link className="ax-link" href={"/register" + search}>Create an account</Link></p>
    </>
  );
}

function Forgot() {
  const toast = useToast();
  const [busy, setBusy] = useState(false);
  const [problem, setProblem] = useState<Problem>(null);
  const [error, setError] = useState<string>();
  const [sentTo, setSentTo] = useState<string | null>(null);

  const send = async (email: string) => {
    setBusy(true); setProblem(null);
    // The API answers every address the same way, registered or not.
    const r = await authFetch("/auth/request-password-reset", { email });
    setBusy(false);
    if (r.ok) { setSentTo(email); toast("Reset link sent", "success"); return; }
    const p = problemFor(r, "We couldn't send the link");
    setProblem(p);
    toast(p.unreachable ? "Can't reach the I CONFESS server" : p.body, "error");
  };

  if (sentTo) {
    return (
      <>
        <Head icon="mail" title="Check your email" sub={<>If <b>{sentTo}</b> has an I CONFESS account, a link to choose a new password is on its way. It expires in an hour.</>} />
        <Link className="ax-btn ax-btn-primary" href="/login">Back to log in</Link>
        <p className="ax-switch">No email after a few minutes? Check spam, or <button className="ax-link" type="button" disabled={busy} onClick={() => void send(sentTo)}>{busy ? "sending…" : "send it again"}</button>.</p>
      </>
    );
  }
  return (
    <>
      <Head icon="lock" title="Reset your password" sub="Enter the email you signed up with and we'll send you a link to choose a new password." />
      <form noValidate onSubmit={(e) => {
        e.preventDefault();
        const email = String(new FormData(e.currentTarget).get("email") || "").trim();
        if (!EMAIL_RE.test(email)) { setError(email ? "That doesn't look like an email address." : "Enter your email address."); return; }
        setError(undefined); void send(email);
      }}>
        <ProblemBanner problem={problem} />
        <Field label="Email" name="email" type="email" icon="mail" autoComplete="email" inputMode="email" placeholder="you@example.com" error={error} autoFocus />
        <Submit busy={busy} busyLabel="Sending…">Send reset link</Submit>
      </form>
      <p className="ax-switch"><Link className="ax-link" href="/login"><Icon n="chevL" s={14} /> Back to log in</Link></p>
    </>
  );
}

function Reset() {
  const router = useRouter(); const toast = useToast();
  const [busy, setBusy] = useState(false);
  const [problem, setProblem] = useState<Problem>(null);
  const [errors, setErrors] = useState<{ p1?: string; p2?: string }>({});
  return (
    <>
      <Head icon="lock" title="Choose a new password" sub="Pick something you don't use anywhere else." />
      <form noValidate onSubmit={async (e) => {
        e.preventDefault();
        const fd = new FormData(e.currentTarget);
        const p1 = String(fd.get("p1") || ""); const p2 = String(fd.get("p2") || "");
        const errs: typeof errors = {};
        if (p1.length < 8) errs.p1 = "Use at least 8 characters.";
        if (!errs.p1 && p1 !== p2) errs.p2 = "The passwords don't match.";
        setErrors(errs);
        if (errs.p1 || errs.p2) return;
        const token = new URLSearchParams(window.location.search).get("token") || "";
        if (!token) { setProblem({ title: "This link is incomplete", body: "Open this page from the link in your reset email." }); return; }
        setBusy(true); setProblem(null);
        const r = await authFetch("/auth/reset-password", { token, password: p1 });
        setBusy(false);
        if (!r.ok) { const p = problemFor(r, "We couldn't update your password"); setProblem(p); toast(p.body, "error"); return; }
        toast("Password updated. Log in with the new one.", "success");
        router.push("/login");
      }}>
        <ProblemBanner problem={problem} />
        <PasswordField label="New password" name="p1" meter autoComplete="new-password" hint="At least 8 characters. Avoid common passwords." error={errors.p1} />
        <PasswordField label="Repeat password" name="p2" autoComplete="new-password" error={errors.p2} />
        <Submit busy={busy} busyLabel="Saving…">Save password</Submit>
      </form>
    </>
  );
}

function Welcome() {
  const st = useApp();
  const [interests, setInterests] = useState<string[]>(st.user?.interests || []);
  return (
    <>
      <Head title={`Welcome${st.user ? ", " + st.user.name.split(" ")[0] : ""}.`} sub="Choose the areas of life you want to start with. This shapes your recommendations, and you can change it any time." />
      <div className="ax-chips">
        {CATEGORIES.slice(0, 12).map((c) => (
          <button className="ax-chip" type="button" key={c.slug} aria-pressed={interests.includes(c.slug)} onClick={() => {
            const on = interests.includes(c.slug);
            const next = on ? interests.filter((x) => x !== c.slug) : [...interests, c.slug];
            setInterests(next);
            mutate((s) => { if (s.user) s.user.interests = next; });
          }}>{c.name}</button>
        ))}
      </div>
      <Link className="ax-btn ax-btn-primary" href="/app">Enter I CONFESS</Link>
    </>
  );
}

/** Opened from the verification email: `?token=` is consumed once, on mount. */
function VerifyEmail() {
  const [state, setState] = useState<"working" | "done" | "failed">("working");
  const [msg, setMsg] = useState("");
  React.useEffect(() => {
    const token = new URLSearchParams(window.location.search).get("token") || "";
    if (!token) { setState("failed"); setMsg("Open this page from the link in your verification email."); return; }
    void authFetch("/auth/verify-email", { token }).then((r) => {
      setState(r.ok ? "done" : "failed");
      if (!r.ok) setMsg(r.message || "That link has expired or was already used.");
    });
  }, []);
  return (
    <>
      <Head icon={state === "done" ? "check" : state === "failed" ? "info" : "mail"}
        title={state === "done" ? "Email verified" : state === "failed" ? "We couldn't verify that link" : "Verifying your email…"}
        sub={<span role="status">{state === "done" ? "Thank you. Your account is confirmed." : msg}</span>} />
      {state !== "working" && <Link className="ax-btn ax-btn-primary" href={state === "done" ? "/app" : "/login"}>{state === "done" ? "Open I CONFESS" : "Go to log in"}</Link>}
    </>
  );
}

function Onboarding() {
  const router = useRouter(); const toast = useToast(); const auth = useAuth();
  // Where the visitor was headed (a home CTA, a gated page). Same-origin paths only.
  const [next, setNext] = useState("/app");
  React.useEffect(() => { setNext(safeNext(window.location.search)); }, []);
  const [step, setStep] = useState(0);
  const [busy, setBusy] = useState(false);
  const [name, setName] = useState(""); const [email, setEmail] = useState("");
  const [interests, setInterests] = useState<string[]>([]);
  const [time, setTime] = useState("06:00"); const [len, setLen] = useState("10");
  const [remind, setRemind] = useState(true);
  const [modal, setModal] = useState<null | "consent" | "error" | "done">(null);
  const [errorText, setErrorText] = useState("");
  const [problem, setProblem] = useState<Problem>(null);

  // Step 1 creates the real account. The API answers an address that is
  // already registered exactly like a fresh one (no membership oracle), with
  // `pending` and no session — that visitor is sent to check their email.
  const account = async (e: React.FormEvent) => {
    e.preventDefault();
    const f = e.target as HTMLFormElement;
    if (!f.reportValidity()) return;
    const password = String(new FormData(f).get("password") || "");
    setBusy(true); setProblem(null);
    const r = await authFetch("/auth/register", { email: email.trim(), password, display_name: name.trim(), timezone: deviceTimezone() });
    setBusy(false);
    // An unreachable API means no account exists, so saying otherwise would
    // leave the visitor thinking they had registered.
    if (!r.ok) {
      const p = problemFor(r, "Your account wasn't created");
      if (p.unreachable) { setProblem(p); toast("Can't reach the I CONFESS server", "error"); return; }
      setErrorText(p.body); setModal("error"); return;
    }
    if (!r.token || !r.user) { setStep(1); return; }
    auth.setToken(r.token, r.user, r.remember ?? true);
    track("account_created");
    setStep(2);
  };
  const finish = async () => {
    const cats = interests.slice(0, 3);
    setBusy(true);
    const token = auth.token;
    // The practice lives on the account; without a session there is nowhere
    // to keep it, so ask the visitor to sign in rather than pretend.
    if (!token) { setBusy(false); toast("Sign in to save your practice"); router.push(`/login?next=${encodeURIComponent(next)}`); return; }
    let saved = true;
    {
      // Signed in: the practice lives on the account, so the reminder fires on
      // every device. Interests and schedules are keyed by category id; the
      // static library is keyed by slug.
      const list = await appApi<{ id: string; slug: string }[]>("/categories");
      const rows = list.ok && Array.isArray(list.data) ? list.data : [];
      const idOf = (slug: string) => rows.find((c) => c.slug === slug)?.id;
      const interestIds = interests.map(idOf).filter((x): x is string => !!x);
      const practiceIds = cats.map(idOf).filter((x): x is string => !!x);
      if (interestIds.length) {
        const r = await appApi("/me/interests", { token, method: "PUT", body: { category_ids: interestIds, source: "ONBOARDING" } });
        saved = saved && r.ok;
      }
      const sc = await appApi("/schedules", {
        token, method: "POST", idempotencyKey: crypto.randomUUID(),
        body: { label: "Daily practice", time, days_of_week: [...ALL_DAYS], timezone: deviceTimezone(), duration_seconds: Number(len) * 60, category_ids: practiceIds, enabled: true },
      });
      if (!sc.ok) { saved = false; toast(sc.message || "We couldn't save your practice time."); }
      const pr = await appApi("/me/notifications", { token, method: "PATCH", body: { scheduled_sessions: remind } });
      saved = saved && pr.ok;
    }
    setBusy(false);
    mutate((s) => {
      s.user = { name: name.trim(), email: email.trim(), plan: "free", interests };
    });
    track("onboarding_complete", { interests: interests.length });
    if (saved) setModal("done"); else router.push(next);
  };

  const steps = ["Account", "Email", "Interests", "Practice"];
  return (
    <>
      <Modal open={modal === "consent"} onClose={() => setModal(null)} title="What you are agreeing to" icon="shield"
        actions={<button className="btn btn-primary" type="button" onClick={() => setModal(null)}>Got it</button>}>
        <ul className="modal-list">
          <li><b>Product analytics.</b> Events like “a session started” help us fix what is broken. They are never advertising profiles.</li>
          <li><b>Your private words stay private.</b> Nothing you write is read by anyone unless you submit it for community review.</li>
          <li><b>You can leave any time.</b> Export or delete everything from Settings. Deletion is complete.</li>
        </ul>
      </Modal>
      <Modal open={modal === "error"} onClose={() => setModal(null)} title="Your account wasn't created" icon="info" tone="danger"
        actions={<><Link className="btn btn-ghost" href="/login">I already have one</Link><button className="btn btn-primary" type="button" onClick={() => setModal(null)}>Try again</button></>}>
        <p>{errorText}</p>
      </Modal>
      <Modal open={modal === "done"} onClose={() => router.push(next)} title="You're all set" icon="check" tone="success"
        actions={<button className="btn btn-primary btn-lg" type="button" onClick={() => router.push(next)} style={{ width: "100%", justifyContent: "center" }}>Open I CONFESS</button>}>
        <p>Your daily practice is ready: {len} minutes at {time}{interests.length ? `, starting with ${interests.slice(0, 3).map((x) => CATEGORIES.find((c) => c.slug === x)?.name).filter(Boolean).join(", ")}` : ""}.</p>
      </Modal>
      <ol className="ax-steps" aria-label="Sign-up progress">
        {steps.map((t, i) => (
          <li key={t} className={i < step ? "done" : i === step ? "now" : ""} aria-current={i === step ? "step" : undefined}>
            <span className="ax-step-dot" aria-hidden="true">{i < step ? <Icon n="check" s={12} /> : i + 1}</span>
            <span className="ax-step-name">{t}</span>
          </li>
        ))}
      </ol>
      <p className="ax-sr" aria-live="polite">Step {step + 1} of 4: {steps[step]}</p>
      {step === 0 && (
        <>
          <Head title="Create your account" sub="Free for the core daily practice. Premium adds depth when you want it." />
          <form onSubmit={account} aria-busy={busy}>
            <ProblemBanner problem={problem} />
            <Field label="Name" value={name} onChange={(e) => setName(e.target.value)} required autoComplete="name" icon="user" placeholder="What should we call you?" />
            <Field label="Email" value={email} onChange={(e) => setEmail(e.target.value)} type="email" required autoComplete="email" inputMode="email" icon="mail" placeholder="you@example.com" />
            <PasswordField label="Password" name="password" required minLength={8} meter hints={{ email, name }} autoComplete="new-password" placeholder="At least 8 characters" hint="At least 8 characters. Avoid common passwords." />
            <label className="ax-check"><input type="checkbox" required /> <span>I consent to product analytics and understand my private content is never reviewed unless I submit it. <button type="button" className="ax-link" onClick={() => setModal("consent")}>What this means</button></span></label>
            <Submit busy={busy} busyLabel="Creating account…">Create account</Submit>
          </form>
          <p className="ax-switch">Already have an account? <Link className="ax-link" href={`/login?next=${encodeURIComponent(next)}`}>Log in</Link><span className="ax-switch-alt"><Link className="ax-link" href="/forgot-password">Forgot password?</Link></span></p>
        </>
      )}
      {step === 1 && (
        <>
          <Head icon="mail" title="Check your email" sub={<>We sent a link to <b>{email}</b>. Open it to finish setting up, then log in. If you already have an account, the email says so.</>} />
          <div className="ax-row">
            <button className="ax-btn ax-btn-ghost" type="button" onClick={() => setStep(0)}>Back</button>
            <Link className="ax-btn ax-btn-primary" href={`/login?next=${encodeURIComponent(next)}`}>Go to log in</Link>
          </div>
        </>
      )}
      {step === 2 && (
        <>
          <Head title="What are you carrying?" sub="Pick 3 or more areas. This shapes your recommendations and default practice, and you can change it any time." />
          <div className="ax-chips">
            {CATEGORIES.map((c) => (
              <button className="ax-chip" type="button" key={c.slug} aria-pressed={interests.includes(c.slug)} onClick={() => setInterests((p) => p.includes(c.slug) ? p.filter((x) => x !== c.slug) : [...p, c.slug])}>{c.name}</button>
            ))}
          </div>
          <p className="ax-count">{interests.length} selected{interests.length < 3 ? ", pick at least 3" : ""}</p>
          <div className="ax-row">
            <button className="ax-btn ax-btn-ghost" type="button" onClick={() => router.push(next)}>Skip</button>
            <button className="ax-btn ax-btn-primary" type="button" disabled={interests.length < 3} onClick={() => setStep(3)}>Continue</button>
          </div>
        </>
      )}
      {step === 3 && (
        <>
          <Head title="Set up your practice" sub="Two minutes now, a habit for later." />
          <Field label="When do you want to practise?" type="time" icon="clock" value={time} onChange={(e) => setTime(e.target.value)} />
          <div className="ax-field"><span className="ax-label">Session length</span>
            <div className="ax-seg" role="group" aria-label="Session length">
              {[["5", "5 min"], ["10", "10 min"], ["15", "15 min"]].map(([v, l]) => (
                <button key={v} type="button" aria-pressed={len === v} onClick={() => setLen(v)}>{l}</button>
              ))}
            </div></div>
          <div className="ax-toggle"><span><b>Daily reminder</b><small>A gentle nudge at {time}.</small></span>
            <button className="ax-switch-btn" type="button" role="switch" aria-checked={remind} onClick={() => setRemind(!remind)} aria-label="Daily reminder" /></div>
          <div className="ax-row">
            <button className="ax-btn ax-btn-ghost" type="button" onClick={() => setStep(2)}>Back</button>
            <button className="ax-btn ax-btn-primary" type="button" onClick={finish} disabled={busy} aria-busy={busy}>{busy ? <><span className="ax-spin" aria-hidden="true" />Saving…</> : "Finish setup"}</button>
          </div>
        </>
      )}
    </>
  );
}
