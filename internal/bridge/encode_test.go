package bridge

import (
	"encoding/json"
	"testing"

	"github.com/Scharkenberg/PurpleDisc/v4/internal/deezer"
)

// The list encoder writes what encoding/json writes for FromTracks, byte for byte: every field
// set and unset, and every character json escapes.
func TestTrackListMatchesEncodingJSON(t *testing.T) {
	odd := "q\"b\\s/<a>&\b\f\n\r\t\x00\x01\x1f\x7f é \u2028\u2029 \xff\xfe 🎵 end"
	ts := []deezer.Track{
		{},
		{ID: "1", Name: odd, DurationMS: -5, AlbumName: odd, ArtworkURL: "https://x/y?a=1&b=<2>"},
		{ID: odd, Name: odd, DurationMS: 224000, Artists: []deezer.Artist{{ID: "27", Name: odd}, {Name: "B"}, {}}, AlbumID: odd,
			AlbumName: "b", ArtworkURL: "c", Explicit: true, Unavailable: true, Live: true, Episode: true, AddedAt: 1764000000,
			TrackNumber: 3, Year: "2001", CtxType: odd, CtxID: "9"},
		{ID: "3", Episode: true, CtxType: "playlist_page"},
		{ID: "2", Artists: []deezer.Artist{{Name: "only"}}, AddedAt: -1},
	}
	for _, list := range [][]deezer.Track{nil, ts, ts[2:3]} {
		got, err := json.Marshal(map[string]any{"tracks": trackList(list)})
		if err != nil {
			t.Fatal(err)
		}
		want, _ := json.Marshal(map[string]any{"tracks": FromTracks(list)})
		if string(got) != string(want) {
			t.Errorf("\n got %s\nwant %s", got, want)
		}
	}
}
