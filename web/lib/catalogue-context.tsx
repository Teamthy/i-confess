"use client";
/* Hands the server-fetched site catalogue (GET /site/catalogue) to client
   components. hydrateCatalogue() runs during render, before any child
   renders, so the live bindings in lib/data.ts are filled by the time a
   client component reads them, on the server render and in the browser. */
import React, { createContext, useContext } from "react";
import { hydrateCatalogue, type SiteCatalogue } from "./data";

const Loaded = createContext(false);

export function CatalogueProvider({ catalogue, children }: { catalogue: SiteCatalogue | null; children: React.ReactNode }) {
  if (catalogue) hydrateCatalogue(catalogue);
  return <Loaded.Provider value={!!catalogue}>{children}</Loaded.Provider>;
}

/** False when the API could not be reached for this page render. */
export const useCatalogueLoaded = () => useContext(Loaded);

/** The honest state when the content API is unreachable: no bundled copy.
 *  Same markup as the site's status pages (marketing StatusPage). */
export function ContentUnavailable() {
  return (
    <section className="section container status-page" role="alert">
      <h1 className="h2">Content is unavailable right now</h1>
      <p className="lede">
        Confessions, categories, sessions and everything else here are served live by the I CONFESS API, and it
        could not be reached. Nothing is shown from an old copy. Please try again in a moment.
      </p>
      <div className="sp-actions"><a className="btn btn-primary" href="">Try again</a></div>
    </section>
  );
}

/** Renders children only when the catalogue loaded. */
export function CatalogueGate({ children }: { children: React.ReactNode }) {
  return useCatalogueLoaded() ? <>{children}</> : <ContentUnavailable />;
}
