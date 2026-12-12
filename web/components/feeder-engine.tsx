"use client";

/* ============================================================================
   Minister Voice Feeder Engine: the admin console section that shows, live,
   what the voice pipeline is doing for each minister.

   - Digestion: each uploaded recording through extraction, segmentation,
     transcription, the speaker check, sync and human review.
   - Scripts: each confession script through preparation, the locked voice
     profile check, synthesis, verification and its confidence score.
   - Voice profile: the exact model, engine revision, reference and delivery
     settings every script of this minister is rendered with. When the
     voice drifts (a new promotion, a new reference), new renders are held
     until someone re-locks on purpose.

   Retries happen in place: a run keeps one row and one log, and its attempt
   counter goes up. Every decision is made on the server; this page shows the
   result and the reason.
   ========================================================================= */

import React, { useCallback, useEffect, useMemo, useRef, useState } from "react";
import Link from "next/link";
import { adminApi, useAdminResource } from "./admin";
import { useAuth } from "@/lib/auth-context";

/* ---------------------------------------------------------------- types */

type RunStatus = "queued" | "running" | "retrying" | "needs_review" | "held" | "succeeded" | "failed";
type Kind = "intake" | "script";

type StageInfo = { stage: string; label: string; detail: string; weight: number };

type Signal = { name: string; label: string; score: number | null; weight: number; gate?: boolean; note?: string };
type Confidence = { score: number; level: "high" | "medium" | "low"; coverage: number; vetoed?: boolean; signals: Signal[] };

type Run = {
  id: string;
  voiceId: string;
  kind: Kind;
  subjectId?: string;
  label: string;
  scriptText?: string;
  profileVersion?: number;
  stage: string;
  status: RunStatus;
  progress: number;
  attempt: number;
  maxAttempts: number;
  cycle: number;
  confidence: number | null;
  confidenceDetail?: Confidence;
  generationId?: string;
  error?: string;
  createdBy?: string;
  createdAt: string;
  updatedAt: string;
  finishedAt?: string;
};

type FeedEvent = {
  id: number;
  stage: string;
  level: "info" | "progress" | "warn" | "error";
  message: string;
  progress?: number;
  attempt: number;
  createdAt: string;
};

type Profile = {
  id: string;
  version: number;
  modelId: string;
  modelVersion: string;
  engine: string;
  engineVersion: string;
  referenceId?: string;
  style: string;
  language: string;
  locale?: string;
  speed: number;
  pitch: number;
  wordsPerMinute?: number;
  hash: string;
  status: string;
  note?: string;
  lockedBy?: string;
  createdAt: string;
};

type Summary = {
  intakeByStatus: Record<string, number>;
  scriptByStatus: Record<string, number>;
  avgScriptConfidence: number | null;
  approvedSpeechMs: number;
  segmentsAwaitingReview: number;
  lastActivity?: string;
};

type MinisterRow = {
  id: string;
  name: string;
  displayName: string;
  language: string;
  rightsStatus: string;
  profile: Profile | null;
  drift?: string;
  summary: Summary;
};

type Overview = {
  voices: MinisterRow[];
  stages: { intake: StageInfo[]; script: StageInfo[] };
  thresholds: { high: number; medium: number };
  workerConfigured: boolean;
  engineConfigured: boolean;
};

type ReviewStats = { total: number; autoRejected: number; pending: number; approved: number; rejected: number; approvedMs: number };

type CoverageCell = { confessionId: string; label: string; voiceId: string; runId: string; status: RunStatus; confidence: number | null; profileVersion?: number };

const STYLES = ["prayer", "reflection", "neutral", "teaching", "preaching", "scripture", "encouragement"];
const TABS = ["Scripts", "Digestion", "Voice profile", "Coverage"] as const;
type Tab = (typeof TABS)[number];

const ACTIVE: RunStatus[] = ["queued", "running", "retrying"];
const isActive = (s: RunStatus) => ACTIVE.includes(s);

/* ---------------------------------------------------------------- helpers */

const STATUS_TEXT: Record<RunStatus, string> = {
  queued: "Queued",
  running: "Running",
  retrying: "Retrying",
  needs_review: "Needs review",
  held: "Held",
  succeeded: "Done",
  failed: "Failed",
};

function StatusPill({ s }: { s: RunStatus }) {
  const tone = s === "succeeded" ? "green" : s === "failed" || s === "held" ? "red" : s === "needs_review" ? "amber" : "blue";
  return <span className={`adm-pill ${tone} fdr-pill-${s}`}>{STATUS_TEXT[s] || s}</span>;
}

