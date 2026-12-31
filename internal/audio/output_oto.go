//go:build darwin

package audio

import (
	"fmt"
	"sync"

	"github.com/ebitengine/oto/v3"
)

// otoOutput plays through oto (AudioToolbox via purego) on all macOS builds, where
// malgo's CoreAudio callback plays choppy. oto has no output-device selection; Linux
// and Windows use malgo.
type otoOutput struct {
	ctx    *oto.Context
	player *oto.Player
	mu     sync.Mutex
	down   bool // the context is suspended: let go while idle or for the audio focus
}

func newOutput() (output, error) {
	ctx, ready, err := oto.NewContext(&oto.NewContextOptions{
		SampleRate:   sampleRate,
		ChannelCount: channels,
		Format:       oto.FormatSignedInt16LE,
	})
	if err != nil {
		return nil, fmt.Errorf("audio init: %w", err)
	}
	// Suspended until a play opens it (setDevice): a running context pulls silence.
	suspendErr := ctx.Suspend()
	<-ready
	return &otoOutput{ctx: ctx, down: suspendErr == nil}, nil
}

func (o *otoOutput) start(read func(out []byte) int) error {
	o.player = o.ctx.NewPlayer(&otoReader{read: read})
	o.player.Play()
	return nil
}

// otoReader adapts the player's pull function to oto's io.Reader. read fills the whole
// buffer (zeroing any tail) and never returns EOF, so oto plays silence when idle.
type otoReader struct{ read func(out []byte) int }

func (r *otoReader) Read(p []byte) (int, error) {
	r.read(p)
	return len(p), nil
}

// oto plays the system default device only.
func (o *otoOutput) devices() ([]Device, error) {
	return []Device{{ID: "", Name: "System default", IsDefault: true}}, nil
}
func (o *otoOutput) currentDevice() string { return "" }

// setDevice opens the default device again after a release.
func (o *otoOutput) setDevice(string) error {
	o.mu.Lock()
	defer o.mu.Unlock()
	if !o.down {
		return nil
	}
	if err := o.ctx.Resume(); err != nil {
		return err
	}
	o.down = false
	return nil
}

func (o *otoOutput) deviceDown() bool {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.down
}

// oto has no exclusive mode (macOS, iOS): the device is always shared.
func (o *otoOutput) setExclusive(bool) error { return nil }
func (o *otoOutput) exclusive() (bool, bool) { return false, false }

// A pause ramps out and lets the context go (release).
func (o *otoOutput) pause(bool) bool { return false }
func (o *otoOutput) paused() bool    { return false }

// release suspends the audio context, keeping the queued player, until the next play opens it.
func (o *otoOutput) release() {
	o.mu.Lock()
	defer o.mu.Unlock()
	if !o.down && o.ctx.Suspend() == nil {
		o.down = true
	}
}

// suspend lets the context go or opens it again (the audio focus, iOS interruptions).
func (o *otoOutput) suspend(on bool) error {
	if on {
		o.release()
		return nil
	}
	return o.setDevice("")
}

// oto follows the system default device on a device change itself, so there is
// nothing for the player to recover from here.
func (o *otoOutput) setLostHandler(func(string)) {}

func (o *otoOutput) latencyFrames() int {
	return sampleRate / 2
}

func (o *otoOutput) close() {
	if o.player != nil {
		_ = o.player.Close()
	}
}
