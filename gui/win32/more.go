//go:build windows

package main

// What the other apps offer that the menus above did not: an item's details, don't recommend,
// pin to Home, an own playlist's edits, an episode's played mark, the queue's edits and its
// save, the favorites lists, the offline storage, switch account, the language, the output,
// the folders and the cache, the control API, the web remote's QR code, taking over what plays
// elsewhere, the equalizer's bands and installing an update.

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"github.com/Scharkenberg/PurpleDisc/v4/internal/audio"
	"github.com/Scharkenberg/PurpleDisc/v4/internal/bridge"
	"github.com/Scharkenberg/PurpleDisc/v4/internal/config"
	"github.com/Scharkenberg/PurpleDisc/v4/internal/deezer"
	"github.com/Scharkenberg/PurpleDisc/v4/internal/engine"
	"github.com/Scharkenberg/PurpleDisc/v4/internal/i18n"
	"github.com/Scharkenberg/PurpleDisc/v4/internal/update"
)

const (
	idMoreInfo        = 800
	idMoreBan         = 801
	idMorePinHome     = 802
	idMorePlRemove    = 803
	idMorePlUp        = 804
	idMorePlDown      = 805
	idMoreRename      = 806
	idMoreDescribe    = 807
	idMorePrivate     = 808
	idMoreCollab      = 809
	idMoreDelete      = 810
	idMorePlayed      = 811
	idMoreUnpin       = 812
	idMoreQRemove     = 813
	idMoreQUp         = 814
	idMoreQDown       = 815
	idMoreForget      = 816
	idMoreSaveQueue   = 817
	idMoreSwitch      = 818
	idMoreTakeOver    = 819
	idMoreQR          = 820
	idMoreCtrlAPI     = 821
	idMoreDlDir       = 822
	idMoreCacheDir    = 823
	idMoreInstall     = 824
	idMoreOffline     = 825
	idMorePins        = 826
	idMoreTopAlbums   = 827
	idMoreLibAlbums   = 828
	idMoreLibArtists  = 829
	idMoreLibPodcasts = 830
	idMoreKind        = 840  // + the index in moreKinds
	idMoreLang        = 850  // + 1 + the index in i18n.Available (850 is Auto)
	idMoreDevice      = 870  // + the index in the devices listed (0: the system's)
	idMoreCacheSize   = 900  // + the index in cacheSizes
	idMoreCacheAge    = 910  // + the index in cacheAges
	idMoreEQ          = 1200 // + band*len(eqSteps) + the step's index
	idMorePreamp      = 1300 // + the index in eqSteps
	idMoreTheme       = 1310 // + the index in themes
	idMoreBannerOff   = 1320
	idMoreCleanup     = 1321
	idMoreImport      = 1322
	idMoreExportHist  = 1323
	idMorePairing     = 1324
	idMorePairDevice  = 1325
	idMoreForgetPairs = 1326
	idMoreProfile     = 1330 // + the index in a.profiles
)

var (
	moreKinds  = []string{"", "track", "album", "artist", "playlist", "podcast", "station"}
	kindLabels = []string{"All", "Tracks", "Albums", "Artists", "Playlists", "Podcasts", "Stations"}
	cacheSizes = []int{0, 1 << 10, 2 << 10, 5 << 10, 10 << 10, 20 << 10}
	cacheAges  = []int{0, 7, 30, 90}
	eqSteps    = []float64{-12, -9, -6, -3, 0, 3, 6, 9, 12}
	pinTypes   = map[string]string{"track": "Track", "album": "Album", "artist": "Artist", "playlist": "Playlist", "podcast": "Podcast"}
)

// prompt makes the field ask for something (cue), value in it, and gives what is typed to take.
func (a *app) prompt(cue, value string, take func(string)) {
	a.fieldInput = take
	setText(a.edit, value)
	a.setEditCue(cue)
	a.focusSearch()
	a.announce(cue)
}

// ownPlaylist is the account's playlist the page shows, "" for another page.
func (a *app) ownPlaylist() string {
	if id, ok := strings.CutPrefix(a.listKey, "playlist:"); ok && a.favs["own:"+id] {
		return id
	}
	return ""
}

// pinnedHome is whether kind:id is pinned to Home.
func (a *app) pinnedHome(kind, id string) bool {
	return slices.ContainsFunc(a.pinsHome, func(p deezer.SearchHistoryItem) bool {
		return strings.EqualFold(p.Type, pinTypes[kind]) && p.ID == id
	})
}

