import { AdminGate } from "@/components/admin";
import { FlagsConsole } from "@/components/admin-ops";

export const metadata = { title: "Feature flags" };

export default function Page() {
  return (
    <AdminGate>
      <FlagsConsole />
    </AdminGate>
  );
}
