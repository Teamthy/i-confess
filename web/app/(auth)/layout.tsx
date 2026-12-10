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
        <div className="ab-copy">
          <span className="ab-eyebrow">Speak it. Believe it. Live it.</span>
          <h2>A few honest minutes, every day.</h2>
          <ul>
            <li><span>01</span>Reviewed confessions across 39 areas of life</li>
            <li><span>02</span>The Scripture each one stands on, one tap away</li>
            <li><span>03</span>Sessions sized to the time you actually have</li>
          </ul>
        </div>
        <div className="ab-art" aria-hidden="true">
          <img src="/assets/cat-peace.jpg" alt="" /><img src="/assets/cat-faith.jpg" alt="" /><img src="/assets/cat-hope.jpg" alt="" />
        </div>
        <Link className="ab-back" href="/">← Back to the site</Link>
      </aside>
      <main id="main" className="auth-wrap">{children}</main>
    </div>
  );
}
