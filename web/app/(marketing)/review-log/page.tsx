import { loadSiteCatalogue } from "@/lib/catalogue-server";
import { ContentUnavailable } from "@/lib/catalogue-context";
import { ReviewLogPage } from "@/components/marketing";
export const metadata = { title: "Review Log" };
export default async function Page() { if (!(await loadSiteCatalogue())) return <ContentUnavailable />; return <ReviewLogPage />; }
