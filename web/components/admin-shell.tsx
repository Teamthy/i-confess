"use client";

/* The admin console frame: sidebar from the section registry, a top bar with
 * who is signed in, and one /admin/me read shared by every page through
 * AdminContext. Wireframe style (flat white, light tinted blocks, 12px
 * corners), brand navy. */

import React, { createContext, useCallback, useContext, useEffect, useState } from "react";
import Link from "next/link";
import { usePathname } from "next/navigation";
import { Icon, Mark } from "./ui";
import { useAuth } from "@/lib/auth-context";
import { ADMIN_NAV, ROLE_LABELS, canOpen, sectionFor } from "@/lib/admin-nav";

export type AdminMe = {
  user_id: string;
  email: string;
  role: string;
  roles: string[];
  super_admin: boolean;
  permissions: string[];
  /** What custom roles alone grant; opens the sections listed for them. */
  custom_permissions?: string[];
  custom_role?: boolean;
  mfa: { enrolled: boolean; pending: boolean; session_verified: boolean; required: boolean };
  access: "granted" | "no_role" | "mfa_enrol" | "mfa_signin";
  reason: string;
};

type AdminCtx = { me: AdminMe | null; loading: boolean; error: string; status: number; reload: () => void };

const Ctx = createContext<AdminCtx>({ me: null, loading: true, error: "", status: 0, reload: () => {} });

export const useAdminMe = () => useContext(Ctx);

function AdminMeProvider({ children }: { children: React.ReactNode }) {
  const { token, loading: authLoading } = useAuth();
  const [state, setState] = useState<Omit<AdminCtx, "reload">>({ me: null, loading: true, error: "", status: 0 });

  const reload = useCallback(() => {
    if (authLoading) return;
    if (!token) {
      setState({ me: null, loading: false, error: "", status: 401 });
      return;
    }
    setState((s) => ({ ...s, loading: true }));
    fetch("/api/admin/me", { cache: "no-store", headers: { accept: "application/json", authorization: `Bearer ${token}` } })
      .then(async (res) => {
        const data = await res.json().catch(() => ({}));
        if (!res.ok) {
          setState({ me: null, loading: false, status: res.status, error: res.status === 401 ? "That session has ended. Sign in again." : (data as { error?: string }).error || "Could not check your access." });
          return;
        }
        setState({ me: data as AdminMe, loading: false, error: "", status: 200 });
      })
      .catch(() => setState({ me: null, loading: false, status: 0, error: "The API is not reachable from this deployment." }));
  }, [token, authLoading]);

  useEffect(() => reload(), [reload]);
  return <Ctx.Provider value={{ ...state, reload }}>{children}</Ctx.Provider>;
}

