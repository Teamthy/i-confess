import type { Metadata } from "next";
import { AdminTwoFactor } from "@/components/admin-two-factor";

export const metadata: Metadata = { title: "Two-factor" };

/* Not behind AdminGate on purpose: this is where an admin without two-factor
 * (or whose two-factor was reset) is sent, so it must open for them. Every
 * call on it is a member-level /auth/mfa route on their own account. */
export default function Page() {
  return <AdminTwoFactor />;
}
