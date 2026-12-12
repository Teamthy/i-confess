"use client";

/* ============================================================================
   Media uploader: drag and drop, direct multipart upload, and the queue.

   How a file travels (docs/MEDIA-UPLOADS.md):
   1. The file is checked here against the server's own rules (format, size),
      then POST /admin/media/uploads opens a multipart upload.
   2. Parts are PUT straight to object storage (Cloudflare R2 / S3) on signed
      URLs, four at a time, each retried with backoff. Locally the signed URLs
      point at the API's stand-in, so this code is the same everywhere.
   3. POST .../complete joins the parts and queues processing: verify
      (SHA-256, size, file signature), probe, transcode, publish. The queue
      below shows each step as the server records it.

   An interrupted upload resumes: the upload id is remembered per file, and
   the parts storage already holds are skipped on the next attempt.
   ========================================================================= */

import React, { useCallback, useEffect, useRef, useState } from "react";
import { adminApi } from "./admin";
import { useAuth } from "@/lib/auth-context";
import { Icon } from "./ui";

/* ---------------------------------------------------------------- types */

export type Purpose = "voice_recording" | "rights_document" | "audio" | "image";

export type MediaRule = { purpose: Purpose; label: string; exts: string[]; maxBytes: number; note: string };
export type MediaConfig = {
  mode: "direct" | "api" | "unavailable";
  rules: MediaRule[];
  transcoder: boolean;
  prober: boolean;
  maxParallel: number;
  steps: string[];
};

export type UploadStep = { name: string; status: "pending" | "running" | "done" | "skipped" | "failed"; detail?: string; at?: string };
export type MediaUpload = {
  id: string;
  purpose: Purpose;
  kind: string;
  status: "pending" | "uploading" | "processing" | "ready" | "failed" | "cancelled" | "expired";
  stage: string;
  filename: string;
  sizeBytes: number;
  partSize: number;
  partCount: number;
  uploadMode: string;
  sha256?: string;
  voiceId?: string;
  metadata: Record<string, string>;
  probe?: { durationMs?: number; audioCodec?: string; videoCodec?: string; width?: number; height?: number; channels?: number; sampleRate?: number };
  steps: UploadStep[];
  resultRef?: string;
  attempts: number;
  error?: string;
  createdBy?: string;
  createdAt: string;
  copies?: string[];
};

type Part = { number: number; etag: string; size?: number };

/* ---------------------------------------------------------------- helpers */

export function humanBytes(n: number): string {
  if (n >= 1 << 30) return `${(n / (1 << 30)).toFixed(1)} GB`;
  if (n >= 1 << 20) return `${(n / (1 << 20)).toFixed(n >= 100 << 20 ? 0 : 1)} MB`;
  return `${Math.max(1, Math.round(n / 1024))} KB`;
}

const extOf = (name: string) => {
  const i = name.lastIndexOf(".");
  return i >= 0 ? name.slice(i).toLowerCase() : "";
};

/** Client-side check against the server's rule. The server repeats it. */
export function checkFile(rule: MediaRule | undefined, file: File): string {
  if (!rule) return "Upload rules have not loaded yet.";
  const ext = extOf(file.name);
  if (!rule.exts.includes(ext)) return `${ext || "This file type"} is not accepted here. Accepted: ${rule.exts.join(", ")}.`;
  if (file.size === 0) return "The file is empty.";
  if (file.size > rule.maxBytes) return `The file is ${humanBytes(file.size)}; the limit is ${humanBytes(rule.maxBytes)}.`;
  return "";
}

const sleep = (ms: number, signal?: AbortSignal) =>
  new Promise<void>((resolve, reject) => {
    const t = setTimeout(resolve, ms);
    signal?.addEventListener("abort", () => { clearTimeout(t); reject(new DOMException("aborted", "AbortError")); }, { once: true });
  });

/** Whole-file SHA-256 in the browser, for files small enough to read at once.
 *  The server always hashes what storage holds; this makes the check end to
 *  end (browser bytes = stored bytes) when the file allows it. */
async function sha256Hex(file: File): Promise<string> {
  if (file.size > 256 << 20 || !globalThis.crypto?.subtle) return "";
  const buf = await file.arrayBuffer();
  const sum = await crypto.subtle.digest("SHA-256", buf);
  return Array.from(new Uint8Array(sum)).map((b) => b.toString(16).padStart(2, "0")).join("");
}

