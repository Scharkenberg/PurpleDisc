package engine

// The queue kept across runs, per account: its rows (each with its kind and list), the current
// row and its position, shuffle and repeat, in <config>/queue/<user id>.json. It is written two
// seconds after a change (a play, a pause, an edit), at sign-out and at shutdown, and read after
// a sign-in while the queue is empty; the restored row then starts where it was left.

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/Scharkenberg/PurpleDisc/v4/internal/bridge"
	"github.com/Scharkenberg/PurpleDisc/v4/internal/config"
	"github.com/Scharkenberg/PurpleDisc/v4/internal/deezer"
	pdlog "github.com/Scharkenberg/PurpleDisc/v4/internal/log"
	"github.com/Scharkenberg/PurpleDisc/v4/internal/queue"
)

type savedQueue struct {
	Tracks     []bridge.Track `json:"tracks"`
	Index      int            `json:"index"`
	PositionMS int64          `json:"positionMs,omitempty"`
	Shuffle    bool           `json:"shuffle,omitempty"`
	Repeat     int            `json:"repeat,omitempty"`
}

var qsave struct {
	sync.Mutex
	timer    *time.Timer
	resumeID string // the restored row, started at resumeMS by its first play
	resumeMS int64
}

func queuePath(uid string) string {
	dir, _ := config.Dir()
	return filepath.Join(dir, "queue", uid+".json")
}

// saveQueueSoon writes the queue two seconds after the first change since the last write.
func saveQueueSoon() {
	qsave.Lock()
	defer qsave.Unlock()
	if qsave.timer == nil {
		qsave.timer = time.AfterFunc(2*time.Second, saveQueueNow)
	}
}

// saveQueueNow writes the signed-in account's queue (an empty one removes the file).
func saveQueueNow() {
	qsave.Lock()
	if qsave.timer != nil {
		qsave.timer.Stop()
		qsave.timer = nil
	}
	qsave.Unlock()
	uid := UserID()
	if uid == "" {
		return
	}
	queueMu.Lock()
	ts, index := append([]deezer.Track(nil), engineQ.Tracks()...), engineQ.Index()
	sq := savedQueue{Index: index, Shuffle: shuffleOn, Repeat: int(engineQ.Repeat())}
	queueMu.Unlock()
	path := queuePath(uid)
	if len(ts) == 0 {
		_ = os.Remove(path)
		return
	}
	sq.Tracks = bridge.FromTracks(ts)
	// A position only for a track row: an episode keeps its own bookmark, a station has none.
	if cur, _ := currentTrackSnapshot(); index >= 0 && cur.ID == ts[index].ID && !ts[index].Live && !ts[index].Episode {
		sq.PositionMS = PositionMS()
	}
	b, err := json.Marshal(sq)
	if err == nil {
		err = writeFileAtomic(path, b)
	}
	if err != nil {
		pdlog.Warn("queue: %v", err)
	}
}

// legacyQueue is the queue.json the apps kept themselves before the engine kept it (Windows in
// the config directory, Android in its files directory, SetLegacyQueueFile): each row with the
// list it was played from, in play order, and with shuffle on the rows' natural order.
type legacyQueue struct {
	UserID string `json:"userId"`
	Tracks []struct {
		Track      bridge.Track `json:"track"`
		Episode    bool         `json:"episode"`
		ListenType string       `json:"listenType"`
		ListenID   string       `json:"listenId"`
	} `json:"tracks"`
	Index      int   `json:"index"`
	PositionMS int64 `json:"positionMs"`
	Shuffle    bool  `json:"shuffle"`
	Repeat     int   `json:"repeat"`
	Natural    []int `json:"natural"`
}

var legacyQueueFile struct {
	sync.Mutex
	path string // "" for the config directory's queue.json
}

// SetLegacyQueueFile names where the app kept its queue before the engine did, when not in the
// config directory (Android: its files directory).
func SetLegacyQueueFile(path string) {
	legacyQueueFile.Lock()
	legacyQueueFile.path = path
	legacyQueueFile.Unlock()
}

func legacyQueuePath() string {
	legacyQueueFile.Lock()
	defer legacyQueueFile.Unlock()
	if legacyQueueFile.path != "" {
		return legacyQueueFile.path
	}
	dir, _ := config.Dir()
	return filepath.Join(dir, "queue.json")
}

