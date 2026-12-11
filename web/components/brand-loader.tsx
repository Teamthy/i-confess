import React from "react";
import { Mark } from "./ui";

/** The load screen: the mark breathing inside a soft halo, on the brand night
 *  gradient. Shown while a route's code or data is on its way. */
export function BrandLoader({ label = "Loading" }: { label?: string }) {
  return (
    <div className="brand-loader" role="status" aria-live="polite">
      <div className="bl-halo"><span className="bl-mark"><Mark s={54} /></span></div>
      <b>I CONFESS</b>
      <span className="bl-tag">Speak it. Believe it. Live it.</span>
      <span className="bl-bar" aria-hidden="true"><i /></span>
      <span className="sr-only">{label}…</span>
    </div>
  );
}
