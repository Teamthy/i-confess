import React from "react";
import Link from "next/link";
import { Icon, IconTile, SessionTile, ArticleCard, SectionHead, EmptyState, Logo, Mark, CatIcon } from "./ui";
import { PlayChip, PlayBtn, PlaySessionBtn, FavBtn, ShareBtn, VoicePreviewBtn, ConfTile, ConfessionFilter, ConfDetailTabs, FaqList, NewsletterForm, ContactForm, RailScroll, SearchBtn, HeroCtas, AuthLink, ReviewLog, RadioBtn, SnippetBtn, Annotations, SnippetAuto } from "./islands";
import { CATEGORIES, CONFESSIONS, CURATIONS, ARTICLES, VOICES, PLANS, FAQS, catBySlug, confBySlug, artBySlug, sessionsFor, ALL_SESSIONS, sessionBySlug, motifStyle, CAT_IMAGES, confessionsFor } from "@/lib/data";
import type { Category, Confession } from "@/lib/data";
import { CANON } from "@/lib/canon";
import { VoiceLibrary } from "@/components/voices";

/* The canon totals on the home page come from the generated canon, never from
   typed numbers — a structure change upstream has to move this copy too. */
const CANON_CHAPTERS = CANON.chapter_count;
const CANON_VERSES = CANON.verse_count;

