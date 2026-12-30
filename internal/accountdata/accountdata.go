// Package accountdata keeps what an account has on this device only, in one file per
// account: its favorite radio stations (Deezer keeps none: measured 2026-11-30, no gateway
// or Pipe call takes them) and the queries it searched for (Deezer's search history keeps the
// results picked, not what was typed). Every app of the device shares the file; nothing here
// goes to the network.
//
// Each process holds one copy of an account's data in memory and reads the file again only
// when its time or size changed, so a change another app made shows. A change is made under a
// lock file, on what the file holds at that moment, and written whole through a temporary file
// and a rename, so two apps keep each other's changes and a crash keeps the last file. A file
// that cannot be read is set aside, never overwritten.
package accountdata

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/Scharkenberg/PurpleDisc/v4/internal/config"
	"github.com/Scharkenberg/PurpleDisc/v4/internal/deezer"
	pdlog "github.com/Scharkenberg/PurpleDisc/v4/internal/log"
	"github.com/Scharkenberg/PurpleDisc/v4/internal/scrobble"
)

// MaxQueries is how many queries an account keeps; MaxQueryLen is the longest kept, in runes.
const (
	MaxQueries  = 20
	MaxQueryLen = 200
	// MaxScrobbles is how many plays wait for ListenBrainz.
	MaxScrobbles = 500
)

// Query is one search query.
type Query struct {
	Q string `json:"q"`
}

type data struct {
	Stations []deezer.Station `json:"stations"`
	Queries  []Query          `json:"queries"`
	// Scrobbles are the plays ListenBrainz has not taken yet, oldest first.
	Scrobbles []scrobble.Track `json:"listens,omitempty"`
}

// cached is an account file's data as last read, with the file's time and size then.
type cached struct {
	d    data
	mod  time.Time
	size int64
	ok   bool // the file existed
}

var (
	mu    sync.Mutex
	cache = map[string]*cached{}
)

// baseFn is the folder the account files live under; tests point it elsewhere.
var baseFn = config.Dir

// safe keeps an account id inside its folder (it is Deezer's numeric user id).
func safe(uid string) string { return filepath.Base(filepath.Clean("/" + uid)) }

func path(uid string) (string, error) {
	d, err := baseFn()
	if err != nil {
		return "", err
	}
	return filepath.Join(d, "accounts", safe(uid)+".json"), nil
}

// current is uid's data: the cached copy while the file is unchanged, else the file read
// again. Caller holds mu.
func current(uid string) data {
	if uid == "" {
		return data{}
	}
	p, err := path(uid)
	if err != nil {
		return data{}
	}
	fi, serr := os.Stat(p)
	c := cache[p]
	if c != nil && (serr != nil) == !c.ok && (serr != nil || fi.ModTime().Equal(c.mod) && fi.Size() == c.size) {
		return c.d
	}
	d, rerr := read(uid, p)
	if rerr != nil {
		return d // a file briefly locked or unreachable: not cached, read again next time
	}
	// The stat taken before the read: a file replaced during it differs next time and is
	// read again, never cached as the old contents under the new time.
	c = &cached{d: d}
	if serr == nil {
		c.mod, c.size, c.ok = fi.ModTime(), fi.Size(), true
	}
	cache[p] = c
	return c.d
}

// read reads uid's file at p. A file that does not parse is renamed aside with the time
// (".bad-20261201T101500") and reads as none. The lists the apps kept in separate files
// before are read when the account has no file yet.
func read(uid, p string) (data, error) {
	var d data
	b, err := os.ReadFile(p)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		// Locked by a scanner, a drive gone: not "no file", which a change would write over.
		pdlog.Warn("account data: %v", err)
		return data{}, err
	}
	if err == nil {
		if jerr := json.Unmarshal(b, &d); jerr != nil {
			aside := p + ".bad-" + time.Now().Format("20060102T150405")
			if rerr := os.Rename(p, aside); rerr == nil {
				pdlog.Warn("account data: %s could not be read (%v); kept as %s", p, jerr, filepath.Base(aside))
			} else {
				pdlog.Warn("account data: %s could not be read (%v) nor set aside: %v", p, jerr, rerr)
			}
			return data{}, nil
		}
		return d, nil
	}
	if base, err := baseFn(); err == nil {
		readOld(filepath.Join(base, "stations", safe(uid)+".json"), &d.Stations)
		readOld(filepath.Join(base, "search-queries", safe(uid)+".json"), &d.Queries)
	}
	return d, nil
}

func readOld(p string, v any) {
	if b, err := os.ReadFile(p); err == nil {
		_ = json.Unmarshal(b, v)
	}
}

