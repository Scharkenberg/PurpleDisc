# Energy

What the apps cost while they run, measured, and the budget per state. `scripts/measure-energy.ps1`
takes the Android numbers again.

## How it is measured

Android: the Android TV emulator (`tv_api36`, x86_64, release build signed with the debug key),
signed in, the app in the background. A thread's wakeups are its context switches, voluntary and
not, read from `/proc/<pid>/task/*/status` before and after a 30-second window. The emulator
shows the app's own work; a phone adds the radio, which the emulator does not show (see Network).

## Android, in the background

| State | Before 2026-12-12 | Ring batching | Patched malgo (100 ms callbacks) | Manager by deadline | Ring in C | Budget |
| --- | --- | --- | --- | --- | --- | --- |
| Signed in, nothing played | 148 (the audio thread alone 135) | 5 | 5 | 2.1 | 1.9 to 2.6 | 5 |
| Playing (steady) | 99 (audio thread 36, one Go thread 40) | 71 (audio 42, Go 18) | 56.5 (audio 17.5, Go 29) | 48.4 (audio 17.3, Go 25.4) | 21.9 to 24.8 (audio 16.5, Go 3 to 5) | 25 |
| Paused | 3.6 | 0.3 | under 0.5 (0 in that run) | 1.1 (8 s after the pause) | 0 to 0.4 (2.2 in one of five runs) | 0.5 |

The first 30 seconds of a track just started cost more (129 a second in one run: the download,
decryption, the cache file and the decoder filling its buffer); the playing row is measured
40 seconds into a track.

What changed, in order:
- The audio output opens only while music plays; it was open from sign-in on, pulling silence.
- The decoder refills its 4-second buffer when a quarter of it is free (`pcmRing`), not after
  every device callback.
- AAudio is asked for 100 ms callbacks in a 200 ms buffer (`third_party/malgo`); it chose about
  25 ms by itself.
- The background poll of the app waits for the engine (`WaitChange`) instead of reading it every
  second; the engine's manager wakes a few times per track for what is due instead of once a
  second (`tickFor`).

After the hosts wait for the engine (batch 66, C1; the same build, the TV emulator): nothing
played, the app shown 0.5 a second, in the background 2.1; playing in the background 48.4
(audio thread 16.5, one Go thread 26.5); paused in the background 0, paused and shown 0.

Playing is over its budget. Traced (perfetto v59.1, `sched_switch` and `sched_waking` for 10 s of
background playback on the TV emulator, the release build; `trace_processor_shell` over
`thread_state` and its waker):

