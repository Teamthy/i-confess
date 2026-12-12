import { AppShell } from "@/components/app";
import { CatalogueGate } from "@/lib/catalogue-context";
export default function ShellLayout({ children }: { children: React.ReactNode }) { return <AppShell><CatalogueGate>{children}</CatalogueGate></AppShell>; }
