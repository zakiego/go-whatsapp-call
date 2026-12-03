import { AudioWaveform, Hourglass, PhoneCall, PhoneIncoming, PhoneOff, RadioTower, Send } from "lucide-react"

// The hero visual: one CLI call, then the steps call.Play goes through (the
// same steps it logs to its slog.Logger). The output line is the CLI's own
// format, for a 3.6 s clip plus the CLI's
// 1.3 s closing chime (82 frames of 60 ms). The phone number is a placeholder.
export const STEPS = [
  { icon: Send, title: "Offer sent", detail: "the call key goes to each device, Signal-encrypted" },
  { icon: RadioTower, title: "Relay ready", detail: "STUN allocate over a DataChannel" },
  { icon: PhoneIncoming, title: "Phone rings", detail: "silent frames every 60 ms" },
  { icon: Hourglass, title: "Answered", detail: "a short lead-in sound loops" },
  { icon: AudioWaveform, title: "Clip plays", detail: "MLow frames, then the outro" },
  { icon: PhoneOff, title: "Hung up", detail: "terminate, then wait for the ack" },
] as const

export const COMMAND = "./whatsapp-call call 6281234567890 clip.mp3"
export const RESULT = "call 3EB0C0FFEE00000000000000000000AB: answered=true played=4.92s ended by us"

export function CallStage() {
  return (
    <figure className="stage enter relative mt-12 overflow-hidden rounded-xl [--delay:320ms] md:mt-16">
      <div aria-hidden="true" className="stage-dots absolute inset-0" />
      <div className="relative grid gap-4 p-4 sm:p-6 lg:grid-cols-[minmax(0,1.1fr)_minmax(0,1fr)] lg:gap-8 lg:p-10">
        <div className="flex min-w-0 flex-col rounded-lg border border-white/[0.06] bg-well">
          <div className="flex items-center gap-2 border-b border-white/[0.06] px-4 py-2.5 text-[12px] text-faint">
            <PhoneCall aria-hidden="true" className="size-3.5" />
            <span className="font-mono">whatsapp-call</span>
          </div>
          <pre className="min-w-0 px-4 py-4 font-mono text-[13px] leading-[21px] break-words whitespace-pre-wrap text-syn-text">
            <span className="text-faint">$ </span>
            {COMMAND}
            {"\n"}
            <span className="text-muted">calling 6281234567890 with 3.6s of audio</span>
            {"\n"}
            <span className="text-fg-2">{RESULT}</span>
          </pre>
        </div>
        <ol className="flex min-w-0 flex-col">
          {STEPS.map((s, i) => (
            <li key={s.title} className="relative flex gap-3 pb-4 last:pb-0">
              {i < STEPS.length - 1 && (
                <span aria-hidden="true" className="absolute top-8 bottom-0 left-[15px] w-px bg-white/[0.08]" />
              )}
              <span className="relative flex size-8 shrink-0 items-center justify-center rounded-md border border-white/[0.08] bg-panel text-fg">
                <s.icon aria-hidden="true" className="size-4" />
              </span>
              <span className="flex min-w-0 flex-col gap-0.5 pt-1">
                <span className="text-[14px] leading-5 font-[510] text-fg">{s.title}</span>
                <span className="text-[13px] leading-5 text-muted">{s.detail}</span>
              </span>
            </li>
          ))}
        </ol>
      </div>
      <figcaption className="relative border-t border-white/[0.06] px-4 py-3 text-[12px] text-muted sm:px-6 lg:px-10">
        The CLI rings, waits for the answer, plays the clip and hangs up on its own
      </figcaption>
    </figure>
  )
}
