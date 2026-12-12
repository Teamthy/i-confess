import { AppShell } from "@/components/app";
import { MemberGate } from "@/components/member-gate";
import { CatalogueGate } from "@/lib/catalogue-context";
export default function ShellLayout({ children }: { children: React.ReactNode }) { return <MemberGate><AppShell><CatalogueGate>{children}</CatalogueGate></AppShell></MemberGate>; }
