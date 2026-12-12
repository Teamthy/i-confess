"use client";

/* Admin: subscribers.
 *
 * Who is premium, why, through which payment rail, and what each provider has
 * told the server. Reads are open to support and super admins; complimentary
 * grants and revokes are super-admin only, need a reason and are audited by
 * the API. A paid App Store, Google Play or Paystack subscription cannot be
 * changed from here: refunds and cancellations happen at the provider and
 * arrive as notifications, so this screen never contradicts a charge. */

import React, { useState } from "react";
import { useAuth } from "@/lib/auth-context";
import { adminApi, useAdminResource } from "./admin";

type Subscriber = {
  user_id: string;
  email: string;
  display_name?: string;
  plan: string;
  status: string;
  stored_status: string;
  provider: string;
  product_id?: string;
  environment?: string;
  auto_renew?: boolean | null;
  started_at?: string;
  ends_at?: string;
  updated_at?: string;
  entitled: boolean;
};

type Summary = {
  summary: {
    accounts: number;
    entitled: number;
    by_status: Record<string, number>;
    by_provider: Record<string, number>;
    entitled_by_plan: { provider: string; product_id: string; count: number }[];
    auto_renew_off: number;
    expiring_in_7d: number;
    checkouts_30d: Record<string, number>;
    webhooks_7d: Record<string, number>;
  };
  mrr: { provider: string; plan_id: string; subscribers: number; currency: string; monthly_minor: number }[];
  web_offers: { provider: string; plan_id: string; currency: string }[];
  store_setup: {
    store_verifier: string;
    paystack: { configured: boolean; mode?: string; webhook_secret_set?: boolean; callback_url_set?: boolean };
    problems: string[];
  };
};

type LedgerEntry = {
  provider: string;
  notification_id: string;
  type: string;
  subtype?: string;
  event_time: string;
  received_at: string;
  outcome: string;
  detail?: string;
};

type Checkout = {
  reference: string;
  plan_id: string;
  currency: string;
  amount_minor: number;
  status: string;
  detail?: string;
  created_at: string;
  completed_at?: string;
};

type SubscriberDetail = {
  user: { id: string; email: string; display_name?: string; status: string; created_at: string };
  subscription: (Record<string, unknown> & { provider?: string; ends_at?: string; started_at?: string; product_id?: string }) | null;
  entitled: boolean;
  status: string;
  notifications: LedgerEntry[];
  checkouts: Checkout[];
};

const PROVIDER_LABEL: Record<string, string> = {
  apple: "App Store",
  google: "Google Play",
  paystack: "Paystack",
  admin: "Complimentary",
  none: "None",
  "": "None",
};

const naira = (minor: number) => "₦" + Math.round(minor / 100).toLocaleString("en-NG");
const day = (s?: string) => (s ? s.slice(0, 10) : "—");
const when = (s?: string) => (s ? s.slice(0, 16).replace("T", " ") : "—");

function statusPill(status: string, entitled?: boolean) {
  const tone =
    status === "active" || status === "trial" ? "green" : status === "grace" || status === "cancelled" ? "blue" : status === "refunded" || status === "suspended" ? "red" : "";
  return (
    <span className={"adm-pill " + tone}>
      {status}
      {entitled === false && (status === "cancelled" || status === "grace") ? " · ended" : ""}
    </span>
  );
}

