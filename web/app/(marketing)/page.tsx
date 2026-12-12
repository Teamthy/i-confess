import { loadSiteCatalogue } from "@/lib/catalogue-server";
import { ContentUnavailable } from "@/lib/catalogue-context";
import { Home } from "@/components/marketing";
export const metadata = { title: "I CONFESS — Speak it. Believe it. Live it." };
export default async function Page() { if (!(await loadSiteCatalogue())) return <ContentUnavailable />; return <Home />; }
