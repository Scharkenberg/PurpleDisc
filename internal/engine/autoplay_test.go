package engine

import (
	"testing"

	"github.com/Scharkenberg/PurpleDisc/v4/internal/deezer"
)

// The end of a queue appends the last track's mix (without the seed) and moves on to it;
// with Autoplay off the finish is left to the host.
func TestAutoplayAtQueueEnd(t *testing.T) {
	t.Cleanup(resetEngineQueue)
	t.Cleanup(func() { setCurrentTrack(deezer.Track{}); noAutoplay.Store(false) })
	prev := autoplayMix
	t.Cleanup(func() { autoplayMix = prev })
	autoplayMix = func(seed string) ([]deezer.Track, error) {
		return []deezer.Track{{ID: seed}, {ID: "3"}, {ID: "4"}}, nil
	}

	queueMu.Lock()
	engineQ.Set([]deezer.Track{{ID: "1"}, {ID: "2"}}, 1)
	queueMu.Unlock()
	setCurrentTrack(deezer.Track{ID: "2"})

	noAutoplay.Store(true)
	if engineAdvanceOnFinish() {
		t.Fatal("autoplay off: the end of the queue was taken")
	}

	noAutoplay.Store(false)
	if !engineAdvanceOnFinish() {
		t.Fatal("autoplay on: the end of the queue was not taken")
	}
	advancing.Wait()
	queueMu.Lock()
	ids := []string{}
	for _, tr := range engineQ.Tracks() {
		ids = append(ids, tr.ID)
	}
	at := engineQ.Index()
	queueMu.Unlock()
	// Without a player each start fails and is skipped as Next does: the cursor is in the mix.
	if len(ids) != 4 || ids[2] != "3" || ids[3] != "4" || at < 2 {
		t.Fatalf("queue %v at %d, want [1 2 3 4] past 1", ids, at)
	}
	if ctx := listenCtx.Load(); ctx == nil || ctx.Type != "track_mix_contextual" || ctx.ID != "2" {
		t.Fatalf("listen context %+v, want the mix of 2", ctx)
	}
}
