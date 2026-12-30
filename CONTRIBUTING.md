# Contributing to Purple Disc

Thanks for your interest in Purple Disc.

## Development

The engine and the terminal app are Go with cgo on every OS: the audio decoders
(MP3, FLAC, AAC) are C, and output goes through miniaudio (malgo) everywhere
except macOS, which uses oto. The native GUIs link the engine as a c-archive (or
a shared library on Windows and Android). A C compiler is needed for every
build.

```sh
go build ./...                       # build everything
go test ./...                        # run tests
go test -race ./...                  # race detector (what CI runs)
go vet ./...                         # static checks
golangci-lint run                    # lint (see .golangci.yml)
```

Build the shared engine for the native GUIs:

```sh
CGO_ENABLED=1 go build -buildmode=c-archive -o libdeezercore.a ./corelib
```

Run the TUI (needs a Deezer Premium ARL — see the README):

```sh
go run ./cmd/purpledisc
PURPLEDISC_LOG=debug go run ./cmd/purpledisc   # with debug logging to purpledisc.log
```

## Architecture

- `internal/deezer` — API client (ARL login, gw-light + REST browse, lyrics,
  charts, artist profiles) and Blowfish stream decryption.
- `internal/audio` — the player: C decoders (MP3, FLAC, AAC), seek, ReplayGain,
  gapless and crossfade, output through malgo (oto on macOS).
- `internal/queue` — shared playback queue (shuffle/repeat/history).
- `internal/ui` — Bubble Tea TUI.
- `internal/log` — leveled file logging.
- `corelib` — the `DZ*` C API consumed by the native GUIs.
- `gui/*` and `internal/control/webui` — the other nine front ends (ten with the
  terminal app): Windows (WinUI), Win32, Android phone, Android TV, iOS, macOS
  (SwiftUI), GNOME (GTK), KDE (Qt) and the web remote, plus the Linux launcher
  that picks GTK or Qt.

## Translations

Purple Disc ships in English, 简体中文, हिन्दी, Español, Français, العربية,
Русский, עברית, Shqip and Deutsch, across every client. New languages and fixes to the existing ones are
welcome — each client localizes natively (Go JSON catalogs for the TUI, an inline
dictionary for the web remote, `.lproj` on macOS/iOS, `.resw` on Windows, gettext
`.po` on GNOME, Qt `.ts` on KDE, `values-*` resources on Android). See
[`docs/TRANSLATIONS.md`](docs/TRANSLATIONS.md) for the per-client steps and how to
verify each one.

## Pull requests

- Keep the build, `go vet`, and `go test -race ./...` green.
- Match the surrounding style; add tests for new logic where practical.
- A new `DZ*` export is a `//export` comment in `corelib`; the Windows app imports it in
  `gui/windows/DeezerCore.cs`.
- Release binaries are packed with UPX at its strongest setting; see
  [`docs/UPX.md`](docs/UPX.md) before adding or changing a build or release step.
- Commits are authored by the project owner only — do not add co-author trailers.

## Scope & legality

Purple Disc is an authenticated Deezer client. Playback quality and downloads are
limited to the signed-in account's Deezer entitlements. It is not affiliated with
Deezer; contributions must not circumvent account access controls or enable
access to media that is unavailable to that account.
