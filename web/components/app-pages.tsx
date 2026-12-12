"use client";
/* The core app pages, redesigned as one system (Dec 2026): Home, Explore,
   Search, Categories, Sessions, a session, Downloads, History and Favorites.
   Styles live in app/refine.css under "App pages" (prefix .ap-). */
import React, { useEffect, useMemo, useRef, useState } from "react";
import Link from "next/link";
import { useRouter, useSearchParams } from "next/navigation";
import { Icon, CatIcon } from "./ui";
import { PlayBtn, PlayChip, PlaySessionBtn, FavBtn, MixBtn } from "./islands";
import { WfCard, WfTile, Head, HandoffCard } from "./app";
import { TrialCard } from "./trial";
import { useApp, mutate } from "@/lib/store";
import { useSearch } from "@/lib/ui";
import { useAuth } from "@/lib/auth-context";
import { useApiData } from "@/lib/app-api";
import { CATEGORIES, CONFESSIONS, catBySlug, confBySlug, sessionsFor, ALL_SESSIONS, sessionBySlug, CAT_IMAGES, CURATIONS, MOMENTS, MOODS, PACKS } from "@/lib/data";

type Conf = (typeof CONFESSIONS)[number];
const img = (slug: string) => (CAT_IMAGES[slug] ? `/assets/${CAT_IMAGES[slug]}` : "");
const slugOf = (name: string) => CATEGORIES.find((c) => c.name === name)?.slug || "";

/* ---- Moments ------------------------------------------------------------- */

const MOMENT_META: Record<string, { icon: string; when: string; photo: string }> = {
  "five-am": { icon: "sun", when: "Early morning", photo: "/assets/cat-hope.jpg" },
  "hard-conversation": { icon: "msg", when: "Before you speak", photo: "/assets/cat-relationships.jpg" },
  "bad-news": { icon: "shield", when: "When it lands", photo: "/assets/journal-1.jpg" },
  "cant-sleep": { icon: "moon", when: "Late at night", photo: "/assets/cat-wisdom.jpg" },
};

/** A moment as a photo card: when it's for, what it holds, one action. */
export function MomentCard({ m, compact }: { m: (typeof MOMENTS)[number]; compact?: boolean }) {
  const meta = MOMENT_META[m.id] || { icon: "clock", when: "Any time", photo: img(m.cats[0]) };
  const names = m.cats.map((s) => catBySlug(s)?.name).filter(Boolean) as string[];
  return (
    <article className={"ap-moment" + (compact ? " compact" : "")}>
      <img src={meta.photo} alt="" loading="lazy" />
      <span className="ap-moment-scrim" aria-hidden="true" />
      <span className="ap-moment-when"><Icon n={meta.icon} s={13} /> {meta.when}</span>
      <div className="ap-moment-body">
        <h3>{m.title}</h3>
        <p>{m.desc}</p>
        {!compact && <ul className="ap-moment-cats" aria-label="Areas in this moment">{names.map((n) => <li key={n}>{n}</li>)}</ul>}
        <div className="ap-moment-foot">
          <MixBtn cats={m.cats} light small label="Play" />
          <span className="ap-moment-len">{names.length} confessions</span>
        </div>
      </div>
    </article>
  );
}


function MoodCard({ mood }: { mood: (typeof MOODS)[number] }) {
  const name = mood.title;
  return (
    <article className="ap-mood">
      <span className="ap-mood-ic" aria-hidden="true"><Icon n={mood.icon || "wave"} s={20} /></span>
      <h3>{name}</h3>
      <p>{mood.desc}</p>
      <div className="ap-mood-links">{mood.cats.map((s) => { const c = catBySlug(s); return c ? <Link key={s} href={`/app/categories/${s}`}><CatIcon slug={s} s={13} /> {c.name}</Link> : null; })}</div>
      <MixBtn cats={mood.cats} small label={`Play ${name.toLowerCase()}`} />
    </article>
  );
}

