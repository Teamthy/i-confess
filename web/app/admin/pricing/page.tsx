import { AdminGate, AdminPricing } from "@/components/admin";

export const metadata = { title: "Plans & pricing" };

export default function Page() {
  return (
    <AdminGate>
      <h1 className="adm-title">Plans &amp; pricing</h1>
      <p className="adm-lede">
        The plan catalogue the apps and the web read from. Every save and archive is written to the audit log.
      </p>
      <AdminPricing />
    </AdminGate>
  );
}
