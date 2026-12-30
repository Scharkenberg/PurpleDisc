# The iOS widget: signing and the app group

The home-screen and lock-screen player is a WidgetKit extension, `PurpleDiscWidget`
(`gui/ios/Sources/PurpleDiscWidget`, target in `gui/ios/project.yml`), embedded in the app.

## What the owner sets up once

1. **App group.** At developer.apple.com, Identifiers, App Groups, register
   `group.dev.scharkenberg.PurpleDisc`.
2. **App IDs.** Add the App Groups capability to `dev.scharkenberg.PurpleDisc` (the app) and to
   `dev.scharkenberg.PurpleDisc.Widget` (the extension; register it if it is not there), each
   with that group ticked.
3. **Signing.** Both targets sign with the same team (`DEVELOPMENT_TEAM`); with automatic
   signing Xcode makes both profiles. The entitlements files already name the group:
   `gui/ios/Resources/PurpleDisc.entitlements` and
   `gui/ios/Resources/Widget/PurpleDiscWidget.entitlements`.

Unsigned builds (the `apple` CI job, the simulator) do not need any of this; the group's
container is then absent and the widget shows the mark with "Sign in".

## How it works

- The app writes what the widget shows into the group's container (`widget/shown.json`, and the
  cover at widget size, `widget/cover.jpg`) when the track, playing or paused, the heart,
  shuffle or repeat changes (`WidgetPublisher`), and then asks WidgetKit to draw again. Nothing else reloads it.
- The timeline has one entry and the policy `.never`: the widget never asks to be drawn on a
  schedule, and it shows nothing that moves (no progress bar, no clock).
- Its buttons are App Intents conforming to `AudioPlaybackIntent` (`Sources/Shared/WidgetShared.swift`),
  which iOS runs in the app's process, starting it if needed; a cold start signs in with the
  saved session first. The extension compiles them with `WIDGET_EXTENSION` set, where their
  `perform` does nothing of its own.
- Sizes, as the Android widget's at the same shape: `systemSmall` (the cover edge to edge with
  the title, artist and Play/Pause), `systemMedium` (the cover, title, artist and heart; shuffle,
  Previous, Play/Pause, Next and repeat below), `systemLarge` (a large cover with the title,
  artist, the heart, Don't recommend and the song's radio beside it; the five controls below)
  and `accessoryRectangular` on the lock screen (the title and Play/Pause). No Live Activity:
  the system's Now Playing already has the lock screen.
- Settings: Edit Widget offers what the Android widget's settings page does (`WidgetSettingsIntent`,
  an `AppIntentConfiguration`): the text's size, four sizes, and whether the cover, the artist,
  the cover's color, the heart, Previous and Next, shuffle, repeat, Don't recommend and the
  song's radio show; the rest takes the room of what is left out. By default shuffle, repeat,
  Don't recommend and the radio are off, as on Android.
- Colors: `WidgetPalette` (`Sources/Shared`) is their one place, the app theme's values, which
  the app's wash measure and the extension's drawing both read.
