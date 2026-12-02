package ui

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/Scharkenberg/PurpleDisc/v4/internal/audio"
	"github.com/Scharkenberg/PurpleDisc/v4/internal/deezer"
	"github.com/Scharkenberg/PurpleDisc/v4/internal/engine"
	"github.com/Scharkenberg/PurpleDisc/v4/internal/i18n"
	"github.com/Scharkenberg/PurpleDisc/v4/internal/listens"
	pdlog "github.com/Scharkenberg/PurpleDisc/v4/internal/log"
	"github.com/Scharkenberg/PurpleDisc/v4/internal/update"
	"github.com/charmbracelet/bubbles/list"
	"github.com/charmbracelet/bubbles/spinner"
	tea "github.com/charmbracelet/bubbletea"
)

// menuRows is the home screen. An update row comes first when a newer release
// exists, then a "Resume" row when a saved playback position exists.
func (m *Model) menuRows() []list.Item {
	var rows []list.Item
	if m.updateInfo.HasUpdate {
		rows = append(rows, row{kind: rowMenu, glyph: "↑", action: actUpdate, title: i18n.Tf("Update available: v%s", m.updateInfo.Latest)})
	}
	if r := LoadResume(); r != nil {
		rows = append(rows, row{
			kind: rowMenu, glyph: "►", action: actResume,
			title: i18n.T("Resume") + " — " + r.Name,
			desc:  r.ArtistLine + " · " + fmtMS(r.PositionMS) + " / " + fmtMS(r.DurationMS),
		})
	}
	rows = append(rows,
		row{kind: rowMenu, glyph: "♥", title: i18n.T("Liked Songs"), desc: i18n.T("favorites"), action: actLiked},
		row{kind: rowMenu, glyph: "≡", title: i18n.T("My playlists"), desc: i18n.T("your playlists"), action: actPlaylists},
		row{kind: rowMenu, glyph: "♫", title: "Flow", desc: i18n.T("non-stop mix"), action: actFlow},
		row{kind: rowMenu, glyph: "♪", title: i18n.T("Flow moods"), desc: i18n.T("pick a mood"), action: actFlowMoods},
		row{kind: rowMenu, glyph: "▲", title: i18n.T("Charts"), desc: i18n.T("top tracks, albums & artists"), action: actCharts},
		row{kind: rowMenu, glyph: "○", title: i18n.T("Podcasts"), desc: i18n.T("search shows & episodes"), action: actPodcasts},
		row{kind: rowMenu, glyph: "•", title: i18n.T("Live radio"), desc: i18n.T("Stations"), action: actRadio},
		row{kind: rowMenu, glyph: "→", title: i18n.T("Search"), desc: i18n.T("tracks, albums, artists, playlists"), action: actSearch},
		row{kind: rowMenu, glyph: "■", title: i18n.T("Stats"), desc: i18n.T("recently played & top tracks"), action: actStats},
		row{kind: rowMenu, glyph: "◄", title: i18n.T("Connect"), desc: i18n.T("play on another Purple Disc device"), action: actRemote},
		row{kind: rowMenu, glyph: "•", title: i18n.T("Web remote"), desc: i18n.T("control from your phone over Wi-Fi"), action: actWebRemote},
		row{kind: rowMenu, glyph: "●", title: i18n.T("Settings"), desc: i18n.T("quality, sound, theme, language"), action: actSettings},
	)
	return rows
}

// setList shows a new list, the cursor on its first row that is not a section. The
// filter of the previous list is cleared first: left applied, it would hide the new
// items.
func (m *Model) setList(title string, items []list.Item) {
	m.list.ResetFilter()
	m.list.Title = title
	m.list.SetItems(items)
	m.list.ResetSelected()
	m.skipSections(true)
	m.plConfirm = false
}

// showMenu returns to the home screen.
func (m *Model) showMenu() {
	m.setList("Purple Disc", m.menuRows())
	m.screen = screenMenu
}

// onListScreen reports whether m.list is the visible body, so list keys
// (Enter, g/G, cursor keys, D on a row) may act on it.
func (m *Model) onListScreen() bool {
	switch m.screen {
	case screenMenu, screenList, screenDevices, screenRemote, screenPlaylistPick, screenSettings:
		return true
	}
	return false
}

// navMsg is the result of a navigation request, tagged with the navigation
// generation it was made in.
type navMsg struct {
	gen int
	msg tea.Msg
}

// navCmd starts a navigation request. Its result is dropped when the user has
// navigated or made another request since.
func (m *Model) navCmd(c tea.Cmd) tea.Cmd {
	m.nav++
	gen := m.nav
	m.navReq = gen
	return func() tea.Msg { return navMsg{gen: gen, msg: c()} }
}

// Update handles all messages, then reads the engine (refresh). A screen change makes
// pending navigation results stale and drops a delete confirmation. A new status clears
// itself after 4 s unless it shows a load in progress or the login screen. In screen-reader
// mode a status stays until the next one or a change of the playback state, and the spinner
// does not run. The UI tick follows the engine's poll schedule (tickDelay).
func (m *Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	prev, prevStatus := m.screen, m.status
	var prevPlayback string
	if m.sr {
		prevPlayback = m.srPlayback()
	}
	prevState := m.ev.state
	_, cmd := m.update(msg)
	if m.screen != screenLoading {
		cmd = tea.Batch(cmd, m.refresh())
		if m.ev.state == audio.Errored && prevState != audio.Errored && m.ev.lastErr != "" {
			m.status = i18n.Tf("Playback error: %s", m.ev.lastErr)
		}
		m.publishMedia()
	}
	if m.sr && m.status != "" && m.status == prevStatus && m.srPlayback() != prevPlayback {
		m.status = "" // the event line says the newer playback state instead
	}
	if m.status != prevStatus {
		m.statusSeq++
		if seq := m.statusSeq; m.status != "" && !m.loading && m.screen != screenLoading && !m.sr {
			cmd = tea.Batch(cmd, tea.Tick(statusTTL, func(time.Time) tea.Msg { return statusExpiredMsg(seq) }))
		}
	}
	if m.screen != prev {
		m.nav++
		m.plConfirm, m.signOutConfirm = false, false
	}
	if m.loading && !m.spinning && !m.sr {
		m.spinning = true
		cmd = tea.Batch(cmd, m.spinner.Tick)
	}
	if !m.ticking && m.screen != screenLoading {
		m.ticking = true
		cmd = tea.Batch(cmd, tickCmd(m.tickDelay()))
	}
	return m, cmd
}

