import { loadSiteCatalogue } from "@/lib/catalogue-server";
import { ContentUnavailable } from "@/lib/catalogue-context";
import { Community } from "@/components/marketing";
export const metadata = { title: "Community" };
export default async function Page() { if (!(await loadSiteCatalogue())) return <ContentUnavailable />; return <Community />; }
