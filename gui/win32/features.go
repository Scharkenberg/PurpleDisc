//go:build windows

package main

// The private session, listening stats, filter and sort in a track list, smart downloads,
// exclusive mode, scrobbling and Clear queue: the menus and pages over the engine's calls.

import (
	"errors"
	"fmt"
	neturl "net/url"
	"slices"
	"strings"
	"syscall"
	"unsafe"

	"github.com/Scharkenberg/PurpleDisc/v4/internal/deezer"
	"github.com/Scharkenberg/PurpleDisc/v4/internal/engine"
	"github.com/Scharkenberg/PurpleDisc/v4/internal/history"
	"github.com/Scharkenberg/PurpleDisc/v4/internal/i18n"
	"github.com/Scharkenberg/PurpleDisc/v4/internal/scrobble"
)

const (
	idPrivateMark = 139 // the private session's mark beside the status line
	idPrivate     = 400
	idExclusive   = 401
	idClearQueue  = 402
	idFilterList  = 403
	idSort        = 410 // + the index in engine.ListSorts
	idStats       = 420 // + the index in statsPeriods
	idSmart       = 430 // + the index in engine.SmartDownloadCounts
	idScrobble    = 440 // ListenBrainz; + 1 the Deezer settings for Last.fm
	idLyricsOther = 450 // the second lyrics source (LRCLIB)
	idSingle      = 451 // one player at a time
	idReportOff   = 452 // don't report my plays (free plans)
	idClearSearch = 453
	idClearCache  = 454
	idExplicit    = 460 // + the index in the account's explicit levels
)

// explicitLabels name the account's explicit-content levels.
var explicitLabels = map[string]string{"explicit_display": "Show explicit content", "explicit_no_recommendation": "Don't recommend explicit content", "explicit_hide": "Hide explicit content"}

var (
	statsPeriods = []string{engine.Stats4Weeks, engine.Stats6Months, engine.StatsYear, engine.StatsAll}
	statsLabels  = []string{"Last 4 weeks", "Last 6 months", "This year", "All time"}
	sortLabels   = []string{"Default order", "Title A–Z", "Artist A–Z", "Album A–Z", "Recently added", "Length"}
)

// The private session's glyph (Segoe Fluent's eye struck through) and tooltip.
const privateGlyph = ""

// appendListening adds the listening items to the menus: in Playback the private session, exclusive
// mode and Clear queue; in Go a list's filter and sort and the stats (My Deezer Year opens from the
// recaps page); in the app menu the private session, smart downloads and scrobbling.
func (a *app) appendListening(menu uintptr, sub func(string) uintptr, needs func(bool) uintptr, signedIn bool) {
	sep := func() { procAppendMenu.Call(menu, mfSeparator, 0, 0) }
	switch menu {
	case a.menuPlayback:
		sep()
		a.appendItem(menu, check(engine.Private()), idPrivate, i18n.T("Private session")+"\tCtrl+Shift+P")
		on, _ := engine.Exclusive()
		a.appendItem(menu, check(on), idExclusive, i18n.T("Exclusive mode"))
		a.appendItem(menu, needs(signedIn), idClearQueue, i18n.T("Clear queue"))
	case a.menuGo:
		sep()
		a.appendItem(menu, needs(a.listKey != ""), idFilterList, i18n.T("Filter this list")+"\tCtrl+F")
		s := sub(i18n.T("Sort"))
		for i, key := range engine.ListSorts {
			a.appendItem(s, check(a.sortKey == key)|needs(a.listKey != ""), uintptr(idSort+i), i18n.T(sortLabels[i]))
		}
		st := sub(i18n.T("Stats"))
		for i, label := range statsLabels {
			a.appendItem(st, 0, uintptr(idStats+i), i18n.T(label))
		}
		a.appendItem(st, needs(signedIn), idMoreExportHist, i18n.T("Export history"))
		a.appendDiscover(menu, needs, signedIn) // My Deezer Year is on the recaps page
	case a.menuApp:
		sep()
		a.appendItem(menu, check(engine.Private()), idPrivate, i18n.T("Private session")+"\tCtrl+Shift+P")
		count, _ := engine.SmartDownloads()
		sm := sub(i18n.T("Keep my newest liked tracks offline"))
		for i, n := range engine.SmartDownloadCounts {
			label := i18n.T("Off")
			if n > 0 {
				label = i18n.Tn("%d track", "%d tracks", n)
			}
			a.appendItem(sm, check(count == n), uintptr(idSmart+i), label)
		}
		sc := sub(i18n.T("Scrobbling"))
		a.appendItem(sc, 0, idScrobble, scrobbleLabel())
		a.appendItem(sc, mfGrayed, 0, engine.Text("setLastfmLine", ""))
		a.appendItem(sc, 0, idScrobble+1, i18n.T("Open Deezer settings"))
		a.appendItem(menu, check(engine.SingleDevice()), idSingle, i18n.T("One player at a time"))
		a.appendItem(menu, check(engine.LyricsOther()), idLyricsOther, i18n.T("Other lyrics source"))
		if acct, err := engine.Account(); err == nil && !acct.Premium { // c.Account: the signed-in plan, kept
			a.appendItem(menu, check(engine.AdsDisabled())|needs(signedIn), idReportOff, i18n.T("Don't report my plays"))
		}
		if ex, err := engine.Explicit(); err == nil && ex.CanEdit && len(ex.Available) > 0 {
			es := sub(i18n.T("Explicit content"))
			for i, l := range ex.Available {
				a.appendItem(es, check(ex.Level == l), uintptr(idExplicit+i), i18n.T(explicitLabels[l]))
			}
		}
		a.appendItem(menu, needs(signedIn), idClearSearch, i18n.T("Clear search history"))
		a.appendItem(menu, 0, idClearCache, i18n.T("Clear cache"))
		a.appendDiscover(menu, needs, signedIn)
	}
	a.appendMore(menu, sub, needs, signedIn)
}

