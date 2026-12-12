import { loadSiteCatalogue } from "@/lib/catalogue-server";
import { ContentUnavailable } from "@/lib/catalogue-context";
import { Journal } from "@/components/marketing";
export const metadata = { title: "Journal" };
export default async function Page() { if (!(await loadSiteCatalogue())) return <ContentUnavailable />; return <Journal />; }
