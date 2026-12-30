// Package history keeps each listener's local listening history in
// <config-dir>/history/<user id>.jsonl (one JSON object per line), never sent anywhere. The app and the TUI both write to it;
// Record only appends, and a store reads the file again when the other wrote.
package history

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/Scharkenberg/PurpleDisc/v4/internal/config"
)

// Kind values for Entry.Kind. A song carries "" (also what lines without a kind decode
// to) or KindTrack; KindEpisode marks a podcast episode, replayed by the episode
// player.
const (
	KindTrack   = "track"
	KindEpisode = "episode"
	// KindLive marks a radio station (TrackID is the station's id), replayed by the station player.
	KindLive = "live"
)

// Entry is one played song or podcast episode from the local history. Kind "" or
// KindTrack is a song, KindEpisode an episode.
type Entry struct {
	TrackID           string `json:"trackId"`
	Title             string `json:"title"`
	Artist            string `json:"artist"`
	Album             string `json:"album,omitempty"`
	AlbumID           string `json:"albumId,omitempty"` // "" in entries recorded before it was kept
	Kind              string `json:"kind,omitempty"`    // "" / "track" = song, "episode" = podcast
	StartedAt         int64  `json:"startedAt"`         // unix seconds
	DurationPlayedSec int64  `json:"durationPlayedSec"` // seconds actually listened
	ArtworkURL        string `json:"artworkUrl,omitempty"`
	DurationMS        int64  `json:"durationMs,omitempty"` // the track's length
}

// Deezer's CDN serves artwork at
// https://<host>.dzcdn.net/images/<kind>/<hash>/250x250-000000-80-0-0.jpg, kind
// being "cover" for albums, "talk" for podcasts and so on.
const (
	cdnHost  = "e-cdns-images"
	cdnPath  = ".dzcdn.net/images/"
	cdnImage = "/250x250-000000-80-0-0.jpg"
)

// line is an Entry as stored: a CDN artwork URL is stored as Cover ("<kind>/<hash>")
// and CDN (the host, omitted for cdnHost) with ArtworkURL empty; other URLs stay in
// ArtworkURL.
type line struct {
	Entry
	Cover string `json:"cover,omitempty"`
	CDN   string `json:"cdn,omitempty"`
}

// toLine moves a CDN artwork URL into Cover and CDN, copied so the URL itself
// is not kept alive.
func toLine(e Entry) line {
	rest, ok := strings.CutPrefix(e.ArtworkURL, "https://")
	host, rest, ok2 := strings.Cut(rest, cdnPath)
	cover, ok3 := strings.CutSuffix(rest, cdnImage)
	if !ok || !ok2 || !ok3 {
		return line{Entry: e}
	}
	if host == cdnHost {
		host = ""
	}
	e.ArtworkURL = ""
	return line{Entry: e, Cover: strings.Clone(cover), CDN: strings.Clone(host)}
}

// entry returns the Entry with its artwork URL built again.
func (l line) entry() Entry {
	if l.Cover != "" {
		host := l.CDN
		if host == "" {
			host = cdnHost
		}
		l.ArtworkURL = "https://" + host + cdnPath + l.Cover + cdnImage
	}
	return l.Entry
}

// isEpisode reports whether this entry is a podcast episode or a radio station rather than
// a song.
// Music aggregates (TopTracks/TopArtists) exclude episodes so a binge-listened
// podcast can't masquerade as a top "track" or "artist".
func (e Entry) isEpisode() bool { return e.Kind == KindEpisode || e.Kind == KindLive }

// TrackStat aggregates plays of one track; its artwork, album and length are its latest play's.
type TrackStat struct {
	TrackID    string `json:"trackId"`
	Title      string `json:"title"`
	Artist     string `json:"artist"`
	Album      string `json:"album,omitempty"`
	AlbumID    string `json:"albumId,omitempty"`
	ArtworkURL string `json:"artworkUrl,omitempty"`
	DurationMS int64  `json:"durationMs,omitempty"`
	Plays      int    `json:"plays"`
	TotalSec   int64  `json:"totalSec"`
}

// ArtistStat aggregates plays of one artist.
type ArtistStat struct {
	Artist     string `json:"artist"`
	Plays      int    `json:"plays"`
	TotalSec   int64  `json:"totalSec"`
	TrackID    string `json:"trackId"` // the artist's latest played track: the way to their id and picture
	PictureURL string `json:"pictureUrl,omitempty"`
}

