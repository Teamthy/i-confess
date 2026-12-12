import { AdminGate } from "@/components/admin";
import { OpsOverview } from "@/components/admin-ops";

export const metadata = { title: "Service status" };

export default function Page() {
  return (
    <AdminGate>
      <OpsOverview />
    </AdminGate>
  );
}