const resumeKey = (file: File, purpose: string, voiceId?: string) =>
  `ic-upload:${purpose}:${voiceId || ""}:${file.name}:${file.size}:${file.lastModified}`;

/** PUT one part with progress. Resolves to the ETag storage returned. */
function putPart(url: string, blob: Blob, onProgress: (loaded: number) => void, signal: AbortSignal): Promise<string> {
  return new Promise((resolve, reject) => {
    const xhr = new XMLHttpRequest();
    xhr.open("PUT", url);
    xhr.upload.onprogress = (e) => onProgress(e.loaded);
    xhr.onload = () => {
      if (xhr.status >= 200 && xhr.status < 300) {
        const etag = xhr.getResponseHeader("ETag");
        if (!etag) reject(Object.assign(new Error("Storage did not expose the ETag header (bucket CORS must expose ETag)."), { fatal: true }));
        else resolve(etag);
      } else {
        reject(Object.assign(new Error(`Storage answered ${xhr.status}`), { status: xhr.status }));
      }
    };
    xhr.onerror = () => reject(new Error("Network error"));
    xhr.onabort = () => reject(new DOMException("aborted", "AbortError"));
    signal.addEventListener("abort", () => xhr.abort(), { once: true });
    xhr.send(blob);
  });
}

/* ---------------------------------------------------------------- engine */

export type LocalTask = {
  key: string;
  file: File;
  purpose: Purpose;
  voiceId?: string;
  metadata: Record<string, string>;
  phase: "hashing" | "starting" | "uploading" | "finishing" | "paused" | "error" | "done";
  sent: number;
  message?: string;
  uploadId?: string;
  retries: number;
  controller?: AbortController;
};

type Engine = {
  tasks: LocalTask[];
  start: (file: File, purpose: Purpose, metadata: Record<string, string>, voiceId?: string) => void;
  pause: (key: string) => void;
  resume: (key: string) => void;
  cancel: (key: string) => void;
  dismiss: (key: string) => void;
};

