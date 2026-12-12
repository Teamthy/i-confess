"use client";

/* Admin: consistency engine.
 *
 * The ladder of ranks (thresholds, points, gifts, special access), the
 * practice rules (daily minimum, grace, streak freezes, points, leaderboard
 * switches, anti-gaming limits), the gift queue and the profiles that tripped
 * an anti-gaming check. Reads are open to support, analytics and content
 * admins. Support can clear flags, hide accounts from boards, reset a
 * manufactured streak and mark gifts sent. Only super admins change the
 * ladder or the rules. The API validates and audits every write. */

import React, { useEffect, useState } from "react";
import { useAuth } from "@/lib/auth-context";
import { adminApi, useAdminResource } from "./admin";
import { useAdminMe } from "./admin-shell";

type Perk = { key: string; amount?: number };
type Tier = {
  rank: number;
  slug: string;
  name: string;
  description?: string;
  min_streak_days: number;
  min_total_days: number;
  color?: string;
  reward_points: number;
  gifts: string[];
  perks: Perk[];
};
type PerkInfo = { key: string; label: string; description: string; has_amount: boolean; amount_label?: string };
type Rules = {
  min_seconds_per_day: number;
  max_credit_per_listen_seconds: number;
  max_credit_per_day_seconds: number;
  grace_hours: number;
  freezes_per_month: number;
  premium_extra_freezes: number;
  max_consecutive_freezes: number;
  points_per_day: number;
  streak_bonus_every: number;
  streak_bonus_points: number;
  leaderboards_enabled: boolean;
  category_boards_enabled: boolean;
  leaderboard_min_days: number;
  require_verified_email: boolean;
  excluded_categories: string[];
  flag_listens_per_day: number;
  timezone_cooldown_days: number;
  perks_enabled: boolean;
};
type Profile = {
  user_id: string;
  email: string;
  display_name?: string;
  current_streak: number;
  longest_streak: number;
  total_days: number;
  last_day?: string;
  tier_rank: number;
  points_earned: number;
  alias?: string;
  leaderboard_opt_in: boolean;
  hidden: boolean;
  flagged: boolean;
  flag_reason?: string;
};
type Summary = {
  profiles: number;
  active_today: number;
  active_week: number;
  opted_in: number;
  flagged: number;
  hidden: number;
  pending_gifts: number;
  points_issued: number;
  by_rank: Record<string, number>;
  top_streaks: Profile[];
};
type Config = {
  rules: Rules;
  tiers: Tier[];
  summary: Summary;
  perk_catalog: PerkInfo[];
  default_rules: Rules;
  default_tiers: Tier[];
};
type Gift = { id: string; tier_rank: number; item: string; detail?: string; created_at: string; fulfilled_at?: string; email?: string; alias?: string; status: string };

const day = (v?: string) => (v ? v.slice(0, 10) : "—");

export function ConsistencyConsole() {
  const cfg = useAdminResource<Config>("/admin/consistency");
  const { me } = useAdminMe();
  const superAdmin = me?.role === "super_admin";
  const support = superAdmin || me?.role === "support_admin";
  const [tab, setTab] = useState<"ladder" | "rules" | "gifts" | "people">("ladder");
  const s = cfg.data?.summary;
  const tierName = (rank: number) => cfg.data?.tiers.find((t) => t.rank === rank)?.name ?? (rank === 0 ? "No rank yet" : `Rank ${rank}`);

  return (
    <>
      <h1 className="adm-title">Consistency engine</h1>
      <p className="adm-lede">
        Daily practice, streaks and the rank ladder. A day counts once a listener hears enough verified confession audio;
        ranks are earned by best streak and never taken away. Leaderboards show only listeners who opted in, by alias.
      </p>
      {cfg.error && <div className="adm-note">{cfg.error}</div>}
      {s && (
        <div className="adm-stats">
          <div className="adm-stat"><span>Practising</span><b>{s.profiles}</b></div>
          <div className="adm-stat"><span>Counted today</span><b>{s.active_today}</b></div>
          <div className="adm-stat"><span>This week</span><b>{s.active_week}</b></div>
          <div className="adm-stat"><span>On leaderboards</span><b>{s.opted_in}</b></div>
          <div className="adm-stat"><span>Flagged</span><b>{s.flagged}</b></div>
          <div className="adm-stat"><span>Gifts to send</span><b>{s.pending_gifts}</b></div>
          <div className="adm-stat"><span>Points issued</span><b>{s.points_issued.toLocaleString()}</b></div>
        </div>
      )}

      <div className="adm-row-actions" role="tablist" style={{ margin: "8px 0 14px" }}>
        {(["ladder", "rules", "gifts", "people"] as const).map((k) => (
          <button key={k} role="tab" aria-selected={tab === k} className={"btn btn-sm " + (tab === k ? "btn-primary" : "btn-ghost")} onClick={() => setTab(k)}>
            {k === "ladder" ? "Rank ladder" : k === "rules" ? "Rules" : k === "gifts" ? `Gifts${s?.pending_gifts ? ` · ${s.pending_gifts}` : ""}` : "People"}
          </button>
        ))}
      </div>

      {cfg.data && tab === "ladder" && <LadderEditor cfg={cfg.data} canEdit={superAdmin} onSaved={cfg.reload} />}
      {cfg.data && tab === "rules" && <RulesEditor cfg={cfg.data} canEdit={superAdmin} onSaved={cfg.reload} />}
      {tab === "gifts" && <GiftQueue canEdit={support} tierName={tierName} onChanged={cfg.reload} />}
      {tab === "people" && <People canEdit={support} tierName={tierName} top={s?.top_streaks ?? []} byRank={s?.by_rank ?? {}} tiers={cfg.data?.tiers ?? []} onChanged={cfg.reload} />}
    </>
  );
}

