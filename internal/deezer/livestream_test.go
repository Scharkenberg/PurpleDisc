package deezer

import (
	"slices"
	"strconv"
	"testing"
)

// A station's streams in every codec asked for, lowest bitrate first; a codec the request did
// not name is left out; a station Deezer marks unavailable does not play.
func TestParseStation(t *testing.T) {
	raw := []byte(`{"error":[],"results":{"LIVESTREAM_ID":"74582","LIVESTREAM_TITLE":"Radio X","LIVESTREAM_DESCRIPTION":"",
		"LIVESTREAM_IMAGE_MD5":"bea4","LIVESTREAM_IS_FINGERPRINTED":"1","LIVESTREAM_COUNTRY":"de","AVAILABLE":true,
		"LIVESTREAM_URLS":{"data":{"48":{"aac":"https://s/aac-48"},"192":{"mp3":"https://s/mp3-192"},"64":{"mp3":"https://s/mp3-64","aac":"https://s/aac-64","opus":"https://s/opus"}}}}}`)
	st, err := parseStation(raw)
	if err != nil {
		t.Fatal(err)
	}
	if st.ID != "74582" || st.Name != "Radio X" || st.Country != "DE" || !st.Fingerprinted || !st.Playable ||
		st.Picture != "https://cdn-images.dzcdn.net/images/misc/bea4/500x500-000000-80-0-0.jpg" {
		t.Fatalf("station %+v", st)
	}
	want := []StationStream{{"aac", 48, "https://s/aac-48"}, {"aac", 64, "https://s/aac-64"}, {"mp3", 64, "https://s/mp3-64"}, {"mp3", 192, "https://s/mp3-192"}}
	if !slices.Equal(st.Streams, want) {
		t.Fatalf("streams %+v", st.Streams)
	}
	only, err := parseStation([]byte(`{"results":{"LIVESTREAM_ID":"1","LIVESTREAM_TITLE":"AAC only","AVAILABLE":true,
		"LIVESTREAM_URLS":{"data":{"128":{"aac":"https://s/aac"}}}}}`))
	if err != nil || !only.Playable || len(only.Streams) != 1 {
		t.Fatalf("AAC-only station %+v, %v: want playable", only, err)
	}
	gone, _ := parseStation([]byte(`{"results":{"LIVESTREAM_ID":"2","AVAILABLE":false,"LIVESTREAM_URLS":{"data":{"128":{"mp3":"u"}}}}}`))
	if gone.Playable {
		t.Fatal("a station Deezer marks unavailable plays")
	}
	if _, err := parseStation([]byte(`{"results":[]}`)); err == nil {
		t.Fatal("no station, no error")
	}
}

// The stream rule (Appendix, Live radio): within the setting's cap, AAC at a step below MP3
// ties it and wins on the lower bitrate, AAC below 128 kbps (HE-AAC) beats any MP3 below 128,
// and the lower bitrate takes a tie.
func TestStationStreamFor(t *testing.T) {
	s := func(codec string, kbps int) StationStream {
		return StationStream{codec, kbps, codec + strconv.Itoa(kbps)}
	}
	for _, c := range []struct {
		name    string
		streams []StationStream
		q       int
		want    string
	}{
		{"normal takes the best up to 128", []StationStream{s("mp3", 64), s("mp3", 128), s("mp3", 192)}, QualityNormal, "mp3128"},
		{"high takes the best there is", []StationStream{s("mp3", 64), s("mp3", 128), s("mp3", 192)}, QualityHigh, "mp3192"},
		{"normal, all above 128: the lowest", []StationStream{s("mp3", 192), s("mp3", 320)}, QualityNormal, "mp3192"},
		{"AAC a step below MP3 wins the tie", []StationStream{s("aac", 96), s("mp3", 128)}, QualityHigh, "aac96"},
		{"AAC at the same bitrate wins", []StationStream{s("mp3", 128), s("aac", 128)}, QualityHigh, "aac128"},
		{"MP3 two steps up wins over AAC", []StationStream{s("aac", 128), s("mp3", 256)}, QualityHigh, "mp3256"},
		{"HE-AAC beats MP3 below 128", []StationStream{s("aac", 48), s("mp3", 96)}, QualityNormal, "aac48"},
		{"MP3 128 beats HE-AAC", []StationStream{s("aac", 64), s("mp3", 128)}, QualityNormal, "mp3128"},
		{"the higher HE-AAC of two", []StationStream{s("aac", 48), s("aac", 64)}, QualityNormal, "aac64"},
		{"HLS ranks as AAC", []StationStream{s("hls", 128), s("mp3", 128)}, QualityHigh, "hls128"},
		{"an unknown codec is never picked", []StationStream{s("opus", 320), s("mp3", 64)}, QualityHigh, "mp364"},
	} {
		got, ok := StationStreamFor(c.streams, c.q)
		if !ok || got.URL != c.want {
			t.Errorf("%s: got %+v, want %s", c.name, got, c.want)
		}
	}
	if _, ok := StationStreamFor(nil, QualityHigh); ok {
		t.Fatal("no stream, ok")
	}
}
func TestShareURLLivestream(t *testing.T) {
	if u := ShareURL("livestream", "17774"); u != "https://www.deezer.com/livestream/17774" {
		t.Fatal(u)
	}
}

// A stream title splits at its first " - " into artist and title; without one it is all title.
func TestSplitStreamTitle(t *testing.T) {
	for _, c := range []struct{ in, artist, title string }{
		{"Artist - Song", "Artist", "Song"},
		{"A - B - C", "A", "B - C"},
		{"Just a show", "", "Just a show"},
		{" - Song", "", "- Song"},
		{"", "", ""},
	} {
		if a, s := SplitStreamTitle(c.in); a != c.artist || s != c.title {
			t.Errorf("SplitStreamTitle(%q) = %q, %q", c.in, a, s)
		}
	}
}
