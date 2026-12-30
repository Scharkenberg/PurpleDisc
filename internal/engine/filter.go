package engine

// Filter and sort in a track list: the engine keeps the last fetch of each list a host shows
// (liked tracks, a playlist, an album, an offline pin, the history), as the fetch returned it,
// and answers with the ids of the rows to show, in order (FilterIDs): the host holds the rows and
// shows its own in that order. An id, not a place: a host edits its rows at once (a like adds a
// liked row, a removal drops one) while the engine's copy waits for the next fetch, so a place in
// one is not a place in the other; an id the host no longer holds is skipped, and a row the
// engine has not fetched yet is not shown filtered until it has. Go hosts take the rows
// themselves (FilterRows).

import (
	"cmp"
	"slices"
	"strings"
	"sync"

	"github.com/Scharkenberg/PurpleDisc/v4/internal/bridge"
	"github.com/Scharkenberg/PurpleDisc/v4/internal/config"
	"github.com/Scharkenberg/PurpleDisc/v4/internal/deezer"
	"github.com/Scharkenberg/PurpleDisc/v4/internal/history"
	"github.com/Scharkenberg/PurpleDisc/v4/internal/xscript"
)

// ListLiked is a list key, as are "playlist:<id>", "album:<id>" (online or pinned), "offline:track:" (the
// single-track pins), "offline:liked:smart" (Smart downloads), ListHistory.
const ListLiked = "liked"

// ListSorts are the sort keys, in the order hosts offer them; "" is the list's own order.
var ListSorts = []string{"", "title", "artist", "album", "added", "length"}

var lists sync.Map // list key -> *keptList

// The sorts kept per list, read from playback.json once.
var (
	sortsMu   sync.Mutex
	sorts     map[string]string
	sortsRead bool
)

// maxKeptSorts bounds the lists whose sort is kept; past it the map starts again from the
// sort just set (lists are few: liked, history, the playlists and albums one sorts).
const maxKeptSorts = 500

// ListSort is the sort last chosen for list (a key of ListSorts), "" its own order. It is kept
// across runs, so every host opens a list sorted as it was left.
func ListSort(list string) string {
	sortsMu.Lock()
	defer sortsMu.Unlock()
	readSorts()
	return sorts[list]
}

// SetListSort keeps sort for list and saves it; an unknown sort is the list's own order.
func SetListSort(list, sort string) {
	if list == "" {
		return
	}
	if !slices.Contains(ListSorts, sort) {
		sort = ""
	}
	sortsMu.Lock()
	readSorts()
	if sorts[list] == sort {
		sortsMu.Unlock()
		return
	}
	if sort == "" {
		delete(sorts, list)
	} else {
		if len(sorts) >= maxKeptSorts {
			sorts = map[string]string{}
		}
		sorts[list] = sort
	}
	kept := make([]string, 0, len(sorts))
	for k, v := range sorts {
		kept = append(kept, k+"="+v)
	}
	slices.Sort(kept)
	// Saved under sortsMu: two quick changes reach playback.json in the order they were made.
	savePlayback(func(pb *config.Playback) { pb.ListSorts = strings.Join(kept, " ") })
	sortsMu.Unlock()
}

// readSorts loads the kept sorts once; sortsMu is held.
func readSorts() {
	if sortsRead {
		return
	}
	sortsRead = true
	pb, _ := config.LoadPlayback()
	sorts = map[string]string{}
	for _, f := range strings.Fields(pb.ListSorts) {
		if k, v, ok := strings.Cut(f, "="); ok && k != "" && slices.Contains(ListSorts, v) {
			sorts[k] = v
		}
	}
}

// keptList is a list's rows as last fetched ([]deezer.Track, []bridge.Track or
// []history.Entry) and, from its first filter on, each row's folded keys; a row's sound key
// (xscript.Key) is made the first time a query in another script needs it.
type keptList struct {
	rows any
	once sync.Once
	keys []rowKey
	mu   sync.Mutex // the sound keys
}

type rowKey struct {
	title, artist, album string
	added, length        int64
	scripts              uint8  // xscript.Mask of title, artist and album
	sounds               string // xscript.Key of title, artist and album; made when first needed
	made                 bool
}

