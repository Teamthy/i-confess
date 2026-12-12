/* The admin console's section registry.
 *
 * One list drives the sidebar, the overview's "your sections" tiles and the
 * placeholder pages for engines that are still being built. Adding a section
 * is one entry here plus a page under app/admin/<path>/page.tsx.
 *
 * `roles` mirrors the server's route levels so people only see what they can
 * open. It is a courtesy, not a boundary: the API re-checks every request,
 * and super_admin is admitted everywhere (as on the server).
 *
 * Extension slots: an entry with `slot` set renders <AdminSlot id=…/> until
 * its engine lands. The engine's work replaces that page's body and deletes
 * the `slot` field; the nav entry, path and roles stay put, so links and
 * bookmarks do not move. */

export type AdminRole =
  | "super_admin"
  | "content_admin"
  | "bible_admin"
  | "theological_reviewer"
  | "audio_producer"
  | "voice_manager"
  | "ml_engineer"
  | "support_admin"
  | "moderator"
  | "analytics_admin"
  | "auditor";

export type AdminSection = {
  href: string;
  label: string;
  icon: string;
  /** One line under the label on the overview tile. */
  blurb: string;
  /** Roles (besides super_admin) that can open it. Empty = super admin only. */
  roles: AdminRole[];
  /** Custom-role permissions (any one) that open it: the read permission of
   *  the section's main API level (server: levelPermissions in route_auth.go).
   *  "any" = any custom role at all. Absent = built-in roles only. */
  perms?: string[] | "any";
  /** Set while the engine behind this section is still being built. */
  slot?: { engine: string; plan: string[] };
};

export type AdminGroup = { label: string; sections: AdminSection[] };

const VOICE_TEAM: AdminRole[] = ["audio_producer", "voice_manager", "ml_engineer", "auditor"];
const CONTENT_TEAM: AdminRole[] = ["content_admin", "bible_admin", "theological_reviewer"];
// Read-only oversight of operations and the audit trail (server: lvlOpsRead,
// GET /admin/audit). Changing anything there stays super admin.
const OVERSIGHT: AdminRole[] = ["auditor", "analytics_admin"];

