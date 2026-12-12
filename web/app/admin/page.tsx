import { AdminGate } from "@/components/admin";
import { SuperAdminOverview } from "@/components/super-admin";
import { AdminHome } from "@/components/admin-ops";

export const metadata = { title: "Overview" };

export default function Page() {
  return (
    <AdminGate>
      <AdminHome superView={<SuperAdminOverview />} />
    </AdminGate>
  );
}
