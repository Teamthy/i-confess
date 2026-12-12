import React from "react";
import Link from "next/link";
import { MARK_ASPECT, MARK_PATH, MARK_VIEWBOX } from "@/lib/brand-mark";
import { CAT_ICONS } from "@/lib/category-icons";
import { SHAPE_KEYS, shapeClipPaths } from "@/lib/card-shapes";
import { type Session, type Article } from "@/lib/data";

const IC: Record<string, React.ReactNode> = {
  arrow: <path d="M5 12h14M13 6l6 6-6 6" />, arrowL: <path d="M19 12H5M11 6l-6 6 6 6" />,
  play: <path d="M8 5.5v13l11-6.5z" fill="currentColor" stroke="none" />, pause: <path d="M8 5v14M16 5v14" strokeWidth="2.6" />,
  next: <path d="M5 5v14l9-7zM17 5v14" />, prev: <path d="M19 5v14l-9-7zM7 5v14" />,
  plus: <path d="M12 5v14M5 12h14" />, minus: <path d="M5 12h14" />,
  heart: <path d="M12 20s-7-4.6-9.3-9A5.4 5.4 0 0 1 12 6.6 5.4 5.4 0 0 1 21.3 11C19 15.4 12 20 12 20z" />,
  search: <><circle cx="11" cy="11" r="7" /><path d="m20 20-3.5-3.5" /></>,
  eye: <><path d="M2 12s3.5-6 10-6 10 6 10 6-3.5 6-10 6-10-6-10-6Z" /><circle cx="12" cy="12" r="2.5" /></>,
  eyeOff: <><path d="m3 3 18 18" /><path d="M10.6 6.2A10.8 10.8 0 0 1 12 6c6.5 0 10 6 10 6a16.8 16.8 0 0 1-3.1 3.7M6.2 6.5C3.5 8.1 2 12 2 12s3.5 6 10 6a10.7 10.7 0 0 0 3-.4" /><path d="M9.9 9.9a3 3 0 0 0 4.2 4.2" /></>,
  bell: <><path d="M6 9a6 6 0 1 1 12 0c0 5 2 6 2 6H4s2-1 2-6" /><path d="M10 20a2 2 0 0 0 4 0" /></>,
  shield: <path d="M12 3l8 3v6c0 5-3.5 8-8 9-4.5-1-8-4-8-9V6z" />,
  home: <path d="M4 11l8-7 8 7v9a1 1 0 0 1-1 1h-5v-6h-4v6H5a1 1 0 0 1-1-1z" />,
  compass: <><circle cx="12" cy="12" r="9" /><path d="m15 9-2 5-4 1 2-5z" /></>,
  clock: <><circle cx="12" cy="12" r="9" /><path d="M12 7v5l3 3" /></>,
  user: <><circle cx="12" cy="8" r="4" /><path d="M4 21c1-4 4-6 8-6s7 2 8 6" /></>,
  gear: <><circle cx="12" cy="12" r="3.2" /><path d="M12 2.8l1.5 2.6 3-.6 1 2.8 2.9 1-.3 3 2.1 2.4-2.1 2.4.3 3-2.9 1-1 2.8-3-.6L12 21.2l-1.5-2.6-3 .6-1-2.8-2.9-1 .3-3L1.8 12l2.1-2.4-.3-3 2.9-1 1-2.8 3 .6z" strokeWidth="1.2" /></>,
  book: <><path d="M4 5a2 2 0 0 1 2-2h14v18H6a2 2 0 0 0-2 2z" /><path d="M4 19a2 2 0 0 1 2-2h14" /></>,
  mic: <><rect x="9" y="3" width="6" height="11" rx="3" /><path d="M5 11a7 7 0 0 0 14 0M12 18v3" /></>,
  cal: <><rect x="3" y="5" width="18" height="16" rx="2" /><path d="M3 10h18M8 3v4M16 3v4" /></>,
  dl: <path d="M12 3v12m0 0 4-4m-4 4-4-4M4 21h16" />,
  upload: <path d="M12 21V9m0 0 4 4m-4-4-4 4M4 3h16" />,
  share: <><circle cx="6" cy="12" r="2.5" /><circle cx="17" cy="6" r="2.5" /><circle cx="17" cy="18" r="2.5" /><path d="m8.3 10.8 6.4-3.6M8.3 13.2l6.4 3.6" /></>,
  check: <path d="m5 12.5 4.5 4.5L19 7" />, x: <path d="M6 6l12 12M18 6 6 18" />,
  lock: <><rect x="5" y="11" width="14" height="9" rx="2" /><path d="M8 11V8a4 4 0 0 1 8 0v3" /></>,
  spark: <path d="M12 3v4M12 17v4M3 12h4M17 12h4M6 6l2.5 2.5M15.5 15.5 18 18M18 6l-2.5 2.5M8.5 15.5 6 18" />,
  menu: <path d="M4 6h16M4 12h16M4 18h16" />,
  sliders: <><path d="M4 7h10M18 7h2M4 17h2M10 17h10" /><circle cx="16" cy="7" r="2" /><circle cx="8" cy="17" r="2" /></>,
  chevR: <path d="m9 6 6 6-6 6" />,
  chevL: <path d="m15 6-6 6 6 6" />,
  bookmark: <path d="M6 3h12v18l-6-4.5L6 21z" />,
  gift: <><rect x="3" y="8" width="18" height="4" rx="1" /><path d="M12 8v13M19 12v7a2 2 0 0 1-2 2H7a2 2 0 0 1-2-2v-7M7.5 8a2.5 2.5 0 0 1 0-5C10 3 12 8 12 8s2-5 4.5-5a2.5 2.5 0 0 1 0 5" /></>,
  flame: <path d="M8.5 14.5A2.5 2.5 0 0 0 11 12c0-1.38-.5-2-1-3-1.07-2.14-.22-4.05 2-6 .5 2.5 2 4.9 4 6.5 2 1.6 3 3.5 3 5.5a7 7 0 1 1-14 0c0-1.15.43-2.29 1-3a2.5 2.5 0 0 0 2.5 2.5z" />,
  repeat: <><path d="m17 2 4 4-4 4" /><path d="M3 11v-1a4 4 0 0 1 4-4h14" /><path d="m7 22-4-4 4-4" /><path d="M21 13v1a4 4 0 0 1-4 4H3" /></>,
  card: <><rect x="2" y="5" width="20" height="14" rx="2" /><path d="M2 10h20" /></>,
  msg: <path d="M21 15a2 2 0 0 1-2 2H7l-4 4V5a2 2 0 0 1 2-2h14a2 2 0 0 1 2 2z" />,
  mail: <><rect x="2" y="4" width="20" height="16" rx="2" /><path d="m22 7-10 6L2 7" /></>,
  star: <path d="M12 2l3.09 6.26L22 9.27l-5 4.87 1.18 6.88L12 17.77l-6.18 3.25L7 14.14 2 9.27l6.91-1.01z" />,
  layers: <><path d="m12 2 10 5-10 5L2 7z" /><path d="m2 17 10 5 10-5" /><path d="m2 12 10 5 10-5" /></>,
  headphones: <path d="M3 14h3a2 2 0 0 1 2 2v3a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2v-7a9 9 0 0 1 18 0v7a2 2 0 0 1-2 2h-1a2 2 0 0 1-2-2v-3a2 2 0 0 1 2-2h3" />,
  wave: <path d="M3 12c2 0 2-4 4-4s2 8 4 8 2-8 4-8 2 8 4 8 2-4 4-4" strokeWidth="1.6" />,
  edit: <><path d="M4 20h4L20 8l-4-4L4 16z" /><path d="m13 7 4 4" /></>,
  chart: <path d="M4 20V6M4 20h16M8 16v-5M12 16V8M16 16v-3" />,
  sun: <><circle cx="12" cy="12" r="4" /><path d="M12 2v3M12 19v3M2 12h3M19 12h3M4.5 4.5l2 2M17.5 17.5l2 2M19.5 4.5l-2 2M6.5 17.5l-2 2" /></>,
  moon: <path d="M20 14.5A8.5 8.5 0 0 1 9.5 4a8.5 8.5 0 1 0 10.5 10.5z" />,
  exit: <path d="M15 4h4a1 1 0 0 1 1 1v14a1 1 0 0 1-1 1h-4M10 8l-4 4 4 4M6 12h10" />,
  info: <><circle cx="12" cy="12" r="9" /><path d="M12 10.5V17M12 7.2v.2" /></>,
  ne: <path d="M7 17 17 7M9 7h8v8" />,
  grid: <><circle cx="8" cy="8" r="1.6" fill="currentColor" stroke="none"/><circle cx="16" cy="8" r="1.6" fill="currentColor" stroke="none"/><circle cx="8" cy="16" r="1.6" fill="currentColor" stroke="none"/><circle cx="16" cy="16" r="1.6" fill="currentColor" stroke="none"/></>,
  ast: <path d="M12 4v16M5.1 8l13.8 8M18.9 8 5.1 16" strokeWidth="2.4" />,
};
export function Icon({ n, s = 18 }: { n: string; s?: number }) {
  return <svg className="ic" width={s} height={s} viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth={1.8} strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">{IC[n]}</svg>;
}

