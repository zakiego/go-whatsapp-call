const LINK =
  "text-fg underline decoration-faint underline-offset-[0.2em] transition-[text-decoration-color] duration-250 hover:decoration-fg"

const PACKAGES = [
  { name: "call", line: "Signaling over whatsmeow, relay choice, pacing and hang-up", href: "/docs/how-it-works#signaling" },
  { name: "relay", line: "STUN relay control and a WebRTC DataChannel via pion", href: "/docs/how-it-works#relays" },
  { name: "mlow", line: "The MLow encoder, a libopus fork in wasm on wazero", href: "/docs/how-it-works#audio" },
  { name: "rtp", line: "RTP with the WARP extension and the RTCP cadence", href: "/docs/how-it-works#media" },
  { name: "srtp", line: "Per-direction keys, AES-CM and the WARP MI tag", href: "/docs/how-it-works#keys" },
  { name: "ssrc", line: "Stream IDs derived from the call ID and your LID", href: "/docs/how-it-works#keys" },
]

const RISKS = [
  { what: "Unofficial", result: "Speaks the protocol the apps use with no official API behind it" },
  { what: "Can break", result: "Any WhatsApp update can change that protocol" },
  { what: "Ban risk", result: "The number that places calls can get banned" },
  { what: "One way", result: "The callee hears you but their audio isn't decoded" },
  { what: "Codec license", result: "libopus.wasm is a libopus fork with Meta's MLow extension and an unclear license" },
]

function SectionHead({ id, title, children }: { id: string; title: string; children?: React.ReactNode }) {
  return (
    <div className="grid gap-4 md:grid-cols-2 md:gap-8">
      <h2
        id={id}
        className="scroll-mt-24 text-[28px] leading-8 font-[510] tracking-[-0.022em] text-balance md:text-[48px] md:leading-[48px]"
      >
        {title}
      </h2>
      {children ? (
        <p className="max-w-[520px] text-[15px] leading-6 text-muted md:pt-2 md:text-[17px] md:leading-[27px]">{children}</p>
      ) : null}
    </div>
  )
}

export function OneCall() {
  return (
    <section aria-labelledby="one-call" className="border-t border-white/[0.08]">
      <div className="mx-auto max-w-[1200px] px-4 py-24 sm:px-6 md:py-32 lg:px-8">
        <SectionHead id="one-call" title="One function call">
          It blocks until the call is over and tells you how it went.{" "}
          <a href="/docs/library" className={LINK}>
            Go API →
          </a>
        </SectionHead>
        <div className="mt-12 grid gap-10 md:mt-20 lg:grid-cols-2 lg:gap-16">
          <pre className="min-w-0 rounded-lg border border-white/5 bg-code px-4 py-4 font-mono text-[13px] leading-[21px] break-words whitespace-pre-wrap text-syn-text">
            res, err := <span className="text-syn-fn">call.Play</span>(ctx, client, jid, pcm, call.
            <span className="text-syn-type">Options</span>
            {"{\n"}
            {"\t"}LeadIn:      <span className="text-syn-str">3</span> * time.Second,{"\n"}
            {"\t"}LeadInSound: loading, <span className="text-faint">{"// optional, loops during LeadIn"}</span>
            {"\n"}
            {"\t"}OutroSound:  chime,   <span className="text-faint">{"// optional, plays after the clip"}</span>
            {"\n"}
            {"})"}
          </pre>
          <dl className="grid grid-cols-2 gap-8 text-[15px] leading-6">
            <div>
              <dt className="font-mono text-[12px] text-muted uppercase">In</dt>
              <dd className="mt-3 text-fg-2">A whatsmeow client</dd>
              <dd className="text-fg-2">A phone number or LID</dd>
              <dd className="text-fg-2">16 kHz mono samples</dd>
            </div>
            <div>
              <dt className="font-mono text-[12px] text-muted uppercase">Out</dt>
              <dd className="mt-3 text-fg-2">Answered or not</dd>
              <dd className="text-fg-2">How much played</dd>
              <dd className="text-fg-2">Who hung up</dd>
            </div>
          </dl>
        </div>
      </div>
    </section>
  )
}

export function Packages() {
  return (
    <section aria-labelledby="packages" className="border-t border-white/[0.08]">
      <div className="mx-auto max-w-[1200px] px-4 py-24 sm:px-6 md:py-32 lg:px-8">
        <SectionHead id="packages" title="Six small packages">
          Pure Go with no cgo. The codec runs as WebAssembly inside wazero.
        </SectionHead>
        <ul className="mt-12 grid gap-px overflow-hidden rounded-xl border border-line bg-line sm:grid-cols-2 md:mt-20 lg:grid-cols-3">
          {PACKAGES.map((p) => (
            <li key={p.name} className="bg-ink">
              <a href={p.href} className="flex h-full flex-col gap-2 p-5 transition-colors duration-150 hover:bg-panel md:p-6">
                <span className="font-mono text-[17px] font-[510] text-fg">{p.name}</span>
                <span className="text-[14px] leading-[22px] text-muted">{p.line}</span>
              </a>
            </li>
          ))}
        </ul>
      </div>
    </section>
  )
}

export function Risks() {
  return (
    <section aria-labelledby="risks" className="border-t border-white/[0.08]">
      <div className="mx-auto max-w-[1200px] px-4 py-24 sm:px-6 md:py-32 lg:px-8">
        <SectionHead id="risks" title="Read this before you call">
          Use your own numbers, and a calling number you can afford to lose.{" "}
          <a href="/docs#before-you-start" className={LINK}>
            Before you start →
          </a>
        </SectionHead>
        <ul className="mt-12 md:mt-20">
          {RISKS.map((r) => (
            <li key={r.what} className="grid gap-1 border-t border-white/[0.06] py-4 last:border-b md:grid-cols-2 md:gap-8 md:py-5">
              <span className="text-[15px] font-[510] text-fg">{r.what}</span>
              <span className="text-[14px] leading-6 text-muted">{r.result}</span>
            </li>
          ))}
        </ul>
      </div>
    </section>
  )
}

export function Closing() {
  return (
    <section aria-labelledby="closing" className="border-t border-white/[0.08]">
      <div className="mx-auto flex max-w-[1200px] flex-col items-center px-4 py-28 text-center sm:px-6 md:py-40 lg:px-8">
        <h2
          id="closing"
          className="text-[clamp(2rem,1.2rem+3.6vw,4rem)] leading-[1.08] font-[510] tracking-[-0.022em] text-balance"
        >
          Ring, play, hang up
        </h2>
        <p className="mt-4 text-[15px] leading-6 text-muted md:text-[17px]">Link a device, then place your first call from the CLI</p>
        <div className="mt-10 flex flex-wrap justify-center gap-3">
          <a
            href="/docs"
            className="inline-flex h-11 items-center rounded-full bg-invert px-5 text-base font-[510] text-ink transition-[background-color,scale] duration-150 ease-[cubic-bezier(.25,.46,.45,.94)] hover:bg-white active:scale-[0.97]"
          >
            Read the docs
          </a>
          <a
            href="/docs/quickstart"
            className="inline-flex h-11 items-center rounded-full px-5 text-base font-[510] text-fg shadow-[inset_0_0_0_1px_rgba(255,255,255,0.14)] transition-[background-color,scale] duration-150 ease-[cubic-bezier(.25,.46,.45,.94)] hover:bg-white/[0.08] active:scale-[0.97]"
          >
            Quick start
          </a>
        </div>
      </div>
    </section>
  )
}
