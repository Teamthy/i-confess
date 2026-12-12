import { StatusPage } from "@/components/marketing";
export const metadata = { title: "Server error" };
export default function Page() { return <StatusPage icon="info" title="Something went wrong on our side" sub="Your words are safe. Please try again in a moment." actions={<a className="btn btn-primary" href="/">Back to home</a>} />; }
