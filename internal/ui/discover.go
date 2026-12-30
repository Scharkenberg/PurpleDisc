package ui

// What Deezer offers beside the catalog: the notification center, new releases, My Deezer
// Month and Deezer's other web pages (in the browser), an album's other versions, an artist's
// biography and concerts, track reports, Flow's tuner, the AI-music filter and Music Together.

import (
	"fmt"
	"strings"
	"sync"
	"time"

	"charm.land/bubbles/v2/list"
	tea "charm.land/bubbletea/v2"
	"github.com/Scharkenberg/PurpleDisc/v4/internal/deezer"
	"github.com/Scharkenberg/PurpleDisc/v4/internal/engine"
	"github.com/Scharkenberg/PurpleDisc/v4/internal/i18n"
	"github.com/Scharkenberg/PurpleDisc/v4/internal/listens"
	"github.com/charmbracelet/x/ansi"
)

// monthName is month m (1 to 12) in the user's language.
func monthName(m int) string { return engine.MonthName(m) }

// newsMsg is what Home shows beside its rows: the notifications since the last look, the newest
// month while it is unlocked and not opened, whether Deezer has a My Deezer Year story, and the
// AI-music filter (nil unknown).
type newsMsg struct {
	unseen   int
	month    *deezer.MonthRecap
	recap    bool
	aiFilter *bool
}

// inboxMsg, albumsMsg, monthsMsg, tuneMsg and groupsMsg carry a list to show; webMsg a web
// page's address ("" none); aiFilterMsg the filter's change.
type (
	inboxMsg  struct{ n engine.Notifications }
	albumsMsg struct {
		title  string
		albums []deezer.Album
	}
	monthsMsg struct{ months []deezer.MonthRecap }
	webMsg    struct{ url, title string }
	tuneMsg   struct {
		flow, title string
		clusters    []deezer.FlowCluster
	}
	groupsMsg   struct{ groups []deezer.Group }
	aiFilterMsg struct {
		on  bool
		err error
	}
)

// newsCmd reads Home's news off the update loop, the three at once.
func newsCmd() tea.Cmd {
	return func() tea.Msg {
		var msg newsMsg
		var wg sync.WaitGroup
		wg.Go(func() {
			if n, err := engine.ReadNotifications(); err == nil {
				msg.unseen = n.Unseen
			}
		})
		wg.Go(func() {
			if ms, err := engine.MonthRecaps(1); err == nil && len(ms) > 0 && ms[0].Available && !ms[0].Seen {
				msg.month = &ms[0]
			}
		})
		wg.Go(func() { msg.recap = engine.RecapAvailable() })
		wg.Go(func() {
			if on, err := engine.AIFilter(); err == nil {
				msg.aiFilter = &on
			}
		})
		wg.Wait()
		return msg
	}
}

// listCmd reads a list off the update loop as the message wrap makes of it.
func listCmd[T any](read func() (T, error), wrap func(T) tea.Msg) tea.Cmd {
	return func() tea.Msg {
		v, err := read()
		if err != nil {
			return errMsg{err}
		}
		return wrap(v)
	}
}

func albumsCmd(title string, read func() ([]deezer.Album, error)) tea.Cmd {
	return listCmd(read, func(as []deezer.Album) tea.Msg { return albumsMsg{title, as} })
}

func groupsCmd() tea.Cmd {
	return listCmd(engine.Groups, func(gs []deezer.Group) tea.Msg { return groupsMsg{gs} })
}

func tuneCmd(flow, title string) tea.Cmd {
	return listCmd(func() ([]deezer.FlowCluster, error) { return engine.FlowTuning(flow) },
		func(cs []deezer.FlowCluster) tea.Msg { return tuneMsg{flow, title, cs} })
}

// groupChangeCmd runs a change to Music Together, then lists the groups again.
func groupChangeCmd(do func() error) tea.Cmd {
	return func() tea.Msg {
		if err := do(); err != nil {
			return errMsg{err}
		}
		return groupsCmd()()
	}
}

// webCmd asks for one of Deezer's web pages in its web mode ("quiz" with a playlist id or "",
// "aiplaylist"), opened in the browser with the browser's own Deezer session.
func webCmd(kind, id, title string) tea.Cmd {
	return func() tea.Msg {
		return webMsg{engine.WebPage(kind, id, "", i18n.Locale(), true), title}
	}
}

