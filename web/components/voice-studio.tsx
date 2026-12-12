"use client";

/* ============================================================================
   Minister Voices: the admin console for licensed voice cloning.

   The console follows the platform's workflow in order: rights, then
   recordings, review, datasets, training, models, preview and audit. Every
   control calls an admin endpoint that repeats its own rights and role
   checks. This UI never decides that something is allowed. When the API
   refuses, the console shows the reason and the missing capabilities.
   ========================================================================= */

import { SyntheticPlayer, type RenderedAudio } from "./synthetic-player";
import React, { useCallback, useEffect, useRef, useState } from "react";
import { adminApi, useAdminResource } from "./admin";
import { Dropzone, LocalTasks, ModeNote, UploadQueue, useMediaConfig, useUploadEngine, useUploadQueue } from "./media-uploader";
import { useAuth } from "@/lib/auth-context";

/* ---------------------------------------------------------------- types */

type RightsStatus = "PENDING" | "UNDER_REVIEW" | "APPROVED" | "RESTRICTED" | "EXPIRED" | "SUSPENDED" | "REVOKED";

type MinisterVoice = {
  id: string;
  name: string;
  displayName: string;
  language: string;
  locale?: string;
  accent?: string;
  status: string;
  rightsStatus: RightsStatus;
  grantVersion: number;
};

type Decision = { allowed: boolean; reason?: string; detail?: string; missing?: string[] };

type GrantView = {
  grant: {
    rightsHolder: string;
    status: RightsStatus;
    capabilities: Record<string, boolean>;
    territories: string[] | null;
    languages: string[] | null;
    expiresAt?: string;
    postTermination: string;
    version: number;
  } | null;
  effectiveStatus: RightsStatus;
  existingAssetPolicy: string;
  allCapabilities: string[];
  evaluation: Record<string, Decision>;
};

type Recording = {
  id: string;
  title: string;
  sourceType: string;
  status: string;
  durationMs?: number;
  trainingAllowed: boolean;
  processingPermission: boolean;
  error?: string;
  report?: Record<string, unknown>;
  createdAt: string;
};

type Segment = {
  id: string;
  recordingId: string;
  startMs: number;
  endMs: number;
  rawTranscript: string;
  verifiedTranscript?: string;
  asrConfidence: number | null;
  quality: number;
  snrDb: number | null;
  speakerConfidence: number | null;
  flags?: string[];
  status: string;
  rejectReason?: string;
  style?: string;
  audioUrl?: string;
};

type Dataset = {
  id: string;
  datasetVersion: string;
  totalSegments: number;
  usableSeconds: number;
  avgQuality: number;
  testSegments: number;
  manifestSha256: string;
  status: string;
  createdAt: string;
};

type TrainingRun = {
  id: string;
  datasetVersion: string;
  engine: string;
  baseModel: string;
  status: string;
  progress: number | null;
  finalLoss: number | null;
  baselineScore: number | null;
  justification: string;
  error?: string;
  modelId?: string;
  createdAt: string;
};

type Model = {
  id: string;
  engine: string;
  engine_version: string;
  model_version: string;
  mode: string;
  status: string;
  icf_voice_score: number;
  license_reviewed: boolean;
  dataset_version?: string;
};

type AuditEntry = { id: string; actor: string; action: string; decision: string; reason?: string; detail?: string; timestamp: string };

const STYLES = ["neutral", "teaching", "preaching", "prayer", "reflection", "scripture", "encouragement"];
const TABS = ["Rights", "Recordings", "Review", "Datasets", "Training", "Models", "Preview", "Audit"] as const;
type Tab = (typeof TABS)[number];

function statusPill(s: string) {
  const green = ["APPROVED", "processed", "approved", "frozen", "COMPLETED", "production"];
  const red = ["REVOKED", "SUSPENDED", "EXPIRED", "rejected", "failed", "FAILED", "REJECTED"];
  return <span className={`adm-pill ${green.includes(s) ? "green" : red.includes(s) ? "red" : "blue"}`}>{s}</span>;
}

const fmtSecs = (ms: number) => `${(ms / 1000).toFixed(1)}s`;
const pct = (v: number | null | undefined) => (v == null ? "—" : `${Math.round(v * 100)}%`);

/* ------------------------------------------------------------ root */

export function VoiceStudio() {
  const voices = useAdminResource<{ voices: MinisterVoice[] }>("/admin/minister-voices");
  const [selected, setSelected] = useState<string>("");
  const [tab, setTab] = useState<Tab>("Rights");
  const list = voices.data?.voices || [];
  const current = list.find((v) => v.id === selected) || null;

  useEffect(() => {
    if (!selected && list.length > 0) setSelected(list[0].id);
  }, [list, selected]);

  return (
    <>
      {voices.error && <div className="adm-note error">{voices.error}</div>}
      <section className="adm-card">
        <div className="adm-card-head">
          <h3>Minister voices</h3>
          <button className="btn btn-ghost btn-sm" onClick={() => voices.reload()}>
            Refresh
          </button>
        </div>
        {voices.loading && <p className="small">Loading voices…</p>}
        {!voices.loading && list.length === 0 && !voices.error && (
          <p className="small">No minister voices yet. Register one below; it authorizes nothing until approved.</p>
        )}
        <div className="adm-chips">
          {list.map((v) => (
            <button key={v.id} className={`adm-chip ${v.id === selected ? "on" : ""}`} onClick={() => setSelected(v.id)}>
              {v.displayName} <em>{v.rightsStatus}</em>
            </button>
          ))}
        </div>
        <RegisterVoice onDone={(id) => { voices.reload(); setSelected(id); setTab("Rights"); }} />
      </section>

      {current && (
        <>
          <div className="vs-tabs" role="tablist" aria-label="Voice workflow">
            {TABS.map((t) => (
              <button key={t} type="button" role="tab" aria-selected={tab === t} onClick={() => setTab(t)}>
                {t}
              </button>
            ))}
          </div>
          {tab === "Rights" && <RightsPanel voice={current} onChange={() => voices.reload()} />}
          {tab === "Recordings" && <RecordingsPanel voice={current} />}
          {tab === "Review" && <ReviewPanel voice={current} />}
          {tab === "Datasets" && <DatasetsPanel voice={current} />}
          {tab === "Training" && <TrainingPanel voice={current} />}
          {tab === "Models" && <ModelsPanel voice={current} />}
          {tab === "Preview" && <PreviewPanel voice={current} />}
          {tab === "Audit" && <AuditPanel voice={current} />}
        </>
      )}
    </>
  );
}