func (m *Model) update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {

	case navMsg:
		if msg.gen == m.nav {
			return m.update(msg.msg)
		}
		if msg.gen == m.navReq {
			m.loading = false // no newer request is loading
		}
		// An explicit play still plays; it just does not take over the screen.
		if p, ok := msg.msg.(playNowMsg); ok && len(p.tracks) > 0 {
			return m, m.playList(p.tracks, 0, p.ctx.Type, p.ctx.ID)
		}
		return m, nil

	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		l := m.layout()
		m.list.SetSize(l.main, max(1, l.rows-l.head))
		m.ready = true
		m.covers = nil
		return m, nil

	case loginDoneMsg:
		m.loading = false
		switch msg.kind {
		case 0:
		case 2:
			// Connectivity loss, not an auth problem: show the No-Internet screen with a
			// retry rather than telling the user to sign in again.
			m.screen = screenNoInternet
			m.status = ""
			return m, nil
		case 1:
			m.status = i18n.T("ARL expired or invalid — refresh the 'arl' cookie from deezer.com, then `purpledisc -save-arl <arl>`")
			return m, nil
		case 4:
			m.status = i18n.T("No audio output")
			return m, nil
		default:
			m.status = i18n.T("Login failed")
			return m, nil
		}
		if a, err := engine.Account(); err == nil {
			m.acct = a
		}
		if d := LoadAudioDevice(); d != "" {
			_ = engine.SetAudioDevice(d)
		}
		m.showMenu()
		if m.acct.Name != "" {
			m.status = i18n.Tf("Logged in as %s · %s", m.acct.Name, m.acct.Offer)
		} else {
			m.status = i18n.Tf("Logged in · %s", m.acct.Offer)
		}
		if !m.acct.Premium {
			// Free account: streams full tracks at 128 kbps, as Deezer's web player
			// does; 320/FLAC and downloads need a paid plan. A track
			// with no full-length source falls back to a 30-second preview.
			m.status += "  " + i18n.T("(free account · 128 kbps; downloads need a paid plan)")
		}
		return m, recentCmd()

	case favSetMsg:
		switch {
		case msg.err != nil:
			m.status = i18n.Tf("Error: %s", msg.err.Error())
		case msg.like && msg.on:
			m.status = "♥ " + i18n.Tf("Liked: %s", msg.name)
		case msg.like:
			m.status = i18n.Tf("Unliked: %s", msg.name)
		case msg.on:
			m.status = "♥ " + i18n.Tf("Added to favorites: %s", msg.name)
		default:
			m.status = i18n.Tf("Removed from favorites: %s", msg.name)
		}
		return m, nil

	case tracksMsg:
		m.loading = false
		items := make([]list.Item, len(msg.tracks))
		for i, t := range msg.tracks {
			items[i] = trackRow(t)
		}
		// Browsing must not touch the queue: hold the tracks aside and only commit them on
		// an explicit play (see activate).
		m.browse, m.browseCtx = msg.tracks, msg.ctx
		m.ownPlaylists = false
		m.pageArtist = deezer.ArtistInfo{}
		m.setList(msg.title, items)
		m.screen = screenList
		m.status = ""
		return m, nil

	case artistPageMsg:
		m.loading = false
		p := msg.page
		var items []list.Item
		if len(p.Top) > 0 {
			items = withSection(items, i18n.T("Top tracks"))
			for _, t := range p.Top {
				items = append(items, trackRow(t))
			}
		}
		if len(p.Albums) > 0 {
			items = withSection(items, i18n.T("Albums"))
			for _, a := range p.Albums {
				items = append(items, albumRow(a))
			}
		}
		if len(p.Related) > 0 {
			items = withSection(items, i18n.T("Related artists"))
			for _, a := range p.Related {
				items = append(items, artistRow(a))
			}
		}
		// Only the top tracks are the playable context (playBrowsed maps rows to the browse
		// slice by id, so header/album/artist rows never shift plays).
		m.browse, m.browseCtx = p.Top, listens.Context{Type: "artist_top", ID: p.Artist.ID}
		m.ownPlaylists = false
		m.pageArtist = p.Artist // 'm' with no seed row starts this artist's radio
		m.setList(p.Artist.Name, items)
		m.screen = screenList
		m.status = ""
		return m, nil

	case radioMsg:
		return m.showRadio(msg)

	case podcastsMsg:
		m.loading = false
		items := make([]list.Item, len(msg.podcasts))
		for i, p := range msg.podcasts {
			items[i] = podcastRow(p)
		}
		m.ownPlaylists = false
		m.pageArtist = deezer.ArtistInfo{}
		m.setList(msg.title, items)
		m.screen = screenList
		m.status = ""
		return m, nil

	case episodesMsg:
		m.loading = false
		items := make([]list.Item, len(msg.episodes))
		browse := make([]deezer.Track, len(msg.episodes))
		for i, e := range msg.episodes {
			items[i] = episodeRow(e)
			browse[i] = e.AsTrack()
		}
		m.browse, m.browseCtx = browse, msg.ctx
		m.ownPlaylists = false
		m.pageArtist = deezer.ArtistInfo{}
		m.setList(msg.title, items)
		m.screen = screenList
		m.status = ""
		return m, nil

	case statusMsg:
		m.loading = false
		m.status = msg.text
		return m, nil

	case statusExpiredMsg:
		if int(msg) == m.statusSeq {
			m.status = ""
		}
		return m, nil

	case downloadStartedMsg:
		if msg.err != nil {
			if deezer.IsPremiumRequired(msg.err) {
				m.status = i18n.T("Downloads need a paid Deezer plan")
			} else {
				m.status = i18n.Tf("Download failed: %s", msg.err.Error())
			}
			return m, nil
		}
		m.dlJob = msg.id
		m.status = i18n.Tf("Downloading %s…", msg.name)
		return m, nil

	case playlistsMsg:
		m.loading = false
		items := make([]list.Item, len(msg.playlists))
		for i, p := range msg.playlists {
			items[i] = playlistRow(p)
		}
		// This list is the user's own playlists, so the N/R/X playlist write ops apply.
		m.ownPlaylists = true
		m.pageArtist = deezer.ArtistInfo{}
		m.setList(msg.title, items)
		m.screen = screenList
		m.status = ""
		return m, nil

	case playlistPickMsg:
		// Snapshot the list the picker replaces (it borrows m.list), exactly like
		// the device picker.
		m.openPicker(screenPlaylistPick)
		m.pickTrack = msg.track
		items := []list.Item{row{
			kind: rowMenu, action: actNewPlaylist,
			title: i18n.T("New playlist…"), desc: i18n.T("create a playlist with this track"),
		}}
		for _, p := range msg.playlists {
			items = append(items, playlistRow(p))
		}
		m.setList(i18n.T("Add to playlist"), items)
		m.screen = screenPlaylistPick
		m.loading = false
		m.status = ""
		return m, nil

	case playlistOpMsg:
		m.loading = false
		if msg.err != nil {
			m.status = i18n.Tf("Error: %s", msg.err.Error())
			return m, nil
		}
		m.status = msg.status
		// Reload the playlists list so the op is visible immediately, but only
		// when it is what's on screen (create-from-picker returns to a browse list).
		if msg.refresh && m.screen == screenList && m.ownPlaylists {
			m.loading = true
			return m, m.navCmd(m.playlistsCmd())
		}
		return m, nil

	case searchMsg:
		m.loading = false
		var items []list.Item
		if msg.ctx.Type == "tops_track" {
			items = append(items, row{kind: rowMenu, title: i18n.T("Genres"), desc: i18n.T("charts by genre"), action: actChartGenres})
		}
		if r, ok := bestRow(msg.best, msg.results); ok {
			items = append(withSection(items, i18n.T("Top result")), r, sectionRow(""))
		}
		for _, t := range msg.results.Tracks {
			items = append(items, trackRow(t))
		}
		for _, a := range msg.results.Artists {
			items = append(items, artistRow(a))
		}
		for _, a := range msg.results.Albums {
			items = append(items, albumRow(a))
		}
		for _, p := range msg.results.Playlists {
			items = append(items, playlistRow(p))
		}
		if len(msg.stations) > 0 {
			items = withSection(items, i18n.T("Stations"))
			for _, st := range msg.stations {
				items = append(items, stationRow(st))
			}
		}
		// Tracks are the playable context, held aside until an explicit play.
		m.browse, m.browseCtx = msg.results.Tracks, msg.ctx
		m.ownPlaylists = false
		m.pageArtist = deezer.ArtistInfo{}
		title := msg.title
		if title == "" {
			title = i18n.T("Results")
		}
		m.setList(title, items)
		m.screen = screenList
		m.status = ""
		return m, nil

	case flowMoodsMsg:
		items := make([]list.Item, len(msg.moods))
		for i, md := range msg.moods {
			title := md.Title
			if title == "" {
				title = md.ID
			}
			items[i] = row{kind: rowMenu, title: title, desc: "Flow", action: actFlowMood, id: md.ID}
		}
		return m.showMenuList(i18n.T("Flow moods"), items)

	case genresMsg:
		items := make([]list.Item, len(msg.genres))
		for i, g := range msg.genres {
			if g.ID == "0" {
				g.Name = i18n.T("All genres")
			}
			items[i] = row{kind: rowMenu, title: g.Name, desc: i18n.T("charts by genre"), action: actChartGenre, id: g.ID}
		}
		return m.showMenuList(i18n.T("Genres"), items)

	case playedMsg:
		m.loading = false
		m.ev.read = false
		switch msg.result {
		case engine.PlayFailed:
			m.status = i18n.Tf("Playback error: %s", engine.LastError())
		case engine.PlayStarted:
			m.status = ""
			engine.PreloadNext()
		}
		return m, nil

	case engineDoneMsg:
		m.ev.read = false
		return m, nil

	case devicesMsg:
		m.openPicker(screenDevices)
		items := make([]list.Item, len(msg.devices))
		cur := engine.CurrentAudioDevice()
		for i, d := range msg.devices {
			items[i] = deviceRow(d.ID, d.Name, d.ID == cur)
		}
		m.setList(i18n.T("Output device"), items)
		m.screen = screenDevices
		m.loading = false
		m.status = ""
		return m, nil

	case lyricsMsg:
		m.loading = false
		if msg.err != nil {
			m.status = i18n.Tf("Lyrics: %s", msg.err.Error())
			return m, nil
		}
		if msg.trackID == m.lyricsTrack {
			m.lyrics = msg.lyrics
		}
		return m, nil

	case artMsg:
		if msg.img != nil && msg.trackID == m.curImgTrack {
			m.curImg, m.covers = msg.img, nil
		}
		return m, nil

	case errMsg:
		m.loading = false
		// A call failed because the network dropped: show the No-Internet screen (remembering
		// where to return) instead of an error in the footer. The session stays valid.
		if errors.Is(msg.err, deezer.ErrNoNetwork) && m.screen != screenNoInternet {
			m.prevScreen = m.screen
			m.screen = screenNoInternet
			m.status = ""
			return m, nil
		}
		m.status = i18n.Tf("Error: %s", msg.err.Error())
		return m, nil

	case installStartedMsg:
		if msg.err != nil {
			pdlog.Warn("update: %v", msg.err)
			m.status = i18n.T("The update couldn't be downloaded.")
		} else {
			m.status = i18n.T("The installer is open.")
		}
		return m, nil

	case updateCheckMsg:
		// Note whether this reply answers a manual re-check before clearing the flag; the
		// status line is localized, so it cannot be compared with "Checking…".
		wasManual := m.updateChecking
		m.updateChecking = false
		m.updateChecked = true
		if msg.err == nil {
			m.updateInfo = msg.info
		}
		if msg.info.HasUpdate && m.screen == screenMenu {
			i := m.list.Index()
			m.showMenu()
			m.list.Select(i)
		}
		// The silent startup check never touches m.status: the home menu's update row
		// is enough when an update exists. Only a manual re-check (About screen)
		// surfaces feedback here.
		if wasManual {
			switch {
			case msg.err != nil:
				m.status = i18n.T("Update check failed (network?)")
			case msg.info.HasUpdate:
				m.status = ""
			default:
				m.status = i18n.T("You're on the latest version.")
			}
		}
		return m, nil

	case tickMsg:
		m.ticking = false // Update schedules the next one
		if m.dlJob != 0 {
			m.followDownload()
		}
		if m.screen == screenWebRemote {
			m.readWebRemote()
		}
		return m, nil

	case connectMsg:
		return m.connected(msg)

	case recentMsg:
		m.recent = msg.entries
		return m, nil

	case webRemoteDoneMsg:
		m.readWebRemote()
		return m, nil

	case devicesDiscoveredMsg:
		return m.showDevices(msg)

	case mediaCmdMsg:
		var cmd tea.Cmd
		switch msg.kind {
		case "playpause":
			cmd = m.playPause()
		case "next":
			cmd = m.next()
		case "prev":
			cmd = m.prev()
		case "stop":
			cmd = engineCmd(engine.Stop)
		case "seek":
			cmd = m.seekTo(m.ev.posMS + msg.arg/1000)
		case "setpos":
			cmd = m.seekTo(msg.arg / 1000)
		}
		return m, cmd

	case playNowMsg:
		if len(msg.tracks) == 0 {
			return m, nil
		}
		items := make([]list.Item, len(msg.tracks))
		for i, t := range msg.tracks {
			items[i] = trackRow(t)
		}
		m.browse, m.browseCtx = msg.tracks, msg.ctx // keep row activation consistent with the shown list
		m.ownPlaylists = false
		m.pageArtist = deezer.ArtistInfo{}
		m.setList(i18n.T("Now playing"), items)
		m.screen = screenList
		return m, m.playList(msg.tracks, 0, msg.ctx.Type, msg.ctx.ID)

	case statsMsg:
		m.loading = false
		m.browse = nil // stats rows play by id, not through the browse slice
		m.browseCtx = listens.Context{}
		m.ownPlaylists = false
		m.pageArtist = deezer.ArtistInfo{}
		m.setList(i18n.T("Stats"), statsItems(msg))
		m.screen = screenList
		m.status = ""
		return m, nil

	case spinner.TickMsg:
		if !m.loading || m.sr {
			m.spinning = false
			return m, nil
		}
		var cmd tea.Cmd
		m.spinner, cmd = m.spinner.Update(msg)
		return m, cmd

	case tea.MouseMsg:
		return m.handleMouse(msg)

	case tea.KeyMsg:
		return m.handleKey(msg)
	}

	// Delegate to the active sub-component.
	return m.delegate(msg)
}