/** One card per area with its three lengths, instead of three near-identical rows. */
function SessionAreaCard({ slug, minutes }: { slug: string; minutes?: number }) {
  const c = catBySlug(slug); if (!c) return null;
  const list = sessionsFor(slug);
  const pick = list.find((s) => s.minutes === minutes) || list[0];
  return (
    <article className="ap-sess">
      <Link className="ap-sess-art" href={`/app/categories/${slug}`} tabIndex={-1} aria-hidden="true">
        {img(slug) && <img src={img(slug)} alt="" loading="lazy" />}
        <span className="ap-chip-ic"><CatIcon slug={slug} s={16} /></span>
      </Link>
      <div className="ap-sess-body">
        <Link className="ap-sess-title" href={`/app/categories/${slug}`}>{c.name}</Link>
        <p>{c.tagline}</p>
        <div className="ap-lengths" role="group" aria-label={`${c.name} session length`}>
          {list.map((s) => <Link key={s.slug} href={`/app/sessions/${s.slug}`} className={s.minutes === pick?.minutes ? "on" : ""}>{s.minutes} min</Link>)}
        </div>
        {pick && <PlaySessionBtn slug={pick.slug} compact label={`Play the ${pick.minutes}-minute ${c.name} session`} />}
      </div>
    </article>
  );
}

function Section({ title, sub, link, children }: { title: string; sub?: string; link?: [string, string]; children: React.ReactNode }) {
  return (
    <section className="ap-section">
      <div className="ap-section-head">
        <div><h2>{title}</h2>{sub && <p>{sub}</p>}</div>
        {link && <Link className="ap-more" href={link[0]}>{link[1]} <Icon n="arrow" s={13} /></Link>}
      </div>
      {children}
    </section>
  );
}

/* ---- Home ---------------------------------------------------------------- */

const greet = () => { const h = new Date().getHours(); return h < 12 ? "Good morning" : h < 17 ? "Good afternoon" : "Good evening"; };

function onePerArea(pool: Conf[], n: number) {
  const seen = new Set<string>();
  const firsts = pool.filter((c) => (seen.has(c.category) ? false : (seen.add(c.category), true)));
  return (firsts.length >= n ? firsts : [...firsts, ...pool.filter((c) => !firsts.includes(c))]).slice(0, n);
}

