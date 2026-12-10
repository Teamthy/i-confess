"use client";
import React, { useEffect, useState } from "react";
import Link from "next/link";
import { usePathname, useRouter, useSearchParams } from "next/navigation";
import { Icon, IconTile, Logo, Mark, SessionTile, EmptyState, PhoneMock } from "./ui";
import { ConfTile, PlayBtn, PlayChip, PlaySessionBtn, FavBtn, ShareBtn, MixBtn, RadioBtn, SnippetBtn, Annotations } from "./islands";
import { TCard } from "./marketing";
import { useApp, mutate, track } from "@/lib/store";
import { useAudio, useToast, useSearch } from "@/lib/ui";
import { CATEGORIES, CONFESSIONS, PLANS as PLANS_LOCAL, catBySlug, confBySlug, sessionsFor, ALL_SESSIONS, sessionBySlug, buildQueue, motifStyle, queueItem, CAT_IMAGES, MOMENTS, PACKS, type Session, type QueueItem } from "@/lib/data";
import { VoiceLibrary } from "@/components/voices";
import { SoundSettings } from "./sound-settings";
import { SessionPlayer } from "./session-player";
import { SchedulePage, ScheduleReminderSettings } from "./schedules";
import { useSchedules } from "@/lib/schedule-context";
import { useAuth } from "@/lib/auth-context";
import { appApi, useApiData, newIdempotencyKey } from "@/lib/app-api";
import { addJournal, deleteJournal, addMemoryVerse, reviewMemoryVerse, libraryIndex } from "@/lib/account-sync";
import { TrialCard } from "./trial";

const SIDE_LIBRARY: [string, string, string][] = [
  ["/app", "home", "Home"],
  ["/app/categories", "book", "Categories"],
  ["/app/sessions", "layers", "Sessions"],
  ["/app/downloads", "dl", "Downloads"],
  ["/bible", "book", "Bible"],
  ["/app/voices", "mic", "Voices"],
];
const SIDE_PRACTICE: [string, string, string][] = [
  ["/app/favorites", "heart", "Favorites"],
  ["/app/history", "clock", "History"],
  ["/app/journal", "edit", "Journal"],
  ["/app/routines", "repeat", "Routines"],
  ["/app/schedule", "cal", "Schedule"],
];
const BOTTOM: [string, string, string][] = [["/app", "home", "Home"], ["/app/explore", "compass", "Explore"], ["/app/community/create", "plus", "Create"], ["/app/history", "chart", "Activity"], ["/app/profile", "user", "Profile"]];

export function AppShell({ children }: { children: React.ReactNode }) {
  const path = usePathname();
  const st = useApp();
  const openSearch = useSearch();
  const [rail, setRail] = useState(false);
  useEffect(() => {
    try { setRail(localStorage.getItem("ic-rail") === "1"); } catch { }
  }, []);
  const toggleRail = () => setRail((v) => {
    const next = !v;
    try { localStorage.setItem("ic-rail", next ? "1" : "0"); } catch { }
    return next;
  });
  const recent = st.history.slice(0, 14);
  const todayKey = new Date().toDateString();
  const recents: [string, typeof recent][] = [
    ["Today", recent.filter((h) => new Date(h.at).toDateString() === todayKey)],
    ["Earlier", recent.filter((h) => new Date(h.at).toDateString() !== todayKey)],
  ];
  const initial = ((st.user?.name || st.user?.email || "?").trim().charAt(0) || "?").toUpperCase();
  const current = (href: string) => href === "/app" ? path === "/app" : path === href || path.startsWith(`${href}/`);
  return (
    <div className="app-shell">
      <aside className={"app-side" + (rail ? " rail-collapsed" : "")}>
        <div className="side-head">
          <Logo onDark />
          <button className="side-collapse" aria-expanded={!rail} aria-label={rail ? "Expand navigation" : "Collapse navigation"} onClick={toggleRail}>
            <Icon n={rail ? "arrow" : "arrowL"} s={16} />
          </button>
        </div>

        <nav className="side-primary" aria-label="Quick actions">
          <Link className="side-item side-item-strong" href="/app/session-builder" aria-current={current("/app/session-builder") ? "page" : undefined}>
            <Icon n="plus" s={16} /> <span className="side-label">New session</span>
          </Link>
          <Link className="side-item" href="/app/explore" aria-current={current("/app/explore") ? "page" : undefined}>
            <Icon n="compass" s={16} /> <span className="side-label">Explore</span> <em className="side-badge">New</em>
          </Link>
          <button className="side-item" onClick={openSearch}><Icon n="search" s={16} /> <span className="side-label">Search</span></button>
        </nav>

        <div className="side-scroll">
          {recent.length > 0 && recents.map(([label, items]) => items.length > 0 && (
            <div className="side-group" key={label}>
              <span className="side-group-title">{label}</span>
              {items.map((h, i) => (
                <Link className="side-recent" href={`/app/confessions/${h.slug}`} key={`${h.slug}-${h.at}-${i}`} title={h.title}>
                  <span className="sr-tile"><Icon n="play" s={12} /></span>
                  <span className="sr-title">{h.title}</span>
                </Link>
              ))}
            </div>
          ))}
          <div className="side-group">
            <span className="side-group-title">Library</span>
            <nav aria-label="Library">
              {SIDE_LIBRARY.map(([h, ic, l]) => (
                <Link key={h} href={h} aria-current={current(h) ? "page" : undefined} title={l}><Icon n={ic} s={16} /> <span className="side-label">{l}</span></Link>
              ))}
            </nav>
          </div>
          <div className="side-group">
            <span className="side-group-title">Your practice</span>
            <nav aria-label="Your practice">
              {SIDE_PRACTICE.map(([h, ic, l]) => (
                <Link key={h} href={h} aria-current={current(h) ? "page" : undefined} title={l}><Icon n={ic} s={16} /> <span className="side-label">{l}</span></Link>
              ))}
            </nav>
          </div>
        </div>

        {!st.promoHidden && (
          <div className="side-promo">
            <button className="side-promo-hide" onClick={() => mutate((s) => { s.promoHidden = true; })} aria-label="Hide tour card">Hide</button>
            <Link className="side-promo-media" href="/how-it-works" aria-label="Take the 90-second tour">
              <span className="spm-play"><Icon n="play" s={16} /></span>
              <span className="spm-note">Tour · 90 seconds</span>
            </Link>
            <div className="spm-body">
              <b>See the whole thing in ninety seconds.</b>
              <p>How confessions, sessions and the reviewed library fit together — no account needed.</p>
              <div className="spm-actions">
                <Link className="textlink on-dark" href="/how-it-works">Learn more <Icon n="arrow" s={12} /></Link>
                <Link className="btn btn-light btn-sm" href="/app/session-builder">Try it now</Link>
              </div>
            </div>
          </div>
        )}

        <div className="side-account">
          <span className="side-avatar" aria-hidden="true">{initial}</span>
          <span className="side-email">{st.user ? st.user.email : "Not signed in"}</span>
          <Link className="side-gear" href="/app/profile" aria-label="Profile and settings"><Icon n="gear" s={16} /></Link>
        </div>
      </aside>
      <main className="app-main">
        {/* Phone and tablet layout: the sidebar is hidden, so the brand,
            search and notifications live in a sticky glass bar instead. */}
        <div className="app-mobilebar">
          <Link className="logo" href="/app" aria-label="I CONFESS app home"><Mark /><span className="lw"><b>I CONFESS</b></span></Link>
          <div className="amb-actions">
            <button className="icon-btn" onClick={openSearch} aria-label="Search" title="Search"><Icon n="search" s={17} /></button>
            <Link className="icon-btn" href="/app/notifications" aria-label="Notifications" title="Notifications"><Icon n="bell" s={17} /></Link>
          </div>
        </div>
        {children}
      </main>
      <div className="bottom-nav"><nav aria-label="App primary">
        {BOTTOM.map(([h, ic, l]) => l === "Create"
          ? <Link key={h} href={h} className="bn-create" aria-label="Create a confession"><span className="create-btn"><Icon n="plus" s={22} /></span></Link>
          : <Link key={h} href={h} aria-label={l} aria-current={current(h) ? "page" : undefined}><Icon n={ic} s={21} /><span className="bn-label">{l}</span></Link>)}
      </nav></div>
    </div>
  );
}

const Head = ({ title, sub, right }: { title: React.ReactNode; sub?: string; right?: React.ReactNode }) => (
  <div className="app-top"><div><h2 className="h2" style={{ fontSize: "clamp(22px,3vw,32px)" }}>{title}</h2>{sub && <p className="small" style={{ marginTop: 4 }}>{sub}</p>}</div>{right}</div>
);
const NeedAuth = () => (
  <div style={{ maxWidth: 520, margin: "40px auto" }}><EmptyState icon="lock" title="Sign in to continue" sub="This area belongs to your I CONFESS account." cta={<><Link className="btn btn-primary" href="/login">Log in</Link><Link className="btn btn-ghost" href="/register">Create account</Link></>} /></div>
);
const greet = () => { const h = new Date().getHours(); return h < 12 ? "Good morning" : h < 17 ? "Good afternoon" : "Good evening"; };
const slugOfName = (name: string) => CATEGORIES.find((c) => c.name === name)?.slug || "";
const isGentleTime = (st: ReturnType<typeof useApp>) => new Date().getHours() >= 21 || (st.history.length > 0 && Date.now() - st.history[0].at > 6 * 864e5);
const MOODS = [
  { name: "Calm", hint: "Find room to breathe.", icon: "wave", cats: ["peace", "rest", "gratitude"] },
  { name: "Focus", hint: "Choose the next faithful step.", icon: "compass", cats: ["discipline", "productivity", "direction"] },
  { name: "Sleep", hint: "Set the day down gently.", icon: "moon", cats: ["rest", "peace", "prayer"] },
  { name: "Courage", hint: "Meet the hard thing with hope.", icon: "shield", cats: ["confidence", "overcoming-fear", "breakthrough"] },
];

function MomentCard({ moment, index }: { moment: (typeof MOMENTS)[number]; index: number }) {
  return (
    <article className={`moment-card moment-${moment.id}`}>
      <div className="moment-card-meta"><span className="moment-number">{String(index + 1).padStart(2, "0")}</span><span>For this moment</span></div>
      <h4>{moment.title}</h4>
      <p>{moment.desc}</p>
      <div className="moment-card-categories" aria-label="Related categories">
        {moment.cats.slice(0, 3).map((slug) => {
          const category = catBySlug(slug);
          return category ? <span key={slug}>{category.name}</span> : null;
        })}
      </div>
      <MixBtn cats={moment.cats} label="Queue moment" />
    </article>
  );
}

