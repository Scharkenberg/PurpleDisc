package queue

import (
	"strings"
	"testing"

	"github.com/Scharkenberg/PurpleDisc/v4/internal/deezer"
)

func idLine(q *Queue) string {
	var s []string
	for _, t := range q.Tracks() {
		s = append(s, t.ID)
	}
	return strings.Join(s, " ")
}

func tr(ids ...string) []deezer.Track {
	out := make([]deezer.Track, len(ids))
	for i, id := range ids {
		out[i] = deezer.Track{ID: id}
	}
	return out
}

// Add to queue goes after the current row and the rows placed there before (Play next first);
// playing on uses them up, a jump ends their run.
func TestAddToQueuePlacement(t *testing.T) {
	q := New()
	q.Set(tr("a", "b", "c"), 0)
	q.AddToQueue(tr("x")...)
	q.AddToQueue(tr("y")...)
	q.InsertAfterCurrent(tr("n")...)
	q.AddToQueue(tr("z")...)
	if got := idLine(q); got != "a n x y z b c" {
		t.Fatalf("placed: %s", got)
	}
	q.Next() // n
	q.Next() // x
	q.AddToQueue(tr("w")...)
	if got := idLine(q); got != "a n x y z w b c" {
		t.Fatalf("after two steps: %s", got)
	}
	q.SetIndex(6) // b: the run ends
	q.AddToQueue(tr("v")...)
	if got := idLine(q); got != "a n x y z w b v c" {
		t.Fatalf("after a jump: %s", got)
	}
	q.Remove(7) // v, the placed row
	q.AddToQueue(tr("u")...)
	if got := idLine(q); got != "a n x y z w b u c" {
		t.Fatalf("after removing the placed row: %s", got)
	}
	empty := New()
	empty.AddToQueue(tr("p")...)
	if got := idLine(empty); got != "p" || empty.Index() != -1 {
		t.Fatalf("no current row: %s, index %d", got, empty.Index())
	}
}

// Under shuffle the added rows play next, in the order added.
func TestAddToQueueShuffled(t *testing.T) {
	q := New()
	q.Set(tr("a", "b", "c", "d"), 0)
	q.SetShuffle(true)
	q.AddToQueue(tr("x")...)
	q.AddToQueue(tr("y")...)
	var played []string
	for range 2 {
		q.Next()
		c, _ := q.Current()
		played = append(played, c.ID)
	}
	if strings.Join(played, " ") != "x y" {
		t.Fatalf("shuffled, next two: %v", played)
	}
}