/* ================= HOME ================= */
export function Home() {
  return (
    <>
      {/* 01 DARK HERO */}
      <section className="dhero" data-dark-hero>
        <div className="dhero-bg" aria-hidden="true">
          <img className="dh-photo" src="/assets/marketing/hero.jpg" alt="" fetchPriority="high" />
          <div className="veil" />
        </div>
        <span className="dh-kicker">Speak it. Believe it. Live it.</span>
        <h1>Confessions<br />for the real you.</h1>
        <p className="sub">Speak the truth about yourself, receive the Word against it, and build a confession practice that becomes part of how you live.</p>
        <div className="dh-cta">
          <AuthLink className="btn btn-light btn-lg" href="/app">Begin your practice</AuthLink>
          <Link className="btn btn-dim btn-lg" href="/explore">Explore the library</Link>
        </div>
        <dl className="dh-facts">
          <div><dt>{CATEGORIES.length}</dt><dd>categories</dd></div>
          <div><dt>{CONFESSIONS.length}</dt><dd>reviewed confessions</dd></div>
          <div><dt>5–15</dt><dd>minute sessions</dd></div>
        </dl>
      </section>

      {/* 03 WHO WE ARE — three pillars */}
      <section className="section container hm-intro">
        <div className="hm-intro-copy rv in">
          <span className="eyebrow">Who we are</span>
          <h2 className="h1">Words grow stronger when you <span className="accent">return</span> to them.</h2>
          <p className="lede">I CONFESS is a daily practice of spoken confession: short, Scripture-grounded declarations, read in a voice you trust, sized to the time you have.</p>
          <div className="hm-actions">
            <Link className="btn btn-primary" href="/about">About I CONFESS</Link>
            <Link className="btn btn-ghost" href="/how-it-works">How it works</Link>
          </div>
        </div>
        <ol className="hm-pillars rv in">
          <li>
            <span className="hm-num" aria-hidden="true"><Icon n="check" s={18} /></span>
            <div><h3>Reviewed words</h3><p>{CONFESSIONS.length} confessions across {CATEGORIES.length} categories, each read by a person before it is published.</p></div>
          </li>
          <li>
            <span className="hm-num" aria-hidden="true"><Icon n="mic" s={18} /></span>
            <div><h3>A licensed voice</h3><p>Every narration voice is released only after its identity and usage rights are cleared.</p></div>
          </li>
          <li>
            <span className="hm-num" aria-hidden="true"><Icon n="clock" s={18} /></span>
            <div><h3>Sized to your day</h3><p>Five, ten or fifteen minutes, morning or evening — built from the areas you choose.</p></div>
          </li>
        </ol>
      </section>

      {/* 04 CATEGORIES — navy panel, shaped photo cards */}
      <section className="section" style={{ paddingBottom: 96 }}>
        <div className="container-wide">
          <CategoryPanel
            eyebrow="Categories"
            title={<>Every season has<br />a <span className="cp-accent">confession.</span></>}
            lede="Pick the ones that name where you are. The practice follows you there."
            action={<Link className="btn btn-light" href="/categories">All {CATEGORIES.length} categories <Icon n="arrow" s={14} /></Link>}
          >
            <div className="cp-row" role="list">{CATEGORIES.slice(0, 8).map((c) => <div role="listitem" key={c.slug}><TCard c={c} /></div>)}</div>
          </CategoryPanel>
        </div>
      </section>

      {/* 05 APPROACH — four commitments */}
      <section className="section" style={{ background: "var(--paper)" }}><div className="container">
        <div className="c-head rv in">
          <span className="eyebrow">Our approach</span>
          <h2 className="h2" style={{ marginTop: 18 }}>You speak, <span className="accent">we keep it honest,</span><br />you return.</h2>
          <p className="lede c-lede">Four commitments shape every session, and none of them is negotiable.</p>
        </div>
        <div className="hm-commit">
          {([
            ["compass", "Intention", "One area of life at a time. A session asks for a few honest minutes, not an hour of scrolling."],
            ["moon", "Presence", "Nothing autoplays and nothing pings. The loudest thing in I CONFESS is the words themselves."],
            ["clock", "Repetition", "A sentence said thirty times stops being an affirmation and starts being a description."],
            ["lock", "Privacy", "Your confessions are private by default and shared only when you choose to share them."],
          ] as const).map(([ic, t, d]) => (
            <article className="hm-commit-card rv in" key={t}>
              <span className="hm-chip"><Icon n={ic} s={20} /></span>
              <h3>{t}</h3>
              <p>{d}</p>
            </article>
          ))}
        </div>
      </div></section>

      {/* 06 LARGE IMMERSIVE IMAGE + CARD */}
      <section className="band rv in">
        <img src="/assets/immersive.jpg" alt="A person listening with headphones, eyes closed, in soft morning light" loading="lazy" />
        <div className="band-card">
          <div className="bc-top"><span className="eyebrow">Why I CONFESS</span></div>
          <h3 style={{ fontSize: "clamp(24px,2.6vw,32px)" }}>Five minutes or fifteen.<br />Sized to your day.</h3>
          <p className="bc-text">Start from a category, a single confession or a ready-made session. No gimmicks, no streak guilt.</p>
          <Link className="btn btn-primary" href="/explore">Explore the library <Icon n="arrow" s={14} /></Link>
        </div>
      </section>

      {/* 07 VOICE & LICENSING */}
      <section className="section container hm-voice">
        <div className="hm-voice-copy rv in">
          <span className="eyebrow">Voice &amp; licensing</span>
          <h2 className="h1">A voice, built on <span className="accent">trust.</span></h2>
          <p className="lede">The voice you hear every morning should be one you can trust. That is why no voice is listed until it has been cleared.</p>
          <ul className="hm-checks">
            <li><Icon n="check" s={15} /> Identity confirmed with the speaker</li>
            <li><Icon n="check" s={15} /> Sample reviewed before release</li>
            <li><Icon n="check" s={15} /> Usage rights licensed in writing</li>
          </ul>
          <Link className="btn btn-primary" href="/voices">Explore the voice library</Link>
        </div>
        <div className="trust-cards">
          <Link className="trust-card tc-voice" href="/voices/grace">
            <img className="tc-photo" src="/assets/voice-grace.jpg" alt="Portrait of Grace, I CONFESS narration voice" loading="lazy" />
            <div className="tc-body">
              <span className="tc-badge"><Icon n="check" s={12} /> Licensed voice</span>
              <h3>Grace</h3>
              <p>Warm and calm. Recorded with her consent and licensed in writing.</p>
              <span className="tc-link">Hear Grace <Icon n="arrow" s={14} /></span>
            </div>
          </Link>
          <Link className="trust-card tc-policy" href="/voices">
            <span className="tc-ic" aria-hidden="true"><Icon n="shield" s={22} /></span>
            <div className="tc-body">
              <h3>Rights come first</h3>
              <p>No placeholder listings. A voice appears only after its identity, sample and usage rights are cleared.</p>
              <span className="tc-link">How voices are cleared <Icon n="arrow" s={14} /></span>
            </div>
          </Link>
        </div>
      </section>

      {/* 07c SCRIPTURE */}
      <section className="home-bible">
        <div className="hb-copy">
          <span className="eyebrow on-dark">Scripture</span>
          <h2 className="h1" style={{ marginTop: 18 }}>The whole Bible, inside the practice.</h2>
          <p className="lede" style={{ marginTop: 16 }}>
            {CANON.book_count} books, {CANON_CHAPTERS.toLocaleString()} chapters and{" "}
            {CANON_VERSES.toLocaleString()} verses — the reference distribution the reader draws from, open beside
            every confession on the platform.
          </p>
          <div className="hb-stats">
            <div><b>{CANON.book_count}</b><span>books</span></div>
            <div><b>{CANON_CHAPTERS.toLocaleString()}</b><span>chapters</span></div>
            <div><b>{CANON_VERSES.toLocaleString()}</b><span>verses</span></div>
            <div><b>7</b><span>highlight colours</span></div>
          </div>
          <div className="hb-actions">
            <Link className="btn btn-light" href="/bible">Read the Bible</Link>
            <Link className="btn btn-ghost on-dark" href="/bible/topics">Browse topics</Link>
          </div>
          <div className="hb-links">
            <Link href="/bible/search">Search</Link>
            <Link href="/bible/compare">Compare</Link>
            <Link href="/bible/plans">Plans</Link>
            <Link href="/bible/translations">Translations</Link>
          </div>
        </div>
        <div className="hb-preview" aria-hidden="true">
          <div className="hbp-card">
            <div className="hbp-bar">
              <span className="hbp-dots"><i /><i /><i /></span>
              <span>John 3 · KJV</span>
            </div>
            <div className="hbp-body">
              <p><sup>15</sup>That whosoever believeth…</p>
              <p className="hbp-mark"><sup>16</sup>For God so loved the world…</p>
              <p><sup>17</sup>For God sent not his Son…</p>
            </div>
            <div className="hbp-foot">
              <span className="hbp-chip">Highlight</span>
              <span className="hbp-chip">Note</span>
              <span className="hbp-chip">Compare</span>
              <span className="hbp-chip on">Confess from this verse</span>
            </div>
          </div>
        </div>
      </section>

      {/* 08 TRUSTED SPLIT */}
      <section className="split-full rv in">
        <div className="split-img"><img src="/assets/community.jpg" alt="Two friends in meaningful conversation" loading="lazy" /></div>
        <div className="split-card">
          <div className="sc-top"><span className="eyebrow on-dark">Your own words</span></div>
          <h3 style={{ marginTop: 28 }}>Private by default.<br />Reviewed by people.</h3>
          <ul className="hm-share">
            <li><span><Icon n="lock" s={16} /></span><div><b>Private</b>Only you can hear it. This is where every confession starts.</div></li>
            <li><span><Icon n="user" s={16} /></span><div><b>Shared</b>Send it to one person you choose, by link.</div></li>
            <li><span><Icon n="heart" s={16} /></span><div><b>Community</b>Offered to everyone — after a person reviews it.</div></li>
          </ul>
          <div className="sc-foot">
            <AuthLink className="btn btn-light" href="/app/community/create">Write your confession</AuthLink>
            <Link className="btn btn-ghost on-dark" href="/community">How sharing works</Link>
          </div>
        </div>
      </section>

      {/* 09 OUR PROMISE */}
      <section className="section container hm-promise">
        <figure className="hm-quote rv in">
          <span className="hm-qmark" aria-hidden="true">“</span>
          <blockquote>I CONFESS is built for a few honest minutes a day. No streak guilt, no noise, no autoplay — just words you chose, in a voice you trust, returned to until they become yours.</blockquote>
          <figcaption><Mark s={28} /> <span><b>Our promise</b> · The I CONFESS team</span></figcaption>
        </figure>
        <div className="hm-promise-side rv in">
          <div><b>{CONFESSIONS.length}</b><span>reviewed confessions</span></div>
          <div><b>{CATEGORIES.length}</b><span>categories</span></div>
          <div><b>0</b><span>ads or autoplay</span></div>
          <Link className="btn btn-primary" href="/how-it-works">See how a session works</Link>
        </div>
      </section>

      {/* 10 CATEGORY MARQUEE */}
      <div className="marquee" aria-hidden="true"><div className="marquee-in">{[...CATEGORIES, ...CATEGORIES].map((c, i) => <span key={i}>{c.name}</span>)}</div></div>

      {/* 11 JOURNAL */}
      <section className="section band-gray"><div className="container-wide">
        <div className="c-head rv in">
          <span className="eyebrow">Journal</span>
          <h2 className="h1" style={{ marginTop: 18 }}>Hear <span className="accent">directly</span><br />from I CONFESS.</h2>
          <Link className="btn btn-primary" href="/journal" style={{ marginTop: 26 }}>Read the journal</Link>
        </div>
        <div className="journal-grid snap" style={{ gridTemplateColumns: "repeat(3,1fr)" }}>
          {ARTICLES.slice(0, 3).map((a, i) => <ArticleCard key={a.slug} a={a} img={["journal-1.jpg", "cat-peace.jpg", "cat-faith.jpg"][i]} />)}
        </div>
      </div></section>

      {/* 11b THE APP */}
      <AppShowcase />

      {/* 12 FAQ */}
      <section className="section" style={{ background: "var(--paper)" }}><div className="container faq">
        <div className="faq-left rv in" style={{ display: "flex", flexDirection: "column", alignItems: "flex-start" }}>
          <span className="eyebrow">FAQ</span>
          <h2 className="h1" style={{ marginTop: 22 }}>Questions about<br />I CONFESS?</h2>
          <p className="lede" style={{ marginTop: 16, fontSize: 14 }}>Common questions on confessions, sessions, voices and privacy.</p>
          <div className="hm-faq-actions"><Link className="btn btn-primary" href="/faq">All questions</Link><Link className="btn btn-ghost" href="/contact">Contact us</Link></div>
        </div>
        <div className="rv in"><FaqList items={FAQS.slice(0, 4)} /></div>
      </div></section>

      {/* 13 NEWSLETTER */}
      <section className="news-full"><div className="news rv in">
        <div className="news-left">
          <span className="ast"><Icon n="mail" s={18} /></span>
          <h2>Latest words,<br />when they're ready.</h2>
          <p>One email when a new category, voice or essay lands. Never more, never sold.</p>
          <NewsletterForm />
        </div>
        <div className="news-right"><img src="/assets/newsletter.jpg" alt="A journal and phone on a quiet desk" loading="lazy" /></div>
      </div></section>

      {/* 14 FINAL CTA */}
      <section className="final-full">
        <div className="rv in" style={{ display: "flex", flexDirection: "column", alignItems: "center", textAlign: "center" }}>
          <Logo />
          <h2 className="h1" style={{ marginTop: 26 }}>Begin with <span className="accent">five minutes</span><br />tomorrow morning.</h2>
          <p className="final-cap">Free for the core practice. Premium adds depth when you want it.</p>
          <div style={{ marginTop: 34 }} className="hm-actions">
            <AuthLink className="btn btn-primary btn-lg" href="/app">Start your practice</AuthLink>
            <Link className="btn btn-ghost btn-lg" href="/pricing">See plans</Link>
          </div>
        </div>
        <div className="rv in">
          <h4 style={{ fontSize: 11, letterSpacing: ".14em", textTransform: "uppercase", color: "var(--n500)" }}>Contact us</h4>
          <div className="contact-grid">
            <div><div className="cg-l">Email</div><b><a href="mailto:hello@iconfess.app" style={{ color: "inherit" }}>hello@iconfess.app</a></b></div>
            <div><div className="cg-l">Support</div><b><Link href="/help" style={{ color: "inherit" }}>Help Center</Link></b></div>
            <div><div className="cg-l">Write to us</div><b><Link href="/contact" style={{ color: "inherit" }}>Contact form</Link></b></div>
          </div>
        </div>
      </section>
    </>
  );
}

