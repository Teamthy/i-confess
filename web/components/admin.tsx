"use client";

/* ============================================================================
   I CONFESS web — the admin console.

   One web app now serves both audiences, so the console lives here rather than
   in a second Next.js project with its own visual language. Three rules keep
   that safe:

   1. THE SERVER DECIDES. Nothing here is gated by a client-side role check
      that the API does not repeat. Every panel simply calls its admin
      endpoint with the session's bearer token; a non-admin gets 403 from the
      API and the console renders that fact. The gate below is a courtesy, not
      a security boundary.
   2. NO SECOND DESIGN SYSTEM. The old console shipped an indigo/violet
      palette the design system had already retired. These panels use the
      I CONFESS tokens, so the admin surface reads as the same product.
   3. HONEST STATES. Loading, empty, forbidden and unreachable are four
      different sentences, and none of them is a status code.
   ========================================================================= */

import React, { useCallback, useEffect, useState } from "react";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { Icon } from "./ui";
import { useAuth } from "@/lib/auth-context";
import { useAdminMe } from "./admin-shell";

/* ------------------------------------------------------------ transport */

export type AdminResult<T> = { ok: true; data: T } | { ok: false; status: number; message: string };

export async function adminApi<T>(
  path: string,
  token: string | null,
  init: { method?: string; body?: unknown; signal?: AbortSignal } = {}
): Promise<AdminResult<T>> {
  if (!token) return { ok: false, status: 401, message: "Sign in with an administrator account." };
  let response: Response;
  try {
    response = await fetch(`/api${path}`, {
      method: init.method || "GET",
      cache: "no-store",
      signal: init.signal,
      headers: {
        accept: "application/json",
        authorization: `Bearer ${token}`,
        ...(init.body ? { "content-type": "application/json" } : {}),
      },
      ...(init.body ? { body: JSON.stringify(init.body) } : {}),
    });
  } catch {
    return { ok: false, status: 0, message: "The API is not reachable from this deployment." };
  }
  const data = await response.json().catch(() => ({}));
  if (!response.ok) {
    const message =
      typeof (data as { error?: string }).error === "string"
        ? (data as { error: string }).error
        : response.status === 403
          ? "This account does not hold an admin role."
          : response.status === 401
            ? "That session has expired. Sign in again."
            : "That request could not be completed.";
    return { ok: false, status: response.status, message };
  }
  return { ok: true, data: data as T };
}

/** Loads one admin endpoint and keeps its four states apart. */
export function useAdminResource<T>(path: string, enabled = true) {
  const { token } = useAuth();
  const [state, setState] = useState<{ data: T | null; error: string; loading: boolean }>({
    data: null,
    error: "",
    loading: true,
  });

  const reload = useCallback(() => {
    if (!enabled) return;
    const controller = new AbortController();
    setState((s) => ({ ...s, loading: true }));
    void adminApi<T>(path, token, { signal: controller.signal }).then((result) => {
      if (controller.signal.aborted) return;
      setState(
        result.ok ? { data: result.data, error: "", loading: false } : { data: null, error: result.message, loading: false }
      );
    });
    return () => controller.abort();
  }, [path, token, enabled]);

  useEffect(() => reload(), [reload]);
  return { ...state, reload };
}

/* ----------------------------------------------------------------- gate */

/** Renders children only once the server says this session may use the
 * console; otherwise says why, and what to do about it. The API still
 * re-checks every request; this just turns a wall of 403s into one sentence. */
export function AdminGate({ children }: { children: React.ReactNode }) {
  const { token, loading: authLoading } = useAuth();
  const { me, loading, error, status, reload } = useAdminMe();

  if (authLoading || (loading && !me && !error)) {
    return (
      <div className="adm-note" role="status">
        Checking your access…
      </div>
    );
  }
  if (!token || status === 401) {
    return (
      <AccessState icon="lock" title="Sign in with an admin account" body="The console reads and writes live data through the API, which checks your role on every request.">
        <Link className="btn btn-primary" href="/login?next=/admin">
          Sign in
        </Link>
      </AccessState>
    );
  }
  if (!me) {
    return (
      <AccessState icon="info" title="Can't check your access" body={error || "Try again in a moment."}>
        <button className="btn btn-primary" type="button" onClick={reload}>
          Try again
        </button>
      </AccessState>
    );
  }
  if (me.access === "no_role") {
    return (
      <AccessState icon="user" title="This account isn't an admin" body={`${me.email} has no admin role. A super admin can grant one under Users.`}>
        <Link className="btn btn-primary" href="/app">
          Back to the app
        </Link>
      </AccessState>
    );
  }
  if (me.access === "mfa_enrol") {
    return (
      <AccessState icon="shield" title="Turn on two-factor first" body={me.reason}>
        <Link className="btn btn-primary" href="/app/settings/security?next=/admin">
          Set up two-factor
        </Link>
      </AccessState>
    );
  }
  if (me.access === "mfa_signin") {
    return (
      <AccessState icon="shield" title="Sign in again with your code" body={me.reason}>
        <SignInAgain />
      </AccessState>
    );
  }
  return <>{children}</>;
}

