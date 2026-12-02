//go:build windows

package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/Scharkenberg/PurpleDisc/v4/internal/audio"
	"github.com/Scharkenberg/PurpleDisc/v4/internal/bridge"
	"github.com/Scharkenberg/PurpleDisc/v4/internal/config"
	"github.com/Scharkenberg/PurpleDisc/v4/internal/deezer"
	"github.com/Scharkenberg/PurpleDisc/v4/internal/engine"
	"github.com/Scharkenberg/PurpleDisc/v4/internal/history"
	"github.com/Scharkenberg/PurpleDisc/v4/internal/i18n"
	pdlog "github.com/Scharkenberg/PurpleDisc/v4/internal/log"
)

func (a *app) signedOut() bool {
	if engine.Client() != nil {
		return false
	}
	a.announce(i18n.T("Paste your ARL and sign in."))
	a.focusSearch()
	return true
}

func (a *app) signInOrOut() {
	if engine.Client() == nil {
		if arl := a.query(); arl != "" {
			a.login(arl)
		} else {
			a.signedOut()
		}
		return
	}
	engine.Logout()
	a.generation++
	a.history, a.favs = nil, map[string]bool{}
	a.nowTrack, a.current, a.playingID = deezer.Track{}, "", ""
	a.playbackStatusActive = false
	a.setTrackText(i18n.T("Nothing playing."))
	a.setTitle()
	a.setNowCover("")
	_ = os.Remove(filepath.Join(configDir(), "arl.txt"))
	a.setSignedIn(false)
	a.showHint()
	a.announce(i18n.T("Signed out."))
}

// background runs work off the UI thread, then the func it returns on the UI thread. Every command reaches it through command or activateSelected,
// whose guard keeps a signed-out click from getting here. A page load (latest) drops its
// reply when a newer page was asked for meanwhile.
func (a *app) background(latest bool, work func() func()) {
	if engine.Client() == nil {
		return // signed out
	}
	gen := a.generation
	if latest {
		a.generation++
		gen = a.generation
		a.setStatus(i18n.T("Loading…"))
	}
	go func() {
		done := work()
		a.dispatch(func() {
			if done != nil && (!latest || gen == a.generation) {
				done()
			}
		})
	}()
}

// async loads a page of rows.
func (a *app) async(work func() ([]row, string, error)) {
	a.background(true, func() func() {
		rows, title, err := work()
		return func() {
			if err != nil {
				a.announce(err.Error())
				return
			}
			a.showRows(rows, title)
		}
	})
}

func (a *app) dispatch(f func()) {
	if a.closed.Load() {
		return
	}
	select {
	case a.updates <- f:
		procPostMessage.Call(a.hwnd, wmUpdates, 0, 0)
	default:
		go func() { a.updates <- f; procPostMessage.Call(a.hwnd, wmUpdates, 0, 0) }()
	}
}

func (a *app) login(arl string) {
	a.setStatus(i18n.T("Loading…"))
	go func() {
		ok := engine.Init(arl)
		a.dispatch(func() {
			if !ok {
				a.setSignedIn(false)
				reason := i18n.T("Deezer refused the sign-in.")
				switch engine.LoginErrorKind() {
				case 1:
					reason = i18n.T("The ARL has expired or is not valid.")
				case 2:
					reason = i18n.T("No internet connection")
				case 4:
					reason = i18n.T("No audio output device was found.")
				}
				a.announce(i18n.Tf("Login failed: %s", reason))
				return
			}
			_ = config.WriteFile("arl.txt", strings.TrimSpace(arl)+"\n")
			a.setSignedIn(true)
			a.announce(i18n.Tf("Logged in · %s", engine.Client().Account().Name))
			procSendMessage.Call(a.volume, tbmSetPos, 1, uintptr(engine.Volume()*100+0.5))
			a.rows = nil
			a.command(a.lastNav)
			a.setTick(5000)
		})
	}()
}

func (a *app) setSignedIn(signedIn bool) {
	setText(a.edit, "")
	mask := uintptr(0)
	if !signedIn {
		mask = '●'
	}
	procSendMessage.Call(a.edit, emSetPasswordChar, mask, 0)
	procInvalidateRect.Call(a.edit, 0, 1)
	if !signedIn {
		a.setEditCue(i18n.T("Paste your Deezer ARL"))
	} else {
		a.setEditCue(i18n.T("Search Deezer…"))
	}
}

func loadARL() string {
	if s := strings.TrimSpace(os.Getenv("DEEZER_ARL")); s != "" {
		return s
	}
	dir, err := config.Dir()
	if err != nil {
		return ""
	}
	b, err := os.ReadFile(filepath.Join(dir, "arl.txt"))
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(b))
}
func configDir() string { d, _ := config.Dir(); return d }

func playlistRows(ps []deezer.Playlist, kind string) []row {
	rs := make([]row, 0, len(ps))
	for _, p := range ps {
		rs = append(rs, row{kind: kind, id: p.ID, title: p.Name, meta: fmt.Sprint(p.TrackCount), art: p.ArtworkURL})
	}
	return rs
}