| Thread | Runs in 10 s | Woken by |
| --- | --- | --- |
| one Go thread | 220 (278 µs each on average) | the AudioTrack thread 99, a timer 84 |
| AudioTrack (AAudio's callback thread) | 157 | a timer 71, audioserver's mixer 43 |
| the other Go threads, binder | under 20 each | |

Every 100 ms callback enters Go from the AudioTrack thread; on its way back to C the runtime
wakes its monitor thread (sysmon, which sleeps while no goroutine runs), which runs, sleeps
about 1.6 ms on a timer, runs again and sleeps until the next callback: the two wakes per
callback of the Go thread (sequence counts: callback then timer 66 times, 1.6 ms apart; timer
then callback 65 times, 98 ms apart). No goroutine is readied by the callback: the decoder is
woken by the buffer only once a quarter of it is free. The runtime offers no setting for its
monitor, so these wakes follow the callback rate. The AudioTrack thread's own are AAudio's
legacy path: about 7 timer wakes and 4 from the mixer a second besides the 10 callbacks.

What brought playing to the budget: a ring in C (`internal/audio/cring.go`) that the device
callback plays without entering Go, through a data hook in malgo (`third_party/README.md`).
While the app is out of sight (`SetBackground`, from the Android poll), Go renders up to 4 s
ahead into it and tops it up when 1.5 s is left, so the engine runs about every 2.5 s instead of
ten times a second. In sight, Go renders at each callback as before, so the equalizer and the
other settings are heard at once; the device plays what the ring holds first, then Go. The
controls act on the ring at once: pause ramps it out and holds it (resume plays on from it), a
seek, skip or stop ramps it out and drops it, the volume is applied in C as it plays. The
position, the end of a track (its hand-over and the next track's title) and the sleep timer's
fade count what the ring holds and the device has not played.

Measured (the same build, the TV emulator, the app in the background), consecutive windows of
10 to 20 s through steady playback: 22.1 to 27.2 wakeups a second with a 2 s ring, 21.9 to 24.8
with the 4 s ring (the audio thread about 16.5, the Go threads about 3 to 5). The first window
after a play from a cold start was 35.9.

Across the end of a track (10 s windows, the same build): the manager used to tick every 40 ms
through the last 30 s of every track, as the preload hook's span still counted after the hook
ran and the decoder's end of file forced fast ticks: about 150 a second for those 30 s. Now the
hook's span counts until it runs and, once decoded, the time left is what the buffers hold:
22 to 30 a second there too. The measuring script waits 40 s after the play before its playing
window, out of the start of the track.

### Across a track

Traced (perfetto, 230 s of Flow in the background on the TV emulator, the release build; runs of
the app's threads in 5 s buckets, `trace_processor_shell` over `thread_state`), what a track costs
above steady playback:

| | Before | One thread | + 64 KB marks | + 256 KB marks |
| --- | --- | --- | --- | --- |
| Next track's download (the preload) | ~1,470 | ~980 | ~480 | ~405 |
| Track change | ~350 | ~210 | ~210 | ~210 |
| Steady playback, a second | 22 | 21 | 21 | 21 |
| The whole 230 s, one track change | 7,051 | 6,172 | | 5,717 |

The download's wakes were Go's: the threads woke each other at every hand-over (the network
read, the body, the file, the decoder: about 600) and the network woke them at every arrival,
each arrival also waking the runtime's monitor, which then polls on a timer (about 950).
- One thread: out of sight, the Android engine runs on one (`GOMAXPROCS`, `SetBackground`), so
  the hand-overs stay on it. Nothing it does then needs more; in sight it gets them all back.
- Marks: on Android and Linux a stream's socket has a receive low-water mark
  (`internal/deezer/lowwater.go`): it wakes the engine once up to 256 KB are waiting, not at
  every arrival. Not for the first 256 KB, so a track starts as soon as before; never more than a
  quarter of the socket's buffer, so the TCP window is not held back; always 128 KB under what
  the body still owes, as the transport holds some of it above the socket (HTTP/2 frames of at
  most 16 KB, a TLS record or two), so the end always arrives. Checked on the emulator's kernel
  over HTTP/1.1 and HTTP/2.
- The track change: the manager wakes once when the last buffered audio has played, not every
  40 ms through the last 2 s (the next track is joined sample by sample in `render` either way).

What remains of a track change is the app's: the media session and its notification (the main
thread and `system_server`), the TV launcher reading the session (`mediashell`, also about 1.5 a
second in steady playback, TV only), the cover for the notification, and the listen report,
which goes as Deezer's web player sends it, with the next track. Steady playback is AudioTrack's
own thread (16 a second: the 10 callbacks and its legacy path's timers and mixer wakes).

### The audio path and the pause

Android asks AAudio for its power-saving mode (`AAudioDeviceConfig.PowerSaving`, through the
malgo patch): the deep-buffer output, whose mixer and audio hardware wake less often than the
primary output's, as music players use. Checked on the TV emulator: the stream carries the
deep-buffer attribute (`dumpsys media.audio_policy`, `Flags: 0x200`); the emulator has no such
output and mixes it on the primary one, so what it saves shows on a phone, not here.

Its longer delay would be heard on a pause, which ramped out in the ring and then closed the
stream, and a close plays the stream's whole queue out first. A pause now pauses the stream
itself (`Device.Pause`): it keeps what it queued, asks for no audio and runs no callback, and
AudioFlinger ramps it out within a mixer period; the resume plays on from the queue, ramped in.
The paused stream stays open, as it costs nothing (measured: 0 wakeups a second paused in the
background, the track paused in `dumpsys media.audio_flinger`); a seek, skip or stop while paused,
a new route or a lost device let it go, and the next play opens one afresh.

## Network (phones)

Measured on the TV emulator (received bytes of its network interface each second from the play,
one 3.8 MB track): 1970 and 1902 KB in the first two seconds, then 4 KB once and 1 KB once in the
next 38 (the listen report and the track's details), otherwise nothing: a track comes in one
burst and the radio can sleep for the rest of it. A Connect device's state comes over its event
stream, which sends a frame only when something changes beside the clock, instead of a request a
second. By the code: idle connections close after 12 s on phones, before their first HTTP/2
ping at 15 s (`deezer/transport.go`); the live socket's TCP probes come every 2 minutes, not 15 s
(`deezer/live.go`); a podcast's bookmark is written every 5 minutes on phones, not every 30 s.

### Fewer wakes in the background (batch 68)

A phone's cellular radio stays at full power for seconds after each transfer (Android's
[network access guide](https://developer.android.com/training/connectivity/network-access-optimization)),
so what counts is how often the app wakes it, more than how much it moves. By the code, each
covered by a test:

- **One wake per track.** With gapless or crossfade on (the default), the next track used to come
  30 s before the end, apart from the listen report sent at the start: two wakes per track. Out
  of sight it now comes as the track starts, with the report (`preload.Attach`,
  `TestNearEndBackgroundRunsAtTrackStart`). In sight nothing changes, as a skip there is likelier.
- **The live socket closes when there is nothing to pause.** It exists to pause this player when
  another of the account's players starts. Out of sight and not playing for a minute it closes,
  ending its TCP probes, which the kernel sends every two minutes even while Android has frozen
  the app; a play or the app's return opens it again, and a start made meanwhile is announced as
  it opens (`engine/elsewhere.go`, `TestLiveSocketParksOutOfSight`).
- **No history reads out of sight.** While another player of the account plays, its track was
  followed by reading the listening history every 10 s, also with nobody looking; now only in
  sight (`TestElsewhereFollowWaitsOutOfSight`).
- **The notification's cover through the engine.** Media3's own loader opened a second HTTP stack
  and downloaded each cover again, which the widget and the cover's color had just fetched; it now
  comes from the engine's picture cache on the engine's connections, decoded at 512 px
  (`EngineBitmapLoader`).
- **The Downloaded page stops reading in the background.** Its per-second progress read went on
  while the app was away on that page; it now waits until the page is in sight.
- **The new-releases check runs with other jobs.** Every 6 hours with a 3-hour flex window and its
  expected size (32 KB), so the system can run it when it already wakes the device and network
  for another app, as Android's [JobInfo](https://developer.android.com/reference/android/app/job/JobInfo.Builder#setPeriodic(long,%20long))
  allows.

Looked at and left: the Go garbage collector (measured: the FLAC decoder allocates 7 times and
354 bytes per 2.9 ms call, MP3 3 times, so a laxer collector saves next to nothing); AAudio already
asks for the power-saving deep-buffer output with 100 ms callbacks; a wake lock or Wi-Fi lock of
its own would add, not save (AudioFlinger keeps the device awake while it plays).

## Desktops

Minimized or hidden, the Windows, Win32, GNOME and KDE apps switch the engine to the background
(`DZSetBackground`, `engine.SetBackground`) as Android does: the device plays a ring in C filled
4 s ahead instead of entering Go at every callback, and the engine runs on one thread. The ring
is a hook on miniaudio's data callback, so it serves WASAPI, PulseAudio and ALSA alike. macOS
and iOS switch the engine to one thread when out of sight (the app's occlusion state, the scene
phase); their output (oto, AudioQueue) calls into Go at each buffer and has no ring in C.

Measured on the Win32 app (32-bit, Windows 11, 2026-12-13), 30 s windows per state, the audio
session's state read with each window (1 = sound playing) so a state is what it says. The build
without the switch is the same source with the two `engine.SetBackground` calls removed.
Context switches are summed over the process's threads, each thread named by its start address
(`NtQuerySystemInformation`, `NtQueryInformationThread`); CPU is user plus kernel time. Playback
ran at 10 % in the Volume mixer for the test binary's session alone
(`scratchpad: deskthreads.ps1`, `sessionvol.ps1`).

| State | Without the switch: switches/s, CPU ms/30 s | With it |
|---|---|---|
| Stopped, visible | — (not reached: that run resumed at start) | 8.3, 0 |
| Stopped, minimized | — | 10.3, 0 |
| Playing, visible | 308.5, 406 | 304.7, 187 |
| Playing, minimized | 256.2, 281 | 133.2, 172 |
| Paused, minimized | 5.5, 0 | 7.2, 16 |
| Paused, visible | 6.9, 63 | 24.7, 31 |

Where the 133 a second of minimized playback go (with the switch):

| Thread | Switches/s | What it is |
|---|---|---|
| The audio device's thread (miniaudio's WASAPI worker, 2 threads at one start address while playing) | 101.6 | WASAPI's shared-mode engine period of 10 ms: the device event fires 100 times a second whatever buffer is asked for. With the ring it returns in C; a shared-mode stream cannot ask for a longer period, only exclusive mode can. |
| The Go runtime's threads (11) | 19.4 (137.2 without the switch) | The ring feeder topping up every few seconds, the manager's few wakes per track, the runtime's monitor. |
| The window's thread | 12.2 | The minimized window's 1 s tick (the title and the episode list's advance) and the messages it posts. |

Visible, playback costs the same with or without the switch (305 against 309 a second), as
intended: in sight every callback renders in Go so the equalizer is heard at once. Paused and
stopped cost under 25 a second in every case; the device is let go 10 s after a pause.

Not measured yet: the WinUI app (it calls the same switch when its window is hidden), GNOME and
KDE (built in WSL only by syntax check). The earlier figure of "130 against 225" (two 60 s
windows) is consistent with these. By the code, every desktop app now reads the engine on a
timer only while a position moves on screen (250 ms; a second for a Connect device) and while
a track loads; otherwise it waits for the engine's change signal (`WaitChange`: the player's
state, the now-playing, the control state, the favorites, offline music, downloads, another
player, a Connect device), at most a minute.

## The home-screen widget

By design: no update period (`updatePeriodMillis="0"`), no alarm, job or service of its own;
drawn only when the track, playing or paused, the heart or a mode changes; the cover decoded
once per track at the largest placed widget's size (at most 512 px); nothing read or decoded
while none is placed.

**The system's own draws load no engine (batch 68).** A widget placed, resized, after a reboot,
a launcher restart or a day/night change makes the system start the app for the provider.
Before, that ran the whole app's start: the engine library unpacked and loaded, the player and
its poll built. The provider now runs in a process of its own (`:widget`) whose application
does nothing; it draws from the kept file, and asks the app's process for what plays only when
that process already runs. Measured on a Xiaomi 15 (HyperOS 3, Android 16), release build, every
app process killed, one `APPWIDGET_UPDATE`, read 4 s later, three runs each
(`scratchpad: pd_cold.sh`):

| | Process | CPU | PSS | Engine mapped |
|---|---|---|---|---|
| Before | the app's | 220 ms | 32.8 MB | yes (`memfd:upx`) |
| After | `:widget` only | 60 to 80 ms | 20.6 MB | no |

**Play/pause, the heart and the modes go as a partial update (batch 68).** Batch 67 sent the
whole widget on every change, with the cover again: for the owner's report that the widget did
not follow play/pause it named two causes, a widget placed while music played drawn from the
file alone, and partial updates not reaching a layout per size, and fixed both at once; the
second was never measured on a launcher. Now: `partiallyUpdateAppWidget` with the glyphs
alone (`WidgetViews.partial`), which the system merges into the widget it keeps for each size.
Measured off-screen on the same phone (`WidgetRenderTest`, `bytes.txt`): a partial update is
2,876 bytes and no bitmap; the whole widget is 6,220 bytes in the parcel plus the cover as shared
memory (640,000 bytes at 400 px). `shown.json` is no longer written on play/pause. The launcher's
own CPU per change could not be told apart from its idle cost with HyperOS's animated wallpaper
(4.57 s over ten changes against 4.68 s idle over the same 30 s); the app's was 28 ms per change
with the playback it starts. Whether HyperOS's launcher shows the partial update was not yet
seen on its home screen (the widget was no longer placed when it was checked).

Not measured yet: background playback with a widget placed against without, a track change's
cost, and ten minutes of `dumpsys batterystats` on the phone (batch 68, F8).
## Animations on screen

Nothing animates for as long as music plays. The now-playing bars bounce for four beats when a
track starts or resumes and then rest, on every app (bouncing on cost the Windows app 1.4 % of a
core, measured; Android, the TV, iOS and macOS follow the same rule). The seek bar's wave on
Android stands still: running, it redrew the page at the display's full rate, up to 120 times a
second, for as long as Now Playing was open. By the code; what it saves was not measured.

## Timers left

Engine: the player's manager (40 ms while loading, near a track's end while it still decodes or
in a sleep fade; a few wakes per track otherwise), the idle output release (10 s on desktops, once), the sleep
timer's deadline (once), the podcast bookmark (30 s on desktops, 5 minutes on phones, while an
episode plays), a station's title check (the stream tells of a new title or connection; 15 s
otherwise, 1 s while its stream starts, 30 s for a fingerprinted station's song), the Connect
quiet check (30 s of a silent event stream), the
control server's event-stream keepalive (25 s, under common proxy idle limits), HTTP/2 pings (15 s on a connection in
use), the live socket's TCP probes (2 minutes). Hosts: the 250 ms position read while playing
on screen (the seek bar and synced lyrics), and the Android TV row's refresh on leaving the app.

Gone in batch 67: the control server's 1 s fallback check per event subscriber (every change the
engine's hosts are woken for now wakes the stream too: `signalChange` notifies the server, and
the stream has no timer of its own, `TestEventsWakeOnlyOnNotice`), and the discovery
responder's 30 s scan of the interfaces (it waits for the system's notice of an address change:
`NotifyUnicastIpAddressChange` on Windows, a route netlink socket on Linux, the routing socket on
macOS and iOS, the app's network callback on Android; a failed rebind is retried every 2 s until
it binds). `TestStoppedEngineKeepsNoTimer` traces the runtime for 3 s with the player, the
episode and service loops, the control server with an event subscriber and a host waiting for a
change, nothing playing, and fails for any goroutine woken more than twice
(`TestIdleTraceSeesATicker` shows a 250 ms ticker is caught). Paused is not covered by it yet.