// discoverUpdate shows what the commands above read.
func (m *Model) discoverUpdate(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case newsMsg:
		same := m.unseen == msg.unseen && m.recap == msg.recap && (m.month == nil) == (msg.month == nil) &&
			(m.month == nil || *m.month == *msg.month)
		m.unseen, m.month, m.recap, m.aiFilter = msg.unseen, msg.month, msg.recap, msg.aiFilter
		// Home is rebuilt only when its rows changed and no filter is being typed; the cursor
		// stays on the row it was on (a banner coming moves the rows under it).
		if m.screen == screenMenu && !same && m.list.FilterState() == list.Unfiltered {
			sel, _ := m.list.SelectedItem().(row)
			m.showMenu()
			for i, it := range m.list.Items() {
				if r, ok := it.(row); ok && r.action == sel.action && r.id == sel.id {
					m.list.Select(i)
					break
				}
			}
		}
		return m, nil
	case webMsg:
		// A web page asks for no loading mark: another load's stays.
		if msg.url == "" {
			m.status = i18n.T("Not available right now.")
			return m, nil
		}
		openInBrowser(msg.url)
		m.status = msg.title
		return m, nil
	case aiFilterMsg:
		if msg.err != nil {
			m.status = i18n.Tf("Error: %s", msg.err.Error())
		} else {
			m.aiFilter = &msg.on
		}
		if m.screen == screenSettings {
			m.showSettings(m.list.Index())
		}
		return m, nil
	case inboxMsg:
		items := make([]list.Item, 0, len(msg.n.Items))
		for _, n := range msg.n.Items {
			items = append(items, notificationRow(n))
		}
		if len(items) == 0 {
			items = append(items, row{kind: rowInfo, title: i18n.T("You currently have no notifications.")})
		}
		m.unseen = 0
		_, cmd := m.showMenuList(i18n.T("Notifications"), items)
		// The look is recorded off the update loop (playback.json): the newest of this read.
		return m, tea.Batch(cmd, func() tea.Msg { engine.NotificationsSeen(""); return nil })
	case albumsMsg:
		if len(msg.albums) == 0 {
			m.loading = false
			m.status = i18n.T("Not available right now.")
			return m, nil
		}
		items := make([]list.Item, len(msg.albums))
		for i, a := range msg.albums {
			items[i] = albumRow(a)
		}
		return m.showMenuList(msg.title, items)
	case monthsMsg:
		// Every recap page is reachable here: the year's deck while Deezer has it, the channel, the months.
		items := make([]list.Item, 0, len(msg.months)+2)
		if m.recap {
			items = append(items, row{kind: rowMenu, glyph: "►", title: engine.Text("recapYear", ""), desc: engine.Text("recapYearLine", ""), action: actRecap})
		}
		items = append(items, row{kind: rowMenu, glyph: "≡", title: engine.Text("recapChannel", ""), desc: engine.Text("recapChannelLine", ""), action: actChannel, id: engine.RecapChannel})
		if len(msg.months) > 0 {
			items = append(items, sectionRow(i18n.T("My Deezer Month")))
		}
		for _, mr := range msg.months {
			r := row{kind: rowInfo, title: fmt.Sprintf("%s %d", monthName(mr.Month), mr.Year), desc: i18n.Tf("You didn't stream enough in %s", monthName(mr.Month))}
			if mr.Available {
				r.kind, r.desc, r.action, r.id = rowMenu, mr.Message, actMonth, fmt.Sprintf("%d-%d", mr.Year, mr.Month)
				if !mr.Seen {
					r.glyph = "●"
				}
			}
			items = append(items, r)
		}
		if len(msg.months) == 0 {
			items = append(items, row{kind: rowInfo, title: i18n.T("Not available right now.")})
		}
		return m.showMenuList(engine.Text("recapsTitle", ""), items)
	case tuneMsg:
		at := -1
		if m.screen == screenList && m.tuneFlow == msg.flow {
			at = m.list.Index() // a change reads the genres again: the cursor stays
		}
		m.tuneFlow, m.tuneTitle = msg.flow, msg.title
		items := make([]list.Item, 0, len(msg.clusters)+1)
		for _, c := range msg.clusters {
			glyph := "○"
			if c.On {
				glyph = "●"
			}
			items = append(items, row{kind: rowMenu, glyph: glyph, title: c.Title, desc: strings.Join(c.Artists, ", "), action: actFlowCluster, id: c.ID, on: c.On})
		}
		items = append(items, row{kind: rowMenu, glyph: "←", title: i18n.T("Reset"), action: actFlowReset})
		_, cmd := m.showMenuList(i18n.Tf("Select genres for Flow %s", msg.title), items)
		if at >= 0 {
			m.list.Select(at)
		}
		return m, cmd
	case groupsMsg:
		items := []list.Item{
			row{kind: rowMenu, glyph: "+", title: i18n.T("Create a group"), action: actGroupCreate},
			row{kind: rowMenu, glyph: "→", title: i18n.T("Join group"), desc: i18n.T("A group's link"), action: actGroupJoin},
			sectionRow(""),
		}
		for _, g := range msg.groups {
			desc := strings.Join(g.Members, ", ")
			if !g.Ready {
				desc += " · " + i18n.T("The group mix comes once a friend joins.")
			}
			items = append(items, row{kind: rowMenu, glyph: "♫", title: g.Name, desc: desc, action: actGroup, group: &g})
		}
		if len(msg.groups) == 0 {
			items = append(items, row{kind: rowInfo, title: i18n.T("Create your first group")})
		}
		return m.showMenuList(i18n.T("Music Together"), items)
	}
	return m, nil
}

