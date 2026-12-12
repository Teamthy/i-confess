"use client";

/* DevOps console: service status, feature flags, rate limits, the role-aware
 * overview and the placeholder for engines still being built.
 *
 * Every number comes from GET /admin/ops/overview (one read of this API
 * instance). Nothing is invented on the client: a value the server did not
 * send is shown as a dash. */

import React, { useState } from "react";
import Link from "next/link";
import { Icon } from "./ui";
import { adminApi, useAdminResource } from "./admin";
import { useAdminMe } from "./admin-shell";
import { useAuth } from "@/lib/auth-context";
import { ADMIN_NAV, ALL_SECTIONS, ROLE_LABELS, canOpen } from "@/lib/admin-nav";

/* ----------------------------------------------------------------- types */

type Dep = { name: string; status: "ok" | "degraded" | "down" | "off"; detail: string; latency_ms?: number; critical: boolean };
type ErrorEntry = { at: string; method: string; path: string; status: number; request_id?: string; duration_ms: number };
type FailedJob = { id: string; type: string; status: string; attempts: number; max_attempts: number; last_error: string; updated_at: string };
type Flag = { key: string; enabled: boolean; rollout_percent: number; platforms: string; min_version: string; updated_at: string; live: boolean; pending_restart: boolean };
type RateRule = { name: string; scope: string; burst: number; window: string };

type Overview = {
  status: "ok" | "degraded" | "down";
  build: { version: string; commit: string; built_at: string; go_version: string; modified: boolean };
  process: { host: string; started_at: string; uptime_seconds: number; goroutines: number; heap_mb: number; cpus: number };
  environment: { name: string; production: boolean; admin_mfa_required: boolean; trusted_proxy_hops: number; cors_origins: number };
  dependencies: Dep[];
  queue: {
    configured: boolean;
    durable: boolean;
    types: string[];
    stats?: { queued: number; running: number; completed: number; failed: number; dead_letter: number; total: number };
    recent_failures: FailedJob[];
    error?: string;
  };
  errors: { since_start: number; recent: ErrorEntry[] };
  latency?: { count: number; errors_5xx: number; mean_ms: number; p50_ms: number; p95_ms: number; p99_ms: number };
  cache?: { hits: number; misses: number; hit_rate: number; invalidations: number };
  rate_limits: { backend: string; degraded: boolean; rules: RateRule[] };
  counters: Record<string, number>;
  flags: Flag[];
};

/* --------------------------------------------------------------- helpers */

const n = (v: unknown) => (typeof v === "number" ? v.toLocaleString() : "—");
const ms = (v: unknown) => (typeof v === "number" ? `${v < 10 ? v.toFixed(1) : Math.round(v)} ms` : "—");

function uptime(s: number) {
  if (!s && s !== 0) return "—";
  const d = Math.floor(s / 86400);
  const h = Math.floor((s % 86400) / 3600);
  const m = Math.floor((s % 3600) / 60);
  return d ? `${d}d ${h}h` : h ? `${h}h ${m}m` : `${m}m`;
}

function when(iso: string) {
  if (!iso) return "—";
  const t = new Date(iso);
  return isNaN(t.getTime()) ? iso : t.toLocaleString();
}

const STATUS_WORD: Record<string, string> = { ok: "Healthy", degraded: "Degraded", down: "Down", off: "Off" };

function Dot({ s }: { s: string }) {
  return <span className={`ops-dot ${s}`} aria-hidden="true" />;
}

function Head({ title, sub, right }: { title: string; sub?: string; right?: React.ReactNode }) {
  return (
    <div className="adm-head">
      <div>
        <h1 className="adm-title">{title}</h1>
        {sub && <p className="adm-lede">{sub}</p>}
      </div>
      {right}
    </div>
  );
}

/* ------------------------------------------------------- service status */