function RegisterVoice({ onDone }: { onDone: (id: string) => void }) {
  const { token } = useAuth();
  const [name, setName] = useState("");
  const [holder, setHolder] = useState("");
  const [locale, setLocale] = useState("en-NG");
  const [msg, setMsg] = useState("");
  const submit = async (e: React.FormEvent) => {
    e.preventDefault();
    const r = await adminApi<{ voice: { id: string } }>("/admin/minister-voices", token, {
      method: "POST",
      body: { name, displayName: name, rightsHolder: holder, language: "en", locale },
    });
    setMsg(r.ok ? "Registered as PENDING. Record its rights terms next." : r.message);
    if (r.ok) {
      setName("");
      setHolder("");
      onDone(r.data.voice.id);
    }
  };
  return (
    <form className="vs-section" onSubmit={submit} aria-label="Register a minister voice">
      <h4>Register a voice</h4>
      <div className="vs-grid">
        <label className="vs-field"><span>Minister name</span>
          <input className="adm-input" value={name} onChange={(e) => setName(e.target.value)} required autoComplete="off" /></label>
        <label className="vs-field"><span>Rights holder <em>(legal name)</em></span>
          <input className="adm-input" value={holder} onChange={(e) => setHolder(e.target.value)} required autoComplete="off" /></label>
        <label className="vs-field"><span>Language</span>
          <select className="adm-input" value={locale} onChange={(e) => setLocale(e.target.value)}>
            <option value="en-NG">English (Nigeria)</option>
            <option value="en-NG-PIDGIN">Nigerian Pidgin</option>
            <option value="en">English</option>
          </select></label>
        <div className="vs-actions"><button className="btn btn-primary btn-sm" type="submit">Register voice</button></div>
      </div>
      {msg && <p className="vs-msg">{msg}</p>}
    </form>
  );
}

/* ------------------------------------------------------------ rights */

function RightsPanel({ voice, onChange }: { voice: MinisterVoice; onChange: () => void }) {
  const { token } = useAuth();
  const g = useAdminResource<GrantView>(`/admin/voices/${voice.id}/grant`);
  const [caps, setCaps] = useState<Record<string, boolean>>({});
  const [holder, setHolder] = useState("");
  const [expires, setExpires] = useState("");
  const [post, setPost] = useState("unpublish");
  const [attest, setAttest] = useState(false);
  const [reason, setReason] = useState("");
  const [msg, setMsg] = useState("");

  useEffect(() => {
    if (g.data?.grant) {
      setCaps(g.data.grant.capabilities || {});
      setHolder(g.data.grant.rightsHolder || "");
      setExpires(g.data.grant.expiresAt ? g.data.grant.expiresAt.slice(0, 10) : "");
      setPost(g.data.grant.postTermination || "unpublish");
    }
  }, [g.data]);

  const refresh = () => { g.reload(); onChange(); };

  const saveTerms = async () => {
    const r = await adminApi(`/admin/voices/${voice.id}/grant`, token, {
      method: "PUT",
      body: { rightsHolder: holder, capabilities: caps, attestation: attest, postTermination: post,
        expiresAt: expires ? new Date(expires + "T23:59:59Z").toISOString() : null },
    });
    setMsg(r.ok ? "Terms saved. A new grant version was recorded." : r.message);
    if (r.ok) { setAttest(false); refresh(); }
  };

  const transition = async (action: string) => {
    const r = await adminApi(`/admin/voices/${voice.id}/${action}`, token, { method: "POST", body: { reason } });
    setMsg(r.ok ? `Rights status: ${action}.` : r.message);
    if (r.ok) { setReason(""); refresh(); }
  };



  if (g.loading) return <div className="adm-note">Loading rights…</div>;
  if (g.error) return <div className="adm-note error">{g.error}</div>;
  const data = g.data!;
  const groups = groupCapabilities(data.allCapabilities || []);
  const setGroup = (list: string[], on: boolean) => setCaps({ ...caps, ...Object.fromEntries(list.map((c) => [c, on])) });
  return (
    <>
      {msg && <div className="adm-note">{msg}</div>}
      <div className="adm-split">
        <section className="adm-card">
          <div className="adm-card-head"><h3>Status</h3>{statusPill(data.effectiveStatus)}</div>
          <div className="vs-facts">
            <div className="vs-fact"><small>Grant version</small><b>{data.grant?.version ?? 0}</b></div>
            <div className="vs-fact"><small>After termination</small><b>{data.existingAssetPolicy}</b></div>
          </div>
          <div className="vs-section">
            <h4>Change status</h4>
            <label className="vs-field"><span>Reason <em>(required except for review and approve)</em></span>
              <input className="adm-input" value={reason} onChange={(e) => setReason(e.target.value)} autoComplete="off" /></label>
            <div className="vs-actions">
              <button type="button" className="btn btn-primary btn-sm" onClick={() => transition("approve")}>Approve</button>
              <button type="button" className="btn btn-ghost btn-sm" onClick={() => transition("review")}>Send to review</button>
              <button type="button" className="btn btn-ghost btn-sm" onClick={() => transition("restrict")}>Restrict</button>
              <button type="button" className="btn btn-ghost btn-sm" onClick={() => transition("suspend")}>Suspend</button>
              <span className="spacer" />
              <button type="button" className="btn btn-ghost btn-sm" onClick={() => {
                if (window.confirm("Revocation is permanent and stops all generation, streaming, intake and training for this voice. Continue?")) void transition("revoke");
              }}>Revoke</button>
            </div>
          </div>
          <div className="vs-section">
            <h4>What these terms allow right now</h4>
            <ul className="vs-eval">
              {Object.entries(data.evaluation || {}).map(([k, d]) => (
                <li key={k}>
                  <span>{k.replace(":", " · ").replace(/_/g, " ")}</span>
                  {d.allowed
                    ? <span className="vs-tag ok">Allowed</span>
                    : <span className="vs-tag no" title={d.detail || d.missing?.join(", ")}>{(d.missing?.join(", ") || d.reason || "not allowed").replace(/_/g, " ")}</span>}
                </li>
              ))}
            </ul>
          </div>
        </section>

        <section className="adm-card">
          <div className="adm-card-head"><h3>Rights terms</h3></div>
          <div className="vs-form">
            <div className="vs-grid two">
              <label className="vs-field wide"><span>Rights holder</span>
                <input className="adm-input" value={holder} onChange={(e) => setHolder(e.target.value)} autoComplete="off" /></label>
              <label className="vs-field"><span>Expires <em>(optional)</em></span>
                <input className="adm-input" type="date" value={expires} onChange={(e) => setExpires(e.target.value)} /></label>
              <label className="vs-field"><span>On termination</span>
                <select className="adm-input" value={post} onChange={(e) => setPost(e.target.value)}>
                  {["retain", "archive", "unpublish", "delete"].map((p) => <option key={p}>{p}</option>)}
                </select></label>
            </div>
            <div className="vs-section">
              <h4>What the signed document permits</h4>
              {groups.map(([label, list]) => (
                <div key={label} className="vs-capgroup">
                  <header>
                    <b>{label}</b>
                    <button type="button" onClick={() => setGroup(list, !list.every((c) => caps[c]))}>
                      {list.every((c) => caps[c]) ? "Clear" : "Select all"}
                    </button>
                  </header>
                  <div className="vs-caps">
                    {list.map((c) => (
                      <label key={c} className="vs-cap">
                        <input type="checkbox" checked={!!caps[c]} onChange={(e) => setCaps({ ...caps, [c]: e.target.checked })} />
                        <span>{capLabel(c)}</span>
                      </label>
                    ))}
                  </div>
                </div>
              ))}
            </div>
            <label className="vs-attest">
              <input type="checkbox" checked={attest} onChange={(e) => setAttest(e.target.checked)} />
              <span>I confirm these terms match the signed rights document on file.</span>
            </label>
            <div className="vs-actions">
              <button type="button" className="btn btn-primary btn-sm" disabled={!attest} onClick={saveTerms}>Save terms</button>
              {!attest && <span className="vs-msg">Tick the confirmation to save.</span>}
            </div>
          </div>

          <RightsDocumentUpload voice={voice} />
        </section>
      </div>
    </>
  );
}