// notificationRow is a notification as the row of the item it opens; an info row when it
// opens none. Unread ones are marked.
func notificationRow(n deezer.Notification) row {
	var desc []string
	for _, s := range []string{n.Subtitle, n.Footer} {
		if s != "" {
			desc = append(desc, s)
		}
	}
	r := row{kind: rowInfo, title: n.Title, desc: strings.Join(desc, " · ")}
	if !n.Read {
		r.right = "•"
	}
	// The page opens under the item's own name, read with it (the line is Deezer's sentence).
	switch n.Kind {
	case "album":
		r.kind, r.album = rowAlbum, deezer.Album{ID: n.ItemID}
	case "artist":
		r.kind, r.artist = rowArtist, deezer.ArtistInfo{ID: n.ItemID}
	case "playlist":
		r.kind, r.playlist = rowPlaylist, deezer.Playlist{ID: n.ItemID, Name: n.Title}
	case "podcast":
		r.kind, r.podcast = rowPodcast, deezer.Podcast{ID: n.ItemID, Name: n.Title}
	case "track":
		r.kind, r.track = rowTrack, deezer.Track{ID: n.ItemID, Name: n.Title}
	}
	return r
}

// groupRows are a Music Together group's actions: its mix and a new one once Deezer made it,
// its playlist, the invite link and the way out.
func groupRows(g deezer.Group) []list.Item {
	var items []list.Item
	add := func(title, desc string, a menuAction) {
		items = append(items, row{kind: rowMenu, glyph: "•", title: i18n.T(title), desc: desc, action: a, group: &g})
	}
	if g.Ready {
		add("Group mix", "", actGroupMix)
	} else {
		items = append(items, row{kind: rowInfo, title: i18n.T("The group mix comes once a friend joins.")})
	}
	if g.Playlist != "" {
		add("Group playlist", "", actGroupPlaylist)
	}
	add("Invite friends", g.Link, actGroupInvite)
	if g.Ready {
		add("New mix", "", actGroupRefresh)
	}
	add("Leave the group", "", actGroupLeave)
	return items
}

// discoverAction runs the rows of this file's lists and of Home's entries to them.
func (m *Model) discoverAction(it row) (tea.Model, tea.Cmd) {
	load := func(cmd tea.Cmd) (tea.Model, tea.Cmd) {
		m.status = i18n.T("Loading…")
		m.loading = true
		return m, m.navCmd(cmd)
	}
	var g deezer.Group
	if it.group != nil {
		g = *it.group
	}
	switch it.action {
	case actInbox:
		return load(listCmd(engine.ReadNotifications, func(n engine.Notifications) tea.Msg { return inboxMsg{n} }))
	case actReleases:
		return load(albumsCmd(it.title, engine.NewReleases))
	case actMonths:
		return load(listCmd(func() ([]deezer.MonthRecap, error) { return engine.MonthRecaps(12) }, func(ms []deezer.MonthRecap) tea.Msg { return monthsMsg{ms} }))
	case actMonth:
		if m.month != nil && fmt.Sprintf("%d-%d", m.month.Year, m.month.Month) == it.id {
			m.month = nil // the banner goes once its month opened
			if m.screen == screenMenu {
				m.showMenu()
			}
		}
		m.status, m.loading = i18n.T("Loading…"), true
		return m, recapMonthCmd(it.id)
	case actWeb:
		return m, webCmd(it.id, it.text, it.title)
	case actVersions:
		return load(albumsCmd(it.title, func() ([]deezer.Album, error) { return engine.AlbumVersions(it.id) }))
	case actFlowTunes:
		// The Flows again, each opening its tuner.
		items := append([]list.Item(nil), m.list.Items()[1:]...)
		for i, x := range items {
			if r := x.(row); r.action == actFlowMood {
				r.action = actFlowTune
				items[i] = r
			}
		}
		return m.showMenuList(it.title, items)
	case actFlowTune:
		return load(tuneCmd(it.id, it.title))
	case actLink:
		openInBrowser(it.text)
		return m, nil
	case actFlowCluster, actFlowReset:
		flow, title := m.tuneFlow, m.tuneTitle
		return load(func() tea.Msg {
			if err := engine.SetFlowTuning(flow, map[string]bool{it.id: !it.on}, it.action == actFlowReset); err != nil {
				return errMsg{err}
			}
			return tuneCmd(flow, title)()
		})
	case actReport:
		t := m.pickTrack
		m.restoreList()
		m.screen = m.prevScreen
		return m, func() tea.Msg {
			if err := engine.ReportTrack(t.ID, it.id); err != nil {
				return errMsg{err}
			}
			return statusMsg{i18n.T("Thanks, reported.")}
		}
	case actGroups:
		return load(groupsCmd())
	case actGroupCreate:
		return load(groupChangeCmd(func() error {
			_, err := engine.CreateGroup("")
			return err
		}))
	case actGroupJoin:
		m.plPrompt, m.plReturn = plJoinGroup, screenList
		m.search.SetValue("")
		m.search.Focus()
		m.screen = screenPlaylistPrompt
		m.status = ""
		return m, nil
	case actGroup:
		return m.showMenuList(g.Name, groupRows(g))
	case actGroupMix:
		m.loading = true
		m.status = i18n.T("Loading…")
		return m, m.navCmd(mixCmd(func() ([]deezer.Track, error) { return engine.GroupMix(g.ID) }, listens.Context{}))
	case actGroupPlaylist:
		return load(m.playlistTracksCmd(deezer.Playlist{ID: g.Playlist, Name: g.Name}))
	case actGroupInvite:
		m.status = i18n.T("Link copied.")
		return m, tea.SetClipboard(g.Link)
	case actGroupRefresh:
		return load(groupChangeCmd(func() error { return engine.GroupChange("refresh", g.ID) }))
	case actGroupLeave:
		m.leaveGroup = &g
		return m, nil
	}
	return m, nil
}