function ConfidenceBadge({ value, detail }: { value: number | null; detail?: Confidence }) {
  if (value == null) return <span className="fdr-conf none">—</span>;
  const level = detail?.level || (value >= 0.8 ? "high" : value >= 0.6 ? "medium" : "low");
  return (
    <span className={`fdr-conf ${level}`} title={detail ? `${Math.round(detail.coverage * 100)}% of signals measured` : undefined}>
      {Math.round(value * 100)}%
    </span>
  );
}

function ProgressBar({ value, status }: { value: number; status: RunStatus }) {
  const v = Math.max(0, Math.min(100, value));
  return (
    <div className={`fdr-bar ${status}`} role="progressbar" aria-valuemin={0} aria-valuemax={100} aria-valuenow={Math.round(v)}>
      <span style={{ width: `${v}%` }} />
    </div>
  );
}

function stageLabel(stages: StageInfo[] | undefined, stage: string) {
  return stages?.find((s) => s.stage === stage)?.label || stage.replace(/_/g, " ");
}

const ago = (iso?: string) => {
  if (!iso) return "";
  const t = new Date(iso.replace(" ", "T")).getTime();
  if (Number.isNaN(t)) return iso;
  const s = Math.max(0, Math.round((Date.now() - t) / 1000));
  if (s < 60) return `${s}s ago`;
  if (s < 3600) return `${Math.floor(s / 60)}m ago`;
  if (s < 86400) return `${Math.floor(s / 3600)}h ago`;
  return `${Math.floor(s / 86400)}d ago`;
};

const clock = (iso: string) => {
  const d = new Date(iso.replace(" ", "T"));
  return Number.isNaN(d.getTime()) ? iso : d.toLocaleTimeString([], { hour: "2-digit", minute: "2-digit", second: "2-digit" });
};

const fmtMs = (ms: number) => {
  const s = Math.round(ms / 1000);
  if (s < 60) return `${s}s`;
  if (s < 3600) return `${Math.floor(s / 60)}m ${s % 60}s`;
  return `${Math.floor(s / 3600)}h ${Math.floor((s % 3600) / 60)}m`;
};

const sum = (m: Record<string, number> | undefined, keys: string[]) => keys.reduce((n, k) => n + (m?.[k] || 0), 0);

/** Polls fn every `ms` while `enabled`, pausing in hidden tabs. */
function usePoll(fn: () => void, ms: number, enabled = true) {
  const ref = useRef(fn);
  ref.current = fn;
  useEffect(() => {
    if (!enabled) return;
    const id = window.setInterval(() => {
      if (document.visibilityState === "visible") ref.current();
    }, ms);
    return () => window.clearInterval(id);
  }, [ms, enabled]);
}

/* ---------------------------------------------------------------- root */

