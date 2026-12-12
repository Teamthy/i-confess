import { loadSiteCatalogue } from "@/lib/catalogue-server";
import { ContentUnavailable } from "@/lib/catalogue-context";
import { Mission } from "@/components/marketing";
export const metadata = { title: "Mission" };
export default async function Page() { if (!(await loadSiteCatalogue())) return <ContentUnavailable />; return <Mission />; }