func (m *Model) delegate(msg tea.Msg) (tea.Model, tea.Cmd) {
	var cmd tea.Cmd
	if m.screen == screenSearch {
		m.search, cmd = m.search.Update(msg)
		return m, cmd
	}
	m.list, cmd = m.list.Update(msg)
	return m, cmd
}

// openPicker saves the list a picker is about to replace and the return screen, unless
// already on that picker. An overlay is not recorded as prevScreen, to avoid an esc
// loop.
func (m *Model) openPicker(s screen) {
	if m.screen == s {
		return
	}
	m.devSavedItems = m.list.Items()
	m.devSavedTitle = m.list.Title
	m.devSavedIndex = m.list.Index()
	switch m.screen {
	case screenNowPlaying, screenCredits, screenQueue, screenLyrics, screenHelp:
	default:
		m.prevScreen = m.screen
	}
}

// queueLen is the rows the queue view lists: the episodes playing, else the engine queue.
func (m *Model) queueLen() int {
	if m.episodeMode {
		return len(m.episodes)
	}
	return len(m.ev.queue)
}

func (m *Model) handleKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	// Ctrl+C quits from every screen and input; main saves state after the
	// program returns (see Shutdown).
	if msg.String() == "ctrl+c" {
		return m, tea.Quit
	}

	// No-Internet screen: retry signs in again, which doubles as a connectivity check; on
	// success loginDoneMsg returns to the app.
	if m.screen == screenNoInternet {
		switch msg.String() {
		case "r", "enter":
			if m.loading {
				return m, nil
			}
			m.loading = true
			m.status = ""
			return m, m.loginCmd()
		case "q":
			return m, tea.Quit
		}
		return m, nil
	}

	if m.screen == screenRemoteInput {
		switch msg.String() {
		case "esc":
			m.showMenu()
			m.status = ""
			return m, nil
		case "enter":
			if m.search.Value() == "" {
				return m, nil
			}
			m.loading = true
			m.status = i18n.T("Connecting…")
			return m, m.connectCmd(m.search.Value(), m.search.Value())
		}
		var cmd tea.Cmd
		m.search, cmd = m.search.Update(msg)
		return m, cmd
	}

	if m.screen == screenWebRemote {
		return m.handleWebRemoteKey(msg)
	}

	// Playlist title prompt (create / rename): a text input like remote entry.
	if m.screen == screenPlaylistPrompt {
		switch msg.String() {
		case "esc":
			m.search.Blur()
			m.plPrompt = plNone
			m.screen = m.plReturn
			m.status = ""
			return m, nil
		case "enter":
			title := strings.TrimSpace(m.search.Value())
			if title == "" {
				return m, nil
			}
			m.search.Blur()
			prompt := m.plPrompt
			m.plPrompt = plNone
			m.screen = m.plReturn
			m.loading = true
			m.status = i18n.T("Loading…")
			switch prompt {
			case plCreateWithTrack:
				if m.pickFrom != nil {
					return m, m.createWithCollectionCmd(title, *m.pickFrom)
				}
				return m, m.createPlaylistCmd(title, []string{m.pickTrack.ID})
			case plCreateEmpty:
				return m, m.createPlaylistCmd(title, nil)
			case plRename:
				return m, m.renamePlaylistCmd(m.plTarget, title)
			}
			m.loading = false
			return m, nil
		}
		var cmd tea.Cmd
		m.search, cmd = m.search.Update(msg)
		return m, cmd
	}

	// Search input captures most keys; handle it first.
	if m.screen == screenSearch {
		switch msg.String() {
		case "esc":
			m.search.Blur()
			m.screen = m.searchReturn
			return m, nil
		case "enter":
			q := m.search.Value()
			if q == "" {
				return m, nil
			}
			m.loading = true
			m.status = i18n.T("Searching…")
			if m.searchPodcast {
				return m, m.navCmd(m.podcastSearchCmd(q))
			}
			if err := engine.AddSearchQuery(q); err != nil {
				pdlog.Warn("search history: %v", err)
			}
			return m, m.navCmd(m.searchCmd(q))
		case "up":
			m.browseSearchHistory(1)
			return m, nil
		case "down":
			m.browseSearchHistory(-1)
			return m, nil
		}
		var cmd tea.Cmd
		m.search, cmd = m.search.Update(msg)
		return m, cmd
	}

	// Help is taller than many terminals. Scroll it directly instead of moving
	// the hidden list underneath the overlay.
	if m.screen == screenHelp {
		switch msg.String() {
		case "down", "j":
			m.helpOffset++
			return m, nil
		case "up", "k":
			m.helpOffset = max(0, m.helpOffset-1)
			return m, nil
		case "pgdown":
			m.helpOffset += max(1, m.height/2)
			return m, nil
		case "pgup":
			m.helpOffset = max(0, m.helpOffset-max(1, m.height/2))
			return m, nil
		case "home", "g":
			m.helpOffset = 0
			return m, nil
		case "end", "G":
			m.helpOffset = 1 << 30 // clamped to the last page by helpView
			return m, nil
		}
	}

	// Interactive queue view: cursor navigation + in-place editing. Unhandled
	// keys fall through to the global bindings (space, n/p, u to close, …).
	if m.screen == screenQueue {
		n := m.queueLen()
		switch msg.String() {
		case "down", "j":
			if m.queueSel < n-1 {
				m.queueSel++
			}
			return m, nil
		case "up", "k":
			if m.queueSel > 0 {
				m.queueSel--
			}
			return m, nil
		case "pgdown":
			m.queueSel = min(max(0, n-1), m.queueSel+max(1, m.height/2))
			return m, nil
		case "pgup":
			m.queueSel = max(0, m.queueSel-max(1, m.height/2))
			return m, nil
		case "g", "home":
			m.queueSel = 0
			return m, nil
		case "G", "end":
			m.queueSel = max(0, n-1)
			return m, nil
		case "enter":
			return m, m.queueJump(m.queueSel)
		case "x":
			return m, m.queueRemove(m.queueSel)
		case "J":
			return m, m.queueMove(m.queueSel, m.queueSel+1)
		case "K":
			return m, m.queueMove(m.queueSel, m.queueSel-1)
		}
	}

	// Plain lyrics do not follow the position: the cursor keys scroll them.
	if m.screen == screenLyrics && m.lyrics != nil && !m.lyrics.IsSynced() {
		switch msg.String() {
		case "down", "j":
			m.lyricsOffset++
			return m, nil
		case "up", "k":
			m.lyricsOffset = max(0, m.lyricsOffset-1)
			return m, nil
		}
	}

	// Let the list own keys while filtering (so typing works).
	if m.list.FilterState() == list.Filtering {
		var cmd tea.Cmd
		m.list, cmd = m.list.Update(msg)
		return m, cmd
	}

	if m.signOutConfirm {
		switch msg.String() {
		case "y", "Y":
			m.signOutConfirm = false
			return m, m.signOut()
		case "n", "N", "esc":
			m.signOutConfirm = false
		}
		return m, nil
	}

	// A playlist delete is awaiting confirmation: y deletes, n/esc cancels,
	// everything else is swallowed so stray keys can't act while it's pending.
	if m.plConfirm {
		switch msg.String() {
		case "y", "Y":
			m.plConfirm = false
			m.loading = true
			m.status = i18n.T("Deleting…")
			return m, m.deletePlaylistCmd(m.plTarget)
		case "n", "N", "esc":
			m.plConfirm = false
		}
		return m, nil
	}

	switch msg.String() {
	case "q":
		return m, tea.Quit
	case " ":
		return m, m.playPause()
	case "n":
		return m, m.next()
	case "e", "E":
		// An album or playlist row: all its tracks, at the end (e) or next (E).
		if it, ok := m.list.SelectedItem().(row); ok && m.screen == screenList && isCollection(it) {
			m.status = i18n.T("Loading…")
			return m, m.queueCollectionCmd(it, msg.String() == "E")
		}
		t, ok := m.selectedBrowseTrack()
		if !ok {
			return m, nil
		}
		if msg.String() == "E" {
			engine.QueueInsertNext(tracksJSON([]deezer.Track{t}))
			m.status = i18n.Tf("Playing next: %s", t.Name)
		} else if err := engine.QueueAppend(tracksJSON([]deezer.Track{t})); err != nil {
			m.status = err.Error()
			return m, nil
		} else {
			m.status = i18n.Tf("Added to queue: %s", t.Name)
		}
		engine.PreloadNext()
		return m, nil
	case "y":
		m.copyLink()
		return m, nil
	case ",":
		m.showSettings(0)
		m.screen = screenSettings
		return m, nil
	case "p":
		return m, m.prev()
	case "m":
		// Start radio: a mix seeded from the selected track/artist (browse lists,
		// queue view) or the current track (now playing) replaces the queue.
		return m.startRadio()
	case "f":
		return m, m.toggleFavorite()
	case "a":
		// Add the highlighted track, album or playlist row to a playlist (opens the picker).
		if it, ok := m.list.SelectedItem().(row); ok && (it.kind == rowTrack || isCollection(it)) && m.screen == screenList {
			m.pickFrom = nil
			if isCollection(it) {
				m.pickFrom = &it
			}
			m.loading = true
			m.status = i18n.T("Loading…")
			return m, m.navCmd(m.playlistPickCmd(it.track))
		}
		return m, nil
	case "b":
		// Open the album of the highlighted track row, else of the current track.
		var t deezer.Track
		if it, ok := m.list.SelectedItem().(row); ok && m.screen == screenList && it.kind == rowTrack {
			t = it.track
		} else if ct, ok := m.cur(); ok && !m.episodeMode && engine.KindOf(ct) == "track" {
			t = ct
		}
		if t.AlbumID == "" {
			return m, nil
		}
		m.loading = true
		m.status = i18n.T("Loading…")
		return m, m.navCmd(m.albumTracksCmd(deezer.Album{ID: t.AlbumID, Name: t.AlbumName}))
	case "r":
		if why := m.refusal(engine.ActRepeat); why != "" {
			m.status = why
			return m, nil
		}
		next := map[string]int{"off": 1, "all": 2, "one": 0}[m.ev.repeat]
		engine.SetRepeat(next)
		engine.PreloadNext()
		m.status = i18n.Tf("Repeat: %s", i18n.T(engine.Repeat()))
		return m, nil
	case "z":
		if why := m.refusal(engine.ActShuffle); why != "" {
			m.status = why
			return m, nil
		}
		on := !m.ev.shuffle
		engine.SetShuffle(on)
		engine.PreloadNext()
		if on {
			m.status = i18n.T("Shuffle on")
		} else {
			m.status = i18n.T("Shuffle off")
		}
		return m, nil
	case "g":
		if m.onListScreen() {
			m.list.Select(0)
			m.skipSections(true)
		}
		return m, nil
	case "G":
		if n := len(m.list.VisibleItems()); n > 0 && m.onListScreen() {
			m.list.Select(n - 1)
			m.skipSections(false)
		}
		return m, nil
	case "u":
		m.toggleScreen(screenQueue)
		if m.screen == screenQueue {
			m.queueSel = max(0, m.ev.index) // open with the cursor on the playing track
			if m.episodeMode {
				m.queueSel = m.epAt
			}
		}
		return m, nil
	case "T":
		// Cycle the sleep timer: off → 5 → 10 → 20 → 30 → 45 → 60 min → end-of-track → off.
		m.cycleSleepTimer()
		m.status = m.sleepStatus()
		return m, nil
	case "w":
		m.status = m.whereStatus()
		return m, nil
	case "R":
		// On the playlists screen, R renames the highlighted playlist.
		if p, ok := m.selectedOwnPlaylist(); ok {
			m.plPrompt = plRename
			m.plTarget = p
			m.plReturn = screenList
			m.search.SetValue(p.Name)
			m.search.Focus()
			m.screen = screenPlaylistPrompt
			m.status = ""
		}
		return m, nil
	case "l":
		// Lyrics of what plays (here or on the Connect device).
		if why := m.refusal(engine.ActLyrics); why != "" {
			m.status = why
			return m, nil
		}
		if !m.ev.npOK {
			return m, nil
		}
		t := deezer.Track{ID: m.ev.np.ID, Name: m.ev.np.Name}
		m.toggleScreen(screenLyrics)
		if m.screen == screenLyrics && (m.lyrics == nil || m.lyricsTrack != t.ID) {
			m.lyricsTrack = t.ID
			m.loading = true
			m.status = i18n.T("Loading…")
			return m, m.lyricsCmd(t)
		}
		return m, nil
	case "+", "=":
		return m, m.addVolume(0.1)
	case "-", "_":
		return m, m.addVolume(-0.1)
	case "left":
		return m, m.seekTo(m.ev.posMS - 10000)
	case "right":
		return m, m.seekTo(m.ev.posMS + 10000)
	case "D":
		return m, m.download()
	case "s":
		return m, engineCmd(engine.Stop)
	case "/":
		m.openSearch(false)
		return m, nil
	case "c":
		m.toggleScreen(screenNowPlaying)
		return m, nil
	case "?":
		if m.screen != screenHelp {
			m.helpOffset = 0
		}
		m.toggleScreen(screenHelp)
		return m, nil
	case "i":
		m.toggleScreen(screenCredits)
		return m, nil
	case "X":
		// On the playlists screen, X deletes the highlighted playlist (after a
		// y/n confirm the footer shows).
		if p, ok := m.selectedOwnPlaylist(); ok {
			m.plConfirm = true
			m.plTarget = p
		}
		return m, nil
	case "N":
		// New empty playlist, from the playlists screen.
		if m.screen == screenList && m.ownPlaylists {
			m.plPrompt = plCreateEmpty
			m.plReturn = screenList
			m.search.SetValue("")
			m.search.Focus()
			m.screen = screenPlaylistPrompt
			m.status = ""
		}
		return m, nil
	case "ctrl+f":
		// Start the local list filter (the list's Filter binding is ctrl+f, "/"
		// being Deezer search), but only where the list is the visible body, so
		// an overlay can't put the hidden list into filtering mode.
		if m.onListScreen() {
			var cmd tea.Cmd
			m.list, cmd = m.list.Update(msg)
			return m, cmd
		}
		return m, nil
	case "esc", "backspace":
		// An applied local filter clears first; a second esc then navigates.
		if m.list.FilterState() == list.FilterApplied && m.onListScreen() {
			m.list.ResetFilter()
			return m, nil
		}
		switch m.screen {
		case screenNowPlaying, screenCredits, screenQueue, screenLyrics, screenHelp:
			m.screen = m.prevScreen
		case screenDevices, screenPlaylistPick:
			m.restoreList() // the picker replaced m.list; put the browse list back
			m.screen = m.prevScreen
		case screenList, screenRemote, screenSettings:
			m.showMenu()
		}
		return m, nil
	case "enter":
		if m.onListScreen() {
			return m.activate()
		}
		if m.screen == screenCredits && !m.updateChecking {
			m.updateChecking = true
			m.status = i18n.T("Checking for updates…")
			return m, m.updateCheckCmd()
		}
		return m, nil
	}

	if !m.onListScreen() {
		return m, nil
	}
	before := m.list.Index()
	var cmd tea.Cmd
	m.list, cmd = m.list.Update(msg)
	m.skipSections(m.list.Index() >= before)
	return m, cmd
}