/** The category-card cut-out shapes, defined once per document (root layout). */
export function CardShapeDefs() {
  return (
    <svg width="0" height="0" style={{ position: "absolute" }} aria-hidden="true" focusable="false">
      <defs>
        {/* Fallback fill when a category has no licensed photo (objectBoundingBox
            units, so one gradient serves every card). */}
        <linearGradient id="tshape-motif" x1="0" y1="0" x2="1" y2="1">
          <stop offset="0" stopColor="#425EAF" />
          <stop offset="1" stopColor="#051650" />
        </linearGradient>
        {SHAPE_KEYS.map((k) => (
          <clipPath key={k} id={`tshape-${k}`} clipPathUnits="objectBoundingBox">
            {shapeClipPaths(k).map((d, i) => <path key={i} d={d} />)}
          </clipPath>
        ))}
      </defs>
    </svg>
  );
}

/** The I CONFESS mark, traced from the approved logo (design/brand). */
export function Mark({ s = 30 }: { s?: number }) {
  return (
    <svg className="mark" width={s} height={Math.round(s * MARK_ASPECT)} viewBox={MARK_VIEWBOX} aria-hidden="true">
      <path fill="currentColor" fillRule="evenodd" d={MARK_PATH} />
    </svg>
  );
}
/** The official lockup (design/brand/source-lockup.jpg, the same one the
 *  mobile splash shows): the mark beside the Montserrat wordmark, with the
 *  tagline set to the wordmark's width underneath. `stacked` is the splash
 *  composition, mark above words. */