// AlbumStat aggregates plays of one album (by its name and artist).
type AlbumStat struct {
	Album      string `json:"album"`
	AlbumID    string `json:"albumId,omitempty"`
	Artist     string `json:"artist"`
	ArtworkURL string `json:"artworkUrl,omitempty"`
	Plays      int    `json:"plays"`
	TotalSec   int64  `json:"totalSec"`
}

// Stats is what Store.Stats counts. Weekdays (Monday first) and Hours count song plays by
// the local time they started.
type Stats struct {
	Seconds  int64        `json:"seconds"`
	Tracks   []TrackStat  `json:"tracks"`
	Artists  []ArtistStat `json:"artists"`
	Albums   []AlbumStat  `json:"albums"`
	Weekdays [7]int       `json:"weekdays"`
	Hours    [24]int      `json:"hours"`
}

// DefaultCap is how many entries the file keeps: past DefaultCap plus 10 % it is
// rotated back to the newest DefaultCap.
const DefaultCap = 50000

// recentMax is how many of the newest entries a store keeps in memory for
// Recent; longer queries and the stats read the file.
const recentMax = 500

// Store is a JSONL-backed listening history.
type Store struct {
	path string
	cap  int

	mu     sync.RWMutex
	lines  int    // entries in the file; -1 until the first Record counts them
	loaded bool   // recent holds the newest entries
	recent []line // the newest recentMax entries, oldest -> newest
	// seen is the file's size as recent knows it: another program's append makes the
	// file larger, and the next Recent reads it again.
	seen int64
}

// New returns a store backed by the given JSONL file. The file (and its
// directory) is created on the first Record.
func New(path string) *Store {
	return &Store{path: path, cap: DefaultCap, lines: -1}
}

// For returns the store of one listener: an account, or a Family profile of it. The one file
// all listeners shared before goes to the first to ask since.
func For(uid string) (*Store, error) {
	if uid == "" || strings.ContainsFunc(uid, func(r rune) bool { return r < '0' || r > '9' }) {
		return nil, errors.New("history: no listener")
	}
	base, err := config.Dir()
	if err != nil {
		return nil, err
	}
	dir := filepath.Join(base, "history")
	path := filepath.Join(dir, uid+".jsonl")
	if old := filepath.Join(base, "history.jsonl"); fileExists(old) && os.Mkdir(dir, 0o700) == nil {
		if err := os.Rename(old, path); err != nil {
			_ = os.Remove(dir) // another program has it open: the next start tries again
			return nil, err
		}
	}
	return New(path), nil
}

func fileExists(path string) bool {
	fi, err := os.Lstat(path)
	return err == nil && fi.Mode().IsRegular()
}

// Path returns the backing file path.
func (s *Store) Path() string { return s.path }

