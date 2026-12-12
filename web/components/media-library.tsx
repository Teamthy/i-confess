"use client";

/* The Media uploads page: a library uploader (audio, images) and the whole
   processing queue with filters. Voice recordings are started from the voice
   studio, which adds the rights fields they need. */

import React, { useCallback, useState } from "react";
import { Dropzone, LocalTasks, ModeNote, UploadQueue, humanBytes, useMediaConfig, useUploadEngine, useUploadQueue, type Purpose } from "./media-uploader";

const FILTERS = [
  { id: "", label: "All" },
  { id: "active", label: "In progress" },
  { id: "failed", label: "Failed" },
  { id: "ready", label: "Ready" },
] as const;

export function MediaLibrary() {
  const { cfg, error } = useMediaConfig();
  const [purpose, setPurpose] = useState<Purpose>("audio");
  const [filter, setFilter] = useState<string>("");
  const queue = useUploadQueue(filter ? `?status=${filter}` : "");
  const reloadQueue = queue.reload;
  const engine = useUploadEngine(cfg?.maxParallel || 4, useCallback(() => { void reloadQueue(); }, [reloadQueue]));
  const [file, setFile] = useState<File | null>(null);
  const [fileErr, setFileErr] = useState("");
  const [title, setTitle] = useState("");
  const [extra, setExtra] = useState("");
  const rule = cfg?.rules.find((r) => r.purpose === purpose);
  const counts = queue.counts || {};

  const submit = (e: React.FormEvent) => {
    e.preventDefault();
    if (!file || fileErr) return;
    engine.start(file, purpose, purpose === "image" ? { title, alt: extra } : { title, description: extra });
    setFile(null);
    setTitle("");
    setExtra("");
  };

  return (
    <>
      {error && <div className="adm-note error">{error}</div>}
      <div className="adm-split">
        <section className="adm-card">
          <div className="adm-card-head"><h3>Upload</h3></div>
          <div className="vs-tabs" role="tablist" aria-label="What are you uploading?" style={{ margin: "0 0 12px" }}>
            {(["audio", "image"] as Purpose[]).map((p) => (
              <button key={p} type="button" role="tab" aria-selected={purpose === p} onClick={() => { setPurpose(p); setFile(null); setFileErr(""); }}>
                {p === "audio" ? "Audio" : "Image"}
              </button>
            ))}
          </div>
          {rule && <p className="vs-hint">{rule.note}</p>}
          <ModeNote cfg={cfg} />
          <form className="vs-form" onSubmit={submit} style={{ marginTop: 12 }}>
            <Dropzone rule={rule} file={file} onFile={(f, err) => { setFile(f); setFileErr(err); if (f && !title) setTitle(f.name.replace(/\.[^.]+$/, "")); }} />
            {fileErr && <div className="adm-note error">{fileErr}</div>}
            <div className="vs-grid two">
              <label className="vs-field"><span>Title</span>
                <input className="adm-input" value={title} onChange={(e) => setTitle(e.target.value)} autoComplete="off" /></label>
              <label className="vs-field"><span>{purpose === "image" ? "Alt text" : "Description"} <em>(optional)</em></span>
                <input className="adm-input" value={extra} onChange={(e) => setExtra(e.target.value)} autoComplete="off" /></label>
            </div>
            <div className="vs-actions">
              <button className="btn btn-primary btn-sm" type="submit" disabled={!file || !!fileErr || cfg?.mode === "unavailable"}>Upload</button>
            </div>
          </form>
          <LocalTasks engine={engine} />
        </section>

        <section className="adm-card">
          <div className="adm-card-head"><h3>Accepted formats</h3></div>
          <ul className="vs-eval">
            {(cfg?.rules || []).map((r) => (
              <li key={r.purpose}>
                <span><b>{r.label}</b><br /><code>{r.exts.join(" ")}</code></span>
                <span className="vs-tag info">up to {humanBytes(r.maxBytes)}</span>
              </li>
            ))}
          </ul>
          <div className="vs-section">
            <h4>Pipeline</h4>
            <p className="vs-hint">
              Upload in signed parts (four at a time, each retried with backoff, resumable for 24 hours) → Verify size, SHA-256
              and file signature → Inspect streams with ffprobe → Transcode: loudness-normalised AAC (-16 LUFS) for audio and
              video, metadata-free JPEG display and thumbnail copies for images → Publish. Playback uses short-lived signed URLs.
            </p>
          </div>
        </section>
      </div>

      <section className="adm-card">
        <div className="adm-card-head">
          <h3>Processing queue</h3>
          <div className="vs-actions">
            <div className="mu-filters">
              {FILTERS.map((f) => {
                const n = f.id === "" ? undefined : f.id === "active" ? (counts.pending || 0) + (counts.uploading || 0) + (counts.processing || 0) : counts[f.id];
                return (
                  <button key={f.id} type="button" className={`adm-chip ${filter === f.id ? "on" : ""}`} onClick={() => setFilter(f.id)}>
                    {f.label}{n !== undefined ? ` · ${n}` : ""}
                  </button>
                );
              })}
            </div>
            <button className="btn btn-ghost btn-sm" onClick={() => void queue.reload()}>Refresh</button>
          </div>
        </div>
        {queue.error && <div className="adm-note error">{queue.error}</div>}
        {queue.loaded && <UploadQueue uploads={queue.uploads} onChange={() => void queue.reload()} emptyText="Nothing here." />}
      </section>
    </>
  );
}