export function AppHomePage() {
  const st = useApp(); const u = st.user!;
  const openSearch = useSearch();
  const todays = CONFESSIONS[new Date().getDate() % CONFESSIONS.length];
  const todaySlug = slugOf(todays.category) || "peace";
  const areas = (u.interests?.length ? u.interests : CURATIONS["starter-interests"] || CATEGORIES.slice(0, 6).map((c) => c.slug)).filter((s) => catBySlug(s));
  const names = areas.map((s) => catBySlug(s)!.name);
  const pool = CONFESSIONS.filter((c) => names.includes(c.category));
  const featured = onePerArea(pool.length >= 4 ? pool : CONFESSIONS, 8).filter((c) => c.slug !== todays.slug).slice(0, 4);
  const recent = st.history.filter((h, i, a) => a.findIndex((x) => x.slug === h.slug) === i).slice(0, 3);
  const days = new Set(st.history.map((h) => new Date(h.at).toDateString())).size;
  const sc = todays.scriptures[0];
  return (
    <div className="ap-page">
      <header className="ap-greet">
        <div>
          <span className="ap-date">{new Date().toLocaleDateString(undefined, { weekday: "long", month: "long", day: "numeric" })}</span>
          <h1>{greet()}, {u.name.split(" ")[0]}</h1>
        </div>
        <div className="ap-greet-actions">
          <button className="ap-search-btn" onClick={openSearch}><Icon n="search" s={16} /><span>Search confessions, areas, verses</span><kbd>/</kbd></button>
          <Link className="ap-icon-btn" href="/app/notifications" aria-label="Notifications"><Icon n="bell" s={18} /></Link>
        </div>
      </header>

      <div className="ap-home-top">
        <article className="ap-today">
          {img(todaySlug) && <img src={img(todaySlug)} alt="" />}
          <span className="ap-today-scrim" aria-hidden="true" />
          <div className="ap-today-body">
            <span className="ap-kicker"><CatIcon slug={todaySlug} s={14} /> Today’s confession · {todays.category}</span>
            <h2>{todays.title}</h2>
            <p>“{todays.medium}”</p>
            {sc && <span className="ap-ref">{sc.book} {sc.chapter}:{sc.verse}</span>}
            <div className="ap-today-actions">
              <PlayBtn slug={todays.slug} label="Play now" />
              <Link className="btn btn-ghost-light" href={`/app/confessions/${todays.slug}`}>Read the words</Link>
              <span className="ap-today-fav"><FavBtn slug={todays.slug} /></span>
            </div>
          </div>
        </article>
        <aside className="ap-practice" aria-label="Your practice">
          <div className="ap-practice-head"><h2>Your practice</h2><Link href="/app/streaks">Details</Link></div>
          <div className="ap-streak"><Icon n="flame" s={22} /><div><b>{st.streak.count}</b><span>day streak</span></div></div>
          <div className="ap-practice-stats">
            <Link href="/app/favorites"><b>{st.favs.length}</b><span>saved</span></Link>
            <Link href="/app/history"><b>{days}</b><span>{days === 1 ? "day listened" : "days listened"}</span></Link>
          </div>
          <Link className="btn btn-primary btn-block" href="/app/session-builder"><Icon n="plus" s={13} /> Build a session</Link>
        </aside>
      </div>

      {recent.length > 0 && (
        <Section title="Pick up where you left off" link={["/app/history", "History"]}>
          <div className="ap-continue">{recent.map((h) => (
            <div className="ap-row" key={h.slug}>
              <Link className="ap-thumb" href={`/app/confessions/${h.slug}`} tabIndex={-1} aria-hidden="true">{img(slugOf(h.category)) && <img src={img(slugOf(h.category))} alt="" loading="lazy" />}</Link>
              <div className="ap-row-main"><Link href={`/app/confessions/${h.slug}`}>{h.title}</Link><span>{h.category}</span></div>
              <PlayChip slug={h.slug} />
            </div>))}
          </div>
        </Section>
      )}

      <Section title="For the moment you’re in" sub="Short sets for the times words matter most." link={["/app/explore", "Explore"]}>
        <div className="ap-moments">{MOMENTS.map((m) => <MomentCard key={m.id} m={m} compact />)}</div>
      </Section>

      <Section title="Picked for your areas" link={["/app/confessions", "All confessions"]}>
        <div className="wf-grid ap-grid-4">{featured.map((c) => <WfCard key={c.slug} c={c} />)}</div>
      </Section>

      <Section title="Your areas" link={["/app/categories", "All 39"]}>
        <div className="wf-tiles ap-tiles-6">{areas.slice(0, 6).map((s) => <WfTile key={s} c={catBySlug(s)!} />)}</div>
      </Section>

      <TrialCard compact />
      <HandoffCard />
    </div>
  );
}

/* ---- Explore ------------------------------------------------------------- */

export function ExplorePage() {
  const picks = (CURATIONS["starter-interests"] || CATEGORIES.map((c) => c.slug)).filter((s) => sessionsFor(s).length).slice(0, 4);
  return (
    <div className="ap-page">
      <Head title="Explore" sub="Choose a moment, a mood, or a path through the library." right={<Link className="btn btn-primary btn-sm" href="/app/session-builder"><Icon n="plus" s={13} /> Build a session</Link>} />
      <Section title="For the moment you’re in" sub="Four short sets, each a confession from every area it holds.">
        <div className="ap-moments">{MOMENTS.map((m) => <MomentCard key={m.id} m={m} />)}</div>
      </Section>
      <Section title="By how you feel">
        <div className="ap-moods">{MOODS.map((m) => <MoodCard key={m.id} mood={m} />)}</div>
      </Section>
      <Section title="Guided sessions" sub="Five, ten or fifteen minutes. Same reviewed words." link={["/app/sessions", "All sessions"]}>
        <div className="ap-sessions">{picks.map((s) => <SessionAreaCard key={s} slug={s} />)}</div>
      </Section>
      <Section title="Every area of life" link={["/app/categories", `All ${CATEGORIES.length}`]}>
        <div className="wf-tiles ap-tiles-6">{CATEGORIES.slice(0, 12).map((c) => <WfTile key={c.slug} c={c} />)}</div>
      </Section>
    </div>
  );
}

/* ---- Search -------------------------------------------------------------- */

type Hit = { kind: "Confession" | "Area" | "Session" | "Scripture"; title: string; sub: string; href: string; slug: string; conf?: string };
const KINDS: [string, string][] = [["all", "All"], ["Confession", "Confessions"], ["Area", "Areas"], ["Session", "Sessions"], ["Scripture", "Scripture"]];
const TRY = ["peace", "Psalm 23", "sleep", "provision", "fear", "Philippians 4", "marriage", "healing"];

