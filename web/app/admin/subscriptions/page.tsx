import { AdminGate } from "@/components/admin";
import { AdminSlot } from "@/components/admin-ops";

export const metadata = { title: "Subscriptions" };

/* Extension slot for the subscription engine. Its work replaces <AdminSlot/>;
 * keep the path and the lib/admin-nav.ts entry (drop `slot` when it ships). */
export default function Page() {
  return (
    <AdminGate>
      <AdminSlot href="/admin/subscriptions" />
    </AdminGate>
  );
}