// matcher is a query's parts, made once for all the texts it is matched against.
type matcher struct {
	q   string         // folded and trimmed
	sc  xscript.Script // its script
	key string         // its xscript.Key when it has letters of a script, else ""
}

func newMatcher(query string) matcher {
	m := matcher{q: fold(strings.TrimSpace(query))}
	if m.sc = xscript.Of(m.q); m.sc != xscript.None {
		m.key = xscript.Key(m.q)
	}
	return m
}

// sounds reports whether text, in another script than the query's, matches it by sound.
func (m *matcher) sounds(text string) bool { return m.soundsFolded(fold(text)) }

func (m *matcher) soundsFolded(folded string) bool {
	return m.key != "" && xscript.Has(folded, m.sc) && xscript.MatchKeys(m.key, xscript.KeyFolded(folded))
}

// match is MatchText's answer for text: 1 a plain match, 2 one across scripts, 0 none.
func (m *matcher) match(text string) int {
	if m.q == "" {
		return 1
	}
	f := fold(text)
	if strings.Contains(f, m.q) {
		return 1
	}
	if m.soundsFolded(f) {
		return 2
	}
	return 0
}

func rememberList(key string, rows any) {
	lists.Store(key, &keptList{rows: rows})
	if key == ListLiked || key == ListHistory {
		countScripts(key, rows)
	}
}

// keptLiked is the liked tracks as last fetched, nil before.
func keptLiked() []deezer.Track {
	if v, ok := lists.Load(ListLiked); ok {
		ts, _ := v.(*keptList).rows.([]deezer.Track)
		return ts
	}
	return nil
}

// forgetLists drops every kept list and the scripts counted in them (sign-out).
func forgetLists() {
	lists.Clear()
	listenScripts.Lock()
	listenScripts.liked, listenScripts.history, listenScripts.historyRead = [xscript.Greek + 1]int{}, [xscript.Greek + 1]int{}, false
	listenScripts.Unlock()
}

// fold is s without case and accents, for matching.
func fold(s string) string { return xscript.Fold(s) }

// FilterRows returns, for a host in this process (the terminal app, Win32), the rows of list as
// last fetched whose title, artist or album contains text (ignoring case and accents), then
// those that match it in another script (MatchText), each part sorted by sort (ListSorts;
// title, artist and album A to Z, added newest first, length shortest first, a stable sort).
// The rows are []deezer.Track for a track list, []history.Entry for ListHistory; nil when the
// list was not fetched.
func FilterRows(list, text, sort string) any {
	v, ok := lists.Load(list)
	if !ok {
		return nil
	}
	l := v.(*keptList)
	switch rows := l.rows.(type) {
	case []deezer.Track:
		return pick(rows, arrange(l, rows, text, sort, deezerKey))
	case []bridge.Track:
		return pick(rows, arrange(l, rows, text, sort, bridgeKey))
	case []history.Entry:
		return pick(rows, arrange(l, rows, text, sort, historyKey))
	}
	return nil
}

// FilterIDs is FilterList's answer as the rows' ids (a history row's track id), in the order to
// show; nil when the list was not fetched.
func FilterIDs(list, text, sort string) []string {
	v, ok := lists.Load(list)
	if !ok {
		return nil
	}
	l := v.(*keptList)
	switch rows := l.rows.(type) {
	case []deezer.Track:
		return rowIDs(rows, arrange(l, rows, text, sort, deezerKey), func(t deezer.Track) string { return t.ID })
	case []bridge.Track:
		return rowIDs(rows, arrange(l, rows, text, sort, bridgeKey), func(t bridge.Track) string { return t.ID })
	case []history.Entry:
		return rowIDs(rows, arrange(l, rows, text, sort, historyKey), func(e history.Entry) string { return e.TrackID })
	}
	return nil
}

func deezerKey(t deezer.Track) rowKey {
	return rowKey{title: t.Name, artist: t.ArtistLine(), album: t.AlbumName, added: t.AddedAt, length: t.DurationMS}
}

func bridgeKey(t bridge.Track) rowKey {
	return rowKey{title: t.Name, artist: t.ArtistLine, album: t.AlbumName, added: t.AddedAt, length: t.DurationMS}
}

