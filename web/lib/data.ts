/* I CONFESS content layer — a client-side cache of GET /site/catalogue.

   Nothing in this file is content. Categories, the confession library,
   voices, plans, the journal, the FAQ, the Explore rails and the ready
   sessions are all served by the API (server/internal/api/site_catalogue.go,
   seeded from server/internal/seed). The root layout fetches the catalogue
   on the server and hands it to <CatalogueProvider>, which calls
   hydrateCatalogue() before anything below it renders; server components in
   the marketing layout do the same after awaiting getSiteCatalogue().

   The exported arrays are ES module live bindings: they are empty until the
   catalogue arrives and are reassigned, never mutated, when it does. When the
   API cannot be reached they stay empty and the layouts show an honest
   "content unavailable" state. There is deliberately no bundled fallback: a
   stale copy would publish words the editors never released (or have since
   withdrawn), and would hide an outage behind a page that looks healthy. */
import type { PlaybackItem } from "./audio-playback";

export type Category = { name: string; slug: string; description: string; tagline: string; icon: string };
export type Scripture = { book: string; chapter: number; verse: string; translation: string; direct: boolean };
export type Confession = { category: string; title: string; short: string; medium: string; long: string; intensity: number; scriptures: Scripture[]; slug: string };
export type Article = { slug: string; category: string; title: string; excerpt: string; author: string; date: string; readingTime: string; body: string[] };
export type Voice = { slug: string; name: string; description: string; type: string; gender: string; language: string; premium: boolean; status: string };
export type PlanAmount = { currency: string; minor: number; display: string };
export type Plan = { id: string; name: string; description?: string; interval: string; trialDays: number; prices: Record<string, string>; amounts: Record<string, PlanAmount>; features: string[] };
export type Session = { slug: string; category: string; minutes: number; title: string; description: string; featured: boolean; items: Confession[] };
export type Rail = { id: string; title: string; desc: string; icon?: string; cats: string[] };

/** GET /site/catalogue, exactly as the API serves it. */
export type SiteCatalogue = {
  categories: { id: string; name: string; slug: string; description: string; tagline: string; icon: string; premium: boolean }[];
  confessions: { id: string; slug: string; title: string; category: string; category_slug: string; short_text: string; medium_text: string; long_text: string; intensity: number; scriptures: Scripture[] | null }[];
  voices: { id: string; slug: string; name: string; description: string; type: string; gender: string; language: string; premium: boolean; status: string; playable: boolean }[];
  plans: { id: string; name: string; description?: string; interval: string; trial_days: number; prices: Record<string, PlanAmount>; features: string[] | null }[];
  web_checkout: { provider: string; plan_id: string; currency: string }[];
  articles: { slug: string; category: string; title: string; excerpt: string; author: string; date: string; reading_time: string; body: string[] }[];
  faqs: { slug: string; question: string; answer: string }[];
  moments: { slug: string; title: string; description: string; categories: string[] }[];
  moods: { slug: string; title: string; description: string; icon?: string; categories: string[] }[];
  packs: { slug: string; title: string; description: string; categories: string[] }[];
  sessions: { slug: string; category: string; minutes: number; title: string; description: string; featured: boolean }[];
  curations: Record<string, string[]>;
};

export let CATEGORIES: Category[] = [];
export let CONFESSIONS: Confession[] = [];
export let ARTICLES: Article[] = [];
export let VOICES: Voice[] = [];
export let PLANS: Plan[] = [];
export let FAQS: [string, string][] = [];
export let MOMENTS: Rail[] = [];
export let MOODS: Rail[] = [];
export let PACKS: Rail[] = [];
/** Every ready session; ALL_SESSIONS is the featured subset the pages list. */
export let SESSIONS: Session[] = [];
export let ALL_SESSIONS: Session[] = [];
/** Named category lists: daily-morning, daily-evening, starter-interests, care-note. */
export let CURATIONS: Record<string, string[]> = {};

let hydrated: SiteCatalogue | null = null;

/** True once a catalogue from the API has been applied. */
export const catalogueLoaded = () => hydrated !== null;

/** Apply a catalogue from the API. Idempotent for the same object. */
export function hydrateCatalogue(c: SiteCatalogue) {
  if (hydrated === c) return;
  hydrated = c;
  CATEGORIES = c.categories.map((k) => ({ name: k.name, slug: k.slug, description: k.description || "", tagline: k.tagline || k.description || "", icon: k.icon || "" }));
  CONFESSIONS = c.confessions.map((e) => ({
    slug: e.slug, title: e.title, category: e.category, intensity: e.intensity,
    short: e.short_text, medium: e.medium_text || e.short_text, long: e.long_text || e.medium_text || e.short_text,
    scriptures: e.scriptures || [],
  }));
  ARTICLES = c.articles.map((a) => ({ slug: a.slug, category: a.category, title: a.title, excerpt: a.excerpt, author: a.author, date: a.date, readingTime: a.reading_time, body: a.body || [] }));
  VOICES = c.voices.filter((v) => v.status === "active").map((v) => ({ slug: v.slug, name: v.name, description: v.description || "", type: v.type, gender: v.gender || "", language: v.language, premium: v.premium, status: v.status }));
  PLANS = c.plans.map((p) => ({
    id: p.id, name: p.name, description: p.description, interval: p.interval, trialDays: p.trial_days,
    prices: Object.fromEntries(Object.entries(p.prices || {}).map(([cur, a]) => [cur, a.display])),
    amounts: p.prices || {}, features: p.features || [],
  }));
  FAQS = c.faqs.map((f) => [f.question, f.answer]);
  MOMENTS = c.moments.map((m) => ({ id: m.slug, title: m.title, desc: m.description, cats: m.categories || [] }));
  MOODS = (c.moods || []).map((m) => ({ id: m.slug, title: m.title, desc: m.description, icon: m.icon, cats: m.categories || [] }));
  PACKS = c.packs.map((m) => ({ id: m.slug, title: m.title, desc: m.description, cats: m.categories || [] }));
  SESSIONS = c.sessions.map((s) => {
    const cat = CATEGORIES.find((k) => k.slug === s.category);
    return { ...s, items: cat ? CONFESSIONS.filter((x) => x.category === cat.name) : [] };
  });
  ALL_SESSIONS = SESSIONS.filter((s) => s.featured);
  CURATIONS = c.curations || {};
}

