import { loadSiteCatalogue } from "@/lib/catalogue-server";
import { ContentUnavailable } from "@/lib/catalogue-context";
import { Confessions } from "@/components/marketing";
import { getLibrary } from "@/lib/library-server";
export const metadata = { title: "Confession Library" };
export default async function Page() { if (!(await loadSiteCatalogue())) return <ContentUnavailable />; const lib = await getLibrary(); return <Confessions library={lib.confessions} />; }
