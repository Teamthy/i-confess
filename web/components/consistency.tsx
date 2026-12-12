"use client";

/* Consistency: the listener's streak, rank ladder and leaderboards.
 *
 * Every number here comes from the API (GET /me/consistency). The server
 * credits a day from verified listening only, so the web, the phone and the
 * leaderboard always agree. Signed out, the page falls back to the local
 * returns map it showed before (passed in as `local`).
 *
 * Leaderboards are opt-in and show an alias, a rank and a number. Never a
 * name, an email or anything the listener heard. */

import React, { useState } from "react";
import Link from "next/link";
import { Icon } from "./ui";
import { useAuth } from "@/lib/auth-context";
import { appApi, useApiData } from "@/lib/app-api";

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
  reached?: boolean;
};
type Day = { day: string; seconds: number; listens: number; status: "partial" | "qualified" | "frozen" };
type Reward = { id: string; tier_rank: number; kind: string; item: string; amount: number; status: string; detail?: string; created_at: string };
type Me = {
  today: { day: string; seconds: number; needed_seconds: number; qualified: boolean };
  streak: { streak: number; done_today: boolean; at_risk: boolean; freezes_needed: number };
  longest_streak: number;
  total_days: number;
  rank: Tier | null;
  progress: { next?: Tier; days_to_next: number; percent_to_next: number };
  ladder: Tier[];
  points: { balance: number; earned: number };
  freezes: { available: number; bonus: number; monthly: number; max_consecutive: number; premium_extra: number };
  calendar: Day[];
  rewards: Reward[];
  perks: string[];
  premium: boolean;
  leaderboard: { opt_in: boolean; alias: string; category_boards: boolean; hidden: boolean };
  rules: { min_seconds_per_day: number; grace_hours: number; leaderboards_enabled: boolean; category_boards_enabled: boolean; leaderboard_min_days: number; points_per_day: number };
};
type BoardEntry = { rank: number; alias: string; tier_rank: number; tier_name?: string; value: number; frame: boolean; is_me?: boolean };
type Board = { enabled: boolean; metric: string; entries: BoardEntry[]; me?: { value: number; rank?: number; listed: boolean }; category?: { name: string } };
type Category = { id: string; slug: string; name: string };

const PERK_LABEL: Record<string, (p: Perk) => string> = {
  premium_voices: () => "Premium minister voices",
  premium_days: (p) => `${p.amount} days of Premium`,
  streak_freeze: (p) => `${p.amount} extra streak freeze${p.amount === 1 ? "" : "s"}`,
  early_access: () => "Early access to new features",
  profile_frame: () => "Leaderboard frame",
};

function rewardsOf(t: Tier): string[] {
  const out: string[] = [];
  if (t.reward_points) out.push(`${t.reward_points} points`);
  t.gifts.forEach((g) => out.push(g));
  t.perks.forEach((p) => out.push((PERK_LABEL[p.key] ?? (() => p.key))(p)));
  return out;
}

const minutes = (s: number) => (s >= 60 ? `${Math.floor(s / 60)} min` : `${s} s`);

export function ConsistencyPage({ local }: { local: React.ReactNode }) {
  const { token, loading: authLoading } = useAuth();
  const me = useApiData<Me>(token, "/me/consistency");
  const [tab, setTab] = useState<"practice" | "ladder" | "board">("practice");

  if (authLoading) return <div className="cx-skel" aria-busy="true" />;
  if (!token) return <>{local}</>;

  return (
    <div className="cx">
      <header className="cx-head">
        <div>
          <span className="eyebrow">Consistency</span>
          <h1 className="h3" style={{ marginTop: 12 }}>Your daily confession</h1>
          <p className="small" style={{ marginTop: 6 }}>Show up each day. Ranks you earn stay yours, even after a missed morning.</p>
        </div>
      </header>
      <div className="tabs" role="tablist">
        {(["practice", "ladder", "board"] as const).map((k) => (
          <button key={k} role="tab" aria-selected={tab === k} className={tab === k ? "on" : ""} onClick={() => setTab(k)}>
            {k === "practice" ? "My practice" : k === "ladder" ? "Rank ladder" : "Leaderboard"}
          </button>
        ))}
      </div>
      {me.error && (
        <div className="form-card" role="alert">
          <p>{me.error.message}</p>
          <button className="btn btn-ghost" style={{ marginTop: 10 }} onClick={me.reload}>Try again</button>
        </div>
      )}
      {me.loading && !me.data && <div className="cx-skel" aria-busy="true" />}
      {me.data && tab === "practice" && <Practice me={me.data} onLadder={() => setTab("ladder")} />}
      {me.data && tab === "ladder" && <Ladder me={me.data} />}
      {me.data && tab === "board" && <Leaderboard me={me.data} onSaved={me.reload} />}
    </div>
  );
}