// appendRowMore adds the row's other actions to its context menu.
func (a *app) appendRowMore(menu uintptr, r row) {
	kind, id := item(r)
	sep := func() { procAppendMenu.Call(menu, mfSeparator, 0, 0) }
	var added bool
	add := func(cmd uintptr, label string) {
		if !added {
			sep()
			added = true
		}
		a.appendItem(menu, 0, cmd, i18n.T(label))
	}
	switch {
	case r.kind == "query":
		add(idMoreForget, "Forget this search")
	case r.kind == "recapBanner":
		add(idMoreBannerOff, "Hide")
	case kind == "track":
		add(idMoreInfo, "Track details")
		add(idMoreBan, "Don't recommend")
	case kind == "artist":
		add(idMoreBan, "Don't recommend")
	case kind == "episode":
		if a.heard[id] { // as the podcast page read it: no network call while the menu opens
			add(idMorePlayed, "Mark as not played")
		} else {
			add(idMorePlayed, "Mark as played")
		}
	}
	if pinTypes[kind] != "" && r.kind != "queued" {
		if a.pinnedHome(kind, id) {
			add(idMorePinHome, "Unpin from Home")
		} else {
			add(idMorePinHome, "Pin to Home")
		}
	}
	if (kind == "track" || kind == "album" || kind == "playlist") && keptOffline(kind, id) {
		add(idMoreUnpin, "Remove from offline")
	}
	if r.kind == "track" && a.ownPlaylist() != "" && a.sortKey == "" && a.page == a.listTitle {
		add(idMorePlRemove, "Remove from this playlist")
		add(idMorePlUp, "Move up")
		add(idMorePlDown, "Move down")
	}
	if r.kind == "queued" && !a.episodeMode {
		add(idMoreQRemove, "Remove from queue")
		add(idMoreQUp, "Move up")
		add(idMoreQDown, "Move down")
		add(idMoreSaveQueue, "Save queue as playlist")
	}
	if r.kind == "playlist" && a.favs["own:"+r.id] {
		add(idMoreRename, "Rename playlist")
		add(idMoreDescribe, "Edit description")
		add(idMorePrivate, "Make private / public")
		add(idMoreCollab, "Collaborative on / off")
		add(idMoreCleanup, "Clean up")
		add(idMoreDelete, "Delete playlist")
	}
	if a.lastQuery != "" && a.page == searchTitle(a.lastQuery) {
		sep()
		s, _, _ := procCreatePopupMenu.Call()
		a.appendItem(menu, mfPopup, s, i18n.T("Show only"))
		for i, label := range kindLabels {
			a.appendItem(s, check(a.searchKind == i), uintptr(idMoreKind+i), i18n.T(label))
		}
	}
}