// scrobbleLabel is ListenBrainz's menu item: what a click does, then the service's last refusal
// in its own words.
func scrobbleLabel() string {
	s := engine.ScrobbleState()
	v := "ListenBrainz: " + i18n.T("Connect")
	if s.Name != "" {
		v = "ListenBrainz: " + i18n.Tf("Disconnect (connected as %s)", s.Name)
	}
	if s.Error != "" {
		v += " · " + s.Error
	}
	return v
}

// listeningCommand runs a listening command (private session, exclusive mode, Clear queue, the
// list's filter and sort, Stats, Smart downloads, scrobbling); false for another id.
func (a *app) listeningCommand(id int) bool {
	switch {
	case id == idPrivate:
		engine.SetPrivate(!engine.Private())
		a.showPrivateMark()
		if engine.Private() {
			a.announce(i18n.T("Private session on"))
		} else {
			a.announce(i18n.T("Private session off"))
		}
	case id == idExclusive:
		on, _ := engine.Exclusive()
		engine.SetExclusive(!on)
		a.announce(exclusiveLine())
	case id == idClearQueue:
		if !a.confirm(i18n.T("Clear queue?"), i18n.T("This will clear all upcoming tracks from your queue.")) {
			return true
		}
		// A Connect device answers on its own time: off the window thread.
		a.background(false, func() func() {
			engine.ClearQueue()
			return func() {
				if a.page == i18n.T("Queue") {
					a.back()
					a.showQueue()
				}
			}
		})
	case id == idFilterList && a.listKey == "":
		return false // Ctrl+F away from a track list: search
	case id == idFilterList:
		a.filterList()
	case id >= idSort && id < idSort+len(engine.ListSorts):
		a.sortKey = engine.ListSorts[id-idSort]
		engine.SetListSort(a.listKey, a.sortKey) // kept for the next visit, on every host
		a.filterList()
	case id == idLyricsOther:
		engine.SetLyricsOther(!engine.LyricsOther())
		a.announce(engine.Text("lyricsOtherLine", ""))
	case id == idSingle:
		engine.SetSingleDevice(!engine.SingleDevice())
	case id == idReportOff:
		on := !engine.AdsDisabled()
		if on && !a.confirm(i18n.T("Don't report my plays"), engine.Text("setReportOffLine", "")) {
			return true
		}
		if err := engine.SetAdsDisabled(on); err != nil {
			a.announce(err.Error())
		}
	case id == idClearSearch:
		a.background(false, func() func() {
			err := engine.ClearSearchHistory()
			return func() { a.announceResult(err) }
		})
	case id == idClearCache:
		a.background(false, func() func() {
			err := engine.ClearCache(false)
			return func() { a.announceResult(err) }
		})
	case id >= idExplicit && id < idExplicit+8:
		if ex, err := engine.Explicit(); err == nil && id-idExplicit < len(ex.Available) {
			level := ex.Available[id-idExplicit]
			a.background(false, func() func() {
				err := engine.SetExplicitLevel(level)
				return func() { a.announceResult(err) }
			})
		}
	case id >= idStats && id < idStats+len(statsPeriods):
		a.stats(id - idStats)
	case id >= idSmart && id < idSmart+len(engine.SmartDownloadCounts):
		engine.SetSmartDownloads(engine.SmartDownloadCounts[id-idSmart], false)
	case id == idScrobble:
		a.scrobble()
	case id == idScrobble+1:
		a.openURL(engine.ScrobbleState().LastFM)
	default:
		if a.moreCommand(id) {
			return true
		}
		return a.discoverCommand(id)
	}
	return true
}