// section is a header row and its rows, or nothing when there are none.
func section(title string, rows []row) []row {
	if len(rows) == 0 {
		return nil
	}
	return append([]row{{kind: "header", title: title}}, rows...)
}

func albumRows(as []deezer.Album) []row {
	rs := make([]row, 0, len(as))
	for _, al := range as {
		rs = append(rs, row{kind: "album", id: al.ID, title: al.Name, meta: artistNames(al.Artists), art: al.ArtworkURL})
	}
	return rs
}

func artistRows(as []deezer.ArtistInfo, meta string) []row {
	rs := make([]row, 0, len(as))
	for _, ar := range as {
		rs = append(rs, row{kind: "artist", id: ar.ID, title: ar.Name, meta: meta, art: ar.ArtworkURL})
	}
	return rs
}

func (a *app) home() {
	a.async(func() ([]row, string, error) {
		ch, err := engine.Charts("0")
		if err != nil {
			return nil, i18n.T("Home"), err
		}
		ps, _ := engine.Playlists()
		return append(section(i18n.T("Top tracks"), trackRows(ch.Tracks)), section(i18n.T("My playlists"), playlistRows(ps, "playlist"))...), i18n.T("Home"), nil
	})
}
func (a *app) likedPage() {
	a.async(func() ([]row, string, error) {
		ts, err := engine.LikedTracks()
		return trackRows(ts), i18n.T("Liked Songs"), err
	})
}
func (a *app) playlists() {
	a.async(func() ([]row, string, error) {
		ps, err := engine.Playlists()
		create := row{kind: "newPlaylist", title: "+ " + i18n.T("New playlist"), meta: i18n.T("Create a playlist with the name typed in the field")}
		return append([]row{create}, playlistRows(ps, "playlist")...), i18n.T("My playlists"), err
	})
}
func (a *app) flow(mood string) {
	a.async(func() ([]row, string, error) {
		ts, err := engine.Flow(mood)
		rows := trackRows(ts)
		if mood == "" {
			rows = append([]row{{kind: "flowMoods", title: i18n.T("Flow moods")}}, rows...)
		}
		return rows, i18n.T("Flow"), err
	})
}
func (a *app) flowMoods() {
	a.async(func() ([]row, string, error) {
		moods, err := engine.FlowMoods()
		rows := make([]row, 0, len(moods))
		for _, mood := range moods {
			rows = append(rows, row{kind: "flowMood", id: mood.ID, title: mood.Title})
		}
		return rows, i18n.T("Flow moods"), err
	})
}
func (a *app) charts() {
	a.async(func() ([]row, string, error) {
		ch, err := engine.Charts("0")
		if err != nil {
			return nil, i18n.T("Charts"), err
		}
		rs := section(i18n.T("Tracks"), trackRows(ch.Tracks))
		rs = append(rs, section(i18n.T("Albums"), albumRows(ch.Albums))...)
		return append(rs, section(i18n.T("Artists"), artistRows(ch.Artists, ""))...), i18n.T("Charts"), nil
	})
}
func (a *app) podcasts() {
	q := a.query()
	if q == "" {
		q = "podcast"
	}
	a.async(func() ([]row, string, error) {
		ps, err := engine.SearchPodcasts(q)
		rs := make([]row, 0, len(ps))
		for _, p := range ps {
			rs = append(rs, row{kind: "podcast", id: p.ID, title: p.Name, meta: fmt.Sprint(p.EpisodeCount), art: p.ArtworkURL})
		}
		return rs, i18n.T("Podcasts"), err
	})
}
func (a *app) search() {
	q := a.query()
	if q == "" {
		if engine.Client() != nil {
			a.recentQueries()
		}
		return
	}
	if engine.Client() == nil {
		a.login(q)
		return
	}
	if err := engine.AddSearchQuery(q); err != nil {
		pdlog.Warn("search history: %v", err)
	}
	a.async(func() ([]row, string, error) {
		best := make(chan []row, 1)
		go func() { b, _ := engine.BestResult(q); best <- bestRow(b) }() // beside the search
		stations := make(chan []deezer.Station, 1)
		go func() { sts, _ := engine.SearchStations(q, 20); stations <- sts }()
		r, err := engine.Search(q)
		if err != nil {
			return nil, "", err
		}
		rs := section(i18n.T("Top result"), <-best)
		rs = append(rs, section(i18n.T("Tracks"), trackRows(r.Tracks))...)
		rs = append(rs, section(i18n.T("Albums"), albumRows(r.Albums))...)
		rs = append(rs, section(i18n.T("Artists"), artistRows(r.Artists, ""))...)
		var ps []row
		for _, p := range r.Playlists {
			ps = append(ps, row{kind: "playlist", id: p.ID, title: p.Name, meta: p.Owner})
		}
		rs = append(rs, section(i18n.T("Playlists"), ps)...)
		return append(rs, section(i18n.T("Stations"), stationRows(<-stations))...), searchTitle(q), nil
	})
}

