package audio

import (
	"testing"

	"github.com/Scharkenberg/PurpleDisc/v4/internal/deezer"
)

// A Next inside the preload window plays the preloaded source; another track is no swap.
func TestPlayPreloaded(t *testing.T) {
	p := newPlayer(&mockOutput{})
	defer p.Close()
	p.SetGapless(true)
	if err := p.Play(&deezer.StreamPlan{TrackID: "a", Format: "MP3_128"}, 1000); err != nil {
		t.Fatal(err)
	}
	p.Preload(&deezer.StreamPlan{TrackID: "b", Format: "MP3_128"}, 2000)
	if p.PreloadedID() != "b" || p.PlayPreloaded("c") {
		t.Fatalf("preloaded %q; another track swapped in", p.PreloadedID())
	}
	if !p.PlayPreloaded("b") {
		t.Fatal("the preloaded track did not start")
	}
	if cur := p.cur.Load(); cur == nil || cur.plan().TrackID != "b" || p.next.Load() != nil || p.totalMS.Load() != 2000 {
		t.Fatal("the swap left the wrong source playing")
	}
}

// Next while paused with the device released still plays the preload (it reopens the device).
func TestPlayPreloadedReopensDevice(t *testing.T) {
	p := newPlayer(&mockOutput{})
	defer p.Close()
	p.SetGapless(true)
	if err := p.Play(&deezer.StreamPlan{TrackID: "a", Format: "MP3_128"}, 1000); err != nil {
		t.Fatal(err)
	}
	p.Preload(&deezer.StreamPlan{TrackID: "b", Format: "MP3_128"}, 2000)
	out := &downOutput{}
	p.out = out
	if !p.PlayPreloaded("b") || out.opened != 1 {
		t.Fatal("a released device refused the preloaded track")
	}
}