function runSearch(raw: string): Hit[] {
  const q = raw.trim().toLowerCase(); if (!q) return [];
  const hits: Hit[] = [];
  CATEGORIES.filter((c) => (c.name + " " + c.tagline + " " + c.description).toLowerCase().includes(q))
    .forEach((c) => hits.push({ kind: "Area", title: c.name, sub: c.tagline, href: `/app/categories/${c.slug}`, slug: c.slug }));
  CONFESSIONS.filter((c) => (c.title + " " + c.short + " " + c.category).toLowerCase().includes(q))
    .forEach((c) => hits.push({ kind: "Confession", title: c.title, sub: `${c.category} · ${c.short}`, href: `/app/confessions/${c.slug}`, slug: slugOf(c.category), conf: c.slug }));
  const m = q.match(/^((?:[1-3]\s)?[a-z]+)\.?\s*(\d+)?/);
  if (m) {
    const book = m[1]; const ch = m[2] ? Number(m[2]) : null;
    CONFESSIONS.filter((c) => c.scriptures.some((s) => s.book.toLowerCase().startsWith(book) && (ch === null || s.chapter === ch)))
      .forEach((c) => { const s = c.scriptures.find((x) => x.book.toLowerCase().startsWith(book))!; hits.push({ kind: "Scripture", title: `${s.book} ${s.chapter}:${s.verse}`, sub: `Stands behind “${c.title}”`, href: `/app/confessions/${c.slug}`, slug: slugOf(c.category), conf: c.slug }); });
  }
  ALL_SESSIONS.filter((s) => (s.title + " " + s.description).toLowerCase().includes(q)).slice(0, 12)
    .forEach((s) => hits.push({ kind: "Session", title: s.title, sub: `${s.minutes} min · ${catBySlug(s.category)?.name || ""}`, href: `/app/sessions/${s.slug}`, slug: s.category }));
  return hits;
}

