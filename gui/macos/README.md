# Purple Disc (macOS)

Native SwiftUI front-end for Purple Disc — an Apple-Music-style interface with a
Deezer-purple theme. The whole engine (login, browse, Blowfish decrypt, MP3
decode, playback) is the Go core compiled to a C static archive
(`Clib/libdeezercore.a`) and linked in-process; the Swift layer is UI only.

## Look

- **Liquid Glass (macOS 26):** the floating player bar, play button, hero
  Play/Shuffle buttons and search field are Liquid Glass;
  the play button is interactive tinted glass and the bar morphs inside a
  `GlassEffectContainer`. Hero artwork bleeds under the glass toolbar via
  `.backgroundExtensionEffect()`. macOS 13 to 15 draw materials and bordered buttons instead:
  whatever needs macOS 14 or later goes through `Fallbacks.swift`, never straight from a view.
- **Theme:** Deezer "Electric Violet" `#A238FF` accent on a deep purple-black
  `#14041E`, defined in `Palette.swift`.
- **Layout:** source-list sidebar (Search / Library) with a pinned account row,
  hero headers on playlists & liked songs (artwork + Play/Shuffle), numbered
  track rows with hover-to-play and a now-playing tint, an album-art library
  grid, and a floating Apple-Music-style player bar (transport · now-playing
  scrubber · volume).

## Build & run

```sh
cd gui/macos
make run          # builds the Go archive + app bundle, then opens PurpleDisc.app
```

Targets: `make corelib` (Go → `Clib/libdeezercore.a`), `make build`
(`swift build -c release`), `make app` (assemble and sign `PurpleDisc.app`; ad hoc unless
`SIGN_ID` names a Developer ID), `make run`.

The app runs on macOS 13 and later. It uses the macOS 27 SDK, so only Xcode 27 or later builds
it, which needs macOS 26.6 or later; `Fallbacks.swift` holds what older systems get instead.
Building also needs Go 1.27+. The sign-in (ARL) is kept
by the engine in `~/Library/Application Support/purpledisc/`, the same file the terminal app
reads on a Mac (`$DEEZER_ARL` overrides it); an older `~/.config/purpledisc` is moved there once.

## Architecture

```
Sources/PurpleDisc/
  App.swift                 sidebar, detail routing, hero header, track table, grid
  AppState.swift            @MainActor store; polls the engine; queue, shuffle, repeat
  Bridge.swift              the Swift wrapper over the C API (DZ* functions)
  Models.swift              Codable wire models (match corelib's JSON)
  PlayerBar.swift           floating transport bar
  HomeView.swift            Home: shelves, pins, Flow
  ChartsView.swift          charts by genre
  PodcastsView.swift        shows and episodes
  RadioView.swift           live stations
  RecentlyPlayedView.swift  history and stats
  QueueView.swift           the queue
  LyricsArtistViews.swift   lyrics and artist pages
  AddToPlaylistSheet.swift  add to a playlist
  DevicePickerView.swift    Connect devices
  Discover.swift            notifications, months, quizzes, Music Together
  Recap.swift, RecapDeck.swift  My Deezer Year and Month, channels
  Settings.swift            settings
  DeezerLogin.swift         web sign-in
  MediaCenter.swift         Now Playing and media keys
  DockMenu.swift, Tray.swift  Dock menu and menu bar item
  Covers.swift              cover cache
  Palette.swift, Font+Inter.swift, L.swift  colors, Inter, strings
  Fallbacks.swift           newer macOS calls and what older systems get instead
Clib/                       module map + the generated libdeezercore.{a,h}
```

The C API is defined in `../../corelib/deezercore.go`
(`go build -buildmode=c-archive`).