// recentQueries lists the queries searched on this device (Search with an empty box);
// opening one searches it again.
func (a *app) recentQueries() {
	a.async(func() ([]row, string, error) {
		qs := engine.SearchQueries(0)
		rs := make([]row, 0, len(qs))
		for _, e := range qs {
			rs = append(rs, row{kind: "query", title: e.Q})
		}
		return rs, i18n.T("Recent searches"), nil
	})
}
func (a *app) recent() {
	a.async(func() ([]row, string, error) {
		plays, err := engine.HistoryRecent(100)
		rs := make([]row, 0, len(plays))
		for _, p := range plays {
			if p.Kind == history.KindLive { // a station, played again from here
				rs = append(rs, stationRows([]deezer.Station{{ID: p.TrackID, Name: p.Title, Picture: p.ArtworkURL, Playable: true}})...)
				continue
			}
			t := deezer.Track{ID: p.TrackID, Name: p.Title, Artists: []deezer.Artist{{Name: p.Artist}}, AlbumName: p.Album, ArtworkURL: p.ArtworkURL, DurationMS: p.DurationMS}
			rs = append(rs, trackRow(t))
		}
		return rs, i18n.T("Recently played"), err
	})
}
func trackRow(t deezer.Track) row {
	return row{kind: "track", id: t.ID, title: t.Name, meta: t.ArtistLine(), track: t}
}
func trackRows(ts []deezer.Track) []row {
	rs := make([]row, 0, len(ts))
	for _, t := range ts {
		rs = append(rs, trackRow(t))
	}
	return rs
}
func artistNames(as []deezer.Artist) string {
	ns := make([]string, len(as))
	for i, x := range as {
		ns[i] = x.Name
	}
	return strings.Join(ns, ", ")
}

func (a *app) selected() int {
	n, _, _ := procSendMessage.Call(a.list, lvmGetNextItem, ^uintptr(0), 2) // LVNI_SELECTED
	return int(int32(n))
}

// selectedTrack is the selected row's track, or false with the status set.
func (a *app) selectedTrack() (deezer.Track, bool) {
	if i := a.selected(); i >= 0 && i < len(a.rows) && a.rows[i].track.ID != "" {
		return a.rows[i].track, true
	}
	a.announce(i18n.T("Select a track first."))
	return deezer.Track{}, false
}

func (a *app) activateSelected() {
	if a.signedOut() {
		return
	}
	i := a.selected()
	if i < 0 || i >= len(a.rows) {
		return
	}
	r := a.rows[i]
	switch r.kind {
	case "query":
		setText(a.edit, r.title)
		a.search()
	case "flowMoods":
		a.flowMoods()
	case "newPlaylist":
		a.newPlaylist()
	case "device":
		a.connectTo(r.id)
	case "track":
		a.playRows(i)
	case "queued":
		a.episodeMode = false
		a.playQueued(i)
	case "playlist":
		a.async(func() ([]row, string, error) {
			ts, err := engine.PlaylistTracks(r.id)
			return trackRows(ts), r.title, err
		})
	case "album":
		a.async(func() ([]row, string, error) {
			ts, err := engine.AlbumTracks(r.id)
			return trackRows(ts), r.title, err
		})
	case "artist":
		a.async(func() ([]row, string, error) {
			p, err := engine.ArtistProfile(r.id)
			if err != nil {
				return nil, r.title, err
			}
			rs := section(i18n.T("Top tracks"), trackRows(p.Top))
			rs = append(rs, section(i18n.T("Albums"), albumRows(p.Albums))...)
			return append(rs, section(i18n.T("Related artists"), artistRows(p.Related, ""))...), r.title, nil
		})
	case "podcast":
		a.async(func() ([]row, string, error) {
			es, err := engine.PodcastEpisodes(r.id)
			// The podcast itself first: its heart (♥ while a favorite), and on its menu
			// Add to or Remove from favorites and Copy link.
			rs := make([]row, 0, len(es)+1)
			rs = append(rs, row{kind: "podcast", id: r.id, title: r.title, meta: r.meta, art: r.art})
			for _, e := range es {
				rs = append(rs, row{kind: "episode", id: e.ID, title: e.Title, meta: e.PodcastName, track: e.AsTrack()})
			}
			return rs, r.title, err
		})
	case "episode":
		a.playEpisode(r.track)
	case "station":
		a.playStation(i)
	case "flowMood":
		a.flow(r.id)
	case "retryLyrics":
		a.loadLyrics(false)
	case "addTarget":
		if col := a.pendingCollection; col != nil {
			a.background(false, func() func() {
				_, err := engine.AddCollectionToPlaylist(col.kind, col.id, r.id)
				return func() {
					if err != nil {
						a.announce(err.Error())
						return
					}
					a.pendingCollection = nil
					a.back()
					a.announce(i18n.Tf("Added to %s", r.title))
				}
			})
		} else if a.pendingTrack != nil {
			t := *a.pendingTrack
			a.background(false, func() func() {
				err := engine.AddToPlaylist(r.id, t.ID)
				return func() {
					if err != nil {
						a.announce(err.Error())
						return
					}
					a.pendingTrack = nil
					a.back()
					a.announce(i18n.Tf("Added to %s", r.title))
				}
			})
		}
	}
}

