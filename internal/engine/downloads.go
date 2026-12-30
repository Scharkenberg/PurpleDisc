package engine

// Downloads (premium only, full tracks to disk) as jobs: up to three track jobs, or one
// album or playlist job (which saves three tracks at a time), run at once; the others wait
// their turn. Each reports its progress and can be canceled. Hosts start
// them, read the list when its version moves, and cancel them.

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"sync"

	"github.com/Scharkenberg/PurpleDisc/v4/internal/config"
	"github.com/Scharkenberg/PurpleDisc/v4/internal/deezer"
	"github.com/Scharkenberg/PurpleDisc/v4/internal/i18n"
	pdlog "github.com/Scharkenberg/PurpleDisc/v4/internal/log"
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
	Error  string `json:"error,omitempty"` // the sentence to show, in the engine's language
	// ErrorKind is the failure's kind (ErrorKind: "network", "server", …) for a host's own text.
	ErrorKind string `json:"errorKind,omitempty"`
	Dir       string `json:"dir"`
	Path      string `json:"path,omitempty"` // a track's file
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
	dlRunning int  // jobs running: up to three tracks, or one batch (which saves three at a time)
	dlBatch   bool // the running job is an album or a playlist
	dlVersion pollVersion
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

// downloadTitle is the name of the item a job saves, "" when it cannot be read (a test
// replaces it, as it does dlSave).
var downloadTitle = func(ctx context.Context, c *deezer.Client, kind, id string) string {
	if c == nil {
		return ""
	}
	switch kind {
	case "track":
		if t, err := c.TrackCtx(ctx, id); err == nil {
			return t.Name
		}
	case "playlist":
		if p, err := c.PlaylistInfo(id); err == nil {
			return p.Name
		}
	case "album":
		if ts, err := AlbumTracks(id); err == nil && len(ts) > 0 {
			return ts[0].AlbumName
		}
	}
	return ""
}

// StartDownload queues a download of kind ("track", "album", "playlist") and id into
// the download folder and returns its job id. The same item already queued or running
// returns that job. It fails at once when there is no signed-in client.
func StartDownload(kind, id, title string) (int64, error) {
	return startDownloadIn(kind, id, title, config.LoadDownloadDir())
}

// startDownloadIn is StartDownload into dir.
func startDownloadIn(kind, id, title, dir string) (int64, error) {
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
		if j.Kind == kind && j.ItemID == id && j.Dir == dir && (j.State == DownloadQueued || j.State == DownloadRunning) {
			dlMu.Unlock()
			return j.ID, nil
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	dlNextID++
	j := &dlJob{DownloadJob: DownloadJob{ID: dlNextID, Kind: kind, ItemID: id, Title: title, State: DownloadQueued,
		Dir: dir}, ctx: ctx, cancel: cancel, ended: make(chan struct{}), client: c}
	if kind == "track" {
		j.Total = 1
	}
	dlJobs = append(dlJobs, j)
	trimDownloadsLocked()
	pumpDownloadsLocked()
	dlMu.Unlock()
	dlVersion.bump()
	return j.ID, nil
}

// pumpDownloadsLocked starts the queued jobs, oldest first: three tracks at a time, as a batch
// saves three of its tracks at a time, and a batch alone. Each ended job starts the next.
func pumpDownloadsLocked() {
	for _, j := range dlJobs {
		if j.State != DownloadQueued {
			continue
		}
		batch := j.Kind != "track"
		if dlRunning > 0 && (batch || dlBatch) || dlRunning >= 3 {
			return // the oldest waits for room; none skips ahead of it
		}
		j.State = DownloadRunning
		dlRunning++
		dlBatch = dlBatch || batch
		go func() {
			dlVersion.bump()
			runDownload(j)
			dlMu.Lock()
			dlRunning--
			if batch {
				dlBatch = false
			}
			pumpDownloadsLocked()
			dlMu.Unlock()
		}()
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
	if j.Title == "" { // a job started without one (the blocking calls) names its item
		if title := downloadTitle(ctx, j.client, j.Kind, j.ItemID); title != "" {
			updateDownload(j, func() { j.Title = title })
		}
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
			pdlog.Warn("download %s %s: %v", j.Kind, j.ItemID, err)
			msg := ErrorText(err, "")
			if msg == "" {
				msg = err.Error()
			}
			// A file system error is about the folder: it is named.
			if pe := (*fs.PathError)(nil); errors.As(err, &pe) {
				msg = i18n.Tf("Could not write to %s", j.Dir) + " (" + pe.Err.Error() + ")"
			}
			j.State, j.Error, j.ErrorKind = DownloadFailed, msg, ErrorKind(err)
		default:
			j.State = DownloadDone
		}
	})
}

func updateDownload(j *dlJob, fn func()) {
	dlMu.Lock()
	fn()
	dlMu.Unlock()
	dlVersion.bump()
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

// StatusLine is the job as the Go hosts' status line says it: its progress while it runs, how it
// ended after (where it saved, with saved of total when some tracks failed).
func (j DownloadJob) StatusLine() string {
	switch j.State {
	case DownloadQueued, DownloadRunning:
		line := i18n.Tf("Downloading %s…", j.Title)
		if j.Total > 1 {
			line += fmt.Sprintf(" %d/%d", j.Done, j.Total)
		}
		return line
	case DownloadCanceled:
		return i18n.Tf("Download canceled: %s", j.Title)
	case DownloadFailed:
		return i18n.Tf("Download failed: %s", j.Error)
	}
	where := j.Path
	if where == "" {
		where = j.Dir
	}
	line := i18n.Tf("Saved to %s", where)
	if j.Failed > 0 {
		line += fmt.Sprintf(" (%d/%d)", j.Saved, j.Saved+j.Failed)
	}
	return line
}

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
		dlVersion.bump()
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
// path. Blocking; premium only. A dir of its own is a job like any other (sign-out
// cancels it, a station is refused).
func DownloadTrack(id, dir string) (string, error) {
	if dir == "" {
		dir = config.LoadDownloadDir()
	}
	jid, err := startDownloadIn("track", id, "", dir)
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
