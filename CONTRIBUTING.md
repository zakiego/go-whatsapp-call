# Contributing

Thanks for looking. go-whatsapp-call is a personal project with one maintainer, so small, focused pull requests get reviewed fastest. For anything bigger than a bug fix, open an issue first so we can agree on the approach.

## Setup

- The Go library sits at the repo root: `call`, `relay`, `rtp`, `srtp`, `ssrc` and `mlow`. Pure Go, no cgo.
- `cmd/whatsapp-call`: the CLI for manual test calls.
- `apps/site/content/docs/protocol.mdx`: the protocol spec the code follows, served at `/docs/protocol`.
- `apps/site`: the website and docs (Next.js, Fumadocs).

You need Go (the version in `go.mod`), Node 24 and pnpm (the version in `package.json`). The CLI also needs `ffmpeg` on your `PATH` to decode audio files.

A live call needs a linked WhatsApp account and a second number to call. Use your own numbers, and expect the calling number to risk a ban (see the README).

## Before you open a PR

The library. `gofmt -l .` should print nothing:

```bash
gofmt -l .
go vet ./...
go test ./...
```

Tests that compare against a recorded call read `testdata/private/`, which is git-ignored, and skip without it.

The site:

```bash
pnpm install
pnpm --filter @go-whatsapp-call/site typecheck
pnpm --filter @go-whatsapp-call/site test
pnpm --filter @go-whatsapp-call/site build
```

Style and release:

```bash
bash scripts/check-style.sh
node scripts/release.ts check
```

CI runs these, plus `go test -race` on the library and the style check's own self-test.

## Conventions

- Commits, branches, pull requests and changelog entries follow [docs/style/git.md](docs/style/git.md). In short: [Conventional Commits](https://www.conventionalcommits.org), one logical change per commit, and a change someone using go-whatsapp-call would notice adds one line under `## Unreleased` in `apps/site/content/docs/changelog.mdx`.
- Text follows [docs/style/writing.md](docs/style/writing.md), code follows [docs/style/code.md](docs/style/code.md), and anything visible follows [docs/style/ui.md](docs/style/ui.md). `bash scripts/check-style.sh` checks the writing rules.
- Add or update tests for behavior changes. A protocol change is checked against captured bytes before its first live call.
- If a change touches the public API, the CLI or the wire protocol, update the docs in `apps/site/content/docs` (the protocol reference included) in the same PR.
- Don't put real names, phone numbers, LIDs, call keys or tokens in tests, fixtures or docs. Use placeholders that are plainly made up, like `6281234567890`.

`AGENTS.md` has the full set of conventions.

## Security

Found a vulnerability? Don't open an issue or a pull request. Follow [SECURITY.md](SECURITY.md).

## Code of conduct

Taking part means following the [code of conduct](CODE_OF_CONDUCT.md).

## License

By contributing, you agree your work is released under the [MIT License](LICENSE).
