package ui

import (
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/Scharkenberg/PurpleDisc/v4/internal/deezer"
	"github.com/Scharkenberg/PurpleDisc/v4/internal/engine"
	"github.com/Scharkenberg/PurpleDisc/v4/internal/i18n"
)

// sideEntry is a line of the sidebar: a group's heading (group set) or a page (r, or Home).
type sideEntry struct {
	group string
	home  bool
	r     row
}

// sideEntries are the sidebar's lines, the groups every app uses: Home, Library, Discover; made
// again only when the language changes (they are read per frame and per key).
func (m *Model) sideEntries() []sideEntry {
	if lang := i18n.Locale(); m.sideCache == nil || m.sideLang != lang {
		m.sideCache, m.sideLang = m.makeSideEntries(), lang
	}
	return m.sideCache
}

func (m *Model) makeSideEntries() []sideEntry {
	e := func(glyph, title string, a menuAction) sideEntry {
		return sideEntry{r: row{kind: rowMenu, glyph: glyph, title: title, action: a}}
	}
	es := []sideEntry{
		{home: true, r: row{glyph: "⌂", title: i18n.T("Home")}},
		{group: i18n.T("Library")},
		e("♥", i18n.T("Liked Songs"), actLiked),
		e("≡", i18n.T("My playlists"), actPlaylists),
		e("○", i18n.T("Podcasts"), actPodcasts),
		e("◷", i18n.T("History"), actStats),
		{r: row{kind: rowMenu, glyph: "♪", title: engine.Text("recapsTitle", ""), action: actMonths}},
		{group: i18n.T("Discover")},
		e("♫", "Flow", actFlow),
		e("▲", i18n.T("Charts"), actCharts),
		e("●", i18n.T("New releases"), actReleases),
		e("•", i18n.T("Live radio"), actRadio),
		e("◇", i18n.T("Music Together"), actGroups),
	}
	// What the account pinned to Home, as on the other apps.
	var pins []sideEntry
	for _, p := range m.pins {
		var r row
		switch strings.ToLower(p.Type) {
		case "album":
			r = row{kind: rowAlbum, album: deezer.Album{ID: p.ID, Name: p.Title}}
		case "playlist":
			r = row{kind: rowPlaylist, playlist: deezer.Playlist{ID: p.ID, Name: p.Title}}
		case "artist":
			r = row{kind: rowArtist, artist: deezer.ArtistInfo{ID: p.ID, Name: p.Title}}
		default:
			continue
		}
		r.glyph, r.title = "•", p.Title
		pins = append(pins, sideEntry{r: r})
	}
	if len(pins) > 0 {
		es = append(es, sideEntry{group: i18n.T("Pinned")})
		es = append(es, pins...)
	}
	return es
}

// pinsMsg is what the account pinned to Home.
type pinsMsg []deezer.SearchHistoryItem

// pinsCmd reads the pins off the update loop.
func pinsCmd() tea.Cmd {
	return func() tea.Msg {
		ps, _ := engine.Pinned()
		return pinsMsg(ps)
	}
}

// sideView is the sidebar's lines, w wide: headings bold and dim, the page last opened marked
// in the accent; while the sidebar has the focus its cursor is the selection, drawn as the
// content's selected row is (the content's then goes quiet), so one row is active at a time.
func (m *Model) sideView(w, rows int) []string {
	// The page in front marks its entry: Home on the menu, else the entry last opened from here
	// (none once the content led elsewhere).
	marked := m.sideAt
	if m.screen == screenMenu {
		marked = 0
	}
	var out []string
	for i, e := range m.sideEntries() {
		if len(out) >= rows {
			break
		}
		if e.group != "" {
			out = append(out, "", " "+dim.Bold(true).Render(strings.ToUpper(e.group)))
			continue
		}
		mark := " "
		if i == marked {
			mark = accent.Render("▌")
		}
		text := fit(e.r.glyph+" "+e.r.title, w-2)
		if m.sideFocus && i == m.sideSel {
			mark = accent.Background(selBg).Render("▌")
			text = lipgloss.NewStyle().Foreground(selFg).Background(selBg).Bold(i == marked).Render(text)
		} else if i == marked {
			text = accent.Render(text)
		}
		out = append(out, mark+text)
	}
	return out
}

// sideLine maps a sidebar line (from 0 under its top edge) to its entry, -1 for none.
func (m *Model) sideLine(y int) int {
	line := 0
	for i, e := range m.sideEntries() {
		if e.group != "" {
			line += 2
			continue
		}
		if line == y {
			return i
		}
		line++
	}
	return -1
}

// openSide opens the page of sidebar entry i, as its row in Home's menu does.
func (m *Model) openSide(i int) (tea.Model, tea.Cmd) {
	es := m.sideEntries()
	if i < 0 || i >= len(es) || es[i].group != "" {
		return m, nil
	}
	m.sideAt, m.sideSel = i, i
	if es[i].home {
		m.showMenu()
		return m, nil
	}
	return m.activateRow(es[i].r)
}

// sideKey moves the sidebar's cursor while it has the focus: up and down, enter opens,
// tab or esc gives the focus back to the content.
func (m *Model) sideKey(k string) (tea.Model, tea.Cmd, bool) {
	es := m.sideEntries()
	step := func(d int) {
		for i := m.sideSel + d; i >= 0 && i < len(es); i += d {
			if es[i].group == "" {
				m.sideSel = i
				return
			}
		}
	}
	switch k {
	case "up", "k":
		step(-1)
	case "down", "j":
		step(1)
	case "enter", "right", "l":
		m.sideFocus = false
		mm, cmd := m.openSide(m.sideSel)
		return mm, cmd, true
	case "tab", "esc", "left", "h":
		m.sideFocus = false
	case "ctrl+c", "q":
		return m, nil, false
	default:
		return m, nil, false
	}
	return m, nil, true
}