export function FeederEngine() {
  const ov = useAdminResource<Overview>("/admin/feeder/overview");
  const [selected, setSelected] = useState("");
  const [tab, setTab] = useState<Tab>("Scripts");
  const voices = useMemo(() => ov.data?.voices || [], [ov.data]);
  const current = voices.find((v) => v.id === selected) || null;

  useEffect(() => {
    if (!selected && voices.length > 0) setSelected(voices[0].id);
  }, [voices, selected]);

  const anyActive = voices.some(
    (v) => sum(v.summary.intakeByStatus, ACTIVE) + sum(v.summary.scriptByStatus, ACTIVE) > 0
  );
  usePoll(() => ov.reload(), anyActive ? 4000 : 15000);

  const totals = useMemo(() => {
    let digesting = 0, review = 0, rendering = 0, held = 0;
    const confs: number[] = [];
    for (const v of voices) {
      digesting += sum(v.summary.intakeByStatus, ACTIVE);
      review += v.summary.segmentsAwaitingReview;
      rendering += sum(v.summary.scriptByStatus, ACTIVE);
      held += sum(v.summary.scriptByStatus, ["held", "failed"]) + sum(v.summary.intakeByStatus, ["held", "failed"]);
      if (v.summary.avgScriptConfidence != null) confs.push(v.summary.avgScriptConfidence);
    }
    const avg = confs.length ? confs.reduce((a, b) => a + b, 0) / confs.length : null;
    return { digesting, review, rendering, held, avg };
  }, [voices]);

  return (
    <div className="fdr">
      {ov.error && <div className="adm-note error">{ov.error}</div>}
      {ov.data && (!ov.data.workerConfigured || !ov.data.engineConfigured) && (
        <div className="adm-note">
          {!ov.data.workerConfigured && "No intake worker is configured on this server, so recordings cannot be digested. "}
          {!ov.data.engineConfigured && "No voice engine is configured on this server, so scripts cannot be rendered."}
        </div>
      )}

      <div className="adm-stats">
        <div className="adm-stat"><span>Ministers</span><b>{voices.length}</b></div>
        <div className="adm-stat"><span>Digesting now</span><b>{totals.digesting}</b></div>
        <div className="adm-stat"><span>Segments to review</span><b>{totals.review}</b></div>
        <div className="adm-stat"><span>Scripts rendering</span><b>{totals.rendering}</b></div>
        <div className="adm-stat"><span>Held or failed</span><b>{totals.held}</b></div>
        <div className="adm-stat"><span>Avg script confidence</span><b>{totals.avg == null ? "—" : `${Math.round(totals.avg * 100)}%`}</b></div>
      </div>

      <section className="adm-card">
        <div className="adm-card-head">
          <h3>Ministers</h3>
          <div className="adm-row-actions">
            <Link className="btn btn-ghost btn-sm" href="/admin/voices">Rights, uploads and review</Link>
            <button className="btn btn-ghost btn-sm" onClick={() => ov.reload()}>Refresh</button>
          </div>
        </div>
        {ov.loading && !ov.data && <p className="small">Loading the feeder…</p>}
        {!ov.loading && voices.length === 0 && !ov.error && (
          <p className="small">No minister voices yet. Register one in Minister Voices; the feeder picks it up here.</p>
        )}
        <div className="fdr-ministers">
          {voices.map((v) => (
            <button key={v.id} className={`fdr-minister ${v.id === selected ? "on" : ""}`} onClick={() => setSelected(v.id)}>
              <span className="fdr-minister-name">{v.displayName || v.name}</span>
              <span className="fdr-minister-meta">
                {v.profile ? `Profile v${v.profile.version}` : "No profile"} · {v.rightsStatus}
              </span>
              <span className="fdr-minister-meta">
                {sum(v.summary.scriptByStatus, ["succeeded", "needs_review"])} scripts ·{" "}
                {fmtMs(v.summary.approvedSpeechMs)} approved speech
              </span>
              {v.drift && <span className="fdr-drift-dot" title={v.drift}>Voice drift</span>}
            </button>
          ))}
        </div>
      </section>

      {current && ov.data && (
        <>
          {current.drift && (
            <div className="adm-note error fdr-drift">
              <b>Voice drift.</b> {current.drift}. New scripts for {current.displayName || current.name} are held until the profile
              is re-locked, so no listener hears two different voices for one minister.{" "}
              <button className="btn btn-ghost btn-sm" onClick={() => setTab("Voice profile")}>Review profile</button>
            </div>
          )}
          <div className="adm-toolbar" role="tablist" aria-label="Feeder views">
            {TABS.map((t) => (
              <button key={t} role="tab" aria-selected={tab === t} className={`adm-chip ${tab === t ? "on" : ""}`} onClick={() => setTab(t)}>
                {t}
              </button>
            ))}
          </div>
          {tab === "Scripts" && <RunsPanel voice={current} kind="script" stages={ov.data.stages.script} onChange={() => ov.reload()} />}
          {tab === "Digestion" && <RunsPanel voice={current} kind="intake" stages={ov.data.stages.intake} onChange={() => ov.reload()} />}
          {tab === "Voice profile" && <ProfilePanel voice={current} onChange={() => ov.reload()} />}
          {tab === "Coverage" && <CoveragePanel voices={voices} />}
        </>
      )}
    </div>
  );
}

/* ---------------------------------------------------------------- runs */

