import { loadSiteCatalogue } from "@/lib/catalogue-server";
import { ContentUnavailable } from "@/lib/catalogue-context";
import { Categories } from "@/components/marketing";
export const metadata = { title: "Categories" };
export default async function Page() { if (!(await loadSiteCatalogue())) return <ContentUnavailable />; return <Categories />; }
