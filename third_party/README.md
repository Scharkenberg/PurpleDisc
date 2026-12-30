malgo/: https://github.com/gen2brain/malgo, malgo v0.11.28, with `malgo.patch` applied (the
module's files only: no examples, no CI files). The build uses it through the `replace` in
`go.mod`. Unlicense (`malgo/LICENSE`); miniaudio, inside it, is public domain or MIT No
Attribution.

The patch exposes what upstream keeps in C:

- `AAudioDeviceConfig.AllowSetBufferCapacity` (miniaudio's `aaudio.allowSetBufferCapacity`):
  without it AAudio picks its own callback size, which on the normal music path pulls a little
  audio some 40 times a second; with it the app asks for larger, fewer callbacks
  (`internal/audio/output_malgo.go`).
- `Device.PlaybackInternalPeriodSizeInFrames` and `Device.PlaybackInternalPeriods`: the buffer
  the device opened with, from which the player counts its output latency.
- `DeviceCallbacks.DataHook` (`malgo.h`, `miniaudio.c`): a C function the playback callback
  runs before Go's, which is called only for the frames the hook did not write. The player's
  ring in C (`internal/audio/cring.go`) plays from there on Android and Windows, so most
  callbacks never enter Go and do not wake the runtime.
- `AAudioDeviceConfig.PowerSaving` (`miniaudio.c`): miniaudio opens AAudio streams in low-latency
  mode or in none; with it, a stand-in for the builder's performance-mode call turns none into
  power saving, the deep-buffer output music players use.
- `Device.Pause` (`miniaudio.c`, AAudio only): pauses the stream keeping what it queued, and
  starts it again; miniaudio's stop plays the queue out first.

Keep it on the newest release: `scripts/sync-malgo.ps1` copies the newest malgo here, applies
the patch again and moves the version in `go.mod`. When the patch no longer applies, make the
same changes by hand and write the patch again (`git diff --no-index` of the release's
`device.go`, `device_config.go`, `malgo.h` and `miniaudio.c` against these, with `a/` and `b/`
paths). Drop the patch
once upstream offers the same.
