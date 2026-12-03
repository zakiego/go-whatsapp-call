# go-whatsapp-call

Place a 1:1 WhatsApp voice call from a [whatsmeow](https://github.com/tulir/whatsmeow) session, play an audio clip once the callee answers, and hang up. Pure Go, no cgo.

```go
res, err := call.Play(ctx, client, types.NewJID("6281234567890", types.DefaultUserServer), pcm, call.Options{
	LeadIn:      3 * time.Second,
	LeadInSound: loading, // optional, loops during LeadIn
	OutroSound:  chime,   // optional, plays after the clip
})
```

`pcm` is 16 kHz mono float samples. The callee hears the clip. Their audio is received but not decoded.

## CLI

```bash
go build -o whatsapp-call ./cmd/whatsapp-call
./whatsapp-call link                                   # scan qr.png from WhatsApp > Linked devices
./whatsapp-call call 6281234567890 clip.mp3            # needs ffmpeg
./whatsapp-call -text "Halo" -elevenlabs-key-file ~/key call 6281234567890
```

## Layout

| Package | What it does |
|---|---|
| `call` | signaling over whatsmeow, relay selection, pacing, hang-up |
| `relay` | STUN relay control and the WebRTC DataChannel transport |
| `rtp` | RTP with the WARP extension, plus the RTCP cadence |
| `srtp` | per-direction keys, AES-CM, WARP MI tag, SRTCP |
| `ssrc` | SSRC derivation |
| `mlow` | MLow encoder: a libopus fork compiled to wasm, run with wazero |

`docs/protocol.md` is the protocol spec and `PLAN.md` tracks status and open questions.

## Caveats

- Calling isn't part of any official WhatsApp API. It can break with any WhatsApp update, and the account placing calls risks a ban.
- `mlow/libopus.wasm` is a build of a libopus fork with Meta's MLow extension. Its source and license are unclear, so keep this repo private and don't redistribute that file.

## Tests

`go test ./...`. Tests that compare against a recorded call read `testdata/private/` (git-ignored, holds call keys and phone IDs) and skip without it.
