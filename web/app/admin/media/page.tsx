import { AdminGate } from "@/components/admin";
import { MediaLibrary } from "@/components/media-library";

export const metadata = { title: "Media uploads" };

export default function Page() {
  return (
    <>
      <h1 className="adm-title">Media uploads</h1>
      <p className="adm-lede">
        Upload audio and images straight to object storage, then watch each file move through the processing queue: verify,
        inspect, transcode and publish. Minister voice recordings are uploaded from their voice&apos;s Recordings tab and appear
        here too.
      </p>
      <AdminGate>
        <MediaLibrary />
      </AdminGate>
    </>
  );
}