// playPause pauses or resumes; a stopped or failed play starts the current row again.
func (m *Model) playPause() tea.Cmd {
	if st := m.ev.state; (st == audio.Stopped || st == audio.Errored) && m.ev.device == "" {
		if t, ok := m.cur(); ok {
			return m.playTrack(t, 0)
		}
		return nil
	}
	return engineCmd(engine.TogglePause)
}

// seekTo seeks to ms, unless what plays has no position (said in one line).
func (m *Model) seekTo(ms int64) tea.Cmd {
	if why := m.refusal(engine.ActSeek); why != "" {
		m.status = why
		return nil
	}
	return engineCmd(func() { engine.Seek(max(0, ms)) })
}

// addVolume moves the volume by d.
func (m *Model) addVolume(d float64) tea.Cmd {
	v := min(1, max(0, m.ev.volume+d))
	m.ev.volume = v
	m.status = volStatus(v)
	return engineCmd(func() { engine.SetVolume(v) })
}

// toggleFavorite is f: the highlighted row's favorite (an album, artist, playlist, podcast or
// station) or like (a track), else the playing item's.
func (m *Model) toggleFavorite() tea.Cmd {
	if it, ok := m.list.SelectedItem().(row); ok && m.screen == screenList {
		if kind, id := m.item(it); kind != "" && kind != "episode" && !(kind == "playlist" && m.own(id)) {
			return m.favSetCmd(kind, id, it.title, !m.favorite(engine.ItemKey(kind, id)))
		}
	}
	if !m.ev.npOK || m.episodeMode {
		return nil
	}
	// A playing station's heart likes the song it plays now, when Deezer has it.
	key := engine.HeartKey(engine.NowKind(), m.ev.np.ID)
	kind, id, ok := strings.Cut(key, ":")
	if !ok {
		return nil
	}
	return m.favSetCmd(kind, id, m.ev.np.Name, !m.favorite(key))
}

