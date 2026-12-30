package ui

// The item's actions (.): what the other apps' item menus offer beyond this app's keys, in a
// picker: track details, don't recommend, keep offline, pin to Home, an own playlist's rows
// (remove, move) and details (description, private, collaborative), an episode's played mark.

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"charm.land/bubbles/v2/list"
	tea "charm.land/bubbletea/v2"

	"github.com/Scharkenberg/PurpleDisc/v4/internal/bridge"
	"github.com/Scharkenberg/PurpleDisc/v4/internal/deezer"
	"github.com/Scharkenberg/PurpleDisc/v4/internal/engine"
	"github.com/Scharkenberg/PurpleDisc/v4/internal/i18n"
)

// The actions' rows (rowMenu), apart from the other menus' ids.
const (
	actItemInfo menuAction = 1000 + iota
	actItemBan
	actItemOffline
	actItemPin
	actItemRemove
	actItemUp
	actItemDown
	actItemDescribe
	actItemPrivate
	actItemCollab
	actItemCleanup
	actItemPlayed
	actOfflineTracks // the tracks kept offline on their own
)

// pinTypes are SetPinned's names for the kinds a row can pin.
var pinTypes = map[string]string{"track": "Track", "album": "Album", "artist": "Artist", "playlist": "Playlist", "podcast": "Podcast"}

// actionsMsg opens the picker once an own playlist's details are read.
type actionsMsg struct {
	r       row
	details *deezer.PlaylistDetails
}

// trackInfoMsg is a track's details, for its page.
type trackInfoMsg struct {
	info bridge.TrackInfo
	err  error
}

// openActions is .: the highlighted row's actions (or the playing track's off a list).
func (m *Model) openActions() tea.Cmd {
	r, ok := m.list.SelectedItem().(row)
	if !ok || m.screen != screenList {
		t, ok := m.cur()
		if !ok || m.episodeMode || engine.KindOf(t) != "track" {
			return nil
		}
		r = trackRow(t)
	}
	if kind, id := m.item(r); kind == "playlist" && m.own(id) {
		return func() tea.Msg { // its private and collaborative state first
			d, err := engine.PlaylistDetails(id)
			if err != nil {
				return actionsMsg{r: r}
			}
			return actionsMsg{r: r, details: &d}
		}
	}
	m.showActions(r, nil)
	return nil
}

// showActions opens the picker of r's actions over the list.
func (m *Model) showActions(r row, d *deezer.PlaylistDetails) {
	items := m.actionRows(r, d)
	if len(items) == 0 || m.screen == screenPlaylistPick {
		return
	}
	m.pickRow, m.pickIndex, m.pickList = r, m.list.Index(), m.listKey
	m.openPicker(screenPlaylistPick)
	m.setList(i18n.T("Actions"), items)
	m.screen = screenPlaylistPick
	m.status = ""
}

// actionRows are r's actions, in the other apps' menu order.
func (m *Model) actionRows(r row, d *deezer.PlaylistDetails) []list.Item {
	kind, id := m.item(r)
	if id == "" {
		return nil
	}
	var out []list.Item
	add := func(a menuAction, label string) { out = append(out, row{kind: rowMenu, title: label, action: a}) }
	if kind == "track" {
		add(actItemInfo, i18n.T("Track details"))
	}
	if kind == "episode" {
		if episodeHeard(id) {
			add(actItemPlayed, i18n.T("Mark as not played"))
		} else {
			add(actItemPlayed, i18n.T("Mark as played"))
		}
		return out
	}
	if kind == "track" || kind == "album" || kind == "playlist" {
		if m.keptOffline(kind, id) {
			add(actItemOffline, i18n.T("Remove from offline"))
		} else {
			add(actItemOffline, i18n.T("Keep offline"))
		}
	}
	if pinTypes[kind] != "" {
		if m.pinned(kind, id) {
			add(actItemPin, i18n.T("Unpin from Home"))
		} else {
			add(actItemPin, i18n.T("Pin to Home"))
		}
	}
	if kind == "track" || kind == "artist" {
		add(actItemBan, i18n.T("Don't recommend"))
	}
	if pl, ok := strings.CutPrefix(m.listKey, "playlist:"); ok && kind == "track" && m.own(pl) && m.filterText == "" && m.sortKey == "" {
		add(actItemRemove, i18n.T("Remove from this playlist"))
		if m.list.Index() > 0 {
			add(actItemUp, i18n.T("Move up"))
		}
		if m.list.Index() < len(m.browse)-1 {
			add(actItemDown, i18n.T("Move down"))
		}
	}
	if d != nil {
		add(actItemDescribe, i18n.T("Edit description"))
		if d.IsPrivate {
			add(actItemPrivate, i18n.T("Make public"))
		} else {
			add(actItemPrivate, i18n.T("Make private"))
		}
		if d.IsCollaborative {
			add(actItemCollab, i18n.T("Stop collaborating"))
		} else {
			add(actItemCollab, i18n.T("Make collaborative"))
		}
		add(actItemCleanup, i18n.T("Clean up"))
		m.pickDetails = *d
	}
	return out
}