// appendMore adds the pages and settings the menus above lack.
func (a *app) appendMore(menu uintptr, sub func(string) uintptr, needs func(bool) uintptr, signedIn bool) {
	sep := func() { procAppendMenu.Call(menu, mfSeparator, 0, 0) }
	switch menu {
	case a.menuGo:
		sep()
		a.appendItem(menu, needs(signedIn), idMorePins, i18n.T("Pinned"))
		a.appendItem(menu, needs(signedIn), idMoreTopAlbums, i18n.T("Top albums"))
		a.appendItem(menu, needs(signedIn), idMoreLibAlbums, i18n.T("Albums"))
		a.appendItem(menu, needs(signedIn), idMoreLibArtists, i18n.T("Artists"))
		a.appendItem(menu, needs(signedIn), idMoreLibPodcasts, i18n.T("Podcasts"))
		a.appendItem(menu, needs(signedIn), idMoreImport, i18n.T("Import playlist"))
		label := i18n.T("Offline storage")
		if line := offlineLine(); line != "" {
			label += " · " + line
		}
		a.appendItem(menu, 0, idMoreOffline, label)
	case a.menuPlayback:
		if a.elsewhereID() != "" {
			sep()
			a.appendItem(menu, needs(signedIn), idMoreTakeOver, i18n.T("Play here"))
		}
		eq, ok := engine.EQ()
		bands := sub(i18n.T("Equalizer bands"))
		for b, hz := range audio.EQBands() {
			name := fmt.Sprintf("%g Hz", hz)
			if hz >= 1000 {
				name = fmt.Sprintf("%g kHz", hz/1000)
			}
			s, _, _ := procCreatePopupMenu.Call()
			a.appendItem(bands, mfPopup|needs(ok), s, name)
			for k, db := range eqSteps {
				on := ok && b < len(eq.GainsDB) && eq.GainsDB[b] == db
				a.appendItem(s, check(on), uintptr(idMoreEQ+b*len(eqSteps)+k), fmt.Sprintf("%+g dB", db))
			}
		}
		pre := sub(i18n.T("Preamp"))
		for k, db := range eqSteps {
			a.appendItem(pre, check(ok && eq.PreampDB == db)|needs(ok), uintptr(idMorePreamp+k), fmt.Sprintf("%+g dB", db))
		}
		devs, _ := engine.AudioDevices()
		out := sub(i18n.T("Output device"))
		cur := engine.CurrentAudioDevice()
		a.appendItem(out, check(cur == ""), idMoreDevice, i18n.T("System output"))
		for i, d := range devs {
			if i >= 29 {
				break
			}
			a.appendItem(out, check(cur == d.ID), uintptr(idMoreDevice+1+i), d.Name)
		}
	case a.menuApp:
		sep()
		a.appendItem(menu, needs(signedIn), idMoreSwitch, i18n.T("Switch account"))
		if signedIn && len(a.profiles) > 1 {
			who := sub(i18n.T("Who's listening?"))
			for i, p := range a.profiles {
				a.appendItem(who, check(p.Current), uintptr(idMoreProfile+i), p.Name)
			}
		}
		lang := sub(i18n.T("Language"))
		saved := config.LoadLanguage()
		a.appendItem(lang, check(saved == ""), idMoreLang, i18n.T("Auto"))
		for i, l := range i18n.Available() {
			a.appendItem(lang, check(saved == l.Code), uintptr(idMoreLang+1+i), l.Name)
		}
		st := sub(i18n.T("Storage"))
		a.appendItem(st, 0, idMoreDlDir, i18n.T("Download folder")+": "+engine.DownloadDir())
		cs := sub(i18n.T("Stream cache"))
		mb := config.LoadMedia().MediaCacheMB
		for i, size := range cacheSizes {
			label := i18n.T("off")
			if size > 0 {
				label = i18n.Tf("%d GB", size>>10)
			}
			a.appendItem(cs, check(mb == size), uintptr(idMoreCacheSize+i), label)
		}
		age := sub(i18n.T("Remove unplayed tracks after"))
		days := engine.MediaCacheMaxAgeDays()
		for i, d := range cacheAges {
			label := i18n.T("Any age")
			if d > 0 {
				label = i18n.Tf("%d days", d)
			}
			a.appendItem(age, check(days == d), uintptr(idMoreCacheAge+i), label)
		}
		a.appendItem(st, 0, idMoreCacheDir, i18n.T("Cache folder")+": "+config.LoadMedia().MediaCacheDir)
		api, _ := engine.ControlConfig()["enabled"].(bool)
		a.appendItem(menu, check(api)|needs(signedIn), idMoreCtrlAPI, i18n.T("Control API"))
		a.appendItem(menu, check(engine.RequirePairing()), idMorePairing, i18n.T("Require pairing"))
		a.appendItem(menu, 0, idMorePairDevice, engine.Text("pairDevice", ""))
		a.appendItem(menu, 0, idMoreForgetPairs, engine.Text("pairForget", ""))
		if on, _ := engine.WebRemoteInfo()["enabled"].(bool); on {
			a.appendItem(menu, needs(signedIn), idMoreQR, i18n.T("Show QR code"))
		}
		th := sub(i18n.T("Theme"))
		cur := loadTheme()
		for i, name := range themes {
			a.appendItem(th, check(strings.EqualFold(cur, name)), uintptr(idMoreTheme+i), i18n.T(themeLabels[i]))
		}
		if a.release.HasUpdate && a.release.Installer != "" {
			a.appendItem(menu, 0, idMoreInstall, i18n.T("Install update"))
		}
	}
}

