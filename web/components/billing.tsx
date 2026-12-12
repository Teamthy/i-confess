"use client";

/* Listener billing on the web.
 *
 * The plan catalogue and the list of plans the web can sell come from the API
 * (GET /subscriptions/plans: plans + web_checkout). When Paystack is set up for
 * a plan in naira, the listener pays here with card, bank transfer or USSD;
 * otherwise the card sends them to the app, where the App Store or Google
 * Play takes payment. Nothing here grants premium: the API confirms the
 * payment with Paystack before it changes the account. */

import React, { useEffect, useRef, useState } from "react";
import Link from "next/link";
import { useSearchParams } from "next/navigation";
import { Icon } from "./ui";
import { useAuth } from "@/lib/auth-context";
import { appApi, useApiData } from "@/lib/app-api";
import { mutate } from "@/lib/store";

type ApiAmount = { currency: string; minor: number; display: string };
type ApiPlan = { id: string; name: string; description?: string; interval: string; trial_days: number; prices: Record<string, ApiAmount> };
type Offer = { provider: string; plan_id: string; currency: string };
type PlansResponse = { plans: ApiPlan[]; currencies: string[]; web_checkout?: Offer[] };

const FEATURES = ["Additional licensed voices when available", "Offline downloads (mobile)", "Longer sessions", "7-day trial"];

/** Plan cards with a Paystack button where the web can sell the plan. */
export function PlanPicker({ paid }: { paid: boolean }) {
  const auth = useAuth();
  const [data, setData] = useState<PlansResponse | null>(null);
  const [loadFailed, setLoadFailed] = useState("");
  const [busy, setBusy] = useState("");
  const [error, setError] = useState("");

  useEffect(() => {
    const ctrl = new AbortController();
    void appApi<PlansResponse>("/subscriptions/plans", { signal: ctrl.signal }).then((r) => {
      if (ctrl.signal.aborted) return;
      // No local price list to fall back to: prices are admin-editable on
      // the server, and a stale copy would quote the wrong amount.
      if (r.ok) setData(r.data); else setLoadFailed(r.message || "Plans could not be loaded.");
    });
    return () => ctrl.abort();
  }, []);

  const plans = data?.plans || [];
  const offers = data?.web_checkout || [];
  const sellable = (planID: string) => offers.find((o) => o.plan_id === planID && o.currency === "NGN" && o.provider === "paystack");

  const pay = async (planID: string) => {
    setError("");
    setBusy(planID);
    const r = await appApi<{ authorization_url: string; reference: string }>("/subscriptions/checkout", {
      token: auth.token,
      method: "POST",
      body: { plan_id: planID, currency: "NGN", provider: "paystack" },
    });
    if (!r.ok) {
      setBusy("");
      setError(r.code === "ALREADY_SUBSCRIBED" ? "You already have an active subscription." : r.message);
      return;
    }
    window.location.assign(r.data.authorization_url);
  };

  return (
    <>
      {error && <div className="feature-notice" role="alert" style={{ maxWidth: 640 }}><p>{error}</p></div>}
      {loadFailed && <div className="feature-notice" role="alert" style={{ maxWidth: 640 }}><p>Plans and prices are served live and could not be loaded right now. Please try again in a moment.</p></div>}
      {!data && !loadFailed && <p className="small">Loading plans…</p>}
      <div className="plan-grid">
        {plans.map((p) => {
          const ngn = p.prices.NGN?.display;
          const usd = p.prices.USD?.display;
          const offer = sellable(p.id);
          const gold = p.interval === "year";
          return (
            <div className={"plan-card" + (gold ? " gold" : "")} key={p.id}>
              <h3 className="h3">{p.name}</h3>
              <div>
                <span className="price">{offer ? ngn : usd || ngn}</span>{" "}
                <span className="per">/ {p.interval}{offer ? (usd ? ` · ${usd}` : "") : ngn ? ` · ${ngn}` : ""}</span>
              </div>
              <ul>{FEATURES.map((f) => <li key={f}><Icon n="check" s={14} /> {f}</li>)}</ul>
              {paid ? (
                <span className="small">Included in your Premium.</span>
              ) : offer && auth.token ? (
                <>
                  <button className={"btn " + (gold ? "btn-light" : "btn-primary")} disabled={!!busy} onClick={() => pay(p.id)}>
                    {busy === p.id ? "Opening Paystack…" : `Pay ${ngn} with Paystack`}
                  </button>
                  <span className="small" style={{ opacity: 0.8 }}>Card, bank transfer or USSD. Or <Link href="/download" style={{ textDecoration: "underline" }}>subscribe in the app</Link>.</span>
                </>
              ) : (
                /* No web checkout for this plan: the stores take payment. */
                <Link className={"btn " + (gold ? "btn-light" : "btn-primary")} href="/download">Subscribe in the app</Link>
              )}
            </div>
          );
        })}
      </div>
    </>
  );
}

type SubscriptionView = { plan: string; status: string; active: boolean; provider?: string; plan_id?: string; ends_at?: string; auto_renew?: boolean | null };

const PROVIDER_NAME: Record<string, string> = { apple: "the App Store", google: "Google Play", paystack: "Paystack", admin: "the I CONFESS team" };

