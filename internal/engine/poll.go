package engine

// What every host's poll reads, in one place: the fast fields in one call (PollSnapshot), the
// settings fields behind a version (SettingsVersion) so a host reads their strings only when one
// of them moved, and the queue's advance rules (QueueNext, PreviousRestarts, GiveUp).

import (
	"sync"
	"sync/atomic"
	"time"
)

// change wakes hosts waiting in WaitChange: its gen moves and ch closes at every player state
// change, now-playing change, control-state nudge and move of a version the poll reads (the
// favorites, offline music, downloads, another player): all a host shows but the position.
var change = struct {
	sync.Mutex
	gen int64
	ch  chan struct{}
}{ch: make(chan struct{})}

func signalChange() {
	change.Lock()
	change.gen++
	close(change.ch)
	change.ch = make(chan struct{})
	change.Unlock()
	// The control server's event stream follows the same changes: it has no timer of its own.
	if s := ctrlLive.Load(); s != nil {
		s.NotifyStateChanged()
	}
	// The live socket follows play and pause out of sight (liveLoop).
	kickLive()
}

// WaitChange blocks until the change generation differs from gen or timeout passes, and returns
// the generation of then. A host in the background waits here instead of polling on a timer;
// WakeChange releases it early (the app came to the front).
func WaitChange(gen int64, timeout time.Duration) int64 {
	change.Lock()
	cur, ch := change.gen, change.ch
	change.Unlock()
	if cur != gen {
		return cur
	}
	t := time.NewTimer(timeout)
	defer t.Stop()
	select {
	case <-ch:
	case <-t.C:
	}
	change.Lock()
	defer change.Unlock()
	return change.gen
}

// WakeChange releases every WaitChange at once.
func WakeChange() { signalChange() }

// pollVersion is a counter a host's poll reads (offline music, downloads, another player); a move
// wakes WaitChange, so a host can wait for it instead of reading it on a timer.
type pollVersion struct{ atomic.Int64 }

func (v *pollVersion) bump() {
	v.Add(1)
	signalChange()
}

// PollSnapshot's fields, in order.
const (
	PollFinished = iota // tracks finished so far (read first: a finish is not taken for a gapless swap)
	PollState           // 0 stopped, 1 loading, 2 playing, 3 paused, 4 error
	PollPositionMS
	PollDurationMS
	PollQueueIndex
	PollQueueVersion
	PollNowPlayingVersion
	PollSettingsVersion
	PollFavoritesVersion
	PollElsewhereVersion
	PollOfflineVersion   // offline music's progress and pins (OfflineVersion)
	PollDownloadsVersion // the download jobs (DownloadJobsVersion)
	PollFields
)

// PollSnapshot is the poll's fast fields in one read, indexed by the Poll constants.
func PollSnapshot() [PollFields]int64 {
	var p [PollFields]int64
	f, s := FinishedState()
	p[PollFinished], p[PollState] = int64(f), int64(s)
	p[PollPositionMS], p[PollDurationMS] = PositionMS(), DurationMS()
	p[PollQueueIndex], p[PollQueueVersion] = int64(QueueIndex()), int64(QueueVersion())
	p[PollNowPlayingVersion] = NowPlayingVersion()
	p[PollSettingsVersion] = SettingsVersion()
	p[PollFavoritesVersion] = int64(FavoritesVersion())
	p[PollElsewhereVersion] = ElsewhereVersion()
	p[PollOfflineVersion], p[PollDownloadsVersion] = OfflineVersion(), DownloadJobsVersion()
	return p
}

// settingsSnap is what SettingsVersion follows: the fields a host shows beside the player.
type settingsSnap struct {
	format, repeat, device string
	shuffle, preview       bool
	expired, private       bool
	volume, speed          float64
}

var settings struct {
	sync.Mutex
	last    settingsSnap
	seen    bool
	version int64
}

// SettingsVersion moves when the format, repeat, shuffle, preview, volume, episode speed, the
// Connect device, the private session or the session's end changes; a host reads those only then.
func SettingsVersion() int64 {
	s := settingsSnap{
		format: Format(), repeat: Repeat(), device: ConnectedDevice(),
		shuffle: Shuffle(), preview: IsPreview(), expired: SessionExpired(), private: Private(),
		volume: Volume(), speed: PlaybackSpeed(),
	}
	settings.Lock()
	defer settings.Unlock()
	if !settings.seen || s != settings.last {
		settings.last, settings.seen = s, true
		settings.version++
	}
	return settings.version
}

// A queue row's mark for QueueNext, one byte per row.
const (
	RowPlayable    = '.'
	RowUnavailable = 'u' // Deezer streams it nowhere: stepped over
	RowEpisode     = 'e' // a podcast episode: never preloaded
	RowLive        = 'l' // a station: nothing follows it gaplessly, it follows nothing
)

// Repeat modes as QueueNext takes them.
const (
	RepeatOff = iota
	RepeatAll
	RepeatOne
)

// QueuePrev is the row Previous goes to from index (rows as QueueNext takes them): the nearest
// row before it Deezer streams, wrapping to the end only with repeat all, as Deezer's app does;
// -1 when there is none (the caller restarts the row itself). Whether Previous restarts the
// playing row instead is PreviousRestarts.
func QueuePrev(rows string, index, repeat int) int {
	n := len(rows)
	if n == 0 || index < 0 || index >= n {
		return -1
	}
	for k := 1; k < n; k++ {
		i := (index - k + n) % n
		if i > index && repeat != RepeatAll {
			break
		}
		if rows[i] != RowUnavailable {
			return i
		}
	}
	return -1
}

// QueueNext is the row that follows index in a queue whose rows are marked as rows (RowPlayable,
// ...), or -1. To advance (preload false): the next row Deezer streams, wrapping only with
// repeat all; the caller replays the row itself with repeat one. To preload (true): the row that
// plays next for certain, not with repeat one, and neither an episode, a station, a row Deezer
// streams nowhere, nor after a station.
func QueueNext(rows string, index, repeat int, preload bool) int {
	n := len(rows)
	if n == 0 || index < 0 || index >= n {
		return -1
	}
	if preload {
		if repeat == RepeatOne || rows[index] == RowLive {
			return -1
		}
		next := index + 1
		if next == n {
			if repeat != RepeatAll {
				return -1
			}
			next = 0
		}
		if rows[next] != RowPlayable {
			return -1
		}
		return next
	}
	for k := 1; k < n; k++ {
		i := (index + k) % n
		if i < index && repeat != RepeatAll {
			break
		}
		if rows[i] != RowUnavailable {
			return i
		}
	}
	return -1
}

// RestartAfterMS is how far into a track Previous restarts it instead of going back.
const RestartAfterMS = 3000

// PreviousRestarts reports whether Previous at positionMS restarts the track.
func PreviousRestarts(positionMS int64) bool { return positionMS >= RestartAfterMS }

// FailuresBeforeStop is how many tracks in a row may fail before playback stops.
const FailuresBeforeStop = 3

// GiveUp reports whether failures in a row stop playback.
func GiveUp(failures int) bool { return failures >= FailuresBeforeStop }