function SignInAgain() {
  const { logout } = useAuth();
  const router = useRouter();
  // Navigate first: signing out re-renders this gate, which would unmount the
  // button before a Link navigation completes.
  const go = () => {
    router.push("/login?next=/admin");
    logout();
  };
  return (
    <button className="btn btn-primary" type="button" onClick={go}>
      Sign in again
    </button>
  );
}

function AccessState({ icon, title, body, children }: { icon: string; title: string; body: string; children?: React.ReactNode }) {
  return (
    <div className="adm-access">
      <span className="adm-access-ic">
        <Icon n={icon} s={30} />
      </span>
      <h2>{title}</h2>
      <p>{body}</p>
      <div className="adm-access-cta">{children}</div>
    </div>
  );
}

/* -------------------------------------------------------------- panels */

const number = (value: unknown) => (typeof value === "number" ? value.toLocaleString() : "—");

export function AdminOverview() {
  const stats = useAdminResource<Record<string, unknown>>("/admin/stats");
  const queue = useAdminResource<{ stats?: Record<string, number>; types?: string[]; durable?: boolean }>("/admin/queue");
  const bible = useAdminResource<Record<string, unknown>>("/admin/bible/overview");

  const statusCounts = (stats.data?.confessions_by_status || {}) as Record<string, number>;

  return (
    <>
      {stats.error && <div className="adm-note error">{stats.error}</div>}

      <div className="adm-stats">
        {[
          ["Categories", stats.data?.categories],
          ["Confessions", stats.data?.confessions],
          ["Published", stats.data?.published],
          ["Voices", stats.data?.voices],
          ["Bible translations", bible.data?.translations],
          ["Rights pending", bible.data?.pending_review],
        ].map(([label, value]) => (
          <div className="adm-stat" key={String(label)}>
            <span>{String(label)}</span>
            <b>{stats.loading && bible.loading ? "…" : number(value)}</b>
          </div>
        ))}
      </div>

      <div className="adm-grid">
        <section className="adm-card">
          <h3>Content lifecycle</h3>
          {Object.keys(statusCounts).length === 0 ? (
            <p className="small">No confessions are in flight.</p>
          ) : (
            <ul className="adm-list">
              {Object.entries(statusCounts).map(([status, count]) => (
                <li key={status}>
                  <span>{status.replace(/_/g, " ")}</span>
                  <b>{count}</b>
                </li>
              ))}
            </ul>
          )}
          <Link className="textlink" href="/admin/content">
            Open content <Icon n="arrow" s={12} />
          </Link>
        </section>

        <section className="adm-card">
          <h3>Background queue</h3>
          {queue.error ? (
            <p className="small">{queue.error}</p>
          ) : (
            <>
              <ul className="adm-list">
                {Object.entries(queue.data?.stats || {}).map(([status, count]) => (
                  <li key={status}>
                    <span>{status}</span>
                    <b>{count as number}</b>
                  </li>
                ))}
              </ul>
              <p className="small">
                {queue.data?.durable ? "Durable queue" : "In-memory queue"} · {(queue.data?.types || []).length} job
                types
              </p>
            </>
          )}
        </section>

        <section className="adm-card">
          <h3>Bible platform</h3>
          {bible.error ? (
            <p className="small">{bible.error}</p>
          ) : (
            <ul className="adm-list">
              {[
                ["Active translations", bible.data?.active],
                ["Published audio", bible.data?.published_audio],
                ["Offline packages", bible.data?.offline_packages],
                ["Failed imports · 7d", bible.data?.failed_imports],
              ].map(([label, value]) => (
                <li key={String(label)}>
                  <span>{String(label)}</span>
                  <b>{number(value)}</b>
                </li>
              ))}
            </ul>
          )}
          <Link className="textlink" href="/admin/bible">
            Bible operations <Icon n="arrow" s={12} />
          </Link>
        </section>
      </div>
    </>
  );
}

