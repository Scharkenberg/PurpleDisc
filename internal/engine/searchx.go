package engine

// Search across scripts: Deezer's search forgives spelling inside a script but does not cross
// scripts, so a search is also sent once in each script the account listens in (a Latin query
// in at most two others, a query in another script in Latin), written by xscript.Guess, at the
// same time as the search itself. From those replies only rows whose sound key matches the
// query's are kept, after the search's own rows.

import (
	"sync"
	"time"

	"github.com/Scharkenberg/PurpleDisc/v4/internal/bridge"
	"github.com/Scharkenberg/PurpleDisc/v4/internal/deezer"
	"github.com/Scharkenberg/PurpleDisc/v4/internal/history"
	"github.com/Scharkenberg/PurpleDisc/v4/internal/xscript"
)

// listenScripts counts, by script, the liked tracks and the history rows as they were last read
// (a row counts once for each script its title or artist is in).
var listenScripts struct {
	sync.Mutex
	liked, history [xscript.Greek + 1]int
	historyRead    bool // the local history was counted (on the first search, or its page)
}

// extraWait is how long a search waits for its guessed spellings after its own reply.
var extraWait = 300 * time.Millisecond

// countScripts notes the scripts of a list that was just read, for the liked tracks and history.
func countScripts(key string, rows any) {
	var n [xscript.Greek + 1]int
	add := func(texts ...string) {
		var seen [xscript.Greek + 1]bool
		for _, s := range texts {
			if sc := xscript.Of(s); sc != xscript.None && !seen[sc] {
				seen[sc] = true
				n[sc]++
			}
		}
	}
	switch rows := rows.(type) {
	case []deezer.Track:
		for _, t := range rows {
			add(t.Name, t.ArtistLine())
		}
	case []bridge.Track:
		for _, t := range rows {
			add(t.Name, t.ArtistLine)
		}
	case []history.Entry:
		for _, e := range rows {
			add(e.Title, e.Artist)
		}
	}
	listenScripts.Lock()
	defer listenScripts.Unlock()
	switch key {
	case ListLiked:
		listenScripts.liked = n
	case ListHistory:
		listenScripts.history, listenScripts.historyRead = n, true
	}
}

// searchScripts is the scripts a query is also searched in: for a Latin query the two scripts
// other than Latin most common among the liked tracks and history (none counted, none); for a
// query in another script, Latin.
func searchScripts(q string) []xscript.Script {
	switch xscript.Of(q) {
	case xscript.None:
		return nil
	case xscript.Latin:
	default:
		return []xscript.Script{xscript.Latin}
	}
	listenScripts.Lock()
	read := listenScripts.historyRead
	listenScripts.Unlock()
	if !read {
		// The local history, counted once on the first search (no request: the file on disk).
		var entries []history.Entry
		if st := historyStore(); st != nil {
			entries, _ = st.Recent(0)
		}
		countScripts(ListHistory, entries)
	}
	listenScripts.Lock()
	defer listenScripts.Unlock()
	var out []xscript.Script
	for range 2 {
		best, most := xscript.None, 0
		for _, sc := range xscript.Scripts[1:] {
			if c := listenScripts.liked[sc] + listenScripts.history[sc]; c > most && (len(out) == 0 || out[0] != sc) {
				best, most = sc, c
			}
		}
		if best == xscript.None {
			break
		}
		out = append(out, best)
	}
	return out
}

// searchAcross is c's search of q with the rows the guessed spellings found added after its own.
func searchAcross(c *deezer.Client, q string) (*deezer.SearchResults, error) {
	// The search itself goes first: the first search's count of the history's scripts (a read
	// of the whole file) runs while it is on its way.
	type reply struct {
		r   *deezer.SearchResults
		err error
	}
	own := make(chan reply, 1)
	go func() {
		r, err := c.Search(q)
		own <- reply{r, err}
	}()
	replies := make(chan *deezer.SearchResults, 2)
	sent := 0
	for _, sc := range searchScripts(q) {
		if g := xscript.Guess(q, sc); g != "" {
			sent++
			go func() {
				x, err := c.Search(g)
				if err != nil {
					x = nil
				}
				replies <- x
			}()
		}
	}
	o := <-own
	if o.err != nil {
		return nil, o.err
	}
	r := o.r
	// The guesses get extraWait after the search's own reply; a later one is dropped.
	var extra []*deezer.SearchResults
	deadline := time.After(extraWait)
wait:
	for range sent {
		select {
		case x := <-replies:
			extra = append(extra, x)
		case <-deadline:
			break wait
		}
	}
	m := newMatcher(q)
	for _, x := range extra {
		if x == nil {
			continue
		}
		r.Tracks = addNew(r.Tracks, x.Tracks, func(t deezer.Track) string { return t.ID },
			func(t deezer.Track) bool { return m.sounds(t.Name) || m.sounds(t.ArtistLine()) })
		r.Albums = addNew(r.Albums, x.Albums, func(a deezer.Album) string { return a.ID },
			func(a deezer.Album) bool { return m.sounds(a.Name) || m.sounds(deezer.ArtistNames(a.Artists)) })
		r.Artists = addNew(r.Artists, x.Artists, func(a deezer.ArtistInfo) string { return a.ID },
			func(a deezer.ArtistInfo) bool { return m.sounds(a.Name) })
		r.Playlists = addNew(r.Playlists, x.Playlists, func(p deezer.Playlist) string { return p.ID },
			func(p deezer.Playlist) bool { return m.sounds(p.Name) })
	}
	return r, nil
}

// addNew appends the rows of more that keep says to keep and rows does not hold yet.
func addNew[T any](rows, more []T, id func(T) string, keep func(T) bool) []T {
	have := make(map[string]bool, len(rows))
	for _, v := range rows {
		have[id(v)] = true
	}
	for _, v := range more {
		if k := id(v); !have[k] && keep(v) {
			have[k] = true
			rows = append(rows, v)
		}
	}
	return rows
}
