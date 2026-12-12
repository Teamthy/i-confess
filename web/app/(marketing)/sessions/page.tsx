import { loadSiteCatalogue } from "@/lib/catalogue-server";
import { ContentUnavailable } from "@/lib/catalogue-context";
import { Sessions } from "@/components/marketing";
export const metadata = { title: "Sessions" };
export default async function Page() { if (!(await loadSiteCatalogue())) return <ContentUnavailable />; return <Sessions />; }
