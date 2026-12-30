package queue

import (
	"testing"

	"github.com/Scharkenberg/PurpleDisc/v4/internal/deezer"
)

// Appending 5,000 tracks to a shuffled queue of 10,000.
func BenchmarkAppendShuffled(b *testing.B) {
	add := make([]deezer.Track, 5000)
	base := make([]deezer.Track, 10000)
	for b.Loop() {
		b.StopTimer()
		q := New()
		q.Set(base, 100)
		q.SetShuffle(true)
		b.StartTimer()
		q.Append(add...)
	}
}

// Moving a row of 10,000 a few places (a drag in the middle of the queue).
func BenchmarkMove(b *testing.B) {
	q := New()
	q.Set(make([]deezer.Track, 10000), 0)
	for b.Loop() {
		q.Move(100, 105)
	}
}