func (a *app) playRows(selected int) {
	var ts []deezer.Track
	index := -1
	for i, r := range a.rows {
		if r.kind == "track" {
			if i == selected {
				index = len(ts)
			}
			ts = append(ts, r.track)
		}
	}
	if index < 0 {
		return
	}
	// From search results, what follows the track is the setting's (Playback › After a
	// track from search), shaped by the engine; its radio is the engine's to append.
	ctxType, ctxID := "", ""
	if strings.HasPrefix(a.page, searchTitle("")) {
		from, to, radio := engine.SearchPick(index, len(ts))
		ts, index = ts[from:to], index-from
		if radio {
			ctxType, ctxID = "track_mix_contextual", ts[index].ID
		}
	}
	engine.SetListenContext(ctxType, ctxID)
	a.episodeMode = false
	b, _ := json.Marshal(bridge.FromTracks(ts))
	_ = engine.QueueSet(string(b))
	engine.QueueSetIndex(index)
	a.playTrack(ts[index], false)
}

// searchTitle is the title of the results of q; searchTitle("") their common start.
func searchTitle(q string) string { return i18n.T("Search") + " · " + q }

// playQueued plays the engine queue's row i as what it is (a station as a station).
func (a *app) playQueued(i int) {
	ts, _, _ := engine.QueueSnapshot()
	if i < 0 || i >= len(ts) {
		return
	}
	a.startPlay(ts[i], func() engine.PlayResult { return engine.RowPlay(engine.ListQueue, i, ts[i].ID) })
}

func (a *app) playTrack(t deezer.Track, episode bool) {
	a.startPlay(t, func() engine.PlayResult {
		if episode {
			return engine.PlayEpisode(t.ID, t.DurationMS)
		}
		return engine.Play(t.ID, t.DurationMS)
	})
}

// startPlay shows t loading and runs play off the window's thread.
func (a *app) startPlay(t deezer.Track, play func() engine.PlayResult) {
	a.playbackTitle = t.Name
	a.playbackTrackID = t.ID
	a.playbackState = audio.Loading
	a.playbackStatusActive = true
	a.setStatus(i18n.Tf("Loading: %s", t.Name))
	a.setTick(500)
	a.background(false, func() func() {
		result := play()
		return func() {
			if result == engine.PlayFailed {
				a.playbackStatusActive = false
				if p := engine.Player(); p != nil {
					a.announce(p.LastError())
				}
			} else if result == engine.PlayStarted {
				a.finishedSeen = engine.FinishedCount()
				a.refreshPlayer()
			}
		}
	})
}

func (a *app) playEpisode(t deezer.Track) {
	var episodes []deezer.Track
	selected := 0
	for _, r := range a.rows {
		if r.kind == "episode" {
			if r.id == t.ID {
				selected = len(episodes)
			}
			episodes = append(episodes, r.track)
		}
	}
	if len(episodes) == 0 {
		episodes = []deezer.Track{t}
	}
	a.queue, a.queueIndex, a.episodeMode = episodes, selected, true
	_ = engine.QueueSet("[]")
	a.playTrack(t, true)
}

// skip moves through the episode list; tracks step through the engine queue.
func (a *app) skip(step int) {
	if len(a.queue) == 0 {
		return
	}
	a.queueIndex = min(max(a.queueIndex+step, 0), len(a.queue)-1)
	a.playTrack(a.queue[a.queueIndex], true)
}

// showQueue lists the engine queue; a row plays from that place in it.
func (a *app) showQueue() {
	if a.episodeMode {
		a.showRows(trackRows(a.queue), i18n.T("Queue"))
		return
	}
	ts, i, _ := engine.QueueSnapshot()
	rs := trackRows(ts)
	for j := range rs {
		rs[j].kind = "queued"
	}
	a.showRows(rs, i18n.T("Queue"))
	if i >= 0 && i < len(rs) {
		a.selectRow(i)
		procSendMessage.Call(a.list, lvmEnsureVisible, uintptr(i), 0)
	}
}

func (a *app) enqueueSelected(next bool) {
	if r, ok := a.selectedCollection(); ok {
		a.background(false, func() func() {
			n, err := engine.QueueCollection(r.kind, r.id, next)
			return func() {
				switch {
				case err != nil:
					a.announce(err.Error())
				case n == 0:
					a.announce(i18n.T("No playable tracks."))
				case next:
					a.announce(i18n.Tf("Playing next: %s", r.title))
				default:
					a.announce(i18n.Tf("Added to queue: %s", r.title))
				}
			}
		})
		return
	}
	t, ok := a.selectedTrack()
	if !ok {
		return
	}
	b, _ := json.Marshal(bridge.FromTracks([]deezer.Track{t}))
	if next {
		engine.QueueInsertNext(string(b))
		a.announce(i18n.Tf("Playing next: %s", t.Name))
	} else if err := engine.QueueAppend(string(b)); err != nil {
		a.announce(err.Error())
	} else {
		a.announce(i18n.Tf("Added to queue: %s", t.Name))
	}
}