function MoodCard({ mood }: { mood: (typeof MOODS)[number] }) {
  return (
    <article className={`mood-card mood-${mood.name.toLowerCase()}`}>
      <div className="mood-card-top"><span className="mood-icon"><Icon n={mood.icon} s={18} /></span><span className="mood-overline">A mood to meet</span></div>
      <h4>{mood.name}</h4>
      <p>{mood.hint}</p>
      <div className="mood-categories" aria-label={`${mood.name} categories`}>
        {mood.cats.map((slug) => {
          const category = catBySlug(slug);
          return category ? <Link className="mood-chip" key={slug} href={`/app/categories/${slug}`}>{category.name}</Link> : null;
        })}
      </div>
    </article>
  );
}

export function AppPage({ kind, slug, token }: { kind: string; slug?: string; token?: string }) {
  const st = useApp();
  const auth = useAuth();
  useEffect(() => {
    // Also re-sync when the server's display name differs from the local one,
    // so a session started before a rename (or from the email) corrects itself.
    if (auth.user && (!st.user || st.user.email !== auth.user.email || (!!auth.user.display_name && st.user.name !== auth.user.display_name))) mutate((s) => {
      s.user = { name: auth.user!.display_name || auth.user!.email.split("@")[0], email: auth.user!.email, plan: "free", interests: s.user?.email === auth.user!.email ? s.user.interests : [] };
    });
  }, [auth.user, st.user?.email, st.user?.name]);
  const needsAuth = !["player", "shared"].includes(kind);
  useEffect(() => { }, [kind, slug]);
  if (needsAuth && !st.user) return <NeedAuth />;
  const page = <AppPageBody kind={kind} slug={slug} token={token} />;
  // Settings sub-pages share one frame: a section nav beside the content, so
  // a single short form never floats alone in a wide window.
  return SETTINGS_NAV.some(([h]) => SETTINGS_KIND[h] === kind) ? <div className="settings-layout"><SettingsNav /><div className="settings-body">{page}</div></div> : page;
}

const SETTINGS_NAV: [string, string, string, string][] = [
  ["/app/settings/account", "user", "Account", "Name, email, password"],
  ["/app/settings/privacy", "lock", "Privacy", "Defaults and your data"],
  ["/app/settings/notifications", "bell", "Notifications", "Nudges, reminders, quiet hours"],
  ["/app/settings/playback", "wave", "Voice & sound", "Voices, soundscapes, sleep timer"],
  ["/app/settings/accessibility", "eye", "Accessibility", "Text, display, motion"],
];
const SETTINGS_KIND: Record<string, string> = { "/app/settings/account": "settingsAccount", "/app/settings/privacy": "settingsPrivacy", "/app/settings/notifications": "settingsNotifications", "/app/settings/playback": "settingsPlayback", "/app/settings/accessibility": "settingsAccess" };

function SettingsNav() {
  const path = usePathname();
  return (
    <nav className="settings-nav" aria-label="Settings sections">
      <Link className="sn-back" href="/app/settings"><Icon n="gear" s={14} /> All settings</Link>
      {SETTINGS_NAV.map(([h, ic, l]) => <Link key={h} href={h} aria-current={path === h ? "page" : undefined}><Icon n={ic} s={16} /> {l}</Link>)}
    </nav>
  );
}

