import React from "react";
import Link from "next/link";
import { Logo, Icon } from "./ui";

/* The site footer: a navy brand block with the four link groups people look
   for, an app call to action, and the legal bar. Every link points at a page
   that exists in this app. */
const GROUPS: [string, [string, string][]][] = [
  ["Practice", [["/how-it-works", "How it works"], ["/explore", "Explore"], ["/categories", "Categories"], ["/confessions", "Confessions"], ["/sessions", "Sessions"]]],
  ["Scripture", [["/bible", "Bible reader"], ["/bible/topics", "Topics"], ["/bible/plans", "Reading plans"], ["/bible/verse-of-the-day", "Verse of the day"]]],
  ["Company", [["/about", "About"], ["/mission", "Mission"], ["/journal", "Journal"], ["/voices", "Voices"], ["/review-log", "Review log"]]],
  ["Support", [["/help", "Help Center"], ["/faq", "FAQ"], ["/contact", "Contact"], ["/premium", "Premium"], ["/community-guidelines", "Guidelines"]]],
];

export default function Footer() {
  return (
    <footer className="site-footer">
      <div className="container-wide">
        <div className="ft-top">
          <div className="ft-brand">
            <Logo onDark tagline />
            <p>A few honest minutes a day: reviewed confessions, the Scripture they stand on, and a voice you trust.</p>
            <div className="ft-cta">
              <Link className="btn btn-light" href="/register">Start free</Link>
              <Link className="btn btn-ghost on-dark" href="/download"><Icon n="dl" s={14} /> Get the app</Link>
            </div>
          </div>
          <nav className="ft-cols" aria-label="Footer">
            {GROUPS.map(([title, links]) => (
              <div key={title}>
                <h4>{title}</h4>
                <ul>{links.map(([h, l]) => <li key={h}><Link href={h}>{l}</Link></li>)}</ul>
              </div>
            ))}
          </nav>
        </div>
        <div className="ft-bottom">
          <span>© 2026 I CONFESS. Speak it. Believe it. Live it.</span>
          <span className="ft-legal">
            <Link href="/privacy">Privacy</Link><Link href="/terms">Terms</Link><Link href="/cookies">Cookies</Link><Link href="/content-policy">Content policy</Link>
          </span>
        </div>
      </div>
    </footer>
  );
}
