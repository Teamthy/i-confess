import type { Metadata } from "next";
import Link from "next/link";
import { Icon } from "@/components/ui";

/* /pricing — the live plan table.
 *
 * Carried over from the app being retired into this one, because the prices
 * are admin-editable in the backend and must never be hardcoded in a client.
 * This is a server component: it reads GET /subscriptions/plans over the
 * loopback, so the API origin never reaches the browser. When the API cannot
 * be reached the page says so and points at the plan description rather than
 * inventing a price. */

// Rendered per request, never at build time: the build must not depend on the
// API being up (a hanging IC_API_URL used to stall `next build` for 3x60 s and
// fail every Vercel production deploy). The fetch below is still cached for
// 10 minutes.
export const dynamic = "force-dynamic";

export const metadata: Metadata = {
  title: "Pricing",
  description:
    "I CONFESS plans and regional pricing, served live from the same source the apps use. Free to start; Premium for the full practice.",
  alternates: { canonical: "/pricing" },
};

type PlanWire = {
  id: string;
  name: string;
  interval: string;
  trial_days: number;
  prices: Record<string, { display: string; currency: string; minor: number }>;
};

async function getPlans(): Promise<{ currencies: string[]; plans: PlanWire[] } | null> {
  try {
    const res = await fetch(`${process.env.IC_API_URL || "http://127.0.0.1:8080"}/subscriptions/plans`, {
      next: { revalidate: 600 },
      signal: AbortSignal.timeout(8000),
    });
    if (!res.ok) return null;
    return (await res.json()) as { currencies: string[]; plans: PlanWire[] };
  } catch {
    return null;
  }
}

export default async function PricingPage() {
  const data = await getPlans();
  const plans = data?.plans || [];
  const currencies = data?.currencies || [];

  const free = ["All 39 categories and the full reviewed library", "Sessions of 5, 10 or 15 minutes", "The Grace narration voice", "Journal, favourites, history and streaks", "The Bible reader beside every confession"];
  const premium = ["Everything in Free", "Offline downloads on mobile", "Longer guided sessions", "Additional licensed voices as they are approved", "7-day trial, cancel any time"];
  return (
    <section className="section container pricing-page" style={{ paddingTop: "calc(var(--header-h) + 56px)" }}>
      <div className="section-head rv in">
        <div>
          <span className="eyebrow">Pricing</span>
          <h1 className="h1" style={{ marginTop: 14 }}>Free to start. <span className="accent">Premium when it becomes daily.</span></h1>
          <p className="lede" style={{ marginTop: 14, maxWidth: "56ch" }}>
            Prices come from the platform&apos;s own plan table, the same source the apps read, in every currency it is published in.
          </p>
        </div>
      </div>

      <div className="price-grid">
        <article className="price-card">
          <span className="price-tag">Free</span>
          <h3>The complete practice</h3>
          <div className="price-figure"><b>Free</b><span>forever</span></div>
          <ul>{free.map((f) => <li key={f}><Icon n="check" s={14} /> {f}</li>)}</ul>
          <Link className="btn btn-ghost" href="/register">Create a free account</Link>
        </article>
        {plans.length > 0 ? plans.map((plan) => {
          const price = plan.prices?.USD || Object.values(plan.prices || {})[0];
          return (
            <article className="price-card featured" key={plan.id}>
              <span className="price-tag">{plan.interval === "year" ? "Best value" : "Premium"}</span>
              <h3>{plan.name}</h3>
              <div className="price-figure">{price ? <><b>{price.display}</b><span>/ {plan.interval}</span></> : <b>Price not published</b>}</div>
              <ul>{premium.map((f) => <li key={f}><Icon n="check" s={14} /> {f}</li>)}</ul>
              <Link className="btn btn-light" href="/register">{plan.trial_days > 0 ? `Start ${plan.trial_days}-day trial` : "Get started"} <Icon n="arrow" s={12} /></Link>
            </article>
          );
        }) : (
          <article className="price-card featured">
            <span className="price-tag">Premium</span>
            <h3>For the daily practice</h3>
            {/* No price is invented here: the plan table is served by the API. */}
            <div className="price-figure"><b>See in app</b><span>live regional pricing</span></div>
            <ul>{premium.map((f) => <li key={f}><Icon n="check" s={14} /> {f}</li>)}</ul>
            <Link className="btn btn-light" href="/premium">What Premium includes <Icon n="arrow" s={12} /></Link>
          </article>
        )}
      </div>

      {!data && (
        <p className="small pricing-note">
          The live plan table isn&apos;t reachable from this deployment, so no price is shown. Nothing is substituted for it.
        </p>
      )}
      {currencies.length > 0 && (
        <p className="small pricing-note">Published in {currencies.join(", ")}. Your region&apos;s currency is chosen at checkout.</p>
      )}
    </section>
  );
}
