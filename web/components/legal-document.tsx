/* The privacy policy and terms, as served by the API (GET /site/legal/{kind}).

   The text lives once, in server/internal/legal/*.md. This server component
   fetches it and renders the small Markdown subset those files use: headings,
   paragraphs, bullet lists, tables, **bold**, `code` and [links](url). Nothing
   from the response is inserted as HTML. If the API can't be reached the page
   says so and links to the contact page, rather than showing an old copy. */
import Link from "next/link";
import React from "react";
import { API_URL } from "@/lib/api";
import { SectionHead, Icon } from "./ui";

type LegalDoc = { kind: string; title: string; updated: string; markdown: string };

async function fetchLegal(kind: string): Promise<LegalDoc | null> {
  try {
    const res = await fetch(`${API_URL}/site/legal/${kind}`, { next: { revalidate: 300 }, signal: AbortSignal.timeout(4000) });
    if (!res.ok) return null;
    const doc = (await res.json()) as LegalDoc;
    return typeof doc?.markdown === "string" ? doc : null;
  } catch {
    return null;
  }
}

/** **bold**, `code` and [text](href); everything else is plain text. */
function inline(text: string, key: string): React.ReactNode[] {
  const out: React.ReactNode[] = [];
  const re = /\*\*([^*]+)\*\*|`([^`]+)`|\[([^\]]+)\]\(([^)\s]+)\)/g;
  let last = 0;
  let m: RegExpExecArray | null;
  let i = 0;
  while ((m = re.exec(text))) {
    if (m.index > last) out.push(text.slice(last, m.index));
    const k = `${key}-${i++}`;
    if (m[1] !== undefined) out.push(<strong key={k}>{m[1]}</strong>);
    else if (m[2] !== undefined) out.push(<code key={k}>{m[2]}</code>);
    else {
      const href = m[4];
      const safe = /^(https?:|mailto:|\/)/.test(href) ? href : "#";
      out.push(safe.startsWith("/") ? <Link key={k} href={safe}>{m[3]}</Link> : <a key={k} href={safe} rel="noopener noreferrer">{m[3]}</a>);
    }
    last = re.lastIndex;
  }
  if (last < text.length) out.push(text.slice(last));
  return out;
}

const cells = (row: string) => row.trim().replace(/^\||\|$/g, "").split("|").map((c) => c.trim());

function render(markdown: string): React.ReactNode[] {
  const lines = markdown.split("\n");
  const blocks: React.ReactNode[] = [];
  let i = 0;
  while (i < lines.length) {
    const line = lines[i];
    const k = `b${i}`;
    if (!line.trim()) { i++; continue; }
    if (line.startsWith("# ") || line.startsWith("**Last updated:**")) { i++; continue; } // shown in the page header
    if (line.startsWith("## ")) { blocks.push(<h2 key={k} className="h4" style={{ marginTop: 28 }}>{inline(line.slice(3), k)}</h2>); i++; continue; }
    if (line.startsWith("### ")) { blocks.push(<h3 key={k} className="h5" style={{ marginTop: 20 }}>{inline(line.slice(4), k)}</h3>); i++; continue; }
    if (/^\s*[-*] /.test(line)) {
      const items: string[] = [];
      while (i < lines.length && /^\s*[-*] /.test(lines[i])) { items.push(lines[i].replace(/^\s*[-*] /, "")); i++; }
      blocks.push(<ul key={k} style={{ margin: "12px 0", paddingLeft: 22, lineHeight: 1.75 }}>{items.map((t, j) => <li key={j}>{inline(t, `${k}-${j}`)}</li>)}</ul>);
      continue;
    }
    if (line.trim().startsWith("|")) {
      const rows: string[] = [];
      while (i < lines.length && lines[i].trim().startsWith("|")) { rows.push(lines[i]); i++; }
      const [head, , ...body] = rows;
      blocks.push(
        <div key={k} style={{ overflowX: "auto", margin: "12px 0" }}>
          <table style={{ width: "100%", borderCollapse: "collapse", fontSize: 15 }}>
            <thead><tr>{cells(head).map((c, j) => <th key={j} style={{ textAlign: "left", padding: "8px 10px", borderBottom: "1px solid var(--line)" }}>{inline(c, `${k}-h${j}`)}</th>)}</tr></thead>
            <tbody>{body.map((r, ri) => <tr key={ri}>{cells(r).map((c, j) => <td key={j} style={{ padding: "8px 10px", borderBottom: "1px solid var(--line)", verticalAlign: "top" }}>{inline(c, `${k}-${ri}-${j}`)}</td>)}</tr>)}</tbody>
          </table>
        </div>,
      );
      continue;
    }
    const para: string[] = [];
    while (i < lines.length && lines[i].trim() && !/^(#|\s*[-*] |\s*\|)/.test(lines[i])) { para.push(lines[i].trim()); i++; }
    blocks.push(<p key={k}>{inline(para.join(" "), k)}</p>);
  }
  return blocks;
}

const OTHERS: [string, string][] = [["/privacy", "Privacy"], ["/terms", "Terms"], ["/cookies", "Cookies"], ["/community-guidelines", "Community Guidelines"], ["/content-policy", "Content Policy"]];

export async function LegalDocument({ kind, fallbackTitle }: { kind: "privacy" | "terms"; fallbackTitle: string }) {
  const doc = await fetchLegal(kind);
  const title = doc?.title || fallbackTitle;
  return (
    <section className="section container legal-page" style={{ paddingTop: "calc(var(--header-h) + 56px)" }}>
      <SectionHead as="h1" eyebrow="Legal" title={title} lede={doc?.updated ? `Last updated ${doc.updated}.` : "Written to be read. If anything here is unclear, ask us and a person will answer."} />
      <div className="legal-grid">
        <aside className="legal-nav" aria-label="Policies">
          <span className="legal-nav-title">Policies</span>
          {OTHERS.map(([h, l]) => <Link key={h} href={h} aria-current={h === `/${kind}` ? "page" : undefined}>{l}</Link>)}
        </aside>
        <div className="legal-body">
          <div className="prose" style={{ maxWidth: 760 }}>
            {doc ? render(doc.markdown) : <p role="alert">This page could not be loaded just now. Please try again in a minute, or contact us for a copy.</p>}
          </div>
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
