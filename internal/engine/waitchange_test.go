package engine

import (
	"testing"
	"time"
)

func TestWaitChange(t *testing.T) {
	gen := WaitChange(-1, 0) // a stale generation answers at once
	if got := WaitChange(gen, 10*time.Millisecond); got != gen {
		t.Fatalf("no change: got %d, want %d", got, gen)
	}
	go func() {
		time.Sleep(20 * time.Millisecond)
		signalChange()
	}()
	start := time.Now()
	if got := WaitChange(gen, 5*time.Second); got != gen+1 {
		t.Fatalf("after a change: got %d, want %d", got, gen+1)
	}
	if time.Since(start) > 2*time.Second {
		t.Fatal("the change did not end the wait")
	}
	// A version a host reads (here the downloads') ends the wait too.
	gen = WaitChange(-1, 0)
	v0 := DownloadJobsVersion()
	go func() {
		time.Sleep(20 * time.Millisecond)
		dlVersion.bump()
	}()
	if got := WaitChange(gen, 5*time.Second); got == gen || DownloadJobsVersion() != v0+1 {
		t.Fatalf("after a version move: gen %d (was %d), version %d", got, gen, DownloadJobsVersion())
	}
}
