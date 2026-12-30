//go:build windows

package main

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"syscall"
	"unicode"
	"unsafe"

	"github.com/Scharkenberg/PurpleDisc/v4/internal/audio"
	"github.com/Scharkenberg/PurpleDisc/v4/internal/engine"
	"github.com/Scharkenberg/PurpleDisc/v4/internal/i18n"
)

// translated returns the menu titles' and each button's texts in the current language.
func translated() [][]string {
	out := make([][]string, 0, len(menuKeys)+len(buttons))
	for _, k := range menuKeys {
		out = append(out, []string{i18n.T(k)})
	}
	for _, b := range buttons {
		var texts []string
		for _, k := range b.keys {
			texts = append(texts, i18n.T(k))
		}
		out = append(out, texts)
	}
	return out
}

// mnemonics marks in each entry a letter that every text of the entry contains and no
// other entry took (never Han, which is typed through an IME). Entries with the fewest
// such letters choose first, each its earliest free one; an entry left without one keeps
// its texts unmarked.
func mnemonics(entries [][]string) [][]string {
	letters := func(texts []string) []rune {
		var cs []rune
		for _, r := range texts[0] {
			c := unicode.ToLower(r)
			inAll := unicode.IsLetter(r) && !unicode.Is(unicode.Han, r) && !slices.Contains(cs, c)
			for _, t := range texts[1:] {
				inAll = inAll && strings.ContainsRune(strings.ToLower(t), c)
			}
			if inAll {
				cs = append(cs, c)
			}
		}
		return cs
	}
	order := make([]int, len(entries))
	for i := range order {
		order[i] = i
	}
	slices.SortStableFunc(order, func(i, j int) int { return len(letters(entries[i])) - len(letters(entries[j])) })
	used := map[rune]bool{}
	out := slices.Clone(entries)
	for _, i := range order {
		texts := entries[i]
		for _, c := range letters(texts) {
			if used[c] {
				continue
			}
			used[c] = true
			out[i] = make([]string, len(texts))
			for j, t := range texts {
				k := strings.IndexFunc(t, func(x rune) bool { return unicode.ToLower(x) == c })
				out[i][j] = t[:k] + "&" + t[k:]
			}
			break
		}
	}
	return out
}

// menuIndex is the menu title whose mnemonic is ch, -1 for none.
func menuIndex(titles []string, ch rune) int {
	for i, t := range titles {
		if k := strings.IndexRune(t, '&'); k >= 0 {
			if r := []rune(t[k+1:]); len(r) > 0 && unicode.ToLower(r[0]) == unicode.ToLower(ch) {
				return i
			}
		}
	}
	return -1
}

// menuText draws (or with DT_CALCRECT measures) menu bar title i on dc, or on the
// window's when dc is 0.
func (a *app) menuText(dc uintptr, i int, r rect, flags uintptr) rect {
	own := dc == 0
	if own {
		dc, _, _ = procGetDC.Call(a.hwnd)
		defer procReleaseDC.Call(a.hwnd, dc)
	}
	old, _, _ := procSelectObject.Call(dc, a.font)
	procSetBkMode.Call(dc, 1) // TRANSPARENT
	procSetTextColor.Call(dc, a.menuColors()[2])
	p, _ := syscall.UTF16PtrFromString(a.menuTitles[i])
	procDrawText.Call(dc, uintptr(unsafe.Pointer(p)), ^uintptr(0), uintptr(unsafe.Pointer(&r)), flags)
	procSelectObject.Call(dc, old)
	return r
}