// selectedCollection is the selected row when it is an album or a playlist.
func (a *app) selectedCollection() (row, bool) {
	if i := a.selected(); i >= 0 && i < len(a.rows) && (a.rows[i].kind == "album" || a.rows[i].kind == "playlist") {
		return a.rows[i], true
	}
	return row{}, false
}

// choosePlaylistForTrack lists the account's playlists to add the selected track, album or
// playlist to.
func (a *app) choosePlaylistForTrack() {
	from := ""
	if r, ok := a.selectedCollection(); ok {
		a.pendingTrack, a.pendingCollection, from = nil, &r, r.id
	} else if t, ok := a.selectedTrack(); ok {
		a.pendingTrack, a.pendingCollection = &t, nil
	} else {
		return
	}
	a.async(func() ([]row, string, error) {
		ps, err := engine.Playlists()
		ps = slices.DeleteFunc(ps, func(p deezer.Playlist) bool { return p.ID == from })
		rs := playlistRows(ps, "addTarget")
		for i := range rs {
			rs[i].meta = ""
		}
		return rs, i18n.T("Add to playlist"), err
	})
}

func (a *app) likeSelected() {
	if t, ok := a.selectedTrack(); ok {
		a.toggleFavorite("track", t.ID, t.Name)
	}
}

// favoriteKey is the selected row's favorites key, "" when it has no heart (a track, the
// account's own playlist, a header).
func (a *app) favoriteKey(r row) string {
	kind, id := item(r)
	switch {
	case kind == "" || kind == "episode" || kind == "playlist" && a.favs["own:"+id]:
		return "" // an episode has no heart, the account's own playlist is no favorite
	case r.kind == "track" && kind != "live":
		return "" // a listed track's heart is its Like
	}
	return engine.ItemKey(kind, id)
}

// favoriteSelected adds the selected album, artist, playlist or podcast to the favorites, or
// removes it.
func (a *app) favoriteSelected() {
	if i := a.selected(); i >= 0 && i < len(a.rows) && a.favoriteKey(a.rows[i]) != "" {
		r := a.rows[i]
		kind, id := item(r)
		a.toggleFavorite(kind, id, r.title)
	}
}

// likeNow likes the playing track, or unlikes it.
// likeNow toggles the now-playing heart: the item, or a playing station's song as a track.
func (a *app) likeNow() {
	if kind, id, ok := strings.Cut(a.nowKey(), ":"); ok {
		a.toggleFavorite(kind, id, a.nowTrack.Name)
	}
}

// toggleFavorite hearts an item of the engine's kind (a track's like, anything else's
// favorite) or undoes it: shown at once, put back with the reason when Deezer refuses.
func (a *app) toggleFavorite(kind, id, name string) {
	key := engine.ItemKey(kind, id)
	on := !a.favs[key]
	a.showFavorite(key, on)
	a.background(false, func() func() {
		err := engine.SetItemFavorite(kind, id, on)
		return func() {
			switch {
			case err != nil:
				a.showFavorite(key, !on)
				a.announce(err.Error())
			case kind == "track" && on:
				a.announce(i18n.Tf("Liked: %s", name))
			case kind == "track":
				a.announce(i18n.Tf("Unliked: %s", name))
			case on:
				a.announce(i18n.Tf("Added to favorites: %s", name))
			default:
				a.announce(i18n.Tf("Removed from favorites: %s", name))
			}
		}
	})
}

func (a *app) showFavorite(key string, on bool) {
	if on {
		a.favs[key] = true
	} else {
		delete(a.favs, key)
	}
	a.redrawRows()
	a.refreshPlayer() // the heart in the playing line, LIVE for a station
}

// followFavorites takes the engine's set when its version moved.
func (a *app) followFavorites() {
	v := engine.FavoritesVersion()
	if v == a.favsVersion {
		return
	}
	a.favsVersion = v
	favs := map[string]bool{}
	for _, k := range engine.FavoriteKeys() {
		favs[k] = true
	}
	a.favs = favs
	a.redrawRows()
}

// nowLabel is the playing track's line, with a heart while it is liked.
func (a *app) nowLabel() string {
	if a.nowTrack.ID != "" && a.favs[a.nowKey()] {
		return "♥ " + a.current
	}
	return a.current
}

// nowKey is the playing item's favorites key: a track's like, a station's favorite.
func (a *app) nowKey() string { return engine.HeartKey(engine.NowKind(), a.nowTrack.ID) }

func (a *app) newPlaylist() {
	title := a.query()
	if title == "" {
		a.announce(i18n.T("Enter a playlist name."))
		a.focusSearch()
		return
	}
	a.background(false, func() func() {
		_, err := engine.CreatePlaylist(title, nil)
		return func() {
			if err != nil {
				a.announce(err.Error())
				return
			}
			a.playlists()
			a.announce(i18n.Tf("Created playlist %s", title))
		}
	})
}