/** Files a signed rights document: the file goes to private storage, the
 *  server computes its SHA-256 and records it against the voice. */
function RightsDocumentUpload({ voice }: { voice: MinisterVoice }) {
  const docs = useAdminResource<{ documents?: { id: string; title: string; documentType: string; sha256: string; createdAt: string }[] }>(`/admin/voices/${voice.id}/rights-documents`);
  const { cfg } = useMediaConfig();
  const rule = cfg?.rules.find((r) => r.purpose === "rights_document");
  const queue = useUploadQueue(`?purpose=rights_document&voiceId=${encodeURIComponent(voice.id)}&status=active`);
  const reloadQueue = queue.reload;
  const engine = useUploadEngine(2, useCallback(() => { void reloadQueue(); }, [reloadQueue]));
  const [file, setFile] = useState<File | null>(null);
  const [fileErr, setFileErr] = useState("");
  const [title, setTitle] = useState("");
  const [type, setType] = useState("voice_license");
  const busy = queue.uploads.length;
  useEffect(() => { docs.reload(); }, [busy]); // eslint-disable-line react-hooks/exhaustive-deps
  const submit = () => {
    if (!file || fileErr || !title.trim()) return;
    engine.start(file, "rights_document", { title, documentType: type }, voice.id);
    setFile(null);
    setTitle("");
  };
  const list = docs.data?.documents || [];
  return (
    <div className="vs-section">
      <h4>Rights documents</h4>
      {list.length > 0 ? (
        <ul className="vs-eval">
          {list.map((d) => (
            <li key={d.id}>
              <span><b>{d.title}</b> <code>{d.documentType.replace(/_/g, " ")} · {d.createdAt.slice(0, 10)}</code></span>
              <code title={d.sha256}>SHA-256 {d.sha256.slice(0, 10)}…</code>
            </li>
          ))}
        </ul>
      ) : (
        <p className="vs-hint">No documents on file yet. Recordings can only be registered against a filed document.</p>
      )}
      <Dropzone rule={rule} file={file} onFile={(f, err) => { setFile(f); setFileErr(err); if (f && !title) setTitle(f.name.replace(/\.[^.]+$/, "")); }} />
      {fileErr && <div className="adm-note error">{fileErr}</div>}
      <div className="vs-grid two">
        <label className="vs-field"><span>Title</span>
          <input className="adm-input" value={title} onChange={(e) => setTitle(e.target.value)} autoComplete="off" /></label>
        <label className="vs-field"><span>Document type</span>
          <select className="adm-input" value={type} onChange={(e) => setType(e.target.value)}>
            <option value="voice_license">Voice licence</option>
            <option value="recording_release">Recording release</option>
            <option value="amendment">Amendment</option>
            <option value="termination">Termination</option>
          </select></label>
      </div>
      <div className="vs-actions">
        <button type="button" className="btn btn-ghost btn-sm" onClick={submit} disabled={!file || !!fileErr || !title.trim()}>File document</button>
      </div>
      <LocalTasks engine={engine} />
      {queue.uploads.length > 0 && <UploadQueue uploads={queue.uploads} onChange={() => void queue.reload()} />}
    </div>
  );
}

/** Rights capabilities, grouped the way a licence reads. Anything the server
 *  adds later lands in "Other" rather than disappearing. */
