//go:build !darwin

package audio

import (
	"fmt"
	"runtime"
	"sync"
	"sync/atomic"

	"github.com/gen2brain/malgo"
)

// malgoOutput drives a miniaudio (CoreAudio/WASAPI/ALSA) playback device via a
// realtime data callback, and supports output-device enumeration/selection.
// Default backend for the TUI and the GNOME/KDE/Windows GUIs.
type malgoOutput struct {
	ctx        *malgo.AllocatedContext
	mu         sync.Mutex
	cur        *malgoDevice
	selectedID *malgo.DeviceID
	read       func(out []byte) int
	lost       func(string)
	suspended  bool
	closed     bool
	// paused: the device's stream is paused with what it queued (pause, Android).
	isPaused bool
	// wantExclusive asks for WASAPI exclusive mode (Windows); isExclusive is what the device
	// opened in. An open refused in exclusive mode opens shared.
	wantExclusive, isExclusive bool
	latency                    int // the last device's buffer in frames at sampleRate (Android), else 0
	// ring is the ring in C each device plays first (Android): see Player.ahead.
	ring *cRing
}

// aheadRings has the output keep a ring in C the device plays without entering Go: on phones,
// where the runtime's wake at every callback costs battery in the background, and on the
// desktops whose apps say when their window is out of sight (Windows, Win32, GNOME, KDE). The
// hook wraps miniaudio's data callback, so it serves every backend (AAudio, WASAPI, PulseAudio,
// ALSA). The terminal app never says so: its ring stays empty and Go plays as before.
var aheadRings = runtime.GOOS == "android" || runtime.GOOS == "windows" || runtime.GOOS == "linux"

func (o *malgoOutput) ahead() aheadRing {
	if o.ring == nil {
		return nil
	}
	return o.ring
}

// malgoDevice wraps one initialized device with an "intentional stop" flag, so the
// Stop callback can tell a stop we caused (suspend) from a device loss. Uninit removes
// the callback before stopping.
type malgoDevice struct {
	dev         *malgo.Device
	intentional atomic.Bool
}

func newOutput() (output, error) {
	ctx, err := malgo.InitContext(nil, malgo.ContextConfig{}, nil)
	if err != nil {
		return nil, fmt.Errorf("audio init: %w", err)
	}
	o := &malgoOutput{ctx: ctx}
	if aheadRings {
		o.ring = newCRing(aheadBytes, fadeOutFrames)
	}
	return o, nil
}

func (o *malgoOutput) start(read func(out []byte) int) error {
	o.read = read
	return o.initDevice(nil)
}

func (o *malgoOutput) setLostHandler(fn func(string)) {
	o.mu.Lock()
	o.lost = fn
	o.mu.Unlock()
}