export function Lockup({ tagline = true, stacked, s }: { tagline?: boolean; stacked?: boolean; s?: number }) {
  return (
    <span className={"lockup" + (stacked ? " stacked" : "") + (tagline ? "" : " no-tag")}>
      <Mark s={s ?? (stacked ? 56 : 34)} />
      <span className="lk-words">
        <b>I CONFESS</b>
        {tagline && <small>SPEAK IT. BELIEVE IT. LIVE IT.</small>}
      </span>
    </span>
  );
}
export function Logo({ onDark, tagline = true }: { onDark?: boolean; tagline?: boolean }) {
  return (
    <Link className={"logo" + (onDark ? " on-dark" : "")} href="/" style={onDark ? { color: "#fff" } : undefined} aria-label="I CONFESS home">
      <Lockup tagline={tagline} />
    </Link>
  );
}

export function SectionHead({ eyebrow, title, lede, right, onDark, as: H = "h2" }: { eyebrow?: React.ReactNode; title?: React.ReactNode; lede?: React.ReactNode; right?: React.ReactNode; onDark?: boolean; /** "h1" when this heads the page. */ as?: "h1" | "h2" }) {
  return (
    <div className="section-head rv in">
      <div>
        {eyebrow && <span className={"eyebrow" + (onDark ? " on-dark" : "")}>{eyebrow}</span>}
        {title && <H className="h1" style={{ marginTop: eyebrow ? 14 : 0 }}>{title}</H>}
        {lede && <p className="lede" style={{ marginTop: 14, maxWidth: "52ch" }}>{lede}</p>}
      </div>
      {right}
    </div>
  );
}

