# go-whatsapp-call plan

Goal: a pure Go (no cgo) library that places a 1:1 WhatsApp voice call from a
whatsmeow session, plays an audio clip to the callee, and hangs up. First user:
Palui, so its agent can "send a voice note as a call".

Written from scratch. Protocol facts come from public docs, packet captures of
real calls, and observing other implementations. No code is copied from them
(baileys-voip is UNLICENSED).

## Layers, bottom up

| # | Layer | Package | Status |
|---|---|---|---|
| 1 | Media crypto: E2E SRTP keys, AES-CM, WARP MI tag | `srtp` | done, matches a real call byte for byte |
| 1 | SSRC derivation | `ssrc` | done, matches a real call |
| 2 | RTP + WARP framing, RTCP (TFB 208, stream hello 209, AFB 206) | `rtp` | done, matches a real call |
| 3 | STUN relay: allocate (0x0003), bind, keepalive, CONNECTION-ID, stream subscription protobuf | `relay` | done, matches a real call |
| 4 | Relay transport: WebRTC DataChannel to relays (pion); ISP relays on 3480, Meta edge relays on their listed 3478 | `relay` | done, live |
| 5 | Signaling: offer, ack, preaccept, accept, terminate over whatsmeow `DangerousInternals().SendNode`; call key encrypted per device with `EncryptMessageForDevices` (it pads; don't pad twice) | `call` | done, live |
| 6 | Codec: MLow via the libopus fork's wasm on wazero, 16 kHz mono, 60 ms frames | `mlow` | done, matches the Node encoder byte for byte |
| 7 | API: `call.Play(ctx, client, jid, pcm, opts)`: ring, play after answer, hang up | `call` | done, live |
| 8 | CLI for manual tests: `whatsapp-call link`, `whatsapp-call call <number> <file>` | `cmd/whatsapp-call` | done |

## Protocol facts confirmed by tests

- Per-direction keys: HKDF-SHA256(call key[0:32], no salt, info = sender's device-qualified LID, e.g. `123:5@lid`), then RFC 3711 AES-CM PRF labels 0/1/2. The MI tag key is the derived auth key.
- MI tag: HMAC-SHA1(auth key, packet || ROC big-endian)[0:4]. No SRTP auth tag.
- SSRC: HKDF-SHA256(secret = call ID, salt = slot as LE uint32, info = device-qualified LID)[0:4] read little-endian. Our uplink is slot 0.
- The answering phone uses its device-qualified LID with device 0 (`<user>:0@lid`), slot 0.
- Call key plaintext is exactly `Message{call:{callKey}}`; whatsmeow pads it, so padding twice makes the phone reject with `reason="enc"`.
- Hang-up: `<terminate call-id call-creator duration audio_duration/>` (ms, no reason), then wait for the ack. Without that the phone shows Reconnecting and "call failed".
- Meta edge relays answer only on their listed port 3478; ISP relays on 3480.

## Status

2026-12-03: first full call from Go. The phone rang, the callee answered and heard the clip, and the library hung up by itself.

## Open questions

1. Downlink decryption: keys from the call key with `<peer>:0@lid` don't verify. The accept carried `<encopt keygen="2"/>` and no `raw_e2e`. Not needed for one-way playback; needed for two-way calls later.
2. Codec (decided: MLow). Plain Opus played nothing in a live test. The working Node stack sends MLow (Meta's codec, from a libopus fork extracted from the app). Its license is unclear. Test whether plain Opus frames (TOC configs WhatsApp advertises: `opus` 8000/16000) play on the phone. If yes, run stock libopus (BSD) compiled to WebAssembly through wazero.
3. License for go-whatsapp-call itself: MIT (`LICENSE`). `mlow/libopus.wasm` is still open (question 2).

## Testing

- `go test ./...` runs everywhere. Tests that need a real capture read
  `testdata/private/*.json` (git-ignored: call keys, LIDs, phone numbers) and
  skip without it.
- Every layer gets checked against captured bytes before its first live call.