func (a *app) lyrics() { a.loadLyrics(true) }

// loadLyrics shows the playing track's lyrics. While they show they follow the playing
// track (refreshPlayer), and synced lines are selected and scrolled with the song.
func (a *app) loadLyrics(push bool) {
	t := a.nowTrack
	if t.ID == "" {
		a.announce(i18n.T("Nothing playing."))
		return
	}
	if why := engine.NowRefusal(engine.ActLyrics); why != "" {
		a.announce(refusedLine(why))
		return
	}
	title := i18n.Tf("Lyrics: %s", t.Name)
	a.showPage([]row{{kind: "lyric", title: i18n.T("(loading lyrics…)")}}, title, push)
	a.lyricsFor = t.ID
	a.background(true, func() func() {
		l, err := engine.Lyrics(t.ID)
		return func() {
			if a.lyricsFor != t.ID {
				return
			}
			if err != nil {
				pdlog.Warn("lyrics %s: %v", t.ID, err)
			}
			rows, times := lyricRows(l, err)
			a.showPage(rows, title, false)
			a.lyricsFor, a.lyricTimes = t.ID, times
			a.setStatus(title)
			a.followLyrics()
		}
	})
	a.setStatus(title)
}

// lyricRows are the lyrics page's rows and, for synced lyrics, each row's start in ms.
// Deezer answers a track without lyrics with empty lyrics, and a failure with an error:
// the page says which, and offers Retry after a failure.
func lyricRows(l *deezer.Lyrics, err error) ([]row, []int64) {
	if err != nil {
		return []row{{kind: "lyric", title: i18n.Tf("Error: %s", err)}, {kind: "retryLyrics", title: i18n.T("Retry")}}, nil
	}
	if l.IsSynced() {
		rows, times := make([]row, len(l.Synced)), make([]int64, len(l.Synced))
		for i, x := range l.Synced {
			rows[i], times[i] = row{kind: "lyric", title: x.Text}, x.TimeMS
		}
		return rows, times
	}
	if strings.TrimSpace(l.Plain) == "" {
		return []row{{kind: "lyric", title: i18n.T("(no lyrics available)")}}, nil
	}
	var rows []row
	for _, line := range strings.Split(strings.ReplaceAll(l.Plain, "\r\n", "\n"), "\n") {
		rows = append(rows, row{kind: "lyric", title: line})
	}
	return rows, nil
}

// activeLine is the synced line sung at posMS: the last one started, -1 before the first.
func activeLine(times []int64, posMS int64) int {
	i := -1
	for j, t := range times {
		if t > posMS {
			break
		}
		i = j
	}
	return i
}

// followLyrics selects the line being sung and keeps it in the middle of the list.
func (a *app) followLyrics() {
	if a.lyricsFor == "" || a.lyricsFor != a.playingID || len(a.lyricTimes) == 0 {
		return
	}
	i := activeLine(a.lyricTimes, engine.PositionMS())
	if i == a.lyricLine {
		return
	}
	a.lyricLine = i
	a.selectRow(i)
	page, _, _ := procSendMessage.Call(a.list, lvmGetCountPerPage, 0, 0)
	a.scrollTo(max(0, i-int(page)/2))
}

// sleep sets the sleep timer: minutes, 0 off, -1 at the end of the track.
func (a *app) sleep(mins int) {
	switch mins {
	case -1:
		engine.SetSleepTimer(0, true)
		a.announce(i18n.T("Sleep: at end of track"))
	case 0:
		engine.CancelSleepTimer()
		a.announce(i18n.T("Sleep timer off"))
	default:
		engine.SetSleepTimer(mins, false)
		a.announce(i18n.Tf("Sleep: pausing in %d min", mins))
	}
}

func onOff(enabled bool) string {
	if enabled {
		return i18n.T("on")
	}
	return i18n.T("off")
}

func (a *app) download() {
	i := a.selected()
	if i < 0 || i >= len(a.rows) {
		return
	}
	r := a.rows[i]
	if r.track.ID == "" && r.kind != "album" && r.kind != "playlist" {
		return
	}
	kind, id := "track", r.track.ID
	if r.kind == "album" || r.kind == "playlist" {
		kind, id = r.kind, r.id
	}
	jid, err := engine.StartDownload(kind, id, r.title)
	if err != nil {
		a.announce(i18n.Tf("Download failed: %s", err))
		return
	}
	a.announce(i18n.Tf("Downloading %s…", r.title))
	go a.followDownload(jid, r.title)
}

// activeDownload is the newest download job still queued or running, 0 for none.
func activeDownload() int64 {
	for _, j := range engine.DownloadJobs() {
		if j.State == engine.DownloadQueued || j.State == engine.DownloadRunning {
			return j.ID
		}
	}
	return 0
}