// keptOffline is whether kind:id is pinned offline (a track on its own).
func (m *Model) keptOffline(kind, id string) bool {
	if kind == "track" {
		ts, _ := engine.OfflineTracks("track", "")
		return slices.ContainsFunc(ts, func(t bridge.Track) bool { return t.ID == id })
	}
	return slices.ContainsFunc(engine.OfflineCollections(), func(c engine.OfflineCollection) bool { return c.Kind == kind && c.ID == id })
}

// pinned is whether kind:id is pinned to Home.
func (m *Model) pinned(kind, id string) bool {
	return slices.ContainsFunc(m.pins, func(p deezer.SearchHistoryItem) bool {
		return strings.EqualFold(p.Type, pinTypes[kind]) && p.ID == id
	})
}

// itemAction runs an action row of the picker; false for any other row.
func (m *Model) itemAction(it row) (tea.Model, tea.Cmd, bool) {
	if it.action == actOfflineTracks {
		m.loading, m.status = true, i18n.T("Loading…")
		return m, m.navCmd(offlineTracksCmd()), true
	}
	if it.action < actItemInfo || it.action > actItemPlayed {
		return m, nil, false
	}
	r, at, listKey, d := m.pickRow, m.pickIndex, m.pickList, m.pickDetails
	m.restoreList()
	m.screen = m.prevScreen
	kind, id := m.item(r)
	done := func(do func() error, status string) tea.Cmd {
		return func() tea.Msg {
			if err := do(); err != nil {
				return errMsg{err}
			}
			return statusMsg{text: status}
		}
	}
	reload := func(do func() error, status string) tea.Cmd { // an own playlist's rows changed
		pid := strings.TrimPrefix(listKey, "playlist:")
		title := m.listTitle
		return func() tea.Msg {
			if err := do(); err != nil {
				return errMsg{err}
			}
			msg := m.playlistTracksCmd(deezer.Playlist{ID: pid, Name: title})()
			if tm, ok := msg.(tracksMsg); ok {
				tm.status = status
				return tm
			}
			return msg
		}
	}
	switch it.action {
	case actItemInfo:
		m.loading, m.status = true, i18n.T("Loading…")
		return m, m.navCmd(func() tea.Msg {
			info, err := engine.TrackDetails(id)
			return trackInfoMsg{info, err}
		}), true
	case actItemBan:
		return m, done(func() error { return engine.SetRecommendationBan(kind, id, true) }, i18n.T("Won't recommend it again")), true
	case actItemOffline:
		if m.keptOffline(kind, id) {
			return m, done(func() error { return engine.UnpinOffline(kind, id) }, i18n.T("Removed from offline")), true
		}
		return m, done(func() error { return engine.PinOffline(kind, id) }, i18n.T("Kept offline")), true
	case actItemPin:
		on := !m.pinned(kind, id)
		status := i18n.T("Pinned to Home")
		if !on {
			status = i18n.T("Unpinned from Home")
		}
		typ := pinTypes[kind]
		return m, tea.Batch(func() tea.Msg {
			engine.SetPinned(typ, id, on)
			return statusMsg{text: status}
		}, pinsCmd()), true
	case actItemRemove:
		pid := strings.TrimPrefix(listKey, "playlist:")
		return m, reload(func() error { return engine.RemoveFromPlaylist(pid, id) }, i18n.T("Removed from the playlist")), true
	case actItemUp, actItemDown:
		to := at - 1
		if it.action == actItemDown {
			to = at + 1
		}
		if at < 0 || to < 0 || at >= len(m.browse) || to >= len(m.browse) {
			return m, nil, true
		}
		ids := make([]string, len(m.browse))
		for i, t := range m.browse {
			ids[i] = t.ID
		}
		ids[at], ids[to] = ids[to], ids[at]
		b, _ := json.Marshal(ids)
		pid := strings.TrimPrefix(listKey, "playlist:")
		m.list.Select(to)
		return m, reload(func() error { return engine.ReorderPlaylist(pid, string(b)) }, ""), true
	case actItemCleanup:
		m.loading, m.status = true, i18n.T("Loading…")
		return m, cleanupCmd(deezer.Playlist{ID: id, Name: r.title}), true
	case actItemDescribe:
		m.plPrompt, m.plTarget, m.plReturn = plDescribe, deezer.Playlist{ID: id, Name: r.title}, m.screen
		m.search.SetValue(d.Description)
		m.search.Focus()
		m.screen = screenPlaylistPrompt
		m.status = ""
		return m, nil, true
	case actItemPrivate:
		change := fmt.Sprintf(`{"isPrivate":%t}`, !d.IsPrivate)
		return m, done(func() error { return engine.UpdatePlaylist(id, change) }, i18n.T("Saved")), true
	case actItemCollab:
		change := fmt.Sprintf(`{"isCollaborative":%t}`, !d.IsCollaborative)
		return m, done(func() error { return engine.UpdatePlaylist(id, change) }, i18n.T("Saved")), true
	case actItemPlayed:
		heard := !episodeHeard(id)
		status := i18n.T("Marked as played")
		if !heard {
			status = i18n.T("Marked as not played")
		}
		return m, done(func() error { return engine.MarkEpisodePlayed(id, heard) }, status), true
	}
	return m, nil, true
}

