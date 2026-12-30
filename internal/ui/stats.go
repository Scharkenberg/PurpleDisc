package ui

import (
	"fmt"
	"time"

	"charm.land/bubbles/v2/list"
	tea "charm.land/bubbletea/v2"
	"github.com/Scharkenberg/PurpleDisc/v4/internal/deezer"
	"github.com/Scharkenberg/PurpleDisc/v4/internal/engine"
	"github.com/Scharkenberg/PurpleDisc/v4/internal/history"
	"github.com/Scharkenberg/PurpleDisc/v4/internal/i18n"
)

// The Stats periods, in the order every app offers them.
var (
	statsPeriods = []string{engine.Stats4Weeks, engine.Stats6Months, engine.StatsYear, engine.StatsAll}
	statsLabels  = []string{"Last 4 weeks", "Last 6 months", "This year", "All time"}
)

// historyMsg carries the recent plays for the history screen and whether Deezer has a story.
type historyMsg struct {
	recent []history.Entry
	recap  bool
}

// statsMsg carries the listening stats of one period.
type statsMsg struct {
	period int
	stats  history.Stats
}

// historyCmd reads the recent plays off the update loop (the engine keeps them for the filter).
func (m *Model) historyCmd() tea.Cmd {
	return func() tea.Msg {
		recent, err := engine.HistoryRecent(100)
		if err != nil {
			return errMsg{err}
		}
		return historyMsg{recent: recent, recap: engine.RecapAvailable()}
	}
}

// statsCmd reads the stats of period off the update loop.
func (m *Model) statsCmd(period int) tea.Cmd {
	return func() tea.Msg { return statsMsg{period: period, stats: engine.Stats(statsPeriods[period])} }
}

// historyItems are My Deezer Year (always there: it opens the story while Deezer has one) and
// the Stats rows (one per period) over the recent plays, which play by id.
func historyItems(recent []history.Entry, recap bool) []list.Item {
	items := make([]list.Item, 0, len(statsLabels)+len(recent)+2)
	if recap {
		items = append(items, row{kind: rowMenu, glyph: "★", title: i18n.T("My Deezer Year"), desc: i18n.T("Dive into your highlight reel"), action: actRecap})
	} else {
		items = append(items, row{kind: rowInfo, glyph: "★", title: i18n.T("My Deezer Year"), desc: i18n.T("Not available right now.")})
	}
	for i, label := range statsLabels {
		items = append(items, row{kind: rowMenu, glyph: "■", title: i18n.T("Stats"), desc: i18n.T(label), action: actStatsPeriod, id: fmt.Sprint(i)})
	}
	if len(recent) == 0 {
		return append(items, row{kind: rowInfo, title: i18n.T("No listening history yet."), desc: i18n.T("Play something and check back.")})
	}
	items = withSection(items, i18n.T("Recently played"))
	return append(items, historyRows(recent)...)
}

// historyRows are history entries as rows: a station plays again as a station.
func historyRows(recent []history.Entry) []list.Item {
	var items []list.Item
	for _, e := range recent {
		if e.Kind == history.KindLive {
			items = append(items, stationRow(deezer.Station{ID: e.TrackID, Name: e.Title, Picture: e.ArtworkURL, Playable: true}))
			continue
		}
		items = append(items, row{
			kind: rowHistory, histID: e.TrackID, title: e.Title,
			desc: joinDot(e.Artist, engine.DateText(time.Unix(e.StartedAt, 0))+" "+time.Unix(e.StartedAt, 0).Format("15:04")),
		})
	}
	return items
}

// statsItems renders one period's stats: the time, the top tracks (playable), artists and
// albums, and plays by weekday and hour as bars of blocks.
func statsItems(s statsMsg) []list.Item {
	st := s.stats
	if st.Seconds == 0 {
		return []list.Item{row{kind: rowInfo, title: i18n.T("Play something and your stats show up here."), desc: i18n.T(statsLabels[s.period])}}
	}
	items := []list.Item{row{kind: rowInfo, title: i18n.Tf("Listening time: %s", fmtListened(st.Seconds)), desc: i18n.T(statsLabels[s.period])}}
	if len(st.Tracks) > 0 {
		items = withSection(items, i18n.T("Top tracks"))
		for i, t := range st.Tracks {
			items = append(items, row{kind: rowHistory, histID: t.TrackID, title: fmt.Sprintf("%d. %s", i+1, t.Title),
				desc: t.Artist + " · " + i18n.Tn("%d play", "%d plays", t.Plays)})
		}
	}
	if len(st.Artists) > 0 {
		items = withSection(items, i18n.T("Top artists"))
		for i, a := range st.Artists {
			items = append(items, row{kind: rowInfo, title: fmt.Sprintf("%d. %s", i+1, a.Artist), desc: i18n.Tn("%d play", "%d plays", a.Plays)})
		}
	}
	if len(st.Albums) > 0 {
		items = withSection(items, i18n.T("Top albums"))
		for i, a := range st.Albums {
			items = append(items, row{kind: rowInfo, title: fmt.Sprintf("%d. %s", i+1, a.Album), desc: a.Artist + " · " + i18n.Tn("%d play", "%d plays", a.Plays)})
		}
	}
	items = withSection(items, i18n.T("By day of the week"))
	for i, n := range st.Weekdays {
		items = append(items, barRow(i18n.Weekday(i), n, st.Weekdays[:]))
	}
	items = withSection(items, i18n.T("By hour of the day"))
	for h, n := range st.Hours {
		items = append(items, barRow(fmt.Sprintf("%02d", h), n, st.Hours[:]))
	}
	return items
}

// barRow is a count as a bar of blocks (history.Bar).
func barRow(label string, n int, all []int) row {
	return row{kind: rowInfo, title: label + "  " + history.Bar(n, all), desc: i18n.Tn("%d play", "%d plays", n)}
}

// fmtListened renders seconds listened as "3 h 12 min" (or "45 min" under an
// hour).
func fmtListened(sec int64) string {
	h := sec / 3600
	min := (sec % 3600) / 60
	if h > 0 {
		return i18n.Tf("%d h %d min", h, min)
	}
	return i18n.Tf("%d min", min)
}
