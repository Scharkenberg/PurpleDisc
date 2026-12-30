//go:build !darwin

package audio

import (
	"testing"
	"time"

	"github.com/Scharkenberg/PurpleDisc/v4/internal/deezer"
)

func TestCRingGainHoldFlush(t *testing.T) {
	r := newCRing(bytesPerSec, int(fadeOutFrames))
	defer r.free()
	if n := r.write(fullScale(bytesPerSec + 4000)); n != bytesPerSec {
		t.Fatalf("write took %d bytes, want the ring's %d", n, bytesPerSec)
	}
	out := make([]byte, 4410*frameBytes)
	if n := r.play(out); n != len(out) || sampleAt(out, 0) < 32000 {
		t.Fatalf("play wrote %d bytes, first frame %d: want all of it at full scale", n, sampleAt(out, 0))
	}
	// A volume change ramps over the next callback and holds there.
	r.setGain(0.5)
	r.play(out)
	if last := sampleAt(out, 4409); last < 16000 || last > 16500 {
		t.Fatalf("the ramp ends at %d, want half scale", last)
	}
	r.play(out)
	if first := sampleAt(out, 0); first < 16000 || first > 16500 {
		t.Fatalf("after the ramp the gain is %d, want half scale", first)
	}
	r.setGain(1)
	r.play(out)

	// Held, it ramps out, then plays silence without reading.
	r.hold(true)
	before := r.played()
	if n := r.play(out); n != len(out) {
		t.Fatalf("a held ring wrote %d bytes, want all of them", n)
	}
	if !r.held() || sampleAt(out, 0) < 30000 || sampleAt(out, int(fadeOutFrames)) != 0 {
		t.Fatalf("hold: held %v, first %d, after the ramp %d", r.held(), sampleAt(out, 0), sampleAt(out, int(fadeOutFrames)))
	}
	if got := r.played() - before; got != int64(fadeOutFrames)*frameBytes {
		t.Fatalf("the ramp read %d bytes, want %d", got, int64(fadeOutFrames)*frameBytes)
	}
	at := r.played()
	r.play(out)
	if r.played() != at || maxAbs(out) != 0 {
		t.Fatal("a held ring read on or played sound")
	}
	// Let go, it ramps in from silence.
	r.hold(false)
	r.play(out)
	if sampleAt(out, 0) > 3000 || sampleAt(out, int(fadeOutFrames)+1) < 32000 {
		t.Fatalf("ramp in: first %d, after it %d", sampleAt(out, 0), sampleAt(out, int(fadeOutFrames)+1))
	}
	fill := r.fill()
	if n := r.flush(); n != fill || r.fill() != 0 {
		t.Fatalf("flush dropped %d of %d, %d left", n, fill, r.fill())
	}
	if n := r.play(out); n != 0 {
		t.Fatalf("an empty ring wrote %d bytes, want none (Go plays)", n)
	}
}

// aheadOut is a mock output with a ring in C, as on Android.
type aheadOut struct {
	mockOutput
	ring *cRing
}

func (o *aheadOut) ahead() aheadRing { return o.ring }

// device is one device callback: the hook, then Go for the rest (miniaudio.c).
func device(p *Player, out []byte) {
	if n := p.ahead.play(out); n < len(out) {
		p.readOut(out[n:])
	}
}

// runDevice calls device every millisecond, 10 ms of audio each, until stop closes.
func runDevice(p *Player, stop chan struct{}) {
	buf := make([]byte, 441*frameBytes)
	for {
		select {
		case <-stop:
			return
		default:
		}
		device(p, buf)
		time.Sleep(time.Millisecond)
	}
}

func aheadPlayer(t *testing.T, srcBytes int) (*Player, *source) {
	t.Helper()
	ring := newCRing(aheadBytes, int(fadeOutFrames))
	t.Cleanup(ring.free)
	p := newPlayer(&aheadOut{ring: ring})
	src := filledSource(t, srcBytes)
	p.cur.Store(src)
	p.state.Store(int32(Playing))
	p.SetBackground(true)
	return p, src
}