// moreCommand runs this file's commands; false for another id.
func (a *app) moreCommand(id int) bool {
	r, _ := a.selectedRow()
	kind, iid := item(r)
	done := func(do func() error, status string) {
		a.background(false, func() func() {
			err := do()
			return func() {
				if err != nil {
					a.announce(err.Error())
					return
				}
				a.announce(status)
			}
		})
	}
	reloadPlaylist := func(do func() error, status string) {
		pid := a.ownPlaylist()
		a.background(false, func() func() {
			err := do()
			return func() {
				if err != nil {
					a.announce(err.Error())
					return
				}
				if a.ownPlaylist() == pid { // still on it: its rows again, read off the UI thread
					a.reopenPlaylist(pid)
				}
				if status != "" {
					a.announce(status)
				}
			}
		})
	}
	switch {
	case id == idMoreInfo:
		a.trackInfo(iid)
	case id == idMoreBan:
		done(func() error { return engine.SetRecommendationBan(kind, iid, true) }, i18n.T("Won't recommend it again"))
	case id == idMorePinHome:
		on, typ := !a.pinnedHome(kind, iid), pinTypes[kind]
		status := i18n.T("Pinned to Home")
		if !on {
			status = i18n.T("Unpinned from Home")
		}
		a.background(false, func() func() {
			engine.SetPinned(typ, iid, on)
			pins, _ := engine.Pinned()
			return func() { a.pinsHome = pins; a.announce(status) }
		})
	case id == idMoreUnpin:
		done(func() error { return engine.UnpinOffline(kind, iid) }, i18n.T("Removed from offline"))
	case id == idMorePlRemove:
		pid := a.ownPlaylist()
		reloadPlaylist(func() error { return engine.RemoveFromPlaylist(pid, iid) }, i18n.T("Removed from the playlist"))
	case id == idMorePlUp, id == idMorePlDown:
		at := a.selected()
		to := at - 1
		if id == idMorePlDown {
			to = at + 1
		}
		var ids []string
		for _, x := range a.rows {
			if x.kind == "track" {
				ids = append(ids, x.track.ID)
			}
		}
		if at < 0 || to < 0 || at >= len(ids) || to >= len(ids) || len(ids) != len(a.rows) {
			return true
		}
		ids[at], ids[to] = ids[to], ids[at]
		b, _ := json.Marshal(ids)
		pid := a.ownPlaylist()
		reloadPlaylist(func() error { return engine.ReorderPlaylist(pid, string(b)) }, "")
	case id == idMoreRename:
		pid := r.id
		a.prompt(i18n.T("Rename playlist"), r.title, func(title string) {
			if title = strings.TrimSpace(title); title != "" {
				done(func() error { return engine.RenamePlaylist(pid, title) }, i18n.Tf("Renamed to %s", title))
			}
		})
	case id == idMoreCleanup:
		pid, name := r.id, r.title
		a.background(false, func() func() {
			rep, err := engine.PlaylistCleanup(pid)
			return func() {
				if err != nil {
					a.announce(err.Error())
					return
				}
				var ids []string
				for _, t := range append(rep.Duplicates, rep.Unavailable...) {
					ids = append(ids, t.ID)
				}
				if len(ids) == 0 {
					a.announce(rep.Line)
					return
				}
				if a.confirm(name, rep.Question) {
					done(func() error { return engine.RemoveFromPlaylistAll(pid, ids) }, rep.Removed)
				}
			}
		})
	case id == idMoreImport:
		a.prompt(i18n.T("Import playlist"), "", func(path string) {
			path = strings.Trim(strings.TrimSpace(path), "\"") // Explorer's "Copy as path" quotes it
			a.background(false, func() func() {
				b, err := os.ReadFile(path)
				var rep engine.ImportReport
				if err == nil {
					rep, err = engine.ImportPlaylistCSV(string(b), strings.TrimSuffix(filepath.Base(path), filepath.Ext(path)))
				}
				return func() {
					if err != nil {
						a.announce(err.Error())
						return
					}
					a.announce(rep.Line)
				}
			})
		})
	case id == idMoreExportHist:
		a.background(false, func() func() {
			path, err := engine.ExportHistory()
			return func() {
				if err != nil {
					a.announce(err.Error())
					return
				}
				a.announce(i18n.Tf("Saved to %s", path))
			}
		})
	case id == idMoreDescribe:
		pid := r.id
		d, _ := engine.PlaylistDetails(pid)
		a.prompt(i18n.T("Description"), d.Description, func(text string) {
			b, _ := json.Marshal(map[string]string{"description": strings.TrimSpace(text)})
			done(func() error { return engine.UpdatePlaylist(pid, string(b)) }, i18n.T("Saved"))
		})
	case id == idMorePrivate, id == idMoreCollab:
		pid := r.id
		done(func() error {
			d, err := engine.PlaylistDetails(pid)
			if err != nil {
				return err
			}
			change := fmt.Sprintf(`{"isPrivate":%t}`, !d.IsPrivate)
			if id == idMoreCollab {
				change = fmt.Sprintf(`{"isCollaborative":%t}`, !d.IsCollaborative)
			}
			return engine.UpdatePlaylist(pid, change)
		}, i18n.T("Saved"))
	case id == idMoreDelete:
		if a.confirm(i18n.T("Delete playlist"), i18n.Tf("Delete playlist %s? (y/n)", r.title)) {
			done(func() error { return engine.DeletePlaylist(r.id) }, i18n.T("Playlist deleted"))
		}
	case id == idMorePlayed:
		// The bookmark is read again off the UI thread: the menu's label may be older.
		a.background(false, func() func() {
			heard := !episodeHeard(iid)
			err := engine.MarkEpisodePlayed(iid, heard)
			return func() {
				if err != nil {
					a.announce(err.Error())
					return
				}
				if a.heard == nil {
					a.heard = map[string]bool{}
				}
				a.heard[iid] = heard
				if heard {
					a.announce(i18n.T("Marked as played"))
				} else {
					a.announce(i18n.T("Marked as not played"))
				}
			}
		})
	case id == idMoreQRemove, id == idMoreQUp, id == idMoreQDown:
		i := a.selected()
		a.background(false, func() func() {
			var err error
			switch id {
			case idMoreQRemove:
				err = engine.QueueRemove(i)
			case idMoreQUp:
				err = engine.QueueMove(i, i-1)
			default:
				err = engine.QueueMove(i, i+1)
			}
			return func() {
				if err != nil {
					a.announce(err.Error())
					return
				}
				a.showQueue()
			}
		})
	case id == idMoreSaveQueue:
		a.prompt(i18n.T("Save queue as playlist"), "", func(title string) {
			if title = strings.TrimSpace(title); title != "" {
				done(func() error { _, err := engine.SaveQueue(title); return err }, i18n.Tf("Saved as %s", title))
			}
		})
	case id == idMoreForget:
		q := r.title
		done(func() error { return engine.RemoveSearchQuery(q) }, i18n.T("Removed from history"))
		a.recentQueries()
	case id >= idMoreKind && id < idMoreKind+len(moreKinds):
		a.searchKind = id - idMoreKind
		a.showSearchKind()
	case id == idMoreSwitch:
		a.prompt(i18n.T("Paste your Deezer ARL"), "", func(arl string) {
			if arl = strings.TrimSpace(arl); arl != "" {
				a.switchAccount(arl)
			}
		})
		procSendMessage.Call(a.edit, emSetPasswordChar, '●', 0)
	case id >= idMoreProfile && id < idMoreProfile+len(a.profiles):
		if p := a.profiles[id-idMoreProfile]; !p.Current {
			a.switchProfile(p.UserID)
		}
	case id == idMoreTakeOver:
		a.takeOver()
	case id == idMoreQR:
		a.showQR()
	case id == idMoreCtrlAPI:
		cfg := engine.ControlConfig()
		on, _ := cfg["enabled"].(bool)
		addr, _ := cfg["addr"].(string)
		tok, _ := cfg["token"].(string)
		engine.SetControlConfig(!on, addr, tok)
		a.announce(i18n.T("Control API") + ": " + boolText(!on))
	case id == idMorePairing:
		on := !engine.RequirePairing()
		if engine.SetRequirePairing(on) {
			a.announce(i18n.T("Require pairing") + ": " + boolText(on) + ". " + engine.Text("setPairingLine", ""))
		}
	case id == idMorePairDevice:
		text, _ := engine.PairingHost("")
		a.info(engine.Text("pairDevice", ""), text)
	case id == idMoreForgetPairs:
		engine.ForgetPairedDevices()
		a.announce(engine.Text("pairForget", "") + ". " + i18n.T("Done"))
	case id == idMoreDlDir:
		a.prompt(i18n.T("Download folder"), engine.DownloadDir(), func(dir string) {
			done(func() error { return engine.SetDownloadDir(strings.TrimSpace(dir)) }, i18n.T("Saved"))
		})
	case id == idMoreCacheDir:
		a.prompt(i18n.T("Cache folder"), config.LoadMedia().MediaCacheDir, func(dir string) {
			done(func() error { return engine.SetMediaCacheDir(strings.TrimSpace(dir)) }, i18n.T("Saved"))
		})
	case id >= idMoreCacheSize && id < idMoreCacheSize+len(cacheSizes):
		size := cacheSizes[id-idMoreCacheSize]
		done(func() error { return engine.Caches().SetMB(size) }, i18n.T("Saved"))
	case id >= idMoreCacheAge && id < idMoreCacheAge+len(cacheAges):
		days := cacheAges[id-idMoreCacheAge]
		done(func() error { return engine.Caches().SetMaxAgeDays(days) }, i18n.T("Saved"))
	case id >= idMoreLang && id <= idMoreLang+len(i18n.Available()):
		code := ""
		if id > idMoreLang {
			code = i18n.Available()[id-idMoreLang-1].Code
		}
		_ = config.SaveLanguage(code)
		a.info(i18n.T("Language"), i18n.T("The new language shows the next time the app starts."))
	case id >= idMoreDevice && id < idMoreDevice+30:
		devs, _ := engine.AudioDevices()
		dev := ""
		if n := id - idMoreDevice - 1; n >= 0 && n < len(devs) {
			dev = devs[n].ID
		}
		done(func() error { return engine.SetAudioDevice(dev) }, i18n.T("Saved"))
	case id >= idMoreEQ && id < idMoreEQ+len(audio.EQBands())*len(eqSteps):
		n := id - idMoreEQ
		band, db := n/len(eqSteps), eqSteps[n%len(eqSteps)]
		engine.SetEQJSON(fmt.Sprintf(`{"band":{"index":%d,"gainDb":%g},"enabled":true}`, band, db))
	case id >= idMorePreamp && id < idMorePreamp+len(eqSteps):
		engine.SetEQJSON(fmt.Sprintf(`{"preampDb":%g}`, eqSteps[id-idMorePreamp]))
	case id >= idMoreTheme && id < idMoreTheme+len(themes):
		saveTheme(themes[id-idMoreTheme])
		a.applyTheme()
		procInvalidateRect.Call(a.hwnd, 0, 1)
	case id == idMoreBannerOff:
		engine.DismissRecapBanner()
		a.home()
	case id == idMoreInstall:
		a.installUpdate()
	case id == idMorePins:
		a.pinsPage()
	case id == idMoreTopAlbums:
		a.async(func() ([]row, string, error) {
			ch, err := engine.Charts("0")
			if err != nil {
				return nil, i18n.T("Top albums"), err
			}
			return albumRows(ch.Albums), i18n.T("Top albums"), nil
		})
	case id == idMoreLibAlbums, id == idMoreLibArtists, id == idMoreLibPodcasts:
		a.libraryPage(map[int]string{idMoreLibAlbums: "album", idMoreLibArtists: "artist", idMoreLibPodcasts: "podcast"}[id])
	case id == idMoreOffline:
		a.offlinePage()
	default:
		return false
	}
	return true
}