function Sidebar({ open, onClose }: { open: boolean; onClose: () => void }) {
  const path = usePathname() || "/admin";
  const { me } = useAdminMe();
  const active = sectionFor(path)?.href;
  // An account whose only admin access is a custom role has no built-in role
  // name; "custom" stands in so the rail filters instead of showing all.
  const role = me?.access === "granted" ? me.role || "custom" : null;
  const customPerms = me?.custom_permissions || [];
  // Groups fold so the rail stays short: the group holding the current page is
  // always open, the rest remember what the admin last chose.
  const [openGroups, setOpenGroups] = useState<Record<string, boolean>>({});
  useEffect(() => {
    try { const saved = JSON.parse(localStorage.getItem("ic-adm-groups") || "null"); if (saved && typeof saved === "object") setOpenGroups(saved); } catch { }
  }, []);
  const toggle = (label: string) => setOpenGroups((g) => {
    const next = { ...g, [label]: !g[label] };
    try { localStorage.setItem("ic-adm-groups", JSON.stringify(next)); } catch { }
    return next;
  });

  return (
    <aside className={"adm-sidebar" + (open ? " open" : "")} aria-label="Admin sections">
      <div className="adm-sidebar-head">
        <Link className="adm-brand" href="/admin" onClick={onClose}>
          <Mark s={26} />
          <span>
            I CONFESS <b>admin</b>
          </span>
        </Link>
        <button className="adm-sidebar-close" type="button" onClick={onClose} aria-label="Close menu">
          <Icon n="chevL" s={18} />
        </button>
      </div>
      <nav className="adm-sidebar-nav">
        {ADMIN_NAV.map((group) => {
          // Before access is known, show everything greyed rather than an
          // empty rail; once known, show only what this role can open.
          const items = role ? group.sections.filter((s) => canOpen(s, role, customPerms)) : group.sections;
          if (!items.length) return null;
          const holdsActive = items.some((s) => s.href === active);
          const open = holdsActive || items.length === 1 || !!openGroups[group.label];
          const bodyId = "adm-group-" + group.label.toLowerCase().replace(/[^a-z0-9]+/g, "-");
          return (
            <div key={group.label} className={"adm-nav-group" + (open ? " open" : "")}>
              <button type="button" className="adm-nav-label adm-nav-toggle" aria-expanded={open} aria-controls={bodyId} onClick={() => toggle(group.label)}>
                <span>{group.label}</span>
                <span className="adm-nav-count">{items.length}</span>
                <Icon n="chevR" s={12} />
              </button>
              <div id={bodyId} className="adm-nav-body" hidden={!open}>
              {items.map((s) => (
                <Link
                  key={s.href}
                  href={s.href}
                  className={"adm-nav-item" + (active === s.href ? " active" : "") + (role ? "" : " muted")}
                  aria-current={active === s.href ? "page" : undefined}
                  title={`${s.label}: ${s.blurb}`}
                  onClick={onClose}
                >
                  <Icon n={s.icon} s={16} />
                  <span>{s.label}</span>
                  {s.slot && <em className="adm-nav-soon">Soon</em>}
                </Link>
              ))}
              </div>
            </div>
          );
        })}
      </nav>
      <div className="adm-sidebar-foot">
        <Link className="adm-exit" href="/app">
          <Icon n="exit" s={15} /> Back to the app
        </Link>
      </div>
    </aside>
  );
}

function TopBar({ onMenu }: { onMenu: () => void }) {
  const path = usePathname() || "/admin";
  const { me } = useAdminMe();
  const section = sectionFor(path);
  return (
    <header className="adm-topbar">
      <button className="adm-menu-btn" type="button" onClick={onMenu} aria-label="Open admin menu">
        <Icon n="menu" s={18} />
      </button>
      <div className="adm-topbar-left">
        <span className="adm-topbar-crumb">Admin</span>
        <span className="adm-topbar-title">{section?.label || "Admin console"}</span>
      </div>
      <div className="adm-topbar-right">
        {me && (me.role || me.custom_role) && (
          <>
            <span className="adm-who-email">{me.email}</span>
            <span className={"adm-role" + (me.super_admin ? " super" : "")}>{me.role ? ROLE_LABELS[me.role] || me.role : ROLE_LABELS.custom}</span>
            <span className={"adm-mfa" + (me.mfa.session_verified ? " ok" : "")} title={me.mfa.session_verified ? "This sign-in passed two-factor" : "This sign-in did not use two-factor"}>
              <Icon n="shield" s={13} /> {me.mfa.session_verified ? "2FA" : "No 2FA"}
            </span>
          </>
        )}
      </div>
    </header>
  );
}

export function AdminShell({ children }: { children: React.ReactNode }) {
  const [open, setOpen] = useState(false);
  const path = usePathname();
  useEffect(() => setOpen(false), [path]);
  return (
    <AdminMeProvider>
      <div className="adm-layout">
        <Sidebar open={open} onClose={() => setOpen(false)} />
        {open && <button className="adm-scrim" type="button" aria-label="Close menu" onClick={() => setOpen(false)} />}
        <div className="adm-content">
          <TopBar onMenu={() => setOpen(true)} />
          <main className="adm-main" id="main">
            {children}
          </main>
        </div>
      </div>
    </AdminMeProvider>
  );
}