// initDevice (re)creates the playback device, optionally bound to deviceID.
func (o *malgoOutput) initDevice(deviceID *malgo.DeviceID) error {
	cfg := malgo.DefaultDeviceConfig(malgo.Playback)
	cfg.Playback.Format = malgo.FormatS16
	cfg.Playback.Channels = channels
	cfg.SampleRate = sampleRate
	// Large hardware buffer (~200ms × 4) with fewer, bigger periods: the realtime
	// callback re-enters Go, and a small period leaves no slack for scheduling/GC.
	cfg.Periods = 4
	cfg.PeriodSizeInMilliseconds = 200
	// Music, not low latency: on Android the low-latency mode wakes the CPU in small bursts
	// many times a second, where the normal music path takes large buffers.
	cfg.PerformanceProfile = malgo.Conservative
	cfg.AAudio.Usage = malgo.AAudioUsageMedia
	cfg.AAudio.ContentType = malgo.AAudioContentTypeMusic
	if runtime.GOOS == "android" {
		// AAudio picks a callback of some 25 ms unless asked: 100 ms callbacks in a 200 ms
		// buffer wake the CPU 10 times a second, and a pause or skip is still heard at once.
		cfg.Periods = 2
		cfg.PeriodSizeInMilliseconds = 100
		cfg.AAudio.AllowSetBufferCapacity = 1
		// AAudio's power-saving mode: the deep-buffer output, whose mixer and audio hardware wake
		// less often than the primary output's, as music players use. Its longer delay is not
		// heard on a pause, which pauses the stream itself (pause).
		cfg.AAudio.PowerSaving = 1
	}
	if deviceID != nil {
		cfg.Playback.DeviceID = deviceID.Pointer()
	}
	o.mu.Lock()
	exclusive := o.wantExclusive && runtime.GOOS == "windows"
	o.mu.Unlock()
	if exclusive {
		cfg.Playback.ShareMode = malgo.Exclusive
	}
	md := &malgoDevice{}
	callbacks := malgo.DeviceCallbacks{
		Data: func(out, _ []byte, _ uint32) { o.read(out) },
		Stop: func() {
			if md.intentional.Load() {
				return // a suspend/teardown stop we caused, not a device loss
			}
			// Recover off the miniaudio thread: device functions must not be
			// called from within the notification callback.
			go o.deviceLost(md)
		},
	}
	if o.ring != nil {
		callbacks.DataHook, callbacks.DataHookUser = o.ring.hook()
	}
	dev, err := malgo.InitDevice(o.ctx.Context, cfg, callbacks)
	if err != nil && exclusive {
		cfg.Playback.ShareMode, exclusive = malgo.Shared, false
		dev, err = malgo.InitDevice(o.ctx.Context, cfg, callbacks)
	}
	if err != nil {
		return fmt.Errorf("audio device: %w", err)
	}
	md.dev = dev

	o.mu.Lock()
	defer o.mu.Unlock()
	if o.closed {
		md.intentional.Store(true)
		dev.Uninit()
		return fmt.Errorf("audio output closed")
	}
	// Stop the old device before starting the new one: Start() pre-fills the new device
	// through the data callback, so two realtime callbacks would race on readPCM.
	if o.cur != nil {
		o.cur.intentional.Store(true)
		o.cur.dev.Uninit()
		o.cur = nil
	}
	if err := dev.Start(); err != nil {
		md.intentional.Store(true)
		dev.Uninit()
		return fmt.Errorf("audio device start: %w", err)
	}
	o.cur = md
	o.isPaused = false
	if runtime.GOOS == "android" {
		// AAudio's buffer is what it granted, not what was asked for.
		if rate := dev.PlaybackInternalSampleRate(); rate > 0 {
			o.latency = int(uint64(dev.PlaybackInternalPeriodSizeInFrames()) * uint64(dev.PlaybackInternalPeriods()) * sampleRate / uint64(rate))
		}
	}
	o.selectedID = deviceID
	o.suspended = false
	o.isExclusive = exclusive
	return nil
}

// setExclusive asks for exclusive mode (or shared) and opens the device again in it.
func (o *malgoOutput) setExclusive(on bool) error {
	o.mu.Lock()
	o.wantExclusive = on
	open := o.cur != nil
	id := o.selectedID
	o.mu.Unlock()
	if !open {
		return nil
	}
	o.release() // an exclusive device is let go before it opens again
	return o.initDeviceRecover(id)
}

// exclusive reports whether exclusive mode is asked for and whether the device has it.
func (o *malgoOutput) exclusive() (want, have bool) {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.wantExclusive, o.cur != nil && o.isExclusive
}

// pause pauses the running AAudio stream keeping what it queued (on), or starts it again. A
// paused stream asks for no audio and runs no callback, and AudioFlinger ramps it out and in, so
// a pause is heard within a mixer period, not after the stream's buffer, and costs nothing.
func (o *malgoOutput) pause(on bool) bool {
	o.mu.Lock()
	defer o.mu.Unlock()
	if runtime.GOOS != "android" || o.cur == nil || o.isPaused == on || !o.cur.dev.Pause(on) {
		return false
	}
	o.isPaused = on
	return true
}

func (o *malgoOutput) paused() bool {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.cur != nil && o.isPaused
}

// release closes the device, which other apps then have; the next play or resume opens it
// again (deviceDown).
func (o *malgoOutput) release() {
	o.mu.Lock()
	cur := o.cur
	o.cur = nil
	o.isPaused = false
	if cur != nil {
		cur.intentional.Store(true)
	}
	o.mu.Unlock()
	if cur != nil {
		cur.dev.Uninit()
	}
}