// appendItem adds an item to a menu. Outside high contrast it is drawn here in the UI font
// (drawMenuItem); its text is set on the item as well, where screen readers read it.
func (a *app) appendItem(menu, flags, id uintptr, label string) {
	p, _ := syscall.UTF16PtrFromString(label)
	if a.highContrast || menu == a.menuBar {
		procAppendMenu.Call(menu, flags, id, uintptr(unsafe.Pointer(p)))
		return
	}
	a.menuItems = append(a.menuItems, label)
	a.menuSubs = append(a.menuSubs, flags&mfPopup != 0)
	procAppendMenu.Call(menu, flags|0x100, id, uintptr(menuItemBase+len(a.menuItems)-1)) // MF_OWNERDRAW
	n, _, _ := procGetMenuCount.Call(menu)
	mi := menuItemInfo{Size: uint32(unsafe.Sizeof(menuItemInfo{})), Mask: 0x40, TypeData: uintptr(unsafe.Pointer(p))} // MIIM_STRING
	procSetMenuItemInfo.Call(menu, n-1, 1, uintptr(unsafe.Pointer(&mi)))
}

func check(on bool) uintptr {
	if on {
		return mfChecked
	}
	return 0
}

// fillMenu fills a menu bar menu as it opens, so its checks show the engine's state.
func (a *app) fillMenu(menu uintptr) {
	if menu != a.menuPlayback && menu != a.menuGo && menu != a.menuApp {
		return
	}
	for n, _, _ := procGetMenuCount.Call(menu); int32(n) > 0; n-- {
		procDeleteMenu.Call(menu, 0, mfByPosition) // also destroys a submenu
	}
	a.menuItems, a.menuSubs = nil, nil // one menu is open at a time
	sep := func() { procAppendMenu.Call(menu, mfSeparator, 0, 0) }
	sub := func(label string) uintptr {
		m, _, _ := procCreatePopupMenu.Call()
		a.appendItem(menu, mfPopup, m, label)
		return m
	}
	signedIn := engine.Client() != nil
	needs := func(on bool) uintptr {
		if on {
			return 0
		}
		return mfGrayed
	}
	switch menu {
	case a.menuPlayback:
		play := "Play"
		if p := engine.Player(); p != nil && p.State() == audio.Playing {
			play = "Pause"
		}
		a.appendItem(menu, needs(signedIn), idPlayPause, i18n.T(play))
		a.appendItem(menu, needs(signedIn), idStop, i18n.T("Stop"))
		a.appendItem(menu, needs(signedIn), idPrev, i18n.T("Previous")+"\tCtrl+←")
		a.appendItem(menu, needs(signedIn), idNext, i18n.T("Next track")+"\tCtrl+→")
		// The heart likes the playing track, or the song a station plays now; the station's own
		// favorite is its item beside it.
		key, like := a.nowKey(), "Like the playing track"
		if key != "" && a.favs[key] {
			like = "Unlike"
		}
		a.appendItem(menu, needs(signedIn && key != ""), idLikeNow, i18n.T(like)+"\tCtrl+L")
		if a.nowTrack.Live {
			fav := "Add to favorites"
			if a.favs[engine.ItemKey("live", a.nowTrack.ID)] {
				fav = "Remove from favorites"
			}
			a.appendItem(menu, needs(signedIn), idStationFav, i18n.T(fav))
		}
		sep()
		s := sub(i18n.T("Sleep timer"))
		for i, mins := range presets {
			label := i18n.Tf("%d min", mins)
			switch mins {
			case 0:
				label = i18n.T("off")
			case -1:
				label = i18n.T("End of track")
			}
			a.appendItem(s, 0, uintptr(idSleep+i), label)
		}
		sep()
		a.appendItem(menu, check(engine.Shuffle())|needs(engine.NowRefusal(engine.ActShuffle) == ""), idShuffle, i18n.T("Shuffle"))
		r := sub(i18n.T("Repeat"))
		for i, mode := range []string{"off", "all", "one"} {
			a.appendItem(r, check(engine.Repeat() == mode)|needs(engine.NowRefusal(engine.ActRepeat) == ""), uintptr(idRepeat+i), i18n.T(mode))
		}
		cf := sub(i18n.T("Crossfade"))
		for i, ms := range fades {
			label := i18n.T("off")
			if ms > 0 {
				label = i18n.Tf("%d s", ms/1000)
			}
			a.appendItem(cf, check(engine.CrossfadeMS() == ms), uintptr(idCrossfade+i), label)
		}
		as := sub(i18n.T("After a track from search"))
		for i, label := range []string{"The next results", "Nothing", "Radio from that track"} {
			a.appendItem(as, check(engine.AfterSearch() == afterModes[i]), uintptr(idAfterSearch+i), i18n.T(label))
		}
		sp := sub(i18n.T("Episode speed"))
		for i, s := range speeds {
			a.appendItem(sp, check(engine.PlaybackSpeed() == s), uintptr(idSpeed+i), fmt.Sprintf("%g×", s))
		}
		sep()
		q := sub(i18n.T("Audio quality"))
		// What plays now, in full, above the setting (which a track or a station may not reach).
		if d := engine.Details(); d.Label != "" {
			a.appendFormatLines(q, d)
		}
		for i, label := range qualities {
			a.appendItem(q, check(engine.Quality() == i), uintptr(idQuality+i), i18n.T(label))
		}
		a.appendItem(menu, check(engine.Gapless()), idGapless, i18n.T("Gapless"))
		a.appendItem(menu, check(engine.ReplayGain()), idReplayGain, i18n.T("ReplayGain"))
		a.appendItem(menu, mfGrayed, 0, engine.Text("setReplayGainLine", "")) // what it does, as every app says it
		a.appendItem(menu, check(engine.Autoplay()), idAutoplay, engine.Text("setAutoplay", ""))
		a.appendItem(menu, mfGrayed, 0, engine.Text("setAutoplayLine", ""))
		eq, ok := engine.EQ()
		a.appendItem(menu, check(eq.Mono)|needs(ok), idMono, i18n.T("Mono downmix"))
		a.appendItem(menu, check(eq.Enabled)|needs(ok), idEqualizer, i18n.T("Equalizer"))
		ps := sub(i18n.T("EQ preset"))
		for i, name := range audio.EQPresetNames {
			a.appendItem(ps, check(eq.Enabled && eq.Preset == name)|needs(ok), uintptr(idPreset+i), engine.EQPresetLabel(name))
		}
	case a.menuGo:
		a.appendItem(menu, needs(len(a.history) > 0), idBack, i18n.T("Back")+"\tAlt+←")
		sep()
		for _, id := range append(navIDs[:len(navIDs):len(navIDs)], idQueue, idLyrics) {
			label := strings.ReplaceAll(a.labels[id][0], "&", "")
			ok := signedIn
			if id == idLyrics {
				label += "\tCtrl+Shift+L"
				ok = ok && engine.NowRefusal(engine.ActLyrics) == ""
			}
			a.appendItem(menu, needs(ok), uintptr(id), label)
		}
		sep()
		a.appendItem(menu, 0, idFind, i18n.T("Search")+"\tCtrl+F")
	case a.menuApp:
		if a.release.HasUpdate {
			a.appendItem(menu, 0, idUpdate, i18n.Tf("Update available: v%s", a.release.Latest))
			sep()
		}
		a.appendItem(menu, needs(signedIn), idNewPlaylist, i18n.T("New playlist"))
		a.appendItem(menu, needs(signedIn), idConnect, i18n.T("Connect to a device"))
		enabled, _ := engine.WebRemoteInfo()["enabled"].(bool)
		a.appendItem(menu, check(enabled)|needs(signedIn), idRemote, i18n.T("Web remote"))
		if enabled {
			a.appendItem(menu, needs(signedIn), idRemoteInfo, i18n.T("Show web remote address"))
		}
		a.appendItem(menu, check(engine.OfflineMode()), idOfflineMode, i18n.T("Offline"))
		if activeDownload() != 0 {
			a.appendItem(menu, 0, idCancelDownload, i18n.T("Cancel download"))
		}
		sep()
		label := "Sign out"
		if !signedIn {
			label = "Sign in"
		}
		a.appendItem(menu, 0, idSignOut, i18n.T(label))
	}
	a.appendListening(menu, sub, needs, signedIn)
}