/** The app, shown with real screens from the product rather than a drawing:
 *  the phone home and a confession, captured from the app itself. */
export function AppShowcase({ as: H = "h2" }: { as?: "h1" | "h2" }) {
  return (
    <section className="section app-show"><div className="container app-show-in">
      <div className="as-copy rv in">
        <span className="eyebrow">The I CONFESS app</span>
        <H className="h1">Carry the practice with you.</H>
        <p className="lede">One account on your phone and on the web. Your saved confessions, routines, history and streak follow you, and the words play in the voice you chose.</p>
        <ul className="as-points">
          <li><span><Icon n="headphones" s={18} /></span><div><b>Listen anywhere</b>Five, ten or fifteen minutes, on the drive or before sleep.</div></li>
          <li><span><Icon n="bell" s={18} /></span><div><b>A quiet reminder</b>At the time you pick. Nothing else pings.</div></li>
          <li><span><Icon n="dl" s={18} /></span><div><b>Offline on mobile</b>Download sessions for bad-network mornings (Premium).</div></li>
        </ul>
        <div className="as-actions">
          <AuthLink className="btn btn-primary btn-lg" href="/app">Open the web app</AuthLink>
          <span className="as-store" aria-label="App Store, beta coming soon"><b>App Store</b><small>Beta soon</small></span>
          <span className="as-store" aria-label="Google Play, beta coming soon"><b>Google Play</b><small>Beta soon</small></span>
        </div>
      </div>
      <div className="as-phones rv in" aria-hidden="true">
        <div className="as-phone back"><img src="/assets/app/app-confession.jpg" alt="" /></div>
        <div className="as-phone front"><img src="/assets/app/app-home.jpg" alt="" /></div>
      </div>
    </div></section>
  );
}

/** The navy panel category cards sit on: eyebrow pill, heading, one action. */
export function CategoryPanel({ eyebrow, title, lede, action, children, as: H = "h2" }: { eyebrow: string; title: React.ReactNode; lede?: string; action?: React.ReactNode; children: React.ReactNode; as?: "h1" | "h2" }) {
  return (
    <div className="cat-panel rv in">
      <div className="cp-head">
        <div>
          <span className="cp-eyebrow">{eyebrow}</span>
          <H className="h1 cp-title">{title}</H>
          {lede && <p className="cp-lede">{lede}</p>}
        </div>
        {action}
      </div>
      {children}
    </div>
  );
}

/** Category card: the photo seen through a shaped window with a halo band,
 *  title bottom-left and a round arrow bottom-right. The shape is fixed per
 *  category (by catalogue position), so a category looks the same everywhere. */
export function TCard({ c }: { c: Category }) {
  const n = confessionsFor(c).length;
  const img = CAT_IMAGES[c.slug];
  return (
    <Link href={"/categories/" + c.slug} className="tcard" aria-label={`${c.name} — ${n} confession${n === 1 ? "" : "s"}`}>
      <span className="t-art">
        {img ? <img src={`/assets/${img}`} alt="" loading="lazy" /> : <span className="t-motif" style={motifStyle(c.slug)} />}
        <span className="t-cat-ic" aria-hidden="true"><CatIcon slug={c.slug} s={18} /></span>
      </span>
      <span className="t-foot">
        <span className="t-text">
          <h3>{c.name}</h3>
          <span className="t-meta">{n} confession{n === 1 ? "" : "s"}</span>
        </span>
        <span className="t-orb" aria-hidden="true"><Icon n="arrow" s={14} /></span>
      </span>
    </Link>
  );
}

function PageStats({ items }: { items: [string, string][] }) {
  return (
    <div className="stats-strip rv in">
      {items.map(([v, l]) => <div key={l}><b>{v}</b><span>{l}</span></div>)}
    </div>
  );
}
function CtaBand({ title, cta = "Begin your practice", href = "/register" }: { title: string; cta?: string; href?: string }) {
  return (
    <div className="cta-band rv in">
      <h3 className="h2">{title}</h3>
      <Link className="btn btn-primary btn-lg" href={href}>{cta} <Icon n="arrow" s={14} /></Link>
    </div>
  );
}

const catBySlugCat = (name: string) => CATEGORIES.find((x) => x.name === name)?.slug || "";
export const HEAVY = ["overcoming-fear", "emotional-strength", "forgiveness", "hope", "rest"];
export function CareNote() {
  return (
    <div className="care-note rv in">
      <span className="b-ic"><Icon n="shield" s={16} /></span>
      <div><b>Some seasons are heavy.</b><p>If this is more than a theme right now, a human voice helps. <a href="https://findahelpline.com" target="_blank" rel="noopener noreferrer">Find a free, confidential helpline</a> — these words are a practice, not a substitute for care.</p></div>
    </div>
  );
}
export function ReviewLogPage() { return <ReviewLog />; }

/* ================= OTHER MARKETING PAGES ================= */
export function Explore() {
  return (
    <section className="section container" style={{ paddingTop: "calc(var(--header-h) + 56px)" }}>
      <SectionHead as="h1" eyebrow="Explore" title={<>What do you want to <span className="accent">return to</span> today?</>} right={<SearchBtn pill><Icon n="search" s={13} /> Search</SearchBtn>} />
      <div className="app-section"><div className="section-head"><h3 className="h3">Categories</h3><Link className="textlink" href="/categories">All 39 <Icon n="arrow" s={12} /></Link></div>
        <div className="tgrid snap">{CATEGORIES.slice(0, 8).map((c) => <TCard key={c.slug} c={c} />)}</div></div>
      <div className="app-section"><div className="section-head"><h3 className="h3">Confessions</h3><Link className="textlink" href="/confessions">Library <Icon n="arrow" s={12} /></Link></div>
        <div className="grid4 snap">{CONFESSIONS.slice(0, 4).map((c) => <ConfTile key={c.slug} c={c} />)}</div></div>
      <div className="app-section"><div className="section-head"><h3 className="h3">Sessions</h3><Link className="textlink" href="/sessions">All sessions <Icon n="arrow" s={12} /></Link></div>
        <div className="card-row three snap">{ALL_SESSIONS.slice(0, 3).map((s) => <SessionTile key={s.slug} s={s} />)}</div></div>
      <div className="app-section"><div className="section-head"><h3 className="h3">Voice &amp; licensing</h3><Link className="textlink" href="/voices">Voice library <Icon n="arrow" s={12} /></Link></div>
        <div className="big-tile"><div><h3>Grace — warm, calm, licensed.</h3><p>Grace is the licensed voice listed today. Any future voice will be named only after its identity, sample and usage rights are approved.</p></div><Link className="btn btn-light" href="/voices">Explore the library</Link></div></div>
      <PageStats items={[[String(CATEGORIES.length), "categories"], [String(CONFESSIONS.length), "reviewed confessions"], [String(ALL_SESSIONS.length), "ready sessions"], ["Rights", "reviewed before release"]]} />
      <CtaBand title="Not sure where to start? Begin with one honest sentence." />
    </section>
  );
}

