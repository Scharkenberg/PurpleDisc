package engine

// Downloads (premium only, full tracks to disk) as jobs: one runs at a time, the
// others wait their turn; each reports its progress and can be canceled. Hosts start
// them, read the list when its version moves, and cancel them.

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"

	"github.com/Scharkenberg/PurpleDisc/v4/internal/config"
	"github.com/Scharkenberg/PurpleDisc/v4/internal/deezer"
)

// Download job states.
const (
	DownloadQueued   = "queued"
	DownloadRunning  = "running"
	DownloadDone     = "done"
	DownloadFailed   = "failed"
	DownloadCanceled = "canceled"
)

// keptDownloads is how many ended jobs the list keeps.
const keptDownloads = 20

// DownloadJob is one download: a track, an album or a playlist. Done counts the
// tracks handled so far (saved, skipped as already there, or failed) of Total.
type DownloadJob struct {
	ID     int64  `json:"id"`
	Kind   string `json:"kind"` // "track", "album" or "playlist"
	ItemID string `json:"itemId"`
	Title  string `json:"title"`
	State  string `json:"state"`
	Done   int    `json:"done"`
	Total  int    `json:"total"`
	Saved  int    `json:"saved"`
	Failed int    `json:"failed"`
	Error  string `json:"error,omitempty"`
	Dir    string `json:"dir"`
	Path   string `json:"path,omitempty"` // a track's file
}

// dlJob is a job with what runs it; hosts see only its DownloadJob.
type dlJob struct {
	DownloadJob
	ctx    context.Context
	cancel context.CancelFunc
	ended  chan struct{}
	client *deezer.Client
}

var (
	dlMu      sync.Mutex
	dlJobs    []*dlJob // oldest first
	dlNextID  int64
	dlWorking bool // a worker runs the queued jobs, oldest first
	dlVersion atomic.Int64
)

// For tests: the signed-in client, and the save of one job.
var (
	dlOnline = Online
	dlSave   = func(ctx context.Context, c *deezer.Client, kind, id, dir string, opts deezer.DownloadOptions) ([]string, error) {
		switch kind {
		case "album":
			return c.SaveAlbum(ctx, id, dir, opts)
		case "playlist":
			return c.SavePlaylist(ctx, id, dir, opts)
		}
		p, err := c.SaveTrack(ctx, id, dir)
		if err != nil {
			return nil, err
		}
		return []string{p}, nil
	}
)

var errDownloadKind = errors.New("unknown download kind")

