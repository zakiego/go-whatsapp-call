---
name: go-whatsapp-call-pr
description: Open a pull request in zakiego/go-whatsapp-call the repo's way. Branches from origin/main, runs the checks for the packages touched, makes sure the changelog has the change, and opens a draft PR against main with a TL;DR-first body. Use when asked to "open a PR", "create a PR", "ship this", or "/pd" in the go-whatsapp-call repo. Overrides the generic github-create-pr skill here.
---

# go-whatsapp-call PR

## Before pushing

1. The branch is based on `origin/main`, and the PR targets `main`.
2. Commits are Conventional Commits, one logical change each, tests passing at every commit (`docs/style/git.md`). Scopes in use: `call`, `relay`, `rtp`, `srtp`, `ssrc`, `mlow`, `cmd`, `site`. Breaking changes get `!`.
3. Run the checks for every package the diff touches (find them with `git diff --name-only origin/main...`):
   ```bash
   gofmt -l .        # should print nothing
   go vet ./...
   go test ./...     # recorded-call tests skip without testdata/private
   pnpm --filter @go-whatsapp-call/site typecheck
   pnpm --filter @go-whatsapp-call/site test
   pnpm --filter @go-whatsapp-call/site build
   bash scripts/check-style.sh
   ```
4. Changelog: if the change is user-visible, `## Unreleased` in `apps/site/content/docs/changelog.mdx` has its line (`go-whatsapp-call-changelog`), one short sentence. `node scripts/release.ts check` passes. Don't bump the version in the PR: that happens in the release PR (`go-whatsapp-call-release`).
5. Public API, CLI or wire protocol changed? The docs in `apps/site/content/docs` are updated, the protocol reference included.
- No real phone numbers, LIDs or call keys anywhere in the diff. `testdata/private/` stays out of git.
- Visible change? You have before and after screenshots.
- No em dashes in code, comments, docs or the PR. English everywhere.

## Open it

- Draft, assigned to `zakiego`, labels picked from `gh label list`.
- Body through `--body-file`, never inline. No session links.
- Title is the main commit's subject, Conventional Commits style.

```bash
gh pr create --draft --base main --assignee zakiego --label <label> --title "<type(scope): subject>" --body-file /tmp/go-whatsapp-call-pr.md
```

Body shape (one line per paragraph, GitHub reflows them):

```md
TL;DR: <one or two sentences on what changes for someone using go-whatsapp-call>

## What changed
- <one line per logical change>

## How I checked
- <commands run and their result>
- <screenshots for visible changes>

## Changelog
<the Unreleased lines this PR adds, or "None: internal only">
```

Right after `gh pr create`, end the changelog line with the new PR's link (`([#N](https://github.com/zakiego/go-whatsapp-call/pull/N))`), commit it as `docs(changelog): link the PR` and push.

When the user asked for the PR, push and create it without showing a draft first, then send the link. Otherwise show the title and body and wait.