/** What the listener has, when it renews or ends, and where to change it. */
export function ManageBilling() {
  const auth = useAuth();
  const sub = useApiData<SubscriptionView>(auth.token, "/subscription");
  const [opening, setOpening] = useState(false);
  const [error, setError] = useState("");
  const s = sub.data;
  if (!s || s.plan !== "premium") return null;
  const ends = s.ends_at ? new Date(s.ends_at).toLocaleDateString(undefined, { day: "numeric", month: "long", year: "numeric" }) : "";
  const where = PROVIDER_NAME[s.provider || ""] || "your store";
  const canManage = s.provider === "paystack" || s.provider === "apple" || s.provider === "google";

  const open = async () => {
    setError("");
    setOpening(true);
    const r = await appApi<{ url: string }>("/subscription/manage", { token: auth.token });
    setOpening(false);
    if (!r.ok || !r.data.url) {
      setError(r.ok ? "There is nothing to manage on this account." : r.message);
      return;
    }
    window.open(r.data.url, "_blank", "noopener,noreferrer");
  };

  return (
    <div className="feature-notice" style={{ maxWidth: 640 }}>
      <b>Premium is active{s.plan_id ? ` · ${s.plan_id}` : ""}.</b>
      <p>
        {s.provider === "admin"
          ? ends ? `Granted by the I CONFESS team until ${ends}.` : "Granted by the I CONFESS team."
          : s.auto_renew === false
            ? `Billed through ${where}. It will not renew${ends ? ` and ends on ${ends}` : ""}.`
            : `Billed through ${where}${ends ? `. Renews around ${ends}` : ""}.`}
      </p>
      {canManage && (
        <button className="btn btn-ghost btn-sm" onClick={open} disabled={opening} style={{ marginTop: 8 }}>
          {opening ? "Opening…" : s.provider === "paystack" ? "Update card or cancel" : `Manage in ${where}`}
        </button>
      )}
      {error && <p className="small" role="alert">{error}</p>}
    </div>
  );
}

type ConfirmResponse = { verified: boolean; status: string; code?: string; plan_id?: string; expires_at?: string };

/** Where Paystack sends the listener back. Confirms the payment with the API,
 *  retrying for a short while because a bank transfer can settle after the
 *  redirect. The webhook completes it independently if this page is closed. */
export function CheckoutReturn() {
  const auth = useAuth();
  const params = useSearchParams();
  const reference = params.get("reference") || params.get("trxref") || "";
  const [state, setState] = useState<"checking" | "done" | "pending" | "failed" | "error">("checking");
  const [message, setMessage] = useState("");
  const tries = useRef(0);

  useEffect(() => {
    if (!auth.token || !reference) return;
    let cancelled = false;
    let timer: ReturnType<typeof setTimeout> | undefined;
    const check = async () => {
      tries.current += 1;
      const r = await appApi<ConfirmResponse>(`/subscriptions/checkout/${encodeURIComponent(reference)}/confirm`, { token: auth.token, method: "POST" });
      if (cancelled) return;
      if (!r.ok) {
        setState("error");
        setMessage(r.message);
        return;
      }
      if (r.data.verified) {
        mutate((s) => { if (s.user) s.user.plan = "premium"; });
        setState("done");
        return;
      }
      if (r.data.status === "failed") {
        setState("failed");
        return;
      }
      setState("pending");
      if (tries.current < 8) timer = setTimeout(check, 4000);
    };
    void check();
    return () => { cancelled = true; if (timer) clearTimeout(timer); };
  }, [auth.token, reference]);

  if (!reference) {
    return <div className="form-card" style={{ maxWidth: 560 }}><p>This page is where Paystack returns you after paying. There is no payment to check.</p><Link className="btn btn-primary btn-sm" href="/app/subscription">See plans</Link></div>;
  }
  return (
    <div className="form-card" style={{ maxWidth: 560 }} aria-live="polite">
      {state === "checking" && <p>Confirming your payment with Paystack…</p>}
      {state === "pending" && (
        <>
          <p><b>Waiting for Paystack to confirm.</b></p>
          <p className="small">Bank transfers and USSD can take a minute. You can leave this page: Premium switches on by itself once the payment settles.</p>
        </>
      )}
      {state === "done" && (
        <>
          <p><b>Premium is on. Thank you.</b></p>
          <p className="small">Your plan is active on the web and in the app when you sign in with this account.</p>
          <Link className="btn btn-primary btn-sm" href="/app">Start a session</Link>
        </>
      )}
      {state === "failed" && (
        <>
          <p><b>The payment did not go through.</b></p>
          <p className="small">You were not charged for Premium. You can try again with another card or bank.</p>
          <Link className="btn btn-primary btn-sm" href="/app/subscription">Try again</Link>
        </>
      )}
      {state === "error" && (
        <>
          <p><b>We couldn&apos;t confirm this payment.</b></p>
          <p className="small">{message} If you were charged, Premium will switch on automatically; contact support with reference <code>{reference}</code> if it doesn&apos;t.</p>
        </>
      )}
    </div>
  );
}