function RunsPanel({ voice, kind, stages, onChange }: { voice: MinisterRow; kind: Kind; stages: StageInfo[]; onChange: () => void }) {
  const [filter, setFilter] = useState<string>("");
  const path = `/admin/voices/${voice.id}/feeder/runs?kind=${kind}&limit=200${filter ? `&status=${filter}` : ""}`;
  const runs = useAdminResource<{ runs: Run[] }>(path);
  const [open, setOpen] = useState<string>("");
  const list = runs.data?.runs || [];
  const active = list.some((r) => isActive(r.status));
  usePoll(() => runs.reload(), active ? 2500 : 12000);

  return (
    <>
      {kind === "script" && <QueueScripts voice={voice} onQueued={() => { runs.reload(); onChange(); }} />}
      {kind === "intake" && (
        <div className="adm-note">
          Recordings are uploaded in <Link href="/admin/voices">Minister Voices → Recordings</Link> with the rights document and
          source attestation. Each upload appears here and is followed through digestion and review.
        </div>
      )}
      <section className="adm-card">
        <div className="adm-card-head">
          <h3>{kind === "script" ? "Confession scripts" : "Recording digestion"}</h3>
          <div className="adm-row-actions">
            <select className="adm-input" value={filter} onChange={(e) => setFilter(e.target.value)} aria-label="Filter by status">
              <option value="">All statuses</option>
              {(Object.keys(STATUS_TEXT) as RunStatus[]).map((s) => (
                <option key={s} value={s}>{STATUS_TEXT[s]}</option>
              ))}
            </select>
            {active && <span className="fdr-live">Live</span>}
          </div>
        </div>
        <StageLegend stages={stages} />
        {runs.error && <div className="adm-note error">{runs.error}</div>}
        {runs.loading && !runs.data && <p className="small">Loading runs…</p>}
        {!runs.loading && list.length === 0 && (
          <p className="small">{kind === "script" ? "No scripts queued for this minister yet." : "No recordings uploaded for this minister yet."}</p>
        )}
        {list.length > 0 && (
          <div className="adm-table-wrap">
            <table className="adm-table fdr-runs">
              <thead>
                <tr>
                  <th>{kind === "script" ? "Script" : "Recording"}</th>
                  <th>Stage</th>
                  <th>Status</th>
                  <th>Attempt</th>
                  <th>Confidence</th>
                  <th>Updated</th>
                </tr>
              </thead>
              <tbody>
                {list.map((r) => (
                  <React.Fragment key={r.id}>
                    <tr className={`fdr-run-row ${open === r.id ? "open" : ""}`} onClick={() => setOpen(open === r.id ? "" : r.id)}>
                      <td>
                        <b>{r.label}</b>
                        <small>
                          {r.subjectId ? `${r.subjectId} · ` : ""}
                          {r.profileVersion ? `profile v${r.profileVersion}` : ""}
                          {r.cycle > 1 ? ` · retry cycle ${r.cycle}` : ""}
                        </small>
                      </td>
                      <td className="fdr-stage-cell">
                        <span>{stageLabel(stages, r.stage)}</span>
                        <ProgressBar value={r.progress} status={r.status} />
                        <small>{Math.round(r.progress)}%</small>
                      </td>
                      <td><StatusPill s={r.status} /></td>
                      <td>{r.attempt > 0 ? `${r.attempt}${r.maxAttempts ? ` of ${r.maxAttempts}` : ""}` : "—"}</td>
                      <td><ConfidenceBadge value={r.confidence} detail={r.confidenceDetail} /></td>
                      <td><small>{ago(r.updatedAt)}</small></td>
                    </tr>
                    {open === r.id && (
                      <tr className="fdr-run-detail-row">
                        <td colSpan={6}>
                          <RunDetail id={r.id} onChange={() => { runs.reload(); onChange(); }} />
                        </td>
                      </tr>
                    )}
                  </React.Fragment>
                ))}
              </tbody>
            </table>
          </div>
        )}
      </section>
    </>
  );
}

function StageLegend({ stages }: { stages: StageInfo[] }) {
  return (
    <ol className="fdr-legend" aria-label="Stages">
      {stages.map((s, i) => (
        <li key={s.stage} title={s.detail}>
          <i>{i + 1}</i>
          {s.label}
        </li>
      ))}
    </ol>
  );
}

/* ---------------------------------------------------------------- run detail */

