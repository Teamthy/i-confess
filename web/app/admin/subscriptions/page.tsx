import { AdminGate } from "@/components/admin";
import { SubscribersConsole } from "@/components/billing-admin";

export const metadata = { title: "Subscriptions" };

export default function Page() {
  return (
    <AdminGate>
      <SubscribersConsole />
    </AdminGate>
  );
}
