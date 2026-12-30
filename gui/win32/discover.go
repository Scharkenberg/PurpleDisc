//go:build windows

package main

// What Deezer's app offers beside the catalog, in the Go menu and on the rows: My Deezer Month,
// the notification center, Music Together, the music quizzes and Playlist with AI (Deezer's
// pages, in the browser as My Deezer Year), an album's other versions, an artist's concerts and
// biography, new releases, Report a problem, the AI-music filter and Flow's tuner.

import (
	"fmt"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"github.com/Scharkenberg/PurpleDisc/v4/internal/deezer"
	"github.com/Scharkenberg/PurpleDisc/v4/internal/engine"
	"github.com/Scharkenberg/PurpleDisc/v4/internal/i18n"
)

const (
	idMonths        = 500
	idInbox         = 501
	idGroups        = 502
	idQuiz          = 503
	idAIPlaylist    = 504
	idAIFilter      = 505
	idTune          = 506
	idQuizPlaylist  = 507
	idGroupMix      = 510
	idGroupPlaylist = 511
	idGroupInvite   = 512
	idGroupRefresh  = 513
	idGroupLeave    = 514
	idReport        = 520 // + the index in engine.TrackProblems
)

// reportProblems are the problems a report names, Deezer's codes with the labels in the app's
// language, read when the menu is built so a language change shows.
var reportProblems []engine.TrackProblem

// appendDiscover adds the Go menu's pages and the app menu's AI-music filter.
func (a *app) appendDiscover(menu uintptr, needs func(bool) uintptr, signedIn bool) {
	switch menu {
	case a.menuGo:
		a.appendItem(menu, needs(signedIn), idMonths, engine.Text("recapsTitle", "")) // the year, the channel, the months
		inbox := i18n.T("Notifications")
		if a.unseen > 0 { // the bell's count
			inbox = i18n.Tf("New notifications: %d", a.unseen)
		}
		a.appendItem(menu, needs(signedIn), idInbox, inbox)
		a.appendItem(menu, needs(signedIn), idGroups, i18n.T("Music Together"))
		a.appendItem(menu, needs(signedIn), idQuiz, i18n.T("Music quizzes"))
		a.appendItem(menu, needs(signedIn), idAIPlaylist, i18n.T("Playlist with AI"))
	case a.menuApp:
		// Deezer's answer is read once, off the menu; the item waits for it.
		if !a.aiFilterRead && signedIn {
			a.aiFilterRead = true
			go func() {
				on, err := engine.AIFilter()
				// A failed read is tried again the next time the menu opens.
				a.dispatch(func() { a.aiFilter, a.aiFilterKnown, a.aiFilterRead = on, err == nil, err == nil })
			}()
		}
		a.appendItem(menu, check(a.aiFilter)|needs(a.aiFilterKnown), idAIFilter, i18n.T("Hide AI-generated music from search results"))
	}
}

// appendRowDiscover adds a row's own items: Report a problem on a track, a quiz on a playlist,
// the tuner on a Flow, and a group's.
func (a *app) appendRowDiscover(menu uintptr, r row) {
	switch {
	case (r.kind == "track" || r.kind == "queued") && !r.track.Live && !r.track.Episode && r.kind != "episode":
		s, _, _ := procCreatePopupMenu.Call()
		a.appendItem(menu, mfPopup, s, i18n.T("Report a problem"))
		reportProblems = engine.TrackProblems("")
		for i, p := range reportProblems {
			a.appendItem(s, 0, uintptr(idReport+i), p.Label)
		}
	case r.kind == "playlist":
		a.appendItem(menu, 0, idQuizPlaylist, i18n.T("Launch a music quiz"))
	case r.kind == "flowMood":
		a.appendItem(menu, 0, idTune, i18n.T("Tune this Flow"))
	case r.kind == "group":
		g := a.groups[r.id]
		a.appendItem(menu, grayedUnless(g.Ready), idGroupMix, i18n.T("Group mix"))
		a.appendItem(menu, grayedUnless(g.Playlist != ""), idGroupPlaylist, i18n.T("Group playlist"))
		a.appendItem(menu, 0, idGroupInvite, i18n.T("Invite friends"))
		a.appendItem(menu, grayedUnless(g.Ready), idGroupRefresh, i18n.T("New mix"))
		a.appendItem(menu, 0, idGroupLeave, i18n.T("Leave the group"))
	}
}

func grayedUnless(on bool) uintptr {
	if on {
		return 0
	}
	return mfGrayed
}

