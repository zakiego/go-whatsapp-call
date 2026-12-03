# go-whatsapp-call site design

Where the design rules live:

- `docs/style/ui.md`: the look this site shares with the maintainer's other projects (tokens, type, header, footer, buttons, the landing page's section order).
- `docs/site-contract.md`: what is specific to this product's landing page and docs.
- `PRODUCT.md`: who it's for and the facts the UI must not contradict.

This file records design calls about go-whatsapp-call as they're made. A rule that would hold for any project doesn't belong here.

## Decisions

- 2026-12-03, landing frame and hero (agent's pick under the owner's setup brief). The landing takes the shared header, footer, credit line and closing pills from `docs/style/ui.md`. The hero stage is static: one CLI call in a terminal panel next to the six steps `call.Play` goes through, from the offer to the hang-up. Nothing in it moves, so it needs no loop or pause control.
- 2026-12-03, mark. A light tile with lucide's phone-call handset in page ink. It's a phone, not the WhatsApp logo, because the product isn't WhatsApp's. The real WhatsApp logo appears only where WhatsApp itself is shown, in the docs diagram.
- 2026-12-03, social card font. `lib/og.tsx` loads Inter 400, 500 and 600 from `@fontsource/inter` WOFF files, because satori reads WOFF but not WOFF2.