// initDeviceRecover wraps initDevice for runtime device switches. When dev.Start()
// fails the old device is already gone, so it retries once on the system default and
// otherwise reports the loss so the player moves to Errored.
func (o *malgoOutput) initDeviceRecover(deviceID *malgo.DeviceID) error {
	err := o.initDevice(deviceID)
	if err == nil {
		return nil
	}
	if deviceID != nil && o.deviceDown() {
		if o.initDevice(nil) == nil {
			return err // default is playing again; still report the failed switch
		}
	}
	if o.deviceDown() {
		o.notifyLost()
	}
	return err
}

// deviceDown reports that no playback device runs (and we are not shutting down),
// the state after a failed dev.Start() destroyed the old device.
func (o *malgoOutput) deviceDown() bool {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.cur == nil && !o.closed
}

func (o *malgoOutput) notifyLost() {
	o.mu.Lock()
	lost := o.lost
	o.mu.Unlock()
	if lost != nil {
		lost("output device lost")
	}
}

// deviceLost handles an unexpected stop of md: fall back to the system default so
// playback recovers, or surface the failure to the player if that fails. Runs on
// its own goroutine.
func (o *malgoOutput) deviceLost(md *malgoDevice) {
	o.mu.Lock()
	stale := o.closed || o.cur != md
	if !stale && o.isPaused {
		// Lost while paused: nothing plays, so nothing opens now; the resume opens the device of
		// then.
		o.cur, o.isPaused = nil, false
	}
	down := !stale && o.cur == nil
	o.mu.Unlock()
	if down {
		md.intentional.Store(true)
		md.dev.Uninit()
		return
	}
	if stale {
		return // already replaced or shutting down
	}
	if err := o.initDevice(nil); err != nil {
		o.notifyLost()
	}
}

// suspend lets the device go (on=true) or opens it afresh (on=false). A stream only stopped
// through a call can start again silent on Android, with no error to retry on, as the call
// moved the route under it; a new stream follows the route of now. Thread-safe.
func (o *malgoOutput) suspend(on bool) error {
	o.mu.Lock()
	if on == o.suspended || (on && o.cur == nil) {
		o.mu.Unlock()
		return nil
	}
	o.suspended = on
	id := o.selectedID
	o.mu.Unlock()
	if on {
		o.release()
		return nil
	}
	return o.initDeviceRecover(id)
}

func (o *malgoOutput) devices() ([]Device, error) {
	infos, err := o.ctx.Devices(malgo.Playback)
	if err != nil {
		return nil, err
	}
	o.mu.Lock()
	isDefault := o.selectedID == nil
	o.mu.Unlock()
	out := make([]Device, 0, len(infos)+1)
	out = append(out, Device{ID: "", Name: "System default", IsDefault: isDefault})
	for _, info := range infos {
		out = append(out, Device{ID: info.ID.String(), Name: info.Name(), IsDefault: info.IsDefault != 0})
	}
	return out, nil
}

func (o *malgoOutput) setDevice(id string) error {
	if id == "" {
		return o.initDeviceRecover(nil)
	}
	infos, err := o.ctx.Devices(malgo.Playback)
	if err != nil {
		return err
	}
	for i := range infos {
		if infos[i].ID.String() == id {
			devID := infos[i].ID
			return o.initDeviceRecover(&devID)
		}
	}
	return o.initDeviceRecover(nil) // unknown id: fall back to default rather than fail
}

func (o *malgoOutput) currentDevice() string {
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.selectedID == nil {
		return ""
	}
	return o.selectedID.String()
}

// latencyFrames is the output's buffer in frames at sampleRate: on Android what AAudio granted
// the last device, elsewhere (and before a first open) the 800 ms asked for.
func (o *malgoOutput) latencyFrames() int {
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.latency > 0 {
		return o.latency
	}
	return 4 * (200 * sampleRate / 1000)
}

func (o *malgoOutput) close() {
	o.mu.Lock()
	o.closed = true
	cur := o.cur
	o.cur = nil
	if cur != nil {
		cur.intentional.Store(true)
	}
	o.mu.Unlock()
	if cur != nil {
		cur.dev.Uninit()
	}
	if o.ctx != nil {
		_ = o.ctx.Uninit()
		o.ctx.Free()
	}
}