type AdminCategory = { id: string; name: string; slug: string; status: string; premium?: boolean; sort_order?: number };
type AdminConfession = { id: string; title: string; status: string; category_id: string; intensity?: number; language?: string };

export function AdminContent() {
  const { token } = useAuth();
  const categories = useAdminResource<AdminCategory[]>("/admin/categories");
  const confessions = useAdminResource<AdminConfession[]>("/admin/confessions");
  const [message, setMessage] = useState("");
  const [busy, setBusy] = useState("");
  const [filter, setFilter] = useState("");

  const rows = (Array.isArray(confessions.data) ? confessions.data : []).filter((c) =>
    !filter.trim() ? true : c.title.toLowerCase().includes(filter.trim().toLowerCase()) || c.status === filter.trim()
  );

  /* The lifecycle is a forward-only graph the server enforces; an illegal
     transition answers 409 and the console shows that rather than hiding the
     option, because which transitions are legal is the server's rule. */
  const setStatus = async (id: string, status: string) => {
    setBusy(id);
    setMessage("");
    const result = await adminApi(`/admin/confessions/${encodeURIComponent(id)}`, token, {
      method: "PATCH",
      body: { status },
    });
    setBusy("");
    setMessage(result.ok ? `Moved to ${status.replace(/_/g, " ")}.` : result.message);
    if (result.ok) confessions.reload();
  };

  return (
    <>
      {message && <div className="adm-note">{message}</div>}

      <section className="adm-card">
        <h3>Categories</h3>
        {categories.error && <p className="small">{categories.error}</p>}
        {categories.loading && <p className="small">Loading…</p>}
        <div className="adm-chips">
          {(Array.isArray(categories.data) ? categories.data : []).map((c) => (
            <span className={"adm-chip" + (c.status === "published" ? " on" : "")} key={c.id}>
              {c.name}
              <em>{c.status}</em>
            </span>
          ))}
        </div>
      </section>

      <section className="adm-card">
        <div className="adm-card-head">
          <h3>Confessions</h3>
          <input
            className="adm-input"
            value={filter}
            placeholder="Filter by title or status"
            aria-label="Filter confessions"
            onChange={(e) => setFilter(e.target.value)}
          />
        </div>
        {confessions.error && <p className="small">{confessions.error}</p>}
        {confessions.loading && <p className="small">Loading…</p>}
        {!confessions.loading && rows.length === 0 && <p className="small">Nothing matches that filter.</p>}
        <div className="adm-table-wrap">
          <table className="adm-table">
            <thead>
              <tr>
                <th>Title</th>
                <th>Status</th>
                <th>Move to</th>
              </tr>
            </thead>
            <tbody>
              {rows.slice(0, 60).map((c) => (
                <tr key={c.id}>
                  <td>
                    <b>{c.title}</b>
                    <small>
                      {c.language || "en"} · intensity {c.intensity ?? "—"}
                    </small>
                  </td>
                  <td>
                    <span className="adm-status">{c.status.replace(/_/g, " ")}</span>
                  </td>
                  <td>
                    <select
                      aria-label={`Status for ${c.title}`}
                      className="adm-input"
                      value=""
                      disabled={busy === c.id}
                      onChange={(e) => e.target.value && setStatus(c.id, e.target.value)}
                    >
                      <option value="">Change…</option>
                      {["content_review", "theological_review", "audio_production", "audio_qa", "approved", "published", "archived"].map(
                        (s) => (
                          <option key={s} value={s}>
                            {s.replace(/_/g, " ")}
                          </option>
                        )
                      )}
                    </select>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
        {rows.length > 60 && <p className="small">Showing the first 60 of {rows.length}.</p>}
      </section>
    </>
  );
}

export function AdminModeration() {
  const { token } = useAuth();
  const queue = useAdminResource<Record<string, unknown>>("/admin/moderation/queue");
  const [message, setMessage] = useState("");
  const [notes, setNotes] = useState<Record<string, string>>({});

  /* The queue payload groups by kind; the console renders whatever groups the
     API returns rather than assuming a fixed set. */
  const groups = Object.entries(queue.data || {}).filter(([, value]) => Array.isArray(value)) as [string, Record<string, unknown>[]][];

  const decide = async (id: string, decision: string) => {
    const note = (notes[id] || "").trim();
    if (note.length < 4) {
      setMessage("A short reason is required — the decision is recorded against your account.");
      return;
    }
    const result = await adminApi(`/admin/moderation/user-confessions/${encodeURIComponent(id)}/review`, token, {
      method: "POST",
      body: { decision, note },
    });
    setMessage(result.ok ? `Recorded: ${decision}.` : result.message);
    if (result.ok) queue.reload();
  };

  return (
    <>
      {message && <div className="adm-note">{message}</div>}
      {queue.error && <div className="adm-note error">{queue.error}</div>}
      {queue.loading && <div className="adm-note">Loading the queue…</div>}

      {!queue.loading && groups.length === 0 && (
        <div className="adm-empty">
          <h2>Nothing is waiting</h2>
          <p>The moderation queue is empty. Submitted community content and editorial items appear here.</p>
        </div>
      )}

      {groups.map(([kind, items]) => (
        <section className="adm-card" key={kind}>
          <h3>{kind.replace(/_/g, " ")}</h3>
          {items.length === 0 ? (
            <p className="small">Empty.</p>
          ) : (
            items.slice(0, 25).map((item, i) => {
              const id = String(item.id ?? i);
              return (
                <div className="adm-row" key={id}>
                  <div>
                    <b>{String(item.title || item.body || item.reason || id).slice(0, 140)}</b>
                    <small>
                      {String(item.status || item.state || "pending")} · {String(item.created_at || "").slice(0, 10)}
                    </small>
                  </div>
                  {kind.includes("confession") && (
                    <div className="adm-row-actions">
                      <input
                        className="adm-input"
                        placeholder="Reason (recorded)"
                        value={notes[id] || ""}
                        aria-label={`Reason for ${id}`}
                        onChange={(e) => setNotes({ ...notes, [id]: e.target.value })}
                      />
                      <button className="btn btn-primary btn-sm" onClick={() => decide(id, "approved")}>
                        Approve
                      </button>
                      <button className="btn btn-ghost btn-sm" onClick={() => decide(id, "rejected")}>
                        Reject
                      </button>
                    </div>
                  )}
                </div>
              );
            })
          )}
        </section>
      ))}
    </>
  );
}

type AdminUser = { id: string; email: string; display_name?: string; role?: string; status?: string };

export function AdminUsers() {
  const { token } = useAuth();
  const admins = useAdminResource<AdminUser[]>("/admin/users/admins");
  const [email, setEmail] = useState("");
  const [role, setRole] = useState("admin");
  const [message, setMessage] = useState("");

  const grant = async (method: "POST" | "DELETE") => {
    if (!email.trim()) return;
    const result = await adminApi("/admin/users/role", token, { method, body: { email: email.trim(), role } });
    setMessage(result.ok ? (method === "POST" ? `Granted ${role} to ${email}.` : `Revoked ${role} from ${email}.`) : result.message);
    if (result.ok) {
      setEmail("");
      admins.reload();
    }
  };

  return (
    <>
      {message && <div className="adm-note">{message}</div>}

      <section className="adm-card">
        <h3>Grant or revoke a role</h3>
        <p className="small">
          Roles are re-read from the database on every request, so a change takes effect immediately — including
          revocation of a session already in flight.
        </p>
        <div className="adm-row-actions">
          <input
            className="adm-input"
            type="email"
            placeholder="person@example.com"
            aria-label="Account email"
            value={email}
            onChange={(e) => setEmail(e.target.value)}
          />
          <select className="adm-input" aria-label="Role" value={role} onChange={(e) => setRole(e.target.value)}>
            {["admin", "super_admin", "audio_producer", "voice_manager"].map((r) => (
              <option key={r} value={r}>
                {r.replace(/_/g, " ")}
              </option>
            ))}
          </select>
          <button className="btn btn-primary btn-sm" onClick={() => grant("POST")}>
            Grant
          </button>
          <button className="btn btn-ghost btn-sm" onClick={() => grant("DELETE")}>
            Revoke
          </button>
        </div>
      </section>

      <section className="adm-card">
        <h3>Administrators</h3>
        {admins.error && <p className="small">{admins.error}</p>}
        {admins.loading && <p className="small">Loading…</p>}
        <div className="adm-table-wrap">
          <table className="adm-table">
            <thead>
              <tr>
                <th>Account</th>
                <th>Role</th>
                <th>Status</th>
              </tr>
            </thead>
            <tbody>
              {(Array.isArray(admins.data) ? admins.data : []).map((u) => (
                <tr key={u.id}>
                  <td>
                    <b>{u.display_name || u.email}</b>
                    <small>{u.email}</small>
                  </td>
                  <td>
                    <span className="adm-status">{(u.role || "admin").replace(/_/g, " ")}</span>
                  </td>
                  <td>{u.status || "active"}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      </section>
    </>
  );
}

export function AdminAudit() {
  const audit = useAdminResource<Record<string, unknown>[]>("/admin/audit");
  const metrics = useAdminResource<Record<string, unknown>>("/admin/metrics");
  const entries = Array.isArray(audit.data) ? audit.data : [];

  return (
    <>
      {audit.error && <div className="adm-note error">{audit.error}</div>}

      <section className="adm-card">
        <h3>Security counters</h3>
        {metrics.error ? (
          <p className="small">{metrics.error}</p>
        ) : (
          <ul className="adm-list">
            {Object.entries(metrics.data || {})
              .filter(([, v]) => typeof v === "number")
              .slice(0, 12)
              .map(([k, v]) => (
                <li key={k}>
                  <span>{k.replace(/_/g, " ")}</span>
                  <b>{v as number}</b>
                </li>
              ))}
          </ul>
        )}
      </section>

      <section className="adm-card">
        <h3>Recent privileged actions</h3>
        {audit.loading && <p className="small">Loading…</p>}
        {!audit.loading && entries.length === 0 && <p className="small">No privileged action has been recorded yet.</p>}
        <div className="adm-table-wrap">
          <table className="adm-table">
            <thead>
              <tr>
                <th>When</th>
                <th>Actor</th>
                <th>Action</th>
                <th>Target</th>
              </tr>
            </thead>
            <tbody>
              {entries.slice(0, 80).map((entry, i) => (
                <tr key={String(entry.id ?? i)}>
                  <td>{String(entry.created_at || entry.at || "").slice(0, 19).replace("T", " ")}</td>
                  <td>{String(entry.actor_email || entry.actor_id || entry.actor || "—")}</td>
                  <td>
                    <span className="adm-status">{String(entry.action || entry.event || "—")}</span>
                  </td>
                  <td>{String(entry.target_id || entry.target || entry.entity_id || "—")}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      </section>
    </>
  );
}

/* ------------------------------------------------------------ audio QA */

type AdminAudioJob = {
  id: string;
  confession_id: string;
  voice_id: string;
  status: string;
  audio_asset_id?: string;
  error_code?: string;
  created_at?: string;
};

/** Generation jobs with the QA actions for a render that reached the bench.
 *  The server owns every transition: Approve, Reject and Publish are three
 *  separate endpoints on the asset, and each answer is shown as given. */
export function AdminAudio() {
  const { token } = useAuth();
  const jobs = useAdminResource<AdminAudioJob[]>("/admin/audio/jobs");
  const [notes, setNotes] = useState<Record<string, string>>({});
  const [message, setMessage] = useState("");
  const [busy, setBusy] = useState("");

  const act = async (jobID: string, assetID: string, action: "qa/approve" | "qa/reject" | "publish", note: string) => {
    const trimmed = note.trim();
    if ((action === "qa/reject" || action === "qa/approve") && trimmed.length < 4) {
      setMessage("A QA note of at least four characters is required — the decision is recorded against your account.");
      return;
    }
    setBusy(jobID);
    const result = await adminApi<unknown>(`/admin/audio/${encodeURIComponent(assetID)}/${action}`, token, {
      method: "POST",
      body: trimmed ? { note: trimmed } : undefined,
    });
    setBusy("");
    setMessage(result.ok ? `Recorded: ${action.replace("/", " ")}.` : result.message);
    if (result.ok) {
      setNotes((n) => ({ ...n, [jobID]: "" }));
      jobs.reload();
    }
  };

  return (
    <>
      {message && <div className="adm-note">{message}</div>}
      {jobs.error && <div className="adm-note error">{jobs.error}</div>}
      {jobs.loading && <div className="adm-note">Loading generation jobs…</div>}

      <section className="adm-card">
        <div className="adm-card-head">
          <h3>Generation jobs</h3>
          <button className="btn btn-ghost btn-sm" onClick={() => jobs.reload()}>
            Refresh
          </button>
        </div>
        {!jobs.loading && !jobs.error && (Array.isArray(jobs.data) ? jobs.data : []).length === 0 && (
          <p className="small">No audio has been requested yet.</p>
        )}
        <div className="adm-table-wrap">
          <table className="adm-table">
            <thead>
              <tr>
                <th>Confession</th>
                <th>Voice</th>
                <th>Status</th>
                <th>QA</th>
              </tr>
            </thead>
            <tbody>
              {(Array.isArray(jobs.data) ? jobs.data : []).slice(0, 50).map((job) => {
                const pendingQA = job.status === "succeeded" && !!job.audio_asset_id;
                const note = (notes[job.id] || "").trim();
                const assetID = job.audio_asset_id || "";
                return (
                  <tr key={job.id}>
                    <td>
                      <b>{job.confession_id}</b>
                      <small>{(job.created_at || "").slice(0, 19).replace("T", " ")}</small>
                    </td>
                    <td>{job.voice_id || "—"}</td>
                    <td>
                      <span className="adm-status">{job.status}</span>
                      {job.error_code && <small>{job.error_code}</small>}
                    </td>
                    <td>
                      {pendingQA ? (
                        <div className="adm-row-actions">
                          <input
                            className="adm-input"
                            placeholder="QA note (required)"
                            aria-label={`QA note for ${job.id}`}
                            value={notes[job.id] || ""}
                            onChange={(e) => setNotes({ ...notes, [job.id]: e.target.value })}
                          />
                          <button
                            className="btn btn-primary btn-sm"
                            disabled={note.length < 4 || busy === job.id}
                            onClick={() => act(job.id, assetID, "qa/approve", note)}
                          >
                            Approve
                          </button>
                          <button
                            className="btn btn-ghost btn-sm"
                            disabled={note.length < 4 || busy === job.id}
                            onClick={() => act(job.id, assetID, "qa/reject", note)}
                          >
                            Reject
                          </button>
                          <button
                            className="btn btn-ghost btn-sm"
                            disabled={busy === job.id}
                            onClick={() => act(job.id, assetID, "publish", "")}
                          >
                            Publish
                          </button>
                        </div>
                      ) : (
                        <span className="small">{job.audio_asset_id ? "asset recorded" : "no asset"}</span>
                      )}
                    </td>
                  </tr>
                );
              })}
            </tbody>
          </table>
        </div>
        {(Array.isArray(jobs.data) ? jobs.data : []).length > 50 && (
          <p className="small">Showing the first 50 of {jobs.data!.length}.</p>
        )}
      </section>
    </>
  );
}

/* -------------------------------------------------------------- pricing */

type AdminPlan = {
  id?: string;
  code?: string;
  name: string;
  description?: string;
  interval: string;
  trial_days?: number;
  features?: string[];
  prices?: Record<string, { currency?: string; minor?: number; display?: string }>;
};

/** Pricing is admin-edited, never hard-coded: the form writes one plan back
 *  to PUT /admin/plans and the table shows what the API now serves. Amounts
 *  are in minor units (kobo, cents) because that is what the API stores; the
 *  server formats the display price. A plan whose code matches a Paystack plan
 *  (PAYSTACK_PLAN_<CODE>_NGN) can be bought on the web. */
export function AdminPricing() {
  const { token } = useAuth();
  const plans = useAdminResource<{ plans?: AdminPlan[]; currencies?: string[] }>("/admin/plans");
  const currencies = plans.data?.currencies || ["NGN", "USD", "GBP", "EUR", "PHP"];
  const [code, setCode] = useState("");
  const [name, setName] = useState("");
  const [description, setDescription] = useState("");
  const [interval, setInterval] = useState("month");
  const [trial, setTrial] = useState(7);
  const [features, setFeatures] = useState("premium_voices, offline_downloads, long_sessions");
  const [amounts, setAmounts] = useState<Record<string, string>>({});
  const [message, setMessage] = useState("");
  const [busy, setBusy] = useState(false);

  const edit = (p: AdminPlan) => {
    setCode(p.id || p.code || "");
    setName(p.name);
    setDescription(p.description || "");
    setInterval(p.interval);
    setTrial(p.trial_days ?? 7);
    setFeatures((p.features || []).join(", "));
    const next: Record<string, string> = {};
    for (const [cur, a] of Object.entries(p.prices || {})) next[cur] = a.minor != null ? String(a.minor) : "";
    setAmounts(next);
    setMessage(`Editing ${p.id || p.code}. Saving replaces it.`);
  };

  const submit = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!code.trim() || !name.trim()) {
      setMessage("A plan code and name are required.");
      return;
    }
    const prices: Record<string, { currency: string; minor: number }> = {};
    for (const cur of currencies) {
      const raw = (amounts[cur] || "").trim();
      if (raw === "" || Number.isNaN(Number(raw)) || Number(raw) <= 0) {
        setMessage(`${cur} needs an amount above zero in minor units. The API refuses a plan with a missing price.`);
        return;
      }
      prices[cur] = { currency: cur, minor: Math.round(Number(raw)) };
    }
    setBusy(true);
    const id = code.trim().toLowerCase();
    const result = await adminApi<unknown>("/admin/plans", token, {
      method: "PUT",
      body: {
        id,
        name: name.trim(),
        description: description.trim(),
        interval,
        trial_days: trial,
        prices,
        features: features.split(",").map((f) => f.trim()).filter(Boolean),
      },
    });
    setBusy(false);
    setMessage(result.ok ? `Plan ${id} saved.` : result.message);
    if (result.ok) plans.reload();
  };

  const archive = async (id: string) => {
    const result = await adminApi<unknown>(`/admin/plans/${encodeURIComponent(id)}`, token, { method: "DELETE" });
    setMessage(result.ok ? `Plan ${id} archived. Existing subscribers keep it; nobody new can buy it.` : result.message);
    if (result.ok) plans.reload();
  };

  const rows = Array.isArray(plans.data?.plans) ? plans.data!.plans! : [];

  return (
    <>
      {message && <div className="adm-note">{message}</div>}

      <section className="adm-card">
        <h3>Create or update a plan</h3>
        <p className="small">
          Prices are written in minor units (kobo, cents) exactly as the API stores them: ₦1,500 is 150000. Every
          currency needs a value. Store prices (App Store, Google Play) are set in each store&apos;s console; these
          amounts drive the web checkout and what the apps display.
        </p>
        <form onSubmit={submit} style={{ display: "grid", gap: 12, maxWidth: 720 }}>
          <div className="adm-row-actions">
            <input className="adm-input" placeholder="Code: monthly, annual…" aria-label="Plan code" value={code} onChange={(e) => setCode(e.target.value)} />
            <input className="adm-input" placeholder="Display name" aria-label="Plan name" value={name} onChange={(e) => setName(e.target.value)} />
            <select className="adm-input" aria-label="Interval" value={interval} onChange={(e) => setInterval(e.target.value)}>
              <option value="month">Monthly</option>
              <option value="year">Yearly</option>
              <option value="week">Weekly</option>
              <option value="lifetime">Lifetime</option>
            </select>
            <label style={{ display: "grid", gap: 4, fontSize: 11, color: "var(--n500)" }}>
              Trial days
              <input className="adm-input" type="number" min={0} max={90} aria-label="Trial days" value={trial} onChange={(e) => setTrial(Number(e.target.value))} />
            </label>
          </div>
          <input className="adm-input" placeholder="Short description (optional)" aria-label="Description" value={description} onChange={(e) => setDescription(e.target.value)} />
          <input className="adm-input" placeholder="Features, comma separated" aria-label="Features" value={features} onChange={(e) => setFeatures(e.target.value)} />
          <div className="adm-row-actions">
            {currencies.map((cur) => (
              <label key={cur} style={{ display: "grid", gap: 4, fontSize: 11, color: "var(--n500)" }}>
                {cur} (minor units)
                <input
                  className="adm-input"
                  type="number"
                  min={1}
                  placeholder={cur === "NGN" ? "150000" : "499"}
                  aria-label={`${cur} amount in minor units`}
                  value={amounts[cur] || ""}
                  onChange={(e) => setAmounts({ ...amounts, [cur]: e.target.value })}
                />
              </label>
            ))}
          </div>
          <div className="adm-row-actions">
            <button className="btn btn-primary btn-sm" type="submit" disabled={busy}>
              Save plan
            </button>
            <button
              className="btn btn-ghost btn-sm"
              type="button"
              onClick={() => {
                setCode(""); setName(""); setDescription(""); setAmounts({}); setMessage("");
              }}
            >
              Clear
            </button>
          </div>
        </form>
      </section>

      <section className="adm-card">
        <div className="adm-card-head">
          <h3>Plans on sale</h3>
          <button className="btn btn-ghost btn-sm" onClick={() => plans.reload()}>
            Refresh
          </button>
        </div>
        {plans.error && <p className="small">{plans.error}</p>}
        {plans.loading && <p className="small">Loading plans…</p>}
        <div className="adm-table-wrap">
          <table className="adm-table">
            <thead>
              <tr>
                <th>Code</th>
                <th>Name</th>
                <th>Interval</th>
                <th>Trial</th>
                <th>Prices</th>
                <th />
              </tr>
            </thead>
            <tbody>
              {rows.map((p) => {
                const id = p.id || p.code || "";
                return (
                  <tr key={id}>
                    <td>
                      <b>{id}</b>
                    </td>
                    <td>{p.name}</td>
                    <td>{p.interval}</td>
                    <td>{p.trial_days ?? "—"} days</td>
                    <td>
                      {Object.entries(p.prices || {})
                        .map(([cur, a]) => a.display || `${cur} ${a.minor ?? "—"}`)
                        .join(" · ")}
                    </td>
                    <td>
                      <div className="adm-row-actions">
                        <button className="btn btn-ghost btn-sm" onClick={() => edit(p)}>Edit</button>
                        <button className="btn btn-ghost btn-sm" onClick={() => archive(id)}>Archive</button>
                      </div>
                    </td>
                  </tr>
                );
              })}
            </tbody>
          </table>
        </div>
        {rows.length === 0 && !plans.loading && !plans.error && <p className="small">No plan is configured yet.</p>}
        <p className="small">
          Until a plan is saved here, the API serves its built-in defaults; those cannot be archived, only replaced by
          saving a plan with the same code.
        </p>
      </section>
    </>
  );
}

/* ---------------------------------------------------------------- queue */

type AdminQueueView = { stats?: Record<string, number>; types?: string[]; durable?: boolean };

/** What the background queue is holding: counts by status, the dead-letter
 *  release button for jobs that gave up, and the job types this process runs.
 *  A queue with no window into it is a queue nobody operates. */
export function AdminQueue() {
  const { token } = useAuth();
  const queue = useAdminResource<AdminQueueView>("/admin/queue");
  const [message, setMessage] = useState("");
  const [busy, setBusy] = useState(false);

  const stats = queue.data?.stats || {};
  const dead = stats.dead_letter || 0;

  const requeue = async () => {
    setBusy(true);
    const result = await adminApi<{ requeued?: number }>("/admin/queue/requeue", token, { method: "POST" });
    setBusy(false);
    setMessage(result.ok ? `Requeued ${result.data?.requeued ?? 0} job(s).` : result.message);
    if (result.ok) queue.reload();
  };

  return (
    <>
      {message && <div className="adm-note">{message}</div>}
      {queue.error && <div className="adm-note error">{queue.error}</div>}
      {queue.loading && <div className="adm-note">Loading queue statistics…</div>}

      <div className="adm-stats">
        {Object.entries(stats).map(([status, count]) => (
          <div className="adm-stat" key={status}>
            <span>{status.replace(/_/g, " ")}</span>
            <b>{count}</b>
          </div>
        ))}
        {Object.keys(stats).length === 0 && !queue.loading && !queue.error && (
          <div className="adm-stat">
            <span>empty</span>
            <b>0</b>
          </div>
        )}
      </div>

      <section className="adm-card">
        <h3>Dead letter</h3>
        <p className="small">
          {dead === 0
            ? "No job has dead-lettered. Parked jobs stay parked until a human releases them."
            : `${dead} job${dead === 1 ? "" : "s"} gave up and are parked. Releasing them puts the work back into the queue once the cause is fixed.`}
        </p>
        <button className="btn btn-primary btn-sm" disabled={dead === 0 || busy} onClick={requeue}>
          Requeue dead-lettered jobs
        </button>
      </section>

      <section className="adm-card">
        <h3>Job types</h3>
        <div className="adm-chips">
          {(queue.data?.types || []).map((t) => (
            <span className="adm-chip" key={t}>
              {t}
            </span>
          ))}
          {!queue.loading && (queue.data?.types || []).length === 0 && <span className="adm-chip">none reported</span>}
        </div>
        <p className="small" style={{ marginTop: 12 }}>
          Transport: {queue.data?.durable ? "durable queue — jobs survive a restart" : "in-memory queue — jobs live in this process only"}.
        </p>
      </section>
    </>
  );
}
