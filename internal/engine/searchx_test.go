package engine

import (
	"path/filepath"
	"slices"
	"strconv"
	"testing"
	"time"

	"github.com/Scharkenberg/PurpleDisc/v4/internal/bridge"
	"github.com/Scharkenberg/PurpleDisc/v4/internal/deezer"
	"github.com/Scharkenberg/PurpleDisc/v4/internal/history"
	"github.com/Scharkenberg/PurpleDisc/v4/internal/xscript"
)

func ids(ts []bridge.Track) []string {
	var out []string
	for _, t := range ts {
		out = append(out, t.ID)
	}
	return out
}

// A Latin query finds a Hebrew row after the plain matches, and a Hebrew query a Latin one.
func TestFilterAcrossScripts(t *testing.T) {
	rememberList("playlist:x", []deezer.Track{
		{ID: "1", Name: "שיר", Artists: []deezer.Artist{{Name: "עידו מלכה"}}},
		{ID: "2", Name: "Ido Malka Live", Artists: []deezer.Artist{{Name: "A"}}},
		{ID: "3", Name: "Other", Artists: []deezer.Artist{{Name: "Zemfira"}}},
		{ID: "4", Name: "שיר אחר", Artists: []deezer.Artist{{Name: "עומר אדם"}}},
	})
	t.Cleanup(forgetLists)
	if got := ids(filterWire("playlist:x", "ido malka", "").([]bridge.Track)); !slices.Equal(got, []string{"2", "1"}) {
		t.Fatalf("ido malka: %v, want 2 then 1", got)
	}
	if got := ids(filterWire("playlist:x", "Земфира", "").([]bridge.Track)); !slices.Equal(got, []string{"3"}) {
		t.Fatalf("Земфира: %v, want 3", got)
	}
	if got := FilterTexts("omer", []string{"Omer Adam", "עומר אדם", "Eyal"}); !slices.Equal(got, []int{0, 1}) {
		t.Fatalf("FilterTexts: %v", got)
	}
}

func found(id, title, artist string) string {
	return `{"data":[{"id":` + id + `,"title":` + strconv.Quote(title) + `,"duration":200,"artist":{"id":5,"name":` +
		strconv.Quote(artist) + `},"album":{"title":"Al"}}]}`
}

// A Latin query with Hebrew in the library is also searched in Hebrew, and the Hebrew artist
// follows the Latin rows; an unrelated row of that reply is dropped; with a Latin library there is
// one request; a garbage reply to the guess adds nothing.
func TestSearchAcrossScripts(t *testing.T) {
	fd := offlineEngine(t, "1001")
	t.Cleanup(forgetLists)
	guess := xscript.Guess("ido malka", xscript.Hebrew)
	fd.mu.Lock()
	fd.found = map[string]string{
		"ido malka": found("1", "Ido Malka (cover)", "Someone"),
		guess: `{"data":[{"id":2,"title":"שיר","duration":200,"artist":{"id":6,"name":"עידו מלכה"},"album":{"title":"Al"}},` +
			`{"id":3,"title":"אחר","duration":200,"artist":{"id":7,"name":"עומר אדם"},"album":{"title":"Al"}}]}`,
	}
	fd.mu.Unlock()
	search := func() ([]string, []string) {
		fd.mu.Lock()
		fd.searches = nil
		fd.mu.Unlock()
		r, err := Search("ido malka")
		if err != nil {
			t.Fatal(err)
		}
		var got []string
		for _, tr := range r.Tracks {
			got = append(got, tr.ID)
		}
		fd.mu.Lock()
		defer fd.mu.Unlock()
		return got, slices.Clone(fd.searches)
	}
	// A new engine, no page read: the Hebrew in its local history counts on the first search.
	st := history.New(filepath.Join(t.TempDir(), "history.jsonl"))
	_ = st.Record(history.Entry{TrackID: "9", Title: "שיר", Artist: "אייל גולן", StartedAt: 1})
	useHistoryStore(t, st)
	got, sent := search()
	if !slices.Equal(got, []string{"1", "2"}) || len(sent) != 2 {
		t.Fatalf("Hebrew history, first search: tracks %v, searches %q", got, sent)
	}
	// A guess that answers after 2 s is dropped; the search returns within its 300 ms.
	fd.mu.Lock()
	fd.slow = guess
	fd.mu.Unlock()
	start := time.Now()
	if got, _ := search(); !slices.Equal(got, []string{"1"}) || time.Since(start) > time.Second {
		t.Fatalf("slow guess: tracks %v after %v", got, time.Since(start))
	}
	fd.mu.Lock()
	fd.slow = ""
	fd.mu.Unlock()
	fd.mu.Lock()
	fd.found[guess] = `{"data":[{"garbage`
	fd.mu.Unlock()
	if got, _ := search(); !slices.Equal(got, []string{"1"}) {
		t.Fatalf("garbage guess: tracks %v", got)
	}
	forgetLists()
	useHistoryStore(t, history.New(filepath.Join(t.TempDir(), "empty.jsonl")))
	rememberList(ListLiked, []deezer.Track{{ID: "9", Name: "Song", Artists: []deezer.Artist{{Name: "Band"}}}})
	if got, sent := search(); !slices.Equal(got, []string{"1"}) || len(sent) != 1 {
		t.Fatalf("Latin library: tracks %v, searches %q", got, sent)
	}
}
