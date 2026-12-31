# Changelog

All notable changes to Purple Disc are documented here. The format follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/) and the project aims to
follow [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [4.0.0]

### Added
- **iOS 27 and macOS 27**: both apps are built with the new systems' own features, and older ones (iOS 17, macOS 13 and later) keep what they had.
  - The lock screen, Control Center and connected accessories show the player through the new Now Playing framework: the heart, shuffle and repeat, an episode's speed and its 15 seconds back and 30 forward, the cover at the size each asks for. On the Mac, shuffle, repeat and the heart are new there.
  - iOS: Siri finds songs, albums, artists and playlists on Deezer, plays or queues them, likes them and adds them to a playlist.
  - Rows are dragged to another place at any time: the queue and your own playlists on iOS, your own playlists on the Mac (before, only by *Move up* and *Move down*, which stay).
  - An artist's top tracks swipe as a list's do; on the Mac track rows swipe on the trackpad (like, add to queue).
  - iOS: the lyrics show beside the player on a wide screen (every version; from iOS 27.1 the system arranges the two, around a foldable iPhone's hinge too), Search stands apart in the tab bar, and an album's or playlist's page has one menu instead of two, with the heart always in reach.
  - The recap's pictures are kept across openings.
- **Pairing** in every app: with *Require pairing* on, another device needs a six-digit code once before it controls this one, and the app that wants to control it asks for the code. *Pair a device* shows the code and the devices paired now; *Forget paired devices* ends them all.
- **A listening history for each account** and each Family profile, in its own file. The history so far goes to the first account that signs in.
- **Autoplay** in every app: when a queue ends with repeat off, the last song's mix plays on (Settings › Playback, on by default).
- **Smarter shuffle** in every app: one artist rarely plays twice in a row, and songs heard in the last hour come at the end of the cycle.
- **Import a playlist** from a CSV file (another service's export or a spreadsheet), matched by Deezer id, ISRC, then artist and title, with a list of what was not found, in every app (Android TV has no file picker).
- **Clean up a playlist**: later copies of a song already in it and songs Deezer no longer streams, removed in one go, in every app.
- **Download sizes**: the Downloads page shows each album's or playlist's size, and on Android the total against the space left, with a warning under 1 GB; every app.
- **Export your listening history** to a CSV file from Stats, in every app (Android TV has no file picker; the terminal and Win32 apps write it to the download folder).
- **Share as picture** on Android: the song's cover on its own colour, title, artist and a QR code to it.
- **Voice**: "Play … on Purple Disc" from the Assistant on phones and Android TV; a voice search button on the TV's Search page.
- **Android TV**: the remote's channel keys step through the queue and its fast-forward and rewind keys seek 10 s; a Purple Disc row on the home screen with Flow, your playlists and your last songs.
- **Screensaver** on Android TV and on a charging phone: the song's cover, title and the lyric line of the moment, moving once a minute.
- **Alarm** on Android: wake up to Flow or a playlist at a time and on chosen days, fading in over 30 s.
- **Quick Settings tiles** on Android: play/pause with the playing song, and the private session.
- **Lyrics in Latin letters**: in every app, a lyrics line in another script, from Deezer or LRCLIB, synced or plain, is followed by its Latin spelling in a smaller size (italics in the terminal app). Russian, Ukrainian and the other Cyrillic languages, Greek, Korean and Japanese kana are spelled by the engine itself, the same everywhere; Chinese (in pinyin), Arabic, Hebrew, the Indic scripts, Thai and the rest by the system's ICU (Windows 10 1903 and later, Linux with libicu, macOS, iOS, Android 10 and later). Japanese kanji stay as they are, since they cannot be read without a dictionary.
- **Android TV, polished for the remote**: Search opens without the keyboard (OK on the field brings it up, at the top, with the keyboard's Search running the query); the pages shared with the phone (albums, playlists, artists, History, Now Playing, the library lists, Settings) drop their back arrow and empty top band, so a page opens on its content with Play and Shuffle in view; Now Playing opens on Play/Pause; the phone's buttons grow and wear a white ring when focused, as the TV's own cards do; own playlists lose the redundant heart over their covers.
- **Lists remember their sort** in every app, across restarts.
- **When you liked a song**: in a track's details on Liked songs (the sheet on Android, the tooltip on Windows, the status line in the Windows classic and terminal apps), never as a column.
- **My Deezer recaps** in one place on every app: the year, Deezer's channel for the year, and the months.
- **Terminal app**: grouped settings with a one-line note on the selected one; the other lyrics source, one player at a time, explicit content, offline mode, download folder, clear search history and clear cache; `B` opens the track's artist; "Playing in another player" when another player of the account takes over.
- **Windows classic app**: the same new settings in the App menu, and Sort in a list's right-click menu.

- **My Deezer Year at any window size**: slides reflow for the room they have (type a step down, smaller pictures, cards stacked, scrolling when tall) instead of shrinking, so they stay readable at the smallest window.
- **The terminal app on Bubble Tea, Bubbles and Lip Gloss v2.**
- **Deezer's channels, native**: the year's "your channel" card opens the channel in the app, section by section, with Show all; the same page works for any Deezer channel link.
- **My Deezer Year and My Deezer Month, native** in every app: no web view any more. The year is a deck drawn from Deezer's own cards (texts, covers, top lists, your listening calendar, figures, genres) that moves on by itself, with Pause, Mute, Next and Previous (buttons, a tap or click on either half, swipe, arrow keys, the D-pad) and each card's music as its 30-second preview; Share hands on Deezer's message and link. The month is one page of every section Deezer has data for (listening time against last month or the average listener, top artists, tracks and genres, new artists, when you listen, new or familiar, your place among fans, genres over the year, women artists, moods, the month's playlist), written in the app's ten languages. When either cannot be read, "Open on deezer.com" shows it there. Deezer's texts now also come in the app's language.
- **Lyrics from another source** in every app (Settings, off by default): when Deezer has no lyrics for a track, or the account's plan has none, they come from LRCLIB, marked as such. Lyrics pages tell apart no lyrics, none in your plan, no connection and a server error, and offer Retry when it can help.
- **The queue lives in the engine** on Windows, Android, Win32 and the terminal app: Play next and Add to queue keep their order, the queue and its place are kept per account across restarts (the queue the Windows or Android app kept itself before this release is taken over at the first sign-in, shuffle order and position included), and the next track is preloaded whatever the app.
- **Android, from Deezer's app:** My Deezer Month (each month's story once Deezer unlocks it, a Library banner for a new one); the notification center (a bell with a badge on Home, and a phone notification for new releases a few times a day); new releases of the artists you follow on Home; the music quizzes (also on any playlist) and Playlist with AI, as Deezer's own pages; an album's other versions; an artist's biography and concerts; Report a problem on a track; the AI-music filter in Settings; Flow's genre Flows and its tuner (each Flow's genres on or off); Music Together (groups with friends: a group mix once a friend joins, the group playlist, an invite link, join by link, leave). The engine offers them to every app (`MonthRecaps`, `ReadNotifications`, `WebPage`, `NewReleases`, `AlbumVersions`, `ArtistAbout`, `ReportTrack`, `SetAIFilter`, `FlowTuning`).
- **The same in every app:** Windows (WinUI and Win32), macOS, iOS, GNOME, KDE, the terminal app and Android TV have My Deezer Month, the notification center, new releases, the music quizzes and Playlist with AI, an album's other versions, an artist's biography and concerts, Report a problem, the AI-music filter, Flow's genre Flows and tuner, and Music Together (corelib `DZWebFrameJSON` and the `DZ…` calls beside it; the desktops show Deezer's pages in a frame on the page's own host, Win32 and the terminal app in the browser).
- **Materials everywhere:** the WinUI player bar is acrylic under the cover's wash, cards carry a rim lit from above, album and playlist pages sit on their blurred, grained cover; Win32's now-playing band is a glass plate (sheen, lit edge, grain); macOS and iOS use their glass and materials on the new cards and banners; GNOME and KDE give the player bar, popovers, dialogs and cards a grain, a sheen and a lit edge.
- **Android materials:** the mini player, the sheets and Now Playing's cards are glass (a fine grain, a sheen and a lit rim); cover gradients and washed headers carry the grain.
- **Sign out** in the settings of the macOS, GNOME and KDE apps, as on Windows: the session ends (`DZLogout`), the saved session and the sign-in page's cookies go, and the sign-in shows.
- **`purpledisc -save-arl -`** reads the ARL from standard input (unechoed in a terminal), so it stays off the command line.
- **Hebrew, Albanian and German** in every app, the installer and the web remote; Hebrew lays the apps out right to left.
- **Text that fits in every language**: the Windows app's pane opens as wide as its longest label, settings cards put their control under the text when both do not fit, the account flyout grows with its content, and a cut label scrolls or shows its full text in a tooltip; the Win32 app sizes its buttons from their text; Android, the terminal app, GNOME and KDE end cut labels in "…" or show them in full on hover.
- **The app icon at every size**: the Win32 app's title bar and small taskbar use the icon drawn for that size, Linux installs the whole icon-theme set, and macOS has its 16 and 32 px icons.
- **German in Deezer's own words**, and liked songs named apart from Favorites in French, Arabic and Hebrew as in English.
- **Faster and lighter**: pinning music for offline use no longer redoes the whole library per track, the stats page reads the history once, list filters, queue restore and covers leave the Windows UI thread, the Android queue is built off the main thread, and on macOS and iOS the playing position redraws only what shows it.
- **Charts by genre, Go to album and episode speed** in the Win32, macOS, iOS, GNOME and KDE apps (genre charts and Go to album were in the Windows, Android and terminal apps; speed in the Windows, Win32 and Android apps); the terminal app gains Episode speed in Settings and the Win32 app Go to artist.
- **My Deezer Year**, Deezer's yearly recap, in every app: Deezer's own story (Pipe's `webviewUrls.story` for campaign `mdy`), opened from a Library banner that can be closed for the year and from the Stats page. Android, Android TV and iOS give it the bridge Deezer's apps give it (close, links into the app, likes, sharing a link or a picture, its sounds, haptics, loading state); Windows, macOS, GNOME and KDE show its web mode in their web view, framed as Deezer frames it, so its close button, links, likes and sounds work; Win32 and the terminal app open it in the browser. The session reaches the page as Deezer's `arl` cookie; playback pauses while it shows and resumes after.
- **Private session** in every app (Settings, the player's menu, Ctrl+Shift+P on desktops, the account flyout on Windows, Now Playing on phones and TV, a mark in the player, `private` in `/status`, the mark on the web remote): while it is on, no listen goes to Deezer and nothing is written to history, stored searches, scrobbles or Discord. Off at every start and at sign-out.
- **Stats**, opened from History in every app: time listened, top 20 tracks, top 20 artists, top 10 albums, plays by weekday and by hour, over 4 weeks, 6 months, this year or all time, from one pass over the history file (the engine's `Stats`; it replaces the old tops call).
- **Filter and sort a track list** (liked songs, a playlist, an album, offline tracks, history) in every app: the filter ignores case and accents; sorts are the list's order, title, artist, album, date added (Deezer's `DATE_ADD`/`DATE_FAVORITE`) and length; playing queues what is shown. Ctrl+F (Cmd+F on macOS) focuses it.
- **Smart downloads**: *Keep my newest liked tracks offline* (Off, 50, 100, 250, 500) keeps one offline collection, *Liked tracks (smart)*, in step with your likes; on phones only on Wi-Fi unless allowed on any network.
- **Exclusive mode** in the Windows and Win32 apps: the output device opened in WASAPI exclusive mode; the track plays shared when another app holds it, the format panel says which, and the device is released on pause.
- **Scrobbling** to ListenBrainz (a user token) in every app: now playing, scrobbles at half the track or 4 minutes, failed sends kept (up to 500) and sent later. Last.fm is Deezer's: the account's own Last.fm connection scrobbles what plays in Purple Disc, and Settings › Scrobbling opens the Deezer page where it is set up.
- **Search across scripts**: a name typed in Latin also finds it in Hebrew, Arabic, Cyrillic or Greek, and the other way round, in Deezer search (one guessed spelling per script the account listens in, sent beside the search) and in every list filter.
- **Live radio** in every app and the web remote: Deezer's stations for your country by row, stations in search, favorite stations (kept on the device, as Deezer keeps none) listed first. A station plays from the live edge with a LIVE label and what it plays now; Previous and Next step through its row; pause disconnects, Play reconnects, and a dropped stream reconnects by itself (1 s to 30 s apart). No seek, shuffle or repeat on a station; the system media controls (SMTC, MPRIS, Now Playing, Android's session) show it as live. The control API gains `/play/station` and `kind`, `live`, `canSeek` and `reconnecting` in `/status`.
- **AAC radio stations**: AAC-LC, HE-AAC and HE-AAC v2 (the 21 stations that send only AAC now play, and a station's AAC stream is chosen where it sounds better than its MP3), decoded by FAAD2 in the engine; AAC podcast episodes in M4A files play too.
- **HLS radio stations**, in every form: packed audio, MPEG-TS and fragmented MP4, clear or AES-128 encrypted, with titles from timed ID3; a protected stream (SAMPLE-AES, DRM) says so.
- **A whole album or playlist** to a playlist, next in the queue or at its end, from its menu in every app, in one request each (the engine's `DZAddCollectionToPlaylist`, `DZQueueCollection`).
- **Share and Copy link everywhere**, the links made by the engine (`DZShareURL`): the Win32 app's menus, the terminal app's `y`, the web remote's link button, episodes and podcasts included.
- **Menus on album, artist and playlist results** in search on macOS, iOS, GNOME and KDE; hearts on podcasts on macOS, GNOME, KDE and the Win32 app.
- **The web remote says why a like did not go through.**
- **Artist pages list every album,** read 100 at a time past the first 500.
- **After a track from search**, a playback setting in every app: a track played from search results is followed by the next results (as before), by nothing, or by that track's radio. Kept by the engine in `playback.json`; the engine also shapes the play (`DZSearchPick`) and, on Windows, Win32 and Android, appends the radio behind the track, which starts at once.
- **Colors from the cover** behind headers and the player in every app, never so strong
  that the text on them gets hard to read.
- **Android:** deeper brand surfaces with a purple undertone; covers with a soft
  shadow; the page title moving into the top bar as the page scrolls; Material's
  expressive motion, a wavy seek bar while playing and a play button that changes
  shape as it is pressed; the cover moving from the mini player into Now Playing and
  crossfading between tracks; haptics on like, drag and the seek bar's ends; launcher
  shortcuts (Flow, Liked songs, Search); a home-screen player widget; the system's
  output switcher on Now Playing (Android 14 and later).
- **Windows:** a taskbar thumbnail toolbar (Previous, Play/Pause, Next) and download
  progress on the taskbar button; a notification when a download ends while the window
  is in the background; *Share…* on tracks, albums and playlists; Settings › *Accent
  color* to use Windows' accent color; tile covers lifting under the pointer; an album's
  or playlist's cover flying from its tile into its page.
- **Win32:** the taskbar thumbnail toolbar and download progress.
- **macOS:** a Dock menu (Play/Pause, Next, Previous, Flow); *Share…* on tracks,
  albums and playlists; symbol animations on like, play/pause and shuffle.
- **iOS:** Play Flow, Play or Pause and Next as App Shortcuts; playlists in Spotlight;
  *Share*; haptics; Now Playing zooming from the mini player (iOS 18 and later).
- **GNOME:** drag a queue row to reorder it; the system's accent color with
  libadwaita 1.6 and later; the cover and the heart fade in.
- **KDE:** drag a queue row to reorder it; download progress on the task manager
  entry; an optional notification on a track change while the window is in the
  background.
- **A heart on every track, album, artist, playlist and podcast** in every app and the web remote.
- **Ctrl+L (Cmd+L on macOS) likes the playing track and Ctrl+Shift+L (Cmd+Shift+L) shows its lyrics** in every app with a keyboard (on Windows, Ctrl+L showed the lyrics before).
- **Search starts with Deezer's top result** in every app, drawn and acting like the other results.
- **Menus list their actions in the same order** in every app.
- **Previous restarts the playing track;** pressed in a track's first 3 seconds (so a quick second press) it goes back a track, in every app.
- **Android: Don't recommend and the heart** beside the controls of the media notification.
- **Android: headphones that connect mid-track get the sound** without switching the output by hand.
- **Small animations:** bouncing bars on the playing row, hearts that pop, covers that lift or settle in; all off with the system's reduced-motion setting.
- **Win32 app.** `PurpleDisc-win32-x86.exe` is a small 32-bit app built with
  standard Windows controls on the shared engine, for Windows 10 or later
  without .NET or the Windows App SDK: search, library, Flow and its moods,
  charts, podcasts, history, queue, lyrics, downloads and offline pins, sleep
  timer, Connect and the phone remote; shuffle, repeat, crossfade, episode
  speed, mono and the equalizer presets. Searches lead with Deezer's top result,
  rows show their covers and every control has a tooltip. A menu bar in the
  app's font, a context menu on each row, Back, keyboard and media keys, liked
  and playing marks, and a window that remembers its place keep it compact. It speaks the seven languages of the other
  apps, draws in Inter, follows the light, dark and high contrast settings and
  scales per monitor.
- **Covers seen once load at once.** The engine keeps fetched cover art in the cache
  folder (`pictures`, the most recently used 64 MB), so every app, the terminal app too, shows a cover it
  has shown before without downloading it again, also in offline mode.
- **Windows installer with updates.** `PurpleDisc-<version>-windows-x64.exe`
  installs the desktop app, the terminal app or both for the current user
  without administrator rights (`%LOCALAPPDATA%\Programs\PurpleDisc`, a Start
  menu entry per app, an entry in Settings › Apps, and for the terminal app
  the folder on the user's PATH) and opens it. Settings ›
  About › *Update now* in the desktop app, and *Update available* in the
  terminal app's menu, download the newer release's installer, check its
  SHA-256 (and, in the desktop app for signed builds, its publisher) and
  replace the running apps. Uninstalling asks whether to delete the settings
  and offline music too. The zip stays as it was.
- **Smaller terminal app downloads.** The Linux and Windows binaries, and the
  copy in the Windows installer, are packed with UPX (`--ultra-brute --lzma`):
  about a third of their size, a fraction of a second more at start. The
  macOS binaries stay unpacked.
- **Terminal app sign-in without a flag.** Started without a saved ARL in a
  terminal, it asks for one (not echoed) instead of only printing how to run
  `-save-arl`.
- **Tray menu in the app's theme.** The notification-area menu follows
  Settings › Theme and, for the system theme, Windows' current light or dark
  mode, read each time it opens.
- **One player at a time, like Deezer's own players.** Purple Disc pauses when
  another player of the account (the Deezer web player, a phone) starts a
  track, and announces its own starts so those players pause. Settings ›
  Playback › *One player at a time* turns it off (`playAlongside` in
  `playback.json`).
- **What another player plays.** While nothing plays in the Windows app, the
  player bar shows the track another player of the account started, marked
  with a speaker, with *Play here*. The Android app announces every track it
  plays, so the bar follows it track by track. The web player announces only
  the tracks a person starts; when it moves on by itself, the bar keeps the
  speaker with *Playing in another player*, without a title, for as long as
  the account's listening history keeps getting tracks.
- **Downloads with progress and Cancel.** Downloads to the folder run as engine
  jobs, one at a time and in order (`DZDownloadStart`, `DZDownloadJobsJSON`,
  `DZDownloadJobsVersion`, `DZDownloadCancel`; the blocking `DZDownload*`
  calls stay). The Windows app lists them on the Offline page, Android on
  Library › Downloaded and the Win32 app in its status bar, with *Cancel
  download* in the App menu. In the terminal app `D` on an album or playlist
  row downloads it all, with its progress; `D` again cancels.
- **Recent searches you typed.** The engine keeps each account's last 20
  queries on the device (`internal/searchq`, `DZSearchQueriesJSON`,
  `DZAddSearchQuery`, `DZRemoveSearchQuery`), also offline; clearing the
  recent searches clears them too. Every app offers them: the Windows search
  box, Android's empty search (with Remove), the Win32 app's Search with an
  empty box, and Up/Down in the terminal app's search.
- **Android TV catches up with the phone.** The rail's pages stay drawn for
  the TV; every page they open is the phone's own: albums, playlists and
  artist pages with their error and Retry states, podcasts and episodes,
  charts by genre, the full player with synced lyrics, the library lists,
  downloads and all settings (*More settings*). Home adds Flow's moods, Search
  the top result, podcasts and recent searches, the bar opens the player and
  offers *Play here* for another player's track, and holding OK on a track
  opens its actions. Pages keep clear of the screen's edges. Building the TV
  app had failed since a Flow call changed; it builds again.
- **Android Auto.** The playback service is a media library: a car browses
  Flow, liked songs, playlists and recent plays, searches, and plays by voice.
- **Android: more of the Windows app's library.** Liked songs and playlists
  can be searched and sorted (title, artist, album), an own playlist's title,
  description and privacy can be edited, albums and playlists can be pinned to
  Home (shown first under Flow), the queue can be saved as a playlist, and
  Settings › App › *Theme* picks system, light or dark.
- **Android: the launch mark is seen whole, or not at all.** Its draw-in lasts
  900 ms and starts once the app draws steadily, instead of passing during a
  cold start's first slow frames, and it fades out after the first page has
  drawn. Settings › App › *Startup animation* switches it off from the next
  start; on Android 13 and later the system splash then drops the mark's circle
  too.

- **Endless Flow and mixes.** Flow, a Flow mood and the track and artist
  mixes keep adding new tracks as the queue runs low, as Deezer's players
  do. Flow follows the account's tuner, and its moods (chill, workout,
  focus, party, sad, love) can be played (`DZFlowJSON(mood)`,
  `DZFlowMoodsJSON`).
- **Podcast progress, as in Deezer's apps.** Where you stopped in an episode
  is saved to the account every 30 s and when you pause or move on, an
  episode resumes from there, and episodes can be marked as played. Episodes
  can play at 0.5× to 2×.
- **More of the account's library in the engine:** favorite albums, artists
  and podcasts, adding and removing them, "Don't recommend" for tracks and
  artists, the search history, and the explicit-content level. The Windows
  app shows them in a later change.

- **The queue comes back (Windows).** The queue, where you were, shuffle and repeat are kept
  across restarts; Play picks up where you left off.
- **Podcasts in the Windows app.** Episodes show their date and how far you got. Their menu marks
  them played or unplayed, copies the link and shows the description. A speed button cycles
  0.5× to 2× (in More on narrow windows).
- **Play next and Add to queue for albums and playlists (Windows)**, each confirmed with a toast;
  clearing the queue asks first.
- **Sleep timer presets as in Deezer's app:** 5, 10, 20, 30, 45 and 60 minutes, the end of the
  track or episode, and off, each confirmed.
- **Offline page:** the space your offline music takes, *Shuffle downloads*, and downloads that
  stopped, each with Retry.
- **Media keys follow shuffle and repeat**, and the Windows media overlay and the tray tooltip
  clear when nothing is left to play.

- **Favorites (Windows):** the Playlists page is now *Favorites*, with playlists, albums,
  artists and podcasts. Each has a search and a sort, and playlists filter by who made them.
  Albums, playlists, podcasts and artists get a heart.
- **Search and sort in every list**, kept per list. Your own playlists reorder by drag, and
  *Edit playlist* changes the title, description, and whether it is private or collaborative.
- **Search remembers:** the box offers your recent searches (clear them from there), and results
  start with Deezer's top result.
- **Copy link, Don't recommend, Save as playlist:** links for tracks, albums, playlists, artists,
  podcasts and episodes. Tracks and artists can be left out of recommendations. A mix, Flow or
  the queue can be kept as a playlist.
- **Flow moods**, under Flow; **lyrics translations**, where Deezer has them; the **explicit
  content** level and the **theme** (light, dark or as Windows) in Settings; **Manage my plan**.
- **Home shows the top albums** beside the top tracks.
- **Pin to Home:** albums, artists, playlists, podcasts and tracks pin to the top of Home, as in
  Deezer's apps. *Unpin from Home* takes them off.
- **Screen reader mode (terminal):** two short plain-text lines for Narrator, NVDA and braille
  displays, on by itself when Windows reports a screen reader, with `-screen-reader` or in
  Settings; `w` says the position and state.
- **The terminal app's Windows executable has its icon and version details** (product name,
  version, publisher, copyright in Properties › Details), from `cmd/purpledisc/purpledisc.rc`.
- **Sign out in the terminal app:** Settings › *Sign out device* asks y/n (on Windows it says
  the desktop app is signed out too), deletes the saved ARL and quits.

### Changed
- **Safer on the network and on shared computers**: no request is led from the internet to a service on this computer or the home network; logs leave out every credential; the web remote's page runs only its own script; another account on a Linux or macOS computer can no longer read the settings and cache folders; one device can no longer take every event stream of the control API.
- **The song kept from the last run** shows in the player of the GNOME, KDE and Win32 apps, stopped at its position, and Play goes on from there, as in the other apps.
- **Less battery** in every app: the audio output is open only while music plays (it was open from sign-in on, feeding silence; on Android that woke the phone about 135 times a second), the engine's playback loop wakes once a second instead of four times, Android asks the audio system for its power-saving music path, and in the background the Android app waits for the engine to report a change instead of reading it every second. While music plays, the decoder fills its buffer about once a second instead of after every audio callback (some 36 times a second on Android). The minimized Windows app and Discord presence also wait for changes instead of reading on a timer. On phones, idle connections to Deezer close before their first keep-alive ping, and the account's live socket is probed every 2 minutes instead of every 15 seconds: each ping woke the cellular radio for seconds. Android asks for 100 ms audio callbacks instead of taking AAudio's 25 ms ones (malgo carries a small patch for it, `third_party/README.md`), and the shown position counts the output's real delay instead of 800 ms. A playing podcast's bookmark is written every 5 minutes on phones instead of every 30 seconds (a pause or another track still writes it at once). The new-releases check reads the notification center with a sign-in of its own instead of starting the whole engine every 6 hours, and waits while the battery is low. The TV home row is written only when it changed. The player's manager wakes a few times per track for what is due instead of once a second. Every app reads the engine on a timer only while a position moves on screen; otherwise it waits for the engine to report a change. A Connect device's state comes over its event stream, which no longer sends a frame each second for the moving position. On Android, while the app is out of sight, the player renders up to 4 seconds of audio ahead into a buffer in C that the audio callback plays without entering Go (a hook added to the malgo patch), so the engine runs every few seconds instead of ten times a second; pause, seek, skip and the volume still act at once, and in sight the equalizer and other settings are heard at once as before. The player no longer ticks every 40 ms through the last 30 seconds of every track, nor through the last 2 seconds: it wakes once when the last buffered audio has played. Out of sight, the Android engine runs its goroutines on one thread, so a download, its decoder and the player no longer wake idle threads for each other; on Android and Linux a stream's socket wakes the engine once up to 256 KB are waiting instead of at every arrival. Together they bring the next track's download in the background from about 1,470 wakeups to about 400, and a track change from about 350 to 210. A radio station's titles are followed as the stream sends them instead of being looked at every second. Android asks AAudio for its power-saving mode, the deep-buffer output music players use, whose mixer and audio hardware wake less often; a pause pauses the stream itself, which keeps what it queued and asks for nothing, so it is heard at once (AudioFlinger ramps it out) and resumes exactly where it stopped. The Windows and Win32 apps, minimized or hidden, play from the same buffer in C and run the engine on one thread, as Android does in the background: the minimized Win32 app, playing, wakes about 135 times a second instead of 255 and uses 40 % less CPU (most of what is left is Windows' 10 ms audio period). GNOME and KDE do the same when minimized or hidden; macOS and iOS run the engine on one thread out of sight. The Connect host's event stream and its network discovery no longer look on a timer: they follow the engine's changes and the system's notice of an address change. Measured on the Android TV emulator with the app in the background: signed in with nothing played, 148 wakeups a second before this release and 2 now; playing, about 21 (99 after the first of these changes), 25 on average over a whole track with its preload and track change; paused, 0 (docs/ENERGY.md).
- **Fewer network wakes in the background** on phones: the next track is fetched as a track starts, together with its listen report, so the radio wakes once per track instead of twice; the live socket that pauses this player for another of the account's players closes after a minute out of sight with nothing playing (its TCP probes woke the radio every two minutes, even with the app frozen) and opens again on the next play; another player's track is no longer followed in the listening history every 10 s while nobody looks; the notification's cover comes through the engine's cache instead of a second download; the Downloaded page stops reading progress in the background; and the new-releases check lets Android run it alongside other apps' jobs (docs/ENERGY.md).
- **Widget settings**: on Android from the home-screen widget's menu, a page with the widget drawn live above it, on iOS in Edit Widget, picks the text size (four sizes) and what the widget shows: the cover, the artist, the cover's color, the heart, Previous and Next, shuffle, repeat, Don't recommend and the song's radio; whatever is left out, the rest takes its room. A new widget shows the cover, the artist, the cover's color, the heart, Previous and Next; shuffle, repeat, Don't recommend and the song's radio are there to turn on, and Reset goes back to this. A widget placed before keeps showing everything. Each widget keeps its own settings, and the changes show on the home screen at once. The iPhone widget also gains shuffle, repeat, Don't recommend and the song's radio, and a large size. On Android the widget's own draws (placed, resized, after a restart) no longer start the engine, and play/pause sends only the glyphs that changed instead of the whole widget with its cover.
- **Family profiles**: on a Family plan, "Who's listening?" switches to another member (Settings on Android, the TV, Windows, macOS, iOS and GNOME; the File menu in KDE; the app menu in the plain Windows app; Settings in the terminal app). The choice is kept for the next start.
- **No trackers on Deezer's pages**: the sign-in page, My Deezer Year and the other Deezer pages shown in the apps no longer reach advertising, analytics, A/B testing or survey services. Every way of signing in still works. One list in the engine, used by every app.
- **GNOME in a narrow window**: the window now fits 360 px (it could not go below 1252). Under 1200 px the player bar keeps the track, the transport, the scrubber, devices and volume; under 860 px the sidebar folds into its own page and the scrubber gets its own row.
- **KDE sign-in where the sandbox cannot start**: where the system restricts user namespaces, the sign-in window turns Chromium's sandbox off by itself and says so in one log line, instead of failing to show the page.
- **One type scale**: page titles, section titles and captions keep the same proportions on every app (KDE's page titles were four different sizes, macOS's two; Windows' section titles and player bar were a step larger than the other apps').
- **A calmer look on Android**: plain bold headings, quiet tiles with the glyph in the accent, and chips and buttons in one flat color instead of gradients; a selected chip stands out in the text's color. Home's top tracks are columns of four to swipe through (20 instead of 5), and Now Playing's pages and switches are labeled chips: Queue, Lyrics, Connect, Audio output, Sleep timer, Private session. macOS and iOS lose the same gradients; on Windows covers and their titles line up with the headings above them.
- **The notification count is never cut**: on Windows two or more digits ran past the bell's button. Every app shows 9+ past nine.
- **Less drawn while music plays**: the now-playing bars bounce for a few beats and rest on every app, and the seek bar's wave on Android stands still, so the screen is not redrawn at its full rate for a whole track.
- **Shuffle in KDE** follows the engine's one order, as in the other apps: no song comes twice before all have played, and Previous goes back to the song before. Covers and the web remote's QR code are sharp on high-resolution screens there.
- **The position on the lock screen, in cars and on watches** stays right while the app is in the background (Android, KDE's media controls): it could be up to a minute behind. Episodes played faster or slower report their speed to the system on every app.
- **Android pages keep their place**: going back to Home returned to its top.
- **Fixed on Android 7**: the app no longer calls a scheduling feature that only Android 8 and later have.
- **Fixes**: on Android, downloads to the shared Music folder failed (Android refused the download's temporary file there; it now keeps the audio's extension), the sign-in page's cookie notice showed only its title and blocked the page (the web view now has its full size), Back on the sign-in page goes back a step there instead of leaving the app, and the bell's count is no longer cut off. In every app, a refused sign-in stops the queue instead of skipping through it, the download folder takes `~` and paths from the home folder and refuses a file, a failed download names its folder, and `media.json` is written with its defaults at the first start.
- **Loudness in track details**, in every app: the track's loudness, what ReplayGain changes it by (or that it is off, or changes nothing), and for the playing track the player's own volume with its effect in dB. The web remote shows them in its Settings card. The ReplayGain setting says what it does: tracks louder than the target are turned down to it, a quiet one is never made louder.
- **Player volume**: every app shows the percent while the volume is dragged and goes back to 100% on a double click or double tap (the terminal app: `0`); the volume is kept across restarts the same way in every app.
- **Terminal app**: a new frame of rounded panels with titles in their edges, a one-row player bar with the keys as keycaps, statuses as toasts and questions as boxes, a light variant on light terminals, a sidebar (tab), album and playlist headers with cover and Play and Shuffle, clickable transport, a scrollbar, and help as a box over the page.
- **Smaller Windows app**: the engine library is packed with UPX in releases (13.2 to 4.3 MB installed) and loads in the background as the app starts. On Android the engine loads in the background, and on arm64 it is packed too (the APK goes from 14.3 to 10.4 MB).
- Settings notes are one short line, the same in every app.
- Section headings are bold in the terminal app, on Android and on iOS; the sidebars of macOS, GNOME and KDE are grouped as Home, Library and Discover.
- Android: titles and headings draw semibold again; Play and Shuffle are one matching pair whose labels stay on one line; settings chips scroll instead of wrapping.
- **Previous follows one rule in every app** (the engine's `QueuePrev`): back over tracks Deezer streams nowhere, wrapping to the end with repeat all, as Deezer's app does.
- **Safer by default:** the KDE web window keeps Chromium's sandbox (an opt-in `PURPLEDISC_WEB_NO_SANDBOX=1` turns it off); the story page stays on its own host and answers only it on Android and iOS; session cookies are HttpOnly, `arl.txt` is the user's only (0600 in a 0700 folder) on GNOME, KDE and macOS, the iOS session stays on the device; the live socket's log line no longer holds the token; the MCP server sends the account id only to a device on this computer or the local network; the release workflow reads by default and its third-party actions are pinned.
- **Leaner:** the equalizer over silence (denormal filter state, 128 times the work), the media cache's index written off its lock and not at an unchanged limit, Clear queue in one step (and one request on a Connect device), the terminal app's covers and mark, cover tints, the radio title match (one search), Smart downloads (no list fetch while the newest likes are kept), favorites and search reads at once, the Windows poll in one engine call, Android's and Apple's polls reading settings only when they change.
- **Clear queue keeps the playing track** and removes what follows it, in every app, the web remote (`/queue/clear`) and the engine (`ClearQueue`), worded as Deezer's app words it: *Clear queue?* "This will clear all upcoming tracks from your queue."
- **The AAC decoder is FAAD2 2.12.0**, FAAD2's API over FAAC 3.0.1's decoder and resampler (LGPL-2.1-or-later, its license shipped beside FAAD2's in every app and printed by the terminal app's `-licenses`). AAC decodes about a seventh faster (24.5 against 28.5 ms per 2,000 frames, the same allocations).
- **Icons and Inter on Linux:** the KDE app was built without its resources, so it showed neither Inter nor its own icon; its buttons and lists now draw one icon set on every desktop (outside Plasma many were blank or empty boxes). The GNOME app brings the icons a theme may lack, the heart and the check mark among them, which the current Adwaita dropped.
- **Alpine, postmarketOS (Nura) and Void's musl edition:** the GNOME, KDE and unified Linux apps run on musl (they crashed as they started) and have their own downloads.
- **One build workflow per app**, one for the Windows installer and one for everything (`build-all`), which the release publishes. The GNOME app and the GTK side of the Linux bundle are built with optimization, and the GNOME and KDE downloads are stripped.
- **Older systems:** the Mac app runs on macOS 13 and later (it needed macOS 26, whose Liquid Glass it keeps there), and the GNOME app and the Linux bundle on libadwaita 1.5 and later (they needed 1.6), so on Ubuntu 24.04.
- **Every dependency at its newest release:** the Go modules, the Android Gradle plugin 9.5.3 and Gradle 9.9.4, xUnit v3 for the Windows tests, the GitHub Actions, JDK 27 and Python 3.15 in CI.
- **The terminal app runs on the engine** like every other app: one queue, one favorites set, the same radio fill, history, play reporting, control API and Connect (a station played to a terminal Connect target plays; a station's song change reaches the web remote). `b` opens the album and nothing else; on a station, lyrics, download, shuffle, repeat, seek and radio say in one line why not. About 1,400 lines of its own player wiring went.
- **What a station can do comes from the engine** in every app (`DZRefusal`; Android's `CapabilitiesJSON`): no lyrics, download, keep offline, add to playlist, like as a track, shuffle, repeat, seek or radio on a station, in menus, keys and the queue alike; every list row carries its kind from the engine, and a row plays, shares and takes its heart by it (`DZPlayItem`, `DZItemKey`, `DZItemShareURL`), with the engine's one line for what it refuses (`DZRefusalText`). The TV's search lists stations.
- **The format chip's text comes from the engine** (`DZFormatChip`) in every app, the TV's bar and the web remote included, with one tooltip ("Audio quality: …"); `/status` carries the chip as `codec` and the label as `format`.
- **GNOME, KDE, iOS and macOS poll on the schedule of Windows and Android:** a quarter second while playing in view, a second while loading, in the background or driving a Connect device, five seconds otherwise; a command polls at once, and only what changed is redrawn.
- **One wording in every app:** *Keep offline* and *Remove from offline* as commands, *Available offline* as the state, *Like* and *Unlike*, sentence case throughout. Windows and GNOME show Ctrl+L and Ctrl+Shift+L in the tooltips and menus they act from; iOS's Home has Live radio beside Podcasts; KDE has one track menu for its lists, queue and player.
- **Favorite stations and typed searches** are one file per account (`accounts/<id>.json`), written whole through a temporary file; the two older lists are read once and replaced.
- **Live radio is sturdier:** a server that stalls after its headers reconnects after three target durations; a playlist that ends ends the play; a station that changes codec, rate or channels keeps its buffered audio and plays at the right pitch; 5.1 AAC is folded to stereo by channel position; a progressive MP4 behind a station plays through the episodes' M4A path and ends at its end; oversized or malformed playlists, keys and segments are refused instead of crashing or hanging.- **Decoding allocates nothing per frame** (MP3 and AAC: about 2,000 allocations per 2,000 frames before, 3 and 9 after), and decoded audio is copied once on its way to the device instead of twice.
- **The format chip opens its details** in every app: the chip shows the codec alone ("MP3", "FLAC"), so it never takes the title's or artist's room; a click (on Win32, on the time line) shows the stream as it plays ("MP3 · 320 kbps"), what the decoder found ("44.1 kHz · 16-bit"), LIVE or a preview, and the quality setting. The engine reads it once for all (`DZFormatDetailsJSON`, `pdmobile.FormatDetailsJSON`).
- **New playlist** in the Win32 app is the first row of the Playlists page (and still in the Go menu), not a button.
- **One output folder:** every build script writes its packages to `dist/` at the repository root (APKs, the Windows installer and terminal app, the Win32 exe, the snap, `dist/linux/`).
- **Inter with its alternates built in** (single-storey a, simplified u, round quotes, tabular figures) in every app, with every character set Inter has.
- **OpenDeezer is now Purple Disc for Deezer** ("Purple Disc" for short,
  `PurpleDisc` where a name cannot hold a space), by Scharkenberg, based on
  OpenDeezer by Cycl0o0. The source lives at
  <https://github.com/Scharkenberg/PurpleDisc>; the Go module is
  `github.com/Scharkenberg/PurpleDisc/v4`. Everything that carried the old name
  carries the new one: binaries (`purpledisc`, `purpledisc-mcp`,
  `PurpleDisc.exe`), the settings and cache folders (`purpledisc`,
  `purpledisc-cache`), environment variables (`PURPLEDISC_*`), the web
  remote's headers (`X-PurpleDisc-*`), the Android package
  `dev.scharkenberg.purpledisc` and the desktop and Apple ids
  `dev.scharkenberg.PurpleDisc`. Nothing is migrated: sign in again after
  updating, and the old app stays installed beside the new one until you
  remove it.
- **Purple Disc presents itself to Deezer as Deezer's web player**, whose
  session it uses: a current browser's User-Agent, the web player's headers
  on gateway calls, and its current build number in listen reports and on the
  live connection. The build number is read after each login and kept.
  Before, requests said `PurpleDisc/0.1`.
- **The terminal app redrawn.** One header row (the list's title and count,
  or the search box, and the views `Browse · c Playing · u Queue · l Lyrics`),
  one line per item, and a footer of three rows: progress, now playing with
  its badges (like, codec, shuffle, repeat, sleep, volume), and the keys of
  the screen in front. Status messages clear after 4 s. Now playing centers
  the cover and the track with what plays next; lyrics are centered and follow
  the song to the line. Track lists have columns (title, artist, album) under
  a header row; from 100 columns a side panel shows the cover and track, or
  the app's mark, the account and recent listening. Covers are averaged
  rather than sampled and lend their color to the progress bar. Only symbols
  every terminal font draws as text are used (no emoji forms), and shuffle,
  repeat, sleep and volume are labeled chips.
- **Terminal app keys.** `n` / `p` are next and previous track everywhere;
  `e` adds the selected track to the queue and `E` plays it next. The new
  Settings screen (`,`) shows and changes quality, ReplayGain, equalizer and
  preset, mono, crossfade, gapless, output device, stream cache, theme,
  language and play reporting, which had keys of their own: `h`, `x`, `C`,
  `ctrl+g`, `R`, `E`, `ctrl+e`, `M`, `d`, `A` and `t` are gone. The update
  notice is the first row of the home menu (`U` and `X` are gone); on the
  About screen, enter checks for updates. Flow moods, charts by genre and
  Go to album (`b`) came to the terminal app, and its sleep timer cycles
  5, 10, 20, 30, 45 and 60 min, then end of track.
- **Android TV redrawn after the phone and Windows apps.** The app's dark
  scheme instead of a purple gradient; the navigation pane with the app's mark;
  Home with the greeting, Flow, Charts and Liked songs as tiles, Flow's moods,
  then playlists, albums and the top tracks. Shelves show six covers across
  the screen, and track lists (top tracks, liked songs, search results, the
  history) are two columns of rows with cover, artist and length. Settings are
  cards with switches, as on Windows; the player bar is flat with a filled
  play button. Text is larger throughout, the small sizes most.
- **Smaller corners.** Artwork and tiles 6 dp (6 px on Windows), panels 8,
  sheets and dialogs 12 on Android, where they were up to 28.
- **Android text sizes.** The small styles are a step larger (captions 13,
  labels 12 to 14, body 15), closer to the body text, as on Windows.

### Removed
- **The unused free-tier ad schedule.** Purple Disc read Deezer's audio-ad
  cadence but never played an ad; the code and the README's claim that Free is
  "ad-supported like the web player" are gone. Play reporting is unchanged.
- **The setting that said it disables ads** is now *Don't report my plays*,
  under *Play reporting*, in every app and language: Purple Disc plays no ads
  either way, and the text says what the switch really does.
- **Engine code with no use:** the `noaac` and `faadfixed` build tags and the decoders for builds without cgo (every build has cgo); the mewkiz/flac fork (`third_party/flac`; FLAC plays through dr_flac, and the tests use the upstream encoder); exports no app called (`DZPlayStation`, `DZStationJSON`, and ten in `pdmobile`).

### Fixed
- **Deezer's generated playlists** ("My Top", "My catch-up") share as their own deezer.com address, have no heart (Deezer keeps no favorite of them), log no wrong context and load in one request.
- **A playlist of yours opened from a link or a card** can be edited again on Windows and Android, and every app shows its owner.
- **Dates in US English** read "November 9" and "March 3, 2024"; each language writes them its own way.
- **Channel cards** play their tracks and stations in the Windows classic app, the terminal app, Android, iOS and macOS instead of opening the browser, and open pages already named.
- **Lists keep their sort on GNOME, KDE and macOS** too, shared with the other apps.
- **My Deezer Year** stops its music when the app leaves the screen (Android, iOS) and no longer redraws the whole deck ten times a second (Android, iOS, macOS, the terminal app).
- **GNOME**: closing a channel or the year's deck while pictures load no longer reads freed memory.
- **Windows**: a second start no longer unpacks the engine before handing over; Share in My Deezer Year is titled in the app's language; a card color Deezer sends malformed no longer stops the channel page.
- Your own playlists in the year's channel (My Top, My catch-up and the others) open in the app instead of on deezer.com.
- Playlist pages show their title, cover and editor again.
- Android and Windows: the favorite and Keep offline no longer take a row of their own under a page's buttons; they are in its ⋮ menu.
- Playlists and albums opened from a channel card or a link show their cover and title on every app.
- Terminal app: the status line no longer sticks at "Loading…" when another app takes over playback.
- **GNOME and KDE: Flow ended after its first batch**, its moods too: they now play with Flow's listen context, so the engine tops them up as in the other apps.
- **Android: silence after a phone call** (or a call while paused): the audio output was restarted on a stream the call had moved; it is now let go on a pause or a call and opened afresh on the resume.
- **Android: the More button had a row to itself** on album, playlist and artist pages: it sits between Play and Shuffle.
- **A station that is not 44.1 kHz stopped for good** after a pause or a format change, and a failed 48 kHz episode ended as complete: the resampler now passes its source's restart on.
- **A crossfade counted the next track's bytes** in the position and the listen of the one ending.
- **Kept listens were sent by whichever account signed in next:** each now keeps its account and is sent only by it; the track playing at sign-out reaches the history.
- **Queuing an album while an episode played** replaced the episode's queue on Windows, KDE, GNOME, macOS and iOS: the album now joins the queue.
- **GNOME: browsing or filtering a list replaced the play queue** (the next track came from the list browsed, MPRIS named the wrong one): the list shown and the queue are apart, as in the other apps.
- **Win32:** the taskbar thumbnail's Previous and Next stepped the episode list only; Play/Pause ignored a Connect device; seek, volume, stop, shuffle and sign-out waited for the device on the window thread.
- **Clear queue, move and remove** no longer wait for a Connect device on the UI thread (Android, GNOME, KDE, macOS).
- **Android:** the network coming back reloaded the whole app; a like refetched the liked songs; the TV's focus pulled back after a key; Up Next's buttons lost the focus when they went; the stats' top tracks could share an empty key.
- **Covers:** Windows fetched some outside the engine's cache (offline too), macOS all of them; KDE drew them blurred on a HiDPI screen; iOS decoded them at full size on the main thread.
- **Apple apps:** a slow older reply could overwrite a newer page, quick plays could reach the engine out of order, the sleep picker could not cancel a running timer, a refresh left old filtered rows, a track twice in a list could crash macOS's list, a Spotlight result opened nothing.
- **A failed artwork lookup** (a 429 or 5xx) was remembered as empty until restart; a cover fetched twice counted twice in the pictures cache.
- **The terminal app:** the filter and ListenBrainz prompts were labelled "New playlist", "Clear queue?" was not read out, the ListenBrainz token showed as typed, the resume point belonged to no account.
- **A Pipe request after an expired token** is sent once more with a fresh token (when Pipe answers 401 or a `JwtToken…` error type, as Deezer's app reads them), never a second time.
- **Crashes and hangs on malformed radio streams:** an MP4 sample table pointing before its first chunk, a fixed sample size with an impossible count (3 GB from a 208-byte file), an AES IV that is not 16 bytes, an ID3 size read 10 bytes short, and junk with no ADTS frame read forever; each is refused now, with a fuzz test.
- **A station's audio was cut** at a codec change (up to 256 KB still to play) and could reach the old decoder after a flush.
- **FAAD2 decoders leaked** about 200 KB of C memory at every AAC format change and M4A seek; they are closed now.
- **Back after refining a search** (Windows) returns to the refined results, not to the first query typed.
- **A radio's next tracks** are no longer appended behind a list started while they were read.
- **Album pages show their covers.** Deezer's album track listing carries no
  album object, only the cover's hash; the tracks take their cover from it, in
  every app.
- **Android TV works with the remote alone.** A page that opens takes the
  focus (at its top), the rail opens on the current tab and lies over the
  page instead of squeezing it, choosing the current tab again goes back to
  its first page, Down and Up leave the search field, a search hands the
  focus to its top result, and the focused item shows clearly on every page.
- **Android TV's history shows covers and lengths**, and has the phone's
  choice of recent plays, top tracks and top artists (with their pictures).
- **Android TV's sleep timer shows the running choice.** A running timer
  marked the wrong choice when Settings opened, and *End of track* none.
- **Windows: a failed engine send no longer drops the next value.** A search,
  seek or equalizer change made while a failing one was in flight is still
  sent, and the end of the burst is still reported.
- **Android: the selected tab survives the app being closed by the system**,
  and the screens stop reading the player while the app is in the
  background.
- **The Android app reports which list each play came from** (a playlist,
  an album, Flow, a mix, a search), as Deezer's players do, so Flow and mixes
  keep going there too.
- **Credits in your language:** author, composer and other contributors, as the web player
  groups them.
- **Lyrics lines are reachable by keyboard**; Enter plays from a line.
- **A refused output device or equalizer change says so**, and a refused device is no longer
  saved.
- **Settings follow the account** when it finishes loading while they are open.
- **Folder settings keep their titles (Windows).** *Cache folder* and *Download folder* show the
  path and Browse on a row of their own under the title; a long path squeezed the title to a few
  letters a line, or to nothing in a tall empty card.
- **Flyouts and lists keep their width (Windows).** Every flyout has a fixed width, and every list
  is as wide as its longest item from the start, so opening one no longer widens it or the flyout
  around it (the account flyout grew when *Audio quality* was opened).
- **The seek slider no longer shrinks as the window widens (Windows).** It only grows with the
  window, from 134 px at the narrowest; the times moved above its ends, beside the buttons, and
  show once there is room for them.
- **Playing from a shortened list (Home, Charts, Search, an artist's top tracks) queues the whole
  list**, not only the rows shown; history rows keep their length.
- **Liked songs past 5000.** Every liked song shows as liked; the ids are read
  in pages of 10 000 with the web player's checksum, so an unchanged list
  costs one short reply.
- **No gaps between MP3 tracks.** The encoder's delay and padding that Deezer's
  MP3s carry are trimmed, as Deezer's apps do.
- **Lyrics as Deezer's players show them**, with translations where Deezer
  has them; the older source stays as a fallback.
- **An announcement to the account's other players no longer hangs** on a dead
  connection; it gives up after 5 seconds.
- **An ended Deezer session no longer locks you out of your music (Windows).**
  At start, music kept offline still opens, with *Sign in again*; while the
  app runs, a notice offers *Sign in again*, and signing in as the same
  account keeps the queue. The sign-in page keeps the device Deezer knows.
- **Plays are reported to Deezer as its own players report them.** Every
  track start now goes to Deezer's listen log, including gapless and
  crossfade hand-overs, automatic advances, next/previous, episodes and plays
  from the phone remote; before, only a play picked by hand was reported. Each
  report carries the track that ended before it: the seconds actually heard,
  its pauses and seeks, its format, whether it came from the cache, the list
  it was played from, and shuffle and repeat. Listens made offline are kept
  and sent together once back online.
- **Loudness normalization works like Deezer's.** A track louder than your
  account's target loudness is turned down to it; quieter tracks are left as
  they are. Before, quieter tracks were turned down further.
- **No 30-second preview when the session needs renewing.** When Deezer
  refuses an expired license, Purple Disc now renews it, and an expired track
  token is fetched again. Before, both played the preview. The preview now
  plays only when Deezer refuses the track itself, and it comes from Deezer's
  media service, as in its own players. Requests go to the media host Deezer
  names at login.
- **Windows: lyrics no longer stay on the loading placeholder** when you left
  the page while they loaded and came back on the same track; a failed load
  shows the error with Retry instead of "no lyrics".
- **Windows: the collapsed navigation pane** is 46 px wide, so its icons sit
  centered between the window edge and the page.

## [3.1.4]

### Added
- **Store-ready distribution packaging.** Purple Disc now includes source-build
  metadata for F-Droid, phone and TV configurations for Obtainium, a strictly
  confined Snap recipe, and a Scoop manifest. Homebrew, WinGet and AUR metadata
  now carry verified release checksums, with one release helper keeping every
  provider in sync.
- **Smaller Android downloads.** Tagged releases publish signed APKs for each
  supported ABI alongside the universal phone and TV packages.

### Changed
- **Live radio is sturdier:** a server that stalls after its headers reconnects after three target durations; a playlist that ends ends the play; a station that changes codec, rate or channels keeps its buffered audio and plays at the right pitch; 5.1 AAC is folded to stereo by channel position; a progressive MP4 behind a station plays through the episodes' M4A path and ends at its end; oversized or malformed playlists, keys and segments are refused instead of crashing or hanging.- Android and iOS bindings use the exact `golang.org/x/mobile` revision pinned in
  `go.mod`, eliminating mutable `@latest` tools from local and CI builds.
- Tagged Android releases fail closed when signing credentials are missing and
  verify every APK's v2/v3 signature and certificate before publication.

### Fixed
- **Android session credentials are protected at rest.** Existing plaintext ARL
  credentials migrate into an AES-GCM value backed by Android Keystore; secret
  preferences and WebView state are excluded from device and cloud backups.
- Login, logout and secure-storage failures now clear WebView cookies and state
  consistently instead of retaining a previous account session.
- Package-release automation validates versions, checksums and monotonically
  increasing Android/F-Droid version codes before changing any manifest.

## [3.1.3]

### Fixed
- **Android: the stream cache survives reboots** and shows its saved size when you
  return to Settings. The engine's on-disk cache and its setting were being
  written to a location that didn't persist on Android; they now live in the
  app's private storage, so the cache and the Settings value stick across
  relaunches.
- **Android: synced lyrics highlight the correct line.** Deezer's timed blank /
  separator entries are now skipped, so the current line is always a real lyric
  instead of landing on an empty one.

### Added
- **Android: Material You (opt-in).** A Settings switch on Android 12+ tints the
  app with your system colors. It's off by default, so the app keeps its own
  Deezer-purple look unless you turn it on.

## [3.1.0]

### Added
- **The 3.x features are fully translated.** Up Next / queue editing, offline
  downloads, listening history and radio are now localized in every supported
  language — Arabic, Spanish, French, Hindi, Russian and Chinese — across the
  macOS, Android, GNOME and KDE apps, instead of falling back to English. The
  KDE and GNOME catalogs, which had drifted behind the code, are back in sync.

### Changed
- **Live radio is sturdier:** a server that stalls after its headers reconnects after three target durations; a playlist that ends ends the play; a station that changes codec, rate or channels keeps its buffered audio and plays at the right pitch; 5.1 AAC is folded to stereo by channel position; a progressive MP4 behind a station plays through the episodes' M4A path and ends at its end; oversized or malformed playlists, keys and segments are refused instead of crashing or hanging.- **Android release APKs are signed for Google's sideload developer-verification
  policy.** The release build signs with the registered developer key using APK
  Signature Scheme v2/v3, and the release pipeline verifies each APK's signing
  certificate before publishing. Note: this changes the Android signing key, so
  updating from an earlier build requires uninstalling first and reinstalling.

### Fixed
- **A configured control token is honored on the LAN control server.** A token
  set via `PURPLEDISC_CONTROL_TOKEN` (or `control-token.txt`) is now applied by
  the phone remote / Connect host even when the control API was not separately
  enabled, instead of silently falling back to same-account authentication.
- Made the LAN discovery rebind and the mobile control-server token check
  environment-independent so the test suite is reliable everywhere.

## [3.0.1]

### Fixed
- **Windows build.** The new queue controls referenced a color type without its
  full namespace, which broke the WinUI compile; fixed.
- Made two environment-sensitive tests (LAN discovery rebind, the mobile
  control-server token check) robust so CI is reliable, and cleaned up a lint
  check on a test file.

## [3.0.0]

### Added
- **Purple Disc Connect, done right.** Repeat and shuffle now work in both
  directions between any host and controller (the command was silently dropped
  before, depending on which client you used), and every client shows the host's
  real modes while casting. A controller can push its whole queue to the host,
  and hosts emit an explicit "finished" event over Server-Sent Events so remote
  controllers advance instantly instead of polling. A "Playing on &lt;device&gt;"
  chip with one-click "Play here" appears on every client.
- **Up Next — a real queue editor on all seven clients.** See the play queue,
  jump to a track, remove, drag/move to reorder, Play-next / Add-to-queue from
  any track, and Clear — as sheets (macOS/iOS), a dock (KDE, Ctrl+U), a sidebar
  view (GNOME), a flyout (Windows), and phone/TV screens (Android) with
  drag-reorder and swipe-to-remove.
- **Offline playback.** "Download for offline" fetches a track into the encrypted
  on-disk cache; cached tracks then play with zero network — no token or media
  round-trip — and a genuine offline miss fails cleanly instead of hanging.
  Available on every client with a downloaded badge.
- **Truthful likes everywhere.** Every client seeds liked-track ids from the
  engine and shows the accurate heart on each track, instead of resetting it.
- **Robust downloads.** Album/playlist downloads run with bounded concurrency and
  resume mid-file over HTTP Range, refresh expired URLs, and verify the byte
  count before finishing. Podcast episodes and long playlists now paginate fully.
- **System media surface.** Android and iOS lock-screen / MediaSession controls
  gain shuffle, repeat and skip; iOS shows a buffering state; Android gets
  lock-screen artwork.

### Changed
- **Live radio is sturdier:** a server that stalls after its headers reconnects after three target durations; a playlist that ends ends the play; a station that changes codec, rate or channels keeps its buffered audio and plays at the right pitch; 5.1 AAC is folded to stereo by channel position; a progressive MP4 behind a station plays through the episodes' M4A path and ends at its end; oversized or malformed playlists, keys and segments are refused instead of crashing or hanging.- **Playback trust.** Premium playback no longer silently downgrades to a
  30-second preview on a transient CDN hiccup (only genuine entitlement errors
  fall back). A failed track is no longer counted as a full listen or silently
  skipped. Synced lyrics no longer lead the audio — the reported position is
  compensated for the output device's buffered latency.
- **Podcasts** use a windowed, disk-backed buffer, so a multi-hour episode uses a
  bounded amount of memory instead of holding the whole stream in RAM; listening
  history distinguishes episodes from songs and keeps podcasts out of the music
  top-tracks/artists stats.
- **Android reliability:** manual next/previous honor shuffle and repeat; the app
  adopts the engine queue when it changes; swipe-from-recents no longer leaves
  zombie playback; audio resumes after a transient focus loss.
- **The Go module path is now `/v3`** (`go get github.com/Scharkenberg/PurpleDisc/v4`)
  and `make` also builds `purpledisc-mcp`.

### Fixed
- **Connect security &amp; lifecycle:** a token-protected LAN control server can no
  longer silently become open access on re-login or LAN rebind; connecting is
  gated on an authenticated check before local audio is stopped; switching
  devices stops the old one; logging out drops the previous account's remote
  route; the discovery responder no longer leaks or advertises a dead port.
- Repeat-All is no longer forwarded to a routed host in a way that trapped
  playback on a single track. The control API rejects malformed volume/seek/
  repeat/shuffle/sleep values and accepts negative user-upload track ids.
- **Engine:** concurrent downloads no longer share one temp file; short-EOF is
  treated as a resumable tear; several playback races (sleep end-of-track,
  gapless swap, device re-init after loss) are closed; the anti-click fade
  actually renders; the MCP server survives oversized/garbled input; LAN
  discovery retries a failed rebind and Discord shutdown is bounded.

## [2.2.3]

### Fixed
- **iOS build restored.** The gomobile iOS binding failed to compile because a
  couple of Go doc comments contained route globs ending in `/*` (e.g.
  `/play/mix/*`), which gomobile embeds into the generated Objective-C header
  and clang rejects under `-Werror` as a nested comment. Reworded the comments
  (`/play/mix/{track,artist}`, `/queue/{add,jump,remove,move}`); verified a clean
  `gomobile bind -target=ios` with no toolchain patching.
- **Release no longer fails on the optional manifest PR.** The packaging-manifest
  auto-PR step is best-effort now: when the repo disallows Actions from opening
  PRs, the release still succeeds (the manifests are updated in-job; open the PR
  manually or enable the setting).

## [2.2.2]

### Fixed
- **Lint-clean release.** Two `golangci-lint` findings in cgo packages (a
  `log.Fatal`-after-`defer` in the `examples/player` sample and a tagged-switch
  suggestion in the terminal queue view) are resolved. No behavior change — this
  is v2.2.1 with a fully green CI.

## [2.2.1]

### Added
- **Every native client now exposes the v2.2.0 features.** The macOS, Windows,
  GNOME, KDE, Android (phone + TV) and iOS apps gained, natively: **Start radio**
  from any track or artist, a **Recently played + listening stats** view,
  **download a whole album or playlist**, a **stream-cache size** setting, and
  **queue sync** so a remote controller and the engine's gapless hand-off see the
  app's real play queue. Previously these shipped only in the engine, the terminal
  client and the control API; now they're wired through the C-ABI / gomobile
  bindings into each GUI.
- New binding entry points backing the above: `DZTrackMixJSON`/`DZArtistMixJSON`,
  `DZHistoryRecentJSON`/`DZHistoryStatsJSON`, `DZDownloadAlbum`/`DZDownloadPlaylist`
  (and the gomobile equivalents), so third-party embedders can reach them too.

### Fixed
- **Windows stream cache.** The optional on-disk cache no longer fails when a
  track is replaced or evicted while it is being read (Windows refuses to rename
  over or delete an open file). Entries now use unique per-write filenames, so a
  replacement never touches the file a reader holds open; the superseded file is
  removed best-effort and any leftover reclaimed on the next start. Fixes crashes
  and cache-size drift on Windows.
- **Cross-platform CI is green again.** The test suite now passes on the
  Windows runner (the cache tests above, plus a tag-writing test that assumed
  Unix read-only-directory semantics), and the linter passes on the new code.
- **Downloaded files carry track number and year.** Album downloads now write the
  ID3 track number / year and FLAC `TRACKNUMBER`/`DATE` tags (populated from the
  album track listing), not just title/artist/album/cover.
- **Playlist export writes are flushed safely.** A failure while closing the
  `-export-playlist` output file is now reported instead of being silently
  dropped.

## [2.2.0]

### Added
- **Downloads are now a real library.** Saved tracks are tagged after download —
  ID3v2 for MP3, Vorbis comments for FLAC — including title, artist, album, track
  number and embedded cover art, so files land in any other player already
  labelled. New whole-album and whole-playlist batch downloads run sequentially
  with per-track progress, skip-if-already-saved, and continue-on-error, and each
  file is written atomically so an interrupted download never truncates a good one.
- **Start a radio from any song or artist.** A track or artist seed opens an
  endless personalized mix (alongside the existing Flow), reachable from the TUI
  (`m`), the control API (`/play/mix/track`, `/play/mix/artist`) and the MCP server.
- **Local listening history and a Stats screen.** Plays are recorded to a local
  log (never leaves the machine) with a Recently-played rail plus top tracks, top
  artists and total listening time over the last 30 days. Exposed over the control
  API (`/history/recent`) and MCP.
- **Playlist import & export.** Export any playlist to CSV, M3U or JSON; import a
  CSV (Exportify/Spotify style) or a plain "Artist - Title" list, resolved
  ISRC-first with a fuzzy fallback. Available as `-export-playlist` /
  `-import-playlist` on the TUI binary.
- **Optional on-disk stream cache.** When enabled (off by default, size-capped
  LRU), recently streamed tracks replay instantly and survive brief network drops.
  Content stays Blowfish-encrypted at rest. Configurable per client.
- **Push state updates over the control API.** A new Server-Sent Events endpoint
  (`GET /events`) streams player state to the bundled web remote and any control
  client the instant it changes, replacing one-second polling (with automatic
  fallback). `Client.Events(ctx)` is exposed in the SDK.
- **Remote queue management.** The control API and web remote can now add / play
  next, jump to, remove and reorder queue entries, and play an album directly
  (`/queue/*`, `/play/album`). The web remote renders a tappable queue.
- **Full artist pages and library actions in the TUI.** Artists open a sectioned
  page (top tracks, discography, related artists); `f` toggles like, `a` adds to a
  playlist, and playlists can be created, renamed and deleted. The queue view is
  interactive (jump, remove, reorder, play-next), local list filtering works
  (`ctrl+f`), and the terminal now supports the mouse (scroll, click-to-play,
  click-to-seek).
- **Gapless playback on Android and iOS.** The mobile apps now arm the next track
  through the engine's preload path instead of re-resolving on every advance.
  Android also gains a full artist-profile screen and a track download action.
- **SDK & MCP parity.** The public SDK re-exports the full control command set
  (EQ, sleep timer, repeat/shuffle, search, browse, queue, mixes, history, events)
  on both the local and Connect clients, and ships a runnable `examples/player`.
  The MCP server adds repeat/shuffle/sleep-timer, whoami, device discovery and
  targeting, and the queue/album/mix/history tools.

### Changed
- **Live radio is sturdier:** a server that stalls after its headers reconnects after three target durations; a playlist that ends ends the play; a station that changes codec, rate or channels keeps its buffered audio and plays at the right pitch; 5.1 AAC is folded to stereo by channel position; a progressive MP4 behind a station plays through the episodes' M4A path and ends at its end; oversized or malformed playlists, keys and segments are refused instead of crashing or hanging.- **Faster, more resilient streaming.** Playback starts as soon as enough audio is
  buffered instead of waiting for the whole file, so lossless tracks and long
  podcasts begin quickly; interrupted downloads resume mid-stream over HTTP Range
  (with entity-continuity checks) and re-resolve expired media URLs; large FLAC
  buffers are pre-sized to cut memory churn; and pause/stop/skip/seek now ramp out
  to avoid clicks.
- **Search runs concurrently.** The four search categories are fetched in parallel
  and tolerate a partial failure, so results arrive in one round-trip's time
  across every client.
- **Realtime audio DSP is vectorized.** Gain, fades, mixing and the equalizer
  process samples in bulk, lowering CPU on the audio path.
- **More robust LAN discovery.** Connect re-probes periodically, also probes
  configured peers over unicast (so multicast-filtered networks like VPNs work),
  and rebinds when network interfaces change.
- **Go module path is now `/v2`.** `go get github.com/Scharkenberg/PurpleDisc/v2`
  resolves the current release; the v2.x SDK is reachable to third-party
  developers again (v2 tags were previously invisible to `go get`). The SDK now
  documents an additive-only stability guarantee across minor versions.
- **Distribution.** CI runs the test suite on Linux, macOS and Windows with a
  coverage floor; release binaries are built reproducibly (`-trimpath`) with build
  provenance attestation; release notes are drawn from this changelog; packaging
  manifest checksums are updated automatically; and F-Droid/IzzyOnDroid metadata
  is provided for the Android app.

### Fixed
- **Control-API input validation.** Volume, seek, repeat, shuffle and sleep-timer
  values are strictly validated (rejecting NaN, out-of-range and malformed input
  with a `400`); pairing fails closed if the system RNG errors, and repeated bad
  pairing attempts are rate-limited per source rather than globally.
- **History and queue accuracy over the control API.** Stopping a track now
  records the listen, gapless track promotion updates now-playing correctly, and
  remote cursor alignment no longer corrupts the previous-track history.

## [2.1.2]

### Added
- **Foldable support on Android.** When the phone is half-open, the layout
  silently adapts around the hinge: in tabletop (flex) mode, Now Playing splits
  with artwork and synced lyrics on the upright half and the transport controls
  on the flat half; in book mode, Playlists and Liked Songs become a two-pane
  library — list on the left page, tracks on the right. Flat phones, cover
  screens and Android TV render exactly as before.

## [2.1.1]

### Added
- **Discord Rich Presence on Windows.** Now-playing status reaches Discord on
  Windows too, over the Discord IPC named pipe (previously Unix-only).

### Fixed
- **Remote playlist/album playback advances.** Starting a playlist or album from
  the control API or another device now plays through the whole list instead of
  stopping after the first track, via a shared engine-side playback queue.
- **Account switch no longer serves the old library.** Re-logging into a
  different account rebuilds the control server around the new session, so its
  browse endpoints stop returning the previous account's playlists/favorites.

### Changed
- **Live radio is sturdier:** a server that stalls after its headers reconnects after three target durations; a playlist that ends ends the play; a station that changes codec, rate or channels keeps its buffered audio and plays at the right pitch; 5.1 AAC is folded to stereo by channel position; a progressive MP4 behind a station plays through the episodes' M4A path and ends at its end; oversized or malformed playlists, keys and segments are refused instead of crashing or hanging.- **Hardened control-API pairing.** Pairing codes are now single-use and expire
  after 5 minutes, repeated failed attempts are locked out, and sessions are
  per-device revocable and dropped on an account switch.
- **Internal:** the FFI JSON DTOs are now shared between the desktop c-archive
  and the mobile binding (`internal/bridge`), locked by a golden wire-compat
  test; no client-visible format change.

## [2.1.0]

### Added
- **Fast, consistent search access across every client.** Android phone now has
  a first-viewport search bar, Android TV exposes complete track/album/artist/
  playlist results, the TUI preserves the screen that opened search, and the
  macOS, Windows, GNOME and KDE clients use the native `Cmd/Ctrl+F` shortcut to
  open and focus Search.

### Changed
- **Live radio is sturdier:** a server that stalls after its headers reconnects after three target durations; a playlist that ends ends the play; a station that changes codec, rate or channels keeps its buffered audio and plays at the right pitch; 5.1 AAC is folded to stereo by channel position; a progressive MP4 behind a station plays through the episodes' M4A path and ends at its end; oversized or malformed playlists, keys and segments are refused instead of crashing or hanging.- **Mobile UI states and accessibility.** iOS and Android now keep playback
  controls reachable on compact and landscape screens, provide clearer
  loading/empty/error/retry states, use larger labelled transport targets, and
  avoid redundant list spacing. New mobile copy remains localized across all
  seven supported languages.
- **Terminal layout responsiveness.** The TUI sizes content from the footer it
  actually renders, compacts shortcut hints and progress output on narrow
  terminals, clamps short viewports, and keeps Help usable when space is tight.

### Fixed
- **iOS state and mutation races.** Search, podcast search, artwork, seek,
  playback and volume updates no longer publish stale work; the web login no
  longer reuses the previous account cookie; playlist rename/delete/remove and
  add operations now confirm destructive actions and surface failures.
- **Android search routing and failures.** The existing phone search route is
  reachable, keyboard focus and clear/retry behavior work as expected, and
  engine/network failures are distinct from legitimate empty results on phone
  and TV.
- **Mobile binding builds.** `gobind` is now a pinned Go tool dependency, as
  required by current `gomobile`, so Android and iOS bindings can be regenerated
  reproducibly instead of relying on stale generated frameworks.

## [2.0.0]

### Added
- **Deezer Free accounts are now supported.** Logging in with a free (non-paid)
  Deezer account no longer blocks any client. A free account streams the **full
  library at 128 kbps, ad-supported** — exactly what Deezer's own web player does
  (`get_url` serves the full BF_CBC_STRIPE track at MP3_128 for free accounts).
  The engine requests only entitled formats (128/64/misc for free, adding
  320/FLAC for paid). Premium/HiFi are unaffected. The old "Premium required"
  block screen is gone from every client (TUI, macOS, GNOME, KDE, Windows,
  Android). If a specific track has no full-length source for the account,
  playback falls back to Deezer's 30-second preview (`StreamPlan.Preview`, marked
  in the UI) — the exception, not the rule.
- **Free-tier ads / play reporting, with an opt-out.** Like the official free
  tier, Purple Disc reports each play (`log.listen`) and reads the audio-ad
  cadence (`deezer.adConfig`) so plays are counted (crediting artists) and ads
  are driven server-side. Free-account settings on every client expose an
  **at-your-own-risk "Disable ads" toggle** (stops play reporting — ad-free but
  denies artists their play count and breaks Deezer's terms), with a disclaimer.
  Persisted via `$PURPLEDISC_DISABLE_ADS` / `ads-disabled.txt`; engine API
  `Client.NowPlaying`/`SetAdsDisabled`; exports `DZSetAdsDisabled`/`DZAdsDisabled`
  (+ gomobile mirrors). (The audio ad itself is served by a third-party ad
  network and is not fetched/played; the schedule hook is in place for the
  future.)
- **Download tracks to disk, on every client.** Save the current or selected
  track as a decrypted MP3/FLAC — TUI key `D`, and a "Download" action in the
  track menu of the macOS, GNOME, KDE, Windows and Android GUIs. The download
  folder is configurable and shared across clients (`$PURPLEDISC_DOWNLOAD_DIR` /
  `~/.config/purpledisc/download-dir.txt`, default `~/Music/PurpleDisc`).
  Downloads require a paid plan (a free account has no full-length source to
  save) and are refused for preview-only tracks. New engine API
  `Client.SaveTrack`, `internal/deezer.DownloadTrack`; exports
  `DZDownloadTrack`/`DZDownloadDir`/`DZSetDownloadDir`/`DZIsPreview` (corelib) and
  `DownloadTrack`/`DownloadDir`/`SetDownloadDir`/`IsPreview` (gomobile); public
  SDK gains `Client.SaveTrack`.

## [1.8.3]

### Changed
- **Live radio is sturdier:** a server that stalls after its headers reconnects after three target durations; a playlist that ends ends the play; a station that changes codec, rate or channels keeps its buffered audio and plays at the right pitch; 5.1 AAC is folded to stereo by channel position; a progressive MP4 behind a station plays through the episodes' M4A path and ends at its end; oversized or malformed playlists, keys and segments are refused instead of crashing or hanging.- **Android releases are now signed with a stable release key.** CI builds
  release-signed APKs (phone + TV) from a dedicated PKCS12 release keystore, so
  installs are proper release builds and upgrades across versions always match
  signatures. Falls back to the previous debug build when the keystore secret is
  absent. See `docs/ANDROID_SIGNING.md`.
- **Windows signing scaffolding** added (Azure Trusted Signing, opt-in via repo
  secrets) so `PurpleDisc.exe` can be Authenticode-signed against SmartScreen once
  a certificate is configured; inert until the secrets are set. See
  `docs/WINDOWS_SIGNING.md`.

## [1.8.2]

### Changed
- **Live radio is sturdier:** a server that stalls after its headers reconnects after three target durations; a playlist that ends ends the play; a station that changes codec, rate or channels keeps its buffered audio and plays at the right pitch; 5.1 AAC is folded to stereo by channel position; a progressive MP4 behind a station plays through the episodes' M4A path and ends at its end; oversized or malformed playlists, keys and segments are refused instead of crashing or hanging.- **macOS releases are now Developer ID signed and notarized.** The release
  workflow signs the `.app` with a hardened runtime, submits it to Apple's notary
  service and staples the ticket, so Gatekeeper opens it with no "unidentified
  developer" / "damaged" prompt and no quarantine dance. Signing activates only
  when the signing secrets are present, so forks and secret-less builds still
  produce the same unsigned zip. See `docs/MACOS_SIGNING.md`.

### Fixed
- The Windows `app.manifest` assembly version had been frozen at 1.6.0.0 since the
  1.6.0 release (the version bump matched the literal current version and silently
  missed once the file drifted); it now tracks the release version, and the bump
  script rewrites it value-agnostically so it can't freeze again. The AUR
  `.SRCINFO` source URL had the same class of bug and is fixed too.

## [1.8.1]

### Added
- **"No Internet" screen** (all clients): when the engine can't reach Deezer at
  launch or while browsing — DNS failure, connection refused, host/network
  unreachable or a timeout — the TUI and every GUI (macOS, iOS, Android phone +
  TV, Windows, GNOME, KDE) now show a dedicated **No Internet** screen with a
  **Retry** action instead of dropping the user back to the login/ARL screen. The
  session is kept, so recovering connectivity and retrying resumes where you were
  rather than forcing a re-authentication. The new screen is localized in all
  seven languages.

### Changed
- **Live radio is sturdier:** a server that stalls after its headers reconnects after three target durations; a playlist that ends ends the play; a station that changes codec, rate or channels keeps its buffered audio and plays at the right pitch; 5.1 AAC is folded to stereo by channel position; a progressive MP4 behind a station plays through the episodes' M4A path and ends at its end; oversized or malformed playlists, keys and segments are refused instead of crashing or hanging.- The shared Go engine now **distinguishes a network outage from an expired
  ARL**. `internal/deezer` classifies transport-level failures as the new
  `ErrNoNetwork` (exported through the SDK) separately from `ErrARLExpired`, and
  the FFI bindings surface it to the native apps (`DZLoginErrorKind` in the
  c-archive, `LoginErrorKind` in the gomobile binding). Previously a launch with
  no connectivity was misreported as "invalid or expired ARL" and pushed the user
  toward re-authenticating; it now correctly reads as an outage you can retry.

## [1.8.0]

### Added
- **Full UI localization** (all clients): the whole product — the TUI, the phone
  web remote, and the macOS, iOS, Android (phone + TV), Windows, GNOME and KDE
  apps — is now translated into six new languages alongside English: 简体中文
  (`zh`), हिन्दी (`hi`), Español (`es`), Français (`fr`), العربية (`ar`) and
  Русский (`ru`). Each client follows the system language and falls back to
  English, with a per-app **Language** setting to override it (the TUI reads
  `LANG` or its 🌐 Language menu); Arabic switches the GUIs to a right-to-left
  layout. Strings are localized natively per platform — Go JSON catalogs
  (`internal/i18n`) for the TUI, an inline dictionary for the web remote,
  `.lproj`/String Catalogs on macOS/iOS, `.resw` on Windows, gettext `.po` on
  GNOME, Qt `.ts` on KDE, and `values-*` resources on Android — each with the
  plural rules the language needs and the shared brand/UI terms kept consistent
  across all of them.
- **Translation contributor guide** (`docs/TRANSLATIONS.md`): per-client steps for
  adding or fixing a language, the shared-term glossary rule, and how to build and
  verify each client.

## [1.7.0]

### Added
- **10-band graphic equalizer** (all clients): peaking-filter bands at the classic
  31 Hz – 16 kHz octave centers, ±12 dB each, with ten presets (flat, bass boost,
  bass reducer, treble boost, vocal, rock, pop, jazz, classical, electronic — any
  manual tweak becomes "custom") and a ±12 dB preamp. The DSP runs in the shared
  Go engine's realtime path (lock-free, allocation-free biquad cascade), and the
  state persists engine-side, so the TUI (`E` toggle, `ctrl+e` preset), the
  macOS/iOS/Android (phone + TV)/Windows/GNOME/KDE apps, the phone web remote and
  the control API (`GET`/`POST /eq`) all see one shared equalizer. Exposed in the
  SDK (`player.SetEQ*`) and as `get_eq`/`set_eq` MCP tools.
- **Mono downmix** (all clients): folds stereo to mono for single-speaker setups
  and accessibility; lives next to the equalizer everywhere, independent of it.
- **Podcast episodes now carry their show name** over every client wire
  (`podcastName`), so episode lists can show it consistently.
- **Engine-side logout** on Android/iOS: signing out now also logs the engine
  out and shuts down the Connect host/web-remote servers, so the old account's
  library and credentials are no longer reachable over the LAN after a switch.

### Fixed
An audited sweep (every finding independently verified before fixing) across the
core and all eight clients:

- **Audio engine**: seeking works again in the last ~4 s of a track (and in
  short fully-decoded tracks); seeks no longer play 200–400 ms of stale pre-seek
  audio; crossfade no longer double-counts the incoming track's opening
  (position drift + every-other-transition overlap) and applies each track's own
  ReplayGain inside the fade window; switching output devices can no longer run
  two realtime callbacks at once; unplugging the output device falls back to the
  system default (or surfaces an error) instead of wedging in "Playing"; podcasts
  encoded at rates other than 44.1 kHz are resampled instead of playing at the
  wrong speed/pitch; track downloads use a dedicated HTTP client with sane
  timeouts and are cancellable (a stalled CDN read no longer leaks a goroutine +
  full track buffer); two races around gapless advance and sleep-timer re-arm.
- **Deezer client**: expired license tokens are refreshed and real `get_url`
  errors surfaced (no more blanket "track unavailable"); share URLs with query
  strings resolve to the right track; gateway errors during login are no longer
  misreported as "ARL expired"; REST/search error envelopes are checked instead
  of decoding as empty success; IDs are JSON-escaped in gw request bodies.
- **TUI**: browsing a track list no longer clobbers the live play queue;
  enabling the Web Remote preserves the configured token (MCP/token clients kept
  working); repeated Web-Remote toggles no longer leak servers; slow track
  resolves can't override a newer selection; stale preloads after
  shuffle/repeat changes; the device picker esc-trap; footer state after an
  end-of-track sleep stop; remote-screen lyrics key and quit-cleanup.
- **Queue/config**: shuffle now plays a true permutation (no repeats-before-
  exhaustion, honors repeat-off, reshuffles on repeat-all) and records manual
  jumps in history; config writes are atomic (a crash can't truncate the control
  token and silently downgrade auth); IPv6 Connect peers work; `false`/`no`
  disable values parse correctly; log-level parsing is case-insensitive.
- **Control API**: Host-header validation blocks DNS-rebinding against the
  localhost no-auth mode.
- **MPRIS**: no longer crashes the app when the D-Bus connection drops; Pause()
  pauses instead of toggling; Seeked is emitted; per-track `mpris:trackid`;
  redundant PropertiesChanged storms stopped; Quit() works.
- **Discord**: connecting no longer blocks the player loop; the IPC socket is
  drained (no more buffer-full stalls); progress updates after seeks and on
  repeat-one; 1-character titles and empty-artist pause states render correctly.
- **macOS**: gapless/crossfade auto-advance no longer snaps the UI back to the
  previous track; Connect-routed transport controls moved off the main thread
  (no more 15 s beachballs); browsing Playlists/Search no longer wipes the play
  queue; opening Settings doesn't silently rewrite the control-API config;
  volume stays in sync with remote changes; stale gapless preloads are cleared
  on shuffle/repeat; web-login retry works after a failed ARL verify.
- **GNOME**: Play/Pause during a podcast episode pauses (instead of starting an
  unrelated queue track); Connect-routed transport + disconnect calls moved off
  the GTK main thread; now-playing metadata no longer blanks after a race;
  playlist names render literally (Pango markup injection); manual-ARL login
  re-enables after use; MPRIS Next honors shuffle/repeat; duplicate playlist
  rows from stale fetches; dead Play button after the queue finishes.
- **KDE**: two use-after-frees (podcast cover-art callbacks, login-helper crash
  path) and one at-quit crash; Connect-routed transport moved off the GUI
  thread; Settings OK no longer silently disables an active Phone Remote.
- **Windows**: media keys / SMTC overlay work on .NET 8 (interop used an
  interface type that throws on .NET 5+); Connect-routed transport moved off the
  UI thread; concurrent track starts serialized (no more wrong-track races with
  stale preloads); Settings apply-on-LostFocus no longer kills an active Phone
  Remote; stale search/navigation responses can't overwrite newer pages.
- **Android**: playback survives backgrounding (foreground media service +
  MediaSession + audio focus — pauses for calls, resumes after); Podcasts work
  (wire-contract mismatch made every list come back blank); Connect-routed
  controls no longer freeze the UI (ANR); sign-out isn't undone by a stale
  WebView cookie; double-advance race after manual track selection; TV error
  states show a Retry instead of a blank screen; queue empty-state layout.
- **iOS**: audio session handling reworked — playback recovers after phone
  calls/Siri/other apps (interruption + route-change handling), the session
  activates on play instead of at launch (no longer pauses other apps' music on
  open), and the engine's output is suspended when idle so the app can actually
  sleep in the background; repeat-one no longer halts at end of track; Connect
  discovery works on physical devices (multicast entitlement); podcast episodes
  show real durations; artwork fetches no longer block transport controls;
  manual track selection can't be skipped by a stale finish signal; image cache
  is bounded and responds to memory pressure.
- **MCP server**: JSON-RPC compliance (parse-error responses, notification
  handling, non-zero exit on stdin failure).
- **SDK**: `DownloadTrackContext` (cancellation + timeouts); Connect host
  startup no longer leaks a server on partial failure; same-account auth and
  device-label documentation/behavior fixes; example data races fixed.
- **Packaging/CI**: AUR/Homebrew/winget/Flatpak manifests track releases again
  (were pinned at 1.0.0); Android release APKs support a stable signing key via
  repo secrets (upgrades across releases); KDE flatpak launches from the app
  menu; unified-build icon names; release-checksum job no longer emits a stale
  self-reference on re-runs; `make cross` Windows target fixed for the cgo
  audio engine.
- **Version reporting**: the desktop GUIs' embedded engine and the MCP server
  reported 1.5.2 on 1.6.0 builds (perpetual false "update available" banner);
  all version constants now track the release.

## [1.6.0]

### Added
- **Sleep timer** (all clients): a core-owned countdown that pauses playback
  after a chosen interval — Off / 15 / 30 / 45 / 60 minutes, or **at the end of
  the current track**. It fades the audio out smoothly over the last few seconds
  before pausing. Because the timer runs on the audio engine's own clock in the
  shared Go core, every client shows the same behavior: the TUI (`T` to cycle),
  the phone web remote (a Sleep button), and native controls in the macOS, iOS,
  Android (phone + TV), Windows, GNOME and KDE apps. Also reachable over the
  control API (`POST /sleep`) and the SDK.
- **Perceptual volume taper**: the volume control now follows a cubic (perceptual)
  curve instead of a linear one, so the slider feels natural across its whole
  range instead of jumping to near-full loudness in the bottom third. The public
  0–1 volume API is unchanged, so every client inherits the fix with no UI work.
- **Anti-click micro-fades**: a ~12 ms ramp is applied after a playback
  discontinuity (track start, resume, seek/scrub) to eliminate the click/pop that
  cutting into a fresh waveform used to produce. Pure core polish; all clients.

### Fixed
- **ReplayGain with gapless**: after a gapless track change the engine kept
  applying the *previous* track's ReplayGain, so every gaplessly-advanced track
  played at the wrong loudness. The per-track gain is now recomputed on the swap.
- **ReplayGain toggled mid-track**: enabling ReplayGain during playback now takes
  effect immediately instead of only on the next track.
- **Shuffle/repeat vs. gapless preload (TUI)**: toggling shuffle or repeat after
  the next track had already been preloaded could desync the queue pointer from
  the audio (footer/now-playing/lyrics/MPRIS showed a different track than was
  playing). The finish handler now advances deterministically to the preloaded
  track, and toggling shuffle/repeat invalidates and re-issues the preload.
- **Connect remote auto-advance (mobile)**: when playback was routed to another
  device, a track ending was only observed by the status poller, which never
  fired the auto-advance — so remote playback halted after each track. The poller
  now detects the track-end transition and advances, matching the desktop engine.
- **Crash/data race in device discovery (macOS/GNOME/KDE/Windows)**: the shared
  control-server pointer was read without its lock while the settings toggles
  could null it, a data race that could nil-dereference and crash the GUI across
  the cgo boundary. The read is now taken under the lock. Same unlocked read fixed
  in the mobile discovery path.
- **Empty device picker on discovery error**: a transient/partial LAN discovery
  error discarded the manually-configured (VPN/Tailscale) peers too, leaving the
  picker empty. Configured peers are now always returned.
- **Redirect cap**: the Deezer HTTP client had its 10-redirect safety limit
  disabled by a custom redirect policy; the cap is restored so a misbehaving host
  can't loop until the timeout.
- **Discord RP hang**: the IPC handshake read had no deadline while holding the
  presence lock, so a stale/foreign `discord-ipc` socket could block shutdown. A
  read deadline is now set on the handshake.
- **Pairing code no longer accepted via query string** (control API): the 6-digit
  pairing credential is read from the request body only (matching the module's
  header/body-only policy), so it can't leak into proxy logs, history or Referer.
- **Crossfade allocation**: the crossfade path allocated a buffer on every
  realtime audio callback; it now reuses a scratch buffer to avoid RT-thread
  churn.
- **macOS**: switching accounts no longer stacks duplicate 0.4s polling timers or
  duplicate media-key handlers (Next/Prev used to jump two tracks after a switch).
- **iOS**: the app version was stuck at 1.5.1 in the committed Xcode project; it
  now tracks the release.
- **Android**: the Now-Playing heart now reflects the track's real favorite
  state on entry (instead of always empty), and the login WebView (phone + TV) is
  destroyed when its screen leaves composition to stop leaking the renderer.
- **Windows**: switching accounts while on Home now refreshes Home for the new
  account, and the login WebView2 is closed so it doesn't leak browser processes.
- **GNOME**: shuffle and repeat-all now actually work for local playback (they
  used to only light up the buttons); the Settings/device combo models no longer
  leak; the About/meson version is corrected.
- **KDE**: fixed two use-after-free crashes where the Settings update-check and
  the login ARL-verify could touch a dialog that had already been dismissed.

## [1.5.2]

### Added
- **Android TV**: a second Gradle flavor (`tv`, app id `dev.scharkenberg.purpledisc.tv`)
  ships a D-pad-driven, 10-foot Compose UI on the leanback launcher. A
  Netflix/YouTube-style **left navigation rail** (Home / Search / Library /
  Settings) that expands with labels on focus; a cinematic **featured hero**;
  focusable poster shelves (Flow / Made-for-you / Charts / Albums / Playlists);
  album & playlist **detail** pages; a full **Settings** screen; and a now-playing
  bar with a progress bar and Material transport controls. Reuses the same engine,
  `AppViewModel` and `PlayerController` as the phone app; no `androidx.tv`
  dependency. Built with `assembleTvDebug` (phone app is `assembleMobileDebug`).
- **WebView sign-in on Android TV**: log in with your real Deezer account and the
  ARL is captured automatically — no token to type on a remote (manual-paste
  fallback kept).
- **Android remote settings** (phone + TV): Settings now has an *Purple Disc
  Connect — make this device reachable* toggle (advertise as a Connect host, with
  the LAN address shown) and a *phone remote* toggle with QR + pairing code, plus
  a *play on another device* picker (discover / connect / disconnect). All persist
  and are re-applied after login.

### Fixed
- **Android audio settings now persist**: quality, ReplayGain, gapless and
  crossfade are saved to preferences and re-applied after login, so they no longer
  reset on relaunch (same fix as iOS in 1.5.1). Applies to the phone and TV apps.

## [1.5.1]

### Added
- **iOS app** (8th client): a native SwiftUI iPhone app — Apple-Music-style, with
  **Liquid Glass** (iOS 26, material fallback below), lock-screen controls, Home,
  browse/search, Connect and the phone remote. Built via a gomobile xcframework.
- **Update check**: every client checks GitHub for a newer release on launch and
  shows a dismissible "update available" notice + a "Check for updates" action.
  It only notifies and links the download — never installs anything.
- **Remote control in Settings**: the control API / phone remote is now editable
  in each desktop client's Settings (enable, LAN, token), on top of the env vars
  / config files. New engine API `DZControlConfigJSON` / `DZSetControlConfig`.

### Changed
- **Live radio is sturdier:** a server that stalls after its headers reconnects after three target durations; a playlist that ends ends the play; a station that changes codec, rate or channels keeps its buffered audio and plays at the right pitch; 5.1 AAC is folded to stereo by channel position; a progressive MP4 behind a station plays through the episodes' M4A path and ends at its end; oversized or malformed playlists, keys and segments are refused instead of crashing or hanging.- Reworded UI copy across all clients to be terser and more native (fewer
  marketing-y strings), and removed the "HiFi falls back to MP3" note from the
  quality options.

### Fixed
- **Home** now loads after login on GNOME/KDE (was empty when the sidebar's first
  row was current before sign-in).
- **Repeat/shuffle over Purple Disc Connect** now take effect: the controller
  auto-advances when the remote finishes a track and applies repeat/shuffle.

## [1.5.0]

### Added
- **Home screen**: the GUIs now open on a native Home page instead of going
  straight to Liked Songs — a time-based greeting, quick-pick cards (Liked ·
  Flow · Charts · Podcasts), a "Top Tracks" rail and a "Your Playlists" rail.
  Backed by a new engine aggregator (`DZHomeJSON` / gomobile `Home()`).

### Security
- **Continuous fuzzing**: native Go fuzz harnesses for the BF_CBC_STRIPE decrypt
  and FLAC decode paths, wired into CI via ClusterFuzzLite (OSS-Fuzz's engine).
  Added `SECURITY.md` (private reports through GitHub's vulnerability reporting) + `docs/FUZZING.md`.

## [1.2.0]

### Changed
- **Live radio is sturdier:** a server that stalls after its headers reconnects after three target durations; a playlist that ends ends the play; a station that changes codec, rate or channels keeps its buffered audio and plays at the right pitch; 5.1 AAC is folded to stereo by channel position; a progressive MP4 behind a station plays through the episodes' M4A path and ends at its end; oversized or malformed playlists, keys and segments are refused instead of crashing or hanging.- **Native player bars**: the now-playing/transport bars now feel like real
  native audio players — native platform icons instead of text/emoji, with
  tooltips.
  - **KDE**: Breeze theme icons throughout (like → `emblem-favorite`, lyrics/
    artist/shuffle as icons, "Repeat: Off/All/One" text → a stateful repeat icon,
    📡 → `network-wireless`, "Vol" → a volume icon), and the explicit emoji → a
    small "E" badge.
  - **Windows**: a Groove-Music-style transport — cover + title/artist on the
    left, the controls centered with play/pause as a filled accent circle and the
    seek bar + times directly under it, and lyrics/artist/connect/volume on the
    right (Repeat/Lyrics/Artist now Segoe Fluent icons).
  - **GNOME**: already native; added the missing transport tooltips.

## [1.0.2]

### Added
- **Public Go SDK**: the engine is now a public library you can build on —
  `sdk/deezer` (Deezer API + track decode/download), `sdk/connect` (Purple Disc
  Connect LAN discovery + drive/host a device), `sdk/control` (control server +
  client and phone web remote), and `sdk/player` (in-process playback, cgo).
  Symmetric in/out APIs, runnable `examples/`, and full docs in `sdk/README.md`.

## [1.0.1]

### Added
- **Phone web remote**: control playback from your phone's browser on the same
  Wi-Fi, paired with a QR + 6-digit code. Opt-in, LAN-only; transport +
  now-playing (play/pause, prev/next, seek, volume, repeat, shuffle). On every
  client (TUI + all GUIs).

### Fixed
- **Purple Disc Connect — disconnect**: disconnecting a device now stops playback
  on it instead of leaving it playing unattended.
- **Purple Disc Connect — Artist/Lyrics**: now resolve to the track actually
  playing on the connected device (previously showed the wrong track, or nothing).
- **Purple Disc Connect — repeat/shuffle**: changes are now forwarded to the
  connected device.
- **Podcasts**: playing an episode after a song now shows the episode's
  now-playing info (title / show / artwork) instead of the previous track's.

## [0.6.0]

### Added
- **Premium-only enforcement**: Free accounts are now blocked behind a clear
  "account not supported — subscribe to Deezer Premium" message (TUI + all GUIs).
- **Explicit "E" badge** on tracks across every list (TUI + all GUIs), parsed
  from Deezer's explicit-content flag.
- **Re-login / switch account** on demand in all four GUIs.

### Changed
- **Live radio is sturdier:** a server that stalls after its headers reconnects after three target durations; a playlist that ends ends the play; a station that changes codec, rate or channels keeps its buffered audio and plays at the right pitch; 5.1 AAC is folded to stereo by channel position; a progressive MP4 behind a station plays through the episodes' M4A path and ends at its end; oversized or malformed playlists, keys and segments are refused instead of crashing or hanging.- **macOS GUI audio backend → oto**: malgo's CoreAudio callback was unreliable
  inside the c-archive GUI (choppy MP3/FLAC); the macOS GUI now uses oto (smooth).
  Output-device selection is malgo-only, so it's unavailable in the macOS GUI;
  the TUI and GNOME/KDE/Windows keep it.
- Playback now buffers the full track + prebuffers ~2s before starting, fixing
  the choppy intro / streaming glitches.

### Fixed
- **KDE login**: the Deezer web login runs in a separate `purpledisc-login`
  helper process (QtWebEngine out-of-process), so it works in the dlopen'd
  unified launcher and can't crash the app (manual ARL remains a fallback).

## [0.5.0]

### Fixed
- **macOS GUI choppy audio**: malgo's CoreAudio period defaulted to ~10ms, so Go
  GC pauses in the GUI process delayed the realtime audio callback and underran
  the device. Use a larger device period (~400ms) so playback coasts through GC
  pauses. (Confirmed fixed on macOS.)
- **KDE login web view**: clicking "Log in with Deezer" closed the window —
  QtWebEngine's GPU process crashes on Wayland/KDE. Force software GPU
  (`QTWEBENGINE_CHROMIUM_FLAGS=--disable-gpu`) so the login web view starts; the
  view also no longer collapses to 0px. Added a File → "Log in / Switch account…"
  action to reach login when already signed in. Manual ARL remains a fallback.

## [0.4.1]

### Fixed
- **Choppy audio** (reported on macOS): the PCM ring did a full-buffer memmove
  under its lock on every audio callback, starving the decoder and underrunning
  the buffer. Replaced with a true circular buffer + a lock-free (atomic) audio
  callback, with ~4s of buffer headroom.
- **KDE login window never appeared**: `startLogin()` ran inside the MainWindow
  constructor and exec'd the modal login dialog (a nested event loop) before the
  window was shown, blocking construction. It now runs after the event loop starts.

## [0.4.0]

### Added
- **One-click login**: each GUI embeds a Deezer web view (WKWebView / WebKitGTK /
  QtWebEngine / WebView2) that captures the `arl` cookie after sign-in — no more
  pasting an ARL by hand (manual entry kept as a fallback).
- **Library editing**: like/unlike tracks; add/remove playlist tracks; create,
  rename and delete playlists. (gw `favorite_song.*` / `playlist.*`.)
- **Deezer Flow** — personalized endless stream.
- **Podcasts** — search shows, list episodes, play (plain/unencrypted stream).
- **Artist pages** surfaced from search/charts; **charts** now show albums,
  artists and playlists (not just tracks); search returns artists.
- **New audio engine (malgo / miniaudio)**: streaming buffer (faster start),
  **output-device selection**, **gapless** transitions, **crossfade**
  (experimental), seek and ReplayGain. Replaces oto (now cgo on every platform).
- New C API: write ops, `DZFlowJSON`, podcast + audio-device + gapless/crossfade
  exports; `DZSearchJSON` now includes artists.

### Notes
- Output-device selection required the audio-backend swap to malgo; playback
  paths are runtime-tested by users (CI compiles all platforms incl. cgo).
- Packaging: AUR, Flatpak and winget manifests added (alongside Homebrew).

## [0.3.0]

### Added
- **Shared playback queue** (`internal/queue`): shuffle / repeat (off·all·one) /
  prev-history are now defined once and unit-tested, used by the TUI and exposed
  for frontends instead of being re-implemented per UI.
- **Account tier detection**: login now parses the plan name and HQ/HiFi
  entitlements. The TUI shows "Logged in as <name> · <offer>" and warns when the
  selected quality exceeds the plan. New C API: `DZAccountJSON`.
- **Expired-ARL handling**: `deezer.ErrARLExpired` distinguishes a dead cookie
  from a network error, with a clear re-login prompt in the TUI.
- **Charts**: global top tracks / albums / artists / playlists via REST `/chart`.
  TUI menu entry + `DZChartsJSON`.
- **Artist profiles**: top tracks, discography and related artists via REST
  `/artist/*`. Artist results in search; `DZArtistTopJSON` / `DZArtistProfileJSON`.
- **Lyrics** (synced when available) via `song.getLyrics`. TUI lyrics screen
  (key `l`) that auto-scrolls/highlights with playback; `DZLyricsJSON`.
- **ReplayGain** loudness normalization (attenuate-only) using the track GAIN
  field. Toggle `R` in the TUI; `DZSetReplayGain` / `DZReplayGain`.
- **Resume playback**: the last track + position is saved and offered as a
  "Resume" entry on the home screen.
- **Queue view** (key `u`) and **Help screen** (key `?`).
- **Vim keys**: `j`/`k` move, `g`/`G` jump to top/bottom.
- **Themes**: cycle color schemes with `t` (deezer · ocean · sunset · mono · matrix).
- **Podcast-ready playback**: the player can play plain (unencrypted) CDN streams.
- **Leveled file logging** (`internal/log`), level via `$PURPLEDISC_LOG`, written
  to `purpledisc.log` (never stdout, so the TUI is unaffected).
- **CI**: build · vet · `go test -race` + coverage · golangci-lint · govulncheck,
  plus Dependabot for Go modules and GitHub Actions.

### Notes
- Fuzzy search was already provided by the Bubbles list default filter (`/`).
- Native GUI wiring for the new C API functions (Swift/Qt/GTK/WinUI) is pending.

## [0.2.0]
- 6 clients (TUI + macOS/GNOME/KDE/unified-Linux/Windows GUIs), unified Linux
  launcher, HiFi/FLAC, OS media controls, settings, output info, seek/quality keys.
