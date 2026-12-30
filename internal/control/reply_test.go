package control

import (
	"fmt"
	"net/http/httptest"
	"testing"
)

// bigState is a state with a 10,000-track queue at version 7.
func bigState() State {
	q := make([]Track, 10000)
	for i := range q {
		q[i] = Track{ID: fmt.Sprint(3135556 + i), Title: "Harder, Better, Faster, Stronger", Artist: "Daft Punk",
			Album: "Discovery", DurationMS: 224000, ArtworkURL: "https://cdn-images.dzcdn.net/images/cover/x/250x250.jpg",
			Link: "https://www.deezer.com/track/3135556"}
	}
	return State{State: "playing", Queue: q, QueueVersion: 7}
}

// A command asked with ?since= the queue version its sender holds answers without the queue.
func TestCommandReplyLeavesOutAKnownQueue(t *testing.T) {
	st := bigState()
	s := New(Config{}, func() State { return st }, nil, Commands{Seek: func(int64) {}}, nil)
	w := httptest.NewRecorder()
	s.handleSeek(w, httptest.NewRequest("POST", "/seek?ms=5&since=7", nil))
	if n := w.Body.Len(); n > 1024 {
		t.Fatalf("a command reply with since=7 is %d bytes: the queue was sent again", n)
	}
	w = httptest.NewRecorder()
	s.handleSeek(w, httptest.NewRequest("POST", "/seek?ms=5", nil))
	if w.Body.Len() < 100000 {
		t.Fatal("without since the reply carries the queue")
	}
}

func BenchmarkCommandReply(b *testing.B) {
	st := bigState()
	s := New(Config{}, func() State { return st }, nil, Commands{Seek: func(int64) {}}, nil)
	for b.Loop() {
		w := httptest.NewRecorder()
		s.handleSeek(w, httptest.NewRequest("POST", "/seek?ms=5&since=7", nil))
	}
}
