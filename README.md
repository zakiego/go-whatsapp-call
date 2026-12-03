# go-whatsapp-call

Place a 1:1 WhatsApp voice call from a [whatsmeow](https://github.com/tulir/whatsmeow) session, play an audio clip once the callee answers, and hang up. Pure Go, no cgo.

[Website](https://go-whatsapp-call.zakiego.com) · [Docs](https://go-whatsapp-call.zakiego.com/docs) · [Changelog](https://go-whatsapp-call.zakiego.com/docs/changelog)

> [!NOTE]
> go-whatsapp-call is experimental and still early. Things may change between releases. It's unofficial and not a WhatsApp API, so it can break with any WhatsApp update, and the number that places calls risks a ban.

![go-whatsapp-call: place a WhatsApp voice call from Go and play a clip](https://go-whatsapp-call.zakiego.com/og.png?v=1)

```go
res, err := call.Play(ctx, client, types.NewJID("6281234567890", types.DefaultUserServer), pcm, call.Options{
	LeadIn:      3 * time.Second,
	LeadInSound: loading, // optional, loops during LeadIn
	OutroSound:  chime,   // optional, plays after the clip
})
```

`pcm` is 16 kHz mono float samples. The callee hears the clip. Their audio is received but not decoded. `call.Play` blocks until the call is over and says whether it was answered, how much played and who hung up.

`mlow/libopus.wasm` is a build of a libopus fork with Meta's MLow extension. Its source and license are unclear, so don't redistribute that file.

## Features

- One function, `call.Play`: ring a phone number or LID, play the clip after the answer, hang up the way the phone app does.
- An optional lead-in sound that loops after the answer, and an optional outro sound after the clip.
- MLow, the codec WhatsApp calls carry, encoded by a libopus fork compiled to WebAssembly and run with wazero. No cgo and no native library.
- Media encrypted end to end with per-direction SRTP keys and the WARP MI tag, sent to WhatsApp's call relays over a WebRTC DataChannel (pion).
- A CLI for manual tests: link a device, call with an audio file, or speak text through ElevenLabs.

## How it works

![How a go-whatsapp-call call works: your Go code calls call.Play, the library signals over whatsmeow, encodes and encrypts the clip, and reaches a WhatsApp call relay over a WebRTC DataChannel, and the callee's phone rings, answers and hears the clip](docs/diagrams/architecture.svg)

| Package | What it does |
| --- | --- |
| `call` | signaling over whatsmeow, relay selection, pacing, hang-up |
| `relay` | STUN relay control and the WebRTC DataChannel transport |
| `rtp` | RTP with the WARP extension, plus the RTCP cadence |
| `srtp` | per-direction keys, AES-CM, WARP MI tag, SRTCP |
| `ssrc` | SSRC derivation |
| `mlow` | MLow encoder: a libopus fork compiled to wasm, run with wazero |

[How a call works](https://go-whatsapp-call.zakiego.com/docs/how-it-works) walks through each step, and the [protocol reference](https://go-whatsapp-call.zakiego.com/docs/protocol) (`apps/site/content/docs/protocol.mdx`) has the wire facts. `PLAN.md` tracks status and open questions.

## Quick start

You need Go (the version in `go.mod`), `ffmpeg`, a WhatsApp account to call from and a second number to call.

```bash
go build -o whatsapp-call ./cmd/whatsapp-call
./whatsapp-call link                                   # scan qr.png from WhatsApp > Linked devices
./whatsapp-call call 6281234567890 clip.mp3            # needs ffmpeg
./whatsapp-call -text "Halo" -elevenlabs-key-file ~/key call 6281234567890
```

The [quick start](https://go-whatsapp-call.zakiego.com/docs/quickstart) goes on to call from your own Go code.

## Configuration

`call.Options` tunes a call. Zero values pick the defaults.

| Field | Default | What it does |
| --- | --- | --- |
| `RingTimeout` | 60 s | How long to wait for an answer |
| `LeadIn` | 1.5 s | The pause after the answer, before the clip |
| `LeadInSound` | silence | Loops during `LeadIn`. 16 kHz mono |
| `OutroSound` | none | Plays once after the clip. 16 kHz mono |
| `Tail` | 1 s | How long to stay on after the clip and outro |
| `Logger` | discard | A `*slog.Logger` for progress |

The CLI's flags (`-db`, `-ring`, `-lead-in`, `-tempo`, `-text`, `-voice`, `-elevenlabs-key-file`) are in the [CLI docs](https://go-whatsapp-call.zakiego.com/docs/cli).

## Deployment

There's nothing to deploy: it's a Go module you import. The CLI builds into one static binary with `CGO_ENABLED=0 go build ./cmd/whatsapp-call`. It keeps its WhatsApp session in `whatsapp-call.db` in the working folder, so treat that file like a password.

## Development

```bash
gofmt -l .
go vet ./...
go test ./...
```

Tests that compare against a recorded call read `testdata/private/` (git-ignored, holds call keys and phone IDs) and skip without it.

To work on the website, which starts at http://localhost:4840:

```bash
pnpm install
pnpm dev:site
```

## Contributing

Bug reports and small fixes are welcome. [CONTRIBUTING.md](CONTRIBUTING.md) has the setup and the conventions, and the [code of conduct](CODE_OF_CONDUCT.md) applies. Report a vulnerability privately, the way [SECURITY.md](SECURITY.md) describes.

## License

[MIT](LICENSE)
