import React from "react";
import type { Metadata } from "next";
import "./globals.css";
import "./refine.css";
import { UiProvider } from "@/lib/ui";
import { AuthProvider } from "@/lib/auth-context";
import { PlayerProvider } from "@/lib/player";
import { ScheduleProvider } from "@/lib/schedule-context";
import { AccountSync } from "@/lib/account-sync";
import { ScheduleReminders } from "@/components/schedules";
import { CardShapeDefs } from "@/components/ui";
import { CatalogueProvider } from "@/lib/catalogue-context";
import { loadSiteCatalogue } from "@/lib/catalogue-server";

export const metadata: Metadata = {
  metadataBase: new URL("https://iconfess.app"),
  title: { default: "I CONFESS — Speak it. Believe it. Live it.", template: "%s — I CONFESS" },
  description: "Turn the words you believe in into an experience you can return to every day. 39 categories, reviewed confessions, curated voices and guided sessions.",
  openGraph: { siteName: "I CONFESS", type: "website", images: [{ url: "/brand/og-mark.png", width: 1200, height: 630, alt: "I CONFESS" }] },
};
// viewportFit "cover" lets iPhone notch and home-indicator insets reach env(safe-area-inset-*),
// which the dock, app bar and mini player pad against.
export const viewport = { themeColor: "#051650", width: "device-width", initialScale: 1, viewportFit: "cover" as const };

// Every page reads its content from the API at request time (cached for a
// minute in the fetch cache), so a page never ships content baked in at build
// time and an outage shows as one, not as yesterday's library.
export const dynamic = "force-dynamic";

export default async function RootLayout({ children }: { children: React.ReactNode }) {
  // The site catalogue (GET /site/catalogue) is every piece of content the
  // site shows. Null when the API is unreachable: pages then say so.
  const catalogue = await loadSiteCatalogue();
  return (
    <html lang="en" suppressHydrationWarning>
      <head>
        <link rel="preconnect" href="https://fonts.googleapis.com" />
        <link rel="preconnect" href="https://fonts.gstatic.com" crossOrigin="anonymous" />
        <link href="https://fonts.googleapis.com/css2?family=Inter:wght@400;500;600;700&family=Space+Grotesk:wght@400;500;600;700&family=Montserrat:wght@600&display=swap" rel="stylesheet" />
        {/* Apply a saved dark-theme choice before first paint, on every
            surface (the app shell and admin have no site header to do it). */}
        <script dangerouslySetInnerHTML={{ __html: 'try{var t=localStorage.getItem("ic-theme");if(t==="dark"||t==="contrast")document.documentElement.setAttribute("data-theme","dark")}catch(e){}' }} />
        <link rel="manifest" href="/manifest.webmanifest" />
        <meta name="mobile-web-app-capable" content="yes" />
        <meta name="apple-mobile-web-app-status-bar-style" content="black-translucent" />
      </head>
      <body>
        <CardShapeDefs />
        {/* The real API session wraps everything: the public site renders
            signed-out, the app hydrates from it, and the admin console needs
            it. Local UI state (player, toasts, preferences) stays in
            UiProvider. */}
        <CatalogueProvider catalogue={catalogue}>
        <AuthProvider>
          {/* One persistent queue for device speech, published session and
              Bible audio, with shared sound controls and Media Session. */}
          <PlayerProvider>
            <UiProvider><ScheduleProvider><AccountSync />{children}<ScheduleReminders /></ScheduleProvider></UiProvider>
          </PlayerProvider>
        </AuthProvider>
        </CatalogueProvider>
      </body>
    </html>
  );
}