export function SearchAppPage() {
  const sp = useSearchParams(); const router = useRouter(); const st = useApp();
  const [q, setQ] = useState(sp.get("q") || "");
  const [kind, setKind] = useState("all");
  const input = useRef<HTMLInputElement>(null);
  useEffect(() => { input.current?.focus(); }, []);
  const hits = useMemo(() => runSearch(q), [q]);
  const counts = useMemo(() => { const n: Record<string, number> = { all: hits.length }; hits.forEach((h) => { n[h.kind] = (n[h.kind] || 0) + 1; }); return n; }, [hits]);
  const shown = kind === "all" ? hits : hits.filter((h) => h.kind === kind);
  const remember = (term: string) => { const t = term.trim(); if (t) mutate((s) => { s.recentSearches = [t, ...s.recentSearches.filter((x) => x !== t)].slice(0, 6); }); };
  const go = (term: string) => { setQ(term); setKind("all"); remember(term); router.replace(`/app/search?q=${encodeURIComponent(term)}`); };
  return (
    <div className="ap-page">
      <Head title="Search" sub="Confessions, areas of life, sessions and the Scripture behind them." />
      <form className="ap-search" role="search" onSubmit={(e) => { e.preventDefault(); go(q); }}>
        <Icon n="search" s={20} />
        <input ref={input} type="search" value={q} onChange={(e) => { setQ(e.target.value); setKind("all"); }} placeholder="Try “peace”, “Psalm 23” or “sleep”" aria-label="Search I CONFESS" />
        {q && <button type="button" className="ap-search-clear" aria-label="Clear search" onClick={() => { setQ(""); router.replace("/app/search"); input.current?.focus(); }}><Icon n="x" s={14} /></button>}
        <button className="btn btn-primary" type="submit">Search</button>
      </form>

      {!q.trim() ? (
        <div className="ap-search-idle">
          {st.recentSearches.length > 0 && <div className="ap-chipset"><h3>Recent</h3><div>{st.recentSearches.map((r) => <button key={r} className="ap-chip" onClick={() => go(r)}><Icon n="clock" s={13} /> {r}</button>)}</div></div>}
          <div className="ap-chipset"><h3>Try</h3><div>{TRY.map((r) => <button key={r} className="ap-chip" onClick={() => go(r)}><Icon n="search" s={13} /> {r}</button>)}</div></div>
          <Section title="Browse by area" link={["/app/categories", `All ${CATEGORIES.length}`]}>
            <div className="wf-tiles ap-tiles-6">{CATEGORIES.slice(0, 12).map((c) => <WfTile key={c.slug} c={c} />)}</div>
          </Section>
        </div>
      ) : (
        <>
          <div className="ap-tabs" role="tablist" aria-label="Filter results">
            {KINDS.map(([id, label]) => <button key={id} role="tab" aria-selected={kind === id} className={kind === id ? "on" : ""} onClick={() => setKind(id)} disabled={id !== "all" && !counts[id]}>{label}<span>{counts[id] || 0}</span></button>)}
          </div>
          <p className="ap-result-count" aria-live="polite">{shown.length} result{shown.length === 1 ? "" : "s"} for “{q.trim()}”</p>
          {shown.length ? (
            <div className="ap-results">{shown.slice(0, 60).map((h, i) => (
              <div className="ap-row ap-hit" key={h.kind + h.href + i}>
                <Link className={"ap-thumb" + (h.kind === "Area" ? " icon" : "")} href={h.href} tabIndex={-1} aria-hidden="true">
                  {h.kind === "Area" ? <CatIcon slug={h.slug} s={20} /> : img(h.slug) && <img src={img(h.slug)} alt="" loading="lazy" />}
                </Link>
                <div className="ap-row-main"><Link href={h.href} onClick={() => remember(q)}>{h.title}</Link><span>{h.sub}</span></div>
                <span className="ap-kind">{h.kind}</span>
                {h.conf ? <PlayChip slug={h.conf} /> : <Link className="ap-go" href={h.href} aria-label={"Open " + h.title}><Icon n="chevR" s={16} /></Link>}
              </div>))}
            </div>
          ) : (
            <div className="ap-empty">
              <span className="ap-empty-ic"><Icon n="search" s={26} /></span>
              <h3>Nothing matches “{q.trim()}”</h3>
              <p>Check the spelling, search a book and chapter like “Romans 8”, or try one of these.</p>
              <div className="ap-chipset center"><div>{TRY.slice(0, 5).map((r) => <button key={r} className="ap-chip" onClick={() => go(r)}>{r}</button>)}</div></div>
            </div>
          )}
        </>
      )}
    </div>
  );
}

/* ---- Categories ---------------------------------------------------------- */

export function CategoriesAppPage() {
  const st = useApp();
  const [f, setF] = useState("");
  const mine = (st.user?.interests || []).filter((s) => catBySlug(s));
  const list = CATEGORIES.filter((c) => (c.name + " " + c.tagline).toLowerCase().includes(f.trim().toLowerCase()));
  return (
    <div className="ap-page">
      <Head title="Categories" sub={`${CATEGORIES.length} areas of life, each with reviewed confessions and guided sessions.`} right={
        <label className="ap-filter"><Icon n="search" s={15} /><input value={f} onChange={(e) => setF(e.target.value)} placeholder="Filter areas" aria-label="Filter areas" /></label>} />
      {!f && mine.length > 0 && <Section title="Your areas"><div className="wf-tiles ap-tiles-6">{mine.map((s) => <WfTile key={s} c={catBySlug(s)!} />)}</div></Section>}
      <Section title={f ? `${list.length} match${list.length === 1 ? "" : "es"}` : "All areas"}>
        {list.length ? <div className="wf-tiles ap-tiles-6">{list.map((c) => <WfTile key={c.slug} c={c} />)}</div>
          : <div className="ap-empty"><span className="ap-empty-ic"><Icon n="grid" s={26} /></span><h3>No area called “{f}”</h3><p>Try a broader word, like “family” or “work”.</p><button className="btn btn-ghost btn-sm" onClick={() => setF("")}>Clear filter</button></div>}
      </Section>
    </div>
  );
}

/* ---- Sessions ------------------------------------------------------------ */

