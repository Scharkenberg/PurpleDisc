package ui

// The private session, a track list's filter and sort, smart downloads and scrobbling: the
// settings rows and the screens over the engine's calls.

import (
	"slices"
	"strings"

	"charm.land/bubbles/v2/list"
	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"github.com/Scharkenberg/PurpleDisc/v4/internal/deezer"
	"github.com/Scharkenberg/PurpleDisc/v4/internal/engine"
	"github.com/Scharkenberg/PurpleDisc/v4/internal/history"
	"github.com/Scharkenberg/PurpleDisc/v4/internal/i18n"
)

// sortLabels name engine.ListSorts.
var sortLabels = []string{"Default order", "Title A–Z", "Artist A–Z", "Album A–Z", "Recently added", "Length"}

// filterList shows the list's rows whose title, artist or album holds m.filterText, in
// m.sortKey's order (the engine's); they play in the order shown.
func (m *Model) filterList() {
	key, title, text, sort := m.listKey, m.listTitle, m.filterText, m.sortKey
	var items []list.Item
	if strings.HasPrefix(key, "library:") { // the favorite albums, artists or podcasts
		items = m.filterLibrary()
	}
	switch rows := engine.FilterRows(key, text, sort).(type) {
	case []history.Entry:
		items = historyRows(rows)
	case []deezer.Track:
		for _, t := range rows {
			items = append(items, trackRow(t))
		}
		m.browse = rows
	}
	shown := title
	if i := slices.Index(engine.ListSorts, sort); i > 0 { // the order shown, in the title
		shown += " · " + i18n.T(sortLabels[i])
	}
	if text != "" {
		shown += " · " + text
	}
	m.setList(shown, items)
	m.listKey, m.listTitle, m.filterText, m.sortKey = key, title, text, sort
}

// listeningSettings are the Listening group's first rows: the private session, one player at
// a time, play reporting (free plans), ListenBrainz and Last.fm.
func (m *Model) listeningSettings() []setting {
	s := []setting{
		{label: "Private session", group: "Listening", line: "setPrivateLine", value: func() string { return boolLabel(engine.Private()) }, change: func() tea.Cmd {
			engine.SetPrivate(!engine.Private())
			return nil
		}},
		{label: "One player at a time", line: "setSingleLine", value: func() string { return boolLabel(engine.SingleDevice()) }, change: func() tea.Cmd {
			engine.SetSingleDevice(!engine.SingleDevice())
			return nil
		}},
	}
	if !m.acct.Premium {
		s = append(s, setting{label: "Don't report my plays", line: "setReportOffLine", value: func() string { return boolLabel(engine.AdsDisabled()) }, change: func() tea.Cmd {
			if err := engine.SetAdsDisabled(!engine.AdsDisabled()); err != nil {
				m.status = i18n.Tf("Error: %s", err.Error())
			}
			return nil
		}})
	}
	return append(s,
		setting{label: "ListenBrainz", value: scrobbleState, change: func() tea.Cmd { return m.scrobbleAction() }},
		setting{label: "Last.fm", line: "setLastfmLine", value: func() string { return i18n.T("Open Deezer settings") },
			change: func() tea.Cmd { openInBrowser(engine.ScrobbleState().LastFM); return nil }})
}

// scrobbleState is ListenBrainz's row value: what enter does next, or the account, then the
// service's last refusal in its own words.
func scrobbleState() string {
	s := engine.ScrobbleState()
	v := i18n.T("enter the user token")
	if s.Name != "" {
		v = i18n.Tf("Connected as %s", s.Name)
	}
	if s.Error != "" {
		v += " · " + s.Error
	}
	return v
}

// scrobbleAction runs ListenBrainz's row: a prompt for the token, or disconnect.
func (m *Model) scrobbleAction() tea.Cmd {
	if engine.ScrobbleState().Name == "" {
		m.plPrompt, m.plReturn = plScrobble, screenSettings
		m.search.SetValue("")
		m.search.EchoMode = textinput.EchoPassword // a token: not shown as typed (endTokenEdit restores)
		m.search.Focus()
		m.screen = screenPlaylistPrompt
		m.status = i18n.T("enter the user token")
		return nil
	}
	return func() tea.Msg { return scrobbleMsg{err: engine.ScrobbleDisconnect()} }
}

// scrobbleMsg is a scrobble action's outcome.
type scrobbleMsg struct{ err error }

// scrobbleConnectCmd connects ListenBrainz with token off the update loop.
func scrobbleConnectCmd(token string) tea.Cmd {
	return func() tea.Msg { return scrobbleMsg{err: engine.ScrobbleConnect(token)} }
}
