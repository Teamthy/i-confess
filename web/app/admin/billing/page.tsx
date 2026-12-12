import { redirect } from "next/navigation";

// Folded into /admin/pricing when the console was reorganised; kept so old links work.
export default function Page() {
  redirect("/admin/pricing");
}