/* ------------------------------------------------------------- ladder */

function LadderEditor({ cfg, canEdit, onSaved }: { cfg: Config; canEdit: boolean; onSaved: () => void }) {
  const { token } = useAuth();
  const [tiers, setTiers] = useState<Tier[]>(cfg.tiers);
  const [message, setMessage] = useState("");
  const [busy, setBusy] = useState(false);
  useEffect(() => setTiers(cfg.tiers), [cfg.tiers]);

  const set = (i: number, patch: Partial<Tier>) => setTiers((ts) => ts.map((t, j) => (j === i ? { ...t, ...patch } : t)));
  const togglePerk = (i: number, info: PerkInfo, on: boolean) =>
    set(i, { perks: on ? [...tiers[i].perks, { key: info.key, ...(info.has_amount ? { amount: 7 } : {}) }] : tiers[i].perks.filter((p) => p.key !== info.key) });
  const perkAmount = (i: number, key: string, amount: number) => set(i, { perks: tiers[i].perks.map((p) => (p.key === key ? { ...p, amount } : p)) });

  const save = async () => {
    setBusy(true);
    const res = await adminApi<Config>("/admin/consistency/tiers", token, { method: "PUT", body: { tiers } });
    setBusy(false);
    setMessage(res.ok ? "Ladder saved. Listeners reach new ranks on their next counted day." : res.message);
    if (res.ok) onSaved();
  };
  const add = () => {
    const last = tiers[tiers.length - 1];
    setTiers([...tiers, { rank: tiers.length + 1, slug: `rank-${tiers.length + 1}`, name: `Rank ${tiers.length + 1}`, min_streak_days: (last?.min_streak_days ?? 0) + 30, min_total_days: last?.min_total_days ?? 0, reward_points: 0, gifts: [], perks: [], color: "#1C2E52" }]);
  };

  return (
    <section className="adm-card">
      <div className="adm-card-head">
        <h3>Ranks · {tiers.length}</h3>
        {canEdit && (
          <div className="adm-row-actions">
            <button className="btn btn-ghost btn-sm" onClick={() => setTiers(cfg.default_tiers)}>Restore defaults</button>
            <button className="btn btn-ghost btn-sm" onClick={add} disabled={tiers.length >= 20}>Add rank</button>
            <button className="btn btn-ghost btn-sm" onClick={() => setTiers(tiers.slice(0, -1))} disabled={tiers.length <= 1}>Remove top rank</button>
            <button className="btn btn-primary btn-sm" onClick={save} disabled={busy}>{busy ? "Saving…" : "Save ladder"}</button>
          </div>
        )}
      </div>
      {!canEdit && <p className="small">Only a super admin can change the ladder. You can read it here.</p>}
      {message && <div className="adm-note">{message}</div>}
      <p className="small" style={{ marginBottom: 10 }}>
        A rank is reached when the best streak hits its streak days (and total days, if set). Rewards are granted once.
        Gifts go to the gift queue for the team to send; premium days are applied to the subscription, or turned into points for
        listeners who already pay.
      </p>
      <div className="adm-table-wrap">
        <table className="adm-table">
          <thead>
            <tr><th>#</th><th>Name</th><th>Streak days</th><th>Total days</th><th>Points</th><th>Gifts (comma separated)</th><th>Special access</th></tr>
          </thead>
          <tbody>
            {tiers.map((t, i) => (
              <tr key={i}>
                <td>
                  <span style={{ display: "inline-block", width: 12, height: 12, borderRadius: 3, background: t.color || "#1C2E52", marginRight: 6, verticalAlign: "middle" }} />
                  {t.rank}
                </td>
                <td>
                  <input className="adm-input" aria-label={`Rank ${t.rank} name`} value={t.name} disabled={!canEdit} onChange={(e) => set(i, { name: e.target.value })} style={{ minWidth: 150 }} />
                  <div className="adm-row-actions" style={{ marginTop: 6 }}>
                    <input className="adm-input" aria-label={`Rank ${t.rank} slug`} value={t.slug} disabled={!canEdit} onChange={(e) => set(i, { slug: e.target.value })} style={{ width: 130 }} />
                    <input className="adm-input" aria-label={`Rank ${t.rank} colour`} type="color" value={t.color || "#1C2E52"} disabled={!canEdit} onChange={(e) => set(i, { color: e.target.value.toUpperCase() })} style={{ width: 44, padding: 2 }} />
                  </div>
                </td>
                <td><input className="adm-input" type="number" min={1} aria-label={`Rank ${t.rank} streak days`} value={t.min_streak_days} disabled={!canEdit} onChange={(e) => set(i, { min_streak_days: Number(e.target.value) })} style={{ width: 80 }} /></td>
                <td><input className="adm-input" type="number" min={0} aria-label={`Rank ${t.rank} total days`} value={t.min_total_days} disabled={!canEdit} onChange={(e) => set(i, { min_total_days: Number(e.target.value) })} style={{ width: 80 }} /></td>
                <td><input className="adm-input" type="number" min={0} aria-label={`Rank ${t.rank} points`} value={t.reward_points} disabled={!canEdit} onChange={(e) => set(i, { reward_points: Number(e.target.value) })} style={{ width: 90 }} /></td>
                <td>
                  <input
                    className="adm-input"
                    aria-label={`Rank ${t.rank} gifts`}
                    value={t.gifts.join(", ")}
                    disabled={!canEdit}
                    onChange={(e) => set(i, { gifts: e.target.value.split(",").map((g) => g.trimStart()) })}
                    onBlur={() => set(i, { gifts: t.gifts.map((g) => g.trim()).filter(Boolean) })}
                    style={{ minWidth: 200 }}
                  />
                </td>
                <td>
                  {cfg.perk_catalog.map((info) => {
                    const p = t.perks.find((x) => x.key === info.key);
                    return (
                      <div key={info.key} style={{ display: "flex", alignItems: "center", gap: 6, whiteSpace: "nowrap", fontSize: 13 }}>
                        <label title={info.description} style={{ cursor: canEdit ? "pointer" : "default" }}>
                          <input type="checkbox" checked={!!p} disabled={!canEdit} onChange={(e) => togglePerk(i, info, e.target.checked)} /> {info.label}
                        </label>
                        {p && info.has_amount && (
                          <input className="adm-input" type="number" min={1} aria-label={`${info.label} ${info.amount_label}`} value={p.amount ?? 1} disabled={!canEdit} onChange={(e) => perkAmount(i, info.key, Number(e.target.value))} style={{ width: 70, padding: "2px 6px" }} />
                        )}
                        {p && info.has_amount && <span className="small">{info.amount_label}</span>}
                      </div>
                    );
                  })}
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
    </section>
  );
}

/* -------------------------------------------------------------- rules */

type NumField = { key: keyof Rules; label: string; help: string; unit?: "minutes" | "hours" };
const NUM_FIELDS: { group: string; fields: NumField[] }[] = [
  {
    group: "What counts as a day",
    fields: [
      { key: "min_seconds_per_day", label: "Daily minimum", help: "Verified listening needed for a day to count.", unit: "minutes" },
      { key: "grace_hours", label: "Late-night grace (hours)", help: "Listening before this hour counts for the previous day." },
      { key: "max_credit_per_listen_seconds", label: "Most one listen can credit", help: "Caps a single reported duration.", unit: "minutes" },
      { key: "max_credit_per_day_seconds", label: "Most one day can credit", help: "Caps a day's credited listening.", unit: "minutes" },
    ],
  },
  {
    group: "Streak freezes",
    fields: [
      { key: "freezes_per_month", label: "Freezes per month", help: "Used automatically when a day is missed." },
      { key: "premium_extra_freezes", label: "Extra for Premium", help: "Added to the monthly allowance for subscribers." },
      { key: "max_consecutive_freezes", label: "Longest gap covered", help: "Missed days in a row freezes can bridge." },
    ],
  },
  {
    group: "Points",
    fields: [
      { key: "points_per_day", label: "Points per counted day", help: "Earned once per day, however much is played." },
      { key: "streak_bonus_every", label: "Streak bonus every (days)", help: "0 turns the bonus off." },
      { key: "streak_bonus_points", label: "Streak bonus points", help: "Paid at each multiple above." },
    ],
  },
  {
    group: "Leaderboards and safeguards",
    fields: [
      { key: "leaderboard_min_days", label: "Days before listing", help: "New accounts stay off the boards until then." },
      { key: "flag_listens_per_day", label: "Flag above (listens a day)", help: "Flagged accounts leave the boards until cleared." },
      { key: "timezone_cooldown_days", label: "Time-zone change cooldown (days)", help: "Stops zone-hopping for extra days." },
    ],
  },
];
const BOOL_FIELDS: { key: keyof Rules; label: string }[] = [
  { key: "leaderboards_enabled", label: "Leaderboards on" },
  { key: "category_boards_enabled", label: "Per-category boards on" },
  { key: "require_verified_email", label: "Only verified emails on boards" },
  { key: "perks_enabled", label: "Rank rewards on (points, gifts, special access)" },
];

function RulesEditor({ cfg, canEdit, onSaved }: { cfg: Config; canEdit: boolean; onSaved: () => void }) {
  const { token } = useAuth();
  const [rules, setRules] = useState<Rules>(cfg.rules);
  const [excluded, setExcluded] = useState(cfg.rules.excluded_categories.join(", "));
  const [message, setMessage] = useState("");
  const [busy, setBusy] = useState(false);
  useEffect(() => {
    setRules(cfg.rules);
    setExcluded(cfg.rules.excluded_categories.join(", "));
  }, [cfg.rules]);

  const save = async () => {
    setBusy(true);
    const body = { ...rules, excluded_categories: excluded.split(",").map((s) => s.trim()).filter(Boolean) };
    const res = await adminApi<Config>("/admin/consistency/rules", token, { method: "PUT", body });
    setBusy(false);
    setMessage(res.ok ? "Rules saved. They apply from the next listen." : res.message);
    if (res.ok) onSaved();
  };
  const show = (f: NumField) => {
    const v = rules[f.key] as number;
    return f.unit === "minutes" ? Math.round((v / 60) * 10) / 10 : v;
  };
  const write = (f: NumField, raw: string) => {
    const n = Number(raw);
    setRules({ ...rules, [f.key]: f.unit === "minutes" ? Math.round(n * 60) : n });
  };

  return (
    <section className="adm-card">
      <div className="adm-card-head">
        <h3>Rules</h3>
        {canEdit && (
          <div className="adm-row-actions">
            <button className="btn btn-ghost btn-sm" onClick={() => { setRules(cfg.default_rules); setExcluded(""); }}>Restore defaults</button>
            <button className="btn btn-primary btn-sm" onClick={save} disabled={busy}>{busy ? "Saving…" : "Save rules"}</button>
          </div>
        )}
      </div>
      {!canEdit && <p className="small">Only a super admin can change the rules.</p>}
      {message && <div className="adm-note">{message}</div>}
      <div className="adm-grid">
        {NUM_FIELDS.map((g) => (
          <div key={g.group}>
            <h4 style={{ margin: "6px 0 10px" }}>{g.group}</h4>
            {g.fields.map((f) => (
              <label key={f.key} style={{ display: "block", marginBottom: 12 }}>
                <span style={{ display: "block", fontWeight: 600, fontSize: 14 }}>{f.label}{f.unit === "minutes" ? " (minutes)" : ""}</span>
                <input className="adm-input" type="number" step={f.unit ? 0.5 : 1} min={0} value={show(f)} disabled={!canEdit} onChange={(e) => write(f, e.target.value)} style={{ width: 120, marginTop: 4 }} />
                <span className="small" style={{ display: "block", marginTop: 2 }}>{f.help}</span>
              </label>
            ))}
          </div>
        ))}
        <div>
          <h4 style={{ margin: "6px 0 10px" }}>Switches</h4>
          {BOOL_FIELDS.map((f) => (
            <label key={f.key} style={{ display: "block", marginBottom: 10, cursor: canEdit ? "pointer" : "default" }}>
              <input type="checkbox" checked={rules[f.key] as boolean} disabled={!canEdit} onChange={(e) => setRules({ ...rules, [f.key]: e.target.checked })} /> {f.label}
            </label>
          ))}
          <label style={{ display: "block", marginTop: 12 }}>
            <span style={{ display: "block", fontWeight: 600, fontSize: 14 }}>Categories with no board</span>
            <input className="adm-input" value={excluded} disabled={!canEdit} onChange={(e) => setExcluded(e.target.value)} placeholder="category slugs or ids, comma separated" style={{ width: "100%", marginTop: 4 }} />
            <span className="small" style={{ display: "block", marginTop: 2 }}>For sensitive topics a listener may not want ranked publicly.</span>
          </label>
        </div>
      </div>
    </section>
  );
}

/* -------------------------------------------------------------- gifts */

function GiftQueue({ canEdit, tierName, onChanged }: { canEdit: boolean; tierName: (rank: number) => string; onChanged: () => void }) {
  const { token } = useAuth();
  const [status, setStatus] = useState<"pending" | "fulfilled">("pending");
  const list = useAdminResource<{ gifts: Gift[] }>(`/admin/consistency/gifts?status=${status}`);
  const [notes, setNotes] = useState<Record<string, string>>({});
  const [message, setMessage] = useState("");

  const fulfil = async (g: Gift) => {
    const res = await adminApi(`/admin/consistency/gifts/${encodeURIComponent(g.id)}/fulfil`, token, { method: "POST", body: { note: notes[g.id] || "" } });
    setMessage(res.ok ? `Marked "${g.item}" sent to ${g.email}.` : res.message);
    if (res.ok) {
      list.reload();
      onChanged();
    }
  };

  return (
    <section className="adm-card">
      <div className="adm-card-head">
        <h3>Gift rewards</h3>
        <select className="adm-input" aria-label="Gift status" value={status} onChange={(e) => setStatus(e.target.value as "pending" | "fulfilled")}>
          <option value="pending">Waiting to send</option>
          <option value="fulfilled">Sent</option>
        </select>
      </div>
      {message && <div className="adm-note">{message}</div>}
      {list.error && <p className="small">{list.error}</p>}
      {list.loading && <p className="small">Loading…</p>}
      <div className="adm-table-wrap">
        <table className="adm-table">
          <thead><tr><th>Gift</th><th>Rank</th><th>Listener</th><th>Earned</th><th>{status === "pending" ? "Send" : "Sent"}</th></tr></thead>
          <tbody>
            {(list.data?.gifts ?? []).map((g) => (
              <tr key={g.id}>
                <td><b>{g.item}</b></td>
                <td>{tierName(g.tier_rank)}</td>
                <td>{g.email}{g.alias ? <div className="small">{g.alias}</div> : null}</td>
                <td>{day(g.created_at)}</td>
                <td>
                  {status === "pending" ? (
                    canEdit ? (
                      <div className="adm-row-actions">
                        <input className="adm-input" placeholder="Note (tracking, code…)" aria-label="Note" value={notes[g.id] || ""} onChange={(e) => setNotes({ ...notes, [g.id]: e.target.value })} />
                        <button className="btn btn-primary btn-sm" onClick={() => fulfil(g)}>Mark sent</button>
                      </div>
                    ) : "Support sends gifts"
                  ) : (
                    <>{day(g.fulfilled_at)}{g.detail ? <div className="small">{g.detail}</div> : null}</>
                  )}
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
      {!list.loading && (list.data?.gifts ?? []).length === 0 && <p className="small">{status === "pending" ? "Nothing to send. Gifts appear here when a listener reaches a rank that has one." : "No gifts sent yet."}</p>}
    </section>
  );
}

/* ------------------------------------------------------------- people */

function People({ canEdit, tierName, top, byRank, tiers, onChanged }: { canEdit: boolean; tierName: (rank: number) => string; top: Profile[]; byRank: Record<string, number>; tiers: Tier[]; onChanged: () => void }) {
  const { token } = useAuth();
  const [filter, setFilter] = useState("flagged");
  const [query, setQuery] = useState("");
  const [reason, setReason] = useState("");
  const [message, setMessage] = useState("");
  const params = new URLSearchParams({ filter });
  if (query.trim()) params.set("q", query.trim());
  const list = useAdminResource<{ profiles: Profile[] }>(`/admin/consistency/profiles?${params.toString()}`);

  const act = async (p: Profile, body: Record<string, unknown>, label: string) => {
    if (!reason.trim()) {
      setMessage("Write a reason first. It goes in the audit log.");
      return;
    }
    const res = await adminApi(`/admin/consistency/profiles/${encodeURIComponent(p.user_id)}/moderate`, token, { method: "POST", body: { ...body, reason: reason.trim() } });
    setMessage(res.ok ? `${label}: ${p.email}.` : res.message);
    if (res.ok) {
      list.reload();
      onChanged();
    }
  };

  const rows = filter === "top" ? top : list.data?.profiles ?? [];
  return (
    <>
      <section className="adm-card">
        <h3>Listeners by rank</h3>
        <div className="adm-row-actions" style={{ flexWrap: "wrap" }}>
          <span className="adm-chip">No rank yet · {byRank["0"] ?? 0}</span>
          {tiers.map((t) => <span key={t.rank} className="adm-chip">{t.name} · {byRank[String(t.rank)] ?? 0}</span>)}
        </div>
      </section>
      <section className="adm-card">
        <div className="adm-card-head">
          <h3>Profiles</h3>
          <div className="adm-row-actions">
            <select className="adm-input" aria-label="Filter" value={filter} onChange={(e) => setFilter(e.target.value)}>
              <option value="flagged">Flagged</option>
              <option value="hidden">Hidden from boards</option>
              <option value="opted_in">On leaderboards</option>
              <option value="top">Top streaks</option>
              <option value="">Everyone (search)</option>
            </select>
            {filter !== "top" && <input className="adm-input" placeholder="Search email or alias" aria-label="Search" value={query} onChange={(e) => setQuery(e.target.value)} />}
          </div>
        </div>
        {canEdit && (
          <div className="adm-row-actions" style={{ marginBottom: 10 }}>
            <input className="adm-input" placeholder="Reason for any action below (audited)" aria-label="Reason" value={reason} onChange={(e) => setReason(e.target.value)} style={{ minWidth: 320 }} />
          </div>
        )}
        {message && <div className="adm-note">{message}</div>}
        {list.error && filter !== "top" && <p className="small">{list.error}</p>}
        <div className="adm-table-wrap">
          <table className="adm-table">
            <thead><tr><th>Listener</th><th>Rank</th><th>Streak</th><th>Best</th><th>Days</th><th>Points</th><th>Board</th>{canEdit && <th>Actions</th>}</tr></thead>
            <tbody>
              {rows.map((p) => (
                <tr key={p.user_id}>
                  <td><b>{p.email}</b>{p.alias ? <div className="small">alias: {p.alias}</div> : null}{p.flagged ? <div className="small" style={{ color: "var(--danger, #B42318)" }}>{p.flag_reason}</div> : null}</td>
                  <td>{tierName(p.tier_rank)}</td>
                  <td>{p.current_streak}</td>
                  <td>{p.longest_streak}</td>
                  <td>{p.total_days}</td>
                  <td>{p.points_earned}</td>
                  <td>
                    {p.hidden ? <span className="adm-pill red">hidden</span> : p.flagged ? <span className="adm-pill red">flagged</span> : p.leaderboard_opt_in ? <span className="adm-pill green">listed</span> : <span className="adm-pill">private</span>}
                  </td>
                  {canEdit && (
                    <td>
                      <div className="adm-row-actions">
                        {p.flagged && <button className="btn btn-ghost btn-sm" onClick={() => act(p, { clear_flag: true }, "Flag cleared")}>Clear flag</button>}
                        <button className="btn btn-ghost btn-sm" onClick={() => act(p, { hidden: !p.hidden }, p.hidden ? "Back on boards" : "Hidden from boards")}>{p.hidden ? "Unhide" : "Hide"}</button>
                        <button className="btn btn-ghost btn-sm" onClick={() => act(p, { reset_streak: true }, "Streak reset")}>Reset streak</button>
                      </div>
                    </td>
                  )}
                </tr>
              ))}
            </tbody>
          </table>
        </div>
        {rows.length === 0 && !list.loading && <p className="small">{filter === "flagged" ? "No account has tripped an anti-gaming check." : "No profiles match."}</p>}
      </section>
    </>
  );
}
