package queue

import (
	"testing"

	"github.com/Scharkenberg/PurpleDisc/v4/internal/deezer"
)

// byArtists builds tracks whose main artists are the letters of artists.
func byArtists(artists string) []deezer.Track {
	ts := make([]deezer.Track, len(artists))
	for i, a := range artists {
		ts[i] = deezer.Track{ID: string(rune('a' + i)), Artists: []deezer.Artist{{ID: string(a)}}}
	}
	return ts
}

func cycle(q *Queue) []deezer.Track {
	out := []deezer.Track{}
	for _, i := range q.order {
		out = append(out, q.tracks[i])
	}
	return out
}

// With enough other artists, a shuffle cycle never plays one artist twice in a row.
func TestShuffleSpreadsArtists(t *testing.T) {
	q := New()
	q.intn = func(int) int { return 0 } // Fisher–Yates with j=0 keeps runs together
	q.Set(byArtists("XXXXYYYYZZZZ"), 0)
	q.SetShuffle(true)
	c := cycle(q)
	for i := 1; i < len(c); i++ {
		if mainArtist(c[i]) == mainArtist(c[i-1]) {
			t.Fatalf("artist %s twice in a row at %d: %v", mainArtist(c[i]), i, c)
		}
	}
}

// Tracks heard in the last hour play at the end of a new cycle, the current one staying first.
func TestShuffleRecentLast(t *testing.T) {
	q := New()
	q.Recent = func() map[string]bool { return map[string]bool{"b": true, "c": true} }
	q.Set(tracks(8), 0)
	q.SetShuffle(true)
	c := cycle(q)
	if c[0].ID != "a" {
		t.Fatalf("the current track moved: %v", c)
	}
	for _, tr := range c[len(c)-2:] {
		if tr.ID != "b" && tr.ID != "c" {
			t.Fatalf("recent tracks not last: %v", c)
		}
	}
}