// offlineSession is what plays without a network: the offline storage page, read here (the
// engine has no client to load a page with).
func (a *app) offlineSession() {
	var rs []row
	for _, c := range engine.OfflineCollections() {
		if c.Kind == "album" || c.Kind == "playlist" {
			rs = append(rs, row{kind: c.Kind, id: c.ID, title: c.Title, meta: offlineMeta(c), art: c.Cover})
		}
	}
	ws, _ := engine.OfflineTracks("track", "")
	ts := make([]deezer.Track, len(ws))
	for i, w := range ws {
		ts[i] = engine.TrackFromWire(w)
	}
	a.showRows(append(rs, section(i18n.T("Kept offline"), trackRows(ts))...), i18n.T("Offline storage"))
}

// offlineMeta is a kept album's or playlist's line: tracks stored of all, and their size.
func offlineMeta(c engine.OfflineCollection) string {
	s := fmt.Sprintf("%d/%d", c.Fetched, c.TrackCount)
	if c.Bytes > 0 {
		s += " · " + engine.SizeText(c.Bytes)
	}
	return s
}

// switchAccount signs another account in; when that fails the account before comes back.
func (a *app) switchAccount(arl string) {
	a.setStatus(i18n.T("Loading…"))
	old := loadARL()
	go func() {
		ok := engine.Init(arl)
		if !ok && old != "" {
			engine.Init(old)
		}
		a.dispatch(func() {
			if !ok {
				a.announce(i18n.Tf("Login failed: %s", i18n.T("Deezer refused the sign-in.")))
				a.setSignedIn(true)
				return
			}
			_ = config.WriteFile("arl.txt", arl+"\n")
			a.setSignedIn(true)
			a.pinsHome, a.libRows, a.searchRows, a.unseen = nil, nil, nil, 0
			a.announce(i18n.Tf("Logged in · %s", engine.Client().Account().Name))
			a.refreshUnseen()
			a.rows = nil
			a.command(a.lastNav)
		})
	}()
}