// download is D: the highlighted album, playlist or track row, else the current track, as an
// engine download job the footer follows; D while it runs cancels it.
func (m *Model) download() tea.Cmd {
	if m.dlJob != 0 {
		id := m.dlJob
		return func() tea.Msg {
			engine.CancelDownload(id)
			return engineDoneMsg{}
		}
	}
	kind, id, name := "", "", ""
	if it, ok := m.list.SelectedItem().(row); ok && m.onListScreen() {
		switch it.kind {
		case rowTrack:
			kind, id, name = "track", it.track.ID, it.track.Name
		case rowAlbum:
			kind, id, name = "album", it.album.ID, it.album.Name
		case rowPlaylist:
			kind, id, name = "playlist", it.playlist.ID, it.playlist.Name
		}
	}
	if kind == "" {
		if why := m.refusal(engine.ActDownload); why != "" {
			m.status = why
			return nil
		}
		ct, ok := m.cur()
		if !ok || m.episodeMode {
			return nil
		}
		kind, id, name = "track", ct.ID, ct.Name
	}
	if !m.acct.Premium {
		m.status = i18n.T("Downloads need a paid Deezer plan")
		return nil
	}
	return func() tea.Msg {
		job, err := engine.StartDownload(kind, id, name)
		return downloadStartedMsg{id: job, name: name, err: err}
	}
}