var qualities = []string{"Normal (MP3 128)", "High (MP3 320)", "HiFi (FLAC)"}

// appendFavorite offers Add to or Remove from favorites for a row that has a heart.
func (a *app) appendFavorite(menu uintptr, r row) {
	if k := a.favoriteKey(r); k != "" {
		label := "Add to favorites"
		if a.favs[k] {
			label = "Remove from favorites"
		}
		a.appendItem(menu, 0, idFavorite, i18n.T(label))
	}
}

// contextMenu offers the selected row's actions, at the pointer or, from the keyboard, at the row.
func (a *app) contextMenu(lp uintptr) {
	pt := point{int32(int16(lp & 0xffff)), int32(int16(lp >> 16))}
	if uint32(lp) == 0xffffffff {
		r := rect{} // Left 0: LVIR_BOUNDS
		procSendMessage.Call(a.list, lvmGetItemRect, uintptr(max(a.selected(), 0)), uintptr(unsafe.Pointer(&r)))
		pt = point{r.Left + 16, r.Bottom}
		procClientToScreen.Call(a.list, uintptr(unsafe.Pointer(&pt)))
	} else {
		c := pt
		procScreenToClient.Call(a.list, uintptr(unsafe.Pointer(&c)))
		hit := lvHitTest{Pt: c}
		if i, _, _ := procSendMessage.Call(a.list, lvmHitTest, 0, uintptr(unsafe.Pointer(&hit))); int32(i) >= 0 {
			a.selectRow(int(int32(i)))
		}
	}
	i := a.selected()
	if i < 0 || i >= len(a.rows) || engine.Client() == nil {
		return
	}
	r := a.rows[i]
	a.menuItems, a.menuSubs = nil, nil
	menu, _, _ := procCreatePopupMenu.Call()
	sep := func() { procAppendMenu.Call(menu, mfSeparator, 0, 0) }
	// What a row can do is the engine's, by the kind it gave the row: a queued station is a
	// station.
	kind, _ := item(r)
	can := func(action string) bool { return engine.Refusal(kind, action) == "" }
	switch r.kind {
	case "track", "queued":
		a.appendItem(menu, 0, idPlay, i18n.T("Play"))
		if can(engine.ActQueue) {
			a.appendItem(menu, 0, idPlayNext, i18n.T("Play next"))
			a.appendItem(menu, 0, idAddQueue, i18n.T("Add to queue"))
		}
		if can(engine.ActPlaylist) {
			a.appendItem(menu, 0, idLibrary, i18n.T("Add to playlist"))
		}
		sep()
		if can(engine.ActLike) {
			like := "Like"
			if a.favs[engine.ItemKey(kind, r.track.ID)] {
				like = "Unlike"
			}
			a.appendItem(menu, 0, idLike, i18n.T(like))
		} else {
			a.appendFavorite(menu, r) // a station's heart is its favorite
		}
		sep()
		if can(engine.ActDownload) {
			a.appendItem(menu, 0, idDownload, i18n.T("Download"))
		}
		if can(engine.ActOffline) {
			a.appendItem(menu, 0, idPin, i18n.T("Keep offline"))
		}
		sep()
		if len(r.track.Artists) > 0 && r.track.Artists[0].ID != "" {
			a.appendItem(menu, 0, idGoArtist, i18n.T("Go to artist"))
		}
		if r.track.AlbumID != "" && a.listKey != "album:"+r.track.AlbumID {
			a.appendItem(menu, 0, idGoAlbum, i18n.T("Go to album"))
		}
		a.appendItem(menu, 0, idCopyLink, i18n.T("Copy link"))
	case "album", "playlist":
		a.appendItem(menu, 0, idOpen, i18n.T("Open"))
		a.appendItem(menu, 0, idPlayNext, i18n.T("Play next"))
		a.appendItem(menu, 0, idAddQueue, i18n.T("Add to queue"))
		a.appendItem(menu, 0, idLibrary, i18n.T("Add to playlist"))
		a.appendFavorite(menu, r)
		sep()
		a.appendItem(menu, 0, idDownload, i18n.T("Download"))
		a.appendItem(menu, 0, idPin, i18n.T("Keep offline"))
		sep()
		a.appendItem(menu, 0, idCopyLink, i18n.T("Copy link"))
	case "episode":
		a.appendItem(menu, 0, idPlay, i18n.T("Play"))
		a.appendItem(menu, 0, idCopyLink, i18n.T("Copy link"))
	case "station":
		a.appendItem(menu, 0, idPlay, i18n.T("Play"))
		a.appendFavorite(menu, r)
		sep()
		a.appendItem(menu, 0, idCopyLink, i18n.T("Copy link"))
	case "group":
	case "header", "lyric", "lyricLatin", "retryLyrics", "hint", "month", "note", "cluster", "concert", "bio", "newGroup", "joinGroup", "versions":
		procDestroyMenu.Call(menu)
		return
	default:
		a.appendItem(menu, 0, idOpen, i18n.T("Open"))
		a.appendFavorite(menu, r)
		if k, _ := item(r); k != "" {
			sep()
			a.appendItem(menu, 0, idCopyLink, i18n.T("Copy link"))
		}
	}
	a.appendRowDiscover(menu, r)
	a.appendRowMore(menu, r)
	if a.listKey != "" { // the list's order, here as in Go › Sort
		sep()
		s, _, _ := procCreatePopupMenu.Call()
		a.appendItem(menu, mfPopup, s, i18n.T("Sort"))
		for i, key := range engine.ListSorts {
			a.appendItem(s, check(a.sortKey == key), uintptr(idSort+i), i18n.T(sortLabels[i]))
		}
	}
	if on := engine.LikedOn(r.track.AddedAt); on != "" && a.listKey == engine.ListLiked { // when, quietly
		sep()
		a.appendItem(menu, mfGrayed, 0, on)
	}
	picked, _, _ := procTrackPopupMenu.Call(menu, tpmReturnCommand, uintptr(pt.X), uintptr(pt.Y), 0, a.hwnd, 0)
	procDestroyMenu.Call(menu)
	if picked != 0 {
		a.command(int(picked))
	}
}

