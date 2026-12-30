package ui

import (
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/Scharkenberg/PurpleDisc/v4/internal/deezer"
	"github.com/Scharkenberg/PurpleDisc/v4/internal/engine"
	"github.com/Scharkenberg/PurpleDisc/v4/internal/i18n"
)

func TestNotificationRowOpensItsItem(t *testing.T) {
	r := notificationRow(deezer.Notification{Title: "New album", Subtitle: "Artist", Footer: "Today", Kind: "album", ItemID: "7"})
	if r.kind != rowAlbum || r.album.ID != "7" || r.desc != "Artist · Today" || r.right != "•" {
		t.Fatalf("row = %+v", r)
	}
	if r := notificationRow(deezer.Notification{Title: "News", Read: true}); r.kind != rowInfo || r.right != "" {
		t.Fatalf("a read notification without an item should be an info row: %+v", r)
	}
}

func TestInboxListsAndClearsTheBadge(t *testing.T) {
	m := interactionModel(screenMenu)
	m.unseen = 3
	_, _ = m.Update(inboxMsg{engine.Notifications{Items: []deezer.Notification{{ID: "1", Title: "A", Kind: "artist", ItemID: "9"}}}})
	if m.unseen != 0 || m.screen != screenList || len(m.list.Items()) != 1 || m.list.Items()[0].(row).kind != rowArtist {
		t.Fatalf("unseen=%d screen=%v items=%d", m.unseen, m.screen, len(m.list.Items()))
	}
}

func TestMonthsOnlyOpenUnlockedOnes(t *testing.T) {
	m := interactionModel(screenMenu)
	_, _ = m.Update(monthsMsg{[]deezer.MonthRecap{{Year: 2026, Month: 11, Available: true, Message: "Hi"}, {Year: 2026, Month: 10}}})
	items := m.list.Items()
	if c := items[0].(row); c.action != actChannel || c.id != engine.RecapChannel {
		t.Fatalf("first row = %+v, want the year's channel", c)
	}
	items = items[2:] // the channel and the months' heading first; the year's deck too while Deezer has it
	if a, b := items[0].(row), items[1].(row); a.action != actMonth || a.id != "2026-11" || a.title != "November 2026" || a.glyph == "" || b.kind != rowInfo {
		t.Fatalf("rows = %+v / %+v", a, b)
	}
}

func TestMonthBannerOnHome(t *testing.T) {
	m := interactionModel(screenMenu)
	_, _ = m.Update(newsMsg{unseen: 2, month: &deezer.MonthRecap{Year: 2026, Month: 11, Available: true}})
	var banner, inbox row
	for _, it := range m.list.Items() {
		switch r := it.(row); r.action {
		case actMonth:
			banner = r
		case actInbox:
			inbox = r
		}
	}
	if banner.id != "2026-11" || inbox.desc != "New notifications: 2" {
		t.Fatalf("banner=%+v inbox=%+v", banner, inbox)
	}
}

func TestFlowTunerKeepsTheCursor(t *testing.T) {
	m := interactionModel(screenList)
	msg := tuneMsg{"mood", "Chill", []deezer.FlowCluster{{ID: "a", Title: "Jazz", On: true}, {ID: "b", Title: "Soul"}}}
	_, _ = m.Update(msg)
	if n := len(m.list.Items()); n != 3 || m.list.Items()[2].(row).action != actFlowReset {
		t.Fatalf("items = %d", n)
	}
	if r := m.list.Items()[0].(row); r.action != actFlowCluster || !r.on || r.glyph != "●" {
		t.Fatalf("cluster row = %+v", r)
	}
	m.list.Select(1)
	_, _ = m.Update(msg)
	if m.list.Index() != 1 || m.tuneFlow != "mood" || m.tuneTitle != "Chill" {
		t.Fatalf("index=%d flow=%q", m.list.Index(), m.tuneFlow)
	}
}

func TestGroupActionsAndLeaveConfirm(t *testing.T) {
	m := interactionModel(screenMenu)
	g := deezer.Group{ID: "g", Name: "Friends", Ready: true, Playlist: "p", Link: "https://www.deezer.com/musictogether/group/g/join"}
	_, _ = m.Update(groupsMsg{[]deezer.Group{g}})
	if r := m.list.Items()[3].(row); r.action != actGroup || r.group.ID != "g" {
		t.Fatalf("group row = %+v", r)
	}
	_, _ = m.showMenuList(g.Name, groupRows(g))
	var leave row
	for _, it := range m.list.Items() {
		if r := it.(row); r.action == actGroupLeave {
			leave = r
		}
	}
	_, _ = m.discoverAction(leave)
	if m.leaveGroup == nil || m.hintLine() == "" {
		t.Fatal("leave should ask first")
	}
	keyRunes(m, 'n')
	if m.leaveGroup != nil {
		t.Fatal("n should cancel")
	}
	if rs := groupRows(deezer.Group{Name: "Solo"}); len(rs) != 3 || rs[0].(row).kind != rowInfo {
		t.Fatalf("a group not ready has no mix: %d rows", len(rs))
	}
}

func TestReportPickerRestoresTheList(t *testing.T) {
	m := interactionModel(screenList)
	setTrackList(m, testTracks(2))
	keyRunes(m, '!')
	if m.screen != screenPlaylistPick || len(m.list.Items()) != len(engine.TrackProblems("")) || m.pickTrack.ID != "a" {
		t.Fatalf("screen=%v items=%d", m.screen, len(m.list.Items()))
	}
	_, _ = m.handleKey(tea.KeyPressMsg{Code: tea.KeyEsc})
	if m.screen != screenList || len(m.list.Items()) != 2 {
		t.Fatalf("esc should restore the list: screen=%v items=%d", m.screen, len(m.list.Items()))
	}
}

// Join group's reply reaches the screen: the prompt closing moves the navigation on, and a reply
// asked through navCmd before that move was dropped (the list never refreshed, "Loading…" stayed).
func TestJoinGroupReplyIsApplied(t *testing.T) {
	m := interactionModel(screenList)
	m.screen, m.plPrompt, m.plReturn = screenPlaylistPrompt, plJoinGroup, screenList
	m.search.SetValue("https://www.deezer.com/musictogether/group/g1/join")
	prev := m.screen
	_, cmd := m.handleKey(tea.KeyPressMsg{Code: tea.KeyEnter})
	if m.screen != prev {
		m.nav++ // as Update does on a screen change
	}
	if cmd == nil {
		t.Fatal("Enter should ask to join")
	}
	_, _ = m.Update(cmd()) // signed out here: the engine answers an error
	if m.status == i18n.T("Loading…") {
		t.Fatalf("the join's reply was dropped: status %q", m.status)
	}
}

// A load dropped as stale (the screen moved on, as when another player takes over) takes its
// "Loading…" with it, so the hint line comes back.
func TestStaleLoadClearsLoadingStatus(t *testing.T) {
	m := interactionModel(screenMenu)
	m.loading, m.status = true, i18n.T("Loading…")
	m.nav, m.navReq = 5, 4
	_, _ = m.Update(navMsg{gen: 4})
	if m.loading || m.status != "" {
		t.Fatalf("loading=%v status=%q after a stale reply", m.loading, m.status)
	}
}