const CAP_GROUPS: [string, string[]][] = [
  ["Recordings", ["can_record", "can_store_recordings", "can_process_recordings", "can_extract_voice", "can_create_embedding"]],
  ["Models", ["can_clone", "can_train", "can_fine_tune", "can_store_model_checkpoints", "can_create_derivative_models", "can_use_third_party_infrastructure"]],
  ["Output", ["can_generate", "can_use_user_submitted_text", "can_stream", "can_download", "can_distribute", "can_commercialize"]],
  ["Where it may be used", ["can_use_in_bible_audio", "can_use_in_confessions", "can_use_in_prayers", "can_use_in_reflections", "can_use_in_marketing", "can_use_for_research"]],
  ["After termination", ["can_retain_after_termination"]],
];

function groupCapabilities(all: string[]): [string, string[]][] {
  const seen = new Set<string>();
  const out: [string, string[]][] = [];
  for (const [label, list] of CAP_GROUPS) {
    const present = list.filter((c) => all.includes(c));
    present.forEach((c) => seen.add(c));
    if (present.length) out.push([label, present]);
  }
  const rest = all.filter((c) => !seen.has(c));
  if (rest.length) out.push(["Other", rest]);
  return out;
}

function capLabel(c: string): string {
  const t = c.replace(/^can_/, "").replace(/_/g, " ");
  return t.charAt(0).toUpperCase() + t.slice(1);
}

/* ------------------------------------------------------------ recordings */