// formatMenu opens under the track line: the stream as it plays ("MP3 · 320 kbps", what its
// decoder found, LIVE or a preview), then the quality setting to change. Also in Playback ›
// Audio quality.
func (a *app) formatMenu() {
	d := engine.Details()
	if d.Label == "" {
		return
	}
	menu, _, _ := procCreatePopupMenu.Call()
	a.appendFormatLines(menu, d)
	for i, label := range qualities {
		a.appendItem(menu, check(engine.Quality() == i), uintptr(idQuality+i), i18n.T(label))
	}
	var r rect
	procGetWindowRect.Call(a.trackLabel, uintptr(unsafe.Pointer(&r)))
	picked, _, _ := procTrackPopupMenu.Call(menu, tpmReturnCommand, uintptr(r.Left), uintptr(r.Bottom), 0, a.hwnd, 0)
	procDestroyMenu.Call(menu)
	if picked != 0 {
		a.command(int(picked))
	}
}

// appendFormatLines adds the stream's details as disabled lines, then a separator.
func (a *app) appendFormatLines(menu uintptr, d engine.FormatDetails) {
	a.appendItem(menu, mfGrayed, 0, i18n.Tf("Playing: %s", d.Label))
	var parts []string
	if d.Detail != "" {
		parts = append(parts, d.Detail)
	}
	if d.Preview {
		parts = append(parts, i18n.T("preview"))
	}
	if d.Output != "" {
		word := "Shared" // the engine says exclusive or shared
		if d.Output == "exclusive" {
			word = "Exclusive"
		}
		parts = append(parts, i18n.T(word))
	}
	if len(parts) > 0 {
		a.appendItem(menu, mfGrayed, 0, strings.Join(parts, " · "))
	}
	procAppendMenu.Call(menu, mfSeparator, 0, 0)
}

