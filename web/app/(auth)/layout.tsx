import React from "react";
import Link from "next/link";
import { Mark } from "@/components/ui";

/* Auth screens are app screens, not site pages: a brand panel beside the form
   on wide windows, a compact brand band above it on phones. */
export default function AuthLayout({ children }: { children: React.ReactNode }) {
  return (
    <div className="auth-split">
      <aside className="auth-brand">
        <Link className="ab-logo" href="/" aria-label="I CONFESS home"><Mark s={34} /><b>I CONFESS</b></Link>
        <img className="ab-photo" src="/assets/immersive.jpg" alt="" aria-hidden="true" />
        <div className="ab-copy">
          <h2>A few honest minutes, every day.</h2>
          <p>Confessions grounded in Scripture, spoken aloud in a voice you choose. Listen over coffee, on the drive, or before sleep.</p>
        </div>
        <Link className="ab-back" href="/">← Back to the site</Link>
      </aside>
      <main id="main" className="auth-wrap">{children}</main>
    </div>
  );
}