// switchProfile signs in again as another member of the Family plan; when that fails the
// profile before comes back.
func (a *app) switchProfile(id string) {
	a.setStatus(i18n.T("Logging in…"))
	go func() {
		ok := engine.SwitchProfile(id)
		a.dispatch(func() {
			a.setSignedIn(true)
			a.pinsHome, a.libRows, a.searchRows, a.unseen = nil, nil, nil, 0
			if !ok {
				a.announce(i18n.T("Could not switch to this profile. You are still in the previous one."))
			} else if c := engine.Client(); c != nil {
				a.announce(i18n.Tf("Logged in · %s", c.Account().Name))
			}
			a.refreshUnseen()
			a.rows = nil
			a.command(a.lastNav)
		})
	}()
}

// activateMore opens Home's rows of this file (the year's banner); false for another row.
func (a *app) activateMore(r row) bool {
	if r.kind != "recapBanner" {
		return false
	}
	a.recap()
	return true
}

// greeting is Home's hello for the hour, as the other apps say it.
func greeting(now time.Time) string {
	switch h := now.Hour(); {
	case h < 12:
		return i18n.T("Good morning")
	case h < 18:
		return i18n.T("Good afternoon")
	}
	return i18n.T("Good evening")
}

// themes are the Theme choices as settings.json keeps them ("" follows Windows), shared with
// the Windows app.
var (
	themes      = []string{"", "Light", "Dark"}
	themeLabels = []string{"System default", "Light", "Dark"}
)

// loadTheme is settings.json's theme ("" follows Windows).
func loadTheme() string {
	m := readSettings()
	s, _ := m["theme"].(string)
	return s
}

// saveTheme writes the theme into settings.json, keeping the Windows app's other settings.
func saveTheme(name string) {
	m := readSettings()
	if name == "" {
		delete(m, "theme")
	} else {
		m["theme"] = name
	}
	b, _ := json.MarshalIndent(m, "", "  ")
	_ = config.WriteFile("settings.json", string(b))
}

func readSettings() map[string]any {
	m := map[string]any{}
	if dir, err := config.Dir(); err == nil {
		if b, err := os.ReadFile(filepath.Join(dir, "settings.json")); err == nil {
			_ = json.Unmarshal(b, &m)
		}
	}
	return m
}

