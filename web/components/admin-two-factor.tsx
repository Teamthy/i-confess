"use client";

/* The admin console's own two-factor page.
 *
 * Where an admin lands when the console needs a second factor: straight after
 * a first sign-in, or after a super admin reset theirs. It walks the same
 * steps as the member security page (TwoFactorManager), in the console's
 * frame, and ends in the console: confirming with the password upgrades the
 * sign-in on the spot, so there is no sign-out and sign-in in between. */

import Link from "next/link";
import { useAuth } from "@/lib/auth-context";
import { TwoFactorManager } from "./security-settings";

export function AdminTwoFactor() {
  const { token, user, loading } = useAuth();
  if (loading) {
    return <div className="adm-note" role="status">Checking your sign-in…</div>;
  }
  if (!token) {
    return (
      <section className="adm-card">
        <h1 className="adm-title">Two-factor for the admin console</h1>
        <p className="adm-lede">Sign in with your admin account first.</p>
        <Link className="btn btn-primary" href="/login?next=/admin/two-factor">Sign in</Link>
      </section>
    );
  }
  return (
    <>
      <h1 className="adm-title">Two-factor for the admin console</h1>
      <p className="adm-lede">
        Every admin role needs a second factor: a six-digit code from an authenticator app on your phone, on top of your
        password. {user?.email ? <>You are signed in as <b>{user.email}</b>.</> : null}
      </p>
      <section className="adm-card sec-settings">
        <TwoFactorManager next="/admin" />
      </section>
      <p className="small" style={{ marginTop: 16 }}>
        Lost your phone and your recovery codes? Ask a super admin to reset your two-factor from Users &amp; Access.
      </p>
    </>
  );
}