export function Categories() {
  return (
    <section className="section container-wide" style={{ paddingTop: "calc(var(--header-h) + 56px)" }}>
      <SectionHead as="h1" eyebrow="Categories" title={`${CATEGORIES.length} areas of life. One practice.`}
        lede="Every category is a reviewed library of confessions. Order leads with the areas people reach for first in trouble."
        right={<Link className="btn btn-primary" href="/register">Choose mine <Icon n="arrow" s={14} /></Link>} />
      <div className="tgrid">{CATEGORIES.map((c) => <TCard key={c.slug} c={c} />)}</div>
      <PageStats items={[[String(CATEGORIES.length), "areas of life"], [String(CONFESSIONS.length), "confessions in the library"], ["Every one", "reviewed before publishing"], ["1–15 min", "sessions to fit your day"]]} />
      <div className="form-card rv in" style={{ marginTop: 48, maxWidth: 820 }}>
        <h3 className="h4" style={{ marginBottom: 12 }}>How to choose a category</h3>
        <div className="prose"><p>Start with the one that names the thing you would not say out loud in a group. That is usually the honest entry point. Pick up to three at registration — your routine and recommendations build around them, and you can change them any time in Settings.</p></div>
        <div style={{ marginTop: 16 }}><Link className="btn btn-primary" href="/register">Choose mine</Link></div>
      </div>
      <CtaBand title="Pick the season you are in. The words are already written." />
    </section>
  );
}

export function CategoryDetail({ slug, library = CONFESSIONS }: { slug: string; library?: Confession[] }) {
  const cat = catBySlug(slug); if (!cat) return <NotFoundBody />;
  const confs = library.filter((c) => c.category === cat.name);
  const sessions = sessionsFor(cat.slug);
  const s5 = sessions[0];
  const related = CATEGORIES.filter((c) => c.slug !== cat.slug).slice(0, 4);
  const verses = Array.from(new Map(confs.flatMap((c) => c.scriptures).map((v) => [`${v.book} ${v.chapter}:${v.verse}`, v])).values()).slice(0, 6);
  return (
    <section className="container-wide cat-page" style={{ paddingTop: "calc(var(--header-h) + 32px)", paddingBottom: 96 }}>
      <nav className="crumbs" aria-label="Breadcrumb"><Link href="/categories">Categories</Link><Icon n="chevR" s={12} /><span aria-current="page">{cat.name}</span></nav>
      <CategoryHero cat={cat} count={confs.length} actions={<>
        <PlaySessionBtn slug={s5.slug} big />
        <Link className="btn btn-ghost btn-lg" href={`/app/session-builder?cat=${cat.slug}`}>Build a session</Link>
      </>} />
      {HEAVY.includes(cat.slug) && <div style={{ marginTop: 24 }}><CareNote /></div>}
      <div className="cat-body">
        <div className="cat-main">
          <div className="section-head"><h2 className="h3">Confessions in {cat.name}</h2><span className="sh-count">{confs.length}</span></div>
          {confs.length ? <div className="cat-list">{confs.map((c) => (
            <Link key={c.slug} className="cat-row" href={`/confessions/${c.slug}`}>
              <span className="cr-ic" aria-hidden="true"><CatIcon slug={cat.slug} s={18} /></span>
              <span className="cr-main"><b>{c.title}</b><span>{c.short}</span></span>
              <span className="cr-meta">{c.scriptures[0] ? `${c.scriptures[0].book} ${c.scriptures[0].chapter}:${c.scriptures[0].verse}` : ""}</span>
              <Icon n="chevR" s={16} />
            </Link>))}</div>
            : <EmptyState icon="book" title="Library in review" sub={`New ${cat.name} confessions are with the editorial team.`} />}
        </div>
        <aside className="cat-side">
          <div className="side-card">
            <h3>Guided sessions</h3>
            <p>Built from this category, sized to the time you have.</p>
            <ul className="sess-list">{sessions.map((s) => (
              <li key={s.slug}><span className="sl-min"><b>{s.minutes}</b> min</span><span className="sl-t">{s.minutes === 5 ? "A quick reset" : s.minutes === 10 ? "Steady practice" : "Deep session"}</span><PlaySessionBtn slug={s.slug} compact label={`Play the ${s.minutes}-minute session`} /></li>))}</ul>
          </div>
          {verses.length > 0 && <div className="side-card">
            <h3>Scripture behind these words</h3>
            <ul className="verse-list">{verses.map((v) => <li key={`${v.book}${v.chapter}${v.verse}`}><Icon n="book" s={14} /><span>{v.book} {v.chapter}:{v.verse}</span><em>{v.translation}</em></li>)}</ul>
          </div>}
        </aside>
      </div>
      <div className="app-section"><div className="section-head"><h2 className="h3">Related categories</h2><Link className="textlink" href="/categories">All categories <Icon n="arrow" s={12} /></Link></div>
        <div className="tgrid snap">{related.map((c) => <TCard key={c.slug} c={c} />)}</div></div>
    </section>
  );
}

/** Shared category hero: photo panel with a dark scrim, category icon, name, tagline, facts and actions. */
export function CategoryHero({ cat, count, actions }: { cat: Category; count: number; actions: React.ReactNode }) {
  const img = CAT_IMAGES[cat.slug];
  return (
    <header className="cat-hero">
      {img ? <img className="ch-img" src={`/assets/${img}`} alt="" /> : <span className="ch-img t-motif" style={motifStyle(cat.slug)} />}
      <div className="ch-scrim" aria-hidden="true" />
      <div className="ch-body">
        <span className="ch-ic" aria-hidden="true"><CatIcon slug={cat.slug} s={22} /></span>
        <p className="ch-kicker">Category</p>
        <h1>{cat.name}</h1>
        <p className="ch-lede">{cat.tagline}</p>
        <p className="ch-desc">{cat.description}</p>
        <dl className="ch-facts">
          <div><dt>Confessions</dt><dd>{count}</dd></div>
          <div><dt>Sessions</dt><dd>5–15 min</dd></div>
          <div><dt>Reviewed</dt><dd>Every line</dd></div>
        </dl>
        <div className="ch-actions">{actions}</div>
      </div>
    </header>
  );
}

