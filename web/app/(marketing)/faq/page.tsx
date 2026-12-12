import { loadSiteCatalogue } from "@/lib/catalogue-server";
import { ContentUnavailable } from "@/lib/catalogue-context";
import { FaqPage } from "@/components/marketing";
export const metadata = { title: "FAQ" };
export default async function Page() { if (!(await loadSiteCatalogue())) return <ContentUnavailable />; return <FaqPage />; }
