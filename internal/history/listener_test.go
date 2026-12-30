package history

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/Scharkenberg/PurpleDisc/v4/internal/config"
)

// The one file of before goes to the first listener since, whole; the others have their own.
func TestHistoryIsEachListenersOwn(t *testing.T) {
	dir := t.TempDir()
	config.SetBaseDir(dir)
	t.Cleanup(func() { config.SetBaseDir("") })
	old := New(filepath.Join(dir, "history.jsonl"))
	if err := old.Record(Entry{TrackID: "old"}); err != nil {
		t.Fatal(err)
	}
	for _, step := range []struct {
		uid, add, want string
	}{{"1", "a", "a old"}, {"2", "b", "b"}, {"1", "c", "c a old"}} {
		s, err := For(step.uid)
		if err != nil {
			t.Fatal(err)
		}
		if err := s.Record(Entry{TrackID: step.add}); err != nil {
			t.Fatal(err)
		}
		es, err := s.Recent(10)
		if err != nil {
			t.Fatal(err)
		}
		got := ""
		for _, e := range es {
			got += " " + e.TrackID
		}
		if got != " "+step.want {
			t.Errorf("listener %s sees%s, want %s", step.uid, got, step.want)
		}
	}
	if _, err := os.Stat(old.Path()); !os.IsNotExist(err) {
		t.Errorf("the old file is still there: %v", err)
	}
	for _, uid := range []string{"", "../1"} {
		if _, err := For(uid); err == nil {
			t.Errorf("For(%q) gave a store", uid)
		}
	}
}