export function Confessions({ library = CONFESSIONS }: { library?: Confession[] }) {
  return (
    <section className="section container-wide" style={{ paddingTop: "calc(var(--header-h) + 56px)" }}>
      <SectionHead as="h1" eyebrow="Confession Library" title={<>Words that were <span className="accent">checked</span> before you saw them.</>} />
      <ConfessionFilter items={library} />
      <PageStats items={[[String(library.length), "confessions"], ["1–5", "intensity scale"], ["Quoted or labelled", "every Scripture line"], ["One-way", "draft → review → published"]]} />
      <CtaBand title="Find the sentence you have been trying to say." />
    </section>
  );
}

export function ConfessionDetail({ slug, library = CONFESSIONS }: { slug: string; library?: Confession[] }) {
  const c = library.find((x) => x.slug === slug); if (!c) return <NotFoundBody />;
  const cat = CATEGORIES.find((x) => x.name === c.category);
  const siblings = library.filter((x) => x.category === c.category && x.slug !== c.slug);
  return (
    <>
      <section className="container detail-hero">
        <Link className="textlink" href="/confessions"><Icon n="arrowL" s={12} /> Library</Link>
        <div style={{ display: "flex", gap: 10, marginTop: 20, flexWrap: "wrap" }}>
          <span className="tag private">{c.category}</span>
          <span className="tag public">Intensity {c.intensity}/5</span>
          {c.scriptures.map((sc, i) => <span className="tag shared" key={i}>{sc.book} {sc.chapter}:{sc.verse}</span>)}
        </div>
        <h1 className="h-display" style={{ marginTop: 18, fontSize: "clamp(34px,5vw,60px)", maxWidth: "24ch" }}>{c.title}</h1>
        <p className="lede" style={{ marginTop: 18, maxWidth: "52ch" }}>{c.short}</p>
        <div style={{ display: "flex", gap: 12, margin: "26px 0", flexWrap: "wrap" }}>
          <PlayBtn slug={c.slug} label="Play" />
          <FavBtn slug={c.slug} ghost />
          <ShareBtn slug={c.slug} />
          <RadioBtn slug={c.slug} />
          <SnippetBtn slug={c.slug} />
        </div>
        <SnippetAuto slug={c.slug} />
        <div className="prose rv in">
          <p style={{ fontSize: 19, color: "var(--deep)", fontWeight: 550 }}>“{c.long}”</p>
        </div>
      </section>

      {(CURATIONS["care-note"] || []).includes(catBySlugCat(c.category)) && <div className="container"><CareNote /></div>}
      <section className="section container" style={{ paddingTop: 0 }}>
        <ConfDetailTabs c={c} cat={cat} />
        <Annotations slug={c.slug} />
      </section>

      {siblings.length > 0 && (
        <section className="section container-wide" style={{ paddingTop: 0 }}>
          <div className="container"><div className="section-head"><h3 className="h3">More in {c.category}</h3><Link className="textlink" href="/confessions">Full library <Icon n="arrow" s={12} /></Link></div></div>
          <div className="container"><div className="grid4 snap">{siblings.slice(0, 4).map((x) => <ConfTile key={x.slug} c={x} />)}</div></div>
        </section>
      )}

      {cat && (
        <section className="section container" style={{ paddingTop: 0 }}>
          <div className="split rv in">
            <div className="split-img">{CAT_IMAGES[cat.slug] ? <img src={`/assets/${CAT_IMAGES[cat.slug]}`} alt="" loading="lazy" /> : <div className="motif" style={{ ...motifStyle(cat.slug), width: "100%", height: "100%" }} />}</div>
            <div className="split-card">
              <span className="eyebrow on-dark">Category</span>
              <h3>{cat.name}</h3>
              <p>{cat.tagline}</p>
              <div className="btns"><Link className="btn btn-light" href={`/categories/${cat.slug}`}>Open category</Link>{sessionsFor(cat.slug)[0] && <PlaySessionBtn slug={sessionsFor(cat.slug)[0].slug} />}</div>
            </div>
          </div>
        </section>
      )}
    </>
  );
}

export function Sessions() {
  return (
    <section className="section container-wide" style={{ paddingTop: "calc(var(--header-h) + 56px)" }}>
      <SectionHead as="h1" eyebrow="Session Library" title={<>An experience sized to <span className="accent">the day you had.</span></>} lede="Sessions are assembled by the engine from reviewed confessions to fit 5, 10 or 15 minutes." />
      <div className="card-row three snap" style={{ gridTemplateColumns: "repeat(3,1fr)" }}>{ALL_SESSIONS.map((s) => <SessionTile key={s.slug} s={s} />)}</div>
      <div className="container" style={{ marginTop: 8 }}>
        <PageStats items={[["5–15 min", "session lengths"], [String(ALL_SESSIONS.length), "ready sessions"], ["Assembled from", "reviewed confessions only"], ["Yours", "build your own any time"]]} />
        <CtaBand title="Five minutes today beats an hour you never schedule." cta="Build a session" href="/app/session-builder" />
      </div>
    </section>
  );
}

export function SessionDetail({ slug }: { slug: string }) {
  const s = sessionBySlug(slug); if (!s) return <NotFoundBody />;
  const cat = catBySlug(s.category)!;
  return (
    <section className="container detail-hero">
      <Link className="textlink" href="/sessions"><Icon n="arrowL" s={12} /> Sessions</Link>
      <span className="tag private" style={{ marginTop: 20, display: "inline-block" }}>{cat.name} · {s.minutes} min</span>
      <h1 className="h1" style={{ marginTop: 14 }}>{s.title}</h1>
      <p className="lede" style={{ marginTop: 14 }}>{s.description}</p>
      <div style={{ margin: "26px 0" }}><PlaySessionBtn slug={s.slug} big /></div>
      <div className="form-card rv in" style={{ maxWidth: 640 }}>
        <h3 className="h4" style={{ marginBottom: 12 }}>In this session</h3>
        {s.items.map((c) => <div className="list-row" key={c.slug}><div className="lr-main"><h4>{c.title}</h4><p>{c.category} · {c.short}</p></div><PlayChip slug={c.slug} /></div>)}
      </div>
      <div style={{ maxWidth: 640, marginTop: 28 }}>
        <div className="split-card" style={{ background: "var(--n50)", color: "inherit", borderRadius: 20, padding: 24 }}>
          <h3 style={{ color: "var(--deep)" }}>Make it a habit</h3>
          <p style={{ color: "var(--n600)" }}>Add this session to your routine and it returns at the time you choose — no streak guilt, no autoplay.</p>
          <div className="btns" style={{ marginTop: 14 }}><Link className="btn btn-primary" href="/app/routines">Add to routine</Link><Link className="btn btn-ghost" href={`/categories/${cat.slug}`}>More in {cat.name}</Link></div>
        </div>
      </div>
    </section>
  );
}

export function Voices() {
  return <VoiceLibrary />;
}

export function VoiceDetail({ slug }: { slug: string }) {
  if (slug !== "grace") return <NotFoundBody />;
  return (
    <section className="container detail-hero">
      <Link className="textlink" href="/voices"><Icon n="arrowL" s={12} /> Voices</Link>
      <div style={{ display: "flex", gap: 28, alignItems: "center", marginTop: 28, flexWrap: "wrap" }}>
        <img src="/assets/voice-grace.jpg" alt="Grace" style={{ width: 140, height: 140, borderRadius: "50%", objectFit: "cover" }} />
        <div>
          <h1 className="h1">Grace</h1>
          <p className="lede" style={{ marginTop: 8 }}>Warm, calm licensed narration voice. English.</p>
          <div style={{ display: "flex", gap: 10, marginTop: 14 }}><span className="tag shared">Listed</span><span className="tag private">Licensed · i-confess studio · global TTS</span></div>
          <div style={{ marginTop: 18 }}><VoicePreviewBtn /></div>
          <p className="small" style={{ marginTop: 10, maxWidth: "52ch" }}>This web sample uses your device’s speech engine; it is not a studio recording of Grace.</p>
        </div>
      </div>
      <div className="app-section" style={{ marginTop: 64 }}>
        <div className="section-head"><h3 className="h3">Sample words</h3></div>
        <p className="small" style={{ marginBottom: 16 }}>These reviewed confessions also play through browser speech on the web.</p>
        <div className="grid4 snap">{CONFESSIONS.slice(0, 4).map((c) => <ConfTile key={c.slug} c={c} />)}</div>
      </div>
    </section>
  );
}

