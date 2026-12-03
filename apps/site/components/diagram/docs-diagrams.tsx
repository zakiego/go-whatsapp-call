import { AudioWaveform, Code, Package, RadioTower, Smartphone, Waypoints } from "lucide-react"
import type { ReactNode } from "react"

import { WhatsAppIcon } from "./brand-icons"
import { Arrow, Diagram, Group, Node } from "./primitives"

// The docs diagrams. Labels stay short: the prose around each diagram carries
// the details. The MDX children are the text description, read by screen
// readers and kept in the Markdown copy of the page.

type Props = { children: ReactNode }

export function CallDiagram({ children }: Props) {
  return (
    <Diagram description={children}>
      <Node icon={Code} title="Your Go code" detail="call.Play(ctx, client, jid, pcm, opts)" />
      <Arrow />
      <Group icon={Package} label="go-whatsapp-call">
        <div className="flex flex-col gap-2">
          <Node icon={Waypoints} title="Signaling" detail="call: offer, accept, hang-up over whatsmeow" />
          <Node icon={AudioWaveform} title="Audio" detail="mlow, rtp, srtp: 60 ms MLow frames, encrypted" />
          <Node icon={RadioTower} title="Relay transport" detail="relay: STUN over a WebRTC DataChannel" />
        </div>
      </Group>
      <Arrow label="stanzas and encrypted media" />
      <Node icon={WhatsAppIcon} title="WhatsApp" detail="servers and call relays" />
      <Arrow />
      <Node icon={Smartphone} title="The callee's phone" detail="rings, answers, hears the clip" />
    </Diagram>
  )
}
