package audio

import (
	"bytes"
	"testing"
	"time"
)

// A full ring holds its writer until a quarter of it is free, so the decoder refills in
// batches rather than after every device callback.
func TestRingWriterWaitsForRoom(t *testing.T) {
	r := newPCMRing(1024)
	seq := r.seq()
	if !r.write(make([]byte, 1024), seq) {
		t.Fatal("first write refused")
	}
	done := make(chan struct{})
	go func() {
		_, _, _ = r.fill(bytes.NewReader(make([]byte, 1024)), seq, 1024)
		close(done)
	}()
	time.Sleep(50 * time.Millisecond) // the writer blocks on the full ring
	buf := make([]byte, 64)
	for range 3 { // 192 bytes free: under a quarter
		r.read(buf)
	}
	select {
	case <-done:
		t.Fatal("writer woke before a quarter of the ring was free")
	case <-time.After(50 * time.Millisecond):
	}
	r.read(buf) // 256 free: a quarter
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("writer still blocked with a quarter of the ring free")
	}
	if got := r.buffered(); got != 1024 {
		t.Fatalf("buffered %d after the refill, want 1024", got)
	}
}