export function HowItWorks() {
  return (
    <section className="section container" style={{ paddingTop: "calc(var(--header-h) + 56px)" }}>
      <SectionHead as="h1" eyebrow="How It Works" title={<>Three movements. <span className="accent">One practice.</span></>} />
      <div className="principle-grid snap" style={{ gridTemplateColumns: "repeat(3,1fr)" }}>
        <div className="p-card rv in"><span className="p-ic"><Icon n="headphones" s={20} /></span><div className="p-in"><h3>Hear it</h3><p>On the web, your browser’s speech engine reads the confession in a voice available on your device. Listening is the invitation.</p></div></div>
        <div className="p-card rv in"><span className="p-ic"><Icon n="mic" s={20} /></span><div className="p-in"><h3>Speak it</h3><p>Then you say it — out loud, at speaking volume. The words have to survive your own voice.</p></div></div>
        <div className="p-card rv in"><span className="p-ic"><Icon n="repeat" s={20} /></span><div className="p-in"><h3>Return</h3><p>Daily, in a routine you build. Repetition turns a quote into a posture.</p></div></div>
      </div>
      <div className="band rv in" style={{ marginTop: 72 }}>
        <img src="/assets/immersive.jpg" alt="" loading="lazy" />
        <div className="band-card"><h3>Five minutes is a complete practice.</h3><p>A confession, its Scripture, browser speech, and a moment of stillness at the end. Nothing withheld.</p><Link className="btn btn-primary" href="/sessions">Browse Sessions</Link></div>
      </div>
      <div className="app-section" style={{ marginTop: 64 }}>
        <div className="section-head"><h3 className="h3">What happens in your first week</h3></div>
        <div className="card-row snap">
          {[["Day 1", "You pick three categories and a time. The routine is built around the day you actually have."], ["Day 2–3", "The same confession returns. Repetition is the method, not a defect."], ["Day 4–5", "A new confession enters the slot when the first one has settled."], ["Day 7", "You review the week in History and keep what worked."]].map(([d, t]) => (
            <div className="tile" key={d}><h4>{d}</h4><p>{t}</p></div>
          ))}
        </div>
      </div>
      <CtaBand title="The practice is three movements. Start the first one." />
    </section>
  );
}

export function Premium() {
  const feats = (yearly: boolean) => ["Additional licensed voices when available", "Offline downloads on mobile", yearly ? "Two months free vs monthly" : "Longer guided sessions", "7-day trial, cancel anytime"];
  const plan = (p: typeof PLANS[0], gold: boolean) => (
    <div className={"plan-card rv in" + (gold ? " gold" : "")}>
      <div className="pc-top">
        <span className="eyebrow" style={gold ? { color: "var(--tint2)" } : { color: "var(--blue2)" }}>{p.interval === "year" ? "Annual · Best value" : "Monthly"}</span>
      </div>
      <h3 className="h3" style={{ marginTop: 20 }}>{p.name}</h3>
      <div style={{ marginTop: 8 }}><span className="price">{p.prices.USD || p.prices.NGN || Object.values(p.prices)[0] || "Price not published"}</span> {p.prices.USD && p.prices.NGN ? <span className="per">/ {p.interval} · also {p.prices.NGN} NGN</span> : <span className="per">/ {p.interval}</span>}</div>
      <ul style={{ marginTop: 14 }}>{feats(p.interval === "year").map((f, i) => <li key={i}><Icon n="check" s={14} /> {f}</li>)}</ul>
      <div style={{ marginTop: "auto", paddingTop: 26, display: "flex", flexDirection: "column", gap: 12 }}>
        <Link className={"btn btn-lg " + (gold ? "btn-light" : "btn-primary")} style={{ justifyContent: "center" }} href="/register">{p.trialDays > 0 ? `Start ${p.trialDays}-day trial` : "Get started"}</Link>
        {(() => { const regional = ["GBP", "EUR", "PHP"].filter((c) => p.prices[c]).map((c) => `${c} ${p.prices[c]}`); return regional.length ? <span className="small" style={{ textAlign: "center", ...(gold ? { color: "var(--tint2)" } : {}) }}>Regional pricing: {regional.join(" · ")}</span> : null; })()}
      </div>
    </div>
  );
  return (
    <>
      <section className="section container" style={{ paddingTop: "calc(var(--header-h) + 72px)" }}>
        <div className="c-head rv in">
          <span className="eyebrow">Premium</span>
          <h1 className="h-display" style={{ marginTop: 18 }}>Go deeper, <span className="accent">quietly.</span></h1>
          <p className="lede c-lede">The free practice is complete. Premium adds depth — not pressure.</p>
        </div>
        <div className="plan-grid" style={{ margin: "8px auto 0" }}>{PLANS.map((p) => <React.Fragment key={p.id}>{plan(p, p.interval === "year")}</React.Fragment>)}</div>
      </section>
      <section className="section container" style={{ paddingTop: 0 }}>
        <div className="premium-duo">
          <div className="form-card rv in">
            <h3 className="h4" style={{ marginBottom: 14 }}>Free vs Premium</h3>
            {[["39 categories & full library", "✓", "✓"], ["Sessions up to 15 minutes", "✓", "✓"], ["Grace voice", "✓", "✓"], ["Additional licensed voices (when available)", "—", "As approved"], ["Offline downloads (mobile)", "—", "✓"], ["Extended sessions", "—", "✓"]].map(([f, a, b], i) => (
              <div className="setting-row" key={i}><b>{f}</b><span style={{ display: "flex", gap: 40 }}><span>{a}</span><span>{b}</span></span></div>
            ))}
          </div>
          <div className="form-card rv in">
            <h3 className="h4" style={{ marginBottom: 12 }}>Premium, honestly</h3>
            <div className="prose"><p>The free practice is not a teaser — it is complete. Premium adds offline downloads for bad-network mornings and longer guided sessions; additional licensed voices appear only after their rights are approved. The 7-day trial converts only with notice, and cancelling keeps your library and history intact.</p></div>
            <div style={{ marginTop: 20 }}><Link className="btn btn-primary" href="/register">Start 7-day trial</Link></div>
          </div>
        </div>
        <CtaBand title="Try Premium for seven days. Keep the practice either way." />
      </section>
    </>
  );
}