export function SessionsAppPage() {
  const [len, setLen] = useState<number | undefined>(undefined);
  const areas = [...new Set(ALL_SESSIONS.map((s) => s.category))];
  return (
    <div className="ap-page">
      <Head title="Sessions" sub="Confessions, Scripture and a moment of stillness, sized to the time you have." right={<Link className="btn btn-primary btn-sm" href="/app/session-builder"><Icon n="plus" s={13} /> Build your own</Link>} />
      <div className="ap-tabs" role="group" aria-label="Session length">
        {([[undefined, "Any length"], [5, "5 min"], [10, "10 min"], [15, "15 min"]] as [number | undefined, string][]).map(([m, l]) => <button key={l} aria-pressed={len === m} className={len === m ? "on" : ""} onClick={() => setLen(m)}>{l}</button>)}
      </div>
      <div className="ap-sessions">{areas.map((s) => <SessionAreaCard key={s} slug={s} minutes={len} />)}</div>
      <Section title="Packs for a season" sub="A confession from each area, queued together. Save them offline in the mobile app.">
        <div className="ap-packs">{PACKS.map((p) => (
          <article className="ap-pack" key={p.id}>
            <div className="ap-pack-art" aria-hidden="true">{p.cats.slice(0, 4).map((s) => <span key={s}>{img(s) && <img src={img(s)} alt="" loading="lazy" />}</span>)}</div>
            <div className="ap-pack-body">
              <span className="ap-kicker dark">Pack · {p.cats.length} areas</span>
              <h3>{p.title}</h3><p>{p.desc}</p>
              <div className="ap-pack-tags">{p.cats.map((s) => <span key={s}><CatIcon slug={s} s={12} /> {catBySlug(s)?.name}</span>)}</div>
              <div className="ap-pack-actions"><MixBtn cats={p.cats} small label="Play pack" /><Link className="btn btn-ghost btn-sm" href="/download"><Icon n="dl" s={13} /> Offline in the app</Link></div>
            </div>
          </article>))}
        </div>
      </Section>
    </div>
  );
}

/** One session: the area photo, its length, and the confessions in order. */
export function SessionAppPage({ slug }: { slug: string }) {
  const s = sessionBySlug(slug);
  if (!s) return <div className="ap-empty"><span className="ap-empty-ic"><Icon n="info" s={26} /></span><h3>Session not found</h3><p>It may have been renamed.</p><Link className="btn btn-primary btn-sm" href="/app/sessions">All sessions</Link></div>;
  const cat = catBySlug(s.category)!;
  const verses = [...new Set(s.items.flatMap((c) => c.scriptures.map((x) => `${x.book} ${x.chapter}:${x.verse}`)))].slice(0, 6);
  return (
    <div className="ap-page">
      <nav className="crumbs" aria-label="Breadcrumb"><Link href="/app/sessions">Sessions</Link><Icon n="chevR" s={12} /><Link href={`/app/categories/${cat.slug}`}>{cat.name}</Link><Icon n="chevR" s={12} /><span aria-current="page">{s.minutes} min</span></nav>
      <article className="ap-today ap-session-hero">
        {img(cat.slug) && <img src={img(cat.slug)} alt="" />}
        <span className="ap-today-scrim" aria-hidden="true" />
        <div className="ap-today-body">
          <span className="ap-kicker"><CatIcon slug={cat.slug} s={14} /> Guided session · {cat.name}</span>
          <h2>{s.title}</h2>
          <p>{s.items.length} reviewed {cat.name.toLowerCase()} confession{s.items.length === 1 ? "" : "s"}, each with its Scripture, then a moment of stillness.</p>
          <dl className="ap-facts"><div><dt>Length</dt><dd>{s.minutes} min</dd></div><div><dt>Confessions</dt><dd>{s.items.length}</dd></div><div><dt>Ends with</dt><dd>Stillness</dd></div></dl>
          <div className="ap-today-actions"><PlaySessionBtn slug={s.slug} big label="Start session" /><Link className="btn btn-ghost-light" href="/download"><Icon n="dl" s={14} /> Offline in the app</Link></div>
        </div>
      </article>
      <div className="ap-two">
        <Section title="In this session">
          <ol className="ap-steps">{s.items.map((c, i) => (
            <li key={c.slug + i}><span className="ap-step-n">{i + 1}</span><div className="ap-row-main"><Link href={`/app/confessions/${c.slug}`}>{c.title}</Link><span>{c.short}</span></div><PlayChip slug={c.slug} /></li>))}
          </ol>
        </Section>
        <aside className="ap-side-card">
          <h3>Other lengths</h3>
          <div className="ap-lengths">{sessionsFor(cat.slug).map((x) => <Link key={x.slug} href={`/app/sessions/${x.slug}`} className={x.slug === s.slug ? "on" : ""}>{x.minutes} min</Link>)}</div>
          {verses.length > 0 && <><h3>Scripture behind it</h3><ul className="ap-verses">{verses.map((v) => <li key={v}><Icon n="book" s={13} /> {v}</li>)}</ul></>}
        </aside>
      </div>
    </div>
  );
}

