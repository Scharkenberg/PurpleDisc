package ui

import (
	"encoding/json"
	"fmt"
	"image/color"
	"io"
	"strings"
	"time"

	"github.com/Scharkenberg/PurpleDisc/v4/internal/audio"
	"github.com/Scharkenberg/PurpleDisc/v4/internal/engine"
	"github.com/Scharkenberg/PurpleDisc/v4/internal/i18n"
	"github.com/Scharkenberg/PurpleDisc/v4/internal/version"

	"charm.land/bubbles/v2/list"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

var (
	accentColor = palettes[0].accent
	onAccent    = palettes[0].onAccent
	accent      = lipgloss.NewStyle().Foreground(palettes[0].accent).Bold(true)
	dim         = lipgloss.NewStyle().Foreground(palettes[0].dim)
	latinLine   = dim.Italic(true) // a lyrics line spelled in Latin letters, under the line
	barEmpty    = lipgloss.NewStyle().Foreground(palettes[0].empty)
	barEmptyCol = palettes[0].empty
	statusSty   = lipgloss.NewStyle().Foreground(palettes[0].status)
	selBg       = palettes[0].sel
	selFg       = hexCol("#F0F0F0") // text on the selection and the surfaces (applyTheme)
)

// chip draws s padded by a space on each side on background bg: the header's title
// and view (on the accent), the footer's badges (on the selection background).
func chip(s string, bg hexCol) string {
	fg := color.Color(selFg) // the theme's text on its surfaces: dark on a light terminal
	if bg == accentColor {
		fg = onAccent
	}
	return lipgloss.NewStyle().Foreground(fg).Background(bg).Bold(bg == accentColor).Render(" " + s + " ")
}

// views are the header's view switches: the key that opens each, its label and screen.
var views = []struct {
	key, label string
	s          screen
}{{"", "Browse", screenList}, {"c", "Playing", screenNowPlaying}, {"u", "Queue", screenQueue}, {"l", "Lyrics", screenLyrics}}

func viewLabel(i int) string {
	if views[i].key == "" {
		return i18n.T(views[i].label)
	}
	return views[i].key + " " + i18n.T(views[i].label)
}

// hints are the keys of each screen, shown on the footer's last row.
var hints = map[screen]string{
	screenMenu:           "enter open · / search · , settings · ? help · q quit",
	screenList:           "enter play · e queue · E next · f like · a add · m radio · / search · , settings · ? help",
	screenSettings:       "enter choose · esc back",
	screenDevices:        "enter choose · esc back",
	screenPlaylistPick:   "enter choose · esc back",
	screenRemote:         "enter choose · esc back",
	screenSearch:         "enter search · ↑↓ recent · ^d forget · esc cancel",
	screenPlaylistPrompt: "enter save · esc cancel",
	screenNowPlaying:     "space pause · n/p next/prev · ←/→ seek · f like · b album · m radio · esc back",
	screenLyrics:         "space pause · n/p next/prev · ←/→ seek · f like · b album · m radio · esc back",
	screenQueue:          "enter play · x remove · J/K move · m radio · esc back",
	screenHelp:           "↑/↓ scroll · esc back",
	screenCredits:        "enter check for updates · esc back",
	screenRemoteInput:    "enter connect · esc cancel",
	screenWebRemote:      "enter on/off · a control API on/off · t set token · p require pairing · d pair a device · esc back",
}

// layout is the frame's geometry; drawing and the mouse both read it.
type layout struct {
	top    int      // first body row: 1, or 2 under the header's rule (from 30 rows)
	rows   int      // body rows
	main   int      // width of the screen's column
	panel  int      // width of the side panel right of main and its │, 0 when none
	head   int      // column header rows above a track list or the queue (0 or 1)
	footer int      // footer rows: progress, now playing and the hint; no hint under 8 rows
	bar    int      // row of the progress bar
	barX   int      // first column of the bar
	barW   int      // width of the bar
	narrow bool     // under 60 columns: no descriptions, no view switches
	tabs   [][2]int // first and last+1 column of each view switch; nil when not shown
	framed bool     // the framed form (frame.go): panels and the player bar in boxes
	nowW   int      // framed: the width of what plays, left of the progress in the bar's row
	side   int      // framed: the sidebar's width at the left, 0 when none; the content starts there
	trX    int      // framed: the transport's first column in the bar's row
	now    string   // framed: what plays and the badges, as the bar's row draws them
	badges string
}

// shown is the screen whose body is drawn: the search and title inputs leave the
// screen they were opened from under them.
func (m *Model) shown() screen {
	switch m.screen {
	case screenSearch:
		return m.searchReturn
	case screenPlaylistPrompt:
		return m.plReturn
	}
	return m.screen
}

// layout computes the geometry for the window's size and the screen in front.
func (m *Model) layout() layout {
	w, h := max(1, m.width), max(1, m.height)
	if !m.sr && w >= 60 && h >= 12 {
		return m.framedLayout(w, h)
	}
	l := layout{top: 1, main: w, footer: 3, narrow: w < 60}
	if h < 8 {
		l.footer = 2
	}
	if h >= 30 {
		l.top = 2
	}
	l.rows = max(0, h-l.top-l.footer)
	l.bar = h - l.footer
	s := m.shown()
	if w >= 100 && l.rows >= 16 && s != screenNowPlaying {
		l.panel = min(max(w/3, 32), 48)
		l.main = w - l.panel - 1
	}
	if (s == screenList && m.hasTrackRows()) || (s == screenQueue && m.queueLen() > 0) {
		l.head = 1
	}
	tw := lipgloss.Width(fmtMS(m.ev.durMS))
	l.barX, l.barW = tw+2, w-2*tw-4

	tabsW := len(views) - 1
	for i := range views {
		tabsW += lipgloss.Width(viewLabel(i)) + 2
	}
	if l.narrow || w < tabsW+20 || m.screen == screenSearch || m.screen == screenPlaylistPrompt ||
		m.screen == screenRemoteInput || m.ctrlEditToken || m.list.FilterState() == list.Filtering {
		return l
	}
	x := w - 1 - tabsW
	for i := range views {
		lw := lipgloss.Width(viewLabel(i)) + 2
		l.tabs = append(l.tabs, [2]int{x, x + lw})
		x += lw + 1
	}
	return l
}

// framedLayout is the framed form's geometry: row 0 the panels' top edge (with the view
// switches in the content panel's), the body under it, the panels' bottom edge, then the
// player bar's box (edge, now playing, progress, the keys in the bottom edge).
func (m *Model) framedLayout(w, h int) layout {
	l := layout{top: 1, main: w, footer: 3, framed: true}
	l.rows = max(0, h-1-l.footer)
	l.bar = h - 2
	s := m.shown()
	// Sidebar from 110 columns, now playing from 100; the content keeps about 56.
	if w >= 110 && l.rows >= 12 {
		l.side = min(26, max(22, w/6))
	}
	if w >= 100 && l.rows >= 12 && s != screenNowPlaying {
		l.panel = min(max((w-l.side)/3, 30), 44)
	}
	l.main = w - l.side - l.panel
	if (s == screenList && m.hasTrackRows()) || (s == screenQueue && m.queueLen() > 0) {
		l.head = 1
		if s == screenList && m.collHead(l.rows) {
			l.head += m.collHeadHeight(l.rows)
		}
	}
	if m.isPicker() { // the list in a box from the body's second row: its border, then the rows
		l.head = 2
	}
	if s == screenMenu && m.tilesOn(l.rows) { // Home's tiles above its rows
		l.head = tilesRows
	}
	// The bar's row: what plays (a third of the width at most), the times around the progress,
	// then the badges.
	tw := lipgloss.Width(fmtMS(m.ev.durMS))
	l.now, l.badges = m.nowParts() // drawn from here too, not built twice
	badges := l.badges
	l.nowW = min(max(16, (w-2)/3), 44)
	l.trX = 2 + l.nowW + 1 // the transport after what plays: previous, play or pause, next
	l.barX = l.trX + transportW + 1 + tw + 1
	l.barW = max(0, w-2-l.nowW-1-transportW-1-2*tw-2-lipgloss.Width(badges)-2)
	tabsW := len(views) - 1
	for i := range views {
		tabsW += lipgloss.Width(viewLabel(i)) + 2
	}
	if l.main < tabsW+16 || m.screen == screenSearch || m.screen == screenPlaylistPrompt ||
		m.screen == screenRemoteInput || m.ctrlEditToken || m.list.FilterState() == list.Filtering {
		return l
	}
	x := l.side + l.main - 1 - tabsW
	for i := range views {
		lw := lipgloss.Width(viewLabel(i)) + 2
		l.tabs = append(l.tabs, [2]int{x, x + lw})
		x += lw + 1
	}
	return l
}

// seekAt maps column x of the progress bar to a position in a track dur ms long.
func (l layout) seekAt(x int, dur int64) (int64, bool) {
	if dur <= 0 || l.barW < 2 || x < l.barX || x >= l.barX+l.barW {
		return 0, false
	}
	return dur * int64(x-l.barX) / int64(l.barW), true
}

// hasTrackRows reports whether the list shows track rows, which get a column header.
func (m *Model) hasTrackRows() bool { return m.memoRows().hasTracks }

// rowsMemo is what layout asks of the list per frame and per click, kept while the list's
// rows (their backing array, count and filter) are the same.
type rowsMemo struct {
	first              *list.Item
	n, vis             int
	hasTracks, twoLine bool
}

// memoRows walks the list only when its rows changed.
func (m *Model) memoRows() rowsMemo {
	items, vis := m.list.Items(), m.list.VisibleItems()
	var first *list.Item
	if len(vis) > 0 {
		first = &vis[0]
	}
	if mm := m.rowsMemo; mm.first == first && mm.n == len(items) && mm.vis == len(vis) && first != nil {
		return mm
	}
	mm := rowsMemo{first: first, n: len(items), vis: len(vis)}
	for _, it := range vis {
		if it.(row).kind == rowTrack {
			mm.hasTracks = true
			break
		}
	}
	n := 0
	mm.twoLine = true
	for _, it := range items {
		switch it.(row).kind {
		case rowAlbum, rowPlaylist, rowArtist, rowPodcast, rowEpisode:
			n++
		case rowSection:
		default:
			mm.twoLine = false
		}
	}
	mm.twoLine = mm.twoLine && n > 0
	m.rowsMemo = mm
	return mm
}

// View renders the whole screen: the header row (and its rule from 30 rows), the
// body with the side panel when it fits, and the footer.
// View is the frame: full screen with mouse reporting, or inline without it in screen-reader
// mode (Bubble Tea v2 takes both from the view, not from program options).
func (m *Model) View() tea.View {
	v := tea.NewView(m.render())
	if !m.sr {
		v.AltScreen = true
		v.MouseMode = tea.MouseModeCellMotion
	}
	return v
}

// render is the frame's text.
func (m *Model) render() string {
	if m.sr {
		return m.srView()
	}
	if m.width <= 0 || m.screen == screenLoading || m.screen == screenNoInternet {
		return m.splashView()
	}
	l := m.layout()
	if l.framed {
		return m.renderFramed(l)
	}
	m.twoLine = false
	w := max(1, m.width)
	m.list.SetSize(l.main, max(1, l.rows-l.head))
	lines := []string{m.header(l)}
	if l.top == 2 {
		lines = append(lines, dim.Render(strings.Repeat("─", w)))
	}
	if l.rows > 0 {
		body := strings.Split(padTo(strings.Split(m.body(m.screen, l), "\n"), l.rows), "\n")
		if l.panel > 0 {
			panel := strings.Split(padTo(strings.Split(m.panelView(l), "\n"), l.rows), "\n")
			for i, b := range body {
				b = ansi.Truncate(b, l.main, "")
				body[i] = b + strings.Repeat(" ", l.main-ansi.StringWidth(b)) + dim.Render("│") + panel[i]
			}
		}
		lines = append(lines, body...)
	}
	lines = append(lines, m.progressBar(l), m.nowLine())
	if l.footer == 3 {
		lines = append(lines, m.hintLine())
	}
	lines = lines[max(0, len(lines)-max(1, m.height)):]
	for i, s := range lines {
		lines[i] = ansi.Truncate(s, w, "")
	}
	return strings.Join(lines, "\n")
}

// centered places each line in the middle of width w.
func centered(w int, lines ...string) []string {
	for i, s := range lines {
		lines[i] = lipgloss.PlaceHorizontal(max(1, w), lipgloss.Center, ansi.Truncate(s, max(1, w), "…"))
	}
	return lines
}

// splashView is the login and no-internet screen: the mark, wordmark, spinner and
// status centered.
func (m *Model) splashView() string {
	spin := ""
	if m.loading {
		spin = m.spinner.View()
	}
	text := []string{accent.Render("Purple Disc"), "", spin}
	if m.screen == screenNoInternet {
		hint := i18n.T("r to retry") + "  ·  " + i18n.T("q to quit")
		if len(engine.OfflineCollections()) > 0 { // the music kept offline plays without a network
			hint = i18n.T("r to retry") + "  ·  " + i18n.T("o to play offline") + "  ·  " + i18n.T("q to quit")
		}
		if m.loading {
			hint = i18n.T("Reconnecting…")
		}
		text = append(text, statusSty.Render(i18n.T("No internet connection")), "",
			i18n.T("Check your connection and try again."), "", dim.Render(hint))
	} else {
		text = append(text, statusSty.Render(m.status))
	}
	w, h := max(1, m.width), max(1, m.height)
	var lines []string
	if r := min(8, h-len(text)-1, (w-2)/2); r >= 3 {
		lines = append(strings.Split(markView(r), "\n"), "")
	}
	lines = append(lines, text...)
	out := make([]string, max(0, (h-len(lines))/2), h)
	return padTo(append(out, centered(w, lines...)...), h)
}

// header is the top row: the screen's title as a chip or its input on the left, the
// view switches on the right with the one in front as a chip.
func (m *Model) header(l layout) string {
	var left string
	switch {
	case m.screen == screenSearch:
		m.search.Placeholder = i18n.T("Search Deezer…")
		if m.searchPodcast {
			m.search.Placeholder = i18n.T("Podcasts")
		}
		left = accent.Render("/ ") + m.search.View()
	case m.screen == screenPlaylistPrompt:
		left = accent.Render(m.promptLabel()+": ") + m.search.View()
	case m.onListScreen() && m.list.FilterState() == list.Filtering:
		left = m.list.FilterInput.View()
	case m.onListScreen():
		left = chip(m.list.Title, accentColor)
		if n := len(m.list.VisibleItems()); n > 0 {
			left += dim.Render(fmt.Sprintf("  %d/%d", m.list.Index()+1, n))
		}
	case m.screenTitle() != "":
		left = chip(m.screenTitle(), accentColor)
	}
	if l.tabs == nil {
		return " " + left
	}
	x := l.tabs[0][0]
	left = ansi.Truncate(" "+left, x-2, "…")
	out := left + strings.Repeat(" ", x-lipgloss.Width(left))
	for i, v := range views {
		if i > 0 {
			out += " "
		}
		if m.screen == v.s || (i == 0 && m.onListScreen()) {
			out += chip(viewLabel(i), accentColor)
		} else {
			out += dim.Render(" " + viewLabel(i) + " ")
		}
	}
	return out
}

// screenTitle names the screens that do not show a list.
func (m *Model) screenTitle() string {
	switch m.screen {
	case screenNowPlaying:
		return i18n.T("Now playing")
	case screenQueue:
		return i18n.Tn("Queue (%d track)", "Queue (%d tracks)", m.queueLen())
	case screenLyrics:
		return i18n.T("Lyrics")
	case screenHelp:
		return i18n.T("Keybindings")
	case screenCredits:
		return i18n.T("About")
	case screenRemoteInput:
		return i18n.T("Connect")
	case screenWebRemote:
		return i18n.T("Web remote")
	}
	return ""
}

// body renders screen s in the layout's main column.
func (m *Model) body(s screen, l layout) string {
	switch s {
	case screenSearch:
		return m.body(m.searchReturn, l)
	case screenPlaylistPrompt:
		return m.body(m.plReturn, l)
	case screenNowPlaying:
		return m.nowPlayingView(l)
	case screenCredits:
		return m.creditsView(l.main)
	case screenQueue:
		return m.queueView(l.rows, l.main)
	case screenLyrics:
		return m.lyricsView(l.rows, l.main)
	case screenHelp:
		return m.helpView(l.rows, l.main)
	case screenRemoteInput:
		return m.remoteEntryView(l.rows)
	case screenWebRemote:
		return m.webRemoteView(l.rows, l.main)
	}
	if s == screenMenu && l.head == tilesRows {
		return strings.Join(m.tilesView(l.main), "\n") + "\n" + m.list.View()
	}
	if l.head > 1 { // an album's or playlist's header above its column header
		m.compactHead = l.head == 2
		return strings.Join(m.collHeaderView(l.main), "\n") + "\n" + m.columnHeader(l.main, 3) + "\n" + m.list.View()
	}
	if l.head == 1 {
		return m.columnHeader(l.main, 3) + "\n" + m.list.View()
	}
	return m.list.View()
}

// pairs lays label and value rows in two columns: the dim labels, the values one
// column after the longest label.
func pairs(rows [][2]string) []string {
	w := 0
	for _, r := range rows {
		w = max(w, ansi.StringWidth(r[0]))
	}
	out := make([]string, len(rows))
	for i, r := range rows {
		out[i] = " " + dim.Render(r[0]+strings.Repeat(" ", w-ansi.StringWidth(r[0])+1)) + r[1]
	}
	return out
}

// Version is the app version, set from main at startup (defaults to the
// release number so library users get the right value without main).
var Version = version.Number

func (m *Model) creditsView(width int) string {
	lines := centered(width, append(strings.Split(markView(6), "\n"),
		accent.Render("Purple Disc for Deezer")+dim.Render(" "+Version),
		dim.Render(i18n.T("Unofficial open-source client for Deezer.")), "")...)
	lines = append(lines, pairs([][2]string{
		{"", i18n.T("by Scharkenberg, based on OpenDeezer by Cycl0o0")},
		{i18n.T("Built with:"), "Bubble Tea / Bubbles / Lip Gloss — Charm"},
		{"", "miniaudio (malgo) — David Reid / gen2brain · oto — Ebitengine"},
		{"", "minimp3 — lieff (CC0) · dr_flac — David Reid (public domain)"},
		{"", "FAAD2 (GPL-2.0-or-later) · FAAC (LGPL-2.1-or-later) · x/crypto — Go authors"},
		{"", "Code from FAAD2 is copyright (c) Nero AG, www.nero.com"},
	})...)
	lines = append(lines, "",
		" "+dim.Render(i18n.T("Audio is decrypted and decoded on this device. Your ARL goes only to Deezer.")),
		" "+dim.Render(i18n.T("AGPL-3.0. Not affiliated with Deezer.")), "")
	switch {
	case m.updateChecking:
		lines = append(lines, " "+statusSty.Render(i18n.T("Checking for updates…")))
	case m.updateInfo.HasUpdate:
		lines = append(lines, " "+statusSty.Render(i18n.Tf("Update available: v%s", m.updateInfo.Latest)))
	case m.updateChecked:
		lines = append(lines, " "+dim.Render(i18n.T("You're on the latest version.")))
	}
	return strings.Join(lines, "\n")
}

// trackText is the current track's title, artist, album and codec, then Next and the
// upcoming tracks that fit in rows lines (none when upcoming is false).
func (m *Model) trackText(title lipgloss.Style, rows int, upcoming bool) []string {
	t, _ := m.nowTrack()
	name := title.Render(t.Name)
	// A liked track shows its heart here too, as in every track row and the player bar.
	if k := engine.HeartKey(engine.NowKind(), t.ID); k != "" && m.favorite(k) {
		name += " " + accent.Render("♥")
	}
	text := []string{name, t.ArtistLine(), dim.Render(t.AlbumName)}
	if name, artist, station, ok := m.liveNow(); ok {
		// A station: what it plays now, its artist, the station and LIVE.
		if name == "" {
			name = station
		}
		text = []string{title.Render(name)}
		if artist != "" {
			text = append(text, artist)
		}
		text = append(text, dim.Render(station+" · "+m.liveTimes()))
	}
	if m.ev.chip != "" {
		text = append(text, dim.Render(m.ev.chip))
	}
	if next := m.queueTracks()[min(len(m.queueTracks()), m.queueIndex()+1):]; upcoming && len(next) > 0 && rows-len(text) > 2 {
		text = append(text, "", dim.Render(i18n.T("Next")))
		for _, n := range next[:min(len(next), rows-len(text))] {
			line := n.Name
			if a := n.ArtistLine(); a != "" { // a station has no artist
				line += " · " + a
			}
			if m.liked(n.ID) {
				line += " ♥"
			}
			text = append(text, dim.Render(line))
		}
	}
	return text
}

// coverOr is the cover cols×rows cells wide, or the line that says why there is none.
func (m *Model) coverOr(cols, rows int) string {
	if c := m.coverAt(cols, rows); c != "" {
		return c
	}
	switch {
	case !artworkSupported():
		return dim.Render(i18n.T("(covers need a 256-color terminal)"))
	case m.isPlaying():
		return dim.Render(i18n.T("(loading cover…)"))
	}
	return dim.Render(i18n.T("(no cover)"))
}

// nowPlayingView centers the cover and the track's text as one block in the body: the
// text beside the cover and centered on it, or under it below 60 columns.
func (m *Model) nowPlayingView(l layout) string {
	if _, ok := m.nowTrack(); !ok {
		return strings.Join(centered(l.main, dim.Render(i18n.T("Nothing playing."))), "\n")
	}
	var block string
	if l.narrow {
		r := min(max(0, l.rows-8), (l.main-2)/2)
		text := m.trackText(accent, l.rows-r-1, true)
		block = lipgloss.JoinVertical(lipgloss.Center, m.coverOr(2*r, r), "", strings.Join(text, "\n"))
	} else {
		r := min(l.rows, l.main/4)
		text := m.trackText(accent, l.rows, true)
		block = lipgloss.JoinHorizontal(lipgloss.Center, m.coverOr(2*r, r), "   ", strings.Join(text, "\n"))
	}
	return lipgloss.Place(l.main, l.rows, lipgloss.Center, lipgloss.Center, block)
}

// panelView is the side panel: while a track plays its cover and text, otherwise the
// mark, the account and the latest local listening history.
func (m *Model) panelView(l layout) string {
	w := l.panel
	var lines []string
	if _, ok := m.nowTrack(); ok && m.isPlaying() {
		r := min((w-2)/2, l.rows-6)
		if c := m.coverAt(2*r, r); c != "" {
			lines = append(strings.Split(c, "\n"), "")
		}
		title := accent
		if m.tint != "" {
			title = lipgloss.NewStyle().Foreground(m.tint).Bold(true)
		}
		lines = append(lines, m.trackText(title, l.rows-len(lines), m.shown() != screenQueue)...)
	} else {
		lines = centered(w-2, append(strings.Split(markView(6), "\n"), accent.Render("Purple Disc"), "")...)
		if m.acct.Name != "" {
			lines = append(lines, m.acct.Name)
		}
		if m.acct.Offer != "" {
			lines = append(lines, dim.Render(m.acct.Offer))
		}
		if n := l.rows - len(lines) - 2; n > 0 {
			if es := m.recent[:min(n, len(m.recent))]; len(es) > 0 {
				lines = append(lines, "", accent.Render(i18n.T("Recently played")))
				for _, e := range es {
					lines = append(lines, joinDot(e.Title, dim.Render(e.Artist)))
				}
			}
		}
	}
	for i, s := range lines {
		lines[i] = " " + ansi.Truncate(s, w-2, "…")
	}
	return strings.Join(lines, "\n")
}

// padTo joins lines and pads with blanks to fill n rows.
func padTo(lines []string, n int) string {
	if n < 1 {
		n = 1
	}
	rendered := strings.Split(strings.Join(lines, "\n"), "\n")
	if len(rendered) > n {
		rendered = rendered[:n]
	}
	for len(rendered) < n {
		rendered = append(rendered, "")
	}
	return strings.Join(rendered, "\n")
}

// progressBar is the footer's first row: position, the bar with its knob, length. While
// a track plays the filled part takes the cover's tint.
func (m *Model) progressBar(l layout) string {
	pos, dur := m.ev.posMS, m.ev.durMS
	length := fmtMS(dur)
	at := fmt.Sprintf("%*s", len(length), fmtMS(pos))
	if _, _, _, live := m.liveNow(); live {
		// A station has no position: LIVE where the time stands, an empty bar.
		at, length, pos, dur = m.liveTimes(), "", 0, 0
	}
	if l.barW < 2 {
		return " " + at + " " + length
	}
	filled := 0
	if dur > 0 {
		filled = min(max(0, int(int64(l.barW)*pos/dur)), l.barW-1)
	}
	fill := lipgloss.NewStyle().Foreground(accentColor)
	if m.tint != "" && m.isPlaying() {
		fill = fill.Foreground(m.tint)
	}
	return " " + at + " " + fill.Render(strings.Repeat("━", filled)+"●") +
		barEmpty.Render(strings.Repeat("─", l.barW-1-filled)) + " " + length
}

// stateGlyph is the player's state: playing, paused, loading (the spinner), error.
func (m *Model) stateGlyph() string {
	switch m.ev.state {
	case audio.Paused:
		return "‖"
	case audio.Loading:
		return m.spinner.View()
	case audio.Errored:
		return "!" // the error itself is in the status line (tick)
	}
	return "►"
}

// nowLine is the footer's second row: state glyph, title and artist on the left, the
// badges that are on at the right as chips.
func (m *Model) nowLine() string {
	left, right := m.nowParts()
	left = ansi.Truncate(" "+left, max(0, m.width-lipgloss.Width(right)-3), "…")
	return left + strings.Repeat(" ", max(1, m.width-1-lipgloss.Width(left)-lipgloss.Width(right))) + right
}

// nowParts is what plays (state glyph, title, artist) and the badges that are on.
func (m *Model) nowParts() (string, string) {
	st := m.ev.state
	cur, hasCur := m.nowTrack()
	var left string
	var badges []string
	if hasCur && (m.isPlaying() || st == audio.Playing || st == audio.Paused || st == audio.Errored) {
		left = accent.Render(m.stateGlyph()) + " " + cur.Name
		if a := cur.ArtistLine(); a != "" {
			left += dim.Render(" · " + a)
		}
		if name, artist, station, ok := m.liveNow(); ok {
			line := station
			if artist != "" {
				line = artist + " · " + station
			}
			if name == "" {
				name, line = station, ""
			}
			left = accent.Render(m.stateGlyph()) + " " + name
			if line != "" {
				left += dim.Render(" · " + line)
			}
		}
		if k := engine.HeartKey(engine.NowKind(), cur.ID); k != "" && m.favorite(k) {
			badges = append(badges, accent.Render("♥"))
		}
		if m.ev.chip != "" {
			badges = append(badges, chip(m.ev.chip, selBg))
		}
		if m.ev.preview {
			badges = append(badges, chip(i18n.T("preview"), selBg))
		}
		if engine.Private() { // a terminal has no icon font: the mark is the setting's name
			badges = append(badges, chip(i18n.T("Private session"), selBg))
		}
	} else if e := m.ev.lastErr; e != "" {
		left = dim.Render("■ " + i18n.Tf("stopped — %s", e))
	} else if t, ok := m.cur(); ok && !m.episodeMode {
		left = dim.Render("■ ") + t.Name // the restored row, ready to play
		if a := t.ArtistLine(); a != "" {
			left += dim.Render(" · " + a)
		}
	} else {
		left = dim.Render("■ " + i18n.T("nothing playing"))
	}
	if m.ev.shuffle {
		badges = append(badges, chip(i18n.T("shuffle"), selBg))
	}
	switch m.ev.repeat {
	case "all":
		badges = append(badges, chip(i18n.T("repeat"), selBg))
	case "one":
		badges = append(badges, chip(i18n.T("repeat 1"), selBg))
	}
	if m.ev.sleepOn {
		if m.ev.sleepEOT {
			badges = append(badges, chip(i18n.T("sleep end"), selBg))
		} else {
			badges = append(badges, chip(i18n.Tf("sleep %dm", int((m.ev.sleepLeftMS+59999)/60000)), selBg))
		}
	}
	// While the web remote is on, its pairing code stays in sight on every screen (the Web
	// remote page has the address and the QR code).
	if w := m.webRemote; w.on { // the code while one waits for a phone; none once one paired
		badges = append(badges, chip(strings.TrimSpace(i18n.T("Web remote")+" "+w.code), selBg))
	}
	v := int(m.ev.volume*5 + 0.5)
	badges = append(badges, chip(i18n.T("vol")+" "+strings.Repeat("▮", v)+strings.Repeat("▯", 5-v), selBg))
	return left, strings.Join(badges, " ")
}

// hintLine is the footer's last row: the status or the delete confirmation while one
// is shown, else the keys of the screen in front.
func (m *Model) hintLine() string {
	s := m.status
	switch {
	case m.signOutConfirm:
		s = signOutQuestion()
	case m.cleanup != nil:
		s = m.cleanup.question()
	case m.plConfirm:
		s = i18n.Tf("Delete playlist %s? (y/n)", m.plTarget.Name)
	case m.clearConfirm:
		s = clearQuestion()
	case m.leaveGroup != nil:
		s = leaveQuestion(*m.leaveGroup)
	}
	if s != "" {
		if m.loading {
			s = m.spinner.View() + s
		}
		return " " + statusSty.Render(ansi.Truncate(s, max(0, m.width-2), "…"))
	}
	h := i18n.T(hints[m.screen])
	if note := m.quietNote(); note != "" { // what the selection or another player says, before the keys
		h = note + " · " + h
	}
	for lipgloss.Width(h) > m.width-2 {
		i := strings.LastIndex(h, " · ")
		if i < 0 {
			h = ansi.Truncate(h, max(0, m.width-2), "…")
			break
		}
		h = h[:i]
	}
	return " " + dim.Render(h)
}

// quietNote is a dim note for the hint line, "" for none: another player of the account
// playing (while this one is not), else when the selected liked track was liked.
func (m *Model) quietNote() string {
	if m.screen == screenSettings {
		return m.settingLine()
	}
	if v := engine.ElsewhereVersion(); v != m.elseVer {
		m.elseVer = v
		var e struct {
			Track *struct {
				ID         string `json:"id"`
				Name       string `json:"name"`
				ArtistLine string `json:"artistLine"`
			} `json:"track"`
			UntilMS int64 `json:"untilMs"`
		}
		_ = json.Unmarshal([]byte(engine.ElsewhereJSON()), &e)
		m.elseTrack, m.elseID, m.elseUntil = "", "", e.UntilMS
		if e.Track != nil {
			m.elseTrack = strings.Trim(e.Track.Name+" — "+e.Track.ArtistLine, " —")
			m.elseID = e.Track.ID
		}
	}
	if m.elseUntil > time.Now().UnixMilli() && m.ev.state != audio.Playing {
		s := i18n.T("Playing in another player")
		if m.elseTrack != "" {
			s += ": " + m.elseTrack
		}
		return s + " · " + i18n.T("space to play here")
	}
	if m.screen == screenList && m.listKey == engine.ListLiked {
		if it, ok := m.list.SelectedItem().(row); ok && it.kind == rowTrack {
			return engine.LikedOn(it.track.AddedAt)
		}
	}
	return ""
}

func fmtMS(ms int64) string {
	if ms < 0 {
		ms = 0
	}
	s := ms / 1000
	return fmt.Sprintf("%d:%02d", s/60, s%60)
}

// queueWindow computes the queue view's scroll window: the first entry shown and how
// many fit. Centered on the cursor and clamped, so mouse clicks can map body rows back
// to entries.
func (m *Model) queueWindow(rows, n int) (start, visible int) {
	visible = max(1, rows)
	sel := min(max(0, m.queueSel), n-1)
	start = sel - visible/2
	start = min(start, n-visible)
	start = max(start, 0)
	return start, visible
}

// queueView lists the queued tracks as list rows with their index under the column
// header. Rows are edited in place (enter jump, x remove, J/K move; see handleKey).
func (m *Model) queueView(rows, width int) string {
	ts := m.queueTracks()
	if len(ts) == 0 {
		return dim.Render(" " + i18n.T("Queue is empty."))
	}
	m.queueSel = min(max(0, m.queueSel), len(ts)-1) // clamp after external edits
	start, visible := m.queueWindow(rows-1, len(ts))
	lines := []string{m.columnHeader(width, 7)}
	for i := start; i < len(ts) && i < start+visible; i++ {
		lines = append(lines, m.rowLine(trackRow(ts[i]), i+1, i == m.queueIndex(), i == m.queueSel, width, 0))
	}
	return strings.Join(lines, "\n")
}

// lyricsView shows lyrics centered; synced lyrics follow the playback position, the
// active line in the accent and its neighbors plain.
func (m *Model) lyricsView(bodyRows, width int) string {
	// What plays, here or on the Connect device, and its position.
	t, ok := m.nowTrack()
	pos := m.ev.posMS
	center := func(lines ...string) string { return strings.Join(centered(width, lines...), "\n") }
	if !ok {
		return center(dim.Render(i18n.T("Nothing playing.")))
	}
	header := accent.Render(t.Name) + dim.Render(" — "+t.ArtistLine())
	if m.lyrics == nil {
		return center(header, "", dim.Render(i18n.T("(loading lyrics…)")))
	}
	if m.lyricsNote != "" {
		header += "\n" + dim.Render(m.lyricsNote)
	}
	rows := max(1, bodyRows-2)

	if m.lyrics.IsSynced() {
		active := max(0, m.lyrics.Active(pos))
		lines := []string{header, ""}
		start := max(0, active-rows/2)
		for i := start; i < len(m.lyrics.Synced) && len(lines) < rows+2; i++ {
			ln := m.lyrics.Synced[i].Text
			// The active line bold in the accent, the others fading with their distance.
			switch i - active {
			case 0:
				ln = accent.Render(ln)
			case -1, 1:
			case -2, 2:
				ln = dim.Render(ln)
			default:
				ln = barEmpty.Render(ln)
			}
			lines = append(lines, ln)
			// The line in Latin letters under it, quieter, when it is in another script.
			if lat := m.lyrics.Synced[i].Latin; lat != "" && len(lines) < rows+2 {
				lines = append(lines, latinLine.Render(lat))
			}
		}
		return center(lines...)
	}

	if m.lyrics.Plain == "" {
		if m.lyricsNote != "" {
			return center(header)
		}
		return center(header, "", dim.Render(engine.Text("lyricsNone", "")))
	}
	// Plain lyrics scroll manually (mouse wheel); synced lyrics above follow the
	// playback position on their own, so the offset only applies here.
	body := strings.Split(m.lyrics.Plain, "\n")
	m.lyricsOffset = min(max(0, m.lyricsOffset), max(0, len(body)-1))
	lines := []string{header, ""}
	for i := m.lyricsOffset; i < len(body) && len(lines) < rows+2; i++ {
		lines = append(lines, body[i])
		if i < len(m.lyrics.PlainLatin) && m.lyrics.PlainLatin[i] != "" && len(lines) < rows+2 {
			lines = append(lines, latinLine.Render(m.lyrics.PlainLatin[i]))
		}
	}
	return center(lines...)
}

// helpGroups are the help screen's keys by group.
var helpGroups = []struct {
	title string
	binds [][2]string
}{
	{"Playback", [][2]string{
		{"space", "play / pause"},
		{"n / p", "next / previous track"},
		{"← / →", "seek −10s / +10s"},
		{"+ / - / 0", "volume up / down / full"},
		{"z", "toggle shuffle"},
		{"r", "repeat: off, all, one"},
		{"s", "stop"},
		{"T", "cycle the sleep timer"},
		{"m", "start a radio"},
		{"w", "position and state"},
	}},
	{"Browse", [][2]string{
		{"↑↓ j k", "move selection"},
		{"g / G", "jump to top / bottom"},
		{"enter", "play or open"},
		{"/", "search Deezer"},
		{"^f o F", "filter / sort / results of one kind"},
		{"esc", "back"},
		{"mouse", "select, play, scroll, seek"},
	}},
	{"Library", [][2]string{
		{"e / E", "add to queue / play next"},
		{"f", "like / unlike"},
		{"a", "add to a playlist"},
		{"y ! .", "copy the link / report / more actions"},
		{"b / B", "go to album / artist"},
		{"D", "download (again to cancel)"},
		{"N R X I", "new, rename, delete, import playlist"},
	}},
	{"Views", [][2]string{
		{"c", "now playing / cover"},
		{"u", "queue view"},
		{"xJKCS", "queue: remove, move, clear after the playing track, save"},
		{"l", "lyrics"},
		{"?", "this help"},
	}},
	{"App", [][2]string{
		{", / P", "settings / private session on or off"},
		{"i", "about / credits"},
		{"q", "quit"},
	}},
}

// helpView lays the key groups in as many columns as the width holds; when they do not
// fit the rows, one column scrolls.
func (m *Model) helpView(rows, width int) string {
	cols := max(1, width/36) // two columns fit the framed help box at 80 columns
	colW := max(1, width/cols)
	var columns [][]string
	var col []string
	for _, g := range helpGroups {
		block := []string{" " + accent.Bold(true).Render(i18n.T(g.title))}
		for _, b := range g.binds {
			block = append(block, ansi.Truncate(
				"  "+accent.Render(fmt.Sprintf("%-6s", b[0]))+" "+dim.Render(i18n.T(b[1])), colW-1, "…"))
		}
		if len(col) > 0 && len(col)+1+len(block) > rows && len(columns) < cols-1 {
			columns = append(columns, col)
			col = nil
		}
		if len(col) > 0 {
			col = append(col, "")
		}
		col = append(col, block...)
	}
	columns = append(columns, col)

	var flat []string
	fits := true
	for i, c := range columns {
		fits = fits && len(c) <= rows
		if i > 0 {
			flat = append(flat, "")
		}
		flat = append(flat, c...)
	}
	if fits {
		blocks := make([]string, len(columns))
		for i, c := range columns {
			blocks[i] = lipgloss.NewStyle().Width(colW).Render(strings.Join(c, "\n"))
		}
		return lipgloss.JoinHorizontal(lipgloss.Top, blocks...)
	}
	visible := max(1, rows-1)
	m.helpOffset = min(max(0, m.helpOffset), max(0, len(flat)-visible))
	end := min(len(flat), m.helpOffset+visible)
	lines := flat[m.helpOffset:end:end]
	lines = append(lines,
		dim.Render(fmt.Sprintf(" ↑/↓  %d-%d/%d", m.helpOffset+1, end, len(flat))))
	return padTo(lines, rows)
}

// rowDelegate draws each list row on one line (see rowLine). Home and Settings rows
// align their second column one cell after the longest title of their kind.
type rowDelegate struct{ m *Model }

func (d rowDelegate) Height() int {
	if d.m.twoLine {
		return 2
	}
	return 1
}
func (rowDelegate) Spacing() int                        { return 0 }
func (rowDelegate) Update(tea.Msg, *list.Model) tea.Cmd { return nil }

func (d rowDelegate) Render(w io.Writer, l list.Model, i int, it list.Item) {
	r := it.(row)
	cur, ok := d.m.cur()
	playing := ok && d.m.isPlaying() && cur.ID != "" &&
		(r.track.ID == cur.ID || r.episode.ID == cur.ID || r.histID == cur.ID)
	label := 0
	switch r.kind {
	case rowMenu:
		label = d.m.labelWidths(l.Items())[0]
	case rowSetting:
		label = d.m.labelWidths(l.Items())[1]
	}
	if !d.m.twoLine {
		fmt.Fprint(w, d.m.rowLine(r, 0, playing, i == l.Index(), l.Width(), label))
		return
	}
	// Two lines (framed albums, playlists, artists, podcasts, episodes): the title, then what
	// it says under it, dim.
	under := r.desc
	r.desc = ""
	second := ""
	if r.kind != rowSection && under != "" {
		second = "    " + dim.Render(ansi.Truncate(under, max(0, l.Width()-5), "…"))
	}
	fmt.Fprint(w, d.m.rowLine(r, 0, playing, i == l.Index(), l.Width(), label)+"\n"+second)
}

// twoLineRows reports whether every row of the list is an album, playlist, artist, podcast,
// episode or a section: those lists show two lines a row in the framed form.
func (m *Model) twoLineRows() bool { return m.memoRows().twoLine }

// labelWidths is one cell past the widest menu and setting title of items, measured once per
// list (a list set anew has a new backing array) rather than for every row of every frame.
func (m *Model) labelWidths(items []list.Item) [2]int {
	if len(items) == 0 {
		return [2]int{}
	}
	if m.labels.first == &items[0] && m.labels.n == len(items) {
		return m.labels.w
	}
	var w [2]int
	for _, o := range items {
		switch r := o.(row); r.kind {
		case rowMenu:
			w[0] = max(w[0], ansi.StringWidth(r.title)+1)
		case rowSetting:
			w[1] = max(w[1], ansi.StringWidth(r.title)+1)
		}
	}
	m.labels.first, m.labels.n, m.labels.w = &items[0], len(items), w
	return w
}

// trackCols splits a track row's middle (mid cells of a row width wide) into title,
// artist and album widths: only the title under 60 columns, the album from 70.
func trackCols(width, mid int) (title, artist, album int) {
	switch {
	case width < 60:
		return mid, 0, 0
	case width < 70:
		title = mid * 11 / 20
		return title, mid - title, 0
	}
	title = mid * 2 / 5
	artist = (mid - title) / 2
	return title, artist, mid - title - artist
}

// trackTail is the width of a track row's right part: the ♥ slot, the duration and a
// space.
const trackTail = 11

// columnHeader is the dim row above track rows naming their columns; lead is the
// width before the title.
func (m *Model) columnHeader(width, lead int) string {
	t, a, al := trackCols(width, max(0, width-lead-trackTail))
	s := strings.Repeat(" ", lead) + ansi.Truncate(i18n.T("Title"), t, "…")
	s += strings.Repeat(" ", max(0, lead+t-ansi.StringWidth(s)))
	if a > 0 {
		s += ansi.Truncate("  "+i18n.T("Artist"), a, "…")
		s += strings.Repeat(" ", max(0, lead+t+a-ansi.StringWidth(s)))
	}
	if al > 0 {
		s += ansi.Truncate("  "+i18n.T("Album"), al, "…")
	}
	return dim.Render(s)
}

// playMarker marks the playing row: a level stepping with the position's second while
// playing, ► otherwise.
func (m *Model) playMarker() string {
	if m.ev.state == audio.Playing {
		return string([]rune("▁▃▅▇")[m.ev.posMS/1000%4])
	}
	return "►"
}

// rowLine draws a list or queue row width cells wide: the selected row is a bar with
// an accent ▌ at its left edge; then the playing row's marker, the queue index (num >
// 0) or the kind glyph, and the columns. Tracks have title (a dim E when explicit),
// artist, album, ♥ and duration; a favorite album, artist, playlist or podcast a ♥; Home and Settings rows (label > 0) put their
// description or value one cell after the longest title; other rows have a title and
// a dim description, dropped under 60 columns. A section is a bold accent title on a dim
// rule, an empty one a blank row.
func (m *Model) rowLine(r row, num int, playing, selected bool, width, label int) string {
	if r.kind == rowSection {
		if r.title == "" {
			return ""
		}
		// The old look: the bold title on a dim rule across the row.
		rule := dim.Render(" ── ") + accent.Bold(true).Render(r.title) + dim.Render(" "+strings.Repeat("─", width))
		return ansi.Truncate(rule, width, "")
	}
	plain, faint, hi := lipgloss.NewStyle(), dim, accent
	// While the sidebar has the keyboard, the content's selected row keeps only a faint edge:
	// one active selection on screen, and the place is kept for the way back.
	quiet := selected && m.sideFocus
	if quiet {
		selected = false
	}
	if selected {
		plain = plain.Foreground(selFg).Background(selBg)
		faint, hi = faint.Background(selBg), hi.Background(selBg)
	}
	cell := func(s string, w int, st lipgloss.Style) string {
		s = ansi.Truncate(s, max(0, w), "…")
		return st.Render(s) + plain.Render(strings.Repeat(" ", max(0, w-ansi.StringWidth(s))))
	}

	edge := plain.Render(" ")
	switch {
	case selected:
		edge = hi.Render("▌")
	case quiet:
		edge = dim.Render("▏")
	}
	lead := " "
	if playing {
		lead = m.playMarker()
	}
	lead = edge + hi.Render(lead) + plain.Render(" ")
	if num > 0 {
		lead += plain.Render(fmt.Sprintf("%2d. ", num))
	}
	if g := kindGlyphs[r.kind] + r.glyph; g != "" {
		st := plain
		if r.glyph != "" {
			st = hi
		}
		lead += st.Render(g) + plain.Render(" ")
	}

	var tail string
	switch {
	case r.kind == rowTrack:
		heart := plain.Render("   ")
		if m.liked(r.track.ID) {
			heart = hi.Render("  ♥")
		}
		tail = heart + faint.Render(fmt.Sprintf("  %5s", r.right)) + plain.Render(" ")
	case m.favorite(m.favoriteKey(r)):
		tail = hi.Render("  ♥") + plain.Render(" ")
	case r.right != "" && label == 0:
		tail = faint.Render("  "+r.right) + plain.Render(" ")
	default:
		tail = plain.Render(" ")
	}
	mid := max(0, width-lipgloss.Width(lead)-lipgloss.Width(tail))
	titleSty := plain
	if playing {
		titleSty = hi
	}

	var cols string
	switch {
	case r.kind == rowTrack:
		t, a, al := trackCols(width, mid)
		mark := ""
		if r.track.Explicit {
			mark = " E"
		}
		title := ansi.Truncate(r.title, max(0, t-len(mark)), "…")
		cols = titleSty.Render(title) + faint.Render(mark) +
			plain.Render(strings.Repeat(" ", max(0, t-ansi.StringWidth(title)-len(mark))))
		if a > 0 {
			cols += cell("  "+r.track.ArtistLine(), a, faint)
		}
		if al > 0 {
			cols += cell("  "+r.track.AlbumName, al, faint)
		}
	case label > 0:
		lw := min(label, mid)
		cols = cell(r.title, lw, titleSty)
		switch {
		case r.kind == rowSetting:
			cols += cell(r.right, mid-lw, hi)
		case width >= 60:
			cols += cell(r.desc, mid-lw, faint)
		default:
			cols += cell("", mid-lw, faint)
		}
	case r.desc == "" || width < 60:
		cols = cell(r.title, mid, titleSty)
	default:
		tw := mid * 2 / 5
		cols = cell(r.title, tw, titleSty) + cell("  "+r.desc, mid-tw, faint)
	}
	return lead + cols + tail
}