// asyncList loads a track list the engine keeps (key, for its filter and sort) as a page.
func (a *app) asyncList(key string, work func() ([]row, string, error)) {
	a.background(true, func() func() {
		rows, title, err := work()
		return func() {
			if err != nil {
				a.announce(err.Error())
				return
			}
			// Sorted as it was left (engine.ListSort), on every host.
			a.sortKey = engine.ListSort(key)
			if a.sortKey != "" {
				if sorted := sortedRows(key, a.sortKey); sorted != nil {
					rows = sorted
				}
			}
			a.showRows(rows, titled(title, a.sortKey, ""))
			a.listKey, a.listTitle = key, title
		}
	})
}

// sortedRows are a kept list's rows in sort's order, nil when the engine keeps none.
func sortedRows(key, sort string) []row {
	var rs []row
	switch rows := engine.FilterRows(key, "", sort).(type) {
	case []history.Entry:
		rs = historyRows(rows)
	case []deezer.Track:
		for _, t := range rows {
			rs = append(rs, trackRow(t))
		}
	}
	return rs
}

// titled is a list's title with its sort and filter text, as the page shows them.
func titled(title, sort, text string) string {
	if i := slices.Index(engine.ListSorts, sort); i > 0 {
		title += " · " + i18n.T(sortLabels[i])
	}
	if text != "" {
		title += " · " + text
	}
	return title
}

// announceResult says Cleared. or why a change failed.
func (a *app) announceResult(err error) {
	if err != nil {
		a.announce(err.Error())
		return
	}
	a.announce(i18n.T("Cleared."))
}

// filterList shows the list's rows whose title, artist or album holds the search field's text,
// in the chosen sort (the engine's), as a page Back leaves.
func (a *app) filterList() {
	if a.listKey == "" {
		return
	}
	key, title, text := a.listKey, a.listTitle, a.query()
	var rs []row
	if strings.HasPrefix(key, "library:") { // the favorite albums, artists or podcasts, as read
		for _, r := range a.libRows {
			if text == "" || engine.MatchText(text, r.title) > 0 {
				rs = append(rs, r)
			}
		}
		if a.sortKey == "title" {
			slices.SortStableFunc(rs, func(x, y row) int { return strings.Compare(strings.ToLower(x.title), strings.ToLower(y.title)) })
		}
	}
	switch rows := engine.FilterRows(key, text, a.sortKey).(type) {
	case []history.Entry:
		rs = historyRows(rows)
	case []deezer.Track:
		for _, t := range rows {
			rs = append(rs, trackRow(t))
		}
	}
	a.showRows(rs, titled(title, a.sortKey, text))
	a.listKey, a.listTitle = key, title
}

// historyRows are the history's rows: a station plays again as a station.
func historyRows(plays []history.Entry) []row {
	rs := make([]row, 0, len(plays))
	for _, p := range plays {
		if p.Kind == history.KindLive {
			rs = append(rs, stationRows([]deezer.Station{{ID: p.TrackID, Name: p.Title, Picture: p.ArtworkURL, Playable: true}})...)
			continue
		}
		rs = append(rs, trackRow(deezer.Track{ID: p.TrackID, Name: p.Title, Artists: []deezer.Artist{{Name: p.Artist}}, AlbumName: p.Album, ArtworkURL: p.ArtworkURL, DurationMS: p.DurationMS}))
	}
	return rs
}

// stats shows the listening stats over a period: the time, the top tracks, artists and albums,
// and plays by weekday and hour as bars of blocks.
func (a *app) stats(period int) {
	a.async(func() ([]row, string, error) {
		s := engine.Stats(statsPeriods[period])
		if s.Seconds == 0 {
			return []row{{kind: "hint", title: i18n.T("Play something and your stats show up here.")}}, i18n.T("Stats") + " · " + i18n.T(statsLabels[period]), nil
		}
		rs := []row{{kind: "hint", title: i18n.Tf("Listening time: %s", i18n.Tf("%d h %d min", s.Seconds/3600, s.Seconds%3600/60))}}
		var tracks []row
		for _, t := range s.Tracks {
			r := trackRow(deezer.Track{ID: t.TrackID, Name: t.Title, Artists: []deezer.Artist{{Name: t.Artist}}, AlbumName: t.Album, AlbumID: t.AlbumID, ArtworkURL: t.ArtworkURL, DurationMS: t.DurationMS})
			r.meta = t.Artist + " · " + i18n.Tn("%d play", "%d plays", t.Plays)
			tracks = append(tracks, r)
		}
		rs = append(rs, section(i18n.T("Top tracks"), tracks)...)
		var artists, albums []row
		for _, x := range s.Artists {
			artists = append(artists, row{kind: "hint", title: x.Artist, meta: i18n.Tn("%d play", "%d plays", x.Plays), art: x.PictureURL})
		}
		for _, x := range s.Albums {
			kind := "hint"
			if x.AlbumID != "" {
				kind = "album"
			}
			albums = append(albums, row{kind: kind, id: x.AlbumID, title: x.Album, meta: x.Artist, art: x.ArtworkURL})
		}
		rs = append(rs, section(i18n.T("Top artists"), artists)...)
		rs = append(rs, section(i18n.T("Top albums"), albums)...)
		var days, hours []row
		for i, n := range s.Weekdays {
			days = append(days, barRow(i18n.Weekday(i), n, s.Weekdays[:]))
		}
		for h, n := range s.Hours {
			hours = append(hours, barRow(fmt.Sprintf("%02d", h), n, s.Hours[:]))
		}
		rs = append(rs, section(i18n.T("By day of the week"), days)...)
		rs = append(rs, section(i18n.T("By hour of the day"), hours)...)
		return rs, i18n.T("Stats") + " · " + i18n.T(statsLabels[period]), nil
	})
}