// StartDownload queues a download of kind ("track", "album", "playlist") and id into
// the download folder and returns its job id. The same item already queued or running
// returns that job. It fails at once when there is no signed-in client.
func StartDownload(kind, id, title string) (int64, error) {
	if kind != "track" && kind != "album" && kind != "playlist" {
		return 0, errDownloadKind
	}
	if kind == "track" && refusedStation(id) {
		return 0, errLive
	}
	c, err := dlOnline()
	if err != nil {
		return 0, err
	}
	dlMu.Lock()
	for _, j := range dlJobs {
		if j.Kind == kind && j.ItemID == id && (j.State == DownloadQueued || j.State == DownloadRunning) {
			dlMu.Unlock()
			return j.ID, nil
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	dlNextID++
	j := &dlJob{DownloadJob: DownloadJob{ID: dlNextID, Kind: kind, ItemID: id, Title: title, State: DownloadQueued,
		Dir: config.LoadDownloadDir()}, ctx: ctx, cancel: cancel, ended: make(chan struct{}), client: c}
	if kind == "track" {
		j.Total = 1
	}
	dlJobs = append(dlJobs, j)
	trimDownloadsLocked()
	if !dlWorking {
		dlWorking = true
		go downloadWorker()
	}
	dlMu.Unlock()
	dlVersion.Add(1)
	return j.ID, nil
}

// downloadWorker runs the queued jobs one at a time, oldest first, until none is left.
func downloadWorker() {
	for {
		dlMu.Lock()
		var j *dlJob
		for _, x := range dlJobs {
			if x.State == DownloadQueued {
				j = x
				break
			}
		}
		if j == nil {
			dlWorking = false
			dlMu.Unlock()
			return
		}
		j.State = DownloadRunning
		dlMu.Unlock()
		dlVersion.Add(1)
		runDownload(j)
	}
}

func runDownload(j *dlJob) {
	defer close(j.ended)
	defer j.cancel()
	ctx := j.ctx
	if ctx.Err() != nil {
		endDownload(j, nil, ctx.Err())
		return
	}
	opts := deezer.DownloadOptions{SkipExisting: true, Progress: func(p deezer.DownloadProgress) {
		updateDownload(j, func() {
			// The batch saves several tracks at a time: the count only grows.
			j.Done++
			if p.Total > 0 {
				j.Total = p.Total
			}
			if p.Err != nil {
				j.Failed++
			}
		})
	}}
	saved, err := dlSave(ctx, j.client, j.Kind, j.ItemID, j.Dir, opts)
	endDownload(j, saved, err)
}

func endDownload(j *dlJob, saved []string, err error) {
	updateDownload(j, func() {
		j.Saved = len(saved)
		if j.Kind == "track" && len(saved) == 1 {
			j.Path = saved[0]
			j.Done = 1
		}
		switch {
		case errors.Is(err, context.Canceled):
			j.State = DownloadCanceled
		case err != nil:
			j.State, j.Error = DownloadFailed, err.Error()
		default:
			j.State = DownloadDone
		}
	})
}

func updateDownload(j *dlJob, fn func()) {
	dlMu.Lock()
	fn()
	dlMu.Unlock()
	dlVersion.Add(1)
}

// trimDownloadsLocked drops the oldest ended jobs beyond keptDownloads. Caller holds dlMu.
func trimDownloadsLocked() {
	ended := 0
	for _, j := range dlJobs {
		if j.State != DownloadQueued && j.State != DownloadRunning {
			ended++
		}
	}
	keep := dlJobs[:0]
	for _, j := range dlJobs {
		if ended > keptDownloads && j.State != DownloadQueued && j.State != DownloadRunning {
			ended--
			continue
		}
		keep = append(keep, j)
	}
	dlJobs = keep
}

// DownloadJobs returns the jobs, newest first.
func DownloadJobs() []DownloadJob {
	dlMu.Lock()
	defer dlMu.Unlock()
	out := make([]DownloadJob, 0, len(dlJobs))
	for i := len(dlJobs) - 1; i >= 0; i-- {
		out = append(out, dlJobs[i].DownloadJob)
	}
	return out
}

// DownloadJobsVersion moves whenever a job starts, progresses or ends.
func DownloadJobsVersion() int64 { return dlVersion.Load() }

// CancelDownload stops job id (between tracks for a batch); false when it had ended
// or does not exist.
func CancelDownload(id int64) bool {
	dlMu.Lock()
	var j *dlJob
	for _, x := range dlJobs {
		if x.ID == id && (x.State == DownloadQueued || x.State == DownloadRunning) {
			j = x
		}
	}
	dlMu.Unlock()
	if j == nil {
		return false
	}
	cancelJob(j)
	return true
}

// cancelJob cancels a running job, which then ends itself, or ends a queued one here.
func cancelJob(j *dlJob) {
	j.cancel()
	dlMu.Lock()
	queued := j.State == DownloadQueued
	if queued {
		j.State = DownloadCanceled
	}
	dlMu.Unlock()
	if queued {
		close(j.ended)
		dlVersion.Add(1)
	}
}

// cancelDownloads stops every job (sign-out).
func cancelDownloads() {
	dlMu.Lock()
	var live []*dlJob
	for _, j := range dlJobs {
		if j.State == DownloadQueued || j.State == DownloadRunning {
			live = append(live, j)
		}
	}
	dlMu.Unlock()
	for _, j := range live {
		cancelJob(j)
	}
}

// waitDownload blocks until job id ended and returns it.
func waitDownload(id int64) DownloadJob {
	dlMu.Lock()
	var j *dlJob
	for _, x := range dlJobs {
		if x.ID == id {
			j = x
		}
	}
	dlMu.Unlock()
	if j == nil {
		return DownloadJob{}
	}
	<-j.ended
	dlMu.Lock()
	defer dlMu.Unlock()
	return j.DownloadJob
}

// DownloadTrack saves a track into dir ("" = the download folder) and returns its
// path. Blocking; premium only. A dir of its own runs outside the job list.
func DownloadTrack(id, dir string) (string, error) {
	if dir != "" && dir != config.LoadDownloadDir() {
		c, err := dlOnline()
		if err != nil {
			return "", err
		}
		return c.SaveTrack(context.Background(), id, dir)
	}
	jid, err := StartDownload("track", id, "")
	if err != nil {
		return "", err
	}
	j := waitDownload(jid)
	if j.Error != "" {
		return "", errors.New(j.Error)
	}
	if j.State == DownloadCanceled {
		return "", context.Canceled
	}
	return j.Path, nil
}

// DownloadAlbum saves every album track not yet in the download folder and returns
// {"saved":N,"failed":N,"dir":"...","error":""} (error "" on full success). Blocking;
// premium only.
func DownloadAlbum(id string) (map[string]any, error) { return downloadBatch("album", id) }

// DownloadPlaylist is DownloadAlbum for a playlist.
func DownloadPlaylist(id string) (map[string]any, error) { return downloadBatch("playlist", id) }

func downloadBatch(kind, id string) (map[string]any, error) {
	jid, err := StartDownload(kind, id, "")
	if err != nil {
		return nil, err
	}
	j := waitDownload(jid)
	msg := j.Error
	if j.State == DownloadCanceled {
		msg = context.Canceled.Error()
	}
	return map[string]any{"saved": j.Saved, "failed": j.Failed, "dir": j.Dir, "error": msg}, nil
}