// downloadStartedMsg is a download job the engine queued.
type downloadStartedMsg struct {
	id   int64
	name string
	err  error
}

// followDownload shows the followed job's progress, and its end.
func (m *Model) followDownload() {
	for _, j := range engine.DownloadJobs() {
		if j.ID != m.dlJob {
			continue
		}
		switch j.State {
		case engine.DownloadQueued, engine.DownloadRunning:
			m.status = i18n.Tf("Downloading %s…", j.Title)
			if j.Total > 1 {
				m.status += fmt.Sprintf(" %d/%d", j.Done, j.Total)
			}
			return
		case engine.DownloadCanceled:
			m.status = i18n.Tf("Download canceled: %s", j.Title)
		case engine.DownloadFailed:
			m.status = i18n.Tf("Download failed: %s", j.Error)
		default:
			path := j.Path
			if path == "" {
				path = j.Dir
			}
			m.status = i18n.Tf("Saved to %s", path)
			if j.Failed > 0 {
				m.status += fmt.Sprintf(" (%d/%d)", j.Saved, j.Saved+j.Failed)
			}
		}
		m.dlJob = 0
		return
	}
	m.dlJob = 0
}

// startRadio handles 'm': the selected track or artist row seeds a song or artist
// radio; otherwise the artist page's artist, the queue cursor row or the current track
// does. Podcast episodes and stations have no mixes.
func (m *Model) startRadio() (tea.Model, tea.Cmd) {
	radio := func(cmd tea.Cmd) (tea.Model, tea.Cmd) {
		m.loading = true
		m.status = i18n.T("Starting radio…")
		return m, m.navCmd(cmd)
	}
	if m.screen == screenList {
		if it, ok := m.list.SelectedItem().(row); ok {
			switch {
			case it.kind == rowTrack:
				return radio(m.trackMixCmd(it.track.ID))
			case it.kind == rowArtist:
				return radio(m.artistMixCmd(it.artist.ID))
			case it.kind == rowHistory && it.histID != "":
				return radio(m.trackMixCmd(it.histID))
			}
		}
		if m.pageArtist.ID != "" {
			return radio(m.artistMixCmd(m.pageArtist.ID))
		}
		return m, nil
	}
	if why := m.refusal(engine.ActRadio); why != "" {
		m.status = why
		return m, nil
	}
	if m.screen == screenQueue && !m.episodeMode {
		if ts := m.ev.queue; m.queueSel >= 0 && m.queueSel < len(ts) &&
			slices.Contains(engine.RowCapabilities(engine.ListQueue, m.queueSel, ts[m.queueSel].ID), engine.ActRadio) {
			return radio(m.trackMixCmd(ts[m.queueSel].ID))
		}
		return m, nil
	}
	if t, ok := m.cur(); ok && !m.episodeMode {
		return radio(m.trackMixCmd(t.ID))
	}
	return m, nil
}

// openSearch records where the search overlay was opened and resets its mode.
// Keeping a dedicated return screen avoids corrupting prevScreen, which belongs
// to now-playing/help/lyrics overlays that may themselves open search.
func (m *Model) openSearch(podcasts bool) {
	m.searchReturn = m.screen
	m.searchPodcast = podcasts
	m.search.SetValue("")
	m.search.Focus()
	m.status = ""
	m.screen = screenSearch
	m.searchHist, m.searchHistAt = nil, -1
	if !podcasts {
		for _, e := range engine.SearchQueries(20) {
			m.searchHist = append(m.searchHist, e.Q)
		}
	}
}

