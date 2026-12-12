import BibleRouteLayout from "@/components/bible-layout";

/* Members only: signed-in readers get the product shell and its sidebar. */
export default function BibleLayout({ children }: { children: React.ReactNode }) {
  return <BibleRouteLayout>{children}</BibleRouteLayout>;
}