func TestAheadFeedsAndPlaysWithoutGo(t *testing.T) {
	p, _ := aheadPlayer(t, ringMax)
	p.SetVolume(0.5)
	wait := p.feedOnce(make([]byte, decodeChunk))
	fill := p.ahead.fill()
	if fill < aheadBytes-decodeChunk {
		t.Fatalf("the feed left %d bytes in the ring, want about %d", fill, aheadBytes)
	}
	if want := time.Duration(fill-aheadLow) * time.Second / bytesPerSec; wait != want {
		t.Fatalf("the feeder looks again in %v, want %v", wait, want)
	}
	if got := p.PositionMS(); got != 0 {
		t.Fatalf("position %d ms before the device played anything", got)
	}
	renders := p.cbCount.Load()
	out := make([]byte, 4410*frameBytes)
	device(p, out)
	if p.cbCount.Load() != renders {
		t.Fatal("the device entered Go with audio in the ring")
	}
	// The ring holds full-scale PCM: the volume is applied as it plays.
	if s := sampleAt(out, 4000); s < 4000 || s > 4200 {
		t.Fatalf("a sample at volume 0.5 is %d, want 32767 × 0.125", s)
	}
	if got := p.PositionMS(); got != 100 {
		t.Fatalf("position %d ms after 100 ms played", got)
	}
	// In sight again, the feeder stops; the device plays the ring out, then Go.
	p.SetBackground(false)
	if p.feedOnce(make([]byte, decodeChunk)) != 0 {
		t.Fatal("the feeder runs in sight")
	}
	for p.ahead.fill() > 0 {
		device(p, out)
	}
	device(p, out)
	if p.cbCount.Load() == renders {
		t.Fatal("Go did not take over once the ring ran empty")
	}
}

func TestAheadPauseKeepsRingSeekDropsIt(t *testing.T) {
	p, _ := aheadPlayer(t, 3*bytesPerSec)
	p.feedOnce(make([]byte, decodeChunk))
	stop := make(chan struct{})
	go runDevice(p, stop)
	defer close(stop)

	p.Pause()
	if p.State() != Paused || !p.ahead.held() {
		t.Fatalf("state %v, held %v after Pause", p.State(), p.ahead.held())
	}
	fill, pos := p.ahead.fill(), p.PositionMS()
	time.Sleep(20 * time.Millisecond)
	if p.ahead.fill() != fill || p.PositionMS() != pos || fill == 0 {
		t.Fatalf("paused: fill %d → %d, position %d → %d", fill, p.ahead.fill(), pos, p.PositionMS())
	}
	p.Resume()
	waitFor(t, "the ring to play on", func() bool { return p.ahead.fill() < fill })

	p.SeekMS(2500)
	if p.ahead.fill() != 0 || p.played.Load() != 2500*bytesPerSec/1000 {
		t.Fatalf("after the seek: %d bytes in the ring, played %d", p.ahead.fill(), p.played.Load())
	}
	if got := p.PositionMS(); got != 2500 {
		t.Fatalf("position %d after a seek to 2500", got)
	}
}

// A Next inside the gapless hand-over plays next from what was heard of it, not from what the
// ring held.
func TestAheadPlayPreloadedRewindsNext(t *testing.T) {
	p, cur := aheadPlayer(t, bytesPerSec/4)
	cur.decoded.Store(bytesPerSec / 4)
	cur.eof.Store(true)
	next := filledSource(t, 3*bytesPerSec)
	next.pl.Store(&deezer.StreamPlan{TrackID: "next", Format: "MP3"})
	p.next.Store(next)
	p.feedOnce(make([]byte, decodeChunk))
	fed := next.xfadeConsumed.Load()
	if fed == 0 {
		t.Fatal("the feed did not hand over to next")
	}
	out := make([]byte, bytesPerSec/2)
	device(p, out) // all of cur and a quarter second of next
	if !p.PlayPreloaded("next") {
		t.Fatal("PlayPreloaded refused")
	}
	if got, want := next.xfadeConsumed.Load(), int64(bytesPerSec/4); got != want || next.seekTo.Load() != want {
		t.Fatalf("next resumes at %d (seek %d), want %d of %d fed", got, next.seekTo.Load(), want, fed)
	}
	if p.played.Load() != int64(bytesPerSec/4) || p.ahead.fill() != 0 {
		t.Fatalf("played %d, %d bytes left in the ring", p.played.Load(), p.ahead.fill())
	}
}

func TestAheadTrackEndsWhenHeard(t *testing.T) {
	p, src := aheadPlayer(t, bytesPerSec/2)
	src.eof.Store(true)
	p.feedOnce(make([]byte, decodeChunk))
	if src.outEnd.Load() != bytesPerSec/2 || src.ring.buffered() != 0 {
		t.Fatalf("end mark %d, %d bytes left in the source", src.outEnd.Load(), src.ring.buffered())
	}
	if p.outDone(src) {
		t.Fatal("the track is over before the device played its end")
	}
	out := make([]byte, 4410*frameBytes)
	for range 5 {
		device(p, out)
	}
	if !p.outDone(src) {
		t.Fatal("the track is not over after its end played")
	}
}
