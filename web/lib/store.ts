"use client";
import { useSyncExternalStore } from "react";
import { defaultSettings, hydrateSettings, type AppSettings } from "./preferences";
import { migrateLocalSchedules, type ScheduleRecord } from "./schedules";
import { storedToken } from "./session-token";

export type AppState = {
  user: null | { name: string; email: string; plan: string; interests: string[] };
  favs: string[];
  history: { slug: string; title: string; category: string; at: number }[];
  routines: { slot: string; cats: string[] }[];
  schedule: ScheduleRecord[];
  community: { slug: string; title: string; text: string; visibility: string; status: string; category: string; at: number }[];
  shared: Record<string, { slug: string; at: number }>;
  settings: AppSettings;
  streak: { count: number; last: string | null };
  recentSearches: string[];
  /** Signed in, `id` is the server's entry id and `rowVersion` its version. */
  /** `owner` marks a device-only entry that belongs to that account (a voice
   *  note, or an upload that failed when it first signed in here). */
  journals: { id: number | string; date: string; title: string; text: string; mood: string; audio?: string; rowVersion?: number; owner?: string }[];
  downloads: string[];
  memory: { ref: string; text: string; title: string; box: number; due: number; id?: string; owner?: string }[];
  seasons: { id: number; name: string; cats: string[]; active: boolean; archived: boolean }[];
  partners: { name: string; code: string; since: number }[];
  family: { id: number; name: string; role: string; band: string }[];
  partnerQueue: string[];
  annotations: Record<string, string>;
  /** The account whose server data is loaded into this state; null when the
   *  state is this device's own (signed out, or no API). */
  syncedAs?: string | null;
  /** Set when the reader hides the sidebar tour card (persisted locally). */
  promoHidden?: boolean;
};

export const defaults = (): AppState => ({
  user: null, favs: [], history: [], routines: [], schedule: [], community: [], shared: {},
  settings: defaultSettings(),
  streak: { count: 0, last: null }, recentSearches: [], journals: [], downloads: [], memory: [], seasons: [], partners: [], family: [], partnerQueue: [], annotations: {},
});

const KEY = "iconfess:v1";
function load(): AppState {
  const d = defaults();
  if (typeof window === "undefined") return d;
  try {
    const raw = JSON.parse(localStorage.getItem(KEY) || "{}");
    if (!raw || typeof raw !== "object" || Array.isArray(raw)) return d;
    const next = { ...d, ...raw, settings: hydrateSettings(raw.settings) } as AppState;
    next.schedule = migrateLocalSchedules(raw.schedule, next.user?.email || "");
    return next;
  } catch { return d; }
}
const serverSnapshot = defaults();
let state: AppState = typeof window === "undefined" ? serverSnapshot : load();
const listeners = new Set<() => void>();
const persist = () => { try { localStorage.setItem(KEY, JSON.stringify(state)); } catch { } };
export function getAppState(): AppState { return state; }
export function mutate(fn: (s: AppState) => void) {
  // Immutable snapshots matter to effects driving audio and cross-tab reminders.
  const next = structuredClone(state);
  fn(next); state = next; persist(); listeners.forEach((l) => l());
}
if (typeof window !== "undefined") window.addEventListener("storage", (event) => {
  if (event.key === KEY) { state = load(); listeners.forEach((l) => l()); }
});
/** Observe every committed change (the account sync uses this to push writes). */
export function subscribeApp(fn: () => void): () => void { listeners.add(fn); return () => { listeners.delete(fn); }; }
export function useApp(): AppState {
  return useSyncExternalStore(
    (cb) => { listeners.add(cb); return () => listeners.delete(cb); },
    () => state,
    () => serverSnapshot
  );
}
/**
 * Product events.
 *
 * Two pipelines used to exist: a local ring buffer here, and the consented
 * server pipeline in lib/analytics.ts that batches to POST /analytics/batch.
 * They are one seam now — this records locally (so the site works with no API
 * and no account), and forwards to the server pipeline when a real session
 * exists and the reader has consented. Event names are the contract; payloads
 * never carry private content.
 */
export function track(name: string, props?: Record<string, unknown>) {
  try {
    const evs = JSON.parse(localStorage.getItem("iconfess:events") || "[]");
    evs.push({ name, props: props || {}, at: Date.now() });
    localStorage.setItem("iconfess:events", JSON.stringify(evs.slice(-400)));
  } catch { }
  try {
    const token = storedToken();
    if (token) {
      void import("./analytics").then((m) => m.track(token, name as never, props));
    }
  } catch { }
}
