import { AdminGate } from "@/components/admin";
import { ConsistencyConsole } from "@/components/consistency-admin";

export const metadata = { title: "Consistency" };

export default function Page() {
  return (
    <AdminGate>
      <ConsistencyConsole />
    </AdminGate>
  );
}