/** Runs uploads in the page. One hook instance per uploader surface. */
export function useUploadEngine(maxParallel = 4, onFinished?: (uploadId: string) => void): Engine {
  const { token } = useAuth();
  const [tasks, setTasks] = useState<LocalTask[]>([]);
  const tasksRef = useRef<LocalTask[]>([]);
  tasksRef.current = tasks;
  const patch = useCallback((key: string, p: Partial<LocalTask>) => {
    setTasks((ts) => ts.map((t) => (t.key === key ? { ...t, ...p } : t)));
  }, []);

  const run = useCallback(async (task: LocalTask) => {
    const controller = new AbortController();
    const { signal } = controller;
    patch(task.key, { controller, phase: "starting", message: undefined });
    try {
      // 1. Find or open the upload.
      let upload: MediaUpload | null = null;
      let have: Part[] = [];
      const remembered = typeof localStorage !== "undefined" ? localStorage.getItem(task.key) : null;
      if (remembered) {
        const r = await adminApi<{ upload: MediaUpload; uploadedParts?: Part[] }>(`/admin/media/uploads/${remembered}`, token, { signal });
        if (r.ok && (r.data.upload.status === "pending" || r.data.upload.status === "uploading")) {
          upload = r.data.upload;
          have = r.data.uploadedParts || [];
        } else {
          localStorage.removeItem(task.key);
        }
      }
      if (!upload) {
        patch(task.key, { phase: "hashing" });
        const sha256 = await sha256Hex(task.file);
        patch(task.key, { phase: "starting" });
        const r = await adminApi<{ upload: MediaUpload }>("/admin/media/uploads", token, {
          method: "POST", signal,
          body: { purpose: task.purpose, filename: task.file.name, size: task.file.size, contentType: task.file.type, sha256, voiceId: task.voiceId, metadata: task.metadata },
        });
        if (!r.ok) throw Object.assign(new Error(r.message), { fatal: true });
        upload = r.data.upload;
        localStorage.setItem(task.key, upload.id);
      }
      const up = upload;
      patch(task.key, { uploadId: up.id, phase: "uploading" });

      // 2. Send the parts storage does not have yet.
      const sizeOf = (n: number) => Math.min(up.partSize, task.file.size - (n - 1) * up.partSize);
      const done = new Map<number, string>();
      for (const p of have) if (p.etag && (!p.size || p.size === sizeOf(p.number))) done.set(p.number, p.etag);
      const queue: number[] = [];
      for (let n = 1; n <= up.partCount; n++) if (!done.has(n)) queue.push(n);
      const inflight = new Map<number, number>();
      let base = 0;
      done.forEach((_, n) => { base += sizeOf(n); });
      const report = () => {
        let s = base;
        inflight.forEach((v) => { s += v; });
        patch(task.key, { sent: s });
      };
      report();

      const urls = new Map<number, string>();
      const sign = async (nums: number[]) => {
        const r = await adminApi<{ urls: Record<string, string> }>(`/admin/media/uploads/${up.id}/parts`, token, { method: "POST", signal, body: { parts: nums } });
        if (!r.ok) throw Object.assign(new Error(r.message), { fatal: r.status === 409 || r.status === 404 });
        for (const [k, v] of Object.entries(r.data.urls)) urls.set(Number(k), v);
      };

      let retries = 0;
      const worker = async () => {
        for (;;) {
          const n = queue.shift();
          if (n === undefined) return;
          let attempt = 0;
          for (;;) {
            if (!urls.has(n)) await sign(queue.slice(0, 19).concat(n).filter((x) => !urls.has(x)));
            const start = (n - 1) * up.partSize;
            try {
              inflight.set(n, 0);
              const etag = await putPart(urls.get(n)!, task.file.slice(start, start + sizeOf(n)), (l) => { inflight.set(n, l); report(); }, signal);
              inflight.delete(n);
              done.set(n, etag);
              base += sizeOf(n);
              report();
              break;
            } catch (e) {
              inflight.delete(n);
              report();
              if (signal.aborted) throw e;
              const err = e as Error & { status?: number; fatal?: boolean };
              if (err.fatal || attempt >= 5) throw err;
              // An expired or refused signature: sign the part again.
              if (err.status === 403 || err.status === 400) urls.delete(n);
              attempt++;
              retries++;
              patch(task.key, { retries, message: `Part ${n}: ${err.message}. Retrying (${attempt}/5)…` });
              await sleep(Math.min(16000, 1000 * 2 ** (attempt - 1)), signal);
            }
          }
        }
      };
      await Promise.all(Array.from({ length: Math.min(maxParallel, Math.max(1, queue.length)) }, worker));

      // 3. Join the parts and hand over to the processing queue.
      patch(task.key, { phase: "finishing", message: undefined });
      const parts: Part[] = Array.from(done.entries()).sort((a, b) => a[0] - b[0]).map(([number, etag]) => ({ number, etag }));
      const r = await adminApi<{ upload: MediaUpload }>(`/admin/media/uploads/${up.id}/complete`, token, { method: "POST", signal, body: { parts } });
      if (!r.ok) throw new Error(r.message);
      localStorage.removeItem(task.key);
      patch(task.key, { phase: "done", sent: task.file.size, controller: undefined });
      onFinished?.(up.id);
    } catch (e) {
      if ((e as Error).name === "AbortError") return; // paused or cancelled: the caller set the phase
      patch(task.key, { phase: "error", message: (e as Error).message, controller: undefined });
    }
  }, [token, patch, maxParallel, onFinished]);

  const start = useCallback((file: File, purpose: Purpose, metadata: Record<string, string>, voiceId?: string) => {
    const key = resumeKey(file, purpose, voiceId);
    if (tasksRef.current.some((t) => t.key === key && t.phase !== "done" && t.phase !== "error")) return;
    const task: LocalTask = { key, file, purpose, voiceId, metadata, phase: "starting", sent: 0, retries: 0 };
    setTasks((ts) => [task, ...ts.filter((t) => t.key !== key)]);
    void run(task);
  }, [run]);

  const pause = useCallback((key: string) => {
    const t = tasksRef.current.find((x) => x.key === key);
    t?.controller?.abort();
    patch(key, { phase: "paused", controller: undefined, message: "Paused. Parts already sent are kept for 24 hours." });
  }, [patch]);

  const resume = useCallback((key: string) => {
    const t = tasksRef.current.find((x) => x.key === key);
    if (t) void run(t);
  }, [run]);

  const cancel = useCallback((key: string) => {
    const t = tasksRef.current.find((x) => x.key === key);
    t?.controller?.abort();
    const id = t?.uploadId || localStorage.getItem(key);
    if (id) void adminApi(`/admin/media/uploads/${id}`, token, { method: "DELETE" });
    localStorage.removeItem(key);
    setTasks((ts) => ts.filter((x) => x.key !== key));
  }, [token]);

  const dismiss = useCallback((key: string) => setTasks((ts) => ts.filter((x) => x.key !== key)), []);

  // Leaving the page mid-upload loses nothing (resume picks up), but say so.
  useEffect(() => {
    const busy = tasks.some((t) => ["hashing", "starting", "uploading", "finishing"].includes(t.phase));
    if (!busy) return;
    const warn = (e: BeforeUnloadEvent) => { e.preventDefault(); };
    window.addEventListener("beforeunload", warn);
    return () => window.removeEventListener("beforeunload", warn);
  }, [tasks]);

  return { tasks, start, pause, resume, cancel, dismiss };
}

