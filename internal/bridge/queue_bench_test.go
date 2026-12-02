package bridge

import (
	"encoding/json"
	"testing"

	"github.com/Scharkenberg/PurpleDisc/v4/internal/deezer"
)

func queueRows() []deezer.Track {
	ts := make([]deezer.Track, 50)
	for i := range ts {
		ts[i] = deezer.Track{ID: "3135556", Name: "A title", Artists: []deezer.Artist{{ID: "27", Name: "An artist"}}, DurationMS: 224000}
	}
	return ts
}

// What a host's queue read costs to encode: the shells' former map, and Queue.
func BenchmarkQueueJSONMap(b *testing.B) {
	ts := queueRows()
	b.ReportAllocs()
	for b.Loop() {
		_, _ = json.Marshal(map[string]any{"version": uint64(7), "index": 3, "tracks": FromTracks(ts)})
	}
}

func BenchmarkQueueJSON(b *testing.B) {
	ts := queueRows()
	b.ReportAllocs()
	for b.Loop() {
		v, _ := Queue(ts, 3, 7)
		_, _ = json.Marshal(v)
	}
}

// Queue has the shape the shells answered with before.
func TestQueueShape(t *testing.T) {
	ts := queueRows()[:2]
	v, _ := Queue(ts, 1, 9)
	got, _ := json.Marshal(v)
	want, _ := json.Marshal(map[string]any{"version": uint64(9), "index": 1, "tracks": FromTracks(ts)})
	var a, b map[string]any
	_ = json.Unmarshal(got, &a)
	_ = json.Unmarshal(want, &b)
	ga, _ := json.Marshal(a)
	gb, _ := json.Marshal(b)
	if string(ga) != string(gb) {
		t.Fatalf("%s\nwant %s", got, want)
	}
}
