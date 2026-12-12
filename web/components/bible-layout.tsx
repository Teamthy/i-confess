"use client";

import React from "react";
import { AppShell } from "@/components/app";
import { MemberGate } from "@/components/member-gate";

/** The Bible reader is a member surface (Dec 2026): signed-in readers get the
 * product shell; anyone else is sent to sign in and brought back here. */
export default function BibleRouteLayout({ children }: { children: React.ReactNode }) {
  return (
    <MemberGate>
      <AppShell>{children}</AppShell>
    </MemberGate>
  );
}
