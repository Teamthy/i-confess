"use client";

import Link from "next/link";
import { useEffect, useState } from "react";
import { usePathname } from "next/navigation";
import { Logo, Lockup } from "./ui";

export default function Header() {
  const [open, setOpen] = useState(false);
  const [scrolled, setScrolled] = useState(false);
  const pathname = usePathname();
  // White-on-photo only while a dark hero is actually on the page. The home
  // route can render the "content unavailable" state instead, and white links
  // and a white logo on that white page were invisible.
  const [heroOnPage, setHeroOnPage] = useState(false);
  useEffect(() => {
    // The hero can mount after the catalogue loads, so keep watching the DOM.
    const check = () => setHeroOnPage(!!document.querySelector("[data-dark-hero]"));
    check();
    const mo = new MutationObserver(check);
    mo.observe(document.body, { childList: true, subtree: true });
    return () => mo.disconnect();
  }, [pathname]);
  const darkHero = heroOnPage && !scrolled;
  useEffect(() => {
    const onScroll = () => setScrolled(window.scrollY > 10);
    onScroll();
    window.addEventListener("scroll", onScroll, { passive: true });
    return () => window.removeEventListener("scroll", onScroll);
  }, []);
  useEffect(() => {
    const saved = window.localStorage.getItem("ic-theme");
    // Light is the product default. Dark is applied only when a person has
    // explicitly chosen it; the operating-system preference never overrides
    // the first visit. "contrast" and "dys" are retired theme values.
    const resolved = saved === "dark" || saved === "contrast" ? "dark" : "light";
    document.documentElement.setAttribute("data-theme", resolved);
    if (saved === "contrast" || saved === "dys") window.localStorage.setItem("ic-theme", resolved);
  }, []);
  useEffect(() => { setOpen(false); }, [pathname]);
  // The menu sits outside <header>: the scrolled header uses backdrop-filter,
  // which would make it the containing block of a fixed child and clip it.
  useEffect(() => {
    if (!open) return;
    const prev = document.body.style.overflow;
    document.body.style.overflow = "hidden";
    const onKey = (e: KeyboardEvent) => { if (e.key === "Escape") setOpen(false); };
    window.addEventListener("keydown", onKey);
    return () => { document.body.style.overflow = prev; window.removeEventListener("keydown", onKey); };
  }, [open]);
  const links = [
    { href: "/how-it-works", label: "How it works" },
    { href: "/explore", label: "Explore" },
    { href: "/bible", label: "Bible" },
    { href: "/journal", label: "Journal" },
    { href: "/premium", label: "Premium" },
    { href: "/faq", label: "FAQ" },
  ];
  return (
    <>
    <a className="skip-link" href="#main">Skip to content</a>
    <header className={"site-header" + (scrolled ? " scrolled" : "") + (darkHero ? " on-dark" : "")}>
      <div className="header-in container-wide">
      <Link className={"logo" + (darkHero ? " on-dark" : "")} href="/" aria-label="I CONFESS home">
        <Lockup />
      </Link>
      <nav className={"main-nav" + (open ? " open" : "")} aria-label="Main">
        {links.map((l) => (
          <Link key={l.href} href={l.href} aria-current={pathname === l.href ? "page" : undefined}>
            {l.label}
          </Link>
        ))}
      </nav>
      <div className="header-actions">
        <ThemeToggle />
        <Link className="grid-btn" href="/app" title="Open the app" aria-label="Open the app">
          <svg className="icon" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" aria-hidden="true"><rect x="3" y="3" width="7" height="7" rx="1.5" /><rect x="14" y="3" width="7" height="7" rx="1.5" /><rect x="3" y="14" width="7" height="7" rx="1.5" /><rect x="14" y="14" width="7" height="7" rx="1.5" /></svg>
        </Link>
        <Link className="login" href="/login">Log in</Link>
        <Link className="btn btn-primary" href="/register">Get Started</Link>
        <button className="menu-btn" aria-label="Menu" aria-expanded={open} onClick={() => setOpen(!open)}>
          <span /><span /><span />
        </button>
      </div>
      </div>
    </header>
      <div className={"mobile-menu" + (open ? " open" : "")} role="dialog" aria-modal="true" aria-label="Menu" hidden={!open}>
        <div className="mm-top">
          <Logo onDark />
          <button className="mm-close" aria-label="Close menu" onClick={() => setOpen(false)}>
            <svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" aria-hidden="true"><path d="M6 6l12 12M18 6L6 18" /></svg>
          </button>
        </div>
        <nav aria-label="Mobile">
          {links.map((l) => <Link key={l.href} href={l.href}>{l.label}</Link>)}
          <Link href="/categories">Categories</Link>
          <Link href="/community">Community</Link>
          <Link href="/about">About</Link>
          <Link href="/help">Help</Link>
        </nav>
        <div className="mm-actions">
          <Link className="btn btn-ghost on-dark mm-app" href="/app">Open the app</Link>
          <Link className="btn btn-ghost on-dark" href="/login">Log in</Link>
          <Link className="btn btn-primary" href="/register">Get Started</Link>
        </div>
      </div>
    </>
  );
}

function ThemeToggle() {
  const [mode, setMode] = useState<"light" | "dark">("light");

  useEffect(() => {
    const stored = window.localStorage.getItem("ic-theme");
    const resolved: "light" | "dark" =
      stored === "dark" || stored === "contrast"
        ? "dark"
        : stored === "light" || stored === "dys"
          ? "light"
          : document.documentElement.getAttribute("data-theme") === "dark"
            ? "dark"
            : "light";
    setMode(resolved);
    if (stored && stored !== resolved) {
      // Migrate the retired themes once, so attribute and store agree.
      document.documentElement.setAttribute("data-theme", resolved);
      window.localStorage.setItem("ic-theme", resolved);
    }
  }, []);

  const toggle = () => {
    const next = mode === "light" ? "dark" : "light";
    setMode(next);
    document.documentElement.setAttribute("data-theme", next);
    window.localStorage.setItem("ic-theme", next);
  };

  const dark = mode === "dark";
  return (
    <button className="theme-toggle" onClick={toggle} role="switch" aria-checked={dark}
      aria-label="Dark mode" title={dark ? "Switch to light" : "Switch to dark"}>
      {dark ? (
        <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" aria-hidden="true"><circle cx="12" cy="12" r="4" /><path d="M12 2v2M12 20v2M4.9 4.9l1.4 1.4M17.7 17.7l1.4 1.4M2 12h2M20 12h2M4.9 19.1l1.4-1.4M17.7 6.3l1.4-1.4" /></svg>
      ) : (
        <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true"><path d="M21 12.8A9 9 0 1 1 11.2 3a7 7 0 0 0 9.8 9.8Z" /></svg>
      )}
    </button>
  );
}