// discoverCommand runs one of this file's commands; false for another id.
func (a *app) discoverCommand(id int) bool {
	r, picked := a.selectedRow()
	switch {
	case id == idMonths:
		a.months()
	case id == idInbox:
		a.inbox()
	case id == idGroups:
		a.groupsPage()
	case id == idQuiz:
		a.webPage("quiz", "")
	case id == idAIPlaylist:
		a.webPage("aiplaylist", "")
	case id == idQuizPlaylist && picked:
		a.webPage("quiz", r.id)
	case id == idAIFilter:
		on := !a.aiFilter
		a.background(false, func() func() {
			err := engine.SetAIFilter(on)
			return func() {
				if err != nil {
					a.announce(err.Error())
					return
				}
				a.aiFilter = on
			}
		})
	case id == idTune && picked:
		a.tune(r.id, r.title)
	case id >= idReport && id < idReport+len(reportProblems) && picked:
		problem := reportProblems[id-idReport].Code
		a.background(false, func() func() {
			err := engine.ReportTrack(r.track.ID, problem)
			return func() {
				if err != nil {
					a.announce(err.Error())
				} else {
					a.announce(i18n.T("Thanks, reported."))
				}
			}
		})
	case id >= idGroupMix && id <= idGroupLeave && picked:
		a.groupCommand(id, a.groups[r.id])
	default:
		return false
	}
	return true
}

func (a *app) selectedRow() (row, bool) {
	i := a.selected()
	if i < 0 || i >= len(a.rows) {
		return row{}, false
	}
	return a.rows[i], true
}

// webPage opens one of Deezer's pages in the browser, in its web mode, with the browser's own
// Deezer session.
func (a *app) webPage(kind, id string) {
	go func() {
		url := engine.WebPage(kind, id, "", i18n.Locale(), false)
		a.dispatch(func() { a.openOr(url) })
	}()
}

func (a *app) openOr(url string) {
	if url == "" {
		a.announce(i18n.T("Not available right now."))
		return
	}
	a.openURL(url)
}

// monthName is a month's name in the app's language.
func monthName(m int) string { return engine.MonthName(m) }

// months is My Deezer recaps: the year's deck while Deezer has one, Deezer's channel for the year,
// then the months Deezer unlocked, each opening its story.
func (a *app) months() {
	a.async(func() ([]row, string, error) {
		ms, err := engine.MonthRecaps(12)
		rows := make([]row, 0, len(ms)+2)
		// The year's deck and Deezer's channel for the year, reachable without the deck.
		if engine.RecapAvailable() {
			rows = append(rows, row{kind: "channelItem", id: "story\x00mdy\x00", title: i18n.T("My Deezer Year"), meta: i18n.T("Dive into your highlight reel")})
		}
		rows = append(rows, row{kind: "channelItem", id: "channel\x00" + engine.RecapChannel + "\x00", title: engine.Text("recapChannel", ""), meta: engine.Text("recapChannelLine", "")})
		for _, m := range ms {
			meta := m.Message // the engine lists unlocked months only
			if !m.Seen {
				meta = "● " + meta
			}
			rows = append(rows, row{kind: "month", id: fmt.Sprintf("%d-%d", m.Year, m.Month), title: fmt.Sprintf("%s %d", monthName(m.Month), m.Year), meta: meta, art: m.Picture})
		}
		return rows, engine.Text("recapsTitle", ""), err
	})
}

// inbox lists the notification center; a row opens what it names. The look is recorded.
func (a *app) inbox() {
	a.async(func() ([]row, string, error) {
		n, err := engine.ReadNotifications()
		rows := make([]row, 0, len(n.Items))
		for _, it := range n.Items {
			title := it.Title
			if !it.Read {
				title = "● " + title
			}
			rows = append(rows, row{kind: "note", id: it.Kind + ":" + it.ItemID, title: title, meta: strings.Trim(it.Subtitle+" · "+it.Footer, " ·"), art: it.Picture})
		}
		engine.NotificationsSeen("") // the newest of this read
		a.dispatch(func() { a.unseen = 0 })
		if len(rows) == 0 && err == nil {
			rows = []row{{kind: "hint", title: i18n.T("You currently have no notifications.")}}
		}
		return rows, i18n.T("Notifications"), err
	})
}

// groupsPage lists the account's Music Together groups, after Create a group and Join group (the
// link typed in the field).
func (a *app) groupsPage() {
	a.async(func() ([]row, string, error) {
		gs, err := engine.Groups()
		rows := []row{
			{kind: "newGroup", title: "+ " + i18n.T("Create a group")},
			{kind: "joinGroup", title: i18n.T("Join group"), meta: i18n.T("A group's link")},
		}
		groups := map[string]deezer.Group{}
		for _, g := range gs {
			groups[g.ID] = g
			meta := strings.Join(g.Members, ", ")
			if !g.Ready {
				meta += " · " + i18n.T("The group mix comes once a friend joins.")
			}
			rows = append(rows, row{kind: "group", id: g.ID, title: g.Name, meta: meta})
		}
		a.dispatch(func() { a.groups = groups })
		return rows, i18n.T("Music Together"), err
	})
}

func (a *app) groupCommand(id int, g deezer.Group) {
	change := func(action string) {
		page := a.page
		a.background(false, func() func() {
			err := engine.GroupChange(action, g.ID)
			return func() {
				if err != nil {
					a.announce(err.Error())
					return
				}
				if a.page != page { // the user went on meanwhile: the page stays theirs
					a.announce(i18n.T("Done"))
					return
				}
				a.back()
				a.groupsPage()
			}
		})
	}
	switch id {
	case idGroupMix:
		a.playGroupMix(g)
	case idGroupPlaylist:
		a.activate(row{kind: "playlist", id: g.Playlist, title: g.Name}, -1)
	case idGroupInvite:
		if a.setClipboard(g.Link) {
			a.announce(i18n.T("Link copied."))
		}
	case idGroupRefresh:
		change("refresh")
	case idGroupLeave:
		if a.confirm(g.Name, i18n.T("Leave the group")) {
			change("leave")
		}
	}
}

