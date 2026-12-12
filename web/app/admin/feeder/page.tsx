import { AdminGate } from "@/components/admin";
import { AdminSlot } from "@/components/admin-ops";

export const metadata = { title: "Feeder engine" };

/* Extension slot for the minister feeder engine. Its work replaces
 * <AdminSlot/> with the pipeline dashboard; keep the path and the
 * lib/admin-nav.ts entry (drop its `slot` field when it ships). */
export default function Page() {
  return (
    <AdminGate>
      <AdminSlot href="/admin/feeder" />
    </AdminGate>
  );
}