export function SubscribersConsole() {
  const [status, setStatus] = useState("");
  const [provider, setProvider] = useState("");
  const [query, setQuery] = useState("");
  const [entitledOnly, setEntitledOnly] = useState(false);
  const [page, setPage] = useState(0);
  const [selected, setSelected] = useState<string>("");
  const pageSize = 50;

  const params = new URLSearchParams();
  if (status) params.set("status", status);
  if (provider) params.set("provider", provider);
  if (query.trim()) params.set("q", query.trim());
  if (entitledOnly) params.set("entitled", "1");
  params.set("limit", String(pageSize));
  params.set("offset", String(page * pageSize));

  const summary = useAdminResource<Summary>("/admin/subscriptions/summary");
  const list = useAdminResource<{ subscribers: Subscriber[]; total: number }>(`/admin/subscriptions?${params.toString()}`);
  const s = summary.data?.summary;
  const rows = list.data?.subscribers || [];
  const total = list.data?.total || 0;
  const mrrTotal = (summary.data?.mrr || []).reduce((n, l) => n + l.monthly_minor, 0);

  return (
    <>
      <h1 className="adm-title">Subscribers</h1>
      <p className="adm-lede">
        Every account with a subscription record, where it pays, and what the App Store, Google Play and Paystack have
        reported. Grants and revokes are audited.
      </p>

      {summary.error && <div className="adm-note">{summary.error}</div>}
      {s && (
        <div className="adm-stats">
          <div className="adm-stat"><span>Premium now</span><b>{s.entitled}</b></div>
          <div className="adm-stat"><span>App Store</span><b>{s.by_provider.apple || 0}</b></div>
          <div className="adm-stat"><span>Google Play</span><b>{s.by_provider.google || 0}</b></div>
          <div className="adm-stat"><span>Paystack</span><b>{s.by_provider.paystack || 0}</b></div>
          <div className="adm-stat"><span>Complimentary</span><b>{s.by_provider.admin || 0}</b></div>
          <div className="adm-stat"><span>Paystack MRR</span><b>{naira(mrrTotal)}</b></div>
          <div className="adm-stat"><span>Ending in 7 days</span><b>{s.expiring_in_7d}</b></div>
          <div className="adm-stat"><span>Won&apos;t renew</span><b>{s.auto_renew_off}</b></div>
        </div>
      )}

      {summary.data && <PaymentSetup data={summary.data} />}

      <section className="adm-card">
        <div className="adm-card-head">
          <h3>Accounts · {total}</h3>
          <button className="btn btn-ghost btn-sm" onClick={() => { list.reload(); summary.reload(); }}>Refresh</button>
        </div>
        <div className="adm-row-actions" style={{ marginBottom: 12 }}>
          <input
            className="adm-input"
            placeholder="Search email or name"
            aria-label="Search subscribers"
            value={query}
            onChange={(e) => { setQuery(e.target.value); setPage(0); }}
          />
          <select className="adm-input" aria-label="Status" value={status} onChange={(e) => { setStatus(e.target.value); setPage(0); }}>
            <option value="">Any status</option>
            {["active", "trial", "grace", "cancelled", "expired", "refunded", "suspended"].map((v) => <option key={v} value={v}>{v}</option>)}
          </select>
          <select className="adm-input" aria-label="Provider" value={provider} onChange={(e) => { setProvider(e.target.value); setPage(0); }}>
            <option value="">Any provider</option>
            <option value="paystack">Paystack</option>
            <option value="apple">App Store</option>
            <option value="google">Google Play</option>
            <option value="admin">Complimentary</option>
            <option value="none">None</option>
          </select>
          <label className="adm-chip" style={{ cursor: "pointer" }}>
            <input type="checkbox" checked={entitledOnly} onChange={(e) => { setEntitledOnly(e.target.checked); setPage(0); }} /> Premium now
          </label>
        </div>
        {list.error && <p className="small">{list.error}</p>}
        {list.loading && <p className="small">Loading…</p>}
        <div className="adm-table-wrap">
          <table className="adm-table">
            <thead>
              <tr><th>Account</th><th>Status</th><th>Provider</th><th>Plan</th><th>Started</th><th>Ends</th><th>Renews</th></tr>
            </thead>
            <tbody>
              {rows.map((r) => (
                <tr key={r.user_id} onClick={() => setSelected(r.user_id)} style={{ cursor: "pointer", background: selected === r.user_id ? "var(--n50)" : undefined }}>
                  <td>
                    <b>{r.email}</b>
                    {r.display_name ? <div className="small">{r.display_name}</div> : null}
                  </td>
                  <td>{statusPill(r.status, r.entitled)}</td>
                  <td>{PROVIDER_LABEL[r.provider] ?? r.provider}{r.environment && r.environment.toLowerCase() !== "production" && r.environment !== "live" ? <span className="small"> · {r.environment}</span> : null}</td>
                  <td>{r.product_id || r.plan}</td>
                  <td>{day(r.started_at)}</td>
                  <td>{r.ends_at ? day(r.ends_at) : r.entitled ? "No end date" : "—"}</td>
                  <td>{r.auto_renew == null ? "—" : r.auto_renew ? "Yes" : "No"}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
        {rows.length === 0 && !list.loading && !list.error && (
          <p className="small">No account matches. Accounts appear here once they start a trial, buy, or are granted premium.</p>
        )}
        {total > pageSize && (
          <div className="adm-row-actions" style={{ marginTop: 12 }}>
            <button className="btn btn-ghost btn-sm" disabled={page === 0} onClick={() => setPage(page - 1)}>Previous</button>
            <span className="small">Page {page + 1} of {Math.ceil(total / pageSize)}</span>
            <button className="btn btn-ghost btn-sm" disabled={(page + 1) * pageSize >= total} onClick={() => setPage(page + 1)}>Next</button>
          </div>
        )}
      </section>

      {selected && <SubscriberPanel userID={selected} onChanged={() => { list.reload(); summary.reload(); }} onClose={() => setSelected("")} />}

      <WebhookLedger />
    </>
  );
}

function PaymentSetup({ data }: { data: Summary }) {
  const ps = data.store_setup.paystack;
  const c = data.summary.checkouts_30d;
  const started = (c.pending || 0) + (c.completed || 0) + (c.failed || 0);
  return (
    <div className="adm-grid">
      <section className="adm-card">
        <h3>Payment rails</h3>
        <ul className="adm-list">
          <li>
            <b>App Store / Google Play:</b>{" "}
            {data.store_setup.store_verifier ? <span className="adm-pill green">{data.store_setup.store_verifier}</span> : <span className="adm-pill">development stub</span>}
          </li>
          <li>
            <b>Paystack (web):</b>{" "}
            {ps.configured ? (
              <>
                <span className={"adm-pill " + (ps.mode === "live" ? "green" : "blue")}>{ps.mode} mode</span>{" "}
                {!ps.webhook_secret_set && <span className="adm-pill">legacy webhook signature</span>}{" "}
                {!ps.callback_url_set && <span className="adm-pill red">no callback URL</span>}
              </>
            ) : (
              <span className="adm-pill">not set up</span>
            )}
          </li>
          <li>
            <b>Sold on the web:</b>{" "}
            {data.web_offers.length ? data.web_offers.map((o) => `${o.plan_id} (${o.currency})`).join(", ") : "nothing yet; the web sends listeners to the app"}
          </li>
        </ul>
        {data.store_setup.problems.map((p) => <div key={p} className="adm-note">{p}</div>)}
      </section>
      <section className="adm-card">
        <h3>Web checkouts, last 30 days</h3>
        <ul className="adm-list">
          <li>Started: <b>{started}</b></li>
          <li>Paid: <b>{(c.completed || 0) + (started ? ` (${Math.round(((c.completed || 0) / started) * 100)}%)` : "")}</b></li>
          <li>Failed or abandoned: <b>{c.failed || 0}</b></li>
          <li>Still open: <b>{c.pending || 0}</b></li>
        </ul>
        <h3 style={{ marginTop: 14 }}>Provider notifications, last 7 days</h3>
        <p className="small">
          {Object.keys(data.summary.webhooks_7d).length
            ? Object.entries(data.summary.webhooks_7d).map(([k, v]) => `${k} ${v}`).join(" · ")
            : "None received. If subscribers exist, check the webhook URLs in each provider's dashboard."}
        </p>
      </section>
    </div>
  );
}

function SubscriberPanel({ userID, onChanged, onClose }: { userID: string; onChanged: () => void; onClose: () => void }) {
  const { token } = useAuth();
  const detail = useAdminResource<SubscriberDetail>(`/admin/subscriptions/${encodeURIComponent(userID)}`);
  const [days, setDays] = useState(30);
  const [reason, setReason] = useState("");
  const [message, setMessage] = useState("");
  const [busy, setBusy] = useState(false);
  const d = detail.data;
  const sub = d?.subscription;
  const providerBilled = !!sub?.provider && sub.provider !== "admin";

  const act = async (kind: "grant" | "revoke") => {
    if (!reason.trim()) {
      setMessage("Write a reason first. It goes in the audit log.");
      return;
    }
    setBusy(true);
    const res = await adminApi<SubscriberDetail>(`/admin/subscriptions/${encodeURIComponent(userID)}/${kind}`, token, {
      method: "POST",
      body: kind === "grant" ? { days, reason: reason.trim() } : { reason: reason.trim() },
    });
    setBusy(false);
    setMessage(res.ok ? (kind === "grant" ? "Premium granted." : "Grant revoked.") : res.message);
    if (res.ok) {
      setReason("");
      detail.reload();
      onChanged();
    }
  };

  return (
    <section className="adm-card">
      <div className="adm-card-head">
        <h3>{d ? d.user.email : "Subscriber"}</h3>
        <button className="btn btn-ghost btn-sm" onClick={onClose}>Close</button>
      </div>
      {detail.error && <p className="small">{detail.error}</p>}
      {detail.loading && !d && <p className="small">Loading…</p>}
      {d && (
        <>
          <div className="adm-stats">
            <div className="adm-stat"><span>Status</span><b style={{ fontSize: 20 }}>{d.status}</b></div>
            <div className="adm-stat"><span>Premium now</span><b style={{ fontSize: 20 }}>{d.entitled ? "Yes" : "No"}</b></div>
            <div className="adm-stat"><span>Provider</span><b style={{ fontSize: 20 }}>{PROVIDER_LABEL[sub?.provider || ""] ?? sub?.provider}</b></div>
            <div className="adm-stat"><span>Ends</span><b style={{ fontSize: 20 }}>{sub?.ends_at ? day(sub.ends_at) : "—"}</b></div>
          </div>

          {message && <div className="adm-note">{message}</div>}
          {providerBilled ? (
            <p className="small">
              This account pays through {PROVIDER_LABEL[sub!.provider!] ?? sub!.provider}. Refunds and cancellations are made
              there and arrive here automatically.
            </p>
          ) : (
            <div className="adm-row-actions" style={{ marginBottom: 14 }}>
              <select className="adm-input" aria-label="Grant length" value={days} onChange={(e) => setDays(Number(e.target.value))}>
                <option value={7}>7 days</option>
                <option value={30}>30 days</option>
                <option value={90}>90 days</option>
                <option value={365}>1 year</option>
                <option value={0}>No end date</option>
              </select>
              <input className="adm-input" style={{ minWidth: 260 }} placeholder="Reason (required, audited)" aria-label="Reason" value={reason} onChange={(e) => setReason(e.target.value)} />
              <button className="btn btn-primary btn-sm" disabled={busy} onClick={() => act("grant")}>Grant premium</button>
              {sub?.provider === "admin" && d.entitled && (
                <button className="btn btn-ghost btn-sm" disabled={busy} onClick={() => act("revoke")}>Revoke grant</button>
              )}
            </div>
          )}

          <h3>Web checkouts</h3>
          {d.checkouts.length === 0 ? <p className="small">None.</p> : (
            <div className="adm-table-wrap">
              <table className="adm-table">
                <thead><tr><th>Started</th><th>Plan</th><th>Amount</th><th>Status</th><th>Reference</th></tr></thead>
                <tbody>
                  {d.checkouts.map((c) => (
                    <tr key={c.reference}>
                      <td>{when(c.created_at)}</td>
                      <td>{c.plan_id}</td>
                      <td>{c.currency === "NGN" ? naira(c.amount_minor) : `${c.currency} ${(c.amount_minor / 100).toFixed(2)}`}</td>
                      <td>{statusPill(c.status === "completed" ? "active" : c.status === "failed" ? "refunded" : "grace")} <span className="small">{c.status}</span></td>
                      <td><span className="adm-kbd">{c.reference}</span>{c.detail ? <div className="small">{c.detail}</div> : null}</td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          )}

          <h3 style={{ marginTop: 14 }}>What the provider reported</h3>
          <LedgerTable entries={d.notifications} empty="No notifications for this subscription yet." />
        </>
      )}
    </section>
  );
}

function LedgerTable({ entries, empty }: { entries: LedgerEntry[]; empty: string }) {
  if (!entries.length) return <p className="small">{empty}</p>;
  return (
    <div className="adm-table-wrap">
      <table className="adm-table">
        <thead><tr><th>Event time</th><th>Provider</th><th>Event</th><th>Outcome</th><th>Detail</th></tr></thead>
        <tbody>
          {entries.map((e) => (
            <tr key={e.provider + e.notification_id}>
              <td>{when(e.event_time)}</td>
              <td>{PROVIDER_LABEL[e.provider] ?? e.provider}</td>
              <td>{e.type}{e.subtype ? ` · ${e.subtype}` : ""}</td>
              <td><span className={"adm-pill " + (e.outcome === "applied" ? "green" : e.outcome === "unmatched" ? "red" : "")}>{e.outcome}</span></td>
              <td><small>{(e.detail || "").slice(0, 140)}</small></td>
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
}

function WebhookLedger() {
  const ledger = useAdminResource<{ notifications: LedgerEntry[] }>("/admin/subscriptions/webhooks?limit=25");
  return (
    <section className="adm-card">
      <div className="adm-card-head">
        <h3>Latest provider notifications</h3>
        <button className="btn btn-ghost btn-sm" onClick={() => ledger.reload()}>Refresh</button>
      </div>
      <p className="small">
        &quot;unmatched&quot; means a provider told us about a purchase no account has claimed yet; it is normal for a few
        minutes after a purchase, and worth a look if it persists.
      </p>
      {ledger.error && <p className="small">{ledger.error}</p>}
      {ledger.data && <LedgerTable entries={ledger.data.notifications} empty="Nothing received yet." />}
    </section>
  );
}