// reducedMotion is Windows' "Show animations" turned off (SPI_GETCLIENTAREAANIMATION).
func reducedMotion() bool {
	var on int32 = 1
	procSystemInfo.Call(0x1042, 0, uintptr(unsafe.Pointer(&on)), 0)
	return on == 0
}

// refreshUnseen reads how many notifications are new, for the bell's count in the menu.
func (a *app) refreshUnseen() {
	a.background(false, func() func() {
		n, err := engine.ReadNotifications()
		return func() {
			if err == nil {
				a.unseen = n.Unseen
			}
		}
	})
}

// boolText is On or Off.
func boolText(on bool) string {
	if on {
		return i18n.T("On")
	}
	return i18n.T("Off")
}

// episodeHeard is whether the account heard episode id (its bookmark).
func episodeHeard(id string) bool {
	marks, _ := engine.EpisodeBookmarks()
	return marks[id].Heard
}

// keptOffline is whether kind:id is pinned offline (a track on its own).
func keptOffline(kind, id string) bool {
	if kind == "track" {
		ts, _ := engine.OfflineTracks("track", "")
		return slices.ContainsFunc(ts, func(t bridge.Track) bool { return t.ID == id })
	}
	return slices.ContainsFunc(engine.OfflineCollections(), func(c engine.OfflineCollection) bool { return c.Kind == kind && c.ID == id })
}

// offlineLine is the fetch running ("Fetching 3 of 10"), "" when none runs.
func offlineLine() string {
	active, jobs := engine.OfflineProgress()
	if !active {
		return ""
	}
	done, total := 0, 0
	for _, j := range jobs {
		done, total = done+j.Done, total+j.Total
	}
	return i18n.Tf("Fetching %d of %d", done, total)
}

// reopenPlaylist shows an own playlist's rows again after an edit, the selection kept; the
// page is read off the UI thread.
func (a *app) reopenPlaylist(pid string) {
	sel, title := a.selected(), a.listTitle
	a.background(false, func() func() {
		ts, _, err := engine.PlaylistPage(pid)
		return func() {
			if err != nil {
				a.announce(err.Error())
				return
			}
			if a.ownPlaylist() != pid { // left it meanwhile
				return
			}
			a.rows = trackRows(ts)
			a.listKey, a.listTitle = "playlist:"+pid, title
			a.fill(a.topRow(), min(sel, len(a.rows)-1))
		}
	})
}

// trackInfo shows a track's details as a page.
func (a *app) trackInfo(id string) {
	a.async(func() ([]row, string, error) {
		t, err := engine.TrackDetails(id)
		if err != nil {
			return nil, i18n.T("Track details"), err
		}
		var rs []row
		line := func(label, value string) {
			if value != "" && value != "0" {
				rs = append(rs, row{kind: "hint", title: label, meta: value})
			}
		}
		for _, ar := range t.Artists {
			line(i18n.T("Artist"), ar.Name)
		}
		line(i18n.T("Album"), t.Album.Title)
		line(i18n.T("Track number"), fmt.Sprint(t.TrackNumber))
		line(i18n.T("Length"), times(t.DurationMS, t.DurationMS))
		line(i18n.T("Release date"), t.ReleaseDate)
		if t.BPM > 0 {
			line("BPM", fmt.Sprintf("%.0f", t.BPM))
		}
		line("ISRC", t.ISRC)
		line("©", t.Copyright)
		// The engine's lines: the loudness and what ReplayGain does to it, the player's volume.
		for _, l := range []string{t.LoudnessLine, t.VolumeLine} {
			if l != "" {
				rs = append(rs, row{kind: "hint", title: l})
			}
		}
		var credits []row
		for _, c := range t.Contributors {
			credits = append(credits, row{kind: "hint", title: c.RoleKey, meta: strings.Join(c.Names, ", ")})
		}
		return append(rs, section(i18n.T("Credits"), credits)...), t.Title, nil
	})
}

// pinsPage lists what the account pinned to Home.
func (a *app) pinsPage() {
	a.async(func() ([]row, string, error) {
		pins, err := engine.Pinned()
		a.dispatch(func() { a.pinsHome = pins })
		return pinRows(pins), i18n.T("Pinned"), err
	})
}

// pinRows are pinned items as the rows that open them.
func pinRows(pins []deezer.SearchHistoryItem) []row {
	var rs []row
	for _, p := range pins {
		k := strings.ToLower(p.Type)
		switch k {
		case "album", "playlist", "artist", "podcast":
			rs = append(rs, row{kind: k, id: p.ID, title: p.Title, meta: p.Subtitle, art: p.Picture})
		case "track":
			rs = append(rs, trackRow(deezer.Track{ID: p.ID, Name: p.Title, ArtworkURL: p.Picture}))
		}
	}
	return rs
}

