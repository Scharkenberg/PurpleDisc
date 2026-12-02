package ui

// Live radio: the engine's Radio page (the favorite stations, then Deezer's rows for the
// account's country). A station plays when opened, the stations listed becoming the queue so
// n and p step through them; what it plays now, a fingerprinted station's song included,
// comes from the engine's now-playing.

import (
	"github.com/Scharkenberg/PurpleDisc/v4/internal/deezer"
	"github.com/Scharkenberg/PurpleDisc/v4/internal/engine"
	"github.com/Scharkenberg/PurpleDisc/v4/internal/i18n"
	"github.com/charmbracelet/bubbles/list"
	tea "github.com/charmbracelet/bubbletea"
)

// radioMsg is the Radio page as read.
type radioMsg struct {
	favorites []deezer.Station
	sections  []deezer.StationSection
}

func (m *Model) radioCmd() tea.Cmd {
	return func() tea.Msg {
		favs := engine.FavoriteStations()
		secs, err := engine.RadioSections()
		if err != nil && len(favs) == 0 {
			return errMsg{err}
		}
		return radioMsg{favorites: favs, sections: secs}
	}
}

// stationRow is a station: its country, or why it does not play.
func stationRow(st deezer.Station) row {
	desc := st.Country
	if !st.Playable {
		desc = i18n.T("This station can't be played.")
	}
	if desc == "" {
		desc = i18n.T("Live radio")
	}
	return row{kind: rowStation, title: st.Name, desc: desc, station: st}
}

// showRadio lists the page.
func (m *Model) showRadio(msg radioMsg) (tea.Model, tea.Cmd) {
	m.loading = false
	var items []list.Item
	add := func(title string, sts []deezer.Station) {
		if len(sts) == 0 {
			return
		}
		items = withSection(items, title)
		for _, st := range sts {
			items = append(items, stationRow(st))
		}
	}
	add(i18n.T("Favorite stations"), msg.favorites)
	for _, s := range msg.sections {
		add(s.Title, s.Stations)
	}
	if len(items) == 0 {
		items = []list.Item{row{kind: rowInfo, title: i18n.T("No stations here right now.")}}
	}
	m.ownPlaylists = false
	m.pageArtist = deezer.ArtistInfo{}
	m.setList(i18n.T("Live radio"), items)
	m.screen = screenList
	m.status = ""
	return m, nil
}

// playStation plays the station of a row, the stations listed with it as the queue.
func (m *Model) playStation(st deezer.Station) tea.Cmd {
	if !st.Playable {
		m.status = i18n.T("This station can't be played.")
		return nil
	}
	var list []deezer.Station
	for _, it := range m.list.Items() {
		if r, ok := it.(row); ok && r.kind == rowStation {
			list = append(list, r.station)
		}
	}
	m.episodeMode, m.episodes = false, nil
	m.loading = true
	m.status = i18n.Tf("Loading: %s", st.Name)
	return func() tea.Msg {
		return playedMsg{name: st.Name, result: engine.PlayStation(st.ID, list)}
	}
}

// liveTimes stands where a station's times would: LIVE, or that it reconnects.
func (m *Model) liveTimes() string {
	if m.ev.np.Reconnecting {
		return i18n.T("Reconnecting…")
	}
	return i18n.T("LIVE")
}
