# Security policy

go-whatsapp-call holds a WhatsApp session's call keys and talks to WhatsApp's relays, so anything that leaks a key, lets someone else into a call or runs code through crafted input matters. Thanks for looking.

## Reporting a vulnerability

Please don't open a public issue. Report it privately through GitHub: go to the [Security tab](https://github.com/zakiego/go-whatsapp-call/security/advisories/new) and choose "Report a vulnerability". Only the maintainer sees the report.

Include what you found, how to reproduce it, and what an attacker could do with it. A proof of concept helps but isn't required. Add the go-whatsapp-call version from your `go.mod`, or the commit you built from.

Test with your own WhatsApp accounts and your own numbers, not someone else's.

You'll get a reply within 7 days. Once a fix ships, the advisory is published with credit to you, unless you'd rather stay anonymous.

## Supported versions

Only the latest release gets security fixes. Until the first release is tagged, that's the latest commit on `main`.

## Scope

In scope:

- Leaking the call key, the derived SRTP keys or the relay credentials from the offer ack, through logs, errors or the network
- A crafted stanza, relay packet or STUN message that crashes the library or makes it read or write out of bounds
- Media going to an address the offer ack didn't list
- The CLI writing outside its session database, `qr.png` and the temporary mp3 it writes for `-text`, or leaking the ElevenLabs key it reads from `-elevenlabs-key-file`

Out of scope:

- WhatsApp banning or limiting a number that places calls. Calling isn't part of any official WhatsApp API, and the README says so.
- Bugs in whatsmeow, pion, wazero or ffmpeg. Report those to their projects.
- Anything that needs read access to the whatsmeow session database already. Whoever holds that file holds the WhatsApp session.
- The marketing site and docs, unless they expose something sensitive.

## How go-whatsapp-call protects data

- Each call gets a fresh random 32-byte call key, sent to the callee's devices only inside Signal-encrypted `<enc>` nodes.
- Media is encrypted end to end with keys derived from that call key, the way WhatsApp's own clients do it. The relays only see ciphertext.
- The library keeps nothing on disk. The whatsmeow session lives wherever your code stores it (the CLI uses `whatsapp-call.db` in the working directory).
- The callee's audio is received but never decoded or stored.