// barRow is a count as a bar of blocks (history.Bar).
func barRow(label string, n int, all []int) row {
	return row{kind: "hint", title: label + "  " + history.Bar(n, all), meta: i18n.Tn("%d play", "%d plays", n)}
}

// scrobble runs ListenBrainz's item: connected, it disconnects; else it asks for the user token in
// the field (a prompt, not a search).
func (a *app) scrobble() {
	if engine.ScrobbleState().Name != "" {
		a.scrobbleRun(func() error { return engine.ScrobbleDisconnect() })
		return
	}
	if engine.Client() == nil { // signed out, the field is the sign-in's
		a.announce(i18n.T("Not available right now."))
		return
	}
	a.fieldInput = func(token string) { a.scrobbleRun(func() error { return engine.ScrobbleConnect(token) }) }
	setText(a.edit, "")
	a.setEditCue(i18n.T("User token"))
	a.focusSearch()
	a.announce(i18n.T("enter the user token"))
}

func (a *app) scrobbleRun(do func() error) {
	go func() {
		err := do()
		a.dispatch(func() {
			switch {
			case errors.Is(err, scrobble.ErrToken):
				a.announce(i18n.T("That user token was not accepted."))
			case err != nil:
				a.announce(err.Error())
			default:
				a.announce(scrobbleLabel())
			}
		})
	}()
}

// openURL opens an https link in the browser. Anything else from a reply (a file, a
// program, another protocol) is never handed to the shell.
func (a *app) openURL(url string) {
	if u, err := neturl.Parse(url); err != nil || u.Scheme != "https" || u.Host == "" {
		a.announce(i18n.T("Not available right now."))
		return
	}
	verb, _ := syscall.UTF16PtrFromString("open")
	u, _ := syscall.UTF16PtrFromString(url)
	procShellExecute.Call(a.hwnd, uintptr(unsafe.Pointer(verb)), uintptr(unsafe.Pointer(u)), 0, 0, 1)
}

// showPrivateMark shows the private session's mark while it is on.
func (a *app) showPrivateMark() {
	show := uintptr(0)
	if engine.Private() {
		show = 5 // SW_SHOW
	}
	procShowWindow.Call(a.child(idPrivateMark), show)
}

// info shows text in a box with only its OK, until it is closed.
func (a *app) info(title, text string) {
	t, _ := syscall.UTF16PtrFromString(title)
	b, _ := syscall.UTF16PtrFromString(text)
	procMessageBox.Call(a.hwnd, uintptr(unsafe.Pointer(b)), uintptr(unsafe.Pointer(t)), 0x40) // MB_ICONINFORMATION
}

// confirm asks a question with OK and Cancel; true for OK.
func (a *app) confirm(title, text string) bool {
	t, _ := syscall.UTF16PtrFromString(title)
	b, _ := syscall.UTF16PtrFromString(text)
	r, _, _ := procMessageBox.Call(a.hwnd, uintptr(unsafe.Pointer(b)), uintptr(unsafe.Pointer(t)), 0x21) // MB_OKCANCEL | MB_ICONQUESTION
	return r == 1                                                                                        // IDOK
}

// exclusiveLine is exclusive mode's status: what it does, or that Windows refused it.
func exclusiveLine() string {
	switch on, shared := engine.Exclusive(); {
	case shared:
		return i18n.T("Exclusive mode unavailable: playing in shared mode.")
	case on:
		return i18n.T("Exclusive mode") + ": " + i18n.T("Other apps are silent; the system volume is bypassed.")
	}
	return i18n.T("Exclusive mode") + ": " + i18n.T("Off")
}