// browseSearchHistory shows the next older (step 1) or newer (step -1) recent query in
// the search input; past the newest it empties the input again.
func (m *Model) browseSearchHistory(step int) {
	at := m.searchHistAt + step
	if at >= len(m.searchHist) || at < -1 {
		return
	}
	m.searchHistAt = at
	if at < 0 {
		m.search.SetValue("")
		return
	}
	m.search.SetValue(m.searchHist[at])
	m.search.CursorEnd()
}

// activate handles Enter on the selected row.
func (m *Model) activate() (tea.Model, tea.Cmd) {
	it, ok := m.list.SelectedItem().(row)
	if !ok {
		return m, nil
	}
	load := func(cmd tea.Cmd) (tea.Model, tea.Cmd) {
		m.status = i18n.T("Loading…")
		m.loading = true
		return m, m.navCmd(cmd)
	}
	switch it.kind {
	case rowMenu:
		switch it.action {
		case actLiked:
			return load(m.favoritesCmd())
		case actPlaylists:
			return load(m.playlistsCmd())
		case actCharts:
			return load(m.chartsCmd(deezer.Genre{ID: "0"}))
		case actChartGenres:
			return load(m.genresCmd())
		case actChartGenre:
			return load(m.chartsCmd(deezer.Genre{ID: it.id, Name: it.title}))
		case actFlow:
			return m.playFlow("")
		case actFlowMoods:
			return load(m.flowMoodsCmd())
		case actFlowMood:
			return m.playFlow(it.id)
		case actSearch:
			m.openSearch(false)
			return m, nil
		case actStats:
			return load(m.statsCmd())
		case actPodcasts:
			m.openSearch(true)
			return m, nil
		case actRadio:
			return load(m.radioCmd())
		case actRemote:
			m.loading = true
			m.status = i18n.T("Scanning…")
			return m, m.navCmd(discoverCmd())
		case actWebRemote:
			m.readWebRemote()
			m.screen = screenWebRemote
			m.status = ""
			return m, nil
		case actSettings:
			m.showSettings(0)
			m.screen = screenSettings
			return m, nil
		case actUpdate:
			// The installed Windows copy updates through the release's installer; any other
			// copy opens the release page.
			if m.updateInfo.Installer != "" && update.InstalledApp() {
				m.status = i18n.T("Downloading the update…")
				return m, m.installUpdateCmd()
			}
			openInBrowser(m.updateInfo.URL)
			return m, nil
		case actRemoteManual:
			m.search.SetValue(LoadLastPeer())
			m.search.Focus()
			m.screen = screenRemoteInput
			m.status = ""
			return m, nil
		case actDisconnect:
			engine.DisconnectDevice()
			m.status = i18n.T("Playing on this device")
			m.showMenu()
			return m, nil
		case actResume:
			r := LoadResume()
			if r == nil {
				return m, nil
			}
			if r.Episode {
				return m, m.playEpisodes([]deezer.Track{r.Track()}, 0) // the engine resumes it from its bookmark
			}
			engine.SetListenContext("", "")
			_ = engine.QueueSet(tracksJSON([]deezer.Track{r.Track()}))
			engine.QueueSetIndex(0)
			m.episodeMode, m.episodes = false, nil
			m.ev.read = false
			return m, m.playTrack(r.Track(), r.PositionMS)
		case actNewPlaylist:
			// "New playlist…" inside the add-to-playlist picker: put the browsed
			// list back and prompt for a title; the new playlist is seeded with
			// the picked track.
			m.plPrompt = plCreateWithTrack
			m.plReturn = m.prevScreen
			m.restoreList()
			m.search.SetValue("")
			m.search.Focus()
			m.screen = screenPlaylistPrompt
			m.status = ""
			return m, nil
		}
	case rowTrack:
		// Explicit play: commit the browsed list to the queue at this row. From search
		// results the setting may keep the track alone, or queue its song radio (the
		// engine's rule, as in every app).
		ts, idx := m.browsedAt(it.track)
		ctx := m.browseCtx
		if ctx.Type == "search_track" {
			from, to, radio := engine.SearchPick(idx, len(ts))
			ts, idx = ts[from:to], idx-from
			if radio {
				ctx = listens.Context{Type: "track_mix_contextual", ID: ts[idx].ID}
			}
		}
		return m, m.playList(ts, idx, ctx.Type, ctx.ID)
	case rowHistory:
		// Stats rows carry the track id: the engine reads the rest as it plays.
		if it.histID == "" {
			return m, nil
		}
		t := deezer.Track{ID: it.histID, Name: it.title}
		return m, m.playList([]deezer.Track{t}, 0, "", "")
	case rowArtist:
		return load(m.artistPageCmd(it.artist))
	case rowPodcast:
		return load(m.episodesCmd(it.podcast))
	case rowStation:
		return m, m.playStation(it.station)
	case rowEpisode:
		ts, idx := m.browsedAt(it.episode.AsTrack())
		return m, m.playEpisodes(ts, idx)
	case rowDevice:
		m.restoreList() // the picker replaced m.list; put the browse list back
		m.screen = m.prevScreen
		return m, setDeviceCmd(it.deviceID, it.title)
	case rowPlaylist:
		// Inside the add-to-playlist picker, enter adds the picked track here
		// instead of opening the playlist.
		if m.screen == screenPlaylistPick {
			t, from := m.pickTrack, m.pickFrom
			m.restoreList()
			m.screen = m.prevScreen
			m.loading = true
			m.status = i18n.T("Loading…")
			if from != nil {
				return m, m.addCollectionCmd(it.playlist, *from)
			}
			return m, m.addToPlaylistCmd(it.playlist, t)
		}
		return load(m.playlistTracksCmd(it.playlist))
	case rowAlbum:
		return load(m.albumTracksCmd(it.album))
	case rowPeer:
		m.loading = true
		m.status = i18n.Tf("Connecting to %s…", it.title)
		return m, m.connectCmd(it.peerAddr, it.title)
	case rowSetting:
		// The rows are rebuilt with the cursor kept, so every value (and, after a
		// language change, every label) shows what is now in force.
		cmd := m.settings()[it.setting].change()
		m.showSettings(m.list.Index())
		return m, cmd
	}
	return m, nil
}

// playFlow starts a fresh stream of Flow, or of the mood, at once. When it is
// already what plays, it pauses or resumes it instead.
func (m *Model) playFlow(mood string) (tea.Model, tea.Cmd) {
	ctxType, ctxID := engine.ListenContext()
	same := ctxType == "dynamic_page_user_radio"
	if mood != "" {
		same = ctxType == "dynamic_page_flow_config" && ctxID == mood
	}
	if same && (m.ev.state == audio.Playing || m.ev.state == audio.Paused) {
		return m, engineCmd(engine.TogglePause)
	}
	m.status = i18n.T("Loading…")
	m.loading = true
	return m, m.navCmd(m.flowCmd(mood))
}