func (a *app) command(id int) {
	if a.listeningCommand(id) {
		return
	}
	switch {
	case id == idTrack:
		a.formatMenu()
		return
	case id >= idQuality && id < idQuality+len(qualities):
		engine.SetQuality(id - idQuality)
		a.announce(i18n.T("Audio quality") + ": " + i18n.T(qualities[engine.Quality()]))
		return
	case id >= idRepeat && id < idRepeat+3:
		engine.SetRepeat(id - idRepeat)
		a.announce(i18n.Tf("Repeat: %s", i18n.T(engine.Repeat())))
		return
	case id >= idCrossfade && id < idCrossfade+len(fades):
		engine.SetCrossfadeMS(fades[id-idCrossfade])
		return
	case id >= idAfterSearch && id < idAfterSearch+len(afterModes):
		engine.SetAfterSearch(afterModes[id-idAfterSearch])
		return
	case id >= idSpeed && id < idSpeed+len(speeds):
		engine.SetPlaybackSpeed(speeds[id-idSpeed])
		return
	case id >= idPreset && id < idPreset+len(audio.EQPresetNames):
		b, _ := json.Marshal(map[string]any{"enabled": true, "preset": audio.EQPresetNames[id-idPreset]})
		engine.SetEQJSON(string(b))
		return
	case id >= idSleep && id < idSleep+len(presets):
		a.sleep(presets[id-idSleep])
		return
	}
	switch id {
	case idSearchGo:
		a.search()
		return
	case idFind, idFilterList:
		a.focusSearch()
		procSendMessage.Call(a.edit, 0x00b1, 0, ^uintptr(0)) // EM_SETSEL: all
		return
	case idBack:
		a.back()
		return
	case idUpdate:
		a.openURL(a.release.URL)
		return
	case idGapless:
		engine.SetGapless(!engine.Gapless())
		return
	case idReplayGain:
		engine.SetReplayGain(!engine.ReplayGain())
		return
	case idAutoplay:
		engine.SetAutoplay(!engine.Autoplay())
		return
	case idShuffle:
		on := !engine.Shuffle()
		a.background(false, func() func() { // routed: waits for the device
			engine.SetShuffle(on)
			return func() {
				if engine.Shuffle() {
					a.announce(i18n.T("Shuffle on"))
				} else {
					a.announce(i18n.T("Shuffle off"))
				}
			}
		})
		return
	case idMono, idEqualizer:
		eq, _ := engine.EQ()
		if id == idMono {
			engine.SetEQJSON(fmt.Sprintf(`{"mono":%t}`, !eq.Mono))
		} else {
			engine.SetEQJSON(fmt.Sprintf(`{"enabled":%t}`, !eq.Enabled))
		}
		return
	case idOfflineMode:
		engine.SetOfflineMode(!engine.OfflineMode())
		a.announce(i18n.Tf("Offline mode: %s", onOff(engine.OfflineMode())))
		return
	case idSignOut:
		a.signInOrOut()
		return
	}
	if a.signedOut() {
		return
	}
	switch id {
	case idHome, idLiked, idPlaylists, idFlow, idCharts, idPodcasts, idRadio, idRecent:
		a.lastNav = id
		switch id {
		case idHome:
			a.home()
		case idLiked:
			a.likedPage()
		case idPlaylists:
			a.playlists()
		case idFlow:
			a.flow("")
		case idCharts:
			a.charts("0", i18n.T("Charts"))
		case idPodcasts:
			a.podcasts()
		case idRadio:
			a.radio()
		default:
			a.recent()
		}
	case idNewPlaylist:
		a.newPlaylist()
	case idLibrary:
		a.choosePlaylistForTrack()
	case idQueue:
		a.showQueue()
	case idAddQueue, idPlayNext:
		a.enqueueSelected(id == idPlayNext)
	case idLike:
		a.likeSelected()
	case idFavorite:
		a.favoriteSelected()
	case idLikeNow:
		a.likeNow()
	case idStationFav:
		a.toggleFavorite("livestream", a.nowTrack.ID, a.nowTrack.Name)
	case idCopyLink:
		a.copyLink()
	case idPlay, idOpen:
		a.activateSelected()
	case idGoAlbum, idGoArtist:
		if i := a.selected(); i >= 0 && i < len(a.rows) {
			t := a.rows[i].track
			if id == idGoAlbum {
				a.activate(row{kind: "album", id: t.AlbumID, title: t.AlbumName}, -1)
			} else if len(t.Artists) > 0 {
				a.activate(row{kind: "artist", id: t.Artists[0].ID, title: t.Artists[0].Name}, -1)
			}
		}
	case idPrev, idNext:
		if a.episodeMode {
			if p := engine.Player(); id == idPrev && p != nil && p.PositionMS() >= 3000 {
				a.background(false, func() func() { engine.Seek(0); return nil })
			} else if id == idPrev {
				a.skip(-1)
			} else {
				a.skip(1)
			}
			return
		}
		a.background(false, func() func() {
			if id == idNext {
				engine.Next()
			} else {
				engine.Previous()
			}
			return nil
		})
		a.setTick(500)
	case idPlayPause:
		// The engine's state and toggle: a Connect device's when routed, off the window thread.
		switch audio.State(engine.State()) {
		case audio.Playing, audio.Paused, audio.Loading:
			a.background(false, func() func() { engine.TogglePause(); return nil })
			a.setTick(500)
		default: // nothing loaded: a restored row, the selected row when it plays, else the queue's current track
			if i := a.selected(); engine.QueueResumeMS() > 0 {
				a.playQueued(engine.QueueIndex())
			} else if i >= 0 && i < len(a.rows) && slices.Contains([]string{"track", "queued", "episode"}, a.rows[i].kind) {
				a.activateSelected()
			} else if i := engine.QueueIndex(); i >= 0 {
				a.playQueued(i) // a station as a station
			}
		}
	case idStop:
		a.background(false, func() func() {
			engine.Stop()
			return func() {
				a.announce(i18n.T("Stopped"))
				a.refreshPlayer()
			}
		})
	case idLyrics:
		a.loadLyrics(true)
	case idDownload:
		a.download()
	case idCancelDownload:
		engine.CancelDownload(activeDownload())
	case idPin:
		a.pin()
	case idConnect:
		a.connect()
	case idRemote:
		a.remote()
	case idRemoteInfo:
		a.remoteInfo()
	}
}

