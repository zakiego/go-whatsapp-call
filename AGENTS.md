# AGENTS.md

go-whatsapp-call: a pure Go (no cgo) library that places a 1:1 WhatsApp voice call from a whatsmeow session, plays an audio clip once the callee answers (with an optional looping lead-in sound and an outro sound), and hangs up. `README.md`, `PLAN.md` and the protocol reference (`apps/site/content/docs/protocol.mdx`) are the source of truth for scope and behavior. Read the section you're working on before writing code.

## Layout

```
call/             signaling over whatsmeow, relay selection, pacing, hang-up (call.Play)
relay/            STUN relay control and the WebRTC DataChannel transport (pion)
rtp/              RTP with the WARP extension, plus the RTCP cadence
srtp/             per-direction keys, AES-CM, WARP MI tag, SRTCP
ssrc/             SSRC derivation and the relay stream plan
mlow/             MLow encoder: libopus.wasm run with wazero
internal/capture  reads the recorded call in testdata/private for tests
cmd/whatsapp-call the CLI for manual test calls (link, call, -text with ElevenLabs)
apps/site         the website and docs (Next.js, Fumadocs)
scripts/          the style check and the release script
docs/style/       the shared writing, code, ui and git rules
```

## Rules

- Pure Go, no cgo. The codec runs as WebAssembly inside wazero (`README.md`).
- `mlow/libopus.wasm` stays in the repo as is. It's a build of a libopus fork with Meta's MLow extension, and its source and license are unclear, so say so wherever it comes up and don't redistribute it on its own (`README.md`).
- `testdata/private/` holds call keys, LIDs and phone numbers from real calls. It's git-ignored and must never be committed. Tests that need it skip without it (`PLAN.md`).
- Every protocol layer is checked against captured bytes before its first live call (`PLAN.md`).
- Placeholder phone numbers only (`6281234567890`), never real ones, in code, tests, docs and screenshots.
- A change to the public API, the CLI or the wire protocol updates `apps/site/content/docs` in the same PR, the protocol reference included (`CONTRIBUTING.md`).

## Commands

```bash
gofmt -l .                                     # should print nothing
go vet ./...
go test ./...                                  # recorded-call tests skip without testdata/private
go build -o whatsapp-call ./cmd/whatsapp-call  # the CLI
pnpm install                                   # site dependencies
pnpm dev:site                                  # site at http://localhost:4840
pnpm --filter @go-whatsapp-call/site typecheck
pnpm --filter @go-whatsapp-call/site test
pnpm --filter @go-whatsapp-call/site build
bash scripts/check-style.sh                    # writing rules (pnpm check:style)
bash scripts/check-style.test.sh               # the style check's self-test
node scripts/release.ts check                  # changelog and version agree
node scripts/release.ts suggest                # the next bump, read from Unreleased
```

CI (`.github/workflows/ci.yml`) runs the library, site and style checks on every push and PR.

In T3, `t3.json` declares Setup Worktree, Clean Worktree, Site dev, Test and Typecheck. Import the actions in Settings > Projects > Actions.

## Versions and changelog

- SemVer. The version lives only in the root `package.json` `"version"`. It is `0.0.0` until the first release, which is `0.1.0`.
- The changelog is `apps/site/content/docs/changelog.mdx` (https://go-whatsapp-call.zakiego.com/docs/changelog). Every user-visible PR adds one short line under `## Unreleased` in the same PR, ending with its PR link once the PR is open. `node scripts/release.ts check` fails when the changelog and the version disagree.
- A release is a PR from `release/vX.Y.Z`, opened with `node scripts/release.ts open <bump>`. Merging it is the maintainer's yes, and `node scripts/release.ts tag-merged` tags it after. Other PRs never bump the version. Never bump it by hand.
- `docs/style/git.md` has the full rules.

## Style

- `docs/style/writing.md`: every piece of text. `bash scripts/check-style.sh` checks it.
- `docs/style/code.md`: every code change.
- `docs/style/ui.md`: the public site's shared look.
- `docs/style/git.md`: branches, commits, pull requests, changelog entries and releases.
- `PRODUCT.md`, `DESIGN.md`, `docs/site-contract.md`: what is specific to this product.

In this repo:

- The product name is `go-whatsapp-call`, lowercase, everywhere: the site, the docs, the README and the social cards.
- The library and CLI are pure Go with no cgo.
- The site is dark only. There is no light theme to keep in sync.
- The protocol reference lives in the docs (`apps/site/content/docs/protocol.mdx`), not in a separate Markdown file.

## Skills

Repo workflows live in `.agents/skills/` (`.claude/skills` links there). Use them instead of improvising:

- `go-whatsapp-call-changelog`: add an Unreleased entry for a user-visible change.
- `go-whatsapp-call-release`: tag the merged release, open the next release PR.
- `go-whatsapp-call-pr`: checks and conventions before opening a PR against `main`.