// followDownload shows job jid's progress in the status bar and announces how it ended.
// Off the UI thread.
func (a *app) followDownload(jid int64, title string) {
	seen := int64(-1)
	for {
		if v := engine.DownloadJobsVersion(); v != seen {
			seen = v
			var j engine.DownloadJob
			for _, x := range engine.DownloadJobs() {
				if x.ID == jid {
					j = x
				}
			}
			switch j.State {
			case engine.DownloadRunning:
				if j.Total > 1 {
					line := i18n.Tf("Downloading %s…", title) + fmt.Sprintf(" %d/%d", j.Done, j.Total)
					a.dispatch(func() {
						a.setStatus(line)
						a.taskbarProgress(j.Done, j.Total)
					})
				}
			case engine.DownloadQueued:
			default:
				a.dispatch(func() {
					a.taskbarProgress(0, 0)
					switch {
					case j.State == engine.DownloadCanceled:
						a.announce(i18n.Tf("Download canceled: %s", title))
					case j.Error != "":
						a.announce(i18n.Tf("Download failed: %s", j.Error))
					case j.Kind == "track":
						a.announce(i18n.Tf("Saved to %s", j.Path))
					default:
						a.announce(i18n.Tf("Saved to %s", j.Dir))
					}
				})
				return
			}
		}
		time.Sleep(500 * time.Millisecond)
	}
}

func (a *app) pin() {
	i := a.selected()
	if i < 0 || i >= len(a.rows) {
		return
	}
	r := a.rows[i]
	kind, id := "track", r.track.ID
	if r.kind == "album" || r.kind == "playlist" {
		kind, id = r.kind, r.id
	} else if id == "" {
		return
	}
	a.background(false, func() func() {
		err := engine.PinOffline(kind, id)
		return func() {
			if err != nil {
				a.announce(err.Error())
			} else {
				a.announce(i18n.T("Kept offline"))
			}
		}
	})
}

func (a *app) connect() {
	if addr := a.query(); addr != "" {
		a.connectTo(addr)
		return
	}
	a.async(func() ([]row, string, error) {
		devices := engine.DiscoverDevices(2 * time.Second)
		rows := make([]row, 0, len(devices))
		for _, d := range devices {
			rows = append(rows, row{kind: "device", id: d.Addr, title: d.Name, meta: d.Client + " · " + d.Addr})
		}
		if len(rows) == 0 {
			return nil, "", fmt.Errorf("%s", i18n.T("No devices found — enable PURPLEDISC_CONTROL=:7654 on the target."))
		}
		return rows, i18n.T("Connect to a device"), nil
	})
}

func (a *app) connectTo(addr string) {
	a.announce(i18n.Tf("Connecting to %s…", addr))
	a.background(false, func() func() {
		ok := engine.ConnectDevice(addr)
		return func() {
			if ok {
				a.announce(i18n.Tf("Connected to %s", engine.ConnectedDevice()))
				a.setTick(500)
			} else {
				a.announce(i18n.T("Couldn't connect."))
			}
		}
	})
}

func (a *app) remote() {
	enabled, _ := engine.WebRemoteInfo()["enabled"].(bool)
	engine.WebRemoteSetEnabled(!enabled)
	if enabled {
		a.announce(i18n.T("Web remote disabled"))
		return
	}
	info := engine.WebRemoteInfo()
	a.announce(i18n.Tf("Web remote: %s", fmt.Sprintf("%v · %s %v", info["url"], i18n.T("Code"), info["code"])))
}

// seekMS is the position a seek bar at pos (0 to 1000) stands for.
func seekMS(pos, durMS int64) int64 { return durMS * pos / 1000 }

// seekPos is where the seek bar stands at posMS, 0 without a duration.
func seekPos(posMS, durMS int64) int64 {
	if durMS <= 0 {
		return 0
	}
	return min(max(posMS*1000/durMS, 0), 1000)
}

// timeLabel is the track label: the position over the length and the stream's chip, then the
// track, which the label cuts with an ellipsis when it is too long; the times are never cut.
func timeLabel(track, chip string, posMS, durMS int64) string {
	return withChip(times(posMS, durMS), chip) + "    " + track
}

// withChip adds the playing stream's chip ("MP3", "FLAC", the engine's) to the times part of the track
// label, before the title, where the ellipsis never reaches. A click on the label shows the rest
// (formatMenu).
func withChip(lead, chip string) string {
	if chip != "" {
		return lead + "  ·  " + chip
	}
	return lead
}

// times is the position over the length.
func times(posMS, durMS int64) string {
	return fmt.Sprintf("%d:%02d / %d:%02d", posMS/60000, (posMS/1000)%60, durMS/60000, (durMS/1000)%60)
}