/* ---------------------------------------------------------------- config */

export function useMediaConfig() {
  const { token } = useAuth();
  const [cfg, setCfg] = useState<MediaConfig | null>(null);
  const [error, setError] = useState("");
  useEffect(() => {
    void adminApi<MediaConfig>("/admin/media/config", token).then((r) => (r.ok ? setCfg(r.data) : setError(r.message)));
  }, [token]);
  return { cfg, error };
}

/* ---------------------------------------------------------------- dropzone */

export function Dropzone({ rule, file, onFile, disabled }: { rule?: MediaRule; file: File | null; onFile: (f: File | null, err: string) => void; disabled?: boolean }) {
  const input = useRef<HTMLInputElement>(null);
  const [over, setOver] = useState(false);
  const pick = (f: File | undefined | null) => {
    if (!f) return;
    onFile(f, checkFile(rule, f));
  };
  if (file) {
    return (
      <div className="mu-picked">
        <Icon n="check" s={16} />
        <b>{file.name}</b>
        <small>{humanBytes(file.size)}</small>
        <span className="spacer" />
        <button type="button" className="btn btn-ghost btn-sm" onClick={() => onFile(null, "")} disabled={disabled}>Change</button>
      </div>
    );
  }
  return (
    <div
      className={`mu-drop ${over ? "over" : ""}`}
      role="button"
      tabIndex={0}
      aria-label="Choose a file or drop it here"
      onClick={() => !disabled && input.current?.click()}
      onKeyDown={(e) => { if (e.key === "Enter" || e.key === " ") { e.preventDefault(); input.current?.click(); } }}
      onDragOver={(e) => { e.preventDefault(); setOver(true); }}
      onDragLeave={() => setOver(false)}
      onDrop={(e) => { e.preventDefault(); setOver(false); pick(e.dataTransfer.files?.[0]); }}
    >
      <Icon n="upload" s={26} />
      <b>Drop a file here, or click to choose</b>
      <small>{rule ? `${rule.exts.join(" ").replace(/\./g, "").toUpperCase()} · up to ${humanBytes(rule.maxBytes)}` : "Loading accepted formats…"}</small>
      <input ref={input} type="file" accept={rule?.exts.join(",")} onChange={(e) => { pick(e.target.files?.[0]); e.target.value = ""; }} />
    </div>
  );
}

/* ---------------------------------------------------------------- queue */

const STEP_LABEL: Record<string, string> = { upload: "Upload", verify: "Verify", probe: "Inspect", transcode: "Transcode", publish: "Publish" };
const STATUS_TAG: Record<string, string> = { ready: "ok", failed: "err", cancelled: "no", expired: "no", processing: "info", uploading: "info", pending: "info" };

function fmtDur(ms?: number) {
  if (!ms) return "";
  const s = Math.round(ms / 1000);
  const h = Math.floor(s / 3600), m = Math.floor((s % 3600) / 60), r = s % 60;
  return h ? `${h}h ${m}m` : `${m}:${String(r).padStart(2, "0")}`;
}