/* ---------- helpers ---------- */
export const catBySlug = (s: string) => CATEGORIES.find((c) => c.slug === s);
export const confBySlug = (s: string) => CONFESSIONS.find((c) => c.slug === s);
export const artBySlug = (s: string) => ARTICLES.find((a) => a.slug === s);

/* deterministic navy motif per slug — ported from the retired app */
const TONES = ["#00072D", "#051650", "#081D61", "#0A2472", "#123499", "#12141A", "#090A0F", "#051650"];
export function railColor(slug: string) { let h = 0; for (const ch of slug) h = (h * 31 + ch.charCodeAt(0)) >>> 0; return TONES[h % TONES.length]; }
const PAIRS: Record<string, [string, string]> = { "#00072D": ["#123499", "#00072D"], "#051650": ["#425EAF", "#051650"], "#081D61": ["#123499", "#081D61"], "#0A2472": ["#7288C4", "#0A2472"], "#123499": ["#A3B3DA", "#123499"], "#12141A": ["#425EAF", "#12141A"], "#090A0F": ["#123499", "#090A0F"] };
export function motifStyle(slug: string): React.CSSProperties { const b = railColor(slug); const p = PAIRS[b] || ["#123499", "#00072D"]; return { background: `linear-gradient(135deg, ${p[0]} 0%, ${p[1]} 78%)` }; }

/** Confessions in a category. Confessions carry the category NAME, not the
 *  slug; comparing against the slug silently returns nothing. */
export function confessionsFor(cat: Category): Confession[] {
  return CONFESSIONS.filter((c) => c.category === cat.name);
}

/** Category photographs shipped with the site (public/assets/cat-<slug>.jpg,
 *  provenance in web/ASSET-SOURCES.md). These are UI assets, not content: a
 *  category the server adds without a cleared photo falls back to the branded
 *  motif. */
const CATEGORY_PHOTOS = new Set<string>([
  "breakthrough", "business", "career", "children", "confidence", "creativity", "destiny", "direction", "discipline",
  "emotional-strength", "faith", "family", "favor", "finance", "forgiveness", "freedom", "gratitude", "healing", "health",
  "hope", "identity", "joy", "leadership", "love", "marriage", "overcoming-fear", "parenting", "peace", "prayer",
  "productivity", "protection", "provision", "purpose", "relationships", "rest", "spiritual-growth", "success", "wealth", "wisdom",
]);
export const CAT_IMAGES: Record<string, string> = new Proxy({} as Record<string, string>, {
  get: (_t, slug) => (typeof slug === "string" && CATEGORY_PHOTOS.has(slug) ? `cat-${slug}.jpg` : undefined),
});

/** The ready sessions for one category, shortest first. */
export function sessionsFor(catSlug: string): Session[] {
  return SESSIONS.filter((s) => s.category === catSlug).sort((a, b) => a.minutes - b.minutes);
}
export const ALL_SESSIONS: Session[] = CATEGORIES.slice(0, 12).flatMap((c) => sessionsFor(c.slug));
export const sessionBySlug = (s: string): Session | undefined => {
  const listed = ALL_SESSIONS.find((x) => x.slug === s);
  if (listed) return listed;
  // Every category has 5/10/15-minute sessions, not only the first twelve listed.
  const m = /^(.+)-(5|10|15)-min$/.exec(s);
  return m ? sessionsFor(m[1]).find((x) => x.minutes === Number(m[2])) : undefined;
};

export type QueueItem = PlaybackItem;
export const queueItem = (c: Confession, variant: "short" | "medium" | "long" = "medium"): QueueItem => ({ slug: c.slug, title: c.title, category: c.category, text: c[variant] });
export function buildQueue(s: { minutes: number; items: Confession[] }): QueueItem[] {
  const target = s.minutes * 60; const wps = 2.4; const q: QueueItem[] = []; let t = 0; let g = 0;
  const pool = s.items.length ? s.items : CONFESSIONS.slice(0, 6);
  if (!pool.length) return q;
  while (t < target - 15 && g < 24) {
    const c = pool[g % pool.length];
    const variant = t + 40 > target ? "short" : t + 90 > target ? "medium" : "long";
    q.push(queueItem(c, variant)); t += c[variant].split(/\s+/).length / wps + 6; g++;
  }
  if (!q.length) q.push(queueItem(pool[0], "short"));
  return q;
}