/* ---- Downloads ----------------------------------------------------------- */

export function DownloadsAppPage() {
  const auth = useAuth();
  const list = useApiData<{ downloads: { id: string; title?: string; duration_seconds: number; expires_at?: string }[]; limit: number; used: number }>(auth.token, "/me/downloads");
  const d = list.data;
  const pct = d && d.limit ? Math.min(100, Math.round((d.used / d.limit) * 100)) : 0;
  return (
    <div className="ap-page">
      <Head title="Downloads" sub="Confessions you saved for offline listening in the mobile app." />
      <section className="ap-offline">
        <div className="ap-offline-copy">
          <span className="ap-kicker"><Icon n="dl" s={14} /> Offline listening · Premium</span>
          <h2>Keep the words when the signal drops.</h2>
          <ul>
            <li><Icon n="check" s={15} /> Save any confession or session in the I CONFESS app.</li>
            <li><Icon n="check" s={15} /> Listen on flights, commutes and bad-network mornings.</li>
            <li><Icon n="check" s={15} /> Everything you save shows up here too.</li>
          </ul>
          <div className="ap-today-actions"><Link className="btn btn-light" href="/download">Get the app</Link><Link className="btn btn-ghost-light" href="/app/subscription">See Premium</Link></div>
        </div>
        {d && d.limit > 0 && (
          <div className="ap-slots" aria-label="Offline slots">
            <b>{d.used}<span> / {d.limit}</span></b><span>offline slots used</span>
            <div className="ap-meter"><i style={{ width: `${pct}%` }} /></div>
          </div>
        )}
      </section>
      {list.loading ? <p className="small" role="status">Loading your downloads…</p>
        : list.error ? <div className="feature-notice" role="alert"><p>{list.error.message}</p><button className="btn btn-ghost btn-sm" onClick={list.reload}>Retry</button></div>
        : d && d.downloads.length ? (
          <Section title="On your phone">
            <div className="ap-results">{d.downloads.map((x) => (
              <div className="ap-row" key={x.id}>
                <span className="ap-thumb icon" aria-hidden="true"><Icon n="headphones" s={20} /></span>
                <div className="ap-row-main"><b>{x.title || "Confession"}</b><span>{Math.round(x.duration_seconds / 60) || 1} min{x.expires_at ? ` · offline until ${new Date(x.expires_at).toLocaleDateString()}` : ""}</span></div>
                <span className="ap-kind">Offline</span>
              </div>))}
            </div>
          </Section>
        ) : (
          <div className="ap-empty slim">
            <span className="ap-empty-ic"><Icon n="dl" s={24} /></span>
            <h3>Nothing saved offline yet</h3>
            <p>In the mobile app, tap the download icon on any confession. It will be listed here.</p>
          </div>
        )}
    </div>
  );
}

/* ---- History & Favorites ------------------------------------------------- */

function dayLabel(t: number) {
  const d = new Date(t); const today = new Date(); const y = new Date(Date.now() - 864e5);
  if (d.toDateString() === today.toDateString()) return "Today";
  if (d.toDateString() === y.toDateString()) return "Yesterday";
  return d.toLocaleDateString(undefined, { weekday: "long", month: "short", day: "numeric" });
}

function StartHere({ title }: { title: string }) {
  return (
    <Section title={title}>
      <div className="ap-moments two">{MOMENTS.slice(0, 2).map((m) => <MomentCard key={m.id} m={m} compact />)}</div>
    </Section>
  );
}