function RankBadge({ tier, size = 44 }: { tier: Tier | null; size?: number }) {
  return (
    <span className="cx-badge" style={{ width: size, height: size, background: tier?.color || "var(--n200)" }} aria-hidden>
      {tier ? tier.rank : "–"}
    </span>
  );
}

function Practice({ me, onLadder }: { me: Me; onLadder: () => void }) {
  const { today, streak, progress } = me;
  const pctToday = Math.min(100, Math.round((today.seconds / today.needed_seconds) * 100));
  const byDay = new Map(me.calendar.map((d) => [d.day, d]));
  const cells = Array.from({ length: 35 }, (_, i) => {
    const dt = new Date(today.day + "T12:00:00Z");
    dt.setUTCDate(dt.getUTCDate() - (34 - i));
    const key = dt.toISOString().slice(0, 10);
    const d = byDay.get(key);
    const label = `${key}: ${d ? (d.status === "qualified" ? "counted" : d.status === "frozen" ? "covered by a freeze" : `${minutes(d.seconds)} so far`) : "rest day"}`;
    return <span key={key} className={"cx-cell " + (d?.status ?? "none") + (key === today.day ? " today" : "")} title={label} aria-label={label} />;
  });

  return (
    <>
      <section className="cx-hero">
        <div className="cx-hero-main">
          <span className="cx-flame"><Icon n="flame" s={22} /></span>
          <div>
            <b className="cx-big">{streak.streak}</b>
            <span className="cx-big-sub">day streak</span>
          </div>
        </div>
        <div className="cx-hero-rank">
          <RankBadge tier={me.rank} />
          <div>
            <span className="t-meta">Rank</span>
            <h3 className="h4">{me.rank ? me.rank.name : "Not ranked yet"}</h3>
            {progress.next ? (
              <span className="small">{progress.days_to_next} more day{progress.days_to_next === 1 ? "" : "s"} in a row to {progress.next.name}</span>
            ) : (
              <span className="small">Top of the ladder</span>
            )}
          </div>
        </div>
        {progress.next && (
          <div className="cx-hero-prog">
            <div className="progress"><i style={{ width: `${progress.percent_to_next}%` }} /></div>
          </div>
        )}
      </section>

      <div className="cx-today form-card">
        <div className="cx-today-row">
          <div>
            <span className="t-meta">Today</span>
            <h4>{today.qualified ? "Today counts. Well done." : streak.at_risk && streak.streak > 0 ? "Keep your streak going today" : "Start today's practice"}</h4>
            <p className="small">
              {today.qualified
                ? `${minutes(today.seconds)} of confession today.`
                : `${minutes(today.seconds)} of ${minutes(today.needed_seconds)}. Listening before ${me.rules.grace_hours} AM counts for the day before.`}
            </p>
          </div>
          {!today.qualified && <Link className="btn btn-primary" href="/app/daily">Play today&apos;s confession</Link>}
        </div>
        <div className="progress" style={{ marginTop: 12 }}><i style={{ width: `${pctToday}%` }} /></div>
        {streak.freezes_needed > 0 && (
          <p className="small" style={{ marginTop: 10 }}>
            You missed {streak.freezes_needed} day{streak.freezes_needed === 1 ? "" : "s"}. A streak freeze will cover {streak.freezes_needed === 1 ? "it" : "them"} when you listen today.
          </p>
        )}
      </div>

      <div className="cx-stats">
        <div className="tile"><span className="t-meta">Best streak</span><h4 className="cx-num">{me.longest_streak}</h4></div>
        <div className="tile"><span className="t-meta">Days practised</span><h4 className="cx-num">{me.total_days}</h4></div>
        <div className="tile"><span className="t-meta">Points</span><h4 className="cx-num">{me.points.balance.toLocaleString()}</h4></div>
        <div className="tile">
          <span className="t-meta">Streak freezes</span>
          <h4 className="cx-num">{me.freezes.available + me.freezes.bonus}</h4>
          <p>{me.freezes.monthly} a month{me.premium ? " with Premium" : ""}{me.freezes.bonus ? `, ${me.freezes.bonus} saved` : ""}</p>
        </div>
      </div>

      <div className="form-card" style={{ marginTop: 16 }}>
        <h3 className="h4" style={{ marginBottom: 12 }}>Last five weeks</h3>
        <div className="cx-cal">{cells}</div>
        <div className="cx-legend small">
          <span><i className="cx-cell qualified" /> Counted</span>
          <span><i className="cx-cell frozen" /> Freeze</span>
          <span><i className="cx-cell partial" /> Started</span>
          <span><i className="cx-cell none" /> Rest</span>
        </div>
      </div>

      {me.rewards.length > 0 && (
        <div className="form-card" style={{ marginTop: 16 }}>
          <h3 className="h4" style={{ marginBottom: 10 }}>Your rewards</h3>
          <ul className="cx-rewards">
            {me.rewards.map((r) => (
              <li key={r.id}>
                <Icon n={r.kind === "gift" ? "gift" : r.kind === "perk" ? "star" : "check"} s={16} />
                <span>
                  <b>{r.kind === "points" ? `${r.amount} points` : r.kind === "perk" ? (PERK_LABEL[r.item] ?? (() => r.item))({ key: r.item, amount: r.amount }) : r.item}</b>
                  <span className="small"> · {r.detail || ""}{r.kind === "gift" ? (r.status === "fulfilled" ? " · sent" : " · on its way") : ""}{r.status === "skipped" ? " · converted to points" : ""}</span>
                </span>
              </li>
            ))}
          </ul>
        </div>
      )}
      <button className="btn btn-ghost" style={{ marginTop: 16 }} onClick={onLadder}>See all ranks and rewards</button>
    </>
  );
}

