import { loadSiteCatalogue } from "@/lib/catalogue-server";
import { ContentUnavailable } from "@/lib/catalogue-context";
import { Voices } from "@/components/marketing";
export const metadata = { title: "Voices" };
export default async function Page() { if (!(await loadSiteCatalogue())) return <ContentUnavailable />; return <Voices />; }