/** The server-side queue, polled while anything is moving. */
export function useUploadQueue(query: string) {
  const { token } = useAuth();
  const [data, setData] = useState<{ uploads: MediaUpload[]; counts?: Record<string, number> }>({ uploads: [] });
  const [error, setError] = useState("");
  const [loaded, setLoaded] = useState(false);
  const load = useCallback(async () => {
    const r = await adminApi<{ uploads: MediaUpload[]; counts?: Record<string, number> }>(`/admin/media/uploads${query}`, token);
    if (r.ok) { setData(r.data); setError(""); } else setError(r.message);
    setLoaded(true);
  }, [token, query]);
  useEffect(() => { void load(); }, [load]);
  const active = data.uploads.some((u) => u.status === "processing" || u.status === "uploading" || u.status === "pending");
  useEffect(() => {
    if (!active) return;
    const t = setInterval(() => { void load(); }, 2500);
    return () => clearInterval(t);
  }, [active, load]);
  return { ...data, error, loaded, reload: load };
}

export function LocalTasks({ engine }: { engine: Engine }) {
  if (engine.tasks.length === 0) return null;
  return (
    <div className="mu-list" aria-live="polite">
      {engine.tasks.map((t) => {
        const pct = t.file.size ? Math.min(100, Math.round((t.sent / t.file.size) * 100)) : 0;
        const label = { hashing: "Computing checksum…", starting: "Starting…", uploading: `Uploading ${pct}%`, finishing: "Joining parts…", paused: "Paused", error: "Upload stopped", done: "Sent. Processing has started." }[t.phase];
        return (
          <div key={t.key} className="mu-row">
            <div className="mu-name"><Icon n="upload" s={15} /><span>{t.file.name}</span></div>
            <div className="vs-actions">
              {(t.phase === "uploading" || t.phase === "hashing") && <button type="button" className="btn btn-ghost btn-sm" onClick={() => engine.pause(t.key)}>Pause</button>}
              {(t.phase === "paused" || t.phase === "error") && <button type="button" className="btn btn-ghost btn-sm" onClick={() => engine.resume(t.key)}>{t.phase === "error" ? "Retry" : "Resume"}</button>}
              {t.phase !== "done" && <button type="button" className="btn btn-ghost btn-sm" onClick={() => engine.cancel(t.key)}>Cancel</button>}
              {t.phase === "done" && <button type="button" className="btn btn-ghost btn-sm" onClick={() => engine.dismiss(t.key)}>Dismiss</button>}
            </div>
            <div className={`mu-bar ${t.phase === "done" ? "done" : t.phase === "error" ? "fail" : ""}`}><i style={{ width: `${t.phase === "done" ? 100 : pct}%` }} /></div>
            <div className="mu-sub">
              <span>{label}</span>
              <span>{humanBytes(t.sent)} of {humanBytes(t.file.size)}</span>
              {t.retries > 0 && <span>{t.retries} part retr{t.retries === 1 ? "y" : "ies"}</span>}
              {t.message && <span className={t.phase === "error" ? "err" : ""}>{t.message}</span>}
            </div>
          </div>
        );
      })}
    </div>
  );
}

