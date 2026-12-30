package engine

import (
	"github.com/Scharkenberg/PurpleDisc/v4/internal/deezer"
)

// Autoplay: at the end of a queue (repeat off) the last track's mix follows, under its listen
// context, so radioTopUp keeps it going as a song radio does. Off with SetAutoplay(false).

// autoplayMix fetches the mix that follows seed; tests replace it.
var autoplayMix = func(seed string) ([]deezer.Track, error) {
	c, err := Online()
	if err != nil {
		return nil, err
	}
	return c.TrackMix(seed)
}

// autoplayAfter starts the mix of last, the queue's last track, off the caller, and reports
// whether it did. A failed fetch ends playback as the queue's end would.
func autoplayAfter(last deezer.Track) bool {
	if !Autoplay() || last.ID == "" || last.Episode || last.Live {
		return false
	}
	queueMu.Lock()
	cur, ok := engineQ.Current()
	queueMu.Unlock()
	if !ok || cur.ID != last.ID {
		return false
	}
	seq := plays.claim()
	advancing.Add(1)
	advancingNow.Add(1)
	go func() {
		defer advancing.Done()
		defer advancingNow.Add(-1)
		if !autoplayStart(last.ID, seq) {
			mu.Lock()
			finished++
			mu.Unlock()
			notifyControlState()
		}
	}()
	return true
}

// autoplayStart appends seed's mix (without seed itself) and plays its first track as seq.
func autoplayStart(seed string, seq uint64) bool {
	ts, err := autoplayMix(seed)
	if err != nil || plays.superseded(seq) {
		return false
	}
	mix := ts[:0:0]
	for _, t := range ts {
		if t.ID != seed {
			mix = append(mix, t)
		}
	}
	if len(mix) == 0 {
		return false
	}
	SetListenContext("track_mix_contextual", seed)
	engineQueueAppend(mix)
	next, ok := engineQueueAdvance(seed)
	if !ok {
		return false
	}
	engineAutoAdvance(next, seq)
	return true
}