// joinGroupCmd joins the group a link (or an id) names.
func joinGroupCmd(link string) tea.Cmd {
	return groupChangeCmd(func() error { return engine.GroupChange("join", link) })
}

// leaveGroupCmd leaves the group asked about (y).
func leaveGroupCmd(g deezer.Group) tea.Cmd {
	return groupChangeCmd(func() error { return engine.GroupChange("leave", g.ID) })
}

// collectionRows end an album's track list with its other versions and a playlist's with a
// music quiz on it (list is the list's key, "album:<id>" or "playlist:<id>").
func collectionRows(items []list.Item, list string) []list.Item {
	kind, id, _ := strings.Cut(list, ":")
	switch kind {
	case "album":
		return append(items, sectionRow(""), row{kind: rowMenu, glyph: "●", title: i18n.T("Other versions"), action: actVersions, id: id})
	case "playlist":
		return append(items, sectionRow(""), row{kind: rowMenu, glyph: "♪", title: i18n.T("Launch a music quiz"), action: actWeb, id: "quiz", text: id})
	}
	return items
}

// reportTrack is !: the selected track row, else the track playing, picks a problem to report.
func (m *Model) reportTrack() {
	t := deezer.Track{}
	if it, ok := m.list.SelectedItem().(row); ok && m.screen == screenList && it.kind == rowTrack {
		t = it.track
	} else if ct, ok := m.cur(); ok && !m.episodeMode && engine.KindOf(ct) == "track" {
		t = ct
	}
	if t.ID == "" || m.screen == screenPlaylistPick {
		return
	}
	m.openPicker(screenPlaylistPick)
	m.pickTrack = t
	// The engine's codes with their labels, read now: the language may have changed.
	problems := engine.TrackProblems("")
	items := make([]list.Item, len(problems))
	for i, p := range problems {
		items[i] = row{kind: rowMenu, title: p.Label, action: actReport, id: p.Code}
	}
	m.setList(i18n.T("Report a problem"), items)
	m.screen = screenPlaylistPick
	m.status = ""
}

// aboutItems appends an artist's next concerts (each opens Deezer's page) and biography,
// wrapped to width, to the artist page.
func aboutItems(items []list.Item, a deezer.ArtistAbout, width int) []list.Item {
	if len(a.Concerts) > 0 {
		items = withSection(items, i18n.T("Concerts"))
		for _, c := range a.Concerts {
			date := c.Date
			if d, err := time.Parse("2006-01-02", c.Date[:min(10, len(c.Date))]); err == nil {
				date = engine.DateText(d) // in the app's language, not Deezer's ISO date
			} else if len(date) > 10 {
				date = date[:10]
			}
			items = append(items, row{kind: rowMenu, glyph: "•", title: c.Name, desc: date + " · " + c.Where,
				action: actLink, text: "https://www.deezer.com/concert/" + c.ID})
		}
	}
	if bio := a.Bio; bio != "" { // plain text from the engine
		items = withSection(items, i18n.T("Biography"))
		for _, line := range strings.Split(ansi.Wordwrap(bio, max(20, width-6), ""), "\n") {
			items = append(items, row{kind: rowInfo, title: line})
		}
	}
	return items
}
