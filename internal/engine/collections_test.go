package engine

import (
	"strings"
	"testing"

	"github.com/Scharkenberg/PurpleDisc/v4/internal/deezer"
)

func queueIDs() string {
	ts, _, _ := QueueSnapshot()
	ids := make([]string, len(ts))
	for i, t := range ts {
		ids[i] = t.ID
	}
	return strings.Join(ids, ",")
}

// A whole album goes to a playlist in one request; a whole playlist or album goes after the
// playing track or at the end of the queue.
func TestCollectionToPlaylistAndQueue(t *testing.T) {
	fd := offlineEngine(t, "1001")
	t.Cleanup(resetEngineQueue)
	fd.setPlaylist("9", "1", "2", "3")
	fd.mu.Lock()
	fd.albums["4"] = []string{"5", "6"}
	fd.mu.Unlock()

	if n, err := AddCollectionToPlaylist("album", "4", "9"); err != nil || n != 2 {
		t.Fatalf("album to playlist: %d %v, want 2", n, err)
	}
	fd.mu.Lock()
	var adds []string
	for _, l := range fd.logs {
		if strings.HasPrefix(l, "playlist.addSongs ") {
			adds = append(adds, l)
		}
	}
	fd.mu.Unlock()
	if len(adds) != 1 || !strings.Contains(adds[0], `"songs":[["5",0],["6",0]]`) || !strings.Contains(adds[0], `"playlist_id":"9"`) {
		t.Fatalf("addSongs requests %q, want one with both tracks", adds)
	}

	engineQueueSet([]deezer.Track{{ID: "a"}, {ID: "b"}})
	if n, err := QueueCollection("album", "4", true); err != nil || n != 2 || queueIDs() != "a,5,6,b" {
		t.Fatalf("album next: %d %v, queue %s", n, err, queueIDs())
	}
	// Add to queue goes after the rows placed after the playing one (Deezer's app).
	if n, err := QueueCollection("playlist", "9", false); err != nil || n != 3 || queueIDs() != "a,5,6,1,2,3,b" {
		t.Fatalf("playlist last: %d %v, queue %s", n, err, queueIDs())
	}
	if _, err := QueueCollection("artist", "4", false); err == nil {
		t.Fatal("an artist is no collection here")
	}
}
