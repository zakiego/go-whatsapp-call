# go-whatsapp-call

A pure Go (no cgo) library that places a 1:1 WhatsApp voice call from a whatsmeow session, plays an audio clip to the callee, and hangs up. First user: Palui, so its agent can "send a voice note as a call".

## Users

Go developers who already run a whatsmeow session and want it to ring a number and play a clip, without a native library or cgo.

## Surfaces

- Library: `call.Play(ctx, client, jid, pcm, opts)`, plus the lower-level packages `relay`, `rtp`, `srtp`, `ssrc` and `mlow`.
- CLI for manual tests: `whatsapp-call link`, `whatsapp-call call <number> <file>`, and `-text` with `-elevenlabs-key-file` for ElevenLabs text to speech.
- Public site (`apps/site`): the landing page at `/` and the docs under `/docs`. See `docs/site-contract.md`.

## Product truth

- Written from scratch. Protocol facts come from public docs, packet captures of real calls, and observing other implementations. No code is copied from them (baileys-voip is UNLICENSED).
- `pcm` is 16 kHz mono float samples. The callee hears the clip. Their audio is received but not decoded.
- The codec is MLow via the libopus fork's wasm on wazero, 16 kHz mono, 60 ms frames. Its output matches the Node encoder byte for byte.
- `mlow/libopus.wasm` is a build of a libopus fork with Meta's MLow extension. Its source and license are unclear.
- Calling isn't part of any official WhatsApp API. It can break with any WhatsApp update, and the account placing calls risks a ban.
- 2026-12-03: first full call from Go. The phone rang, the callee answered and heard the clip, and the library hung up by itself.

## Visual authority

No dashboard. The public site follows `docs/style/ui.md`.