function RecordingsPanel({ voice }: { voice: MinisterVoice }) {
  const { token } = useAuth();
  const recs = useAdminResource<{ recordings: Recording[] }>(`/admin/voices/${voice.id}/recordings`);
  const docs = useAdminResource<{ documents?: { id: string; title: string; documentType?: string }[] }>(`/admin/voices/${voice.id}/rights-documents`);
  const { cfg, error: cfgError } = useMediaConfig();
  const rule = cfg?.rules.find((r) => r.purpose === "voice_recording");
  const queue = useUploadQueue(`?purpose=voice_recording&voiceId=${encodeURIComponent(voice.id)}`);
  const reloadQueue = queue.reload;
  const engine = useUploadEngine(cfg?.maxParallel || 4, useCallback(() => { void reloadQueue(); }, [reloadQueue]));
  const [msg, setMsg] = useState("");
  const [file, setFile] = useState<File | null>(null);
  const [fileErr, setFileErr] = useState("");
  const blank = { title: "", rightsDocumentId: "", sourceType: "studio_session", recordingDate: "", sourceUrl: "", speaker: "",
    processingPermission: true, trainingAllowed: false, sourceAttestation: false };
  const [form, setForm] = useState(blank);
  const set = (p: Partial<typeof blank>) => setForm((f) => ({ ...f, ...p }));
  const docList = docs.data?.documents || [];

  // A recording registered by the queue shows up in the table below.
  const readyCount = queue.uploads.filter((u) => u.status === "ready").length;
  useEffect(() => { recs.reload(); }, [readyCount]); // eslint-disable-line react-hooks/exhaustive-deps

  const submit = (e: React.FormEvent) => {
    e.preventDefault();
    if (!file || fileErr) return;
    engine.start(file, "voice_recording", {
      title: form.title, rightsDocumentId: form.rightsDocumentId, sourceType: form.sourceType, recordingDate: form.recordingDate,
      sourceUrl: form.sourceUrl, speaker: form.speaker, language: voice.language || "en",
      processingPermission: String(form.processingPermission), trainingAllowed: String(form.trainingAllowed),
      sourceAttestation: String(form.sourceAttestation),
    }, voice.id);
    setFile(null);
    setForm(blank);
    setMsg("");
  };

  const reingest = async (id: string) => {
    const r = await adminApi(`/admin/recordings/${id}/ingest`, token, { method: "POST" });
    setMsg(r.ok ? "Re-ingestion queued. Human review decisions are kept." : r.message);
    recs.reload();
  };

  const ready = !!file && !fileErr && !!form.title.trim() && !!form.rightsDocumentId.trim() && form.sourceAttestation;
  return (
    <>
      {msg && <div className="adm-note">{msg}</div>}
      {cfgError && <div className="adm-note error">{cfgError}</div>}
      <section className="adm-card">
        <div className="adm-card-head"><h3>Upload a licensed recording or media</h3></div>
        <p className="vs-hint">
          Studio WAV or FLAC gives the cleanest voice. Existing media from the minister or their team also works: sermon videos,
          podcast episodes or broadcast files. The audio track is extracted, split into clips and checked against the voice&apos;s
          reference clip, so other speakers, choirs and congregation are flagged before review. The file must come from the rights
          holder: their originals, or their own export (for example from YouTube Studio). Never upload a copy someone else
          downloaded from a platform.
        </p>
        <ModeNote cfg={cfg} />
        <form className="vs-form" onSubmit={submit} aria-label="Upload a licensed recording">
          <Dropzone rule={rule} file={file} onFile={(f, err) => { setFile(f); setFileErr(err); if (f && !form.title) set({ title: f.name.replace(/\.[^.]+$/, "") }); }} />
          {fileErr && <div className="adm-note error">{fileErr}</div>}
          <div className="vs-grid two">
            <label className="vs-field"><span>Title</span>
              <input className="adm-input" value={form.title} onChange={(e) => set({ title: e.target.value })} required autoComplete="off" /></label>
            <label className="vs-field"><span>Rights document</span>
              {docList.length > 0 ? (
                <select className="adm-input" value={form.rightsDocumentId} onChange={(e) => set({ rightsDocumentId: e.target.value })} required>
                  <option value="">Choose the document that covers this file…</option>
                  {docList.map((d) => <option key={d.id} value={d.id}>{d.title} ({d.id.slice(0, 12)})</option>)}
                </select>
              ) : (
                <input className="adm-input" value={form.rightsDocumentId} onChange={(e) => set({ rightsDocumentId: e.target.value })}
                  placeholder="File one on the Rights tab first" required autoComplete="off" />
              )}</label>
            <label className="vs-field"><span>Source</span>
              <select className="adm-input" value={form.sourceType} onChange={(e) => set({ sourceType: e.target.value })}>
                <option value="studio_session">Studio session</option>
                <option value="upload">Supplied by the rights holder</option>
                <option value="authorized_archive">Authorised archive</option>
              </select></label>
            <label className="vs-field"><span>Recording date <em>(optional)</em></span>
              <input className="adm-input" type="date" value={form.recordingDate} onChange={(e) => set({ recordingDate: e.target.value })} /></label>
            <label className="vs-field"><span>Speaker <em>(optional)</em></span>
              <input className="adm-input" value={form.speaker} onChange={(e) => set({ speaker: e.target.value })} autoComplete="off" /></label>
            <label className="vs-field"><span>Source URL <em>(provenance only, never downloaded)</em></span>
              <input className="adm-input" value={form.sourceUrl} onChange={(e) => set({ sourceUrl: e.target.value })} autoComplete="off" /></label>
          </div>
          <div className="vs-actions">
            <label className="vs-check"><input type="checkbox" checked={form.processingPermission} onChange={(e) => set({ processingPermission: e.target.checked })} /><span>Processing permitted</span></label>
            <label className="vs-check"><input type="checkbox" checked={form.trainingAllowed} onChange={(e) => set({ trainingAllowed: e.target.checked })} /><span>Training permitted</span></label>
          </div>
          <label className="vs-attest">
            <input type="checkbox" checked={form.sourceAttestation} onChange={(e) => set({ sourceAttestation: e.target.checked })} />
            <span>This file was supplied by or for the rights holder under the rights document above. It was not downloaded from a platform by anyone else.</span>
          </label>
          <div className="vs-actions">
            <button className="btn btn-primary btn-sm" type="submit" disabled={!ready || cfg?.mode === "unavailable"}>Upload</button>
            {!ready && <span className="vs-msg">Choose a file, add a title and rights document, and confirm where it came from.</span>}
          </div>
        </form>
      </section>

      <section className="adm-card">
        <div className="adm-card-head"><h3>Upload queue</h3><button className="btn btn-ghost btn-sm" onClick={() => queue.reload()}>Refresh</button></div>
        <p className="vs-hint">Each file is verified (size, SHA-256, file signature), inspected, given a loudness-normalised listening copy, then registered as a recording and handed to the feeder engine for digestion.</p>
        {queue.error && <div className="adm-note error">{queue.error}</div>}
        <LocalTasks engine={engine} />
        {queue.loaded && <UploadQueue uploads={queue.uploads} onChange={() => void queue.reload()} emptyText="No uploads for this voice yet." />}
      </section>
      <section className="adm-card">
        <div className="adm-card-head"><h3>Recordings</h3><button className="btn btn-ghost btn-sm" onClick={() => recs.reload()}>Refresh</button></div>
        {recs.error && <div className="adm-note error">{recs.error}</div>}
        <div className="adm-table-wrap">
          <table className="adm-table">
            <thead><tr><th>Title</th><th>Status</th><th>Duration</th><th>Permissions</th><th>Pipeline</th><th /></tr></thead>
            <tbody>
              {(recs.data?.recordings || []).map((r) => (
                <tr key={r.id}>
                  <td><b>{r.title}</b><small>{r.sourceType} · {r.createdAt.slice(0, 10)}</small></td>
                  <td>{statusPill(r.status)}{r.error && <small>{r.error}</small>}</td>
                  <td>{r.durationMs ? fmtSecs(r.durationMs) : "—"}</td>
                  <td><small>{r.processingPermission ? "process" : "no processing"} · {r.trainingAllowed ? "train" : "no training"}</small></td>
                  <td><small>{r.report ? `VAD ${String(r.report.vad)} · ASR ${String(r.report.asr)} · speaker ${String(r.report.speaker_check)}` : "—"}
                    {r.report?.source_media ? <><br />Lossy media source ({String((r.report.source_media as { container?: string }).container)}): prefer an original master if one exists.</> : null}
                    {r.report?.speaker_check_note ? <><br />{String(r.report.speaker_check_note)}</> : null}</small></td>
                  <td>{r.processingPermission && <button className="btn btn-ghost btn-sm" onClick={() => reingest(r.id)}>Re-ingest</button>}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      </section>
    </>
  );
}

/* ------------------------------------------------------------ review */

function ReviewPanel({ voice }: { voice: MinisterVoice }) {
  const { token } = useAuth();
  const [filter, setFilter] = useState("pending");
  const segs = useAdminResource<{ segments: Segment[] }>(`/admin/voices/${voice.id}/segments?status=${filter}`);
  const [draft, setDraft] = useState<Record<string, { text: string; style: string; reason: string }>>({});
  const [msg, setMsg] = useState("");

  const d = (s: Segment) => draft[s.id] || { text: s.verifiedTranscript || s.rawTranscript || "", style: s.style || "", reason: "" };

  const review = async (s: Segment, approve: boolean) => {
    const v = d(s);
    const r = await adminApi(`/admin/segments/${s.id}/review`, token, {
      method: "POST", body: { approve, verifiedTranscript: v.text, style: v.style, reason: v.reason },
    });
    setMsg(r.ok ? (approve ? "Approved with verified transcript." : "Rejected.") : r.message);
    if (r.ok) segs.reload();
  };

  return (
    <>
      {msg && <div className="adm-note">{msg}</div>}
      <section className="adm-card">
        <div className="adm-card-head">
          <h3>Segment review</h3>
          <div className="adm-chips">
            {["pending", "approved", "rejected"].map((f) => (
              <button key={f} className={`adm-chip ${filter === f ? "on" : ""}`} onClick={() => setFilter(f)}>{f}</button>
            ))}
          </div>
        </div>
        <p className="small">
          Listen to every clip. Confirm it is the licensed minister, then type or correct the exact words. The ASR draft is only a
          starting point: nothing enters a dataset without a transcript a human has verified. Speaker scores are a heuristic.
        </p>
        {segs.error && <div className="adm-note error">{segs.error}</div>}
        {!segs.loading && (segs.data?.segments || []).length === 0 && <p className="small">Nothing here.</p>}
        {(segs.data?.segments || []).map((s) => {
          const v = d(s);
          const set = (patch: Partial<typeof v>) => setDraft({ ...draft, [s.id]: { ...v, ...patch } });
          return (
            <div key={s.id} className="vs-clip">
              <div className="vs-meta">
                {s.audioUrl ? <audio controls preload="none" src={s.audioUrl} /> : <span>No audio link</span>}
                <span>{fmtSecs(s.endMs - s.startMs)} · quality {pct(s.quality)} · SNR {s.snrDb?.toFixed(1) ?? "—"} dB · speaker {pct(s.speakerConfidence)} · ASR {pct(s.asrConfidence)}</span>
                {(s.flags || []).map((f) => <span key={f} className="vs-tag err">{f.replace(/_/g, " ")}</span>)}
                {statusPill(s.status)}
              </div>
              <label className="vs-field"><span>Verified transcript</span>
                <textarea className="adm-input" rows={2} value={v.text} onChange={(e) => set({ text: e.target.value })} /></label>
              <div className="vs-grid">
                <label className="vs-field"><span>Style</span>
                  <select className="adm-input" value={v.style} onChange={(e) => set({ style: e.target.value })}>
                    <option value="">Choose…</option>
                    {STYLES.map((st) => <option key={st}>{st}</option>)}
                  </select></label>
                <label className="vs-field"><span>Reject reason <em>(to reject)</em></span>
                  <input className="adm-input" value={v.reason} onChange={(e) => set({ reason: e.target.value })} autoComplete="off" /></label>
                <div className="vs-actions">
                  <button className="btn btn-primary btn-sm" disabled={!v.text.trim()} onClick={() => review(s, true)}>Approve</button>
                  <button className="btn btn-ghost btn-sm" disabled={!v.reason.trim()} onClick={() => review(s, false)}>Reject</button>
                </div>
              </div>
            </div>
          );
        })}
      </section>
    </>
  );
}

/* ------------------------------------------------------------ datasets */

function DatasetsPanel({ voice }: { voice: MinisterVoice }) {
  const { token } = useAuth();
  const ds = useAdminResource<{ datasets: Dataset[] }>(`/admin/voices/${voice.id}/datasets`);
  const [msg, setMsg] = useState("");
  const freeze = async () => {
    const r = await adminApi<{ dataset: Dataset }>(`/admin/voices/${voice.id}/datasets`, token, { method: "POST" });
    setMsg(r.ok ? `Frozen ${r.data.dataset.datasetVersion}: ${r.data.dataset.totalSegments} segments.` : r.message);
    if (r.ok) ds.reload();
  };
  return (
    <>
      {msg && <div className="adm-note">{msg}</div>}
      <section className="adm-card">
        <div className="adm-card-head">
          <h3>Dataset versions</h3>
          <button className="btn btn-primary btn-sm" onClick={freeze}>Freeze approved segments</button>
        </div>
        <p className="small">A frozen dataset is immutable and hashed. Only approved segments from recordings whose licence permits training are included. The split is deterministic, so test clips never leak into training.</p>
        <div className="adm-table-wrap">
          <table className="adm-table">
            <thead><tr><th>Version</th><th>Segments</th><th>Usable audio</th><th>Avg quality</th><th>Held out</th><th>Manifest</th></tr></thead>
            <tbody>
              {(ds.data?.datasets || []).map((d) => (
                <tr key={d.id}>
                  <td><b>{d.datasetVersion}</b><small>{d.createdAt.slice(0, 10)}</small></td>
                  <td>{d.totalSegments}</td>
                  <td>{Math.round(d.usableSeconds / 60)} min</td>
                  <td>{pct(d.avgQuality)}</td>
                  <td>{d.testSegments} test</td>
                  <td><code className="adm-code">{d.manifestSha256.slice(0, 12)}…</code></td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      </section>
    </>
  );
}

/* ------------------------------------------------------------ training */

function TrainingPanel({ voice }: { voice: MinisterVoice }) {
  const { token } = useAuth();
  const runs = useAdminResource<{ runs: TrainingRun[] }>(`/admin/voices/${voice.id}/training-runs`);
  const ds = useAdminResource<{ datasets: Dataset[] }>(`/admin/voices/${voice.id}/datasets`);
  const [form, setForm] = useState({ datasetId: "", engine: "gpt_sovits", baseModel: "", justification: "", override: false, hyperparameters: "{}" });
  const [msg, setMsg] = useState("");

  useEffect(() => {
    const t = setInterval(() => {
      if ((runs.data?.runs || []).some((r) => r.status === "RUNNING" || r.status === "QUEUED")) runs.reload();
    }, 10000);
    return () => clearInterval(t);
  }, [runs]);

  const submit = async () => {
    let hp: unknown;
    try { hp = JSON.parse(form.hyperparameters || "{}"); } catch { setMsg("Hyperparameters must be valid JSON."); return; }
    const r = await adminApi(`/admin/voices/${voice.id}/training-runs`, token, { method: "POST", body: { ...form, hyperparameters: hp } });
    setMsg(r.ok ? "Run queued. Its result becomes a candidate model; it is never promoted automatically." : r.message);
    if (r.ok) runs.reload();
  };
  const cancel = async (id: string) => {
    const r = await adminApi(`/admin/training-runs/${id}/cancel`, token, { method: "POST" });
    setMsg(r.ok ? "Run cancelled." : r.message);
    runs.reload();
  };

  return (
    <>
      {msg && <div className="adm-note">{msg}</div>}
      <section className="adm-card">
        <div className="adm-card-head"><h3>Request fine-tuning</h3></div>
        <p className="small">Zero-shot comes first. A run needs an evaluated zero-shot baseline and a written justification. If zero-shot already meets the configured bar, you must explicitly override.</p>
        <div className="vs-form">
          <div className="vs-grid">
            <label className="vs-field"><span>Dataset</span>
              <select className="adm-input" value={form.datasetId} onChange={(e) => setForm({ ...form, datasetId: e.target.value })}>
                <option value="">Choose a frozen dataset…</option>
                {(ds.data?.datasets || []).map((d) => <option key={d.id} value={d.id}>{d.datasetVersion} ({Math.round(d.usableSeconds / 60)} min)</option>)}
              </select></label>
            <label className="vs-field"><span>Engine</span>
              <select className="adm-input" value={form.engine} onChange={(e) => setForm({ ...form, engine: e.target.value })}>
                <option value="gpt_sovits">GPT-SoVITS</option>
                <option value="cosyvoice">CosyVoice</option>
              </select></label>
            <label className="vs-field"><span>Base model</span>
              <input className="adm-input" value={form.baseModel} onChange={(e) => setForm({ ...form, baseModel: e.target.value })} autoComplete="off" /></label>
          </div>
          <label className="vs-field"><span>Justification <em>(what does zero-shot get wrong?)</em></span>
            <textarea className="adm-input" rows={3} value={form.justification} onChange={(e) => setForm({ ...form, justification: e.target.value })} /></label>
          <label className="vs-field"><span>Hyperparameters <em>(JSON, for example {"{"}&quot;epochs&quot;: 8{"}"})</em></span>
            <textarea className="adm-input" rows={2} value={form.hyperparameters} onChange={(e) => setForm({ ...form, hyperparameters: e.target.value })} spellCheck={false} /></label>
          <label className="vs-check"><input type="checkbox" checked={form.override} onChange={(e) => setForm({ ...form, override: e.target.checked })} /><span>Override “zero-shot is sufficient”</span></label>
          <div className="vs-actions">
            <button className="btn btn-primary btn-sm" disabled={!form.datasetId || !form.baseModel || !form.justification.trim()} onClick={submit}>Queue run</button>
          </div>
        </div>
      </section>
      <section className="adm-card">
        <div className="adm-card-head"><h3>Runs</h3><button className="btn btn-ghost btn-sm" onClick={() => runs.reload()}>Refresh</button></div>
        <div className="adm-table-wrap">
          <table className="adm-table">
            <thead><tr><th>Run</th><th>Status</th><th>Progress</th><th>Loss</th><th>Baseline</th><th>Candidate</th><th /></tr></thead>
            <tbody>
              {(runs.data?.runs || []).map((r) => (
                <tr key={r.id}>
                  <td><b>{r.engine} · {r.datasetVersion}</b><small>{r.justification}</small></td>
                  <td>{statusPill(r.status)}{r.error && <small>{r.error}</small>}</td>
                  <td>{pct(r.progress)}</td>
                  <td>{r.finalLoss?.toFixed(3) ?? "—"}</td>
                  <td>{r.baselineScore?.toFixed(3) ?? "—"}</td>
                  <td><small>{r.modelId || "—"}</small></td>
                  <td>{(r.status === "QUEUED" || r.status === "RUNNING") && <button className="btn btn-ghost btn-sm" onClick={() => cancel(r.id)}>Cancel</button>}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      </section>
    </>
  );
}

/* ------------------------------------------------------------ models */

function ModelsPanel({ voice }: { voice: MinisterVoice }) {
  const { token } = useAuth();
  const models = useAdminResource<{ models: Model[] }>(`/admin/voices/${voice.id}/models`);
  const [msg, setMsg] = useState("");
  const promote = async (m: Model) => {
    if (!window.confirm(`Promote ${m.model_version} to production for ${voice.displayName}? The current production model is retired and stays available for rollback.`)) return;
    const r = await adminApi(`/admin/voices/${voice.id}/models/${m.id}/promote`, token, { method: "POST" });
    setMsg(r.ok ? "Promoted." : r.message);
    models.reload();
  };
  const rollback = async () => {
    const r = await adminApi(`/admin/voices/${voice.id}/rollback`, token, { method: "POST" });
    setMsg(r.ok ? "Rolled back." : r.message);
    models.reload();
  };
  return (
    <>
      {msg && <div className="adm-note">{msg}</div>}
      <section className="adm-card">
        <div className="adm-card-head"><h3>Model versions</h3><button className="btn btn-ghost btn-sm" onClick={rollback}>Roll back production</button></div>
        <p className="small">ICF_VOICE_SCORE is an internal comparative composite, not an industry similarity percentage. Promotion requires a passing gate (golden set, blind evaluation, human approval), a reviewed engine licence, and current rights.</p>
        <div className="adm-table-wrap">
          <table className="adm-table">
            <thead><tr><th>Version</th><th>Engine</th><th>Mode</th><th>Status</th><th>ICF score</th><th>Licence</th><th /></tr></thead>
            <tbody>
              {(models.data?.models || []).map((m) => (
                <tr key={m.id}>
                  <td><b>{m.model_version}</b><small>{m.dataset_version || ""}</small></td>
                  <td>{m.engine} {m.engine_version}</td>
                  <td>{m.mode}</td>
                  <td>{statusPill(m.status)}</td>
                  <td>{m.icf_voice_score ? m.icf_voice_score.toFixed(3) : "—"}</td>
                  <td>{m.license_reviewed ? "reviewed" : <span className="adm-pill red">not reviewed</span>}</td>
                  <td>{(m.status === "approved" || m.status === "retired") && <button className="btn btn-primary btn-sm" onClick={() => promote(m)}>Promote</button>}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      </section>
    </>
  );
}

/* ------------------------------------------------------------ preview (streaming) */

/** Plays the /voices/stream WAV body as it arrives, using Web Audio. The
 *  response is a 44-byte WAV header followed by 16-bit mono PCM. Each chunk is
 *  scheduled back to back, so playback starts before synthesis finishes. */
async function playStream(res: Response, onStart: () => void, signal: AbortSignal): Promise<void> {
  const reader = res.body!.getReader();
  const ctx = new AudioContext();
  signal.addEventListener("abort", () => { void ctx.close(); });
  let header = new Uint8Array(0);
  let rate = 0;
  let carry: Uint8Array | null = null;
  let at = ctx.currentTime + 0.15;
  let started = false;
  for (;;) {
    const { value, done } = await reader.read();
    if (done || signal.aborted) break;
    let bytes: Uint8Array = value;
    if (rate === 0) {
      const merged = new Uint8Array(header.length + bytes.length);
      merged.set(header);
      merged.set(bytes, header.length);
      if (merged.length < 44) { header = merged; continue; }
      rate = new DataView(merged.buffer).getUint32(24, true);
      bytes = merged.slice(44);
    }
    if (carry) {
      const m = new Uint8Array(carry.length + bytes.length);
      m.set(carry);
      m.set(bytes, carry.length);
      bytes = m;
      carry = null;
    }
    if (bytes.length % 2) { carry = bytes.slice(-1); bytes = bytes.slice(0, -1); }
    if (bytes.length === 0) continue;
    const pcm = new Int16Array(bytes.buffer, bytes.byteOffset, bytes.length / 2);
    const buf = ctx.createBuffer(1, pcm.length, rate);
    const ch = buf.getChannelData(0);
    for (let i = 0; i < pcm.length; i++) ch[i] = pcm[i] / 32768;
    const src = ctx.createBufferSource();
    src.buffer = buf;
    src.connect(ctx.destination);
    at = Math.max(at, ctx.currentTime);
    src.start(at);
    at += buf.duration;
    if (!started) { started = true; onStart(); }
  }
}

function PreviewPanel({ voice }: { voice: MinisterVoice }) {
  const { token } = useAuth();
  const [text, setText] = useState("Grace and peace to you. Be still, and know that He is God.");
  const [style, setStyle] = useState("reflection");
  const [state, setState] = useState("");
  const [rendered, setRendered] = useState<RenderedAudio | null>(null);
  const abort = useRef<AbortController | null>(null);

  /** Queue a real (cached, mastered, encoded) render and poll until done. */
  const renderMastered = async () => {
    setRendered(null);
    setState("Queued…");
    const headers = { "content-type": "application/json", authorization: `Bearer ${token}` };
    const res = await fetch("/api/v1/voices/generate", { method: "POST", headers,
      body: JSON.stringify({ voiceId: voice.id, text, style, purpose: "reflection" }) });
    const data = (await res.json().catch(() => ({}))) as { error?: string; generation?: { generationId: string; status: string } } & RenderedAudio;
    if (!res.ok || !data.generation) { setState(data.error || `Refused (${res.status}).`); return; }
    const id = data.generation.generationId;
    for (let i = 0; i < 60; i++) {
      const j = (await (await fetch(`/api/v1/audio/jobs/${id}`, { headers })).json()) as typeof data;
      const st = j.generation?.status || "";
      if (st === "COMPLETED") {
        // Encodings are derived just after completion; give them a moment.
        if (!j.variants && i < 58) { await new Promise((r) => setTimeout(r, 700)); continue; }
        setRendered(j); setState(""); return;
      }
      if (st === "FAILED" || st === "CANCELLED") { setState(`Render ${st.toLowerCase()}.`); return; }
      setState(`${st.toLowerCase()}…`);
      await new Promise((r) => setTimeout(r, 1000));
    }
    setState("Still rendering; check the job later.");
  };

  const stop = useCallback(() => { abort.current?.abort(); abort.current = null; setState("Stopped."); }, []);
  useEffect(() => () => abort.current?.abort(), []);

  const play = async () => {
    abort.current?.abort();
    const ac = new AbortController();
    abort.current = ac;
    setState("Requesting…");
    const t0 = performance.now();
    try {
      const res = await fetch("/api/voices/stream", {
        method: "POST", signal: ac.signal,
        headers: { "content-type": "application/json", authorization: `Bearer ${token}` },
        body: JSON.stringify({ voiceId: voice.id, text, style, purpose: "reflection" }),
      });
      if (!res.ok) {
        const data = await res.json().catch(() => ({}));
        setState((data as { error?: string }).error || `Refused (${res.status}).`);
        return;
      }
      await playStream(res, () => setState(`Playing. First audio after ${Math.round(performance.now() - t0)} ms.`), ac.signal);
    } catch {
      if (!ac.signal.aborted) setState("The stream could not be played.");
    }
  };

  return (
    <section className="adm-card">
      <div className="adm-card-head"><h3>Live preview</h3><span className="adm-pill blue">AI-generated · synthetic voice</span></div>
      <p className="small">Text entered here is personal, not a catalog submission. Both actions require permission to generate from user-submitted text. Stream also requires streaming rights and is not cached; Render mastered saves a job only your account can open.</p>
      <div className="vs-form">
      <label className="vs-field"><span>Text to speak</span>
        <textarea className="adm-input" rows={3} value={text} onChange={(e) => setText(e.target.value)} /></label>
      <div className="vs-actions">
        <select className="adm-input" value={style} onChange={(e) => setStyle(e.target.value)} aria-label="Style" style={{ minWidth: 160, width: "auto" }}>
          {STYLES.map((s) => <option key={s}>{s}</option>)}
        </select>
        <button className="btn btn-primary btn-sm" onClick={play}>Stream</button>
        <button className="btn btn-ghost btn-sm" onClick={stop}>Stop</button>
        <button className="btn btn-ghost btn-sm" onClick={renderMastered}>Render mastered</button>
        {state && <span className="vs-msg">{state}</span>}
      </div>
      </div>
      {rendered && <SyntheticPlayer render={rendered} />}
    </section>
  );
}

/* ------------------------------------------------------------ audit */

function AuditPanel({ voice }: { voice: MinisterVoice }) {
  const audit = useAdminResource<{ entries?: AuditEntry[]; audit?: AuditEntry[] }>(`/admin/voices/${voice.id}/audit`);
  const rows = audit.data?.entries || audit.data?.audit || [];
  return (
    <section className="adm-card">
      <div className="adm-card-head"><h3>Rights audit log</h3><button className="btn btn-ghost btn-sm" onClick={() => audit.reload()}>Refresh</button></div>
      {audit.error && <div className="adm-note error">{audit.error}</div>}
      <div className="adm-table-wrap">
        <table className="adm-table">
          <thead><tr><th>When</th><th>Actor</th><th>Action</th><th>Decision</th><th>Detail</th></tr></thead>
          <tbody>
            {rows.map((e) => (
              <tr key={e.id}>
                <td><small>{e.timestamp.slice(0, 19).replace("T", " ")}</small></td>
                <td>{e.actor}</td>
                <td><b>{e.action}</b></td>
                <td>{e.decision}{e.reason && <small>{e.reason}</small>}</td>
                <td><small>{e.detail}</small></td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
    </section>
  );
}
