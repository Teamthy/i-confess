"use client";

import React, { useEffect } from "react";
import { usePathname, useRouter } from "next/navigation";
import { useAuth } from "@/lib/auth-context";
import { loginFor } from "@/lib/member-gate";

const STATIC_DEMO = process.env.NEXT_PUBLIC_STATIC_DEMO === "1";

/**
 * Client side of the member gate. The middleware already redirects visitors
 * with no session flag; this catches the rest (a flag left behind by a
 * session that has since expired or been revoked) and renders nothing of the
 * member page while it sends them to sign in.
 */
export function MemberGate({ children }: { children: React.ReactNode }) {
  const { token, loading } = useAuth();
  const router = useRouter();
  const path = usePathname() || "/app";
  const open = STATIC_DEMO || !!token;

  useEffect(() => {
    if (loading || open) return;
    router.replace(loginFor(path + (typeof window === "undefined" ? "" : window.location.search)));
  }, [loading, open, path, router]);

  if (!open) return <div className="member-gate" role="status" aria-live="polite" style={{ minHeight: "60vh" }} />;
  return <>{children}</>;
}
