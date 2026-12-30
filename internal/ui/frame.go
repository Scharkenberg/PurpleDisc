package ui

import (
	"fmt"
	"strings"

	"charm.land/bubbles/v2/list"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/Scharkenberg/PurpleDisc/v4/internal/i18n"
)

// The framed form, from 60 columns and 12 rows: rounded panels with their titles in the top
// edge, the content panel (its border in the accent) and the now-playing panel beside it from
// 100 columns, then the player bar in a box of its own with the keys as keycaps in its bottom
// edge. A status is a toast at the top right of the content panel and a question a box in its
// middle, so the keys stay in sight. layout is the geometry for drawing and the mouse alike.

var (
	borderSty  = lipgloss.NewStyle().Foreground(palettes[0].border)
	focusSty   = lipgloss.NewStyle().Foreground(palettes[0].accent)
	surfaceSty = lipgloss.NewStyle().Background(palettes[0].surface).Foreground(lipgloss.Color("#F0F0F0"))
	boldSty    = lipgloss.NewStyle().Bold(true)
)

// joinDot joins the parts that are not empty with " · " (a station has no artist, say).
func joinDot(parts ...string) string {
	var out []string
	for _, p := range parts {
		if p != "" {
			out = append(out, p)
		}
	}
	return strings.Join(out, " · ")
}

// fit pads or cuts s to exactly w cells.
func fit(s string, w int) string {
	if w <= 0 {
		return ""
	}
	s = ansi.Truncate(s, w, "…")
	return s + strings.Repeat(" ", max(0, w-ansi.StringWidth(s)))
}

// boxTop is a panel's top edge w wide: its title after the corner, right before the other
// corner, the rule between in the border's style.
func boxTop(w int, title, right string, st lipgloss.Style) string {
	if w < 4 {
		return st.Render(strings.Repeat("─", max(0, w)))
	}
	inner := w - 2
	if title != "" {
		title = " " + ansi.Truncate(title, max(0, inner-4-ansi.StringWidth(right)), "…") + " "
	}
	if right != "" {
		right = " " + right + " "
	}
	fill := max(0, inner-1-ansi.StringWidth(title)-ansi.StringWidth(right))
	return st.Render("╭─") + title + st.Render(strings.Repeat("─", fill)) + right + st.Render("╮")
}

// boxBottom is a panel's bottom edge w wide, with label after the corner.
func boxBottom(w int, label string, st lipgloss.Style) string {
	if w < 4 {
		return st.Render(strings.Repeat("─", max(0, w)))
	}
	if label != "" {
		label = " " + ansi.Truncate(label, w-6, "…") + " "
	}
	return st.Render("╰─") + label + st.Render(strings.Repeat("─", max(0, w-3-ansi.StringWidth(label)))) + st.Render("╯")
}

// boxed wraps lines (padded or cut to n rows) in a panel's sides, w wide.
func boxed(lines []string, w, n int, st lipgloss.Style) []string {
	out := make([]string, n)
	for i := range out {
		s := ""
		if i < len(lines) {
			s = lines[i]
		}
		out[i] = st.Render("│") + fit(s, w-2) + st.Render("│")
	}
	return out
}

// overlay lays box over lines from row y and column x (cells), the text under it hidden.
func overlay(lines, box []string, x, y int) {
	for i, b := range box {
		r := y + i
		if r < 0 || r >= len(lines) {
			continue
		}
		base := lines[r]
		bw := ansi.StringWidth(b)
		left := fit(ansi.Truncate(base, x, ""), x)
		right := ansi.TruncateLeft(base, x+bw, "")
		lines[r] = left + b + right
	}
}

// card is a small rounded box around text lines in the surface's colors, w wide.
func card(text []string, w int, edge lipgloss.Style) []string {
	out := []string{edge.Render("╭" + strings.Repeat("─", w-2) + "╮")}
	for _, t := range text {
		out = append(out, edge.Render("│")+surfaceSty.Render(fit(" "+t, w-2))+edge.Render("│"))
	}
	return append(out, edge.Render("╰"+strings.Repeat("─", w-2)+"╯"))
}