// Record appends one entry (single write and fsync) without reading the history. Past
// the size cap the file is rewritten atomically with the newest cap entries.
func (s *Store) Record(e Entry) error {
	if e.StartedAt == 0 {
		e.StartedAt = time.Now().Unix()
	}
	l := toLine(e)
	s.mu.Lock()
	defer s.mu.Unlock()
	b, err := json.Marshal(l)
	if err != nil {
		return err
	}
	if s.lines < 0 {
		n, err := s.countLinesLocked()
		if err != nil {
			return err
		}
		s.lines = n
	}
	if err := os.MkdirAll(filepath.Dir(s.path), 0700); err != nil {
		return err
	}
	// The apps share the file: an append and another app's rotation never interleave, so
	// a line appended while the other rewrites the file is not lost.
	unlock, err := config.LockFile(s.path + ".lock")
	if err != nil {
		return err
	}
	defer unlock()
	f, err := os.OpenFile(s.path, os.O_CREATE|os.O_RDWR|os.O_APPEND, 0600)
	if err != nil {
		return err
	}
	// A line torn by a crash gets its newline first, so this entry is not lost with it.
	b = append(b, '\n')
	if fi, err := f.Stat(); err == nil && fi.Size() > 0 {
		last := make([]byte, 1)
		if _, err := f.ReadAt(last, fi.Size()-1); err == nil && last[0] != '\n' {
			b = append([]byte{'\n'}, b...)
		}
	}
	// One Write call for the whole line so concurrent external readers never
	// see a torn record; Sync so a crash right after Record can't lose it.
	if _, err := f.Write(b); err != nil {
		_ = f.Close()
		return err
	}
	if err := f.Sync(); err != nil {
		_ = f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	s.lines++
	if s.loaded {
		s.seen += int64(len(b))
		if len(s.recent) == recentMax {
			s.recent = append(s.recent[:0], s.recent[1:]...)
		}
		s.recent = append(s.recent, l)
	}
	// Rotate with slack, so a full history is not rewritten on every play. The
	// apps share the file: rotation reads it again under the lock file every
	// append takes, so what another app appended survives.
	if s.lines > s.cap+s.cap/10 {
		s.loaded = false // the file is rewritten: the next Recent reads it again
		return s.rotateLocked()
	}
	return nil
}

// countLinesLocked counts the entries in the file (0 when it does not exist).
func (s *Store) countLinesLocked() (int, error) {
	f, err := os.Open(s.path)
	if os.IsNotExist(err) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	defer func() { _ = f.Close() }()
	n := 0
	buf := make([]byte, 64*1024)
	for {
		k, err := f.Read(buf)
		n += bytes.Count(buf[:k], []byte{'\n'})
		if err == io.EOF {
			return n, nil
		}
		if err != nil {
			return 0, err
		}
	}
}

// rotateLocked atomically rewrites the file with its newest cap entries.
// Caller holds the write lock.
func (s *Store) rotateLocked() error {
	var keep []line
	if err := s.eachLocked(func(l line) { keep = append(keep, l) }); err != nil {
		return err
	}
	if len(keep) > s.cap {
		keep = keep[len(keep)-s.cap:]
	}
	s.loaded = false
	s.recent = nil
	dir := filepath.Dir(s.path)
	tmp, err := os.CreateTemp(dir, filepath.Base(s.path)+".tmp*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer func() { _ = os.Remove(tmpName) }() // no-op after a successful rename
	if err := tmp.Chmod(0600); err != nil {
		_ = tmp.Close()
		return err
	}
	w := bufio.NewWriter(tmp)
	for _, l := range keep {
		b, err := json.Marshal(l)
		if err != nil {
			_ = tmp.Close()
			return err
		}
		if _, err := w.Write(append(b, '\n')); err != nil {
			_ = tmp.Close()
			return err
		}
	}
	if err := w.Flush(); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpName, s.path); err != nil {
		return err
	}
	s.lines = len(keep)
	return nil
}

// eachLocked calls fn for every entry, oldest first, with a full artwork URL split into
// Cover and CDN. Unparseable lines are skipped; a missing file has no entries. Caller
// holds the lock.
func (s *Store) eachLocked(fn func(line)) error {
	f, err := os.Open(s.path)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for sc.Scan() {
		if l, ok := parseLine(sc.Bytes()); ok {
			fn(l)
		}
	}
	if err := sc.Err(); err != nil {
		return fmt.Errorf("read %s: %w", s.path, err)
	}
	return nil
}

// parseLine reads one line of the file; false for an empty or corrupt one (skipped).
func parseLine(b []byte) (line, bool) {
	var l line
	if len(b) == 0 || json.Unmarshal(b, &l) != nil {
		return l, false
	}
	if l.Cover == "" {
		l = toLine(l.Entry)
	}
	return l, true
}

// tailLocked returns the last n entries, oldest first, reading the file
// backwards in 64 KB blocks until it has them.
func (s *Store) tailLocked(n int) ([]line, error) {
	f, err := os.Open(s.path)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	fi, err := f.Stat()
	if err != nil {
		return nil, err
	}
	const block = 64 << 10
	var out []line // newest first
	var cut []byte // the end of the line that the block read next begins
	for off := fi.Size(); off > 0 && len(out) < n; {
		m := min(block, off)
		off -= m
		buf := make([]byte, m, int(m)+len(cut))
		if _, err := f.ReadAt(buf, off); err != nil {
			return nil, fmt.Errorf("read %s: %w", s.path, err)
		}
		buf = append(buf, cut...)
		cut = nil
		if off > 0 {
			i := bytes.IndexByte(buf, '\n')
			if i < 0 {
				cut = buf
				continue
			}
			cut, buf = buf[:i], buf[i+1:]
		}
		for len(buf) > 0 && len(out) < n {
			i := bytes.LastIndexByte(buf, '\n')
			if l, ok := parseLine(bytes.TrimSuffix(buf[i+1:], []byte{'\r'})); ok {
				out = append(out, l)
			}
			buf = buf[:max(i, 0)]
		}
	}
	slices.Reverse(out)
	return out, nil
}

// Recent returns the newest n entries, newest first. n <= 0 returns all.
// Up to recentMax entries come from memory, read from the file again when its size
// differs from what this store wrote or read (the other program appended).
func (s *Store) Recent(n int) ([]Entry, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var from []line
	if n > 0 && n <= recentMax {
		fi, statErr := os.Stat(s.path)
		if s.loaded && (statErr != nil || fi.Size() != s.seen) {
			s.loaded = false // another program wrote to the file
		}
		if !s.loaded {
			if statErr == nil {
				s.seen = fi.Size()
			}
			win, err := s.tailLocked(recentMax)
			if err != nil {
				return nil, err
			}
			s.recent = win
			s.loaded = true
		}
		from = s.recent
	}
	if from == nil {
		if err := s.eachLocked(func(l line) { from = append(from, l) }); err != nil {
			return nil, err
		}
	}
	total := len(from)
	if n <= 0 || n > total {
		n = total
	}
	out := make([]Entry, 0, n)
	for i := total - 1; i >= total-n; i-- {
		out = append(out, from[i].entry())
	}
	return out, nil
}

// Stats counts the history since the given time (zero = all) in one pass: the seconds
// listened (songs, episodes and stations), and over songs only the top 20 tracks and
// artists and the top 10 albums (by plays, then time listened, then name) and the plays
// by weekday and hour.
func (s *Store) Stats(since time.Time) (Stats, error) {
	var cut int64
	if !since.IsZero() {
		cut = since.Unix()
	}
	var st Stats
	tracks, artists, albums := map[string]*TrackStat{}, map[string]*ArtistStat{}, map[string]*AlbumStat{}
	s.mu.RLock()
	err := s.eachLocked(func(l line) {
		e := l.entry()
		if e.StartedAt < cut {
			return
		}
		st.Seconds += e.DurationPlayedSec
		if e.isEpisode() {
			return
		}
		at := time.Unix(e.StartedAt, 0)
		st.Weekdays[(int(at.Weekday())+6)%7]++
		st.Hours[at.Hour()]++
		key := e.TrackID
		if key == "" {
			key = e.Artist + "\x00" + e.Title
		}
		t := tracks[key]
		if t == nil {
			t = &TrackStat{TrackID: e.TrackID}
			tracks[key] = t
		}
		t.Title, t.Artist, t.Album, t.AlbumID, t.ArtworkURL, t.DurationMS = e.Title, e.Artist, e.Album, e.AlbumID, e.ArtworkURL, e.DurationMS
		t.Plays++
		t.TotalSec += e.DurationPlayedSec
		if e.Artist != "" {
			a := artists[e.Artist]
			if a == nil {
				a = &ArtistStat{Artist: e.Artist}
				artists[e.Artist] = a
			}
			a.Plays++
			a.TotalSec += e.DurationPlayedSec
			if e.TrackID != "" {
				a.TrackID = e.TrackID
			}
		}
		if e.Album != "" {
			k := e.Album + "\x00" + e.Artist
			b := albums[k]
			if b == nil {
				b = &AlbumStat{Album: e.Album, Artist: e.Artist}
				albums[k] = b
			}
			b.ArtworkURL = e.ArtworkURL
			if e.AlbumID != "" {
				b.AlbumID = e.AlbumID
			}
			b.Plays++
			b.TotalSec += e.DurationPlayedSec
		}
	})
	s.mu.RUnlock()
	if err != nil {
		return Stats{}, err
	}
	st.Tracks = top(tracks, 20, func(t *TrackStat) (int, int64, string) { return t.Plays, t.TotalSec, t.Title })
	st.Artists = top(artists, 20, func(a *ArtistStat) (int, int64, string) { return a.Plays, a.TotalSec, a.Artist })
	st.Albums = top(albums, 10, func(b *AlbumStat) (int, int64, string) { return b.Plays, b.TotalSec, b.Album })
	return st, nil
}

// top returns the n first of m's values by plays, then seconds, then name.
func top[T any](m map[string]*T, n int, key func(*T) (int, int64, string)) []T {
	out := make([]*T, 0, len(m))
	for _, v := range m {
		out = append(out, v)
	}
	sort.Slice(out, func(i, j int) bool {
		pi, si, ni := key(out[i])
		pj, sj, nj := key(out[j])
		if pi != pj {
			return pi > pj
		}
		if si != sj {
			return si > sj
		}
		return ni < nj
	})
	res := make([]T, 0, min(n, len(out)))
	for _, v := range out[:min(n, len(out))] {
		res = append(res, *v)
	}
	return res
}