// refreshPlayer reads the engine: twice a second while something plays or loads, and
// every 5 s otherwise while signed in, so playback started from a phone or another
// device shows up; minimized, not at all.
func (a *app) refreshPlayer() {
	p := engine.Player()
	if p == nil {
		a.setTick(0)
		return
	}
	state := p.State()
	if pause := state == audio.Playing; pause != a.pauseShown {
		a.pauseShown = pause
		label := a.labels[idPlayPause][0]
		if pause {
			label = a.labels[idPlayPause][1]
		}
		setText(a.child(idPlayPause), label)
		a.updateThumbPlay(pause)
	}
	if a.episodeMode && engine.FinishedCount() != a.finishedSeen {
		a.finishedSeen = engine.FinishedCount()
		if a.queueIndex+1 < len(a.queue) {
			a.skip(1)
		} else {
			a.episodeMode = false
		}
	}
	now, playing := engine.NowPlaying()
	// A station's title changes with what it plays: its line follows.
	if playing && now.ID == a.playingID && now.Live && liveLabel(now) != a.current {
		a.current = liveLabel(now)
		a.setTitle()
		a.setNowCover(now.ArtworkURL)
	}
	if playing && now.ID != a.playingID {
		a.playingID = now.ID
		a.current = now.Name + " — " + now.ArtistLine
		a.nowTrack = deezer.Track{ID: now.ID, Name: now.Name, DurationMS: now.DurationMS, Artists: []deezer.Artist{{Name: now.ArtistLine}}, AlbumName: now.AlbumName, ArtworkURL: now.ArtworkURL}
		if now.Live {
			a.current = liveLabel(now)
			a.nowTrack = deezer.Track{ID: now.ID, Name: now.Station, ArtworkURL: now.ArtworkURL, Live: true}
		}
		a.setTitle()
		a.setNowCover(now.ArtworkURL)
		if a.lyricsFor != "" && engine.NowRefusal(engine.ActLyrics) == "" {
			a.loadLyrics(false) // the lyrics page follows the playing track
		} else {
			a.redrawRows()
		}
	}
	a.followLyrics()
	dur, pos := engine.DurationMS(), engine.PositionMS()
	if a.current != "" && a.nowTrack.Live {
		a.setTrackText(withChip(liveTimes(now.Reconnecting), engine.FormatChip()) + "    " + a.nowLabel())
	} else if a.current != "" {
		a.setTrackText(timeLabel(a.nowLabel(), engine.FormatChip(), pos, dur))
	}
	seekable := engine.NowRefusal(engine.ActSeek) == ""
	if seekable != a.seekable {
		a.seekable = seekable
		procEnableWindow.Call(a.seek, boolArg(seekable)) // a refused control is disabled
	}
	if !seekable && !a.seeking {
		procSendMessage.Call(a.seek, tbmSetPos, 1, 0)
	} else if dur > 0 && !a.seeking {
		procSendMessage.Call(a.seek, tbmSetPos, 1, uintptr(seekPos(pos, dur)))
	}
	if focus, _, _ := procGetFocus.Call(); focus != a.volume {
		if v, _, _ := procSendMessage.Call(a.volume, tbmGetPos, 0, 0); int(v) != int(engine.Volume()*100+0.5) {
			procSendMessage.Call(a.volume, tbmSetPos, 1, uintptr(engine.Volume()*100+0.5))
		}
	}
	if a.playbackStatusActive {
		if state == audio.Errored {
			a.setStatus(p.LastError())
			a.playbackStatusActive = false
		} else if playing && now.ID == a.playbackTrackID && state != a.playbackState {
			a.playbackState = state
			switch state {
			case audio.Playing:
				a.setStatus(i18n.Tf("Playing: %s", a.playbackTitle))
			case audio.Loading:
				a.setStatus(i18n.Tf("Loading: %s", a.playbackTitle))
			case audio.Paused:
				a.setStatus(i18n.T("Paused"))
			default:
				a.setStatus(i18n.T("Stopped"))
				a.playbackStatusActive = false
			}
		}
	} else if state == audio.Errored {
		a.setStatus(p.LastError())
	}
	switch {
	case state == audio.Playing || state == audio.Loading || engine.ConnectedDevice() != "":
		a.idleTicks = 0
		a.setTick(500)
	case engine.Client() == nil:
		a.setTick(0)
	default:
		if a.idleTicks++; a.idleTicks >= 2 {
			a.setTick(5000)
		}
	}
}

// bestRow is Deezer's top result for a search as a row of its kind, or none.
func bestRow(b *deezer.SearchHistoryItem) []row {
	if b == nil || b.ID == "" {
		return nil
	}
	kind := strings.ToLower(b.Type)
	word := map[string]string{"track": "Track", "album": "Album", "artist": "Artist", "playlist": "playlist", "podcast": "podcast"}[kind] // the keys that exist
	r := row{kind: kind, id: b.ID, title: b.Title, art: b.Picture, meta: capFirst(i18n.T(word))}
	if b.Subtitle != "" {
		r.meta += " · " + b.Subtitle
	}
	switch kind {
	case "track":
		r.track = deezer.Track{ID: b.ID, Name: b.Title, Artists: []deezer.Artist{{Name: b.Subtitle}}, ArtworkURL: b.Picture}
	case "album", "artist", "playlist", "podcast":
	default:
		return nil
	}
	return []row{r}
}