// migrateLegacyQueue turns uid's queue.json of an app before the engine kept the queue into the
// engine's file, and removes it, so a queue emptied later does not bring it back. It reports
// whether there was one.
func migrateLegacyQueue(uid string) bool {
	path := legacyQueuePath()
	b, err := os.ReadFile(path)
	if err != nil {
		return false
	}
	var lq legacyQueue
	if json.Unmarshal(b, &lq) != nil || lq.UserID != uid || lq.Index < 0 || lq.Index >= len(lq.Tracks) {
		return false // another account's stays for it; an unreadable one is left alone
	}
	rows := make([]bridge.Track, len(lq.Tracks))
	for i, r := range lq.Tracks {
		t := r.Track
		if r.Episode && t.Kind == "" {
			t.Kind = "episode"
		}
		if t.Live && t.Kind == "" {
			t.Kind = "live"
		}
		if t.CtxType == "" {
			t.CtxType, t.CtxID = r.ListenType, r.ListenID
		}
		rows[i] = t
	}
	sq := savedQueue{Tracks: rows, Index: lq.Index, PositionMS: lq.PositionMS, Shuffle: lq.Shuffle, Repeat: min(max(lq.Repeat, 0), 2)}
	// With shuffle on the rows are in play order: the engine keeps them in their natural order.
	if lq.Shuffle && isPermutation(lq.Natural, len(rows)) {
		sq.Tracks = make([]bridge.Track, len(rows))
		for i, r := range lq.Natural {
			sq.Tracks[i] = rows[r]
			if r == lq.Index {
				sq.Index = i
			}
		}
	}
	out, err := json.Marshal(sq)
	if err == nil {
		err = writeFileAtomic(queuePath(uid), out)
	}
	if err != nil {
		pdlog.Warn("queue: %v", err)
		return false
	}
	_ = os.Remove(path)
	return true
}

func isPermutation(p []int, n int) bool {
	if len(p) != n {
		return false
	}
	seen := make([]bool, n)
	for _, i := range p {
		if i < 0 || i >= n || seen[i] {
			return false
		}
		seen[i] = true
	}
	return true
}

// restoreQueue loads uid's kept queue into an empty engine queue, playing nothing; the queue
// of an app before the engine kept it is taken over first.
func restoreQueue(uid string) {
	b, err := os.ReadFile(queuePath(uid))
	if err != nil && migrateLegacyQueue(uid) {
		b, err = os.ReadFile(queuePath(uid))
	}
	if err != nil {
		return
	}
	var sq savedQueue
	if json.Unmarshal(b, &sq) != nil || len(sq.Tracks) == 0 {
		return
	}
	ts := make([]deezer.Track, 0, len(sq.Tracks))
	for _, w := range sq.Tracks {
		if w.ID != "" {
			ts = append(ts, trackFromWire(w))
		}
	}
	queueMu.Lock()
	if engineQ.Len() > 0 {
		queueMu.Unlock()
		return
	}
	engineQ.Set(ts, sq.Index)
	// As engineSetShuffle: the flag is what every button reads; the order changes only when
	// the engine owns it.
	shuffleOn = sq.Shuffle
	if !shuffleHostOwned {
		engineQ.SetShuffle(sq.Shuffle)
	}
	engineQ.SetRepeat(queue.Repeat(sq.Repeat))
	cur, ok := engineQ.Current()
	queueMu.Unlock()
	if ok && !cur.Live && !cur.Episode {
		qsave.Lock()
		qsave.resumeID, qsave.resumeMS = cur.ID, sq.PositionMS
		qsave.Unlock()
	}
	notifyControlState()
}

// forgetQueue empties the engine queue and drops a waiting resume (sign-out, another account).
func forgetQueue() {
	qsave.Lock()
	if qsave.timer != nil { // a save still waiting is for the queue being dropped
		qsave.timer.Stop()
		qsave.timer = nil
	}
	qsave.Unlock()
	queueMu.Lock()
	engineQ.Set(nil, -1)
	queueMu.Unlock()
	qsave.Lock()
	qsave.resumeID, qsave.resumeMS = "", 0
	qsave.Unlock()
}

// takeResume is where restored row id starts (its kept position), 0 for any other row; the
// first play of the restored row takes it.
func takeResume(id string) int64 {
	qsave.Lock()
	defer qsave.Unlock()
	if id == "" || id != qsave.resumeID {
		return 0
	}
	ms := qsave.resumeMS
	qsave.resumeID, qsave.resumeMS = "", 0
	return ms
}

// QueueResumeMS is where the restored current row starts when played, 0 when none waits: what a
// host shows as its position before the first play.
func QueueResumeMS() int64 {
	queueMu.Lock()
	cur, ok := engineQ.Current()
	queueMu.Unlock()
	qsave.Lock()
	defer qsave.Unlock()
	if !ok || cur.ID != qsave.resumeID { // the restored row was removed or moved off
		return 0
	}
	return qsave.resumeMS
}

// writeFileAtomic writes b to path through a temp file renamed over it (0600 in 0700).
func writeFileAtomic(path string, b []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(path), filepath.Base(path)+"-*.tmp")
	if err != nil {
		return err
	}
	_, werr := f.Write(b)
	cerr := f.Close()
	if werr != nil || cerr != nil {
		_ = os.Remove(f.Name())
		if werr != nil {
			return werr
		}
		return cerr
	}
	if err := os.Rename(f.Name(), path); err != nil {
		_ = os.Remove(f.Name())
		return err
	}
	return nil
}