// keycaps lays a screen's keys ("enter play · e queue") as keycaps: the key on the surface,
// its label dim; as many as fit in w.
func keycaps(h string, w int) string {
	var out string
	for _, item := range strings.Split(h, " · ") {
		key, label, _ := strings.Cut(item, " ")
		cap := surfaceSty.Render(" "+key+" ") + " " + dim.Render(label)
		if out != "" {
			cap = "  " + cap
		}
		if ansi.StringWidth(out+cap) > w {
			break
		}
		out += cap
	}
	return out
}

// question is the yes/no question open over the frame, "" for none.
func (m *Model) question() string {
	switch {
	case m.signOutConfirm:
		return signOutQuestion()
	case m.cleanup != nil:
		return m.cleanup.question()
	case m.plConfirm:
		return i18n.Tf("Delete playlist %s? (y/n)", m.plTarget.Name)
	case m.clearConfirm:
		return clearQuestion()
	case m.leaveGroup != nil:
		return leaveQuestion(*m.leaveGroup)
	}
	return ""
}

// headerTitle is where the reader is: the search or a prompt while typing, the list filter,
// else the list's or screen's title in bold.
func (m *Model) headerTitle() string {
	switch {
	case m.screen == screenSearch:
		m.search.Placeholder = i18n.T("Search Deezer…")
		if m.searchPodcast {
			m.search.Placeholder = i18n.T("Podcasts")
		}
		return accent.Render("/ ") + m.search.View()
	case m.screen == screenPlaylistPrompt:
		return accent.Render(m.promptLabel()+": ") + m.search.View()
	case m.onListScreen() && m.list.FilterState() == list.Filtering:
		return m.list.FilterInput.View()
	case m.onListScreen():
		return chip(m.list.Title, accentColor)
	}
	if t := m.screenTitle(); t != "" {
		return chip(t, accentColor)
	}
	return ""
}

