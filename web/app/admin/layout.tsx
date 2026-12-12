import React from "react";
import type { Metadata } from "next";
import { AdminShell } from "@/components/admin-shell";
import "./admin-forms.css";

export const metadata: Metadata = {
  title: { default: "Admin console", template: "%s — I CONFESS admin" },
  robots: { index: false, follow: false },
};

export default function AdminLayout({ children }: { children: React.ReactNode }) {
  return <AdminShell>{children}</AdminShell>;
}
