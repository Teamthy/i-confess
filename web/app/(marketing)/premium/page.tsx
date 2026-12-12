import { loadSiteCatalogue } from "@/lib/catalogue-server";
import { ContentUnavailable } from "@/lib/catalogue-context";
import { Premium } from "@/components/marketing";
export const metadata = { title: "Premium" };
export default async function Page() { if (!(await loadSiteCatalogue())) return <ContentUnavailable />; return <Premium />; }