// menuItemBase marks a menu item's data as an index into a.menuItems; below it is a
// menu bar title's index.
const menuItemBase = 1000

// menuColors are the menus' background, highlight, text and disabled text.
func (a *app) menuColors() [4]uintptr {
	if a.dark {
		return [4]uintptr{0x2b2b2b, 0x404040, 0xf0f0f0, 0x7a7a7a}
	}
	return [4]uintptr{0xf9f9f9, 0xe5e5e5, 0x1a1a1a, 0x9a9a9a}
}

// menuLabel splits item i into its text and its shortcut (after a tab).
func (a *app) menuLabel(i uintptr) (string, string) {
	if i < menuItemBase || int(i-menuItemBase) >= len(a.menuItems) {
		return "", ""
	}
	text, keys, _ := strings.Cut(a.menuItems[i-menuItemBase], "\t")
	return text, keys
}

// textWidth is s's width in the UI font.
func (a *app) textWidth(s string) int32 {
	if s == "" {
		return 0
	}
	dc, _, _ := procGetDC.Call(a.hwnd)
	old, _, _ := procSelectObject.Call(dc, a.font)
	p, _ := syscall.UTF16PtrFromString(s)
	var r rect
	procDrawText.Call(dc, uintptr(unsafe.Pointer(p)), ^uintptr(0), uintptr(unsafe.Pointer(&r)), 0x420) // DT_CALCRECT | DT_SINGLELINE
	procSelectObject.Call(dc, old)
	procReleaseDC.Call(a.hwnd, dc)
	return r.Right
}