export function Community() {
  return (
    <section className="section container" style={{ paddingTop: "calc(var(--header-h) + 56px)" }}>
      <SectionHead as="h1" eyebrow="Community" title="Your words matter too." lede="Create a confession. Keep it private. Share it intentionally. Discover community experiences — after human review." />
      <div className="principle-grid snap" style={{ gridTemplateColumns: "repeat(3,1fr)" }}>
        <div className="p-card rv in"><span className="tag private">Private</span><h3>Only you</h3><p>The default. Encrypted to your account, never reviewed, never seen.</p></div>
        <div className="p-card rv in"><span className="tag shared">Shared</span><h3>One person</h3><p>A signed link to someone you choose. It expires when you say so.</p></div>
        <div className="p-card rv in"><span className="tag public">Public</span><h3>Community</h3><p>Offered to review, approved by a human, then published with your permission.</p></div>
      </div>
      <div className="split rv in" style={{ marginTop: 72 }}>
        <div className="split-img"><img src="/assets/community.jpg" alt="" loading="lazy" /></div>
        <div className="split-card"><span className="eyebrow on-dark">Guidelines</span><h3>Review is the product.</h3><p>Nothing publishes automatically — not ever. A person reads every submission, approves or declines with a reason, and the decision is recorded.</p><div className="btns"><Link className="btn btn-light" href="/app/community/create">Create Your Confession</Link><Link className="btn btn-ghost on-dark" href="/community-guidelines">Community Guidelines</Link></div></div>
      </div>
      <div className="app-section" style={{ marginTop: 64 }}>
        <div className="section-head"><h3 className="h3">The life of a community confession</h3></div>
        <div className="card-row snap">
          {[["Written", "Your words, standing on Scripture honestly. It stays private until you decide otherwise."], ["Submitted", "You offer it for review. A reviewer reads it — not an algorithm."], ["Decided", "Approved or declined with a reason. The decision is recorded and you can withdraw any time."], ["Published", "If approved, it appears with your permission. Private stays private, always."]].map(([d, t]) => (
            <div className="tile" key={d}><h4>{d}</h4><p>{t}</p></div>
          ))}
        </div>
      </div>
      <CtaBand title="Write the sentence only you can say." cta="Create your confession" href="/app/community/create" />
    </section>
  );
}

export function About() {
  return (
    <section className="section container" style={{ paddingTop: "calc(var(--header-h) + 56px)" }}>
      <div className="story"><div className="rv in"><span className="eyebrow">About</span><h1 className="h1" style={{ marginTop: 16 }}>Built for a few <span className="accent">honest minutes</span> a day.</h1>
        <p className="lede" style={{ marginTop: 20 }}>I CONFESS began with a simple observation: every meaningful commitment in history was spoken before it was written. Speech is slower than reading. It costs breath. It makes words harder to dismiss.</p>
        <p className="lede" style={{ marginTop: 16 }}>So we built a home for that practice — curated confessions checked against the Scripture they stand on, a licensed narration voice, and sessions sized to real days.</p>
        <div className="story-cta"><Link className="btn btn-primary" href="/mission">Our Mission</Link></div></div>
        <aside className="story-side rv in"><p>We do not use streak guilt. Motion is sparing. Nothing autoplays. The loudest thing in I CONFESS should be the words themselves.</p><p className="small" style={{ marginTop: 16 }}>Design principle, from “Designing a quiet app on purpose” — the I CONFESS journal.</p></aside></div>
      <div className="brand-panel rv in" style={{ marginTop: 72 }}>
        <div className="brand-lockup" role="img" aria-label="I CONFESS — Speak it. Believe it. Live it.">
          <Mark s={88} />
          <b>I CONFESS</b>
          <span>Speak it. Believe it. Live it.</span>
        </div>
        <p className="lede" style={{ color: "var(--tint2)", maxWidth: "44ch", marginTop: 26 }}>Speak it. Believe it. Live it. — the order is the product. Speaking comes first because speech is where belief is tested, and living is where it is proven.</p>
      </div>
      <PageStats items={[[String(CATEGORIES.length), "categories"], [String(CONFESSIONS.length), "reviewed confessions"], ["Human", "review on everything published"], ["Quiet", "by design, on purpose"]]} />
      <CtaBand title="A few honest minutes a day. That is the whole pitch." />
    </section>
  );
}
export function Mission() {
  return (
    <section className="section container" style={{ paddingTop: "calc(var(--header-h) + 56px)" }}>
      <SectionHead as="h1" eyebrow="Mission" title={<>Orientation, <span className="accent">not hype.</span></>} />
      <div className="mission-split">
        <div className="prose rv in"><p>A sentence you have said thirty times stops being an affirmation and starts being a description — of who you are choosing to be. That is the quiet ambition of this product: not hype, but orientation.</p><p>We measure ourselves by returns, not reaches: did the words meet you where you were, on the fortieth morning as on the first?</p></div>
        <div className="icon-tile-grid mission-points">
          {([["check", "Reviewed, not generated", "Every confession is read by a person and stands on Scripture you can check."], ["mic", "Voices with consent", "A narration voice ships only after its rights are cleared in writing."], ["lock", "Private by default", "Your words stay yours. Nothing is shared unless you choose to share it."], ["clock", "Sized to real days", "Five, ten or fifteen minutes. A short practice is a complete practice."]] as [string, string, string][]).map(([ic, t, d]) => (
            <div className="icon-tile static" key={t}><span className="it-ic" aria-hidden="true"><Icon n={ic} s={18} /></span><span className="it-body"><b>{t}</b><span className="it-sub">{d}</span></span></div>
          ))}
        </div>
      </div>
      <CtaBand title="Orientation starts with one spoken sentence." />
    </section>
  );
}

export function Journal() {
  const imgs = ["journal-1.jpg", "cat-peace.jpg", "cat-faith.jpg", "immersive.jpg", "cat-purpose.jpg"];
  return (
    <section className="section container-wide" style={{ paddingTop: "calc(var(--header-h) + 56px)" }}>
      <SectionHead as="h1" eyebrow="The Journal" title={<>Words to <span className="accent">return to.</span></>} lede="Essays written for this product and signed I CONFESS — no invented authors." />
      <div className="journal-grid" style={{ gridTemplateColumns: "repeat(3,1fr)" }}>{ARTICLES.map((a, i) => <ArticleCard key={a.slug} a={a} img={imgs[i]} />)}</div>
      <CtaBand title="Read less. Say more. Start the practice." />
    </section>
  );
}
export function Article({ slug }: { slug: string }) {
  const a = artBySlug(slug); if (!a) return <NotFoundBody />;
  return (
    <section className="container detail-hero">
      <Link className="textlink" href="/journal"><Icon n="arrowL" s={12} /> Journal</Link>
      <span className="j-cat" style={{ display: "block", marginTop: 20 }}>{a.category}</span>
      <h1 className="h1" style={{ marginTop: 12, maxWidth: "24ch" }}>{a.title}</h1>
      <p className="small" style={{ marginTop: 14 }}>By {a.author} · {a.date} · {a.readingTime}</p>
      <div className="prose rv in" style={{ marginTop: 28 }}>{a.body.map((b, i) => <p key={i}>{b}</p>)}</div>
    </section>
  );
}
export function Stories({ slug }: { slug?: string }) {
  return (
    <section className="section container" style={{ paddingTop: "calc(var(--header-h) + 56px)" }}>
      <SectionHead as="h1" eyebrow="Stories" title={<>Real words, <span className="accent">reviewed.</span></>} />
      <div style={{ maxWidth: 640 }}><EmptyState icon="book" title="Stories arrive with the community launch" sub="Every story is reviewed by a human before publishing. We will never fill this space with invented voices." cta={<Link className="btn btn-primary" href="/app/community/create">Write the first one</Link>} /></div>
    </section>
  );
}

export function Download() {
  return <div style={{ paddingTop: "calc(var(--header-h) + 24px)" }}><AppShowcase as="h1" /></div>;
}

