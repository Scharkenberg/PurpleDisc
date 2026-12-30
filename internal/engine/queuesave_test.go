package engine

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/Scharkenberg/PurpleDisc/v4/internal/deezer"
)

// The queue is kept per account across a sign-out: its rows with their kind and list, the
// current row and where it was left.
func TestQueueSavedAndRestored(t *testing.T) {
	offlineEngine(t, "1001")
	t.Cleanup(forgetQueue)
	rows := []deezer.Track{
		{ID: "101", Name: "Song", CtxType: "playlist_page", CtxID: "9"},
		{ID: "77", Name: "Episode", Episode: true},
		{ID: "102", Name: "Other"},
	}
	QueueSetTracks(rows)
	queueMu.Lock()
	engineQ.AlignIndex(1)
	queueMu.Unlock()
	saveQueueNow()
	forgetQueue()
	if ts, _, _ := QueueSnapshot(); len(ts) != 0 {
		t.Fatalf("forgotten queue holds %d rows", len(ts))
	}
	restoreQueue("1001")
	ts, index, _ := QueueSnapshot()
	if len(ts) != 3 || index != 1 || !ts[1].Episode || ts[0].CtxType != "playlist_page" || ts[0].CtxID != "9" {
		t.Fatalf("restored %+v at %d", ts, index)
	}
	if KindOf(ts[1]) != "episode" {
		t.Fatalf("an episode row's kind is %q", KindOf(ts[1]))
	}
	// Another account has none: nothing restored.
	forgetQueue()
	restoreQueue("2002")
	if ts, _, _ := QueueSnapshot(); len(ts) != 0 {
		t.Fatal("another account's queue restored")
	}
}

// A restored shuffled queue reports shuffle on, and its resume belongs to its row only.
func TestRestoredQueueShuffleAndResume(t *testing.T) {
	offlineEngine(t, "1001")
	t.Cleanup(forgetQueue)
	t.Cleanup(func() { engineSetShuffle(false) })
	QueueSetTracks([]deezer.Track{{ID: "101"}, {ID: "102"}, {ID: "103"}})
	engineSetShuffle(true)
	saveQueueNow()
	forgetQueue()
	queueMu.Lock()
	shuffleOn = false
	queueMu.Unlock()
	restoreQueue("1001")
	if !Shuffle() {
		t.Fatal("a shuffled queue came back with shuffle off")
	}
	qsave.Lock()
	qsave.resumeMS = 5000
	id := qsave.resumeID
	qsave.Unlock()
	if QueueResumeMS() != 5000 {
		t.Fatal("the restored row lost its resume")
	}
	QueueSetTracks([]deezer.Track{{ID: "999"}}) // the restored row is gone
	if QueueResumeMS() != 0 {
		t.Fatalf("row 999 shows the resume of %s", id)
	}
}

// The queue.json an app kept before the engine kept the queue is taken over at the first
// restore, then removed; another account's stays.
func TestLegacyQueueTakenOver(t *testing.T) {
	offlineEngine(t, "1001")
	t.Cleanup(forgetQueue)
	t.Cleanup(func() { engineSetShuffle(false); SetLegacyQueueFile("") })
	legacy := filepath.Join(t.TempDir(), "queue.json")
	SetLegacyQueueFile(legacy)
	// As the apps wrote it: rows in play order (shuffled), natural their natural order.
	const old = `{"userId":"1001","tracks":[
		{"track":{"id":"103","name":"C","durationMs":1000,"artistLine":"X","artists":[{"id":"1","name":"X"}],"albumName":"","artworkUrl":"","explicit":false},"episode":false,"listenType":"album_page","listenId":"5"},
		{"track":{"id":"77","name":"Ep","durationMs":1000,"artistLine":"","artists":[],"albumName":"","artworkUrl":"","explicit":false},"episode":true,"listenType":"","listenId":""},
		{"track":{"id":"101","name":"A","durationMs":1000,"artistLine":"X","artists":[],"albumName":"","artworkUrl":"","explicit":false},"episode":false,"listenType":"playlist_page","listenId":"9"}],
		"index":0,"positionMs":42000,"shuffle":true,"repeat":1,"natural":[2,1,0]}`
	if err := os.WriteFile(legacy, []byte(old), 0o600); err != nil {
		t.Fatal(err)
	}
	restoreQueue("2002") // another account: left alone
	if _, err := os.Stat(legacy); err != nil {
		t.Fatal("another account's restore removed the old queue")
	}
	if ts, _, _ := QueueSnapshot(); len(ts) != 0 {
		t.Fatal("another account's old queue restored")
	}
	restoreQueue("1001")
	ts, index, _ := QueueSnapshot()
	if len(ts) != 3 || ts[0].ID != "101" || ts[1].ID != "77" || ts[2].ID != "103" {
		t.Fatalf("rows %+v, want the natural order 101 77 103", ts)
	}
	if ts[index].ID != "103" || !Shuffle() || !ts[1].Episode || ts[2].CtxType != "album_page" || ts[2].CtxID != "5" {
		t.Fatalf("restored %+v at %d, shuffle %v", ts, index, Shuffle())
	}
	if QueueResumeMS() != 42000 {
		t.Fatalf("resume %d, want 42000", QueueResumeMS())
	}
	if _, err := os.Stat(legacy); !os.IsNotExist(err) {
		t.Fatal("the old queue stayed after it was taken over")
	}
	if _, err := os.Stat(queuePath("1001")); err != nil {
		t.Fatalf("no engine queue file: %v", err)
	}
}

// A row played from a list makes that list the listen context.
func TestRowStartSetsContext(t *testing.T) {
	t.Cleanup(func() { SetListenContext("", "") })
	SetListenContext("search_page", "q")
	rowStarted(deezer.Track{ID: "101", CtxType: "album_page", CtxID: "5"})
	if typ, id := ListenContext(); typ != "album_page" || id != "5" {
		t.Fatalf("context %s %s", typ, id)
	}
	rowStarted(deezer.Track{ID: "102"}) // a row without one keeps the last
	if typ, _ := ListenContext(); typ != "album_page" {
		t.Fatalf("context %s", typ)
	}
}