export const ADMIN_NAV: AdminGroup[] = [
  {
    label: "Overview",
    sections: [
      { href: "/admin", label: "Overview", icon: "grid", blurb: "Totals and what needs attention", roles: [...CONTENT_TEAM, ...VOICE_TEAM, "support_admin", "moderator", "analytics_admin"], perms: "any" },
      { href: "/admin/two-factor", label: "Your two-factor", icon: "lock", blurb: "Authenticator, recovery codes, trusted devices", roles: [...CONTENT_TEAM, ...VOICE_TEAM, "support_admin", "moderator", "analytics_admin"], perms: "any" },
    ],
  },
  {
    label: "Content",
    sections: [
      { href: "/admin/content", label: "Confessions", icon: "book", blurb: "Categories, drafts, publishing", roles: CONTENT_TEAM, perms: ["content:read"] },
      { href: "/admin/moderation", label: "Moderation", icon: "eye", blurb: "Reports, appeals, community posts", roles: ["support_admin", "moderator", "content_admin"], perms: ["moderation:read"] },
      { href: "/admin/bible", label: "Bible", icon: "book", blurb: "Translations, rights, plans, verse of the day", roles: ["content_admin", "bible_admin"], perms: ["bible:write"] },
    ],
  },
  {
    label: "Voice",
    sections: [
      { href: "/admin/voices", label: "Minister voices", icon: "mic", blurb: "Rights, recordings, datasets, models", roles: VOICE_TEAM, perms: ["voice:read"] },
      {
        href: "/admin/feeder",
        label: "Feeder engine",
        icon: "wave",
        blurb: "Voice digestion and script generation pipeline",
        roles: VOICE_TEAM,
        perms: ["voice:read"],
      },
      { href: "/admin/audio", label: "Audio renders", icon: "headphones", blurb: "Generation jobs and render QA", roles: ["audio_producer", "voice_manager"], perms: ["audio:write"] },
    ],
  },
  {
    label: "People",
    sections: [
      { href: "/admin/users", label: "Users", icon: "user", blurb: "Search, roles, sessions, suspend", roles: ["support_admin"], perms: ["user:read"] },
      { href: "/admin/rbac", label: "Roles", icon: "lock", blurb: "Role definitions and permissions", roles: [] },
      { href: "/admin/support", label: "Support", icon: "msg", blurb: "Impersonate for support (audited)", roles: [] },
      { href: "/admin/erase", label: "Erase account", icon: "shield", blurb: "Immediate erasure", roles: [] },
      { href: "/admin/consistency", label: "Consistency", icon: "flame", blurb: "Streaks, rank ladder, rewards, leaderboards", roles: ["support_admin", "analytics_admin", "content_admin"], perms: ["user:read", "content:write"] },
    ],
  },
  {
    label: "Business",
    sections: [
      {
        href: "/admin/subscriptions",
        label: "Subscriptions",
        icon: "card",
        blurb: "Subscribers, renewals, store events",
        roles: ["analytics_admin", "support_admin"],
        perms: ["billing:read", "user:read"],
      },
      { href: "/admin/pricing", label: "Plans & pricing", icon: "star", blurb: "Plan prices and features", roles: [] },
    ],
  },
  {
    label: "DevOps",
    sections: [
      { href: "/admin/ops", label: "Service status", icon: "chart", blurb: "Build, dependencies, errors, latency", roles: OVERSIGHT, perms: ["system:metrics"] },
      { href: "/admin/queue", label: "Job queue", icon: "layers", blurb: "Queued, failed and parked jobs", roles: ["analytics_admin"], perms: ["system:health"] },
      { href: "/admin/ops/flags", label: "Feature flags", icon: "sliders", blurb: "What each instance is serving", roles: OVERSIGHT, perms: ["system:metrics"] },
      { href: "/admin/ops/limits", label: "Rate limits", icon: "clock", blurb: "Limits and their backend", roles: OVERSIGHT, perms: ["system:metrics"] },
      { href: "/admin/security", label: "Security", icon: "shield", blurb: "Sign-in failures, events", roles: ["analytics_admin"], perms: ["system:health"] },
      { href: "/admin/audit", label: "Audit log", icon: "bell", blurb: "Every privileged action", roles: OVERSIGHT, perms: ["system:metrics"] },
    ],
  },
];

export const ALL_SECTIONS: AdminSection[] = ADMIN_NAV.flatMap((g) => g.sections);

/** Can this role open the section? super_admin opens everything. A custom
 *  role opens a section when its permissions (customPerms, from /admin/me
 *  custom_permissions) include one the section lists. */
export function canOpen(section: AdminSection, role: string | undefined | null, customPerms: string[] = []): boolean {
  if (role === "super_admin") return true;
  if (role && (section.roles as string[]).includes(role)) return true;
  if (customPerms.length === 0 || !section.perms) return false;
  if (section.perms === "any") return true;
  return section.perms.some((p) => customPerms.includes(p));
}

export function sectionFor(path: string): AdminSection | undefined {
  // Longest match wins, so /admin/ops/flags beats /admin/ops beats /admin.
  return [...ALL_SECTIONS]
    .sort((a, b) => b.href.length - a.href.length)
    .find((s) => path === s.href || (s.href !== "/admin" && path.startsWith(s.href + "/")));
}

export const ROLE_LABELS: Record<string, string> = {
  super_admin: "Super admin",
  content_admin: "Content admin",
  bible_admin: "Bible admin",
  theological_reviewer: "Theological reviewer",
  audio_producer: "Audio producer",
  voice_manager: "Voice manager",
  ml_engineer: "ML engineer",
  support_admin: "Support admin",
  moderator: "Moderator",
  analytics_admin: "Analytics admin",
  auditor: "Auditor",
  custom: "Custom role",
};