/** Error, offline and maintenance pages: one icon, a plain line, a way on. */
export function StatusPage({ icon, title, sub, actions }: { icon: string; title: string; sub: string; actions?: React.ReactNode }) {
  return (
    <section className="section container status-page">
      <span className="sp-ic" aria-hidden="true"><Icon n={icon} s={28} /></span>
      <h1 className="h2">{title}</h1>
      <p className="lede">{sub}</p>
      {actions && <div className="sp-actions">{actions}</div>}
    </section>
  );
}

export function NotFoundBody() {
  return <StatusPage icon="compass" title="We couldn't find that page" sub="The address doesn't match anything in I CONFESS. It may have moved, or the link may be incomplete."
    actions={<><Link className="btn btn-primary" href="/">Go to home</Link><Link className="btn btn-ghost" href="/explore">Explore the library</Link></>} />;
}

export function Legal({ kind }: { kind: string }) {
  const L: Record<string, [string, string[]]> = {
    privacy: ["Privacy", ["Your private confessions are yours. They are stored against your account, never indexed for search, never reviewed unless you explicitly submit them, and never used to train anything.", "We collect the minimum needed to run the service: an email address, your content, and playback events that make “continue listening” possible. Analytics events are product events, not advertising profiles.", "If you sign up for the newsletter we keep only that address, and every email carries a one-click unsubscribe link. Messages sent through the contact form are kept so we can reply.", "When you describe what you need to the session builder, that description alone may be sent to Anthropic's Claude to interpret it — never your name, email or saved confessions.", "You can export or delete your account and its content from Settings. Deletion is complete, not a hide."]],
    terms: ["Terms", ["I CONFESS provides curated confession content, audio narration and session tooling. You may use it personally; you may not scrape, resell or redistribute the library.", "Content you create remains yours. If you submit it for community publication you grant us a licence to publish it after review, revocable by withdrawing the submission.", "Premium subscriptions renew until cancelled and are billed by the stores or our billing provider; the 7-day trial converts only with notice."]],
    cookies: ["Cookies", ["We use a session cookie for sign-in and a preferences cookie for settings. We do not use third-party advertising cookies.", "Analytics are first-party product events (a session started, a confession played) and respect your consent choice at registration."]],
    guidelines: ["Community Guidelines", ["Community confessions must stand on Scripture honestly, harm no person or group, and be your own words.", "Nothing publishes automatically. A human reviewer approves or declines with a reason; repeated violations close the submission path.", "Private stays private. Sharing someone else's words requires their explicit share link."]],
    policy: ["Content Policy", ["Every confession is drafted, edited and checked against the Scripture it claims to stand on. Quotations must quote; allusions must allude honestly.", "The pipeline is one-way: draft → review → published, enforced by the platform, not by habit."]],
  };
  const [title, paras] = L[kind] || L.privacy;
  const others: [string, string][] = [["/privacy", "Privacy"], ["/terms", "Terms"], ["/cookies", "Cookies"], ["/community-guidelines", "Community Guidelines"], ["/content-policy", "Content Policy"]];
  return (
    <section className="section container legal-page" style={{ paddingTop: "calc(var(--header-h) + 56px)" }}>
      <SectionHead as="h1" eyebrow="Legal" title={title} lede="Written to be read. If anything here is unclear, ask us and a person will answer." />
      <div className="legal-grid">
        <aside className="legal-nav" aria-label="Policies">
          <span className="legal-nav-title">Policies</span>
          {others.map(([h, l]) => <Link key={h} href={h} aria-current={l === title ? "page" : undefined}>{l}</Link>)}
        </aside>
        <div className="legal-body">
          {paras.map((p, i) => (
            <p className="legal-item" key={i}>{p}</p>
          ))}
          <div className="legal-help">
            <span className="it-ic" aria-hidden="true"><Icon n="info" s={18} /></span>
            <div><b>Questions about this policy?</b><span>Write to us and a person replies, usually within two working days.</span></div>
            <Link className="btn btn-primary btn-sm" href="/contact">Contact us</Link>
          </div>
        </div>
      </div>
    </section>
  );
}

export function HelpCenter() {
  const main: [string, string, string, string][] = [["/faq", "info", "FAQ", "The eleven honest answers."], ["/app/settings", "gear", "Settings", "Playback, privacy, notifications, accessibility."], ["/app/subscription", "card", "Subscription", "Plans, trial, cancel, restore."], ["/community-guidelines", "shield", "Guidelines", "What publishes, and why."]];
  const topics: [string, string, string, string][] = [["/how-it-works", "play", "How a session works", "Hear it, speak it, return to it."], ["/voices", "mic", "Voices & licensing", "Why only licensed voices ship."], ["/content-policy", "check", "How review works", "The one-way pipeline: draft, review, published."], ["/app/history", "clock", "Your history & streak", "Where your sessions live."], ["/download", "dl", "Mobile & offline", "What works today, what is coming."], ["/contact", "edit", "Talk to a human", "We read everything."]];
  return (
    <section className="section container" style={{ paddingTop: "calc(var(--header-h) + 56px)" }}>
      <SectionHead as="h1" eyebrow="Help Center" title={<>What do you need <span className="accent">right now?</span></>} lede="Start with the four places most questions end up, or pick a topic below." />
      <div className="icon-tile-grid four">{main.map(([h, ic, t, s]) => <IconTile key={h} href={h} icon={ic} title={t} sub={s} />)}</div>
      <div className="app-section" style={{ marginTop: 56 }}>
        <div className="section-head"><h3 className="h3">Popular topics</h3></div>
        <div className="icon-tile-grid">{topics.map(([h, ic, t, s]) => <IconTile key={h} href={h} icon={ic} title={t} sub={s} />)}</div>
      </div>
      <CtaBand title="Still stuck? A person reads every message." cta="Contact us" href="/contact" />
    </section>
  );
}
export function FaqPage() {
  return (
    <section className="section container faq">
      <div className="faq-left rv in"><span className="eyebrow">FAQ</span><h1 className="h1" style={{ marginTop: 16 }}>Finally, some <span className="accent">answers.</span></h1><p className="lede" style={{ marginTop: 16 }}>Everything people actually ask.</p><div style={{ marginTop: 24 }}><Link className="btn btn-primary" href="/help">Help Center</Link></div></div>
      <div className="rv in"><FaqList items={FAQS} /></div>
    </section>
  );
}
export function Contact() {
  return (
    <section className="section container" style={{ paddingTop: "calc(var(--header-h) + 56px)" }}>
      <SectionHead as="h1" eyebrow="Contact" title={<>We read <span className="accent">everything.</span></>} lede="Questions, feedback, a confession that didn't sit right — a person reads every message and replies." />
      <div className="contact-layout">
        <ContactForm />
        <aside className="contact-aside">
          <div className="contact-card dark">
            <span className="it-ic" aria-hidden="true"><Icon n="edit" s={18} /></span>
            <b>Email</b>
            <a href="mailto:hello@iconfess.app">hello@iconfess.app</a>
            <span>Replies usually within two working days.</span>
          </div>
          <IconTile href="/help" icon="info" title="Help Center" sub="Guides and quick answers" />
          <IconTile href="/faq" icon="book" title="FAQ" sub="The questions people actually ask" />
          <IconTile href="/community-guidelines" icon="shield" title="Community guidelines" sub="What publishes, and why" />
        </aside>
      </div>
    </section>
  );
}
