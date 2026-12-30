package engine

import (
	"testing"
	"time"

	"github.com/Scharkenberg/PurpleDisc/v4/internal/control"
)

// A Connect device's position is counted here between its events: it sends one only when
// something changes, not every second.
func TestRemotePositionCountsBetweenEvents(t *testing.T) {
	t.Cleanup(func() { mu.Lock(); remoteSt, remoteAt = control.State{}, time.Time{}; mu.Unlock() })
	set := func(st control.State, ago time.Duration) {
		mu.Lock()
		remoteSt, remoteAt = st, time.Now().Add(-ago)
		mu.Unlock()
	}
	set(control.State{State: "playing", PositionMS: 1000, DurationMS: 200_000}, 2*time.Second)
	if p := remotePosition(); p < 2900 || p > 3500 {
		t.Fatalf("playing 2 s after 1000 ms: %d", p)
	}
	set(control.State{State: "paused", PositionMS: 1000, DurationMS: 200_000}, 2*time.Second)
	if p := remotePosition(); p != 1000 {
		t.Fatalf("paused: %d", p)
	}
	set(control.State{State: "playing", PositionMS: 199_000, DurationMS: 200_000}, 5*time.Second)
	if p := remotePosition(); p != 200_000 {
		t.Fatalf("past the end: %d", p)
	}
}
