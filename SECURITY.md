# Security Policy

## Reporting a vulnerability

Please report security issues privately through GitHub's private vulnerability reporting: <https://github.com/Scharkenberg/PurpleDisc/security/advisories/new>. Do not open a
public GitHub issue for a vulnerability.

Include what you found, how to reproduce it, and the affected version if you know
it. You'll get an acknowledgement, and a fix + disclosure timeline once it's
triaged. Coordinated disclosure is appreciated.

## Scope

Purple Disc logs in, decrypts and decodes everything **on your own machine** — it
processes untrusted bytes from several sources, which is where the security
attention goes:

- **Encrypted audio streams** — Deezer's CDN delivers `BF_CBC_STRIPE`-encrypted
  audio (`internal/deezer/decrypt.go`).
- **Media decoders** — MP3, FLAC and AAC (FAAD2, in C) are decoded from whatever
  the CDN, a radio station or, for podcasts, an off-Deezer host returns
  (`internal/audio`, `internal/audio/aac`).
- **LAN packets** — Purple Disc Connect discovery parses UDP packets from the
  local network (`internal/discovery`).
- **The control / web-remote API** — an opt-in HTTP/JSON server
  (`internal/control`); see its auth model in the README.

What the control API protects against, once it is open to the network:

- By default a device needs the user id of the Deezer account, which is public
  (it is in the profile link). Anyone on the network who has it can read what
  plays and control playback; changing settings or the library needs more.
- With **Require pairing**, a device also needs a session, given for a six-digit
  code that pairs one device and lasts 5 minutes; five wrong codes lock an
  address out for 15 minutes. Sessions end at sign-out, on "Forget paired
  devices" and with the app; one from the web remote's code also ends with the
  web remote, and after 12 hours.
- The API is plain HTTP. The code, the session, the token and the user id can be
  read by anyone who can read the network's traffic. Pairing does not change
  that; keep the API off on such a network.

Your **ARL** (Deezer session cookie) is stored locally and only ever sent to
deezer.com in the requests Purple Disc makes for you.

## Continuous fuzzing

Native Go fuzz harnesses live next to the code and run locally (`go test -fuzz=...`).
CI runs the decrypt fuzzers (`FuzzDecryptTrack`, `FuzzStripeChunking`) and tries the
stream-parser ones (`FuzzPlaylist`, `FuzzTS`, `FuzzMP4`, `FuzzAURecords`) via
[ClusterFuzzLite](https://google.github.io/clusterfuzzlite/) (OSS-Fuzz's engine,
self-hosted in this repo's Actions); the decoder fuzzers run locally. See
[docs/FUZZING.md](docs/FUZZING.md).
