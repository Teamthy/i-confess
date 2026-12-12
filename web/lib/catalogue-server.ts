/* Server only. Reads the site catalogue (GET /site/catalogue) for server
   components and the root layout. A failure returns null; callers show the
   "content unavailable" state rather than any bundled copy. */
import { API_URL } from "./api";
import { hydrateCatalogue, type SiteCatalogue } from "./data";

export async function getSiteCatalogue(): Promise<SiteCatalogue | null> {
  try {
    const res = await fetch(`${API_URL}/site/catalogue`, { next: { revalidate: 60 }, signal: AbortSignal.timeout(4000) });
    if (!res.ok) return null;
    const data = (await res.json()) as SiteCatalogue;
    if (!Array.isArray(data?.categories) || !Array.isArray(data?.confessions)) return null;
    return data;
  } catch {
    return null;
  }
}

/** Fetch and apply the catalogue for the server render. True when it loaded. */
export async function loadSiteCatalogue(): Promise<SiteCatalogue | null> {
  const c = await getSiteCatalogue();
  if (c) hydrateCatalogue(c);
  return c;
}