// showMenuList shows rows that act like the home menu's (moods, genres) on the
// browse screen.
func (m *Model) showMenuList(title string, items []list.Item) (tea.Model, tea.Cmd) {
	m.loading = false
	m.browse, m.browseCtx = nil, listens.Context{}
	m.ownPlaylists = false
	m.pageArtist = deezer.ArtistInfo{}
	m.setList(title, items)
	m.screen = screenList
	m.status = ""
	return m, nil
}

// browsedAt is the browsed list and the activated row's place in it (by index, else by ID
// when filtering shifts rows); a row not in the list plays alone.
func (m *Model) browsedAt(t deezer.Track) ([]deezer.Track, int) {
	idx := m.list.Index()
	if idx < 0 || idx >= len(m.browse) || m.browse[idx].ID != t.ID {
		idx = -1
		for i, b := range m.browse {
			if b.ID == t.ID {
				idx = i
				break
			}
		}
	}
	if idx < 0 {
		return []deezer.Track{t}, 0
	}
	return m.browse, idx
}

// restoreList puts back the list the device picker temporarily replaced.
func (m *Model) restoreList() {
	if m.devSavedItems == nil {
		return
	}
	m.setList(m.devSavedTitle, m.devSavedItems)
	if m.devSavedIndex >= 0 && m.devSavedIndex < len(m.devSavedItems) {
		m.list.Select(m.devSavedIndex)
	}
	m.devSavedItems = nil
}

// setDeviceCmd switches the output device and reports the result.
func setDeviceCmd(id, title string) tea.Cmd {
	return func() tea.Msg {
		if err := engine.SetAudioDevice(id); err != nil {
			return statusMsg{i18n.Tf("Device error: %s", err.Error())}
		}
		_ = SaveAudioDevice(id)
		return statusMsg{i18n.Tf("Output: %s", title)}
	}
}

// selectedBrowseTrack returns the highlighted track row on a browse list, for
// the e/E queue-building keys. Not while episodes play: they are not the engine queue.
func (m *Model) selectedBrowseTrack() (deezer.Track, bool) {
	if m.screen != screenList || m.episodeMode {
		return deezer.Track{}, false
	}
	it, ok := m.list.SelectedItem().(row)
	if !ok || it.kind != rowTrack {
		return deezer.Track{}, false
	}
	return it.track, true
}

// selectedOwnPlaylist returns the highlighted playlist when the user's own
// playlists screen is showing: the gate for the N/R/X write ops.
func (m *Model) selectedOwnPlaylist() (deezer.Playlist, bool) {
	if m.screen != screenList || !m.ownPlaylists {
		return deezer.Playlist{}, false
	}
	it, ok := m.list.SelectedItem().(row)
	if !ok || it.kind != rowPlaylist {
		return deezer.Playlist{}, false
	}
	return it.playlist, true
}

// queueJump plays the queue entry under the queue-view cursor.
func (m *Model) queueJump(i int) tea.Cmd {
	if m.episodeMode {
		return m.nextEpisode(i - m.epAt)
	}
	if i < 0 || i >= len(m.ev.queue) || i == m.ev.index {
		return nil
	}
	engine.QueueSetIndex(i)
	m.ev.read = false
	return m.playTrack(m.ev.queue[i], 0)
}

// queueRemove deletes the queue entry under the queue-view cursor. The engine refuses the
// playing row.
func (m *Model) queueRemove(i int) tea.Cmd {
	if m.episodeMode || i < 0 || i >= len(m.ev.queue) {
		return nil
	}
	if i == m.ev.index {
		m.status = i18n.T("Can't remove the playing track")
		return nil
	}
	name := m.ev.queue[i].Name
	if err := engine.QueueRemove(i); err != nil {
		m.status = err.Error()
		return nil
	}
	if i < m.queueSel {
		m.queueSel-- // keep the cursor on its track
	}
	m.queueSel = min(m.queueSel, max(0, len(m.ev.queue)-2))
	m.ev.read = false
	m.status = i18n.Tf("Removed from queue: %s", name)
	engine.PreloadNext()
	return nil
}

// queueMove moves the queue entry at i to j. The cursor follows its track:
// the moved one (J/K) or the one the move shifted.
func (m *Model) queueMove(i, j int) tea.Cmd {
	if m.episodeMode || j < 0 || j >= len(m.ev.queue) || engine.QueueMove(i, j) != nil {
		return nil
	}
	switch {
	case i == m.queueSel:
		m.queueSel = j
	case i < m.queueSel && j >= m.queueSel:
		m.queueSel--
	case i > m.queueSel && j <= m.queueSel:
		m.queueSel++
	}
	m.ev.read = false
	engine.PreloadNext()
	return nil
}

// onTrackChanged follows a new item in now-playing: the lyrics start over (read again on
// their screen), the cover is fetched, the next row is preloaded.
func (m *Model) onTrackChanged() tea.Cmd {
	np := m.ev.np
	m.lyrics, m.lyricsTrack, m.lyricsOffset = nil, "", 0
	var lyrics tea.Cmd
	if m.screen == screenLyrics && engine.NowRefusal(engine.ActLyrics) == "" {
		m.lyricsTrack = np.ID
		lyrics = m.lyricsCmd(deezer.Track{ID: np.ID, Name: np.Name})
	}
	m.curImg, m.covers, m.tint = nil, nil, ""
	m.curImgTrack = np.ID
	var cover tea.Cmd
	if artworkSupported() && np.ArtworkURL != "" {
		cover = m.coverCmd(np.ID, np.ArtworkURL)
	}
	if m.ev.device == "" {
		engine.PreloadNext()
	}
	return tea.Batch(cover, lyrics, recentCmd())
}

// toggleScreen flips to dst (remembering the screen to return to) or back.
func (m *Model) toggleScreen(dst screen) {
	if m.screen == dst {
		m.screen = m.prevScreen
		return
	}
	if m.screen == screenDevices || m.screen == screenPlaylistPick {
		m.restoreList() // leaving a picker for an overlay; put the borrowed list back
	}
	// Don't stack overlay-on-overlay (incl. the pickers) as the return target.
	switch m.screen {
	case screenNowPlaying, screenCredits, screenQueue, screenLyrics, screenHelp,
		screenDevices, screenPlaylistPick:
	default:
		m.prevScreen = m.screen
	}
	m.screen = dst
}

// Shutdown saves the resume point and stops playback, which records the listen and the
// history entry. main calls it once the program has returned, whatever ended it (a quit
// key, a signal, a recovered panic). Later calls do nothing.
func (m *Model) Shutdown() {
	if m.shutDown {
		return
	}
	m.shutDown = true
	m.refresh()
	if t, ok := m.cur(); ok && engine.KindOf(t) != "live" && m.ev.device == "" && (m.ev.state == audio.Playing || m.ev.state == audio.Paused) {
		if m.ev.np.Name != "" {
			t.Name, t.AlbumName, t.ArtworkURL = m.ev.np.Name, m.ev.np.AlbumName, m.ev.np.ArtworkURL
		}
		_ = SaveResume(t, m.ev.posMS, m.episodeMode)
	}
	if m.ev.device == "" {
		engine.Stop()
	}
	engine.Shutdown()
	if m.media != nil {
		m.media.Close()
	}
}

func volStatus(v float64) string {
	return i18n.Tf("Volume %d%%", int(v*100+0.5))
}
