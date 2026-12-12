import { redirect } from "next/navigation";

// Folded into /admin/ops when the console was reorganised; kept so old links work.
export default function Page() {
  redirect("/admin/ops");
}
