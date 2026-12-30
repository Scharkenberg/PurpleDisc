package engine

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/Scharkenberg/PurpleDisc/v4/internal/deezer"
)

// fakeDownloads replaces the client and the save; release lets each save of a batch go
// on by one track, and every save ends when its context is canceled.
func fakeDownloads(t *testing.T, total int) (release chan struct{}) {
	t.Helper()
	release = make(chan struct{}, 64)
	oldOnline, oldSave, oldTitle := dlOnline, dlSave, downloadTitle
	dlOnline = func() (*deezer.Client, error) { return &deezer.Client{}, nil }
	downloadTitle = func(context.Context, *deezer.Client, string, string) string { return "" } // nothing asks Deezer
	dlSave = func(ctx context.Context, _ *deezer.Client, kind, id, dir string, opts deezer.DownloadOptions) ([]string, error) {
		var saved []string
		n := total
		if kind == "track" {
			n = 1
		}
		for i := 1; i <= n; i++ {
			select {
			case <-release:
			case <-ctx.Done():
				return saved, ctx.Err()
			}
			var err error
			if id == "bad" && i == 2 {
				err = errors.New("boom")
			} else {
				saved = append(saved, dir+"/"+id)
			}
			opts.Progress(deezer.DownloadProgress{Index: i, Total: n, Err: err})
		}
		return saved, nil
	}
	t.Cleanup(func() {
		cancelDownloads()
		waitFor(t, "the jobs to end", func() bool {
			dlMu.Lock()
			defer dlMu.Unlock()
			return dlRunning == 0
		})
		dlOnline, dlSave, downloadTitle = oldOnline, oldSave, oldTitle
		dlMu.Lock()
		dlJobs = nil
		dlMu.Unlock()
	})
	return release
}

func job(t *testing.T, id int64) DownloadJob {
	t.Helper()
	for _, j := range DownloadJobs() {
		if j.ID == id {
			return j
		}
	}
	t.Fatalf("job %d not listed", id)
	return DownloadJob{}
}

func waitFor(t *testing.T, what string, ok func() bool) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for !ok() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func TestDownloadJobProgressesAndEnds(t *testing.T) {
	release := fakeDownloads(t, 3)
	v := DownloadJobsVersion()
	id, err := StartDownload("album", "a1", "Album")
	if err != nil {
		t.Fatal(err)
	}
	release <- struct{}{}
	waitFor(t, "one track", func() bool { return job(t, id).Done == 1 })
	if j := job(t, id); j.State != DownloadRunning || j.Total != 3 {
		t.Fatalf("mid-batch job = %+v", j)
	}
	release <- struct{}{}
	release <- struct{}{}
	waitFor(t, "the end", func() bool { return job(t, id).State == DownloadDone })
	if j := job(t, id); j.Saved != 3 || j.Failed != 0 || j.Done != 3 {
		t.Fatalf("ended job = %+v", j)
	}
	if DownloadJobsVersion() == v {
		t.Fatal("the version did not move")
	}
}

func TestDownloadSameItemReusesJobAndRunsOneAtATime(t *testing.T) {
	release := fakeDownloads(t, 2)
	a, _ := StartDownload("album", "a1", "")
	again, _ := StartDownload("album", "a1", "")
	if a != again {
		t.Fatalf("same album started twice: %d, %d", a, again)
	}
	b, _ := StartDownload("playlist", "p1", "")
	waitFor(t, "the first job running", func() bool { return job(t, a).State == DownloadRunning })
	if j := job(t, b); j.State != DownloadQueued {
		t.Fatalf("second job = %s while the first runs", j.State)
	}
	if list := DownloadJobs(); list[0].ID != b {
		t.Fatal("the list is not newest first")
	}
	for range 4 {
		release <- struct{}{}
	}
	waitFor(t, "both ended", func() bool { return job(t, b).State == DownloadDone })
}

func TestDownloadCancelMidBatchAndWhileQueued(t *testing.T) {
	release := fakeDownloads(t, 5)
	a, _ := StartDownload("album", "a1", "")
	b, _ := StartDownload("album", "a2", "")
	release <- struct{}{}
	waitFor(t, "one track", func() bool { return job(t, a).Done == 1 })
	if !CancelDownload(b) || !CancelDownload(a) {
		t.Fatal("cancel refused")
	}
	waitFor(t, "both canceled", func() bool {
		return job(t, a).State == DownloadCanceled && job(t, b).State == DownloadCanceled
	})
	if j := job(t, a); j.Saved != 1 {
		t.Fatalf("canceled job kept %d saved, want 1", j.Saved)
	}
	if CancelDownload(a) {
		t.Fatal("an ended job was canceled again")
	}
}

func TestDownloadBatchWrapperReportsFailures(t *testing.T) {
	release := fakeDownloads(t, 3)
	for range 3 {
		release <- struct{}{}
	}
	got, err := DownloadAlbum("bad")
	if err != nil {
		t.Fatal(err)
	}
	if got["saved"] != 2 || got["failed"] != 1 || got["error"] != "" {
		t.Fatalf("summary = %v", got)
	}
	release <- struct{}{}
	if p, err := DownloadTrack("t1", ""); err != nil || p == "" {
		t.Fatalf("DownloadTrack = %q, %v", p, err)
	}
}

func TestDownloadUnknownKindAndNoClient(t *testing.T) {
	fakeDownloads(t, 1)
	if _, err := StartDownload("artist", "x", ""); err == nil {
		t.Fatal("an unknown kind was started")
	}
	dlOnline = func() (*deezer.Client, error) { return nil, errNotReady }
	if _, err := StartDownload("album", "x", ""); err == nil {
		t.Fatal("started without a client")
	}
}

func TestDownloadListKeepsRecentEndedJobs(t *testing.T) {
	release := fakeDownloads(t, 1)
	var last int64
	for i := range keptDownloads + 5 {
		release <- struct{}{}
		id, _ := StartDownload("track", string(rune('a'+i)), "")
		waitFor(t, "a track", func() bool { return job(t, id).State == DownloadDone })
		last = id
	}
	_, _ = StartDownload("track", "z", "")
	if n := len(DownloadJobs()); n > keptDownloads+1 {
		t.Fatalf("%d jobs kept", n)
	}
	job(t, last)
}

// A failed job carries the sentence a host shows, in the engine's language, and its kind.
func TestFailedJobSaysWhy(t *testing.T) {
	j := &dlJob{DownloadJob: DownloadJob{Kind: "track", ItemID: "1"}}
	endDownload(j, nil, fmt.Errorf("get: %w", deezer.ErrNoNetwork))
	if j.State != DownloadFailed || j.ErrorKind != "network" || j.Error != Text("errornetwork", "") {
		t.Fatalf("job %+v", j.DownloadJob)
	}
}
