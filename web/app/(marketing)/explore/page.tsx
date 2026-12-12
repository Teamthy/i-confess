import { loadSiteCatalogue } from "@/lib/catalogue-server";
import { ContentUnavailable } from "@/lib/catalogue-context";
import { Explore } from "@/components/marketing";
export const metadata = { title: "Explore" };
export default async function Page() { if (!(await loadSiteCatalogue())) return <ContentUnavailable />; return <Explore />; }