// episodeHeard is whether the account heard episode id (its bookmark).
func episodeHeard(id string) bool {
	marks, _ := engine.EpisodeBookmarks()
	return marks[id].Heard
}

// offlineSummary is the Offline storage setting's value: the fetch running, else how many
// tracks are stored.
func offlineSummary() string {
	if active, jobs := engine.OfflineProgress(); active {
		done, total := 0, 0
		for _, j := range jobs {
			done, total = done+j.Done, total+j.Total
		}
		return i18n.Tf("Fetching %d of %d", done, total)
	}
	n := 0
	for _, c := range engine.OfflineCollections() {
		n += c.Fetched
	}
	return i18n.Tn("%d track", "%d tracks", n)
}

// offlineMsg is the Offline storage page's rows.
type offlineMsg struct{ items []list.Item }

// offlineStorageCmd lists what is kept offline: each album and playlist with how much of it
// is stored, then the tracks kept on their own.
func offlineStorageCmd() tea.Cmd {
	return func() tea.Msg {
		var items []list.Item
		for _, c := range engine.OfflineCollections() {
			var r row
			switch c.Kind {
			case "album":
				r = albumRow(deezer.Album{ID: c.ID, Name: c.Title, ArtworkURL: c.Cover})
			case "playlist":
				r = playlistRow(deezer.Playlist{ID: c.ID, Name: c.Title, ArtworkURL: c.Cover})
			default:
				continue
			}
			r.desc = fmt.Sprintf("%d/%d", c.Fetched, c.TrackCount)
			if c.Bytes > 0 {
				r.desc += " · " + engine.SizeText(c.Bytes)
			}
			items = append(items, r)
		}
		if ts, _ := engine.OfflineTracks("track", ""); len(ts) > 0 {
			items = append(items, row{kind: rowMenu, title: i18n.T("Kept offline"), right: fmt.Sprint(len(ts)), action: actOfflineTracks})
		}
		return offlineMsg{items}
	}
}

// offlineTracksCmd opens the tracks kept offline on their own as a track list.
func offlineTracksCmd() tea.Cmd {
	return func() tea.Msg {
		ws, err := engine.OfflineTracks("track", "")
		if err != nil {
			return errMsg{err}
		}
		ts := make([]deezer.Track, len(ws))
		for i, w := range ws {
			ts[i] = engine.TrackFromWire(w)
		}
		return tracksMsg{title: i18n.T("Kept offline"), tracks: ts, list: "offline:track:"}
	}
}

