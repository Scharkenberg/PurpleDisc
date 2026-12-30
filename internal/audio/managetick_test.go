package audio

import (
	"testing"
	"time"
)

// Through a playing track the manager wakes for what is due, halving the time left, instead of
// once a second: a few wakes per track, fast again near its end, a sleep fade or a network wait.
func TestTickForWakesForWhatIsDue(t *testing.T) {
	p := newPlayer(&mockOutput{})
	s := testSource("MP3", 180_000)
	defer s.kill()
	p.cur.Store(s)
	p.state.Store(int32(Playing))

	if d := p.tickFor(); d < 40*time.Second || d > slowTickMax {
		t.Fatalf("3 minutes left: tick %v, want 40 s to %v", d, slowTickMax)
	}
	p.played.Store(178_500 * bytesPerSec / 1000) // 1.5 s left
	if d := p.tickFor(); d != fastTick {
		t.Fatalf("near the end: tick %v, want %v", d, fastTick)
	}
	p.played.Store(0)
	s.netWait.Store(true)
	if d := p.tickFor(); d != fastTick {
		t.Fatalf("waiting for the network: tick %v, want %v", d, fastTick)
	}
	s.netWait.Store(false)
	p.sleepArmed.Store(true)
	p.sleepAtNS.Store(int64(time.Since(monoBase)) + sleepFadeNS + int64(time.Second))
	if d := p.tickFor(); d != fastTick {
		t.Fatalf("a second before the sleep fade: tick %v, want %v", d, fastTick)
	}

	// Summed over a whole track, the wakes are a handful.
	p.sleepArmed.Store(false)
	wakes, left := 0, 180*time.Second
	for left > slowTickLead {
		p.played.Store(int64(180*time.Second-left) / int64(time.Millisecond) * bytesPerSec / 1000)
		d := p.tickFor()
		if d == fastTick {
			break
		}
		left -= d
		wakes++
	}
	if wakes > 12 {
		t.Fatalf("%d wakes through a 3-minute track", wakes)
	}
}

// The near-end hook's span is ticked fast only until the hook ran, and a track decoded to its
// end waits for what its buffer holds: the last half minute of each track is not 40 ms ticks.
func TestTickForAfterNearEndHook(t *testing.T) {
	p := newPlayer(&mockOutput{})
	s := testSource("MP3", 180_000)
	defer s.kill()
	p.cur.Store(s)
	p.state.Store(int32(Playing))
	p.OnNearEnd(func() time.Duration { return 30 * time.Second }, func() {})
	p.played.Store(160_000 * bytesPerSec / 1000) // 20 s left, inside the hook's span
	if d := p.tickFor(); d != fastTick {
		t.Fatalf("the hook is due: tick %v, want %v", d, fastTick)
	}
	s.nearFired.Store(true)
	if d := p.tickFor(); d != 9*time.Second {
		t.Fatalf("the hook ran, 20 s left: tick %v, want 9 s", d)
	}
	s.eof.Store(true)
	if !s.ring.write(make([]byte, 6*bytesPerSec/2), s.ring.seq()) { // 3 s left to play
		t.Fatal("ring write failed")
	}
	if d := p.tickFor(); d != 500*time.Millisecond {
		t.Fatalf("decoded to the end, 3 s buffered: tick %v, want 500 ms", d)
	}
	s.ring.read(make([]byte, 2*bytesPerSec)) // 1 s left: one wake when it has played
	if d := p.tickFor(); d != time.Second {
		t.Fatalf("decoded to the end, 1 s buffered: tick %v, want 1 s", d)
	}
	s.ring.read(make([]byte, bytesPerSec-bytesPerSec/100)) // 10 ms left
	if d := p.tickFor(); d != fastTick {
		t.Fatalf("decoded to the end, 10 ms buffered: tick %v, want %v", d, fastTick)
	}
}
