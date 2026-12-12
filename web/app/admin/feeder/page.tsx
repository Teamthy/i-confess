import { AdminGate } from "@/components/admin";
import { FeederEngine } from "@/components/feeder-engine";

export const metadata = { title: "Voice Feeder Engine" };

export default function Page() {
  return (
    <>
      <h1 className="adm-title">Voice feeder engine</h1>
      <p className="adm-lede">
        What the voice pipeline is doing for each minister, live: how far each recording is through digestion and review, and how
        each confession script is moving through preparation, the locked-voice check, synthesis and verification, with retries shown
        in place and a confidence score for every result. One locked voice profile per minister keeps that minister's voice the same across every
        script.
      </p>
      <AdminGate>
        <FeederEngine />
      </AdminGate>
    </>
  );
}
