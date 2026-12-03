---
name: go-whatsapp-call-changelog
description: Add a go-whatsapp-call change to the Unreleased section of the docs changelog (apps/site/content/docs/changelog.mdx). Use whenever a branch changes something a person using go-whatsapp-call would notice (a feature, a fix, a behavior or API change, a CLI flag) and before opening its PR, or when asked to "add a changelog entry", "update the changelog" or "note this in the changelog".
---

# go-whatsapp-call changelog entry

Every PR that changes what go-whatsapp-call does for the person using it adds its line to `## Unreleased` in `apps/site/content/docs/changelog.mdx`, in the same PR. The release skill (`go-whatsapp-call-release`) later moves that section under a version. Never write a version heading yourself, and never bump `package.json`.

## Does this PR need one?

Yes: features, fixes a user could hit, changed behavior or defaults, changes to the exported Go API, new or removed CLI commands and flags, docs pages.

No: refactors with no visible effect, tests, internal tooling, typo fixes in code comments, agent skills. When unsure, add it. Cutting a line at release time is cheap; finding a missing one isn't.

## How to write it

1. Open the file and find `## Unreleased`. If its body is `Nothing yet.`, replace that line.
2. Put the line under the category it belongs to, creating the heading if needed. Headings go in this order, and only these exist (`CATEGORIES` in `apps/site/lib/changelog.ts`):
   - `### Breaking`: anything the person using it has to do on upgrade (a changed exported API, a renamed flag). Always first, entries have no type.
   - `### Calls`: `call.Play`, its options and result, signaling, ringing and hang-up.
   - `### Audio`: the MLow encoder, RTP, SRTP and anything the callee hears.
   - `### Relays`: relay selection, STUN and the DataChannel transport.
   - `### CLI`: `cmd/whatsapp-call`, its commands and flags.
   - `### Docs`: the website and docs.
3. Start the line with its type: `Added: `, `Changed: ` or `Fixed: `. Inside a category, keep Added, then Changed, then Fixed. The type picks the version bump (`node scripts/release.ts suggest` reads it), so mark it honestly: a new feature marked Fixed would ship as a quiet patch.
4. One line per change, kept short. One sentence of about 15 words, two short sentences at most, and never over 30 words (the check fails past that):
   - Say what they'll notice, not how it works.
   - The why, the limits and the edge cases go in the docs page and the PR body. The PR link takes the reader there.
   - Name the surface: the page, the command, the endpoint, the setting.
   - Breaking lines end with what to do on upgrade. Several steps go in a nested list under the line.
   - A migration gets "Adds a migration."
   - Plain English, no em dashes, no bold, no marketing words (`docs/style/writing.md`).
5. End the line with its PR link: `([#123](https://github.com/zakiego/go-whatsapp-call/pull/123))`. A change that took several PRs lists them. The number only exists once the PR is open, so open the PR first (`go-whatsapp-call-pr`), then add the link and push it as a follow-up commit (`docs(changelog): link the PR`).
6. Check it parses:
   ```bash
   node scripts/release.ts check
   ```
   An Unreleased line may wait for its link until the PR is open, but a release won't be cut without it.

## Example

```md
## Unreleased

### Calls

- Fixed: `call.Play` hangs up when the callee declines from a linked device. ([#151](https://github.com/zakiego/go-whatsapp-call/pull/151))
```