func (a *app) playGroupMix(g deezer.Group) {
	a.async(func() ([]row, string, error) {
		ts, err := engine.GroupMix(g.ID)
		return trackRows(ts), g.Name + " · " + i18n.T("Group mix"), err
	})
}

// tune lists one Flow's genres, ✓ for those it draws from; a row turns its genre on or off.
func (a *app) tune(flow, title string) {
	a.tuning = flow
	a.async(func() ([]row, string, error) {
		cs, err := engine.FlowTuning(flow)
		rows := make([]row, 0, len(cs))
		for _, c := range cs {
			mark := "    "
			if c.On {
				mark = "✓ "
			}
			rows = append(rows, row{kind: "cluster", id: c.ID, title: mark + c.Title, meta: strings.Join(c.Artists, ", ")})
		}
		return rows, i18n.T("Tune this Flow") + " · " + title, err
	})
}

// activateDiscover opens this file's rows; false for another kind.
func (a *app) activateDiscover(r row) bool {
	switch r.kind {
	case "month":
		a.openMonth(r.id)
	case "note":
		// A track or an episode plays; an item with a page opens under its own name (the
		// notification's line is Deezer's sentence about it).
		switch kind, id, _ := strings.Cut(r.id, ":"); kind {
		case "track", "episode":
			a.playTrack(deezer.Track{ID: id}, kind == "episode")
		case "album", "artist", "playlist", "podcast":
			a.activate(row{kind: kind, id: id}, -1)
		}
	case "newGroup":
		page := a.page
		a.background(false, func() func() {
			_, err := engine.CreateGroup("")
			return func() {
				if err != nil {
					a.announce(err.Error())
					return
				}
				if a.page != page { // the user went on meanwhile: the page stays theirs
					a.announce(i18n.T("Done"))
					return
				}
				a.back()
				a.groupsPage()
			}
		})
	case "joinGroup":
		link := a.query()
		if link == "" {
			a.announce(i18n.T("A group's link"))
			return true
		}
		page := a.page
		a.background(false, func() func() {
			err := engine.GroupChange("join", link)
			return func() {
				if err != nil {
					a.announce(err.Error())
					return
				}
				if a.page != page { // the user went on meanwhile: the page stays theirs
					a.announce(i18n.T("Done"))
					return
				}
				a.back()
				a.groupsPage()
			}
		})
	case "group":
		if g := a.groups[r.id]; g.Ready {
			a.playGroupMix(g)
		} else if g.Playlist != "" {
			a.activate(row{kind: "playlist", id: g.Playlist, title: g.Name}, -1)
		}
	case "cluster":
		on := !strings.HasPrefix(r.title, "✓")
		flow := a.tuning
		a.background(false, func() func() {
			err := engine.SetFlowTuning(flow, map[string]bool{r.id: on}, false)
			return func() {
				if err != nil {
					a.announce(err.Error())
					return
				}
				from, to := "✓ ", "    "
				if on {
					from, to = to, from
				}
				for i := range a.rows {
					if a.rows[i].id == r.id {
						a.rows[i].title = strings.Replace(a.rows[i].title, from, to, 1)
					}
				}
				a.showPage(a.rows, a.page, false)
			}
		})
	case "versions":
		a.async(func() ([]row, string, error) {
			vs, err := engine.AlbumVersions(r.id)
			return albumRows(vs), r.title, err
		})
	case "concert":
		a.openURL("https://www.deezer.com/concert/" + r.id)
	case "bio":
		t, _ := syscall.UTF16PtrFromString(i18n.T("Biography"))
		b, _ := syscall.UTF16PtrFromString(r.meta)
		procMessageBox.Call(a.hwnd, uintptr(unsafe.Pointer(b)), uintptr(unsafe.Pointer(t)), 0x40) // MB_ICONINFORMATION
	default:
		return false
	}
	return true
}

// aboutRows are an artist's next concerts and biography, for its page.
func aboutRows(id string) []row {
	ab, err := engine.ArtistAbout(id)
	if err != nil {
		return nil
	}
	var cs []row
	for _, c := range ab.Concerts {
		when := c.Date
		if t, err := time.Parse(time.RFC3339, c.Date); err == nil {
			when = t.Local().Format("2006-01-02")
		}
		cs = append(cs, row{kind: "concert", id: c.ID, title: c.Name, meta: when + " · " + c.Where})
	}
	rows := section(i18n.T("Concerts"), cs)
	if bio := ab.Bio; bio != "" { // plain text from the engine
		first, _, _ := strings.Cut(bio, "\n")
		rows = append(rows, section(i18n.T("Biography"), []row{{kind: "bio", title: first, meta: bio}})...)
	}
	return rows
}
