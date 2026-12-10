"use client";

import React, { useEffect, useRef } from "react";
import { createPortal } from "react-dom";
import { Icon } from "./ui";

/** A small accessible dialog: backdrop, Escape and backdrop click close it,
 *  focus moves into it on open and returns to the opener on close. */
export function Modal({ open, onClose, title, icon = "info", tone = "brand", children, actions }: {
  open: boolean; onClose: () => void; title: string; icon?: string; tone?: "brand" | "success" | "danger";
  children?: React.ReactNode; actions?: React.ReactNode;
}) {
  const box = useRef<HTMLDivElement>(null);
  useEffect(() => {
    if (!open) return;
    const opener = document.activeElement as HTMLElement | null;
    box.current?.focus();
    const onKey = (e: KeyboardEvent) => { if (e.key === "Escape") onClose(); };
    document.addEventListener("keydown", onKey);
    const prev = document.body.style.overflow; document.body.style.overflow = "hidden";
    return () => { document.removeEventListener("keydown", onKey); document.body.style.overflow = prev; opener?.focus?.(); };
  }, [open, onClose]);
  if (!open || typeof document === "undefined") return null;
  // Portal to <body>: auth cards use backdrop-filter, which would trap a fixed overlay inside them.
  return createPortal(
    <div className="modal-backdrop" onMouseDown={(e) => { if (e.target === e.currentTarget) onClose(); }}>
      <div className={"modal-box tone-" + tone} role="dialog" aria-modal="true" aria-labelledby="modal-title" tabIndex={-1} ref={box}>
        <button className="modal-x" type="button" onClick={onClose} aria-label="Close"><svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" aria-hidden="true"><path d="M6 6l12 12M18 6L6 18" /></svg></button>
        <span className="modal-ic" aria-hidden="true"><Icon n={icon} s={24} /></span>
        <h2 id="modal-title">{title}</h2>
        {children && <div className="modal-body">{children}</div>}
        {actions && <div className="modal-actions">{actions}</div>}
      </div>
    </div>,
    document.body
  );
}
