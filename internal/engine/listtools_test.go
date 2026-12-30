package engine

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Scharkenberg/PurpleDisc/v4/internal/deezer"
	"github.com/Scharkenberg/PurpleDisc/v4/internal/history"
)

func TestCleanupFindsCopiesAndUnavailable(t *testing.T) {
	a := []deezer.Artist{{ID: "7", Name: "A"}}
	ts := []deezer.Track{
		{ID: "1", Name: "Song", Artists: a, DurationMS: 200_000},
		{ID: "2", Name: "song ", Artists: a, DurationMS: 201_000},                         // another release of 1
		{ID: "3", Name: "Song", Artists: a, DurationMS: 260_000},                          // a longer version: kept
		{ID: "4", Name: "Other", Artists: a, Unavailable: true},                           // streamed nowhere
		{ID: "5", Name: "Song", Artists: []deezer.Artist{{ID: "8"}}, DurationMS: 200_000}, // another artist
	}
	rep := cleanup(ts)
	if len(rep.Duplicates) != 1 || rep.Duplicates[0].ID != "2" {
		t.Fatalf("duplicates %+v, want 2", rep.Duplicates)
	}
	if len(rep.Unavailable) != 1 || rep.Unavailable[0].ID != "4" {
		t.Fatalf("unavailable %+v, want 4", rep.Unavailable)
	}
}

// The hosts without a save dialog export the history to the download folder; sizes read alike.
func TestExportHistoryAndSizeText(t *testing.T) {
	cacheProfile(t)
	st := history.New(filepath.Join(t.TempDir(), "history.jsonl"))
	useHistoryStore(t, st)
	e, _ := listenEntry(deezer.Track{ID: "7", Name: "Song", Artists: []deezer.Artist{{Name: "Band"}}, DurationMS: 200000}, history.KindTrack, 150000)
	if err := st.Record(e); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	if err := SetDownloadDir(dir); err != nil {
		t.Fatal(err)
	}
	path, err := ExportHistory()
	if err != nil || filepath.Dir(path) != dir {
		t.Fatalf("exported to %q: %v", path, err)
	}
	if b, _ := os.ReadFile(path); !strings.Contains(string(b), "Song,Band") {
		t.Fatalf("file holds %q", b)
	}
	for n, want := range map[int64]string{840_000: "840 KB", 12_340_000: "12.3 MB", 1_260_000_000: "1.3 GB"} {
		if got := SizeText(n); got != want {
			t.Errorf("SizeText(%d) = %q, want %q", n, got, want)
		}
	}
}

// The clean-up's question and lines are the engine's, so every app asks alike.
func TestCleanupLines(t *testing.T) {
	a := deezer.Track{ID: "1", Name: "Song", Artists: []deezer.Artist{{ID: "9"}}, DurationMS: 200000}
	b := a
	b.ID = "2"
	if r := cleanup([]deezer.Track{a, b, {ID: "3", Unavailable: true}}); r.Question != "Remove 1 copies and 1 unavailable tracks?" || r.Removed != "Removed 2 tracks" || r.Line != "" {
		t.Fatalf("%q %q %q", r.Question, r.Removed, r.Line)
	}
	if r := cleanup([]deezer.Track{a}); r.Question != "" || r.Line != "Nothing to clean up" {
		t.Fatalf("nothing: %q %q", r.Question, r.Line)
	}
}

func TestQRPNG(t *testing.T) {
	if b := QRPNG("https://www.deezer.com/track/3135556", 256); len(b) < 8 || string(b[1:4]) != "PNG" {
		t.Fatal("no PNG")
	}
}
