/* Server components only. The published confession library, from the site
   catalogue (GET /site/catalogue). When the API cannot be reached the library
   is empty and the page shows the unavailable state; there is no bundled copy
   to fall back to, because it would publish words the editors have not
   released (or have withdrawn). */
import { loadSiteCatalogue } from "./catalogue-server";
import { CONFESSIONS, type Confession } from "./data";

export type Library = { confessions: Confession[]; source: "api" | "unavailable" };

export async function getLibrary(): Promise<Library> {
  const catalogue = await loadSiteCatalogue();
  return catalogue ? { source: "api", confessions: CONFESSIONS } : { source: "unavailable", confessions: [] };
}