export function UploadQueue({ uploads, onChange, emptyText }: { uploads: MediaUpload[]; onChange: () => void; emptyText?: string }) {
  const { token } = useAuth();
  const [preview, setPreview] = useState<Record<string, { url: string; kind: string }>>({});
  const [msg, setMsg] = useState("");
  const act = async (u: MediaUpload, what: "retry" | "cancel") => {
    const r = what === "retry"
      ? await adminApi(`/admin/media/uploads/${u.id}/retry`, token, { method: "POST" })
      : await adminApi(`/admin/media/uploads/${u.id}`, token, { method: "DELETE" });
    setMsg(r.ok ? "" : r.message);
    onChange();
  };
  const open = async (u: MediaUpload) => {
    const copy = u.copies?.includes("playback") ? "playback" : u.copies?.includes("display") ? "display" : "original";
    const r = await adminApi<{ url: string }>(`/admin/media/uploads/${u.id}/playback?copy=${copy}`, token);
    if (r.ok && u.kind === "document") window.open(r.data.url, "_blank", "noopener");
    else if (r.ok) setPreview((p) => ({ ...p, [u.id]: { url: r.data.url, kind: u.kind === "image" ? "image" : "audio" } }));
    else setMsg(r.message);
  };
  if (uploads.length === 0) return <p className="mu-empty">{emptyText || "No uploads yet."}</p>;
  return (
    <div className="mu-list">
      {msg && <div className="adm-note error">{msg}</div>}
      {uploads.map((u) => {
        const doneSteps = u.steps.filter((s) => s.status === "done" || s.status === "skipped").length;
        const pct = Math.round((doneSteps / Math.max(1, u.steps.length)) * 100);
        const running = u.steps.find((s) => s.status === "running");
        const failed = u.steps.find((s) => s.status === "failed");
        const p = u.probe;
        return (
          <div key={u.id} className="mu-row">
            <div className="mu-name">
              <Icon n={u.kind === "image" ? "bookmark" : u.kind === "document" ? "book" : u.kind === "video" ? "mic" : "headphones"} s={15} />
              <span title={u.filename}>{u.metadata?.title || u.filename}</span>
              <span className={`vs-tag ${STATUS_TAG[u.status] || "no"}`}>{u.status}</span>
            </div>
            <div className="vs-actions">
              {u.status === "ready" && <button type="button" className="btn btn-ghost btn-sm" onClick={() => open(u)}>{u.kind === "image" || u.kind === "document" ? "View" : "Listen"}</button>}
              {u.status === "failed" && <button type="button" className="btn btn-primary btn-sm" onClick={() => act(u, "retry")}>Retry</button>}
              {(u.status === "failed" || u.status === "pending") && <button type="button" className="btn btn-ghost btn-sm" onClick={() => act(u, "cancel")}>Remove</button>}
            </div>
            {(u.status === "processing" || u.status === "ready" || u.status === "failed") && (
              <div className={`mu-bar ${u.status === "ready" ? "done" : u.status === "failed" ? "fail" : ""}`}><i style={{ width: `${u.status === "ready" ? 100 : pct}%` }} /></div>
            )}
            <div className="mu-steps">
              {u.steps.map((s) => (
                <span key={s.name} className={`mu-step ${s.status === "done" ? "done" : s.status === "running" ? "active" : s.status}`} title={s.detail}>
                  {STEP_LABEL[s.name] || s.name}
                </span>
              ))}
            </div>
            <div className="mu-sub">
              <span>{u.filename}</span>
              <span>{humanBytes(u.sizeBytes)}</span>
              {p?.durationMs ? <span>{fmtDur(p.durationMs)}{p.audioCodec ? ` · ${p.audioCodec}` : ""}{p.videoCodec ? ` · video ${p.videoCodec}` : ""}</span> : null}
              {p?.width ? <span>{p.width}×{p.height}</span> : null}
              {u.sha256 && <span title={u.sha256}>SHA-256 {u.sha256.slice(0, 10)}…</span>}
              {u.resultRef && <span>→ {u.resultRef}</span>}
              {u.createdBy && <span>{u.createdBy}</span>}
              <span>{u.createdAt.slice(0, 16).replace("T", " ")}</span>
              {running?.detail && <span>{running.detail}</span>}
              {(u.error || failed?.detail) && <span className="err">{u.error || failed?.detail}</span>}
              {u.status === "ready" && !u.error && u.steps.find((s) => s.name === "publish")?.detail && <span>{u.steps.find((s) => s.name === "publish")?.detail}</span>}
            </div>
            {preview[u.id] && (
              <div style={{ gridColumn: "1 / -1" }}>
                {preview[u.id].kind === "image"
                  ? <img src={preview[u.id].url} alt={u.metadata?.alt || u.filename} style={{ maxWidth: 320, borderRadius: 10 }} />
                  : <audio controls autoPlay src={preview[u.id].url} style={{ width: "100%", maxWidth: 480 }} />}
              </div>
            )}
          </div>
        );
      })}
    </div>
  );
}

export function ModeNote({ cfg }: { cfg: MediaConfig | null }) {
  if (!cfg) return null;
  if (cfg.mode === "unavailable") return <div className="adm-note error">Direct uploads are not available on this server: object storage is not configured for them.</div>;
  const parts = [
    cfg.mode === "direct" ? "Files go straight to object storage (Cloudflare R2 / S3) in signed parts." : "Object storage is local on this server: files go through the API and are lost on redeploy until R2 is configured.",
    cfg.transcoder ? "Playback copies are made with ffmpeg." : "ffmpeg is not installed here, so files are stored as uploaded.",
  ];
  return <p className="vs-hint">{parts.join(" ")}</p>;
}