// libraryPage lists the favorite albums, artists or podcasts; the filter and sort apply.
func (a *app) libraryPage(kind string) {
	title := map[string]string{"album": "Albums", "artist": "Artists", "podcast": "Podcasts"}[kind]
	a.asyncList("library:"+kind, func() ([]row, string, error) {
		li, err := engine.Library(kind)
		rs := albumRows(li.Albums)
		rs = append(rs, artistRows(li.Artists, "")...)
		for _, p := range li.Podcasts {
			rs = append(rs, row{kind: "podcast", id: p.ID, title: p.Name, meta: fmt.Sprint(p.EpisodeCount), art: p.ArtworkURL})
		}
		a.dispatch(func() { a.libRows = rs })
		return rs, i18n.T(title), err
	})
}

// offlinePage lists what is kept offline, with how much of each is stored.
func (a *app) offlinePage() {
	a.async(func() ([]row, string, error) {
		var rs []row
		for _, c := range engine.OfflineCollections() {
			if c.Kind == "album" || c.Kind == "playlist" {
				rs = append(rs, row{kind: c.Kind, id: c.ID, title: c.Title, meta: offlineMeta(c), art: c.Cover})
			}
		}
		ws, _ := engine.OfflineTracks("track", "")
		ts := make([]deezer.Track, len(ws))
		for i, w := range ws {
			ts[i] = engine.TrackFromWire(w)
		}
		rs = append(rs, section(i18n.T("Kept offline"), trackRows(ts))...)
		title := i18n.T("Offline storage")
		if line := offlineLine(); line != "" {
			title += " · " + line
		}
		return rs, title, nil
	})
}

// showSearchKind shows the last search's rows of one kind (or all).
func (a *app) showSearchKind() {
	rs := a.searchRows
	if k := moreKinds[a.searchKind]; k != "" {
		rs = slices.DeleteFunc(slices.Clone(rs), func(r row) bool {
			kind := r.kind
			if kind == "queued" {
				kind = "track"
			}
			return kind != k
		})
	}
	a.rows = rs
	a.fill(0, -1)
}

// elsewhereID is the track another player of the account plays while this one does not.
func (a *app) elsewhereID() string {
	var e struct {
		Track *struct {
			ID string `json:"id"`
		} `json:"track"`
		UntilMS int64 `json:"untilMs"`
	}
	_ = json.Unmarshal([]byte(engine.ElsewhereJSON()), &e)
	if e.Track == nil || e.UntilMS < time.Now().UnixMilli() || audio.State(engine.State()) == audio.Playing {
		return ""
	}
	return e.Track.ID
}

// takeOver plays here what another player of the account plays, its queue where it stands.
func (a *app) takeOver() {
	id := a.elsewhereID()
	if id == "" {
		return
	}
	a.background(false, func() func() {
		var r struct {
			Tracks     []bridge.Track `json:"tracks"`
			Index      int            `json:"index"`
			PositionMS int64          `json:"positionMs"`
		}
		js := engine.TakeOverJSON(id)
		if js == "" || json.Unmarshal([]byte(js), &r) != nil || r.Index < 0 || r.Index >= len(r.Tracks) {
			return func() { a.announce(i18n.T("Not available right now.")) }
		}
		ts := make([]deezer.Track, len(r.Tracks))
		for i, w := range r.Tracks {
			ts[i] = engine.TrackFromWire(w)
		}
		engine.QueueSetTracks(ts)
		engine.QueueSetIndex(r.Index)
		res := engine.Play(ts[r.Index].ID, ts[r.Index].DurationMS)
		if res == engine.PlayStarted && r.PositionMS > 0 {
			engine.Seek(r.PositionMS)
		}
		return func() { a.refreshPlayer() }
	})
}

// showQR opens the web remote's QR code in the system's picture viewer.
func (a *app) showQR() {
	png := engine.WebRemoteQRPNG()
	if png == nil {
		return
	}
	p := filepath.Join(os.TempDir(), "PurpleDisc-web-remote.png")
	if err := os.WriteFile(p, png, 0o600); err != nil {
		a.announce(err.Error())
		return
	}
	verb, _ := syscall.UTF16PtrFromString("open")
	file, _ := syscall.UTF16PtrFromString(p)
	procShellExecute.Call(a.hwnd, uintptr(unsafe.Pointer(verb)), uintptr(unsafe.Pointer(file)), 0, 0, 1)
}

// installUpdate downloads the release's installer, checks its SHA-256 and starts it; the
// installer closes this app.
func (a *app) installUpdate() {
	info := a.release
	if !a.confirm(i18n.T("Install update"), i18n.Tf("Update available: v%s", info.Latest)) {
		return
	}
	a.background(false, func() func() {
		p := filepath.Join(os.TempDir(), filepath.Base("PurpleDisc-"+info.Latest+"-windows-x64.exe"))
		err := update.Download(info.Installer, info.InstallerSHA256, p)
		if err == nil {
			err = exec.Command(p, "-y").Start()
		}
		return func() {
			if err != nil {
				a.announce(err.Error())
			}
		}
	})
}