// measureMenuItem sizes an item: a gutter for its check, its text, its shortcut, room for
// a submenu's arrow.
func (a *app) measureMenuItem(m *measureItem) {
	text, keys := a.menuLabel(m.ItemData)
	gutter, gap := int32(28*a.scale), int32(24*a.scale)
	w := gutter + a.textWidth(text) + gap
	if keys != "" {
		w += a.textWidth(keys) + gap
	}
	m.ItemWidth, m.ItemHeight = uint32(w), uint32(a.textH+int(10*a.scale))
}

// drawMenuItem draws an item in the UI font: highlighted when selected, grey when
// disabled, a check in the gutter, the shortcut at the right.
func (a *app) drawMenuItem(d *drawItem) {
	text, keys := a.menuLabel(d.ItemData)
	c := a.menuColors()
	back, fore := c[0], c[2]
	if d.ItemState&0x1 != 0 { // ODS_SELECTED
		back = c[1]
	}
	if d.ItemState&(0x2|0x4) != 0 { // ODS_GRAYED, ODS_DISABLED
		fore = c[3]
	}
	brush, _, _ := procCreateBrush.Call(back)
	procFillRect.Call(d.DC, uintptr(unsafe.Pointer(&d.Rect)), brush)
	procDeleteObject.Call(brush)
	procSetBkMode.Call(d.DC, 1)
	procSetTextColor.Call(d.DC, fore)
	gutter, gap := int32(28*a.scale), int32(24*a.scale)
	if d.ItemState&0x8 != 0 { // ODS_CHECKED
		old, _, _ := procSelectObject.Call(d.DC, a.iconFont)
		mark, _ := syscall.UTF16PtrFromString("") // CheckMark
		r := rect{d.Rect.Left, d.Rect.Top, d.Rect.Left + gutter, d.Rect.Bottom}
		procDrawText.Call(d.DC, uintptr(unsafe.Pointer(mark)), 1, uintptr(unsafe.Pointer(&r)), 0x25)
		procSelectObject.Call(d.DC, old)
	}
	old, _, _ := procSelectObject.Call(d.DC, a.font)
	flags := uintptr(0x824) // DT_VCENTER | DT_SINGLELINE | DT_NOPREFIX: items have no mnemonics, so an & is shown
	r := rect{d.Rect.Left + gutter, d.Rect.Top, d.Rect.Right - gap, d.Rect.Bottom}
	p, _ := syscall.UTF16PtrFromString(text)
	procDrawText.Call(d.DC, uintptr(unsafe.Pointer(p)), ^uintptr(0), uintptr(unsafe.Pointer(&r)), flags)
	if keys != "" {
		k, _ := syscall.UTF16PtrFromString(keys)
		procDrawText.Call(d.DC, uintptr(unsafe.Pointer(k)), ^uintptr(0), uintptr(unsafe.Pointer(&r)), flags|0x2) // DT_RIGHT
	}
	procSelectObject.Call(d.DC, old)
	if i := int(d.ItemData - menuItemBase); i < len(a.menuSubs) && a.menuSubs[i] {
		// A submenu's arrow in the item's color; Windows would draw its own after this,
		// in its dark default, so the strip is clipped from it.
		arrow := rect{d.Rect.Right - gap, d.Rect.Top, d.Rect.Right, d.Rect.Bottom}
		procSelectObject.Call(d.DC, a.font)
		chevron, _ := syscall.UTF16PtrFromString("›")
		procDrawText.Call(d.DC, uintptr(unsafe.Pointer(chevron)), 1, uintptr(unsafe.Pointer(&arrow)), 0x25) // DT_CENTER | DT_VCENTER | DT_SINGLELINE
		procSelectObject.Call(d.DC, old)
		procExcludeClipRect.Call(d.DC, uintptr(arrow.Left), uintptr(arrow.Top), uintptr(arrow.Right), uintptr(arrow.Bottom))
	}
}