export function OpsOverview() {
  const ov = useAdminResource<Overview>("/admin/ops/overview");
  const { token } = useAuth();
  const [note, setNote] = useState("");
  const d = ov.data;

  const requeue = async () => {
    const r = await adminApi<{ requeued: number }>("/admin/queue/requeue", token, { method: "POST" });
    setNote(r.ok ? `Released ${r.data.requeued} parked job${r.data.requeued === 1 ? "" : "s"} back into the queue.` : r.message);
    ov.reload();
  };

  return (
    <>
      <Head
        title="Service status"
        sub="One read of the API instance answering you: what is running, what it depends on, and what has gone wrong since it started."
        right={
          <button className="btn btn-ghost btn-sm" type="button" onClick={() => ov.reload()} disabled={ov.loading}>
            <Icon n="repeat" s={13} /> {ov.loading ? "Refreshing…" : "Refresh"}
          </button>
        }
      />
      {ov.error && <div className="adm-note error">{ov.error}</div>}
      {note && <div className="adm-note">{note}</div>}

      {d && (
        <>
          <div className={`ops-banner ${d.status}`}>
            <Dot s={d.status} />
            <div>
              <b>{d.status === "ok" ? "All systems healthy" : d.status === "degraded" ? "Running, with something degraded" : "A critical dependency is down"}</b>
              <span>
                {d.environment.name} · {d.build.version} · up {uptime(d.process.uptime_seconds)} on {d.process.host || "—"}
              </span>
            </div>
          </div>

          <div className="adm-stats">
            <Stat label="Requests" value={n(d.latency?.count)} />
            <Stat label="p95 latency" value={ms(d.latency?.p95_ms)} />
            <Stat label="Server errors" value={n(d.errors.since_start)} tone={d.errors.since_start ? "warn" : undefined} />
            <Stat label="Queued jobs" value={n(d.queue.stats?.queued)} />
            <Stat label="Parked jobs" value={n(d.queue.stats?.dead_letter)} tone={d.queue.stats?.dead_letter ? "warn" : undefined} />
            <Stat label="Cache hit rate" value={d.cache ? `${Math.round(d.cache.hit_rate)}%` : "—"} />
          </div>

          <div className="adm-grid">
            <section className="adm-card">
              <h3>Dependencies</h3>
              <ul className="ops-deps">
                {d.dependencies.map((dep) => (
                  <li key={dep.name}>
                    <Dot s={dep.status} />
                    <div>
                      <b>
                        {dep.name}
                        {dep.critical && <em className="ops-crit">critical</em>}
                      </b>
                      <span>{dep.detail}</span>
                    </div>
                    <span className="ops-dep-state">
                      {STATUS_WORD[dep.status]}
                      {typeof dep.latency_ms === "number" && dep.status === "ok" ? ` · ${dep.latency_ms} ms` : ""}
                    </span>
                  </li>
                ))}
              </ul>
            </section>

            <section className="adm-card">
              <h3>Deploy</h3>
              <dl className="ops-dl">
                <dt>Version</dt>
                <dd>{d.build.version}</dd>
                <dt>Commit</dt>
                <dd className="adm-kbd">
                  {d.build.commit ? d.build.commit.slice(0, 12) : "not stamped"}
                  {d.build.modified ? " (modified)" : ""}
                </dd>
                <dt>Built</dt>
                <dd>{d.build.built_at ? when(d.build.built_at) : "—"}</dd>
                <dt>Started</dt>
                <dd>{when(d.process.started_at)}</dd>
                <dt>Runtime</dt>
                <dd>
                  {d.build.go_version} · {d.process.cpus} CPU · {d.process.goroutines} goroutines · {d.process.heap_mb.toFixed(0)} MB heap
                </dd>
                <dt>Environment</dt>
                <dd>
                  {d.environment.name}
                  {d.environment.production ? " (production)" : ""}
                </dd>
                <dt>Admin 2FA</dt>
                <dd>{d.environment.admin_mfa_required ? "Required" : "Not required (dev/test)"}</dd>
                <dt>Proxy hops</dt>
                <dd>{d.environment.trusted_proxy_hops}</dd>
              </dl>
            </section>
          </div>

          <section className="adm-card">
            <div className="adm-card-head">
              <h3>Latency</h3>
              <span className="small">Since this instance started</span>
            </div>
            <div className="ops-lat">
              {(["p50_ms", "p95_ms", "p99_ms", "mean_ms"] as const).map((k) => (
                <div key={k}>
                  <span>{k === "mean_ms" ? "mean" : k.replace("_ms", "")}</span>
                  <b>{ms(d.latency?.[k])}</b>
                </div>
              ))}
            </div>
          </section>

          <section className="adm-card">
            <div className="adm-card-head">
              <h3>Recent server errors</h3>
              <span className="small">Last {d.errors.recent.length} of {n(d.errors.since_start)} on this instance</span>
            </div>
            {d.errors.recent.length === 0 ? (
              <p className="small">No 5xx responses since this instance started.</p>
            ) : (
              <div className="adm-table-wrap">
                <table className="adm-table">
                  <thead>
                    <tr>
                      <th>When</th>
                      <th>Request</th>
                      <th>Status</th>
                      <th>Time</th>
                      <th>Request id</th>
                    </tr>
                  </thead>
                  <tbody>
                    {d.errors.recent.map((e, i) => (
                      <tr key={i}>
                        <td>{when(e.at)}</td>
                        <td className="adm-kbd">
                          {e.method} {e.path}
                        </td>
                        <td>
                          <span className="adm-pill red">{e.status}</span>
                        </td>
                        <td>{e.duration_ms} ms</td>
                        <td className="adm-kbd">{e.request_id || "—"}</td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
            )}
          </section>

          <section className="adm-card">
            <div className="adm-card-head">
              <h3>Background jobs</h3>
              <Link className="textlink" href="/admin/queue">
                Open queue
              </Link>
            </div>
            {!d.queue.durable && <div className="adm-note">The queue is in memory on this instance. Queued work is lost on restart.</div>}
            <div className="ops-lat">
              {(["queued", "running", "failed", "dead_letter", "completed"] as const).map((k) => (
                <div key={k}>
                  <span>{k.replace("_", " ")}</span>
                  <b>{n(d.queue.stats?.[k])}</b>
                </div>
              ))}
            </div>
            {d.queue.recent_failures.length > 0 && (
              <div className="adm-table-wrap" style={{ marginTop: 14 }}>
                <table className="adm-table">
                  <thead>
                    <tr>
                      <th>Job</th>
                      <th>Status</th>
                      <th>Attempts</th>
                      <th>Last error</th>
                      <th>Updated</th>
                    </tr>
                  </thead>
                  <tbody>
                    {d.queue.recent_failures.map((j) => (
                      <tr key={j.id}>
                        <td>
                          <b>{j.type}</b>
                          <small className="adm-kbd">{j.id.slice(0, 8)}</small>
                        </td>
                        <td>
                          <span className={"adm-pill " + (j.status === "dead_letter" ? "red" : "")}>{j.status.replace("_", " ")}</span>
                        </td>
                        <td>
                          {j.attempts}/{j.max_attempts}
                        </td>
                        <td className="ops-err">{j.last_error || "—"}</td>
                        <td>{when(j.updated_at)}</td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
            )}
            {(d.queue.stats?.dead_letter || 0) > 0 && (
              <button className="btn btn-primary btn-sm" type="button" style={{ marginTop: 14 }} onClick={() => void requeue()}>
                Release parked jobs
              </button>
            )}
          </section>
        </>
      )}
    </>
  );
}

function Stat({ label, value, tone }: { label: string; value: string; tone?: "warn" }) {
  return (
    <div className={"adm-stat" + (tone ? ` ${tone}` : "")}>
      <span>{label}</span>
      <b>{value}</b>
    </div>
  );
}

/* --------------------------------------------------------- feature flags */

export function FlagsConsole() {
  const flags = useAdminResource<{ flags: Flag[]; note: string }>("/admin/ops/flags");
  const { me } = useAdminMe();
  const { token } = useAuth();
  const [msg, setMsg] = useState("");
  const [saving, setSaving] = useState("");
  const canWrite = !!me?.super_admin;

  const toggle = async (f: Flag) => {
    setSaving(f.key);
    const r = await adminApi<{ note: string }>(`/admin/ops/flags/${encodeURIComponent(f.key)}`, token, { method: "PUT", body: { enabled: !f.enabled } });
    setSaving("");
    setMsg(r.ok ? r.data.note : r.message);
    flags.reload();
  };

  const rows = flags.data?.flags || [];
  return (
    <>
      <Head title="Feature flags" sub={flags.data?.note || "Flags are read when an instance starts."} />
      {flags.error && <div className="adm-note error">{flags.error}</div>}
      {msg && <div className="adm-note">{msg}</div>}
      {!canWrite && me && <div className="adm-note">You can see flags. Only a super admin can change them.</div>}
      <div className="ops-flags">
        {rows.map((f) => (
          <div className="ops-flag" key={f.key}>
            <div className="ops-flag-main">
              <b className="adm-kbd">{f.key}</b>
              <span>
                Saved {f.enabled ? `on · ${f.rollout_percent}%` : "off"}
                {f.platforms ? ` · ${f.platforms}` : ""} · serving {f.live ? "on" : "off"}
              </span>
              {f.pending_restart && <em className="ops-pending">Changes on next restart</em>}
            </div>
            <button
              type="button"
              role="switch"
              aria-checked={f.enabled}
              aria-label={`${f.key} ${f.enabled ? "on" : "off"}`}
              className={"ops-switch" + (f.enabled ? " on" : "")}
              disabled={!canWrite || saving === f.key}
              onClick={() => void toggle(f)}
            >
              <span />
            </button>
          </div>
        ))}
        {!flags.loading && rows.length === 0 && !flags.error && <p className="small">No flags are defined.</p>}
      </div>
      <p className="small" style={{ marginTop: 14 }}>
        Partial rollouts (1–99%) and platform lists are stored but served as off until the rollout engine exists.
      </p>
    </>
  );
}

/* ------------------------------------------------------------ rate limits */

export function RateLimitsConsole() {
  const ov = useAdminResource<Overview>("/admin/ops/overview");
  const rl = ov.data?.rate_limits;
  const c = ov.data?.counters || {};
  return (
    <>
      <Head title="Rate limits" sub="The limits this API enforces and where their counters live. Changing one is a code change, reviewed like any other." />
      {ov.error && <div className="adm-note error">{ov.error}</div>}
      {rl && (
        <>
          <div className={`ops-banner ${rl.degraded ? "degraded" : rl.backend === "redis" ? "ok" : "degraded"}`}>
            <Dot s={rl.degraded ? "degraded" : rl.backend === "redis" ? "ok" : "degraded"} />
            <div>
              <b>{rl.backend === "redis" ? (rl.degraded ? "Redis unreachable: limits fell back to each instance" : "Shared across instances (Redis)") : "Per instance (memory)"}</b>
              <span>{rl.backend === "redis" ? "Every replica counts against the same limit." : "Each replica allows the full limit on its own. Set REDIS_ADDR in production."}</span>
            </div>
          </div>
          <div className="adm-stats">
            <Stat label="Requests limited" value={n(c.rate_limited_total)} />
            <Stat label="Failed sign-ins" value={n(c.login_failure_total)} />
            <Stat label="2FA failures" value={n(c.mfa_failure_total)} />
          </div>
          <section className="adm-card">
            <div className="adm-table-wrap">
              <table className="adm-table">
                <thead>
                  <tr>
                    <th>Limit</th>
                    <th>Counted</th>
                    <th>Allowed</th>
                    <th>Window</th>
                  </tr>
                </thead>
                <tbody>
                  {rl.rules.map((r) => (
                    <tr key={r.name + r.scope}>
                      <td>
                        <b>{r.name}</b>
                      </td>
                      <td>{r.scope}</td>
                      <td>{r.burst}</td>
                      <td>{r.window}</td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          </section>
        </>
      )}
    </>
  );
}

/* --------------------------------------------------------------- overview */

/** Super admins get the platform overview; everyone else gets the sections
 * their role opens, so nobody lands on a page of refused requests. */
export function AdminHome({ superView }: { superView: React.ReactNode }) {
  const { me } = useAdminMe();
  if (me?.super_admin) return <>{superView}</>;
  const role = me?.role || (me?.custom_role ? "custom" : undefined);
  const customPerms = me?.custom_permissions || [];
  return (
    <>
      <Head title={`Welcome${me?.email ? ", " + me.email.split("@")[0] : ""}`} sub={role ? `You are signed in as ${ROLE_LABELS[role] || role}. These are the sections your role opens.` : undefined} />
      {ADMIN_NAV.map((g) => {
        const items = g.sections.filter((s) => s.href !== "/admin" && canOpen(s, role, customPerms));
        if (!items.length) return null;
        return (
          <section key={g.label} className="adm-home-group">
            <h3>{g.label}</h3>
            <div className="adm-tiles">
              {items.map((s) => (
                <Link key={s.href} href={s.href} className="adm-tile">
                  <span className="adm-tile-ic">
                    <Icon n={s.icon} s={18} />
                  </span>
                  <b>{s.label}</b>
                  <span>{s.blurb}</span>
                  {s.slot && <em className="adm-nav-soon">Soon</em>}
                </Link>
              ))}
            </div>
          </section>
        );
      })}
    </>
  );
}

/* ------------------------------------------------------------- slot pages */

/** The page for an engine that is still being built. Its path, nav entry and
 * roles are final; the engine's own work replaces this component. */
export function AdminSlot({ href }: { href: string }) {
  const s = ALL_SECTIONS.find((x) => x.href === href);
  if (!s) return null;
  return (
    <>
      <Head title={s.label} sub={s.blurb} />
      <div className="adm-slot">
        <span className="adm-access-ic">
          <Icon n={s.icon} s={30} />
        </span>
        <h2>{s.slot?.engine || s.label} is being built</h2>
        <p>This page is reserved for it. When it ships, it will show:</p>
        <ul>
          {(s.slot?.plan || []).map((line) => (
            <li key={line}>
              <Icon n="check" s={14} /> {line}
            </li>
          ))}
        </ul>
      </div>
    </>
  );
}