// tabsView is the view switches as the old header drew them, the one in front as a chip.
func (m *Model) tabsView() string {
	var out string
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

// renderFramed draws the framed form (see the top of this file).
func (m *Model) renderFramed(l layout) string {
	w, inner := max(1, m.width), l.main-2
	m.twoLine = m.onListScreen() && m.twoLineRows()
	m.list.SetSize(inner, max(1, l.rows-l.head))
	li := l
	li.main = inner
	if l.panel > 0 {
		li.panel = l.panel - 2
	}

	// The content panel's top edge: the title, the position in the list, the view switches.
	count := ""
	if m.onListScreen() {
		if n := len(m.list.VisibleItems()); n > 0 {
			count = dim.Render(fmt.Sprintf("%d/%d", m.list.Index()+1, n))
		}
	}
	// The focused panel's border takes the accent: the content, or the sidebar after tab.
	cSty, sSty := focusSty, borderSty
	if m.sideFocus {
		cSty, sSty = borderSty, focusSty
	}
	title := m.headerTitle()
	if m.isPicker() && m.underTitle != "" {
		title = m.underTitle
	} else if !m.isPicker() {
		m.lastTitle = title
	}
	var top string
	if l.tabs != nil {
		x := l.tabs[0][0] - l.side
		top = ansi.Truncate(boxTop(x+1, title, count, cSty), x, "") + m.tabsView() + cSty.Render("╮")
		top = fit(top, l.main)
	} else {
		top = boxTop(l.main, title, count, cSty)
	}
	var body []string
	switch {
	case m.screen == screenHelp || m.screen == screenCredits:
		body = m.overBody(l, li)
	case m.isPicker():
		body = m.pickerBody(l, inner)
	default:
		body = strings.Split(padTo(strings.Split(m.body(m.screen, li), "\n"), l.rows), "\n")
		m.lastBody = body // a picker opening next takes it (capturePage)
	}
	for i := range body {
		body[i] = fit(body[i], inner)
	}
	if m.screen == screenNowPlaying && m.tint != "" && m.isPlaying() {
		m.washLines(body)
	}
	// A question in the middle of the panel; a status as a toast at its top right.
	if q := m.question(); q != "" {
		bw := min(inner-4, ansi.StringWidth(q)+4)
		overlay(body, card([]string{statusSty.Render(q)}, bw, cSty), (inner-bw)/2, max(0, l.rows/2-1))
	}
	lines := []string{top}
	mid := boxed(body, l.main, l.rows, cSty)
	m.scrollThumb(mid, l, cSty)
	if l.side > 0 {
		lines[0] = boxTop(l.side, accent.Render("◉")+" "+boldSty.Render("Purple Disc"), "", sSty) + lines[0]
		sb := boxed(m.sideView(l.side-2, l.rows), l.side, l.rows, sSty)
		for i := range mid {
			mid[i] = sb[i] + mid[i]
		}
	}
	if l.panel > 0 {
		side := strings.Split(padTo(strings.Split(m.panelView(li), "\n"), l.rows), "\n")
		sideBox := boxed(side, l.panel, l.rows, borderSty)
		lines[0] += boxTop(l.panel, i18n.T("Now playing"), "", borderSty)
		for i := range mid {
			mid[i] += sideBox[i]
		}
	}
	lines = append(lines, mid...)

	// The player bar under the panels, their bottom edge its top: what plays, the progress
	// between its times, the badges; the keys as keycaps in its bottom edge.
	joint := "├" + strings.Repeat("─", l.main-2)
	if l.side > 0 {
		joint = "├" + strings.Repeat("─", l.side-2) + "┴┴" + strings.Repeat("─", l.main-2)
	}
	if l.panel > 0 {
		joint += "┴┴" + strings.Repeat("─", l.panel-2)
	}
	// The status (with the spinner while loading) in the joint edge, where it covers nothing and
	// the keys stay; a note (another player, a liked date, a setting's line) dim before the keys.
	jointLine := borderSty.Render(joint + "┤")
	if s := m.status; s != "" {
		if m.loading {
			s = m.spinner.View() + s
		}
		s = " " + statusSty.Render(ansi.Truncate(s, max(0, w-8), "…")) + " "
		jointLine = borderSty.Render("├─") + s + borderSty.Render(strings.Repeat("─", max(0, w-3-ansi.StringWidth(s)))+"┤")
	}
	keys := keycaps(i18n.T(hints[m.screen]), w-6)
	if note := m.quietNote(); note != "" {
		keys = dim.Render(ansi.Truncate(note, max(0, w-8), "…")) + "  " + keys
	}
	now, badges := l.now, l.badges
	row := " " + fit(now, l.nowW) + " " + m.transport() + m.progressFine(l) + " " + badges
	lines = append(lines,
		jointLine,
		borderSty.Render("│")+fit(row, w-2)+borderSty.Render("│"),
		// The rule runs on after the keys to the corner, however many keys fit.
		borderSty.Render("╰─")+" "+ansi.Truncate(keys, w-6, "")+" "+borderSty.Render(strings.Repeat("─", max(0, w-5-ansi.StringWidth(ansi.Truncate(keys, w-6, ""))))+"╯"))
	lines = lines[max(0, len(lines)-max(1, m.height)):]
	for i, s := range lines {
		lines[i] = ansi.Truncate(s, w, "")
	}
	return strings.Join(lines, "\n")
}

// transportW is the transport's width: "◄◄ ► ►►".
const transportW = 7

// transport is the player bar's previous, play or pause and next, which the mouse clicks.
func (m *Model) transport() string {
	play := "►"
	if m.isPlaying() {
		play = "‖"
	}
	return dim.Render("◄◄") + " " + accent.Render(play) + " " + dim.Render("►►")
}

// clickTransport runs the transport's button under column x, false when x is on none.
func (m *Model) clickTransport(l layout, x int) (tea.Model, tea.Cmd, bool) {
	var k string
	switch x - l.trX {
	case 0, 1:
		k = "p"
	case 3:
		k = "space"
	case 5, 6:
		k = "n"
	default:
		return m, nil, false
	}
	mm, cmd := m.handleKey(keyPress(k))
	return mm, cmd, true
}

// scrollThumb marks the list's place in the content panel's right edge when it does not fit.
func (m *Model) scrollThumb(rows []string, l layout, st lipgloss.Style) {
	if !m.onListScreen() {
		return
	}
	total, view := len(m.list.VisibleItems()), l.rows-l.head
	if view < 3 || total <= view {
		return
	}
	first := m.list.Paginator.Page * m.list.Paginator.PerPage
	size := max(1, view*view/total)
	at := min(view-size, first*view/total)
	for i := at; i < at+size; i++ {
		r := l.head + i
		if r >= len(rows) {
			break
		}
		rows[r] = ansi.Truncate(rows[r], l.main-1, "") + st.Render("┃")
	}
}

// overBody is help and About as a box over the page they were opened from, which shows dimmed
// under it.
func (m *Model) overBody(l, li layout) []string {
	inner := li.main
	under := li
	under.head = 0
	body := strings.Split(padTo(strings.Split(m.body(m.prevScreen, under), "\n"), l.rows), "\n")
	for i := range body {
		body[i] = barEmpty.Render(fit(ansi.Strip(body[i]), inner))
	}
	// Help takes the panel's width (its key groups side by side), About an inset box; the
	// panel's top edge already names them.
	bw, bh := max(20, inner-4), max(4, l.rows)
	if m.screen == screenHelp {
		bw = inner
	}
	box := li
	box.main, box.rows = bw-2, bh-2
	content := strings.Split(padTo(strings.Split(m.body(m.screen, box), "\n"), bh-2), "\n")
	lines := append([]string{boxTop(bw, "", "", focusSty)}, boxed(content, bw, bh-2, focusSty)...)
	lines = append(lines, boxBottom(bw, keycaps(i18n.T(hints[m.screen]), bw-8), focusSty))
	overlay(body, lines, (inner-bw)/2, 0)
	return body
}

// eighths are the partial cells of the progress, an eighth to a whole cell.
var eighths = []rune("▏▎▍▌▋▊▉█")

// progressFine is the framed bar's progress, as wide as progressBar: the position, a track
// filled to an eighth of a cell, blending from the accent to the cover's tint while a track
// plays (styles kept per blend, not made per frame), the length.
func (m *Model) progressFine(l layout) string {
	pos, dur := m.ev.posMS, m.ev.durMS
	length := fmtMS(dur)
	at := fmt.Sprintf("%*s", len(length), fmtMS(pos))
	if _, _, _, live := m.liveNow(); live {
		// A station has no position: LIVE (and its time on air), no empty track beside it.
		return " " + m.liveTimes() + strings.Repeat(" ", max(0, l.barW+2+len(length)-lipgloss.Width(m.liveTimes())+len(at)))
	}
	if l.barW < 2 {
		return " " + at + " " + length
	}
	steps := m.blendSteps()
	eighth := 0
	if dur > 0 {
		eighth = int(min(int64(l.barW*8), max(0, int64(l.barW*8)*pos/dur)))
	}
	full, part := eighth/8, eighth%8
	var b strings.Builder
	for i := range full {
		b.WriteString(steps[i*len(steps)/max(1, l.barW)].Render("█"))
	}
	rest := l.barW - full
	if part > 0 && rest > 0 {
		b.WriteString(m.blendOn[full*len(steps)/max(1, l.barW)].Render(string(eighths[part-1])))
		rest--
	}
	b.WriteString(m.blendTrack.Render(strings.Repeat(" ", rest)))
	return " " + at + " " + b.String() + " " + length
}

// blendSteps are the progress' styles from the accent to the tint (the accent alone without
// one), made again only when either changes.
func (m *Model) blendSteps() []lipgloss.Style {
	tint := m.tint
	if tint == "" || !m.isPlaying() {
		tint = accentColor
	}
	key := string(accentColor) + string(tint) + string(barEmptyCol)
	if m.blendKey == key {
		return m.blend
	}
	a, t := rgbOf(accentColor), rgbOf(tint)
	m.blend, m.blendOn = m.blend[:0], m.blendOn[:0]
	for i := range 12 {
		f := float64(i) / 11
		c := fmt.Sprintf("#%02X%02X%02X", mix(a[0], t[0], f), mix(a[1], t[1], f), mix(a[2], t[2], f))
		s := lipgloss.NewStyle().Foreground(hexCol(c))
		m.blend = append(m.blend, s)
		m.blendOn = append(m.blendOn, s.Background(barEmptyCol)) // the partial cell on the track
	}
	m.blendTrack = lipgloss.NewStyle().Background(barEmptyCol)
	m.blendKey = key
	return m.blend
}

func rgbOf(h hexCol) [3]int {
	var r, g, b int
	_, _ = fmt.Sscanf(string(h), "#%02x%02x%02x", &r, &g, &b)
	return [3]int{r, g, b}
}

func mix(a, b int, f float64) int { return int(float64(a) + (float64(b)-float64(a))*f + 0.5) }

// isPicker reports whether a picker shows: a playlist to add to, the output device, a
// Connect device. They take the list, so they draw over the page they came from.
func (m *Model) isPicker() bool {
	return isPickerScreen(m.screen)
}

// pickerBody is a picker as a box over the dimmed page it was opened from: its title in the
// box's top edge, its rows, its keys in the bottom edge. The list starts at the body's third
// row (layout's head 2), so a click maps as on any list.
func (m *Model) pickerBody(l layout, inner int) []string {
	body := make([]string, l.rows)
	for i := range body {
		s := ""
		if i < len(m.under) {
			s = m.under[i]
		}
		body[i] = barEmpty.Render(fit(s, inner))
	}
	bw := pickerWidth(inner)
	bh := min(l.rows-1, len(m.list.Items())+3)
	bh = max(bh, 5)
	m.list.SetSize(bw-2, bh-2)
	content := strings.Split(padTo(strings.Split(m.list.View(), "\n"), bh-2), "\n")
	box := append([]string{boxTop(bw, chip(m.list.Title, accentColor), "", focusSty)}, boxed(content, bw, bh-2, focusSty)...)
	box = append(box, boxBottom(bw, keycaps(i18n.T(hints[m.screen]), bw-8), focusSty))
	overlay(body, box, (inner-bw)/2, 1)
	return body
}

// pickerWidth is a picker box's width in a content area inner wide; the box is centered.
func pickerWidth(inner int) int { return min(inner-4, 64) }

// washLines lays the cover's tint, darkened, behind now playing's lines: the background goes
// back on after every reset inside a line. The sequence comes from Lip Gloss for the terminal's
// colors, so a 256-color terminal gets the nearest and one without colors none.
func (m *Model) washLines(lines []string) {
	if m.lightBg { // a darkened wash under dark text on a light terminal hides the text
		return
	}
	t := rgbOf(m.tint)
	c := hexCol(fmt.Sprintf("#%02X%02X%02X", t[0]*22/100, t[1]*22/100, t[2]*22/100))
	probe := lipgloss.NewStyle().Background(c).Render("x")
	seq, _, ok := strings.Cut(probe, "x")
	if !ok || seq == "" {
		return
	}
	for i, s := range lines {
		s = strings.ReplaceAll(s, "\x1b[0m", "\x1b[0m"+seq)
		lines[i] = seq + strings.ReplaceAll(s, "\x1b[m", "\x1b[m"+seq) + "\x1b[m"
	}
}

// isPickerScreen reports whether screen s is a picker.
func isPickerScreen(s screen) bool {
	return s == screenPlaylistPick || s == screenDevices || s == screenRemote
}

// capturePage keeps, as a picker opens, the page it opens over: its lines plain, its title.
func (m *Model) capturePage() {
	m.under = m.under[:0]
	for _, s := range m.lastBody {
		m.under = append(m.under, ansi.Strip(s))
	}
	m.underTitle = m.lastTitle
}