export function SessionTile({ s }: { s: Session }) {
  return (
    <Link className="tile rv in" href={`/sessions/${s.slug}`}>
      <span className="t-meta">{s.category} · {s.minutes} min</span>
      <h4>{s.title}</h4>
      <p>{s.description}</p>
      <span className="textlink" style={{ marginTop: 6 }}>Start experience <Icon n="arrow" s={12} /></span>
    </Link>
  );
}

export function ArticleCard({ a, img }: { a: Article; img: string }) {
  return (
    <Link className="j-card rv in" href={`/journal/${a.slug}`}>
      <div className="j-media"><img src={`/assets/${img}`} alt="" loading="lazy" /></div>
      <div className="j-body"><span className="j-cat">{a.category}</span><h3>{a.title}</h3></div>
      <div className="j-foot"><span className="j-arrow2"><Icon n="ne" s={15} /></span></div>
    </Link>
  );
}

export function PhoneMock({ big }: { big?: boolean }) {
  return (
    <div className={"phone-mock" + (big ? " big" : "")} aria-hidden="true">
      <div className="pm-line short" /><div className="pm-line" /><div className="pm-line" />
      <div className="pm-card"><span className="play-chip"><Icon n="play" s={10} /></span><span className="pm-line" /></div>
      <div className="pm-line short" />
    </div>
  );
}

export function EmptyState({ icon, title, sub, cta }: { icon: string; title: string; sub: string; cta?: React.ReactNode }) {
  return (
    <div className="empty-state wf-empty">
      <span className="e-ic"><Icon n={icon} s={44} /></span>
      <h3>{title}</h3><p>{sub}</p>
      {cta && <div className="wf-empty-cta">{cta}</div>}
    </div>
  );
}

export function Reveal({ children, className, as }: any) {
  const Tag = as || "div";
  return <Tag className={"rv in " + (className || "")}>{children}</Tag>;
}

/** A navigation card: icon chip, title, one line of context and an arrow.
 *  Used wherever a page is mostly a list of places to go next. */
export function IconTile({ href, icon, title, sub, meta }: { href: string; icon: string; title: string; sub?: string; meta?: string }) {
  return (
    <Link className="icon-tile" href={href}>
      <span className="it-ic" aria-hidden="true"><Icon n={icon} s={18} /></span>
      <span className="it-body">
        {meta && <span className="it-meta">{meta}</span>}
        <b>{title}</b>
        {sub && <span className="it-sub">{sub}</span>}
      </span>
      <span className="it-arrow" aria-hidden="true"><Icon n="arrow" s={14} /></span>
    </Link>
  );
}

/** The category's own icon (Lucide, 24px stroke grid). Falls back to the book glyph. */
export function CatIcon({ slug, s = 20 }: { slug: string; s?: number }) {
  const inner = CAT_ICONS[slug];
  if (!inner) return <Icon n="book" s={s} />;
  return (
    <svg className="cat-ic" width={s} height={s} viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth={1.75}
      strokeLinecap="round" strokeLinejoin="round" aria-hidden="true" focusable="false" dangerouslySetInnerHTML={{ __html: inner }} />
  );
}
