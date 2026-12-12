import { loadSiteCatalogue } from "@/lib/catalogue-server";
import { ContentUnavailable } from "@/lib/catalogue-context";
import { About } from "@/components/marketing";
export const metadata = { title: "About" };
export default async function Page() { if (!(await loadSiteCatalogue())) return <ContentUnavailable />; return <About />; }
