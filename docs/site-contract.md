# go-whatsapp-call site: design contract

The contract for `apps/site`: the landing page and the docs. The shared look is in `docs/style/ui.md`. This file only holds what is specific to go-whatsapp-call.

## Audience and task

Go developers who already run a whatsmeow session and want it to ring a number and play a clip.

Primary task: understand in one screen what the library does and what it risks, then find the quick start.

## Category default and its opposite

- Default: a "WhatsApp API" SaaS landing with a green chat-bubble hero, a phone mockup, pricing tiers and "Start free".
- Predictable opposite: a README rendered as a page.
- Neither. The first screen shows one call from the CLI and the six steps the library goes through, with the risks one scroll away.

## Landing page shape

The section order is the one in `docs/style/ui.md`. For go-whatsapp-call:

- Hero: the "Experimental" tag, the headline "Place a WhatsApp voice call from Go and play a clip", one sentence, one pill to `/docs`, and the call stage.
- Middle: "One function call" (the `call.Play` snippet, what goes in and comes out), "Six small packages" (one card per package, each linking to its part of "How a call works"), "Read this before you call" (unofficial, can break, ban risk, one way, codec license).
- Closing: "Ring, play, hang up", its sentence, and two pills to `/docs` and `/docs/quickstart`.

## Content rules

- Facts only, from the code, `README.md`, `PLAN.md` and the protocol reference. No invented customers, users, prices or numbers. No sign-up and no pricing.
- Phone numbers are the placeholder `6281234567890`. Call IDs are plainly fake.
- The product name is lowercase `go-whatsapp-call` everywhere.
- Never imply the library is official or endorsed by WhatsApp or Meta. The WhatsApp logo appears only where WhatsApp itself is shown, never as the product's mark.

## Look

Follows `docs/style/ui.md`. Specific to go-whatsapp-call:

- The mark is a light tile with a handset and two sound waves.
- No green: the shared neutrals do all the work.

## Docs

- Dark only, like the landing.
- The docs use the landing's palette (`apps/site/app/globals.css`).
- The protocol reference is a docs page (`content/docs/protocol.mdx`), moved from `docs/protocol.md` with its content kept whole.

## States and sizes

Static page, so no loading or error states. Works at 390, 768, 1024 and 1440 wide. On a phone the copy comes first, and the terminal panel of the call stage fits in one screen.