export function HistoryAppPage() {
  const st = useApp();
  const h = st.history;
  if (!h.length) return (
    <div className="ap-page">
      <Head title="History" sub="Everything you’ve listened to, kept on this account only." />
      <div className="ap-empty">
        <span className="ap-empty-ic"><Icon n="clock" s={26} /></span>
        <h3>Nothing played yet</h3>
        <p>Play a confession or start a session and it will appear here, grouped by day.</p>
        <div className="ap-empty-actions"><Link className="btn btn-primary btn-sm" href="/app/explore">Explore</Link><Link className="btn btn-ghost btn-sm" href="/app/sessions">Browse sessions</Link></div>
      </div>
      <StartHere title="A good place to start" />
    </div>
  );
  const cnt: Record<string, number> = {}; const catCnt: Record<string, number> = {};
  h.forEach((x) => { cnt[x.slug] = (cnt[x.slug] || 0) + 1; catCnt[x.category] = (catCnt[x.category] || 0) + 1; });
  const top = Object.entries(cnt).sort((a, b) => b[1] - a[1]).slice(0, 5).map(([sl, n]) => ({ c: confBySlug(sl), n })).filter((x) => x.c);
  const topCat = Object.entries(catCnt).sort((a, b) => b[1] - a[1])[0]?.[0] || "—";
  const days = new Set(h.map((x) => new Date(x.at).toDateString())).size;
  const groups: [string, typeof h][] = [];
  h.forEach((x) => { const k = dayLabel(x.at); const g = groups.find((y) => y[0] === k); if (g) g[1].push(x); else groups.push([k, [x]]); });
  return (
    <div className="ap-page">
      <Head title="History" sub="Everything you’ve listened to, kept on this account only." right={<Link className="btn btn-ghost btn-sm" href="/app/settings/privacy">Pause history</Link>} />
      <div className="ap-stats">
        <div><b>{h.length}</b><span>plays</span></div>
        <div><b>{days}</b><span>{days === 1 ? "day listened" : "days listened"}</span></div>
        <div><b>{st.streak.count}</b><span>day streak</span></div>
        <div><b className="txt">{topCat}</b><span>most played area</span></div>
      </div>
      <div className="ap-two">
        <div>{groups.map(([label, items]) => (
          <Section key={label} title={label}>
            <div className="ap-results">{items.map((x, i) => (
              <div className="ap-row" key={x.slug + x.at + i}>
                <Link className="ap-thumb" href={`/app/confessions/${x.slug}`} tabIndex={-1} aria-hidden="true">{img(slugOf(x.category)) && <img src={img(slugOf(x.category))} alt="" loading="lazy" />}</Link>
                <div className="ap-row-main"><Link href={`/app/confessions/${x.slug}`}>{x.title}</Link><span>{x.category} · {new Date(x.at).toLocaleTimeString(undefined, { hour: "numeric", minute: "2-digit" })}</span></div>
                <PlayChip slug={x.slug} />
              </div>))}
            </div>
          </Section>))}
        </div>
        <aside className="ap-side-card">
          <h3>Most returned to</h3>
          <ol className="ap-rank">{top.map((x, i) => <li key={x.c!.slug}><span>{i + 1}</span><Link href={`/app/confessions/${x.c!.slug}`}>{x.c!.title}</Link><em>{x.n}×</em></li>)}</ol>
          <p className="ap-note">Your data only. We never publish charts of what people listen to.</p>
        </aside>
      </div>
    </div>
  );
}

export function FavoritesAppPage() {
  const st = useApp();
  const favs = st.favs.map(confBySlug).filter(Boolean) as Conf[];
  const starters = onePerArea(CONFESSIONS, 4);
  return (
    <div className="ap-page">
      <Head title="Favorites" sub={favs.length ? `${favs.length} saved confession${favs.length === 1 ? "" : "s"}` : "The words you want close."} />
      {favs.length ? <div className="wf-grid ap-grid-4">{favs.map((c) => <WfCard key={c.slug} c={c} />)}</div> : <>
        <div className="ap-empty">
          <span className="ap-empty-ic"><Icon n="heart" s={26} /></span>
          <h3>Nothing saved yet</h3>
          <p>Tap the heart on any confession to keep it here, ready to play.</p>
          <div className="ap-empty-actions"><Link className="btn btn-primary btn-sm" href="/app/confessions">Browse confessions</Link></div>
        </div>
        <Section title="Words people often save first"><div className="wf-grid ap-grid-4">{starters.map((c) => <WfCard key={c.slug} c={c} />)}</div></Section>
      </>}
    </div>
  );
}
