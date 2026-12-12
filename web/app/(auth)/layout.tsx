import React from "react";
import Link from "next/link";
import { Icon, Mark } from "@/components/ui";
import "./auth.css";

/* Auth screens are app screens, not site pages. On wide windows a photo panel
   with one line of Scripture sits beside the form; on phones the form stands
   alone under a slim brand bar, so the fields are on screen at once. Styles
   live in ./auth.css (namespaced .ax) so the older global layers can't leak in. */
export default function AuthLayout({ children }: { children: React.ReactNode }) {
  const year = new Date().getFullYear();
  return (
    <div className="ax">
      <aside className="ax-side" aria-hidden="true">
        <img className="ax-photo" src="/assets/immersive.jpg" alt="" />
        <Link className="ax-logo on-dark" href="/" tabIndex={-1}><Mark s={30} /><b>I CONFESS</b></Link>
        <div className="ax-side-copy">
          <figure className="ax-quote">
            <blockquote>“Let the redeemed of the Lord say so.”</blockquote>
            <figcaption>Psalm 107:2</figcaption>
          </figure>
          <ul className="ax-facts">
            <li><b>39</b><span>areas of life</span></li>
            <li><b>20</b><span>Bible translations</span></li>
            <li><b>5 to 15</b><span>minutes a day</span></li>
          </ul>
        </div>
      </aside>
      <div className="ax-main">
        <header className="ax-top">
          <Link className="ax-logo" href="/" aria-label="I CONFESS home"><Mark s={26} /><b>I CONFESS</b></Link>
          <Link className="ax-back" href="/"><Icon n="chevL" s={16} /> Back to site</Link>
        </header>
        <main id="main" className="ax-body">{children}</main>
        <footer className="ax-foot">
          <span>© {year} I CONFESS</span>
          <nav aria-label="Legal">
            <Link href="/privacy">Privacy</Link>
            <Link href="/terms">Terms</Link>
            <Link href="/help">Help</Link>
          </nav>
        </footer>
      </div>
    </div>
  );
}
