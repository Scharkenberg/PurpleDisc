package engine

import (
	"testing"

	"github.com/Scharkenberg/PurpleDisc/v4/internal/audio"
)

// Between a track and the next the engine starts by itself, State reports Loading, not
// Stopped, so a host keeps polling quickly and shows the next song as it starts.
func TestStateLoadingWhileAutoAdvancing(t *testing.T) {
	if s := State(); s != int(audio.Stopped) {
		t.Fatalf("no player: state %d", s)
	}
	advancingNow.Add(1)
	s := State()
	advancingNow.Add(-1)
	if s != int(audio.Loading) {
		t.Fatalf("auto-advancing: state %d, want Loading", s)
	}
}
