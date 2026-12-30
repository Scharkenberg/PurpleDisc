package engine

import (
	"encoding/json"
	"testing"

	"github.com/Scharkenberg/PurpleDisc/v4/internal/deezer"
)

// What a host's poll and the control API's /status cost to encode.
func BenchmarkNowPlayingJSON(b *testing.B) {
	curMu.Lock()
	curTrack = deezer.Track{ID: "3135556", Name: "Harder, Better, Faster, Stronger", Artists: []deezer.Artist{{ID: "27", Name: "Daft Punk"}}, AlbumName: "Discovery", DurationMS: 224000}
	curMu.Unlock()
	b.Cleanup(func() { setCurrentTrack(deezer.Track{}) })
	b.ReportAllocs()
	for b.Loop() {
		_ = NowPlayingJSON()
	}
}

func BenchmarkStatusJSON(b *testing.B) {
	ts := make([]deezer.Track, 50)
	for i := range ts {
		ts[i] = deezer.Track{ID: "3135556", Name: "A title", Artists: []deezer.Artist{{ID: "27", Name: "An artist"}}, DurationMS: 224000}
	}
	queueMu.Lock()
	engineQ.Set(ts, 0)
	queueMu.Unlock()
	b.Cleanup(resetEngineQueue)
	b.ReportAllocs()
	for b.Loop() {
		_, _ = json.Marshal(engineState())
	}
}
