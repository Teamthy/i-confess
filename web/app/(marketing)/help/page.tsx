import { loadSiteCatalogue } from "@/lib/catalogue-server";
import { ContentUnavailable } from "@/lib/catalogue-context";
import { HelpCenter } from "@/components/marketing";
export const metadata = { title: "Help Center" };
export default async function Page() { if (!(await loadSiteCatalogue())) return <ContentUnavailable />; return <HelpCenter />; }
