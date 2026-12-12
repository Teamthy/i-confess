import { AppShell } from "@/components/app";
import { MemberGate } from "@/components/member-gate";
export default function ShellLayout({ children }: { children: React.ReactNode }) { return <MemberGate><AppShell>{children}</AppShell></MemberGate>; }