func historyKey(e history.Entry) rowKey {
	return rowKey{title: e.Title, artist: e.Artist, album: e.Album, added: e.StartedAt, length: e.DurationMS}
}

// pick is rows at idx (nil idx: all of them, as they are).
func pick[T any](rows []T, idx []int32) []T {
	if idx == nil {
		return rows
	}
	out := make([]T, len(idx))
	for n, i := range idx {
		out[n] = rows[i]
	}
	return out
}

// rowIDs is the ids of rows at idx (nil idx: every row's).
func rowIDs[T any](rows []T, idx []int32, id func(T) string) []string {
	if idx == nil {
		out := make([]string, len(rows))
		for i, v := range rows {
			out[i] = id(v)
		}
		return out
	}
	out := make([]string, len(idx))
	for n, i := range idx {
		out[n] = id(rows[i])
	}
	return out
}

// arrange is the places of the rows whose folded title, artist or album contains text, sorted
// stably by sort (nil: all of them as they are); the rows are folded once, on the list's first
// filter.
func arrange[T any](l *keptList, rows []T, text, sort string, key func(T) rowKey) []int32 {
	m := newMatcher(text)
	want := m.q
	if want == "" && sort == "" {
		return nil
	}
	l.once.Do(func() {
		l.keys = make([]rowKey, len(rows))
		for i, v := range rows {
			k := key(v)
			k.title, k.artist, k.album = fold(k.title), fold(k.artist), fold(k.album)
			k.scripts = xscript.Mask(k.title) | xscript.Mask(k.artist) | xscript.Mask(k.album)
			l.keys[i] = k
		}
	})
	keys := l.keys
	idx := make([]int32, 0, len(rows))
	var other []int32
	sounds, others := m.key, ^(uint8(1) << m.sc) // a row with a script other than the query's
	for i := range keys {
		k := &keys[i]
		if strings.Contains(k.title, want) || strings.Contains(k.artist, want) || strings.Contains(k.album, want) {
			idx = append(idx, int32(i))
		} else if sounds != "" && k.scripts&others != 0 {
			other = append(other, int32(i))
		}
	}
	if len(other) > 0 {
		l.mu.Lock()
		n := 0
		for _, i := range other {
			k := &keys[i]
			if !k.made {
				k.sounds, k.made = xscript.KeyFolded(k.title+" "+k.artist+" "+k.album), true
			}
			if xscript.MatchKeys(sounds, k.sounds) {
				other[n] = i
				n++
			}
		}
		l.mu.Unlock()
		other = other[:n]
	}
	if sort != "" {
		sortRows(idx, keys, sort)
		sortRows(other, keys, sort)
	}
	return append(idx, other...)
}

// sortRows sorts row indexes stably by sort over their keys.
func sortRows(idx []int32, keys []rowKey, sort string) {
	slices.SortStableFunc(idx, func(a, b int32) int {
		x, y := &keys[a], &keys[b]
		switch sort {
		case "title":
			return cmp.Compare(x.title, y.title)
		case "artist":
			return cmp.Compare(x.artist, y.artist)
		case "album":
			return cmp.Compare(x.album, y.album)
		case "added":
			return cmp.Compare(y.added, x.added)
		case "length":
			return cmp.Compare(x.length, y.length)
		}
		return 0
	})
}

// MatchText reports whether text holds query (ignoring case and accents) or, in another script,
// matches it by sound (each word of the query's xscript.Key begins a word of the text's): 1 a
// plain match, 2 one across scripts, 0 none. Hosts filter their own library rows with it (through
// FilterTexts) so every filter matches alike.
func MatchText(query, text string) int {
	m := newMatcher(query)
	return m.match(text)
}

// FilterTexts is the indexes of texts that match query (MatchText): plain matches first, then
// those across scripts, each in the list's order.
func FilterTexts(query string, texts []string) []int {
	m := newMatcher(query)
	out := make([]int, 0, len(texts))
	var other []int
	for i, t := range texts {
		switch m.match(t) {
		case 1:
			out = append(out, i)
		case 2:
			other = append(other, i)
		}
	}
	return append(out, other...)
}