function AppPageBody({ kind, slug, token }: { kind: string; slug?: string; token?: string }) {
  const st = useApp();
  switch (kind) {
    case "home": return <AppHome />;
    case "explore": return <>
      <Head title="Explore" sub="Choose a moment, a mood, or a path through the library." right={<Link className="btn btn-primary btn-sm" href="/app/session-builder"><Icon n="plus" s={13} /> Build a session</Link>} />
      <section className="app-section explore-section" aria-labelledby="moments-title">
        <div className="explore-section-head"><div><span className="explore-overline">Start where you are</span><h3 id="moments-title">Moments</h3></div><p>Short, ready-made queues for the point you are at today.</p></div>
        <div className="moment-grid">{MOMENTS.map((moment, index) => <MomentCard key={moment.id} moment={moment} index={index} />)}</div>
      </section>
      <section className="app-section explore-section" aria-labelledby="moods-title">
        <div className="explore-section-head"><div><span className="explore-overline">Follow a feeling</span><h3 id="moods-title">Moods</h3></div><p>Open a category that fits what you need more of.</p></div>
        <div className="mood-grid">{MOODS.map((mood) => <MoodCard key={mood.name} mood={mood} />)}</div>
      </section>
      <div className="app-section"><div className="section-head"><h3>Categories</h3><Link className="textlink" href="/app/categories">View all <Icon n="arrow" s={12} /></Link></div><div className="tgrid snap">{CATEGORIES.slice(0, 8).map((c) => <TCard key={c.slug} c={c} />)}</div></div>
      <div className="app-section"><div className="section-head"><h3>Sessions</h3><Link className="textlink" href="/app/sessions">View all <Icon n="arrow" s={12} /></Link></div><div className="card-row three snap">{ALL_SESSIONS.slice(0, 6).map((s) => <SessionTile key={s.slug} s={s} />)}</div></div>
    </>;
    case "categories": return <><Head title="Categories" sub="39 areas of life" /><div className="tgrid">{CATEGORIES.map((c) => <TCard key={c.slug} c={c} />)}</div></>;
    case "category": return <AppCategory slug={slug!} />;
    case "confessions": return <><Head title="Confessions" sub="The reviewed library" /><div className="grid4">{CONFESSIONS.map((c) => <ConfTile key={c.slug} c={c} />)}</div></>;
    case "confession": return <AppConfession slug={slug!} />;
    case "sessions": return <><Head title="Sessions" sub="Assembled to fit your minutes" right={<Link className="btn btn-primary btn-sm" href="/app/session-builder"><Icon n="plus" s={12} /> Build</Link>} />
      <div className="app-section" style={{ marginTop: 0, marginBottom: 24 }}><div className="section-head"><h3>Offline mixtapes · Premium</h3></div><div className="card-row snap">{PACKS.map((p) => <PackCard key={p.id} id={p.id} title={p.title} desc={p.desc} cats={p.cats} />)}</div></div>
      <div className="card-row three">{ALL_SESSIONS.map((s) => <SessionTile key={s.slug} s={s} />)}</div></>;
    case "session": return <AppSession slug={slug!} />;
    case "builder": return <Builder />;
    case "player": return <React.Suspense fallback={<div className="form-card" role="status">Loading player…</div>}><SessionPlayer /></React.Suspense>;
    case "voices": return <VoiceLibrary inApp />;
    case "voice": return <AppPage kind="voices" />;
    case "journal": return <JournalApp />;
    case "memory": return <MemoryApp />;
    case "partners": return <PartnersApp />;
    case "family": return <FamilyApp />;
    case "languages": return <LanguagesApp />;
    case "widget": return <WidgetApp />;
    case "wrapped": return <WrappedApp />;
    case "history": { const cnt: Record<string, number> = {}; st.history.forEach((h) => { cnt[h.slug] = (cnt[h.slug] || 0) + 1; }); const chart = Object.entries(cnt).sort((a, b) => b[1] - a[1]).slice(0, 5).map(([sl, n]) => ({ c: confBySlug(sl), n })).filter((x) => x.c); return <><Head title="History" sub="Everything you've returned to" />
      {chart.length > 0 && <div className="app-section" style={{ marginTop: 0, marginBottom: 24 }}><div className="section-head"><h3>Your chart — most returned to</h3></div><div className="form-card">{chart.map((x, i) => <div className="list-row" key={x.c!.slug}><div className="lr-main"><h4>{i + 1}. {x.c!.title}</h4><p>{x.c!.category} · {x.n} return{x.n === 1 ? "" : "s"}</p></div><PlayChip slug={x.c!.slug} /></div>)}</div><p className="small" style={{ marginTop: 8 }}>Your data only. We never publish global charts.</p></div>}{st.history.length ? st.history.map((h, i) => <div className="list-row" key={i}><div className="lr-main"><h4>{h.title}</h4><p>{h.category} · {new Date(h.at).toLocaleString()}</p></div><PlayChip slug={h.slug} /></div>) : <EmptyState icon="clock" title="No history yet" sub="Play a confession or start a session and it will appear here." cta={<Link className="btn btn-primary" href="/app/explore">Explore</Link>} />}</>; }
    case "favorites": { const favs = st.favs.map(confBySlug).filter(Boolean); return <><Head title="Favorites" sub="Saved words" />{favs.length ? <div className="grid4">{favs.map((c) => <ConfTile key={c!.slug} c={c!} />)}</div> : <EmptyState icon="heart" title="No favorites yet" sub="Tap the heart on any confession to keep it here." />}</>; }
    case "downloads": return <DownloadsPage />;
    case "schedule": return <SchedulePage />;
    case "routines": return <Routines />;
    case "notifications": return <><Head title="Notifications" /><div className="form-card" style={{ maxWidth: 560 }}><Switch title="Daily words" sub="A quiet nudge with today's confession" path="notifications.daily" /><Switch title="Reminders" sub="If you miss a morning, we offer the words again at midday" path="notifications.reminders" /><ScheduleReminderSettings /><Switch title="Community" sub="When a submission you follow is approved" path="notifications.community" /><Switch title="Weekly review digest" sub="One optional Sunday email: the words you returned to, plus a journal prompt. Never more." path="notifications.digest" /><div className="setting-row setting-row-wrap"><div><b>Quiet hours</b><span>Browser schedule reminders are suppressed in this window. Mobile push follows your account preference.</span></div><div style={{ display: "flex", gap: 8, alignItems: "center" }}><input type="time" defaultValue={st.settings.notifications.quietStart} style={{ width: 110 }} onChange={(e) => mutate((x) => { x.settings.notifications.quietStart = e.target.value; })} aria-label="Quiet hours start" /><span>–</span><input type="time" defaultValue={st.settings.notifications.quietEnd} style={{ width: 110 }} onChange={(e) => mutate((x) => { x.settings.notifications.quietEnd = e.target.value; })} aria-label="Quiet hours end" /></div></div></div></>;
    case "community": return <CommunityList />;
    case "communityCreate": return <CreateConfession />;
    case "communityDetail": return <CommunityDetail slug={slug!} />;
    case "profile": return <Profile />;
    case "settings": return <><Head title="Settings" sub="Everything about your account, your sound and your privacy." /><div className="icon-tile-grid">{SETTINGS_NAV.map(([h, ic, t, sub]) => <IconTile key={h} href={h} icon={ic} title={t} sub={sub} />)}<IconTile href="/app/subscription" icon="card" title="Subscription" sub="Plan, trial and billing" /></div></>;
    case "settingsAccount": return <><Head title="Account" /><div className="form-card" style={{ maxWidth: 560 }}><div className="setting-row"><div><b>Name</b><span>{st.user!.name}</span></div></div><div className="setting-row"><div><b>Email</b><span>{st.user!.email}</span></div></div><div className="setting-row"><div><b>Password</b><span>••••••••</span></div><Link className="btn btn-ghost btn-sm" href="/reset-password">Change</Link></div></div></>;
    case "settingsPrivacy": return <><Head title="Privacy" /><div className="form-card" style={{ maxWidth: 560 }}><Switch title="Private by default" sub="New confessions start private" path="privacy.privateByDefault" /><Switch title="Show streak" sub="Let your streak be visible in your profile" path="privacy.showStreak" /><Switch title="Pause history" sub="Practise without recording anything. Streaks and charts pause too." path="privacy.pauseHistory" /><div className="setting-row"><div><b>Your data</b><span>Export or delete everything</span></div><ExportBtn /></div><Switch title="Monthly auto-export" sub="A human-readable backup of your journal and confessions, emailed to you on the 1st." path="notifications.autoExport" /><div className="field" style={{ marginTop: 12 }}><label>Export email</label><input type="email" defaultValue={st.settings.notifications.autoExportEmail} placeholder="you@example.com" onBlur={(e) => mutate((x) => { x.settings.notifications.autoExportEmail = e.target.value; })} /></div></div></>;
    case "settingsNotifications": return <AppPage kind="notifications" />;
    case "settingsPlayback": return <SoundSettings />;
    case "settingsAccess": return <><Head title="Accessibility" /><div className="form-card" style={{ maxWidth: 560 }}><Switch title="Item text" sub="Show available text in the player; not synchronized to audio" path="accessibility.captions" /><Switch title="Large text" sub="Increase reading sizes" path="accessibility.largeText" /><DataSaverSwitch /><div className="setting-row"><div><b>Reduced motion</b><span>Respects your device preference automatically</span></div><span className="tag private">Auto</span></div></div></>;
    case "subscription": return <Sub manage={false} />;
    case "subscriptionManage": return <Sub manage />;
    case "search": return <SearchPage />;
    case "recommendations": { const rec = (st.user!.interests?.length ? st.user!.interests : ["peace", "healing", "faith", "finance"]).map(catBySlug); const gentle = isGentleTime(st); return <><div className="rec-band rv in" style={{ marginBottom: 24 }}><img src="/assets/immersive.jpg" alt="" loading="lazy" /><div className="rec-in"><Head title="Recommended for you" sub="Based on the categories you follow — never on hidden guesses." />{gentle && <span className="tag shared" style={{ marginTop: 8, display: "inline-block" }}>Gentler words for tonight</span>}</div></div><div className="grid4 snap">{rec.flatMap((c) => CONFESSIONS.filter((x) => x.category === c!.name && (!gentle || x.intensity <= 2)).slice(0, 2)).map((c) => <div key={c.slug} className="reason-wrap"><span className="reason-chip">because you follow {c.category}</span><ConfTile c={c} /></div>)}</div></>; }
    case "daily": { const hr = new Date().getHours(); const morning = hr >= 5 && hr < 17; const poolM = ["confidence", "purpose", "discipline", "favor", "career", "success", "direction", "leadership"]; const poolE = ["peace", "rest", "hope", "forgiveness", "gratitude", "family", "love", "prayer"]; const pool = CONFESSIONS.filter((c) => (morning ? poolM : poolE).includes(slugOfName(c.category))); const t = pool[new Date().getDate() % Math.max(pool.length, 1)] || CONFESSIONS[0]; return <><Head title="Today" sub={new Date().toLocaleDateString(undefined, { weekday: "long", month: "long", day: "numeric" })} /><div className="big-tile rv in"><div><span className="eyebrow on-dark">{morning ? "Morning liturgy" : "Evening liturgy"}</span><h3 style={{ marginTop: 8 }}>{t.title}</h3><p>“{t.medium}”</p><p className="small" style={{ marginTop: 8, color: "var(--tint2)" }}>{morning ? "Words to walk out with — spoken before the day speaks to you." : "Words to set the day down with — quieter, closer, kept."}</p></div><PlayBtn slug={t.slug} /></div><div className="form-card" style={{ marginTop: 16 }}>{t.scriptures.map((sc, i) => <div className="scripture" key={i}><b>{sc.book} {sc.chapter}:{sc.verse}</b> · {sc.translation}</div>)}</div></>; }
    case "streaks": { const days = [...new Set(st.history.map((h) => new Date(h.at).toDateString()))]; const counts: Record<string, number> = {}; st.history.forEach((h) => { const k = new Date(h.at).toDateString(); counts[k] = (counts[k] || 0) + 1; }); const cells = Array.from({ length: 84 }, (_, i) => { const d = new Date(Date.now() - (83 - i) * 864e5); const n = counts[d.toDateString()] || 0; return <span key={i} className={"rm-cell l" + Math.min(n, 3)} title={d.toDateString() + (n ? " · " + n : "")} />; }); return <><Head title="Streaks" sub="Returning is the practice — missing is human, and unpunished." /><div className="card-row snap" style={{ gridTemplateColumns: "repeat(3,1fr)" }}><div className="tile"><span className="t-meta">Current</span><h4 style={{ fontSize: 30 }}>{st.streak.count}d</h4></div><div className="tile"><span className="t-meta">Days played</span><h4 style={{ fontSize: 30 }}>{days.length}</h4></div><div className="tile"><span className="t-meta">This week</span><h4 style={{ fontSize: 30 }}>{days.slice(-7).length}</h4></div></div>
      <div className="form-card rv in" style={{ marginTop: 16, maxWidth: 640 }}><h3 className="h4" style={{ marginBottom: 12 }}>Returns map — last 12 weeks</h3><div className="returns-map">{cells}</div><p className="small" style={{ marginTop: 10 }}>A map, not a score. Empty squares are rest days, not failures.</p></div>
      {st.streak.count >= 10 && st.streak.count % 10 === 0 && <div className="form-card rv in" style={{ marginTop: 16, maxWidth: 640 }}><span className="eyebrow">Milestone reflection</span><h4 style={{ marginTop: 10 }}>{st.streak.count} returns. What changed?</h4><p className="small" style={{ marginTop: 6 }}>No badge, no confetti — a question instead. Answer it in your journal while it's fresh.</p><Link className="btn btn-primary" style={{ marginTop: 14 }} href="/app/journal">Write the reflection</Link></div>}</>; }
    case "achievements": { const n = st.history.length; const A: [string, string, string, boolean][] = [["play", "First words", "Play your first confession.", n >= 1], ["flame", "Three returns", "Come back three days running.", st.streak.count >= 3], ["heart", "A saved library", "Keep three confessions in Favorites.", st.favs.length >= 3], ["cal", "Builder", "Save a routine or a schedule.", st.routines.length >= 1 || st.schedule.length >= 1]]; const done = A.filter((a) => a[3]).length; return <><Head title="Achievements" sub="Quiet markers, not pressure." /><div className="ach-summary"><b>{done} of {A.length}</b><span>markers reached</span><div className="progress"><i style={{ width: `${(done / A.length) * 100}%` }} /></div></div><div className="ach-grid">{A.map(([ic, t, how, on]) => <div className={"ach-card" + (on ? " on" : "")} key={t}><span className="ach-ic"><Icon n={on ? ic : "lock"} s={20} /></span><span className="t-meta">{on ? "Reached" : "Not yet"}</span><h4>{t}</h4><p>{on ? "Done. Kept here quietly." : how}</p></div>)}</div></>; }
    case "shared": return <Shared token={token!} />;
    case "invite": case "referrals": return <Invite />;
    case "feedback": return <><Head title="Feedback" sub="Tell us what to fix." /><FeedbackForm /></>;
    case "support": return <><Head title="Support" sub="Answers first, and a person when you need one." /><div className="icon-tile-grid">{([["/help", "info", "Help Center", "Guides and answers"], ["/faq", "book", "FAQ", "The honest eleven"], ["/contact", "mail", "Contact", "We read everything"], ["/app/feedback", "msg", "Feedback", "Tell us what to fix"]] as [string, string, string, string][]).map(([h, ic, t, sub]) => <IconTile key={h} href={h} icon={ic} title={t} sub={sub} />)}</div></>;
    default: return <EmptyState icon="info" title="Not found" sub="This area doesn't exist in your I CONFESS." cta={<Link className="btn btn-primary" href="/app">Go home</Link>} />;
  }
}

/** Downloads everything the account holds (GET /me/export) as a JSON file. */
function ExportBtn() {
  const toast = useToast(); const auth = useAuth(); const st = useApp();
  const [busy, setBusy] = useState(false);
  const save = (data: unknown) => {
    const url = URL.createObjectURL(new Blob([JSON.stringify(data, null, 2)], { type: "application/json" }));
    const a = document.createElement("a"); a.href = url; a.download = `iconfess-export-${new Date().toISOString().slice(0, 10)}.json`; a.click();
    setTimeout(() => URL.revokeObjectURL(url), 1000);
  };
  const go = async () => {
    if (!auth.token) { save({ note: "Local data on this device only", user: st.user, favs: st.favs, history: st.history, community: st.community }); return; }
    setBusy(true);
    const r = await appApi<unknown>("/me/export", { token: auth.token });
    setBusy(false);
    if (!r.ok) { toast(r.message); return; }
    save(r.data); toast("Your data has been downloaded");
  };
  return <button className="btn btn-ghost btn-sm" onClick={go} disabled={busy}>{busy ? "Preparing…" : "Export"}</button>;
}

/** The listener's schedules (from the account when signed in). */
function HomeRoutines() {
  const sch = useSchedules();
  if (sch.loading) return <p className="small">Loading…</p>;
  if (!sch.schedules.length) return <div className="tile"><span className="t-meta">Routine</span><h4>Nothing yet</h4><p>Choose a time and a few areas, and the practice is ready when you are.</p><Link className="textlink" href="/app/schedule" style={{ marginTop: 4 }}>Set one up <Icon n="arrow" s={12} /></Link></div>;
  return (
    <div className="card-row snap" style={{ gridTemplateColumns: "repeat(2,1fr)" }}>
      {sch.schedules.slice(0, 4).map((r) => (
        <div className="tile" key={r.id}><span className="t-meta">{r.time} · {Math.round(r.duration_seconds / 60)} min</span><h4>{r.label}</h4><p>{(r.category_ids || []).map((c) => catBySlug(c)?.name).filter(Boolean).join(" · ") || (r.enabled ? "Ready when you are." : "Paused")}</p><Link className="textlink" href="/app/schedule" style={{ marginTop: 4 }}>Open <Icon n="arrow" s={12} /></Link></div>
      ))}
    </div>
  );
}

/** Streak, saved words and listening history at a glance, each a link to its page. */
function PracticeStrip() {
  const st = useApp();
  const listened = new Set(st.history.map((h) => new Date(h.at).toDateString())).size;
  const stats: [string, string, string, string, boolean][] = [
    ["/app/streaks", "flame", `${st.streak.count}`, "day streak", true],
    ["/app/favorites", "heart", `${st.favs.length}`, "saved", false],
    ["/app/history", "clock", `${listened}`, listened === 1 ? "day listened" : "days listened", false],
  ];
  return (
    <nav className="practice-strip" aria-label="Your practice at a glance">
      {stats.map(([href, ic, n, label, lead]) => (
        <Link key={href} href={href} className={"pstat" + (lead ? " lead" : "")}>
          <span className="pstat-ic" aria-hidden="true"><Icon n={ic} s={18} /></span>
          <span><b>{n}</b><span>{label}</span></span>
        </Link>
      ))}
    </nav>
  );
}

/** The home banner: three slides (today's words, the morning mix, a session
 *  sized to the day), swipeable on touch, rotating gently, paused on hover. */
function HomeHero({ todays, mixCats }: { todays: (typeof CONFESSIONS)[number]; mixCats: string[] }) {
  const [i, setI] = useState(0);
  const [paused, setPaused] = useState(false);
  const todaySlug = CATEGORIES.find((c) => c.name === todays.category)?.slug || "peace";
  const slides = [
    { eyebrow: "Today's confession", title: todays.title, sub: todays.short, img: CAT_IMAGES[todaySlug], cta: <PlayBtn slug={todays.slug} label="Play now" /> },
    { eyebrow: "Made for you", title: "Your Morning Mix", sub: "One confession from each area you follow, queued and never autoplayed.", img: CAT_IMAGES[mixCats[0]] || CAT_IMAGES.peace, cta: <MixBtn cats={mixCats} label="Play the mix" /> },
    { eyebrow: "Five minutes or fifteen", title: "Build a session", sub: "Pick the areas and the time you have. The engine does the rest.", img: CAT_IMAGES.purpose, cta: <Link className="btn btn-primary" href="/app/session-builder"><Icon n="plus" s={14} /> Build now</Link> },
  ];
  useEffect(() => {
    if (paused) return;
    const reduce = typeof window !== "undefined" && window.matchMedia("(prefers-reduced-motion: reduce)").matches;
    if (reduce) return;
    const t = window.setInterval(() => setI((x) => (x + 1) % slides.length), 7000);
    return () => window.clearInterval(t);
  }, [paused, slides.length]);
  const [x0, setX0] = useState<number | null>(null);
  return (
    <section className="home-hero" aria-roledescription="carousel" aria-label="Featured" onMouseEnter={() => setPaused(true)} onMouseLeave={() => setPaused(false)}
      onTouchStart={(e) => setX0(e.touches[0].clientX)} onTouchEnd={(e) => { if (x0 === null) return; const dx = e.changedTouches[0].clientX - x0; if (Math.abs(dx) > 40) setI((v) => (v + (dx < 0 ? 1 : slides.length - 1)) % slides.length); setX0(null); }}>
      <div className="hh-track" style={{ transform: `translateX(-${i * 100}%)` }}>
        {slides.map((sl, k) => (
          <div className="hh-slide" key={sl.title} aria-hidden={k !== i} role="group" aria-roledescription="slide" aria-label={`${k + 1} of ${slides.length}`}>
            <div className="hh-copy">
              <span className="hh-eyebrow">{sl.eyebrow}</span>
              <h2>{sl.title}</h2>
              <p>{sl.sub}</p>
              <div className="hh-cta">{sl.cta}</div>
            </div>
            {sl.img && <div className="hh-art"><img src={`/assets/${sl.img}`} alt="" /></div>}
          </div>
        ))}
      </div>
      <div className="hh-dots" role="tablist" aria-label="Choose a slide">
        {slides.map((sl, k) => <button key={sl.title} role="tab" aria-selected={k === i} aria-label={sl.title} onClick={() => setI(k)} />)}
      </div>
    </section>
  );
}

/** One row of quick destinations, like the category chips on a shop home. */
function QuickChips() {
  const items: [string, string, string][] = [["/app/recommendations", "star", "For you"], ["/app/daily", "sun", "Today"], ["/app/sessions", "layers", "Sessions"], ["/bible", "book", "Bible"], ["/app/voices", "mic", "Voices"], ["/app/journal", "edit", "Journal"]];
  return (
    <nav className="quick-chips" aria-label="Quick destinations">
      {items.map(([h, ic, l], k) => (
        <Link key={h} href={h} className={"qc" + (k === 0 ? " on" : "")}><span className="qc-ic"><Icon n={ic} s={20} /></span><span>{l}</span></Link>
      ))}
    </nav>
  );
}

/** Top picks: a swipeable rail of confessions from the areas the listener follows. */
function TopPicks({ cats }: { cats: string[] }) {
  // One pick per category first, so the rail never shows the same photo twice in a row.
  const pool = CONFESSIONS.filter((c) => cats.includes(c.category)).length >= 4 ? CONFESSIONS.filter((c) => cats.includes(c.category)) : CONFESSIONS;
  const seen = new Set<string>();
  const firsts = pool.filter((c) => (seen.has(c.category) ? false : (seen.add(c.category), true)));
  const picks = (firsts.length >= 4 ? firsts : [...firsts, ...pool.filter((c) => !firsts.includes(c))]).slice(0, 8);
  return (
    <div className="app-section">
      <div className="section-head"><h3>Top picks</h3><Link className="textlink" href="/app/confessions">View all <Icon n="arrow" s={12} /></Link></div>
      <div className="pick-rail">
        {picks.map((c) => {
          const slug = CATEGORIES.find((k) => k.name === c.category)?.slug || "";
          return (
            <article className="pick-card" key={c.slug}>
              <div className="pk-art">{CAT_IMAGES[slug] && <img src={`/assets/${CAT_IMAGES[slug]}`} alt="" loading="lazy" />}<span className="pk-fav"><FavBtn slug={c.slug} /></span></div>
              <div className="pk-body">
                <Link href={`/app/confessions/${c.slug}`} className="pk-title">{c.title}</Link>
                <span className="pk-cat">{c.category}</span>
              </div>
              <span className="pk-play"><PlayChip slug={c.slug} /></span>
            </article>
          );
        })}
      </div>
    </div>
  );
}

function AppHome() {
  const st = useApp(); const u = st.user!;
  const cont = st.history[0] ? confBySlug(st.history[0].slug) : null;
  const todays = CONFESSIONS[new Date().getDate() % CONFESSIONS.length];
  const recCats = (u.interests?.length ? u.interests : CATEGORIES.slice(0, 4).map((c) => c.slug)).map(catBySlug).filter(Boolean);
  const openSearch = useSearch();
  return (
    <>
      <div className="app-home-tools" role="toolbar" aria-label="Home tools">
        <button className="icon-btn" onClick={openSearch} aria-label="Search" title="Search"><Icon n="search" s={17} /></button>
        <Link className="icon-btn" href="/app/notifications" aria-label="Notifications" title="Notifications"><Icon n="bell" s={17} /></Link>
      </div>
      <div className="home-greet">
        <span className="hg-avatar" aria-hidden="true">{(u.name[0] || "?").toUpperCase()}</span>
        <div><span className="hg-hello">{greet()}</span><h1>{u.name.split(" ")[0]}</h1></div>
      </div>
      <HomeHero todays={todays} mixCats={recCats.map((c) => c!.slug)} />
      <QuickChips />
      <TopPicks cats={recCats.map((c) => c!.name)} />
      <PracticeStrip />
      <TrialCard compact />
      <HandoffCard />
      {cont && <div className="app-section"><div className="list-row"><div className="lr-main"><h4>Continue listening — {cont.title}</h4><p>{cont.category}</p></div><PlayChip slug={cont.slug} /></div></div>}
      <div className="app-section"><div className="section-head"><h3>Explore Categories</h3><Link className="textlink" href="/app/categories">All <Icon n="arrow" s={12} /></Link></div><div className="tgrid snap">{recCats.slice(0, 4).map((c) => <TCard key={c!.slug} c={c!} />)}</div></div>
      <div className="app-section"><div className="rec-band rv in">
        <img src="/assets/immersive.jpg" alt="" loading="lazy" />
        <div className="rec-in">
          <div className="section-head"><h3 style={{ color: "#fff" }}>Recommended For You</h3><Link className="textlink" style={{ color: "var(--tint1)" }} href="/app/recommendations">Why? <Icon n="arrow" s={12} /></Link></div>
          <div className="grid4 snap">{(CONFESSIONS.filter((c) => recCats.some((r) => r!.name === c.category) && (!isGentleTime(st) || c.intensity <= 2)).slice(0, 4).length ? CONFESSIONS.filter((c) => recCats.some((r) => r!.name === c.category) && (!isGentleTime(st) || c.intensity <= 2)).slice(0, 4) : CONFESSIONS.slice(0, 4)).map((c) => <ConfTile key={c.slug} c={c} />)}</div>
        </div>
      </div></div>
      <div className="app-section"><div className="section-head"><h3>Your Journal</h3><Link className="textlink" href="/app/journal">Open <Icon n="arrow" s={12} /></Link></div>
        {st.journals.length ? <div className="list-row"><div className="lr-main"><h4>{st.journals[0].title}</h4><p>{st.journals[0].mood} · {new Date(st.journals[0].date).toLocaleDateString()}</p></div><Link className="btn btn-ghost btn-sm" href="/app/journal">Continue</Link></div> : <EmptyState icon="edit" title="A quiet page, kept for you" sub="Journal entries stay on your account. No review, no publishing — ever." cta={<Link className="btn btn-primary" href="/app/journal">Write today's entry</Link>} />}</div>
      <div className="app-section"><div className="section-head"><h3>More practice tools</h3></div>
        <div className="card-row snap">{[["/app/memory", "Scripture memory", "Spaced returns to the verses your words stand on."], ["/app/languages", "Languages", "English live; Yoruba, Igbo and Hausa in review."], ["/app/widget", "Home-screen widget", "Today's line, one tap from your phone."], ["/review-log", "Review log", "The transparency ledger for everything published."], ["/app/wrapped", "Year in Words", "Your private annual review of returned words."]].map(([h, t, x]) => <Link className="tile" href={h} key={h}><h4>{t}</h4><p>{x}</p><span className="textlink" style={{ marginTop: 6 }}>Open <Icon n="arrow" s={12} /></span></Link>)}</div></div>
      <div className="app-section"><div className="section-head"><h3>Your Routines</h3><Link className="textlink" href="/app/routines">Manage <Icon n="arrow" s={12} /></Link></div>
        <HomeRoutines /></div>
      <div className="app-section"><div className="section-head"><h3>Recently Played</h3><Link className="textlink" href="/app/history">History <Icon n="arrow" s={12} /></Link></div>
        {st.history.length ? st.history.slice(0, 5).map((h, i) => <div className="list-row" key={i}><div className="lr-main"><h4>{h.title}</h4><p>{h.category} · {new Date(h.at).toLocaleDateString()}</p></div><PlayChip slug={h.slug} /></div>) : <EmptyState icon="play" title="Nothing played yet" sub="Your history appears after your first session." />}</div>
    </>
  );
}

function AppCategory({ slug }: { slug: string }) {
  const cat = catBySlug(slug); const st2 = useApp(); const toast2 = useToast(); if (!cat) return <EmptyState icon="info" title="Not found" sub="Unknown category." />;
  const s5 = sessionsFor(cat.slug)[0];
  return (
    <>
      <Head title={cat.name} sub={cat.tagline} />
      <div className="big-tile rv in" style={{ marginBottom: 28 }}><div><p style={{ color: "var(--tint1)" }}>{cat.description}</p></div><div style={{ display: "flex", gap: 10, flexWrap: "wrap" }}><PlaySessionBtn slug={s5.slug} /><button className="btn btn-ghost on-dark" onClick={() => { if (st2.user?.plan === "free") { toast2("Offline pins are a Premium feature"); return; } const on = st2.downloads.includes("cat:" + cat.slug); mutate((x) => { x.downloads = on ? x.downloads.filter((d) => d !== "cat:" + cat.slug) : [...x.downloads, "cat:" + cat.slug]; }); toast2(on ? "Category unpinned" : "Category pinned offline"); }}>{st2.downloads.includes("cat:" + cat.slug) ? "Pinned ✓" : "Pin category offline"}</button></div></div>
      <div className="grid4 snap">{CONFESSIONS.filter((c) => c.category === cat.name).map((c) => <ConfTile key={c.slug} c={c} />)}</div>
    </>
  );
}
function AppConfession({ slug }: { slug: string }) {
  const c = confBySlug(slug); if (!c) return <EmptyState icon="info" title="Not found" sub="Unknown confession." />;
  return (
    <>
      <Link className="textlink" href="/app/confessions"><Icon n="arrowL" s={12} /> Confessions</Link>
      <Head title={c.title} sub={c.category} />
      <div style={{ display: "flex", gap: 10, marginBottom: 20 }}><PlayBtn slug={c.slug} /><FavBtn slug={c.slug} ghost /></div>
      <div className="form-card"><p style={{ fontSize: 16, lineHeight: 1.7 }}>“{c.long}”</p>{c.scriptures.map((s, i) => <div className="scripture" key={i}><b>{s.book} {s.chapter}:{s.verse}</b> · {s.translation}</div>)}</div>
    </>
  );
}
function AppSession({ slug }: { slug: string }) {
  const s = sessionBySlug(slug); if (!s) return <EmptyState icon="info" title="Not found" sub="Unknown session." />;
  const cat = catBySlug(s.category)!;
  return (
    <>
      <Head title={s.title} sub={`${cat.name} · ${s.minutes} min`} />
      <div style={{ marginBottom: 24, display: "flex", gap: 12, flexWrap: "wrap" }}><PlaySessionBtn slug={s.slug} big /><SaveOffline slug={s.slug} /></div>
      <div className="form-card">{s.items.map((c) => <div className="list-row" key={c.slug}><div className="lr-main"><h4>{c.title}</h4><p>{c.short}</p></div><PlayChip slug={c.slug} /></div>)}</div>
    </>
  );
}

function Builder() {
  const sp = useSearchParams(); const auth = useAuth(); const toast = useToast();
  const [cat, setCat] = useState(sp.get("cat") || "peace");
  const [min, setMin] = useState(() => { const m = Number(sp.get("min")); return [5, 10, 15].includes(m) ? m : m > 10 ? 15 : 5; });
  const [tone, setTone] = useState("any");
  const [need, setNeed] = useState("");
  const [why, setWhy] = useState("");
  const [busy, setBusy] = useState<"" | "parse" | "build">("");
  const [out, setOut] = useState<Session | null>(null);
  const audio = useAudio(); const router = useRouter();
  const nearest = (secs: number) => [5, 10, 15].reduce((a, b) => Math.abs(b * 60 - secs) < Math.abs(a * 60 - secs) ? b : a, 10);

  // "Describe what you need" → category and length (POST /ai/parse). The
  // parser only chooses among published categories; it never writes words.
  const interpret = async () => {
    if (!auth.token || !need.trim()) return;
    setBusy("parse");
    const r = await appApi<{ parsed: { categories: string[]; duration_seconds: number; reason?: string; parser?: string } }>("/ai/parse", { token: auth.token, method: "POST", body: { utterance: need.trim() } });
    setBusy("");
    if (!r.ok) { toast(r.message); return; }
    const p = r.data.parsed;
    const slug = p.categories.find((c) => catBySlug(c)) || cat;
    const m = p.duration_seconds ? nearest(p.duration_seconds) : min;
    setCat(slug); setMin(m);
    // Always shown before anything is built: the listener confirms the choice.
    const picked = `${catBySlug(slug)!.name}, ${m} minutes. Change either below, then build.`;
    setWhy(p.parser === "claude" && p.reason ? `${p.reason} — ${picked}` : `Suggested: ${picked}`);
  };

  const preview = () => {
    let items = CONFESSIONS.filter((c) => c.category === catBySlug(cat)!.name);
    if (tone === "gentle") items = items.filter((c) => c.intensity <= 2) || items;
    if (tone === "urgent") items = items.filter((c) => c.intensity >= 3) || items;
    if (!items.length) items = CONFESSIONS.filter((c) => c.category === catBySlug(cat)!.name);
    setOut({ slug: "built", category: cat, minutes: min, title: `${catBySlug(cat)!.name} — ${min} minutes (built)`, description: "Your custom session.", items });
  };

  // Signed in, the server composes the session (POST /sessions) from the
  // published library with signed audio, so it counts in history and the trial.
  const build = async () => {
    if (!auth.token) return;
    setBusy("build");
    const cats = await appApi<{ id: string; slug: string }[]>("/categories");
    const id = cats.ok && Array.isArray(cats.data) ? cats.data.find((c) => c.slug === cat)?.id : undefined;
    if (!id) { setBusy(""); toast("That category isn't available right now."); return; }
    const r = await appApi<{ id: string }>("/sessions", { token: auth.token, method: "POST", idempotencyKey: newIdempotencyKey(), body: { category_ids: [id], duration_seconds: min * 60, strategy: "BALANCED" } });
    setBusy("");
    if (!r.ok) { toast(r.message); return; }
    track("session_started", { built: true });
    router.push(`/app/player?session=${encodeURIComponent(r.data.id)}`);
  };

  return (
    <>
      <Head title="Session Builder" sub="Choose a category and a length — the engine assembles the rest." />
      {auth.token && (
        <form className="form-card rv in" style={{ maxWidth: 640, marginBottom: 20 }} onSubmit={(e) => { e.preventDefault(); void interpret(); }}>
          <div className="field"><label htmlFor="sb-need">Describe what you need <span className="small">(optional)</span></label>
            <textarea id="sb-need" rows={2} maxLength={500} value={need} onChange={(e) => setNeed(e.target.value)} placeholder="e.g. Ten quiet minutes before a hard conversation at work" /></div>
          <button className="btn btn-ghost" type="submit" disabled={!need.trim() || busy !== ""}>{busy === "parse" ? "Choosing…" : "Choose for me"}</button>
          {why && <p className="small" role="status" style={{ marginTop: 10 }}>{why}</p>}
        </form>
      )}
      <form className="form-card rv in" style={{ maxWidth: 640 }} onSubmit={(e) => { e.preventDefault(); if (auth.token) void build(); else preview(); }}>
        <div className="field"><label htmlFor="sb-cat">Category</label><select id="sb-cat" value={cat} onChange={(e) => setCat(e.target.value)}>{CATEGORIES.map((c) => <option value={c.slug} key={c.slug}>{c.name}</option>)}</select></div>
        <div className="field"><label>Length</label><div className="chip-row">{[5, 10, 15].map((m) => <button type="button" className="chip" key={m} aria-pressed={min === m} onClick={() => setMin(m)}>{m} minutes</button>)}</div></div>
        {!auth.token && <div className="field"><label htmlFor="sb-tone">Tone</label><select id="sb-tone" value={tone} onChange={(e) => setTone(e.target.value)}><option value="any">Any intensity</option><option value="gentle">Gentle (1–2)</option><option value="urgent">Urgent (3+)</option></select></div>}
        <button className="btn btn-primary btn-lg" type="submit" style={{ marginTop: 20 }} disabled={busy !== ""}>{auth.token ? (busy === "build" ? "Building…" : "Build and start") : "Preview Session"}</button>
      </form>
      {out && <div className="form-card" style={{ marginTop: 24, maxWidth: 640 }}><h3 className="h4" style={{ marginBottom: 12 }}>{buildQueue(out).length} confessions · ~{out.minutes} min</h3>
        {buildQueue(out).map((q, i) => <div className="list-row" key={i}><div className="lr-main"><h4>{q.title}</h4><p>{q.category}</p></div></div>)}
        <button className="btn btn-primary btn-lg" style={{ marginTop: 16 }} onClick={() => { audio.play(buildQueue(out)); track("session_started", { built: true }); router.push("/app/player"); }}><Icon n="play" s={14} /> Start Session</button></div>}
    </>
  );
}

function Switch({ title, sub, path }: { title: string; sub: string; path: string }) {
  const st = useApp();
  const parts = path.split(".");
  let val: any = st.settings; for (const p of parts) val = val?.[p];
  return (
    <div className="setting-row">
      <div><b>{title}</b><span>{sub}</span></div>
      <button className="switch" role="switch" aria-checked={!!val} aria-label={title} onClick={() => mutate((s) => { const keys = path.split("."); let o: any = s.settings; while (keys.length > 1) o = o[keys.shift()!]; o[keys[0]] = !val; })} />
    </div>
  );
}

/** Morning and evening routines are schedules: one server-backed list. */
function Routines() { return <SchedulePage />; }

function CreateConfession() {
  const router = useRouter(); const toast = useToast(); const auth = useAuth();
  const [text, setText] = useState("");
  const [busy, setBusy] = useState(false);
  const onFile = (e: React.ChangeEvent<HTMLInputElement>) => {
    const f = e.target.files?.[0]; if (!f) return;
    if (f.size > 200000) { toast("File too large — 200KB max"); return; }
    const r = new FileReader();
    r.onload = () => { setText(String(r.result || "").slice(0, 1900)); toast("Loaded from " + f.name); };
    r.readAsText(f);
  };
  const submit = async (e: React.FormEvent<HTMLFormElement>) => {
    e.preventDefault();
    const f = new FormData(e.currentTarget);
    const title = String(f.get("title") || "My confession").trim();
    const vis = String(f.get("vis"));
    if (auth.token) {
      // The server stores one body; its first line is the title.
      setBusy(true);
      const r = await appApi("/community/posts", { token: auth.token, method: "POST", idempotencyKey: newIdempotencyKey(), body: { body: `${title}\n${text.trim()}`, visibility: vis } });
      setBusy(false);
      if (!r.ok) {
        toast(r.status === 403 ? "Verify your email before sharing — the link is in your inbox. Private confessions don't need it." : r.message);
        return;
      }
    } else {
      mutate((s) => { s.community.unshift({ slug: "mine-" + Date.now().toString(36), title, text, visibility: vis, status: vis === "public" ? "pending_review" : vis, category: String(f.get("cat")), at: Date.now() }); });
    }
    track("content_saved", { kind: "community" });
    toast(vis === "public" ? "Submitted — a person reviews it before anyone else sees it" : vis === "shared" ? "Saved — shared once it's approved" : "Saved privately");
    router.push("/app/community");
  };
  return (
    <>
      <Head title="Create a confession" sub="Type it or upload it. Your words, your visibility. A person reviews anything you offer to others." />
      <form className="form-card rv in" style={{ maxWidth: 640 }} onSubmit={submit}>
        <div className="field"><label htmlFor="cc-title">Title</label><input id="cc-title" name="title" required maxLength={60} /></div>
        <div className="field"><label htmlFor="cc-text">Your confession</label><textarea id="cc-text" name="text" rows={6} required maxLength={1900} value={text} onChange={(e) => setText(e.target.value)} placeholder="Write in the first person, present tense…" /><span className="small">{text.length} / 1,900</span></div>
        <div className="field"><label>…or upload it</label>
          <label className="upload-box" htmlFor="conf-file"><Icon n="dl" s={16} /> <span>{text ? "Replace from a file (.txt / .md)" : "Upload a text file (.txt / .md)"}</span></label>
          <input id="conf-file" type="file" accept=".txt,.md,text/plain,text/markdown" style={{ display: "none" }} onChange={onFile} /></div>
        <div className="field"><label htmlFor="cc-vis">Visibility</label><select id="cc-vis" name="vis"><option value="private">Private — only me</option><option value="shared">Shared — people I share it with, after review</option><option value="public">Community — everyone, after review</option></select></div>
        <button className="btn btn-primary btn-lg" type="submit" style={{ marginTop: 18 }} disabled={busy}>{busy ? "Saving…" : "Save"}</button>
      </form>
    </>
  );
}
type MyPost = { id: string; body: string; visibility: string; status: string; created_at: string };
const POST_STATUS: Record<string, string> = { submitted: "in review", under_review: "in review", approved: "approved", published: "published", rejected: "declined", archived: "archived", draft: "draft" };
/** A post's first line is its title; the rest is the confession. */
const splitPost = (body: string) => { const [first, ...rest] = body.split("\n"); return { title: first.slice(0, 80) || "Untitled", text: rest.join("\n").trim() || first }; };
const postTag = (p: { visibility: string; status: string }) => p.visibility === "private" ? "private" : POST_STATUS[p.status] || p.status;

function CommunityList() {
  const st = useApp(); const auth = useAuth();
  const mine = useApiData<{ posts: MyPost[] }>(auth.token, "/me/community/posts");
  const create = <Link className="btn btn-primary btn-sm" href="/app/community/create"><Icon n="plus" s={12} /> Create</Link>;
  const rows = auth.token
    ? (mine.data?.posts || []).map((p) => ({ key: p.id, href: `/app/community/${p.id}`, title: splitPost(p.body).title, at: new Date(p.created_at), tag: postTag(p) }))
    : st.community.map((c) => ({ key: c.slug, href: `/app/community/${c.slug}`, title: c.title, at: new Date(c.at), tag: c.status.replace("_", " ") }));
  const inReview = rows.filter((r) => r.tag === "in review").length;
  const published = rows.filter((r) => r.tag === "published" || r.tag === "approved").length;
  return (
    <>
      <Head title="Community" sub="Private by default. Shared intentionally." right={create} />
      <div className="form-card rv in" style={{ maxWidth: 640, marginBottom: 20 }}>
        <div style={{ display: "flex", justifyContent: "space-between", alignItems: "center" }}><div><h4>Your words</h4><p className="small">{published} published · {inReview} in review · a person reviews anything you offer to the community</p></div><span className="tag shared">reviewed</span></div>
      </div>
      {auth.token && mine.loading ? <p className="small">Loading your confessions…</p>
        : auth.token && mine.error ? <div className="feature-notice" role="alert"><p>{mine.error.message}</p><button className="btn btn-ghost btn-sm" onClick={mine.reload}>Retry</button></div>
        : rows.length ? rows.map((r) => <Link className="list-row" href={r.href} key={r.key} style={{ display: "flex" }}><div className="lr-main"><h4>{r.title}</h4><p>{r.at.toLocaleDateString()}</p></div><span className={"tag " + (r.tag === "in review" ? "pending" : r.tag === "private" ? "private" : "shared")}>{r.tag}</span></Link>)
        : <EmptyState icon="edit" title="No confessions yet" sub="Write your first words — they stay private unless you say otherwise." />}
    </>
  );
}

function CommunityDetail({ slug }: { slug: string }) {
  const st = useApp(); const auth = useAuth();
  const mine = useApiData<{ posts: MyPost[] }>(auth.token, "/me/community/posts");
  if (auth.token) {
    if (mine.loading) return <p className="small">Loading…</p>;
    const p = mine.data?.posts.find((x) => x.id === slug);
    if (!p) return <EmptyState icon="info" title="Not found" sub="This confession doesn't exist, or isn't yours." />;
    const { title, text } = splitPost(p.body);
    return <><Head title={title} sub={p.visibility === "private" ? "Private — only you can see this" : `${p.visibility === "public" ? "Community" : "Shared"} · ${POST_STATUS[p.status] || p.status}`} /><div className="form-card"><p style={{ fontSize: 16, lineHeight: 1.7, whiteSpace: "pre-wrap" }}>“{text}”</p></div></>;
  }
  const c = st.community.find((x) => x.slug === slug);
  if (!c) return <EmptyState icon="info" title="Not found" sub="This confession doesn't exist." />;
  return <><Head title={c.title} sub={"Visibility: " + c.status.replace("_", " ")} /><div className="form-card"><p style={{ fontSize: 16, lineHeight: 1.7 }}>“{c.text}”</p></div></>;
}

function Profile() {
  const auth = useAuth();
  const st = useApp(); const u = st.user!; const router = useRouter(); const toast = useToast();
  const stats: [string, string | number, string][] = [["flame", st.streak.count, "day streak"], ["heart", st.favs.length, "saved"], ["play", st.history.length, "plays"]];
  return (
    <>
      <div className="profile-hero rv in">
        <span className="ph-avatar" aria-hidden="true">{u.name[0]?.toUpperCase() || "?"}</span>
        <div className="ph-id">
          <h1>{u.name}</h1>
          <p>{u.email}</p>
          <span className={"ph-plan" + (u.plan === "free" ? "" : " premium")}>{u.plan === "free" ? "Free plan" : "Premium"}</span>
        </div>
        <div className="ph-stats">{stats.map(([ic, v, l]) => <div key={l}><Icon n={ic} s={16} /><b>{v}</b><span>{l}</span></div>)}</div>
      </div>
      <div className="icon-tile-grid">
        <IconTile href="/app/settings" icon="gear" title="Settings" sub="Account, privacy, sound, accessibility" />
        <IconTile href="/app/subscription" icon="card" title="Subscription" sub={u.plan === "free" ? "Try Premium free for 7 days" : "Manage your plan"} />
        <IconTile href="/app/streaks" icon="chart" title="Streaks" sub="Your returns map" />
        <IconTile href="/app/achievements" icon="check" title="Achievements" sub="Quiet markers" />
        <IconTile href="/app/journal" icon="edit" title="Journal" sub="Private pages" />
        <IconTile href="/app/support" icon="info" title="Support" sub="Help, FAQ, contact" />
      </div>
      <div style={{ marginTop: 24 }}>
        <button className="btn btn-ghost" onClick={() => { auth.logout(); mutate((s) => { s.user = null; }); toast("Logged out"); router.push("/"); }}><Icon n="exit" s={14} /> Log out</button>
      </div>
    </>
  );
}

function SpeedChips() {
  const st = useApp();
  return <div className="chip-row" style={{ marginTop: 10 }}>{[0.8, 1, 1.2].map((r) => <button className="chip" key={r} aria-pressed={st.settings.rate === r} onClick={() => mutate((s) => { s.settings.rate = r; })}>{r}×</button>)}</div>;
}

function Sub({ manage }: { manage?: boolean }) {
  const st = useApp();
  const paid = st.user!.plan !== "free" && st.user!.plan !== "trial";
  return (
    <>
      <Head title={manage ? "Manage subscription" : "Subscription"} sub={paid ? "Premium" : st.user!.plan === "trial" ? "Premium trial" : "Free plan"} />
      <TrialCard />
      {paid && (
        <div className="feature-notice" style={{ maxWidth: 640 }}>
          <b>Premium is active.</b>
          <p>Billing, renewal, cancellation and restoring a purchase are handled by the App Store or Google Play, wherever you subscribed.</p>
        </div>
      )}
      <div className="plan-grid">
        {PLANS_LOCAL.map((p) => (
          <div className={"plan-card" + (p.interval === "year" ? " gold" : "")} key={p.id}>
            <h3 className="h3">{p.name}</h3>
            <div><span className="price">{p.prices.USD}</span> <span className="per">/ {p.interval} · {p.prices.NGN}</span></div>
            <ul>{["Additional licensed voices when available", "Offline downloads (mobile)", "Longer sessions", "7-day trial"].map((f) => <li key={f}><Icon n="check" s={14} /> {f}</li>)}</ul>
            {/* Purchases are verified store receipts (IC-003); the web cannot take
                payment, so it sends the listener to the app rather than faking one. */}
            <Link className={"btn " + (p.interval === "year" ? "btn-light" : "btn-primary")} href="/download">Subscribe in the app</Link>
          </div>
        ))}
      </div>
    </>
  );
}

function SearchPage() {
  const open = useSearch(); const st = useApp();
  return (
    <>
      <Head title="Search" />
      <div className="form-card" style={{ maxWidth: 640 }}>
        <button className="btn btn-primary" onClick={open}><Icon n="search" s={14} /> Open global search</button>
        <p className="small" style={{ marginTop: 12 }}>Finds confessions, categories, sessions, voices and journal essays.</p>
        {st.recentSearches.length > 0 && <div className="chip-row" style={{ marginTop: 14 }}>{st.recentSearches.map((r) => <span className="chip" key={r}>{r}</span>)}</div>}
      </div>
    </>
  );
}
/** Old device-local share links ("sh-<slug>") now open the public page. */
function Shared({ token }: { token: string }) {
  const router = useRouter();
  const c = token.startsWith("sh-") ? confBySlug(token.slice(3)) : undefined;
  useEffect(() => { if (c) router.replace(`/confessions/${c.slug}`); }, [c, router]);
  if (!c) return <div style={{ maxWidth: 520, margin: "40px auto" }}><EmptyState icon="share" title="This link doesn't open anything" sub="Shared confessions open on their public page." cta={<Link className="btn btn-primary" href="/confessions">Browse confessions</Link>} /></div>;
  return <p className="small">Opening…</p>;
}
function Invite() {
  const toast = useToast();
  return (
    <>
      <Head title="Invite" sub="The practice is better shared." />
      <div className="form-card" style={{ maxWidth: 560 }}>
        <p className="small" style={{ marginBottom: 14 }}>Your invite link</p>
        <div className="list-row"><div className="lr-main"><h4 style={{ whiteSpace: "normal" }}>{typeof location !== "undefined" ? location.origin : ""}/register</h4></div><button className="btn btn-ghost btn-sm" onClick={() => { navigator.clipboard?.writeText(location.origin + "/register"); toast("Invite link copied"); }}><Icon n="share" s={13} /> Copy</button></div>
        <p className="small">No reward mechanics. If it's good, they'll stay; if not, they won't.</p>
      </div>
    </>
  );
}
/** Feedback reaches the same support inbox as the contact form (POST /contact). */
function FeedbackForm() {
  const toast = useToast(); const auth = useAuth(); const st = useApp();
  return <form className="form-card" style={{ maxWidth: 560 }} onSubmit={async (e) => {
    e.preventDefault();
    const form = e.currentTarget;
    const message = String(new FormData(form).get("msg") || "").trim();
    const email = auth.user?.email || st.user?.email || "";
    if (!email) { toast("Sign in, or use the contact page, so we can reply."); return; }
    const r = await appApi("/contact", { method: "POST", body: { name: auth.user?.display_name || st.user?.name || "Listener", email, message: "[In-app feedback]\n\n" + message } });
    if (!r.ok) { toast(r.message); return; }
    toast("Thank you — your feedback reached the team"); form.reset();
  }}>
    <div className="field"><label htmlFor="fb-msg">What's on your mind?</label><textarea id="fb-msg" name="msg" rows={5} required maxLength={4000} /></div>
    <button className="btn btn-primary" type="submit" style={{ marginTop: 14 }}>Send</button>
  </form>;
}

/** Offline listening is a mobile-app feature: the app takes a licence
 *  (POST /me/downloads) and stores the audio. A browser caches nothing, so the
 *  web never claims to have saved anything offline. */
/** The account's offline licences, taken in the mobile app. */
function DownloadsPage() {
  const auth = useAuth();
  const list = useApiData<{ downloads: { id: string; title?: string; duration_seconds: number; expires_at?: string }[]; limit: number; used: number }>(auth.token, "/me/downloads");
  const cta = <Link className="btn btn-primary btn-sm" href="/download">Get the app</Link>;
  return (
    <>
      <Head title="Downloads" sub="Offline listening lives in the I CONFESS mobile app (Premium). Downloads you make there are listed here." right={cta} />
      {list.loading ? <p className="small">Loading…</p>
        : list.error ? <div className="feature-notice" role="alert"><p>{list.error.message}</p><button className="btn btn-ghost btn-sm" onClick={list.reload}>Retry</button></div>
        : list.data && list.data.downloads.length ? <>
          <p className="small" style={{ marginBottom: 12 }}>{list.data.used} of {list.data.limit} offline slots used</p>
          {list.data.downloads.map((d) => <div className="list-row" key={d.id}><div className="lr-main"><h4>{d.title || "Confession"}</h4><p>{Math.round(d.duration_seconds / 60) || 1} min{d.expires_at ? ` · offline until ${new Date(d.expires_at).toLocaleDateString()}` : ""}</p></div><span className="tag private">offline</span></div>)}
        </>
        : <EmptyState icon="dl" title="Nothing downloaded yet" sub="In the mobile app, save any confession for bad-network mornings. It will appear here." cta={cta} />}
    </>
  );
}

function SaveOffline({ slug: _slug }: { slug: string }) {
  return <Link className="btn btn-ghost" href="/download"><Icon n="dl" s={14} /> Listen offline in the app</Link>;
}

function JournalApp() {
  const st = useApp(); const toast = useToast(); const auth = useAuth();
  const [saving, setSaving] = useState(false);
  const [title, setTitle] = useState(""); const [text, setText] = useState(""); const [mood, setMood] = useState("Grateful"); const [audioNote, setAudioNote] = useState("");
  const save = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!text.trim()) { toast("Write a line first"); return; }
    setSaving(true);
    const r = await addJournal(auth.token, { title: title.trim() || "Entry — " + new Date().toLocaleDateString(), text: text.trim(), mood, audio: auth.token ? undefined : audioNote || undefined });
    setSaving(false);
    if (!r.ok) { toast(r.message); return; }
    setAudioNote("");
    track("content_saved", { kind: "journal" });
    toast("Journal saved — private to you");
    setTitle(""); setText("");
  };
  return (
    <>
      <Head title="Journal" sub="Private by design. No review, no publishing — a page kept for you." />
      <form className="form-card rv in" style={{ maxWidth: 640 }} onSubmit={save}>
        <div className="field"><label>Today feels</label>
          <div className="chip-row">{["Grateful", "Hopeful", "Heavy", "Quiet", "Bold"].map((m) => <button type="button" className="chip" key={m} aria-pressed={mood === m} onClick={() => setMood(m)}>{m}</button>)}</div></div>
        <div className="field"><label>Title (optional)</label><input value={title} onChange={(e) => setTitle(e.target.value)} maxLength={80} placeholder={new Date().toLocaleDateString(undefined, { weekday: "long", month: "long", day: "numeric" })} /></div>
        <div className="field"><label>Entry</label><textarea rows={6} value={text} onChange={(e) => setText(e.target.value)} placeholder="What did the words meet in you today?" /></div>
        {!auth.token && <div className="field"><label>Voice note (optional, 30s, stays on this device)</label>
          <div style={{ display: "flex", gap: 10, alignItems: "center" }}>
            <button type="button" className="btn btn-ghost" onClick={() => {
              const MR = (window as any).MediaRecorder; if (!MR) { toast("Recording not supported here"); return; }
              navigator.mediaDevices.getUserMedia({ audio: true }).then((m) => {
                const rec = new MR(m); const chunks: Blob[] = [];
                rec.ondataavailable = (e: any) => chunks.push(e.data);
                rec.onstop = () => { m.getTracks().forEach((t) => t.stop()); const b = new Blob(chunks, { type: "audio/webm" }); if (b.size > 700000) { toast("Keep it under ~30 seconds"); return; } const r = new FileReader(); r.onload = () => { setAudioNote(String(r.result)); toast("Voice note attached"); }; r.readAsDataURL(b); };
                rec.start(); toast("Recording — 30s max"); setTimeout(() => { if (rec.state === "recording") rec.stop(); }, 30000);
              }).catch(() => toast("Microphone permission denied"));
            }}><Icon n="mic" s={14} /> Record</button>
            {audioNote && <><span className="tag private">attached</span><audio controls src={audioNote} style={{ height: 36, flex: 1 }} /><button type="button" className="icon-btn" aria-label="Remove voice note" onClick={() => setAudioNote("")}><Icon n="x" s={12} /></button></>}
          </div></div>}
        <button className="btn btn-primary btn-lg" type="submit" style={{ marginTop: 16 }} disabled={saving}>{saving ? "Saving…" : "Save entry"}</button>
      </form>
      <div style={{ maxWidth: 640, marginTop: 24, display: "flex", flexDirection: "column", gap: 14 }}>
        {st.journals.map((j) => (
          <div className="form-card rv in" key={j.id}>
            <div style={{ display: "flex", justifyContent: "space-between", gap: 12, alignItems: "flex-start" }}>
              <div><span className="tag private">{j.mood}</span><h4 style={{ marginTop: 8 }}>{j.title}</h4><p className="small">{new Date(j.date).toLocaleString()}</p></div>
              <button className="icon-btn" aria-label="Delete entry" onClick={async () => { const r = await deleteJournal(auth.token, j.id); toast(r.ok ? "Entry deleted" : r.message); }}><Icon n="x" s={14} /></button>
            </div>
            <p style={{ marginTop: 12, lineHeight: 1.7 }}>{j.text}</p>{j.audio && <audio controls src={j.audio} style={{ marginTop: 10, width: "100%", height: 36 }} />}
          </div>
        ))}
      </div>
    </>
  );
}

function MemoryApp() {
  const st = useApp(); const toast = useToast(); const auth = useAuth();
  const now = Date.now();
  const due = st.memory.filter((m) => m.due <= now);
  const [reveal, setReveal] = useState<string | null>(null);
  const addToday = async () => {
    const c = CONFESSIONS[(new Date().getDate() + st.memory.length) % CONFESSIONS.length];
    const sc = c.scriptures[0];
    const r = await addMemoryVerse(auth.token, { ref: `${sc.book} ${sc.chapter}:${sc.verse}`, text: c.short, title: c.title });
    toast(!r.ok ? r.message : r.existed ? "Already in your memory box" : "Added to memory practice");
  };
  const grade = async (ref: string, up: boolean) => {
    const r = await reviewMemoryVerse(auth.token, ref, up);
    if (!r.ok) toast(r.message);
    setReveal(null);
  };
  return (
    <>
      <Head title="Scripture memory" sub="Spaced returns to the verses your confessions stand on. Say them out loud." right={<button className="btn btn-primary btn-sm" onClick={addToday}><Icon n="plus" s={12} /> Add today's verse</button>} />
      {due.length ? due.map((m) => (
        <div className="form-card rv in" key={m.ref} style={{ maxWidth: 640, marginBottom: 14 }}>
          <div style={{ display: "flex", justifyContent: "space-between", gap: 12 }}><h4>{m.ref}</h4><span className="tag private">Box {m.box + 1}/6</span></div>
          <p className="small" style={{ marginTop: 6 }}>Stands under: {m.title}</p>
          {reveal === m.ref ? (
            <><p style={{ marginTop: 12, lineHeight: 1.7 }}>“{m.text}”</p>
              <div style={{ display: "flex", gap: 10, marginTop: 14 }}><button className="btn btn-primary" onClick={() => grade(m.ref, true)}>I said it</button><button className="btn btn-ghost" onClick={() => grade(m.ref, false)}>Missed it</button></div></>
          ) : <button className="btn btn-ghost" style={{ marginTop: 12 }} onClick={() => setReveal(m.ref)}>Say it from memory, then reveal</button>}
        </div>
      )) : <EmptyState icon="ast" title="Nothing due today" sub="Add today's verse and it will return on a spaced schedule — 1, 3, 7, 14, 30 days." cta={<button className="btn btn-primary" onClick={addToday}>Add today's verse</button>} />}
      {st.memory.length > 0 && <p className="small">{st.memory.length} verse{st.memory.length === 1 ? "" : "s"} in practice · {due.length} due now</p>}
    </>
  );
}

/** Not built yet: needs real invitations between accounts. Says so plainly
 *  instead of storing a fake pairing in this browser. */
function PartnersApp() {
  return (
    <>
      <Head title="Practice partner" sub="A consensual 1:1 pairing: one confession a week, shared both ways." />
      <EmptyState icon="user" title="Not available yet" sub="Pairing needs both people to accept an invitation, and that isn't built yet. Until it is, nothing here pretends to pair you. Share a confession's public link with someone instead." cta={<Link className="btn btn-primary" href="/app/explore">Back to the library</Link>} />
    </>
  );
}

/** Not built yet: needs real invitations between accounts. Says so plainly
 *  instead of storing a fake pairing in this browser. */
function FamilyApp() {
  return (
    <>
      <Head title="Family space" sub="Guardians and children, age-appropriate words and one shared routine." />
      <EmptyState icon="user" title="Not available yet" sub="Family accounts need guardian consent and linked accounts, which aren't built yet. Until they are, nothing here pretends to add anyone." cta={<Link className="btn btn-primary" href="/app/explore">Back to the library</Link>} />
    </>
  );
}

function LanguagesApp() {
  const st = useApp(); const toast = useToast();
  const join = (lang: string) => { mutate((s) => { const n = s.settings.notifications as any; n.langWait = (n.langWait || []).includes(lang) ? n.langWait : [...(n.langWait || []), lang]; }); toast("You're on the " + lang + " reviewer waitlist"); };
  return (
    <>
      <Head title="Languages" sub="English today. First-language sets are reviewed by native speakers before they ship — never machine-published." />
      <div className="card-row snap">
        <div className="tile"><span className="t-meta">Live</span><h4>English</h4><p>39 categories · 78 confessions · Grace narration.</p></div>
        {[["Yoruba", "Ìtẹ̀wọ́gbà"], ["Igbo", "Nkwupụta"], ["Hausa", "Furci"]].map(([l, native]) => (
          <div className="tile" key={l} style={{ opacity: .8 }}><span className="t-meta">In review</span><h4>{l} · {native}</h4><p>Native-speaker review in progress. No ship date until it's honest.</p><button className="btn btn-ghost btn-sm" style={{ marginTop: 8 }} onClick={() => join(l)}>Join reviewer waitlist</button></div>
        ))}
      </div>
      <div className="form-card rv in" style={{ maxWidth: 640, marginTop: 16 }}><p className="small">Waitlisted: {((st.settings.notifications as any).langWait || []).join(", ") || "none yet"}. Reviewers read drafts against the source text and record every decision.</p></div>
    </>
  );
}

function WidgetApp() {
  const st = useApp(); const t = CONFESSIONS[new Date().getDate() % CONFESSIONS.length];
  const [canInstall, setCanInstall] = useState(false);
  const evtRef = React.useRef<any>(null);
  React.useEffect(() => {
    const h = (e: any) => { e.preventDefault(); evtRef.current = e; setCanInstall(true); };
    window.addEventListener("beforeinstallprompt", h);
    return () => window.removeEventListener("beforeinstallprompt", h);
  }, []);
  return (
    <>
      <Head title="Home-screen widget" sub="Today's one line and a play button, one tap from your phone. The web equivalent ships now; native widgets land with the mobile beta." />
      <div className="widget-mock rv in" aria-label="Widget preview">
        <span className="small" style={{ color: "var(--tint2)" }}>I CONFESS · today</span>
        <h4 style={{ color: "#fff", marginTop: 6 }}>{t.title}</h4>
        <p className="small" style={{ color: "var(--tint2)", marginTop: 4 }}>“{t.short}”</p>
        <span className="orb" style={{ marginTop: 12 }} aria-hidden="true"><Icon n="play" s={14} /></span>
      </div>
      <div className="card-row snap" style={{ marginTop: 16 }}>
        <div className="tile"><h4>Android</h4><p>Menu → “Add to Home screen”. The widget appears in your widget picker after install.</p></div>
        <div className="tile"><h4>iPhone</h4><p>Share → “Add to Home Screen”. iOS widgets arrive with the TestFlight beta.</p></div>
        <div className="tile"><h4>Install now</h4><p>{canInstall ? "Your browser offered an install — one tap." : "Not offered yet — use your browser's install action."}</p>{canInstall && <button className="btn btn-primary btn-sm" style={{ marginTop: 8 }} onClick={() => evtRef.current?.prompt()}>Install app</button>}</div>
      </div>
    </>
  );
}

function PackCard({ title, desc, cats }: { id: string; title: string; desc: string; cats: string[] }) {
  return (
    <div className="tile"><span className="t-meta">Pack</span><h4>{title}</h4><p>{desc}</p>
      <div style={{ display: "flex", gap: 10, marginTop: 10, flexWrap: "wrap" }}><MixBtn cats={cats} label="Queue pack" />
      <Link className="btn btn-ghost btn-sm" href="/download">Offline in the app</Link></div>
    </div>
  );
}

function HandoffCard() {
  const audio = useAudio(); const toast = useToast();
  const [ho, setHo] = useState<{ slugs: string[]; idx: number } | null>(null);
  useEffect(() => { try { const raw = localStorage.getItem("ic-handoff"); if (raw) setHo(JSON.parse(raw)); } catch { } }, []);
  if (!ho || !ho.slugs.length) return null;
  return (
    <div className="app-section" style={{ marginTop: 12 }}>
      <div className="list-row"><div className="lr-main"><h4>Continue from another device</h4><p>{ho.slugs.length} items in the handed-off queue</p></div>
        <div style={{ display: "flex", gap: 8 }}>
          <button className="btn btn-primary btn-sm" onClick={() => { const q = ho.slugs.map((sl) => confBySlug(sl)).filter(Boolean).map((c) => queueItem(c!)); if (q.length) { audio.play(q, Math.min(ho.idx, q.length - 1)); localStorage.removeItem("ic-handoff"); setHo(null); toast("Resumed from handoff"); } }}><Icon n="play" s={12} /> Resume</button>
          <button className="icon-btn" aria-label="Dismiss handoff" onClick={() => { localStorage.removeItem("ic-handoff"); setHo(null); }}><Icon n="x" s={12} /></button>
        </div></div>
    </div>
  );
}

function DataSaverSwitch() {
  const st = useApp();
  useEffect(() => { if (st.settings.dataSaver) document.documentElement.setAttribute("data-saver", "on"); else document.documentElement.removeAttribute("data-saver"); }, [st.settings.dataSaver]);
  return <Switch title="Data saver" sub="Text and voice only — hides imagery to save data on slow networks" path="dataSaver" />;
}

function WrappedApp() {
  const st = useApp(); const toast = useToast();
  const cnt: Record<string, number> = {}; const catCnt: Record<string, number> = {};
  st.history.forEach((h) => { cnt[h.slug] = (cnt[h.slug] || 0) + 1; catCnt[h.category] = (catCnt[h.category] || 0) + 1; });
  const topCats = Object.entries(catCnt).sort((a, b) => b[1] - a[1]).slice(0, 3);
  const top = Object.entries(cnt).sort((a, b) => b[1] - a[1])[0];
  const days = [...new Set(st.history.map((h) => new Date(h.at).toDateString()))].length;
  const mins = st.history.length * 2;
  const summary = `My Year in Words — ${st.history.length} returns across ${days} days (~${mins} min). Top areas: ${topCats.map(([c]) => c).join(", ") || "—"}. Most returned: ${top ? confBySlug(top[0])?.title : "—"}.`;
  return (
    <>
      <Head title="Year in Words" sub="Your private annual review. Sharing is opt-in, one tap, plain text." />
      <div className="wrapped-card rv in">
        <span className="eyebrow on-dark">Year in Words</span>
        <div className="wrap-grid">
          <div><b>{st.history.length}</b><span>returns</span></div>
          <div><b>{days}</b><span>days practised</span></div>
          <div><b>~{mins}</b><span>honest minutes</span></div>
          <div><b>{st.journals.length}</b><span>journal entries</span></div>
        </div>
        {topCats.length > 0 && <p style={{ color: "var(--tint1)", marginTop: 18 }}>You returned most to <b style={{ color: "#fff" }}>{topCats.map(([c]) => c).join(", ")}</b>.</p>}
        {top && <p style={{ color: "var(--tint2)", marginTop: 8 }}>Your most-returned confession: “{confBySlug(top[0])?.title}”.</p>}
        <div style={{ display: "flex", gap: 10, marginTop: 22, flexWrap: "wrap" }}>
          <button className="btn btn-light" onClick={() => { (navigator.clipboard?.writeText(summary) || Promise.reject()).then(() => toast("Summary copied — share only if you want to")).catch(() => toast(summary)); }}>Copy share summary</button>
          <Link className="btn btn-ghost on-dark" href="/app/streaks">Returns map</Link>
        </div>
      </div>
    </>
  );
}
