package control

import (
	"testing"
	"time"
)

// The event stream leaves out a playing position that only moved with the clock; a seek, a
// pause or any other change still goes out.
func TestMovedWithClock(t *testing.T) {
	last := State{State: "playing", PositionMS: 10_000, DurationMS: 200_000}
	at := func(pos int64, state string) State {
		s := last
		s.PositionMS, s.State = pos, state
		return s
	}
	if !movedWithClock(last, at(11_000, "playing"), time.Second) {
		t.Fatal("a second of play sent as news")
	}
	if movedWithClock(last, at(60_000, "playing"), time.Second) {
		t.Fatal("a seek left out")
	}
	if movedWithClock(last, at(11_000, "paused"), time.Second) {
		t.Fatal("a pause left out")
	}
	other := at(11_000, "playing")
	other.Volume = 0.5
	if movedWithClock(last, other, time.Second) {
		t.Fatal("a volume change left out")
	}
}
