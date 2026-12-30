package audio

import (
	"sync"
	"testing"
	"time"
)

// deviceOutput is a mock output that is open or down and counts opens and releases.
type deviceOutput struct {
	mockOutput
	mu              sync.Mutex
	down            bool
	opens, releases int
}

func (d *deviceOutput) setDevice(string) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.down = false
	d.opens++
	return nil
}

func (d *deviceOutput) release() {
	d.mu.Lock()
	defer d.mu.Unlock()
	if !d.down {
		d.down = true
		d.releases++
	}
}

func (d *deviceOutput) deviceDown() bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.down
}

func (d *deviceOutput) counts() (opens, releases int, down bool) {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.opens, d.releases, d.down
}

// pausingOutput is a deviceOutput whose device pauses itself, keeping what it queued (AAudio).
type pausingOutput struct {
	deviceOutput
	isPaused       bool
	pauses, starts int
}

func (d *pausingOutput) pause(on bool) bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.down || d.isPaused == on {
		return false
	}
	d.isPaused = on
	if on {
		d.pauses++
	} else {
		d.starts++
	}
	return true
}

func (d *pausingOutput) paused() bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	return !d.down && d.isPaused
}

func (d *pausingOutput) release() {
	d.mu.Lock()
	d.isPaused = false
	d.mu.Unlock()
	d.deviceOutput.release()
}

func (d *pausingOutput) setDevice(id string) error {
	d.mu.Lock()
	d.isPaused = false
	d.mu.Unlock()
	return d.deviceOutput.setDevice(id)
}

// A device that pauses itself stays paused through a pause (it costs nothing) and plays on from
// what it queued at the resume, opened by nothing; a seek while paused or a stop lets it go.
func TestPausedDeviceKeptForResume(t *testing.T) {
	prev := idleRelease
	idleRelease = 0
	t.Cleanup(func() { idleRelease = prev })
	out := &pausingOutput{}
	p := newPlayer(out)
	go p.manage()
	t.Cleanup(p.Close)
	waitFor(t, "the release at creation", func() bool { _, r, down := out.counts(); return r == 1 && down })

	p.cur.Store(testSource("MP3_128", 60_000))
	p.state.Store(int32(Paused))
	p.Resume()          // opens the device
	p.fadeLeft.Store(0) // its ramp, which no device plays here
	p.Pause()
	if p.State() != Paused || !out.paused() {
		t.Fatalf("state %v, device paused %v", p.State(), out.paused())
	}
	time.Sleep(50 * time.Millisecond)
	if _, r, _ := out.counts(); r != 1 {
		t.Fatalf("a paused device was let go (releases=%d)", r)
	}
	p.Resume()
	if o, _, _ := out.counts(); o != 1 || out.starts != 1 || p.State() != Playing || p.fadeLeft.Load() != 0 {
		t.Fatalf("resume: opens=%d starts=%d state=%v fade-in=%d, want the paused device started, no ramp", o, out.starts, p.State(), p.fadeLeft.Load())
	}

	p.Pause()
	p.SeekMS(10_000) // the queued audio is from before the seek
	if _, r, down := out.counts(); r != 2 || !down {
		t.Fatalf("seek while paused: releases=%d down=%v, want the device let go", r, down)
	}
	p.Resume()
	if o, _, down := out.counts(); o != 2 || down {
		t.Fatalf("resume after the seek: opens=%d down=%v", o, down)
	}

	p.Pause()
	p.Stop()
	waitFor(t, "the release at the stop", func() bool { _, r, down := out.counts(); return r == 3 && down })
}

// An idle player lets its output go: at creation, and again after a pause. A resume opens it.
func TestIdlePlayerReleasesOutput(t *testing.T) {
	prev := idleRelease
	idleRelease = 0
	t.Cleanup(func() { idleRelease = prev })

	out := &deviceOutput{}
	p := newPlayer(out)
	go p.manage()
	t.Cleanup(p.Close)

	waitFor(t, "the release at creation", func() bool { _, r, down := out.counts(); return r == 1 && down })

	p.cur.Store(testSource("MP3_128", 60_000))
	p.state.Store(int32(Paused))
	p.Resume()
	if o, _, down := out.counts(); o != 1 || down {
		t.Fatalf("resume: opens=%d down=%v, want one open", o, down)
	}
	time.Sleep(50 * time.Millisecond)
	if _, r, _ := out.counts(); r != 1 {
		t.Fatalf("released while playing (releases=%d)", r)
	}

	p.Pause()
	waitFor(t, "the release after the pause", func() bool { _, r, down := out.counts(); return r == 2 && down })
}