function RunDetail({ id, onChange }: { id: string; onChange: () => void }) {
  const { token } = useAuth();
  const [run, setRun] = useState<Run | null>(null);
  const [stages, setStages] = useState<StageInfo[]>([]);
  const [events, setEvents] = useState<FeedEvent[]>([]);
  const [review, setReview] = useState<ReviewStats | null>(null);
  const [error, setError] = useState("");
  const [msg, setMsg] = useState("");
  const lastId = useRef(0);
  const logRef = useRef<HTMLOListElement>(null);

  const load = useCallback(async () => {
    const r = await adminApi<{ run: Run; events: FeedEvent[]; stages: StageInfo[]; review?: ReviewStats }>(
      `/admin/feeder/runs/${id}?after=${lastId.current}`,
      token
    );
    if (!r.ok) {
      setError(r.message);
      return;
    }
    setError("");
    setRun(r.data.run);
    setStages(r.data.stages || []);
    setReview(r.data.review || null);
    if (r.data.events.length > 0) {
      lastId.current = Math.max(lastId.current, r.data.events[r.data.events.length - 1].id);
      // Overlapping polls can return the same lines; keep each id once.
      setEvents((prev) => {
        const seen = new Set(prev.map((e) => e.id));
        return [...prev, ...r.data.events.filter((e) => !seen.has(e.id))];
      });
    }
  }, [id, token]);

  useEffect(() => {
    lastId.current = 0;
    setEvents([]);
    void load();
  }, [load]);

  usePoll(() => void load(), 2000, !!run && isActive(run.status));
  usePoll(() => void load(), 10000, !!run && run.status === "needs_review");

  useEffect(() => {
    const el = logRef.current;
    if (el) el.scrollTop = el.scrollHeight;
  }, [events.length]);

  const retry = async () => {
    const r = await adminApi<{ run: Run }>(`/admin/feeder/runs/${id}/retry`, token, { method: "POST" });
    setMsg(r.ok ? "Retrying in place. The log continues below." : r.message);
    if (r.ok) {
      void load();
      onChange();
    }
  };

  if (error) return <div className="adm-note error">{error}</div>;
  if (!run) return <p className="small">Loading run…</p>;

  const currentIdx = stages.findIndex((s) => s.stage === run.stage);
  return (
    <div className="fdr-detail">
      {msg && <div className="adm-note">{msg}</div>}
      <ol className="fdr-rail" aria-label="Run stages">
        {stages.map((s, i) => {
          const done = run.status === "succeeded" || i < currentIdx;
          const here = i === currentIdx && run.status !== "succeeded";
          const cls = done ? "done" : here ? `here ${run.status}` : "todo";
          return (
            <li key={s.stage} className={cls} title={s.detail}>
              <i aria-hidden>{done ? "✓" : i + 1}</i>
              <span>{s.label}</span>
              {here && <small>{STATUS_TEXT[run.status]}</small>}
            </li>
          );
        })}
      </ol>

      <div className="fdr-detail-grid">
        <div>
          <div className="fdr-detail-head">
            <ProgressBar value={run.progress} status={run.status} />
            <b>{Math.round(run.progress)}%</b>
          </div>
          <ul className="adm-list">
            <li>Status <b><StatusPill s={run.status} /></b></li>
            <li>Attempt <b>{run.attempt > 0 ? `${run.attempt}${run.maxAttempts ? ` of ${run.maxAttempts}` : ""}` : "—"}</b></li>
            <li>Retry cycle <b>{run.cycle}</b></li>
            {run.profileVersion ? <li>Voice profile <b>v{run.profileVersion}</b></li> : null}
            {run.generationId && <li>Render <b className="fdr-mono">{run.generationId.slice(0, 18)}…</b></li>}
            {review && (
              <li>
                Review{" "}
                <b>
                  {review.approved + review.rejected} of {review.total - review.autoRejected} decided · {fmtMs(review.approvedMs)} approved
                </b>
              </li>
            )}
            <li>Queued by <b>{run.createdBy || "—"}</b></li>
          </ul>
          {run.error && <div className="adm-note error">{run.error}</div>}
          {!isActive(run.status) && (
            <div className="adm-row-actions">
              {!(run.kind === "intake" && run.status === "needs_review") && (
                <button className="btn btn-primary btn-sm" onClick={retry}>
                  Retry in place
                </button>
              )}
              {run.kind === "intake" && run.status === "needs_review" && (
                <Link className="btn btn-ghost btn-sm" href="/admin/voices">Review segments</Link>
              )}
            </div>
          )}
          {run.scriptText && (
            <details className="fdr-script">
              <summary>Script text</summary>
              <p>{run.scriptText}</p>
            </details>
          )}
        </div>
        <ConfidencePanel conf={run.confidenceDetail} />
      </div>

      <h4 className="fdr-log-title">
        Live log {isActive(run.status) && <span className="fdr-live">Live</span>}
      </h4>
      <ol className="fdr-log" ref={logRef} aria-live="polite">
        {events.map((e) => (
          <li key={e.id} className={e.level}>
            <time>{clock(e.createdAt)}</time>
            <span className="fdr-log-stage">{stageLabel(stages, e.stage)}</span>
            {e.attempt > 0 && <span className="fdr-log-attempt">#{e.attempt}</span>}
            <span className="fdr-log-msg">{e.message}</span>
          </li>
        ))}
        {events.length === 0 && <li className="info"><span className="fdr-log-msg">No log lines yet.</span></li>}
      </ol>
    </div>
  );
}

function ConfidencePanel({ conf }: { conf?: Confidence }) {
  if (!conf) {
    return (
      <div className="fdr-confpanel empty">
        <h4>Confidence</h4>
        <p className="small">Scored when the run finishes its work. Each signal is shown with what it measured, or why it could not.</p>
      </div>
    );
  }
  return (
    <div className={`fdr-confpanel ${conf.level}`}>
      <div className="fdr-confpanel-head">
        <h4>Confidence</h4>
        <b>{Math.round(conf.score * 100)}%</b>
        <span>{conf.level}{conf.vetoed ? " · vetoed" : ""}</span>
      </div>
      <p className="small">{Math.round(conf.coverage * 100)}% of the signals were measured. Unmeasured signals carry no weight.</p>
      <ul>
        {conf.signals.map((s) => (
          <li key={s.name}>
            <div className="fdr-sig-head">
              <span>{s.label}{s.gate ? " (gate)" : ""}</span>
              <b>{s.score == null ? "not measured" : `${Math.round(s.score * 100)}%`}</b>
            </div>
            <div className={`fdr-sig-bar ${s.score == null ? "none" : s.score < 0.5 ? "low" : s.score < 0.8 ? "mid" : "ok"}`}>
              <span style={{ width: `${Math.round((s.score ?? 0) * 100)}%` }} />
            </div>
            {s.note && <small>{s.note}</small>}
          </li>
        ))}
      </ul>
    </div>
  );
}

/* ---------------------------------------------------------------- queue scripts */

function parseScripts(raw: string) {
  // One script per block separated by a blank line. An optional first line
  // "Label | confession-id" names it.
  return raw
    .split(/\n\s*\n/)
    .map((b) => b.trim())
    .filter(Boolean)
    .map((block, i) => {
      const lines = block.split("\n");
      const head = lines[0].includes("|") ? lines.shift()! : "";
      const [label, confessionId] = head.split("|").map((s) => s.trim());
      return { label: label || `Script ${i + 1}`, confessionId: confessionId || undefined, text: lines.join("\n").trim() };
    });
}

function QueueScripts({ voice, onQueued }: { voice: MinisterRow; onQueued: () => void }) {
  const { token } = useAuth();
  const [mode, setMode] = useState<"catalogue" | "text">("catalogue");
  const [ids, setIds] = useState("");
  const [length, setLength] = useState("medium");
  const [raw, setRaw] = useState("");
  const [msg, setMsg] = useState("");
  const [busy, setBusy] = useState(false);

  const submit = async (e: React.FormEvent) => {
    e.preventDefault();
    setBusy(true);
    const body =
      mode === "catalogue"
        ? { confessionIds: ids.split(/[\s,]+/).map((s) => s.trim()).filter(Boolean), length }
        : { items: parseScripts(raw) };
    const r = await adminApi<{ runs: Run[]; profile: Profile }>(`/admin/voices/${voice.id}/feeder/scripts`, token, { method: "POST", body });
    setBusy(false);
    if (!r.ok) {
      setMsg(r.message);
      return;
    }
    const refused = r.data.runs.filter((x) => x.status === "failed").length;
    setMsg(
      `Queued ${r.data.runs.length - refused} script${r.data.runs.length - refused === 1 ? "" : "s"} with voice profile v${r.data.profile.version}.` +
        (refused ? ` ${refused} refused before rendering; open them for the reason.` : "")
    );
    setIds("");
    setRaw("");
    onQueued();
  };

  return (
    <section className="adm-card">
      <div className="adm-card-head">
        <h3>Feed confession scripts to {voice.displayName || voice.name}</h3>
        <div className="adm-chips">
          <button type="button" className={`adm-chip ${mode === "catalogue" ? "on" : ""}`} onClick={() => setMode("catalogue")}>From the catalogue</button>
          <button type="button" className={`adm-chip ${mode === "text" ? "on" : ""}`} onClick={() => setMode("text")}>Paste scripts</button>
        </div>
      </div>
      {!voice.profile && (
        <div className="adm-note">Lock this minister&apos;s voice profile first. Every script is then rendered with exactly that voice.</div>
      )}
      <form onSubmit={submit} className="fdr-queue">
        {mode === "catalogue" ? (
          <>
            <textarea className="adm-input fdr-textarea" rows={3} value={ids} onChange={(e) => setIds(e.target.value)}
              placeholder="Confession ids, separated by spaces, commas or new lines" aria-label="Confession ids" />
            <label className="small">
              Length{" "}
              <select className="adm-input" value={length} onChange={(e) => setLength(e.target.value)}>
                <option value="short">Short</option>
                <option value="medium">Medium</option>
                <option value="long">Long</option>
              </select>
            </label>
          </>
        ) : (
          <textarea className="adm-input fdr-textarea" rows={7} value={raw} onChange={(e) => setRaw(e.target.value)}
            placeholder={"Peace over anxiety | conf-peace\nI am not anxious. The peace of God guards my heart and mind.\n\nHealing | conf-heal\nBy His stripes I am healed."}
            aria-label="Scripts, one block each, separated by a blank line" />
        )}
        <div className="adm-row-actions">
          <button className="btn btn-primary btn-sm" type="submit" disabled={busy || !voice.profile}>
            {busy ? "Queuing…" : "Queue for rendering"}
          </button>
          <span className="small">
            The same minister can voice any number of confessions; one confession can be offered in several ministers&apos; voices.
          </span>
        </div>
        {msg && <div className="adm-note">{msg}</div>}
      </form>
    </section>
  );
}

/* ---------------------------------------------------------------- profile */

function ProfilePanel({ voice, onChange }: { voice: MinisterRow; onChange: () => void }) {
  const { token } = useAuth();
  const p = useAdminResource<{ profile: Profile | null; history: Profile[]; drift?: string }>(`/admin/voices/${voice.id}/profile`);
  const [style, setStyle] = useState("prayer");
  const [speed, setSpeed] = useState("0");
  const [pitch, setPitch] = useState("0");
  const [note, setNote] = useState("");
  const [msg, setMsg] = useState("");

  useEffect(() => {
    const cur = p.data?.profile;
    if (cur) {
      setStyle(cur.style);
      setSpeed(String(cur.speed));
      setPitch(String(cur.pitch));
    }
  }, [p.data]);

  const lock = async (e: React.FormEvent) => {
    e.preventDefault();
    const r = await adminApi<{ profile: Profile }>(`/admin/voices/${voice.id}/profile`, token, {
      method: "POST",
      body: { style, speed: Number(speed) || 0, pitch: Number(pitch) || 0, note },
    });
    setMsg(r.ok ? `Locked profile v${r.data.profile.version}. Held scripts can now be retried with it.` : r.message);
    if (r.ok) {
      setNote("");
      p.reload();
      onChange();
    }
  };

  if (p.loading && !p.data) return <div className="adm-note">Loading profile…</div>;
  if (p.error) return <div className="adm-note error">{p.error}</div>;
  const cur = p.data?.profile;
  return (
    <>
      {msg && <div className="adm-note">{msg}</div>}
      <div className="adm-split">
        <section className="adm-card">
          <div className="adm-card-head">
            <h3>Locked voice</h3>
            {cur ? <span className={`adm-pill ${p.data?.drift ? "red" : "green"}`}>{p.data?.drift ? "Drifted" : `v${cur.version} in force`}</span> : <span className="adm-pill">Not locked</span>}
          </div>
          {cur ? (
            <ul className="adm-list">
              <li>Model <b>{cur.modelVersion}</b></li>
              <li>Engine <b>{cur.engine} · <span className="fdr-mono" title={cur.engineVersion}>{cur.engineVersion.slice(0, 22)}{cur.engineVersion.length > 22 ? "…" : ""}</span></b></li>
              <li>Reference clip <b className="fdr-mono">{cur.referenceId || "fine-tuned (none)"}</b></li>
              <li>Style <b>{cur.style}</b></li>
              <li>Speed / pitch <b>{cur.speed || "style default"} / {cur.pitch}</b></li>
              <li>Language <b>{cur.language}{cur.locale ? ` (${cur.locale})` : ""}</b></li>
              <li>Pacing baseline <b>{cur.wordsPerMinute ? `${cur.wordsPerMinute} wpm (measured)` : "150 wpm (default)"}</b></li>
              <li>Fingerprint <b className="fdr-mono">{cur.hash.slice(0, 16)}</b></li>
              <li>Locked <b>{cur.lockedBy || "—"} · {ago(cur.createdAt)}</b></li>
            </ul>
          ) : (
            <p className="small">
              No profile yet. Locking pins the production model, its engine revision, the reference clip for the chosen style and the
              delivery settings. Every confession script for this minister is then rendered with exactly that voice.
            </p>
          )}
          {p.data?.drift && <div className="adm-note error">{p.data.drift}</div>}
        </section>

        <section className="adm-card">
          <div className="adm-card-head"><h3>{cur ? "Re-lock" : "Lock"} the voice</h3></div>
          <p className="small">
            Re-lock only after listening to the new model or reference. Scripts already rendered keep the profile version they were made with.
          </p>
          <form onSubmit={lock} className="fdr-lock">
            <label className="small">Style{" "}
              <select className="adm-input" value={style} onChange={(e) => setStyle(e.target.value)}>
                {STYLES.map((s) => <option key={s}>{s}</option>)}
              </select>
            </label>
            <label className="small">Speed (0 = style default){" "}
              <input className="adm-input" type="number" min={0} max={2} step={0.05} value={speed} onChange={(e) => setSpeed(e.target.value)} />
            </label>
            <label className="small">Pitch (semitones){" "}
              <input className="adm-input" type="number" min={-12} max={12} step={0.5} value={pitch} onChange={(e) => setPitch(e.target.value)} />
            </label>
            <input className="adm-input" placeholder="Note (what you listened to)" value={note} onChange={(e) => setNote(e.target.value)} aria-label="Note" />
            <button className="btn btn-primary btn-sm" type="submit">{cur ? "Re-lock profile" : "Lock profile"}</button>
          </form>
        </section>
      </div>

      {(p.data?.history?.length || 0) > 0 && (
        <section className="adm-card">
          <div className="adm-card-head"><h3>Profile history</h3></div>
          <div className="adm-table-wrap">
            <table className="adm-table">
              <thead><tr><th>Version</th><th>Model</th><th>Reference</th><th>Style</th><th>Locked</th><th>Status</th></tr></thead>
              <tbody>
                {p.data!.history.map((h) => (
                  <tr key={h.id}>
                    <td><b>v{h.version}</b><small className="fdr-mono">{h.hash.slice(0, 12)}</small></td>
                    <td>{h.modelVersion}<small>{h.engine}</small></td>
                    <td className="fdr-mono">{h.referenceId || "—"}</td>
                    <td>{h.style}</td>
                    <td>{h.lockedBy || "—"}<small>{ago(h.createdAt)}</small>{h.note && <small>{h.note}</small>}</td>
                    <td><span className={`adm-pill ${h.status === "active" ? "green" : ""}`}>{h.status}</span></td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </section>
      )}
    </>
  );
}

/* ---------------------------------------------------------------- coverage */

function CoveragePanel({ voices }: { voices: MinisterRow[] }) {
  const cov = useAdminResource<{ cells: CoverageCell[] }>("/admin/feeder/coverage");
  const cells = useMemo(() => cov.data?.cells || [], [cov.data]);
  const rows = useMemo(() => {
    const m = new Map<string, { label: string; byVoice: Record<string, CoverageCell> }>();
    for (const c of cells) {
      const r = m.get(c.confessionId) || { label: c.label, byVoice: {} };
      r.byVoice[c.voiceId] = c;
      m.set(c.confessionId, r);
    }
    return [...m.entries()];
  }, [cells]);
  const cols = voices.filter((v) => cells.some((c) => c.voiceId === v.id));

  return (
    <section className="adm-card">
      <div className="adm-card-head">
        <h3>Confessions by minister</h3>
        <button className="btn btn-ghost btn-sm" onClick={() => cov.reload()}>Refresh</button>
      </div>
      <p className="small">
        Each cell is the newest render of that confession in that minister&apos;s locked voice. Listeners can choose any minister whose
        cell is done and approved in QA.
      </p>
      {cov.error && <div className="adm-note error">{cov.error}</div>}
      {!cov.loading && rows.length === 0 && <p className="small">No catalogue confessions have been fed yet.</p>}
      {rows.length > 0 && (
        <div className="adm-table-wrap">
          <table className="adm-matrix fdr-coverage">
            <thead>
              <tr>
                <th>Confession</th>
                {cols.map((v) => <th key={v.id}>{v.displayName || v.name}</th>)}
              </tr>
            </thead>
            <tbody>
              {rows.map(([id, r]) => (
                <tr key={id}>
                  <td><b>{r.label}</b><small className="fdr-mono">{id}</small></td>
                  {cols.map((v) => {
                    const c = r.byVoice[v.id];
                    return (
                      <td key={v.id}>
                        {c ? (
                          <span className="fdr-cell">
                            <StatusPill s={c.status} />
                            <ConfidenceBadge value={c.confidence} />
                            {c.profileVersion ? <small>v{c.profileVersion}</small> : null}
                          </span>
                        ) : (
                          <span className="fdr-conf none">—</span>
                        )}
                      </td>
                    );
                  })}
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
    </section>
  );
}