function Ladder({ me }: { me: Me }) {
  return (
    <ol className="cx-ladder">
      {me.ladder.map((t) => {
        const current = me.rank?.rank === t.rank;
        const rewards = rewardsOf(t);
        return (
          <li key={t.rank} className={"cx-rung" + (t.reached ? " reached" : "") + (current ? " current" : "")}>
            <RankBadge tier={t} size={38} />
            <div className="cx-rung-body">
              <div className="cx-rung-top">
                <h4>{t.name}</h4>
                <span className="small">{t.min_streak_days} day{t.min_streak_days === 1 ? "" : "s"} in a row{t.min_total_days ? ` · ${t.min_total_days} days total` : ""}</span>
              </div>
              {t.description && <p className="small">{t.description}</p>}
              {rewards.length > 0 && <div className="cx-chips">{rewards.map((r) => <span key={r} className="cx-chip">{r}</span>)}</div>}
            </div>
            <span className="cx-rung-state">{current ? "You are here" : t.reached ? <Icon n="check" s={16} /> : <Icon n="lock" s={16} />}</span>
          </li>
        );
      })}
    </ol>
  );
}

function Leaderboard({ me, onSaved }: { me: Me; onSaved: () => void }) {
  const { token } = useAuth();
  const [metric, setMetric] = useState("streak");
  const [category, setCategory] = useState("");
  const path = category ? `/consistency/leaderboard?category=${encodeURIComponent(category)}` : `/consistency/leaderboard?metric=${metric}`;
  const board = useApiData<Board>(token, path);
  const cats = useApiData<Category[] | { categories: Category[] }>(token, "/categories");
  const catList: Category[] = Array.isArray(cats.data) ? cats.data : cats.data?.categories ?? [];

  const [alias, setAlias] = useState(me.leaderboard.alias);
  const [catBoards, setCatBoards] = useState(me.leaderboard.category_boards);
  const [msg, setMsg] = useState("");
  const [busy, setBusy] = useState(false);
  const save = async (optIn: boolean) => {
    setBusy(true);
    const r = await appApi<{ opt_in: boolean }>("/me/consistency/leaderboard", { token, method: "PUT", body: { opt_in: optIn, alias, category_boards: catBoards } });
    setBusy(false);
    setMsg(r.ok ? (optIn ? "You're on the leaderboard." : "You're off the leaderboard.") : r.message);
    if (r.ok) {
      onSaved();
      board.reload();
    }
  };

  if (!me.rules.leaderboards_enabled) return <div className="form-card"><p>Leaderboards are switched off for now.</p></div>;
  const unit = category || metric === "days" ? "days" : metric === "points" ? "pts" : "day streak";

  return (
    <>
      <div className="form-card cx-optin">
        <h3 className="h4">{me.leaderboard.opt_in ? "You're on the leaderboard" : "Join the leaderboard"}</h3>
        <p className="small" style={{ marginTop: 6 }}>
          Only an alias you choose is shown, with your rank and number. Nobody sees your name, email or what you listen to.
          {me.rules.leaderboard_min_days > 0 && ` You appear after ${me.rules.leaderboard_min_days} days of practice.`}
        </p>
        {me.leaderboard.hidden && <p className="small" style={{ marginTop: 6, color: "var(--err)" }}>Your profile is under review and hidden from boards for now.</p>}
        <div className="cx-optin-row">
          <input className="cx-input" aria-label="Alias" placeholder="Alias, e.g. Faith Walker" maxLength={24} value={alias} onChange={(e) => setAlias(e.target.value)} />
          {me.leaderboard.opt_in ? (
            <>
              <button className="btn btn-primary" disabled={busy} onClick={() => save(true)}>Save</button>
              <button className="btn btn-ghost" disabled={busy} onClick={() => save(false)}>Leave</button>
            </>
          ) : (
            <button className="btn btn-primary" disabled={busy || alias.trim().length < 2} onClick={() => save(true)}>Join</button>
          )}
        </div>
        {me.rules.category_boards_enabled && (
          <label className="small cx-check">
            <input type="checkbox" checked={catBoards} onChange={(e) => setCatBoards(e.target.checked)} /> Also show me on category boards
          </label>
        )}
        {msg && <p className="small" role="status" style={{ marginTop: 8 }}>{msg}</p>}
      </div>

      <div className="cx-filters">
        <div className="cx-seg" role="tablist">
          {[["streak", "Streak"], ["days", "Last 30 days"], ["points", "Points"]].map(([k, l]) => (
            <button key={k} role="tab" aria-selected={!category && metric === k} className={!category && metric === k ? "on" : ""} onClick={() => { setCategory(""); setMetric(k); }}>{l}</button>
          ))}
        </div>
        {me.rules.category_boards_enabled && (
          <select className="cx-input" aria-label="Category" value={category} onChange={(e) => setCategory(e.target.value)} style={{ maxWidth: 260 }}>
            <option value="">All categories</option>
            {catList.map((c) => <option key={c.id} value={c.slug}>{c.name}</option>)}
          </select>
        )}
      </div>

      {board.error && <div className="form-card"><p>{board.error.message}</p></div>}
      {board.loading && !board.data && <div className="cx-skel" aria-busy="true" />}
      {board.data && (
        <div className="form-card cx-board">
          {board.data.entries.length === 0 ? (
            <div className="cx-empty">
              <Icon n="flame" s={28} />
              <p>No one on this board yet. Join and be the first.</p>
            </div>
          ) : (
            <ol>
              {board.data.entries.map((e) => (
                <li key={e.rank + e.alias} className={e.is_me ? "me" : ""}>
                  <span className="cx-pos">{e.rank}</span>
                  <span className="cx-alias">
                    <b className={e.frame ? "framed" : ""}>{e.alias}</b>
                    <span className="small">{e.tier_name ?? ""}</span>
                  </span>
                  <span className="cx-val">{e.value.toLocaleString()} <span className="small">{unit}</span></span>
                </li>
              ))}
            </ol>
          )}
          {board.data.me && !board.data.me.listed && (
            <p className="small cx-mine">
              You: {board.data.me.value.toLocaleString()} {unit}
              {board.data.me.rank ? ` · position ${board.data.me.rank}` : me.leaderboard.opt_in ? "" : " · join to be ranked"}
            </p>
          )}
        </div>
      )}
    </>
  );
}
