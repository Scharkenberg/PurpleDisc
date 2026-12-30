package ui

// Home's greeting, pins and top lists, and the favorite albums, artists and podcasts, with
// their filter and kept sort, as the other apps' Home and Library have them.

import (
	"slices"
	"strings"
	"time"

	"charm.land/bubbles/v2/list"
	tea "charm.land/bubbletea/v2"

	"github.com/Scharkenberg/PurpleDisc/v4/internal/deezer"
	"github.com/Scharkenberg/PurpleDisc/v4/internal/engine"
	"github.com/Scharkenberg/PurpleDisc/v4/internal/i18n"
	"github.com/Scharkenberg/PurpleDisc/v4/internal/listens"
	"github.com/Scharkenberg/PurpleDisc/v4/internal/xscript"
)

// Home's rows beyond the menu (rowMenu actions).
const (
	actTopTracks menuAction = 2000 + iota
	actTopAlbums
	actLibAlbums
	actLibArtists
	actLibPodcasts
)

// searchKinds are F's steps over search results; 0 is all of them.
var searchKinds = []string{"", "Tracks", "Artists", "Albums", "Playlists", "Stations"}

// searchRows are a search's rows: the top result and every kind (kind 0), or one kind.
func searchRows(msg searchMsg, kind int) []list.Item {
	var items []list.Item
	if r, ok := bestRow(msg.best, msg.results); ok && kind == 0 {
		items = append(withSection(items, i18n.T("Top result")), r, sectionRow(""))
	}
	if kind == 0 || kind == 1 {
		for _, t := range msg.results.Tracks {
			items = append(items, trackRow(t))
		}
	}
	if kind == 0 || kind == 2 {
		for _, a := range msg.results.Artists {
			items = append(items, artistRow(a))
		}
	}
	if kind == 0 || kind == 3 {
		for _, a := range msg.results.Albums {
			items = append(items, albumRow(a))
		}
	}
	if kind == 0 || kind == 4 {
		for _, p := range msg.results.Playlists {
			items = append(items, playlistRow(p))
		}
	}
	if (kind == 0 || kind == 5) && len(msg.stations) > 0 {
		if kind == 0 {
			items = withSection(items, i18n.T("Stations"))
		}
		for _, st := range msg.stations {
			items = append(items, stationRow(st))
		}
	}
	return items
}

// pageMsg is a page of rows to show as a menu list.
type pageMsg struct {
	title string
	items []list.Item
	key   string // "library:<kind>" for a favorites list the filter and sort apply to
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

// homeExtras are Home's rows after the update and resume rows: the top lists and the
// favorites, then (without the sidebar, which lists them) the pins.
func (m *Model) homeExtras(sidebar bool) []list.Item {
	items := []list.Item{
		row{kind: rowMenu, glyph: "▲", title: i18n.T("Top tracks"), action: actTopTracks},
		row{kind: rowMenu, glyph: "▲", title: i18n.T("Top albums"), action: actTopAlbums},
		row{kind: rowMenu, glyph: "●", title: i18n.T("Albums"), desc: i18n.T("favorites"), action: actLibAlbums},
		row{kind: rowMenu, glyph: "♪", title: i18n.T("Artists"), desc: i18n.T("favorites"), action: actLibArtists},
		row{kind: rowMenu, glyph: "○", title: i18n.T("Podcasts"), desc: i18n.T("favorites"), action: actLibPodcasts},
	}
	if sidebar || len(m.pins) == 0 {
		return items
	}
	items = withSection(items, i18n.T("Pinned"))
	for _, p := range m.pins {
		if r, ok := pinRow(p); ok {
			items = append(items, r)
		}
	}
	return items
}

// pinRow is a pinned item as the row that opens it.
func pinRow(p deezer.SearchHistoryItem) (row, bool) {
	switch strings.ToLower(p.Type) {
	case "album":
		return albumRow(deezer.Album{ID: p.ID, Name: p.Title, ArtworkURL: p.Picture}), true
	case "playlist":
		return playlistRow(deezer.Playlist{ID: p.ID, Name: p.Title, ArtworkURL: p.Picture}), true
	case "artist":
		return artistRow(deezer.ArtistInfo{ID: p.ID, Name: p.Title}), true
	case "podcast":
		return podcastRow(deezer.Podcast{ID: p.ID, Name: p.Title}), true
	case "track":
		return trackRow(deezer.Track{ID: p.ID, Name: p.Title, ArtworkURL: p.Picture}), true
	}
	return row{}, false
}

// homeAction runs Home's rows of this file; false for any other row.
func (m *Model) homeAction(it row) (tea.Model, tea.Cmd, bool) {
	load := func(cmd tea.Cmd) (tea.Model, tea.Cmd, bool) {
		m.loading, m.status = true, i18n.T("Loading…")
		return m, m.navCmd(cmd), true
	}
	switch it.action {
	case actTopTracks:
		return load(func() tea.Msg {
			ch, err := engine.Charts("0")
			if err != nil {
				return errMsg{err}
			}
			return tracksMsg{title: i18n.T("Top tracks"), tracks: ch.Tracks, ctx: listens.Context{Type: "tops_track", ID: "0"}}
		})
	case actTopAlbums:
		return load(albumsCmd(i18n.T("Top albums"), func() ([]deezer.Album, error) {
			ch, err := engine.Charts("0")
			if err != nil {
				return nil, err
			}
			return ch.Albums, nil
		}))
	case actLibAlbums, actLibArtists, actLibPodcasts:
		kind := map[menuAction]string{actLibAlbums: "album", actLibArtists: "artist", actLibPodcasts: "podcast"}[it.action]
		return load(libraryCmd(kind, it.title))
	}
	return m, nil, false
}

// libraryCmd reads the favorites of kind as a page.
func libraryCmd(kind, title string) tea.Cmd {
	return func() tea.Msg {
		li, err := engine.Library(kind)
		if err != nil {
			return errMsg{err}
		}
		var items []list.Item
		for _, a := range li.Albums {
			items = append(items, albumRow(a))
		}
		for _, a := range li.Artists {
			items = append(items, artistRow(a))
		}
		for _, p := range li.Podcasts {
			items = append(items, podcastRow(p))
		}
		return pageMsg{title: title, items: items, key: "library:" + kind}
	}
}

// showPage shows a page; a favorites list keeps its rows for the filter and its kept sort.
func (m *Model) showPage(msg pageMsg) (tea.Model, tea.Cmd) {
	mm, cmd := m.showMenuList(msg.title, msg.items)
	if msg.key != "" {
		m.libRows = msg.items
		m.listKey, m.listTitle, m.filterText, m.sortKey = msg.key, msg.title, "", engine.ListSort(msg.key)
		if m.sortKey != "" {
			m.filterList()
		}
	}
	return mm, cmd
}

// filterLibrary is filterList for a favorites list: the rows whose title holds the text (any
// script, accents aside), A to Z when sorted by title, else newest first as Deezer lists them.
func (m *Model) filterLibrary() []list.Item {
	var out []list.Item
	for _, it := range m.libRows {
		if r := it.(row); m.filterText == "" || engine.MatchText(m.filterText, r.title) > 0 {
			out = append(out, it)
		}
	}
	if m.sortKey == "title" {
		slices.SortStableFunc(out, func(a, b list.Item) int {
			return strings.Compare(xscript.Fold(a.(row).title), xscript.Fold(b.(row).title))
		})
	}
	return out
}
