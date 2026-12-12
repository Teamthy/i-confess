import { loadSiteCatalogue } from "@/lib/catalogue-server";
import { ContentUnavailable } from "@/lib/catalogue-context";
import { HowItWorks } from "@/components/marketing";
export const metadata = { title: "How It Works" };
export default async function Page() { if (!(await loadSiteCatalogue())) return <ContentUnavailable />; return <HowItWorks />; }
