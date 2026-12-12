import { loadSiteCatalogue } from "@/lib/catalogue-server";
import { ContentUnavailable } from "@/lib/catalogue-context";
import { SessionDetail } from "@/components/marketing";
export const metadata = { title: "Session" };
export default async function Page({ params }: { params: Promise<{ slug: string }> }) { if (!(await loadSiteCatalogue())) return <ContentUnavailable />; const { slug } = await params; return <SessionDetail slug={slug} />; }