// takeOverMsg is the other player's queue, to play here where it stands.
type takeOverMsg struct {
	tracks     []deezer.Track
	index      int
	positionMS int64
}

// takeOverCmd asks the account's player that plays id for its queue (engine.TakeOverJSON);
// none answering, space resumes this app's own queue as before.
func (m *Model) takeOverCmd(id string) tea.Cmd {
	return func() tea.Msg {
		var r struct {
			Tracks     []bridge.Track `json:"tracks"`
			Index      int            `json:"index"`
			PositionMS int64          `json:"positionMs"`
		}
		if js := engine.TakeOverJSON(id); js == "" || json.Unmarshal([]byte(js), &r) != nil || r.Index < 0 || r.Index >= len(r.Tracks) {
			engine.TogglePause()
			return engineDoneMsg{}
		}
		ts := make([]deezer.Track, len(r.Tracks))
		for i, w := range r.Tracks {
			ts[i] = engine.TrackFromWire(w)
		}
		return takeOverMsg{ts, r.Index, r.PositionMS}
	}
}

// describeCmd saves an own playlist's description.
func describeCmd(id, text string) tea.Cmd {
	b, _ := json.Marshal(map[string]string{"description": text})
	return playlistOpCmd(func() error { return engine.UpdatePlaylist(id, string(b)) }, i18n.T("Saved"), false)
}

// cleanupAsk is a playlist's clean-up waiting for y/n: the later copies and the tracks Deezer
// no longer streams (engine.PlaylistCleanup).
type cleanupAsk struct {
	playlist     deezer.Playlist
	ids          []string
	copies, gone int
}

func (c *cleanupAsk) question() string {
	return i18n.Tf("Remove %d copies and %d unavailable tracks from %s? (y/n)", c.copies, c.gone, c.playlist.Name)
}

// cleanupMsg is what a playlist's clean-up would remove.
type cleanupMsg struct {
	ask *cleanupAsk
	err error
}

func cleanupCmd(p deezer.Playlist) tea.Cmd {
	return func() tea.Msg {
		r, err := engine.PlaylistCleanup(p.ID)
		if err != nil {
			return cleanupMsg{err: err}
		}
		ask := &cleanupAsk{playlist: p, copies: len(r.Duplicates), gone: len(r.Unavailable)}
		for _, t := range append(r.Duplicates, r.Unavailable...) {
			ask.ids = append(ask.ids, t.ID)
		}
		return cleanupMsg{ask: ask}
	}
}

// importCSVCmd makes a playlist of the CSV file at path, named after the file.
func importCSVCmd(path string) tea.Cmd {
	return func() tea.Msg {
		b, err := os.ReadFile(path)
		if err != nil {
			return playlistOpMsg{err: err}
		}
		r, err := engine.ImportPlaylistCSV(string(b), strings.TrimSuffix(filepath.Base(path), filepath.Ext(path)))
		if err != nil {
			return playlistOpMsg{err: err}
		}
		return playlistOpMsg{status: r.Line, refresh: true}
	}
}

// trackInfoRows are a track's details as the page's rows.
func trackInfoRows(t bridge.TrackInfo) []list.Item {
	var items []list.Item
	info := func(label, value string) {
		if value != "" && value != "0" {
			items = append(items, row{kind: rowInfo, title: label, right: value})
		}
	}
	for _, a := range t.Artists {
		info(i18n.T("Artist"), a.Name)
	}
	info(i18n.T("Album"), t.Album.Title)
	info(i18n.T("Track number"), fmt.Sprint(t.TrackNumber))
	info(i18n.T("Length"), fmtMS(t.DurationMS))
	info(i18n.T("Release date"), t.ReleaseDate)
	if t.BPM > 0 {
		info("BPM", fmt.Sprintf("%.0f", t.BPM))
	}
	info("ISRC", t.ISRC)
	info("©", t.Copyright)
	// The engine's lines: the loudness and what ReplayGain does to it, the player's volume.
	for _, l := range []string{t.LoudnessLine, t.VolumeLine} {
		if l != "" {
			items = append(items, row{kind: rowInfo, title: l})
		}
	}
	if len(t.Contributors) > 0 {
		items = withSection(items, i18n.T("Credits"))
		for _, c := range t.Contributors {
			info(c.RoleKey, strings.Join(c.Names, ", "))
		}
	}
	return items
}
