# Purple Disc for Deezer

Purple Disc is an unofficial, open-source Deezer client. It signs in with your
own Deezer account and plays your music without Deezer's apps: liked songs,
playlists, search, Flow, charts, artists, podcasts, live radio, lyrics. The streaming,
decryption and decoding all happen on your device.

There is one engine, written in Go, and nine apps built on it: a terminal app,
macOS, iOS, Android (phone and TV), Windows, Win32, GNOME, KDE, and a Linux
launcher that picks GTK or Qt for your desktop.

By Scharkenberg, based on OpenDeezer by Cycl0o0. Licensed under AGPL-3.0.

## Status

Version 4.0.0. No release has been published from this repository yet, so for
now you build the apps yourself (see [Building](#building)). The release
workflow publishes the files listed below once a `v4.0.0` tag is pushed.

## The apps

| App | Built with | Runs on | Release file |
|-----|------------|---------|--------------|
| Terminal | Go, Bubble Tea | Linux (x86_64, arm64), macOS (Apple silicon, Intel), Windows (x64) | `purpledisc-tui-<os>-<arch>` |
| macOS | SwiftUI | macOS 13 or later, universal | `PurpleDisc-macos-universal.zip` |
| iOS | SwiftUI | iOS 17 or later, iPhone and iPad | `PurpleDisc-ios-unsigned.ipa` |
| Android | Kotlin, Jetpack Compose | Android 7.0 or later, phone and Android TV | `PurpleDisc-android*.apk`, `PurpleDisc-androidtv*.apk` |
| Windows | WinUI 3, C# (.NET 11, Native AOT) | Windows 10 1809 or later, x64 with AVX2 | `PurpleDisc-<version>-windows-x64.exe` (installer), `PurpleDisc-windows-x64.zip` |
| Win32 | Go, native Win32 controls | Windows 10 or later, x86 (runs on x64 too) | `PurpleDisc-win32-x86.exe` |
| GNOME | GTK 4, libadwaita 1.5 or later | Linux x86_64, aarch64 | `PurpleDisc-gnome-<arch>.tar.gz` |
| KDE | Qt 6.4 or later, Widgets | Linux x86_64, aarch64 | `PurpleDisc-kde-<arch>.tar.gz` |
| Linux | GTK or Qt, chosen per desktop | Linux x86_64, aarch64 | `PurpleDisc-linux-<arch>.tar.gz` |

The Linux downloads are built on Ubuntu 24.04 and run on it, Debian 13 and newer systems
(the terminal app needs only glibc 2.35). Alpine, postmarketOS (Nura) and Void's musl edition
have their own downloads, `PurpleDisc-{gnome,kde,linux}-musl-<arch>.tar.gz`. Newer systems get the
newer look (Liquid Glass on macOS 26, the newer libadwaita widgets), older ones a plain equivalent.

The Android release has one APK for all CPUs plus one per ABI (armeabi-v7a,
arm64-v8a, x86, x86_64), for phones and for TV. The iOS build is unsigned:
sideload it, or open the project in Xcode and sign it with your own team.

The Windows installer needs no administrator rights: it asks for the desktop
app, the terminal app or both, installs them for the current user in
`%LOCALAPPDATA%\Programs\PurpleDisc` (the terminal app as
`purpledisc-tui.exe`, with that folder on your PATH so `purpledisc-tui` works
in any new terminal), adds a Start menu entry for each and opens the app.
*Update now* in the desktop app's Settings › About, or *Update available* in
the terminal app's menu, installs a newer release with the same choice, and
Settings › Apps removes it, asking whether to keep your settings and offline
music. The zip runs from any folder and never updates itself.

## What it does

- Browse liked songs, your playlists, albums and artists; search tracks,
  albums, artists and playlists.
- Flow, Deezer's endless personal mix, with one tap. The Windows, Android phone
  and terminal apps also offer Flow's moods.
- Charts, artist pages (top tracks, discography, related artists), track and
  artist mixes.
- Synced lyrics, timed against the audio device's output delay, with plain
  lyrics as the fallback; optionally from LRCLIB when Deezer has none. Lines in
  another script are followed by their Latin spelling, a size smaller.
- Podcasts: search shows, play episodes, resume where you stopped.
- Live radio: Deezer's radio stations for your country, by row (stations for
  you, music, talk, local, genres), and stations in search results. A station
  plays from the live edge with its LIVE label and what it plays now (from the
  stream's titles, or Deezer's for the stations it recognises); Previous and
  Next step through the stations of the row it came from; a pause disconnects
  and Play reconnects; a lost stream reconnects by itself. Its heart makes it a
  favorite station, listed first; Deezer keeps no favorite stations, so they are
  kept on the device, per account. Every form a station can send plays: MP3,
  AAC (AAC-LC, HE-AAC, HE-AAC v2) plain or with ICY titles, and HLS (packed
  audio, MPEG-TS, fragmented MP4, AES-128 encrypted or clear); of a station's
  streams the one with the best sound within your quality setting is chosen.
- Like and unlike, add to playlists, create, rename and delete playlists.
- A queue in every app: reorder, remove, play next, add to queue. *Clear queue*
  keeps the playing track and removes what follows it. When the queue ends, the
  last song's mix plays on (Autoplay, a setting); shuffle keeps one artist from
  playing twice in a row and plays songs heard in the last hour last.
- Import a playlist from a CSV file (another service's export, a spreadsheet),
  clean a playlist of duplicates and songs no longer available, and export the
  listening history to CSV (Android and Windows).
- Listening history on the device, and a Stats page opened from it: time
  listened, top 20 tracks, top 20 artists, top 10 albums, and plays by day of
  the week and hour of the day, over the last 4 weeks, 6 months, this year or
  all time.
- Private session: while it is on, nothing you play is recorded (no history,
  no listens sent to Deezer, no scrobbles, no stored searches, no Discord
  presence). It is off at every start and at sign-out. It is one step away in every
  app: Ctrl+Shift+P (Cmd+Shift+P) and the player's menu on desktops, the account
  menu's quick settings on Windows, Now Playing on phones and TV, P in the terminal.
- Android: My Deezer Month (each month's story once Deezer unlocks it), the
  notification center with new-release alerts, new releases on Home, music quizzes
  and Playlist with AI, an album's other versions, an artist's biography and
  concerts, Report a problem, the AI-music filter, Flow's genres and tuner, and Music Together groups.
  Also an alarm that wakes you to Flow or a playlist, Quick Settings tiles,
  a song shared as a picture with a QR code, "Play … on Purple Disc" from the
  Assistant, and a screensaver with the cover and the lyric line of the moment.
- Android TV: the remote's channel keys step through the queue and fast-forward
  and rewind seek; a row on the home screen; voice search; the screensaver.
- My Deezer Year, Deezer's yearly recap: Deezer's own story, opened from a banner
  on the Library (or Favorites) page, which can be closed for the year, and from the
  Stats page. Phones and TV show it with the bridge Deezer's apps give it (links open
  in the app, likes, sharing a card as a picture, its sounds); the Windows, macOS,
  GNOME and KDE apps in its web mode, as Deezer shows it on a computer; the Win32 and
  terminal apps open it in the browser, with the browser's own Deezer sign-in.
  Playback pauses while it shows.
- Filter and sort a track list (liked songs, a playlist, an album, offline
  tracks, history): the filter matches title, artist or album, ignoring case
  and accents; sorts are the list's order, title, artist, album, date added and
  length; playing from the result queues what is shown.
- Scrobbling: Last.fm through your Deezer account, ListenBrainz directly (below).
- Normal (MP3 128), High (MP3 320) and HiFi (FLAC), capped to what your plan
  allows.
- Gapless playback, crossfade, loudness normalization (ReplayGain), a 10-band
  equalizer and mono downmix.
- Sleep timer: 5, 10, 20, 30, 45 or 60 minutes, or the end of the track, with
  a fade-out.
- Output device selection (everywhere except macOS, which follows the system
  output).
- Media keys and system now-playing: MPRIS on Linux, Now Playing on macOS,
  media transport controls on Windows, the lock screen on Android and iOS.
  On Android, cars with Android Auto browse Flow, liked songs, playlists and
  recent plays, and search.
- One player at a time, like Deezer's own apps: when another player of your
  account starts a track, Purple Disc pauses. This can be turned off.
- Downloads of tracks, albums and playlists as decrypted, tagged MP3 or FLAC
  files (paid plans only), one at a time, each with its progress and a Cancel.
- Search across scripts: "ido malka" also finds עידו מלכה, and the other way
  round, in Deezer search and in every list filter (Latin, Hebrew, Arabic,
  Cyrillic, Greek).
- Recent searches: the queries you searched on the device, beside the
  account's recent picks.
- Offline: pin a track, album or playlist and its audio is kept in the
  on-device cache; in offline mode the apps play only what is pinned or
  cached and send nothing to Deezer. (All apps except the terminal.)
- Smart downloads: keep your newest 50, 100, 250 or 500 liked tracks offline,
  updated when you like or unlike a track (on phones, only on Wi-Fi unless you
  allow any network).
- Exclusive mode on Windows: the output device is opened for Purple Disc alone,
  bypassing the system mixer and volume; when another app holds it, the track
  plays shared.
- Purple Disc Connect: find your other Purple Disc devices on the network and
  play on them, and a phone remote served as a web page.
- An update check against this repository's releases: it reads GitHub's
  releases API only. Windows and the terminal app install an update when you
  ask (see above); the other apps open the release page or leave it to your
  store or package manager.
- Colors from the cover: headers and the player take the playing or shown
  cover's color, only as far as their text stays readable (4.5:1).
- The same keys in every app with a keyboard: Ctrl+L (Cmd+L on macOS) likes the
  playing track, Ctrl+Shift+L (Cmd+Shift+L) shows its lyrics and Ctrl+Shift+P
  (Cmd+Shift+P) turns the private session on or off.
- Platform extras: on Android, launcher shortcuts, a home-screen player widget
  and the system output switcher; on Windows and in the Win32 app, Previous,
  Play/Pause and Next under the taskbar thumbnail and download progress on the
  taskbar button, and on Windows a notification when a download ends, Share and
  Windows' accent color as an option; on macOS a Dock menu and Share; on iOS App
  Shortcuts, playlists in Spotlight and Share; on GNOME and KDE drag-and-drop in
  the queue, and on KDE download progress on the task manager entry and an
  optional track notification.

Charts by genre, "Go to album" and playback speed for podcast episodes are in
every app.

### Free and paid accounts

A free Deezer account works. It plays full tracks at 128 kbps, with none of the
audio ads Deezer's own apps play on the free plan. Purple Disc reports plays to
Deezer the way Deezer's web player does, so artists are credited; free
accounts get a setting to turn that off, at your own risk. A paid plan adds
320 kbps (Premium) or FLAC (HiFi) and downloads. When a track has no full
version available to your account, Purple Disc plays Deezer's 30-second
preview and marks it as such.

## Signing in

The desktop and mobile apps sign in through Deezer's own login page in an
embedded web view and keep the session cookie (the ARL) on the device. Each of
them also lets you paste an ARL by hand.

The terminal app reads the ARL from the `DEEZER_ARL` environment variable or
from `arl.txt` in its settings folder:

```sh
purpledisc -save-arl -             # paste the ARL (not echoed); writes arl.txt, readable only by you
purpledisc
```

The ARL is the `arl` cookie of a signed-in deezer.com session. It gives full
access to your account, so treat it like a password. It is only ever sent to
Deezer.

## Languages

English, Chinese (Simplified), Hindi, Spanish, French, Arabic, Russian, Hebrew,
Albanian and German, in every app and in the phone remote. The apps follow the system language and
fall back to English for anything missing. The Windows and terminal apps also
have a language setting; on Android 13 and later you can pick a language per
app in the system settings. Arabic and Hebrew switch the layout to right-to-left.

Adding or fixing a translation is described in
[docs/TRANSLATIONS.md](docs/TRANSLATIONS.md).

## The terminal app

It needs a terminal with 256 colors or true color for cover art; everything
else works anywhere.

| Key | Action | Key | Action |
|-----|--------|-----|--------|
| space | play / pause | e / E | add to queue / play next |
| n / p | next / previous track | f | like / unlike |
| ← / → | seek 10 s | a | add to a playlist |
| + / - | volume | b | go to album |
| z | shuffle | D | download (paid plans) |
| r | repeat: off, all, one | N R X | new, rename, delete playlist |
| s | stop | c | now playing |
| T | sleep timer | u | queue (x J K: remove, move) |
| m | start a radio | l | lyrics |
| w | say position and state | ? | help |
| ↑ ↓ j k | move | , | settings |
| g / G | top / bottom | i | about |
| enter | play or open | q | quit |
| / | search Deezer | esc | back |
| ctrl+f | filter the list | o | sort the list |
| P | private session | C | clear the queue (in the queue) |

The home screen lists Liked Songs, My playlists, Flow, Flow moods, Charts,
Podcasts, Live radio, Search, Stats, Connect, Web remote and Settings. From 100
columns wide, a side panel shows the cover and what plays next, or your recent
listening when nothing plays.

The terminal app runs on the same engine as the other apps: its queue, favorites,
radio, history, play reporting, control API and Connect are the engine's. On a
station, the keys a station cannot use (lyrics, download, shuffle, repeat, seek, a
radio) say so in one line. `purpledisc -licenses` prints the licenses of the code
built into it.

Settings holds audio quality, ReplayGain, the equalizer and its preset, mono,
crossfade, gapless, the output device, the stream cache, the color theme
(deezer, ocean, sunset, mono, matrix), language, screen reader mode, play
reporting (free accounts) and Sign out device. Signing out asks first, then
deletes the saved ARL and quits. On Windows the desktop app reads the same
file, so it is signed out too.

Screen reader mode is for Narrator, NVDA and braille displays. Instead of the
full screen it shows two short lines: where you are and what is selected, then
what just happened. Nothing on it changes by itself, so the screen reader only
speaks when something does. It turns on by itself when Windows reports a
screen reader, with `-screen-reader`, or in Settings. Press `w` to hear the
position, state and playback modes.

## Purple Disc Connect and remote control

Each app can serve a small HTTP API that other Purple Disc apps, the phone
remote and scripts use to control playback. It is off unless you turn it on,
in the app's settings or here:

```sh
PURPLEDISC_CONTROL=1        # this computer only (127.0.0.1:7654)
PURPLEDISC_CONTROL=:7654    # the local network
# or put the same value in control.txt in the settings folder
```

On the network, a controller has to be signed in to the same Deezer account
(it sends its user id in `X-PurpleDisc-Account`), or send the token from
`PURPLEDISC_CONTROL_TOKEN` / `control-token.txt` in `X-PurpleDisc-Token`. The
server refuses to start on a network address without one of the two. Changes
must be `POST` requests, and requests carrying a browser `Origin` header are
refused, so a web page can't drive your player. The account check is only as
private as a Deezer user id, which is in your profile's public link: anyone on
the network who has it can control playback. On a network you don't trust, turn
on "Require pairing" (or set `PURPLEDISC_CONTROL_REQUIRE_PAIRING=1`): another
device then needs a six-digit code once, from "Pair a device" in the settings
of the app it wants to control. It stays paired until you sign out, choose
"Forget paired devices" or close that app. A token works too.

| Method | Path |
|--------|------|
| GET | `/whoami` (no auth; account name only), `/status`, `/events` (server-sent events), `/playlists`, `/search?q=`, `/history/recent` |
| POST | `/playpause`, `/next`, `/prev`, `/stop`, `/restart`, `/repeat`, `/shuffle`, `/seek?ms=`, `/volume?v=`, `/sleep` |
| POST | `/play/track`, `/play/playlist`, `/play/album`, `/play/station`, `/play/mix/track`, `/play/mix/artist` |
| POST | `/queue/add`, `/queue/set`, `/queue/jump`, `/queue/remove`, `/queue/move`, `/queue/clear` |
| GET, POST | `/eq` |

While a radio station plays, `/status` says so: `"kind": "live"`, `"live": true`,
`"canSeek": false` (true for anything else), `"reconnecting": true` while the
stream connects again, a `durationMs` of 0, and the track's `title` and `artist`
are what the station plays now with its name as the `album`. `"kind"` is
`"track"` or `"episode"` otherwise. `/like` on a station adds it to the favorite
stations.

**Finding devices.** Apps find each other by UDP multicast with a broadcast
fallback. Networks that don't carry multicast, like Tailscale or other VPN
meshes, need the peers listed by hand, one `host[:port]` per line in
`connect-peers.txt` in the settings folder, or in `PURPLEDISC_CONNECT_PEERS`
(comma-separated). The port defaults to 7654. When you play on another device,
the controlling app sends it one track at a time and checks its status every
second.

**Phone remote.** Turn on the web remote in an app's settings. It shows an
address and a QR code for `http://<computer>:7654/remote` and a six-digit code
to pair the phone. The page has play and pause, next and previous, seek,
volume, shuffle and repeat, the queue, the equalizer and the sleep timer.

**MCP server.** `purpledisc-mcp` exposes the same API to AI agents over the
[Model Context Protocol](https://modelcontextprotocol.io). Build it with
`go build ./cmd/purpledisc-mcp` (or `make build`), turn on the API, and add it
to your MCP client:

```json
{
  "mcpServers": {
    "purpledisc": {
      "command": "/path/to/purpledisc-mcp",
      "env": {
        "PURPLEDISC_CONTROL_URL": "http://127.0.0.1:7654",
        "PURPLEDISC_CONTROL_TOKEN": "your-token-if-you-set-one"
      }
    }
  }
}
```

`PURPLEDISC_CONTROL_ACCOUNT` can stand in for the token. The server has 31
tools: status and transport (`get_status`, `play_pause`, `next`, `prev`,
`stop`, `restart`, `cycle_repeat`, `set_repeat`, `toggle_shuffle`,
`set_shuffle`, `set_volume`, `seek`), playing (`play_track`, `play_playlist`,
`play_album`, `play_mix_track`, `play_mix_artist`), the queue (`queue_add`,
`queue_jump`, `queue_remove`, `queue_move`), library (`search`,
`list_playlists`, `history_recent`), the sleep timer (`set_sleep_timer`,
`cancel_sleep_timer`), devices (`whoami`, `list_devices`, `select_device`) and
the equalizer (`get_eq`, `set_eq`).

`/status` carries `"private": true` during a private session, and the web remote
shows its mark. `/queue/clear` keeps the playing track and removes what follows.

## Scrobbling

- **Last.fm** is Deezer's: connect Last.fm in your Deezer account
  (Settings › Scrobbling › *Open Deezer settings* opens the page), and Deezer
  scrobbles what you play in Purple Disc from the listens the app reports.
- **ListenBrainz** takes the user token from your ListenBrainz settings page. A
  track (not a station or an episode) is sent as now playing when it starts and
  scrobbled once it has played for half its length or 4 minutes, if it is longer
  than 30 s. A send that fails is kept, up to 500 in the account file, and goes
  out with the next send that works. The session is kept where each app keeps
  the ARL: `scrobble.json` in the settings folder on desktops, the encrypted
  preferences on Android, the Keychain on iOS.

A private session sends nothing.

## Discord Rich Presence

Off unless you give it a Discord application id, from the
[Discord Developer Portal](https://discord.com/developers/applications). Put it
in `discord-app-id.txt` in the settings folder (or, for the terminal app, in
`PURPLEDISC_DISCORD_APP_ID`). An art asset named `purpledisc` is used if the
application has one. While Discord runs, your profile shows "Listening to"
with the track and its progress; without Discord nothing happens.

## Files and folders

| | Linux | macOS | Windows |
|---|---|---|---|
| Settings (`arl.txt`, `playback.json`, `control.txt`, `accounts/<id>.json`, `history/<id>.jsonl`, `scrobble.json`, the log) | `~/.config/purpledisc` | `~/Library/Application Support/purpledisc` | `%APPDATA%\purpledisc` |
| Cache (stream files, offline pins) | `~/.cache/purpledisc` | `~/Library/Caches/purpledisc` | `%LOCALAPPDATA%\purpledisc` |

Downloads go to `PURPLEDISC_DOWNLOAD_DIR`, else the folder in
`download-dir.txt`, else `~/Music/PurpleDisc` (or `~/Downloads/PurpleDisc`).
The log is `purpledisc.log` in the settings folder; `PURPLEDISC_LOG` sets its
level. Android and iOS keep everything inside the app.

## How playback works

```
ARL → sign-in (Deezer's web gateway) → browse: gateway + public REST API
    → track → encrypted CDN stream (MP3 128 / 320 or FLAC)
    → written to a file on disk as it arrives, still encrypted
    → read back through a Blowfish decryptor (64 KiB in memory at a time)
    → MP3 or FLAC decoder → audio output
```

The decoders are minimp3, dr_flac and FAAD2 (AAC, HE-AAC and HE-AAC v2, for radio
stations and M4A episodes); every build has cgo, which they need. Audio goes out
through miniaudio (malgo) on Linux and Windows and through oto on macOS. Podcast
episodes are not encrypted and are not kept in the cache. A radio station's
stream (MP3 or AAC, plain or HLS) goes through a buffer of 256 KB instead of a file
(nothing is kept), with its ICY titles taken out of it; a dropped connection
reconnects after 1, 2, 4, 8, 16 and then every 30 s until it is back or you
stop it; only a station that answers 4xx (gone, refused) ends with an error.

Third-party code in the apps: minimp3 (CC0), dr_flac (public domain or MIT-0), FAAD2 2.12.0
(GPL-2.0-or-later; *Code from FAAD2 is copyright (c) Nero AG, www.nero.com*) over FAAC 3.0.1's
decoder and resampler (LGPL-2.1-or-later), all in `internal/audio/cdec` with their licenses;
Inter (OFL-1.1).

The code:

- `internal/deezer`: sign-in, browsing, library edits, stream URLs, decryption,
  downloads.
- `internal/audio`: stream files, decoders, the player (seek, gapless,
  crossfade, ReplayGain, equalizer, output devices).
- `internal/engine`: everything the apps share (queue, offline, Connect,
  history, settings, what a row can do); `corelib` exports it as a C library for
  the desktop apps, and `mobile` as a gomobile library (`pdmobile`) for Android
  and iOS. Both only marshal: every rule is the engine's.
- `internal/accountdata`: what an account keeps on this device only (favorite
  stations, typed searches), one file per account.
- `internal/control`, `internal/discovery`: the control API and device
  discovery.
- `internal/ui` and `cmd/purpledisc`: the terminal app, a host of the engine.
- `sdk/`: the public Go packages (below).

## Use it as a Go library

```sh
go get github.com/Scharkenberg/PurpleDisc/v4
```

```go
import dz "github.com/Scharkenberg/PurpleDisc/v4/sdk/deezer"

client := dz.New(os.Getenv("DEEZER_ARL"))
if err := client.Login(); err != nil {
	log.Fatal(err)
}
client.SetQuality(dz.QualityHigh)

plan, err := client.PrepareStream("3135556") // resolve the track and its key
if err != nil {
	log.Fatal(err)
}
f, _ := os.Create("track.mp3")
defer f.Close()
if err := dz.DownloadTrack(plan, f); err != nil { // fetch, decrypt, write
	log.Fatal(err)
}
```

The packages are `sdk/deezer` (API, streams, downloads), `sdk/connect`
(discover and drive other devices, or host one), `sdk/control` (host or drive
the control API and phone remote) and `sdk/player` (playback in your own
program; needs cgo). There are runnable examples in [examples/](examples) and
more in [sdk/README.md](sdk/README.md).

## Building

Everything needs Go 1.27 or later. The engine uses cgo, so you also need a C
compiler: on Linux, gcc and `libasound2-dev`; on Windows, Visual Studio's
clang or MinGW-w64. Each app's README in `gui/<app>/` has the details.

**Terminal app**

```sh
make build                          # ./purpledisc and ./purpledisc-mcp
# or: go build -o purpledisc ./cmd/purpledisc
```

**macOS** (macOS 26.6 or later, Xcode 27)

```sh
cd gui/macos && make app            # gui/macos/PurpleDisc.app
```

**Linux** (GTK 4, libadwaita, json-glib, WebKitGTK 6, libsoup 3, Qt 6 with
WebEngine, ALSA, meson, ninja, cmake)

```sh
cd gui/linux && ./build.sh          # dist/linux/purpledisc, picks GTK or Qt
cd gui/gnome && ./build.sh          # ./purpledisc-gnome
cd gui/kde   && ./build.sh          # ./purpledisc-kde
```

On Alpine, `packaging/alpine/build.sh` installs what they need, builds all three and starts each
once; `docker run --rm -v "$PWD:/src" -w /src alpine packaging/alpine/build.sh` does it anywhere.

**Windows** (.NET 11 SDK, Windows App SDK 2.7)

```powershell
cd gui\windows; .\build.ps1
# bin\Release\net11.0-windows10.0.26100.0\win-x64\publish\PurpleDisc.exe
.\build.ps1 -Installer             # also dist\PurpleDisc-<version>-windows-x64.exe and the terminal app
```

The installer also holds the terminal app, packed with
[UPX](https://upx.github.io): put `upx.exe` on PATH or set `UPX_EXE` to its path.

**Windows Win32** (Go 1.27+, Visual Studio C++ Clang and x86 MSVC libraries)

```powershell
gui\win32\build.ps1            # builds dist\PurpleDisc-win32-x86.exe
```

This standalone 32-bit app uses the same Go engine and settings as the other
apps. Its minimum window size is 480×400. It requires Windows 10 or later; the
32-bit target does not support XP. It is not UPX-packed: a packed exe unpacks
itself into private memory (about 47 MB idle instead of 5 MB).

**Android** (JDK 21, Android SDK platform 37.2 with build-tools 37.0.0, NDK r30)

```sh
cd gui/android && ./build.sh        # debug APKs for phone and TV in app/build/outputs/apk/
```

On Windows, `gui\android\release.ps1 -Abi x86_64,arm64-v8a` builds signed
release APKs into `dist/`.

**iOS** (Xcode 27, xcodegen; `gui/ios/build.sh` builds for the simulator)

**On GitHub**, each app has a workflow in [.github/workflows/](.github/workflows) that builds
its release files as artifacts, started from the Actions tab: `build-tui`, `build-windows`,
`build-win32`, `build-installer` (the Windows installer), `build-android`, `build-android-tv`,
`build-gnome`, `build-kde`, `build-linux`, `build-musl` (the three for Alpine and other musl
systems), `build-macos` and `build-ios`. `build-all` runs them
all, and `release` publishes what `build-all` made when a version tag is pushed. The macOS and
iOS apps are built only there, and an app that did not change since its last build is not built
again: that build is used. When GitHub has no free Mac for `build-macos` or `build-ios`,
`restart-apple-builds` starts it again, up to 12 times.

The packaging recipes (Homebrew, AUR, Scoop, Snap, Flatpak, WinGet, F-Droid,
Obtainium) are in [packaging/](packaging); [packaging/README.md](packaging/README.md)
says where each one stands. Their checksums are filled in when a release is
made.

## Questions

**Why does it need my ARL instead of an API key?**
Deezer's public API only plays 30-second previews. Full tracks need a signed-in
session, which is what the ARL is.

**Is it legal? Can my account be banned?**
It reaches Deezer in a way Deezer doesn't offer to third-party apps, which
almost certainly breaks their terms. It only plays what your own account can
already play. Use it for yourself, with your own account, at your own risk.

**Does it collect anything?**
No. The apps talk to Deezer, to GitHub for the update check, and, only if
you turn them on, to Discord, to LRCLIB (lyrics Deezer has none for) and to
ListenBrainz (scrobbling). [PRIVACY.md](PRIVACY.md) lists what each receives
and what is stored on the device.

**Is it affiliated with Deezer?**
No.