// change applies edit to uid's data as the file holds it now, under the lock file every app
// takes, and writes the result when edit reports a change.
func change(uid string, edit func(*data) bool) error {
	if uid == "" {
		return nil
	}
	p, err := path(uid)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		return err
	}
	mu.Lock()
	defer mu.Unlock()
	unlock, err := lockFile(p + ".lock")
	if err != nil {
		return err
	}
	defer unlock()
	delete(cache, p) // read what is on disk now, another app's change included
	d, err := read(uid, p)
	if err != nil {
		return err // never an edit of "nothing" written over a file that could not be read
	}
	if !edit(&d) {
		return nil
	}
	if err := write(p, d); err != nil {
		return err
	}
	delete(cache, p)
	if base, err := baseFn(); err == nil {
		_ = os.Remove(filepath.Join(base, "stations", safe(uid)+".json"))
		_ = os.Remove(filepath.Join(base, "search-queries", safe(uid)+".json"))
	}
	return nil
}

// lockFile is config.LockFile: one edit of a shared file at a time across the apps.
var lockFile = config.LockFile

// write writes d whole through a temporary file and a rename; the rename is tried again while
// another app has the file open for a moment (Windows refuses a rename over an open file).
func write(p string, d data) error {
	b, err := json.Marshal(d)
	if err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(p), filepath.Base(p)+".*.tmp")
	if err != nil {
		return err
	}
	tmp := f.Name()
	_, err = f.Write(b)
	if err == nil {
		err = f.Sync()
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	for try := 0; err == nil; try++ {
		if err = os.Rename(tmp, p); err == nil || try == 20 {
			break
		}
		err = nil
		time.Sleep(10 * time.Millisecond)
	}
	if err != nil {
		_ = os.Remove(tmp)
	}
	return err
}

// ---- favorite stations ----

// Stations is uid's favorite stations, newest first (never nil).
func Stations(uid string) []deezer.Station {
	mu.Lock()
	defer mu.Unlock()
	if list := current(uid).Stations; list != nil {
		return append([]deezer.Station(nil), list...)
	}
	return []deezer.Station{}
}

// HasStation reports whether station id is one of uid's favorites.
func HasStation(uid, id string) bool {
	mu.Lock()
	defer mu.Unlock()
	for _, st := range current(uid).Stations {
		if st.ID == id {
			return true
		}
	}
	return false
}

// SetStation adds st as uid's newest favorite (on) or removes the station with st's id. What
// the list shows of it is st without its streams.
func SetStation(uid string, st deezer.Station, on bool) error {
	if st.ID == "" {
		return nil
	}
	st.Streams = nil
	return change(uid, func(d *data) bool {
		out := make([]deezer.Station, 0, len(d.Stations)+1)
		if on {
			out = append(out, st)
		}
		for _, s := range d.Stations {
			if s.ID != st.ID {
				out = append(out, s)
			}
		}
		d.Stations = out
		return true
	})
}

// ---- search queries ----

// NormalQuery trims q and collapses its runs of white space to one space.
func NormalQuery(q string) string { return strings.Join(strings.Fields(q), " ") }

func queryKey(q string) string { return strings.ToLower(NormalQuery(q)) }

// Queries returns up to n of uid's queries, newest first (all for n <= 0; never nil).
func Queries(uid string, n int) []Query {
	mu.Lock()
	defer mu.Unlock()
	list := current(uid).Queries
	if n > 0 && len(list) > n {
		list = list[:n]
	}
	return append([]Query{}, list...)
}

// AddQuery records q as uid's newest query, one entry per query whatever its case and
// spacing. A blank or too long query, or no account, is ignored.
func AddQuery(uid, q string) error {
	q = NormalQuery(q)
	if q == "" || len([]rune(q)) > MaxQueryLen {
		return nil
	}
	return change(uid, func(d *data) bool {
		d.Queries = append([]Query{{Q: q}}, withoutQuery(d.Queries, queryKey(q))...)
		if len(d.Queries) > MaxQueries {
			d.Queries = d.Queries[:MaxQueries]
		}
		return true
	})
}

// RemoveQuery forgets q for uid.
func RemoveQuery(uid, q string) error {
	return change(uid, func(d *data) bool {
		list := withoutQuery(d.Queries, queryKey(q))
		if len(list) == len(d.Queries) {
			return false
		}
		d.Queries = list
		return true
	})
}

// ClearQueries forgets every query of uid.
func ClearQueries(uid string) error {
	return change(uid, func(d *data) bool {
		if len(d.Queries) == 0 {
			return false
		}
		d.Queries = nil
		return true
	})
}

func withoutQuery(list []Query, k string) []Query {
	out := list[:0:0]
	for _, e := range list {
		if queryKey(e.Q) != k {
			out = append(out, e)
		}
	}
	return out
}

// ---- scrobbles waiting ----

// Scrobbles is the plays waiting for ListenBrainz, oldest first.
func Scrobbles(uid string) []scrobble.Track {
	mu.Lock()
	defer mu.Unlock()
	return append([]scrobble.Track(nil), current(uid).Scrobbles...)
}

// SetScrobbles makes ts, at most its newest MaxScrobbles, the plays waiting for ListenBrainz.
func SetScrobbles(uid string, ts []scrobble.Track) error {
	ts = ts[max(0, len(ts)-MaxScrobbles):]
	return change(uid, func(d *data) bool {
		if len(ts) == 0 && len(d.Scrobbles) == 0 {
			return false
		}
		d.Scrobbles = ts
		return true
	})
}
