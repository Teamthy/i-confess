import { loadSiteCatalogue } from "@/lib/catalogue-server";
import { ContentUnavailable } from "@/lib/catalogue-context";
import { Download } from "@/components/marketing";
export const metadata = { title: "Download" };
export default async function Page() { if (!(await loadSiteCatalogue())) return <ContentUnavailable />; return <Download />; }
