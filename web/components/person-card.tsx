import Link from "next/link";
import type { ReactNode } from "react";
import { Icon } from "./ui";

/** Portraits shipped with the site for cleared voices. A voice the server
 *  adds without one gets the branded monogram portrait instead. */
const VOICE_PHOTOS: Record<string, string> = { grace: "/assets/voice-grace.jpg" };

export function voicePhoto(v: { slug?: string; name?: string; photo_url?: string }): string | undefined {
  if (v.photo_url) return v.photo_url;
  const key = (v.slug || v.name || "").toLowerCase().trim().split(/\s+/)[0];
  return VOICE_PHOTOS[key];
}

function initials(name: string) {
  return name.split(/\s+/).filter(Boolean).slice(0, 2).map((w) => w[0]!.toUpperCase()).join("");
}

export type PersonCardProps = {
  name: string;
  bio?: string;
  photo?: string;
  /** Small line under the bio, with an icon (e.g. language). */
  meta?: string;
  metaIcon?: string;
  /** Top-left label on the photo, e.g. "Licensed voice". */
  badge?: string;
  badgeIcon?: string;
  /** "full": photo fills the card and fades into navy. "inset": photo sits inside a navy card. */
  variant?: "full" | "inset";
  selected?: boolean;
  /** The pill action. Pass `href` for a link or `onClick` for a button. */
  action?: { label: string; icon?: string; href?: string; onClick?: () => void; disabled?: boolean; pressed?: boolean };
  /** Optional round control on the photo (e.g. play a sample). */
  corner?: ReactNode;
  /** Makes the whole card a link (the pill then shows as a label). */
  href?: string;
  children?: ReactNode;
};

export function PersonCard({ name, bio, photo, meta, metaIcon = "mic", badge, badgeIcon = "check", variant = "full", selected, action, corner, href, children }: PersonCardProps) {
  const pill = action && (action.href || href
    ? <span className="pc-pill">{action.label} <Icon n={action.icon || "plus"} s={14} /></span>
    : <button type="button" className="pc-pill" onClick={action.onClick} disabled={action.disabled} aria-pressed={action.pressed}>{action.label} <Icon n={action.icon || "plus"} s={14} /></button>);
  const body = <>
    <div className="pc-media">
      {photo
        ? <img src={photo} alt={`Portrait of ${name}`} loading="lazy" />
        : <span className="pc-mono" aria-hidden="true"><b>{initials(name)}</b><Icon n="mic" s={18} /></span>}
      {badge && <span className="pc-badge"><Icon n={badgeIcon} s={11} /> {badge}</span>}
      {corner && <span className="pc-corner">{corner}</span>}
    </div>
    <div className="pc-body">
      <h3>{name}</h3>
      {bio && <p>{bio}</p>}
      {children}
      {(meta || pill) && <div className="pc-foot">
        {meta ? <span className="pc-meta"><Icon n={metaIcon} s={15} /> {meta}</span> : <span />}
        {pill && (action?.href && !href ? <Link className="pc-pill-link" href={action.href}>{pill}</Link> : pill)}
      </div>}
    </div>
  </>;
  const cls = `pc pc-${variant}${selected ? " selected" : ""}${photo ? "" : " no-photo"}`;
  return href ? <Link className={cls} href={href}>{body}</Link> : <article className={cls}>{body}</article>;
}
