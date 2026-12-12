import { AdminGate } from "@/components/admin";
import { RateLimitsConsole } from "@/components/admin-ops";

export const metadata = { title: "Rate limits" };

export default function Page() {
  return (
    <AdminGate>
      <RateLimitsConsole />
    </AdminGate>
  );
}
