"use client";
/* Account deletion on the web (GET/POST/DELETE /me/deletion).

   Same flow as the mobile Settings > Delete account screen and the server's
   rules in docs/DELETION_AND_MFA.md:
     - the preview says what is erased and what is kept, before anything happens;
     - the request needs the account password (accounts that only use Google or
       Apple sign-in have none, so the server ignores the field for them) and the
       typed word DELETE;
     - a request signs the account out everywhere, then erases it after the grace
       period; signing in again during that period shows the cancel button here. */
import { useState } from "react";
import { useRouter } from "next/navigation";
import { useAuth } from "@/lib/auth-context";
import { appApi, useApiData, formatDate } from "@/lib/app-api";
import { useToast } from "@/lib/ui";

type DeletionStatus = { deletion_requested: boolean; requested_at?: string; erases_at?: string; deleted: boolean };
type Preview = {
  status: DeletionStatus;
  will_be_deleted: string[];
  will_be_retained: string[];
  grace_period_days: number;
  note: string;
};

const fmtDate = (iso?: string) => formatDate(iso) || "the end of the grace period";

export function DeleteAccount() {
  const auth = useAuth();
  const toast = useToast();
  const router = useRouter();
  const preview = useApiData<Preview>(auth.token, "/me/deletion");
  const [open, setOpen] = useState(false);
  const [password, setPassword] = useState("");
  const [reason, setReason] = useState("");
  const [confirm, setConfirm] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");

  if (!auth.token) return null;
  if (preview.loading) return <p className="small">Loading account status…</p>;
  if (preview.error) return <p className="small" role="alert">{preview.error.message}</p>;
  if (!preview.data) return null;
  const p = preview.data;

  const cancel = async () => {
    setBusy(true);
    const r = await appApi("/me/deletion", { token: auth.token, method: "DELETE" });
    setBusy(false);
    if (!r.ok) { toast(r.message, "error"); return; }
    toast("Deletion cancelled. Your account stays.", "success");
    preview.reload();
  };

  const submit = async (e: React.FormEvent) => {
    e.preventDefault();
    setError("");
    if (confirm.trim() !== "DELETE") { setError("Type DELETE in capitals to confirm."); return; }
    setBusy(true);
    const r = await appApi<{ status: DeletionStatus; message: string }>("/me/deletion", {
      token: auth.token,
      method: "POST",
      body: { password, reason: reason.trim(), confirm: "DELETE" },
    });
    setBusy(false);
    if (!r.ok) {
      setError(r.code === "AUTH_INVALID_CREDENTIALS" ? "That password isn't right." : r.message);
      return;
    }
    toast(`Your account will be deleted on ${fmtDate(r.data.status.erases_at)}. Sign in before then to cancel.`, "success");
    // The server has already revoked every session; leave the member area,
    // then clear this one locally too.
    router.push("/");
    auth.logout();
  };

  if (p.status.deletion_requested) {
    return (
      <div className="form-card" id="delete-account" style={{ maxWidth: 560, marginTop: 16 }} role="status">
        <h3 className="h4">Deletion scheduled</h3>
        <p className="small" style={{ marginTop: 8 }}>
          This account will be permanently deleted on <b>{fmtDate(p.status.erases_at)}</b>. Until then you can keep it.
        </p>
        <button className="btn btn-primary btn-sm" style={{ marginTop: 12 }} onClick={cancel} disabled={busy}>
          {busy ? "Cancelling…" : "Keep my account"}
        </button>
      </div>
    );
  }

  return (
    <div className="form-card" id="delete-account" style={{ maxWidth: 560, marginTop: 16 }}>
      <h3 className="h4">Delete account</h3>
      <p className="small" style={{ marginTop: 8 }}>
        Permanently erases your account after a {p.grace_period_days}-day grace period. Export your data first if you want a copy.
      </p>
      {!open ? (
        <button className="btn btn-ghost btn-sm" style={{ marginTop: 12 }} onClick={() => setOpen(true)}>Delete my account…</button>
      ) : (
        <form onSubmit={submit} style={{ marginTop: 12 }}>
          <p className="small"><b>Deleted:</b></p>
          <ul className="small">{p.will_be_deleted.map((x) => <li key={x}>{x}</li>)}</ul>
          {p.will_be_retained.length > 0 && <>
            <p className="small" style={{ marginTop: 8 }}><b>Kept, without anything that identifies you:</b></p>
            <ul className="small">{p.will_be_retained.map((x) => <li key={x}>{x.includes(": ") ? x.slice(x.indexOf(": ") + 2) : x}</li>)}</ul>
          </>}
          <p className="small" style={{ marginTop: 8 }}>{p.note}</p>
          <div className="field" style={{ marginTop: 12 }}>
            <label htmlFor="del-pw">Password</label>
            <input id="del-pw" type="password" autoComplete="current-password" value={password} onChange={(e) => setPassword(e.target.value)} />
            <span className="small">Leave empty if you only sign in with Google or Apple.</span>
          </div>
          <div className="field">
            <label htmlFor="del-reason">Why are you leaving? (optional)</label>
            <input id="del-reason" maxLength={500} value={reason} onChange={(e) => setReason(e.target.value)} />
          </div>
          <div className="field">
            <label htmlFor="del-confirm">Type DELETE to confirm</label>
            <input id="del-confirm" autoComplete="off" value={confirm} onChange={(e) => setConfirm(e.target.value)} />
          </div>
          {error && <p className="small" role="alert" style={{ color: "var(--danger, #b42318)" }}>{error}</p>}
          <div style={{ display: "flex", gap: 8, marginTop: 12 }}>
            <button type="submit" className="btn btn-primary btn-sm" disabled={busy || confirm.trim() !== "DELETE"}>{busy ? "Deleting…" : "Delete my account"}</button>
            <button type="button" className="btn btn-ghost btn-sm" onClick={() => { setOpen(false); setError(""); }} disabled={busy}>Cancel</button>
          </div>
        </form>
      )}
    </div>
  );
}
