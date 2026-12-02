//go:build windows

package main

// Live radio: the favorite stations (kept on this device) first, then Deezer's rows of stations
// for the account's country. A station plays when opened; the stations on the page become the
// queue, so Previous and Next step through them.

import (
	"github.com/Scharkenberg/PurpleDisc/v4/internal/bridge"
	"github.com/Scharkenberg/PurpleDisc/v4/internal/deezer"
	"github.com/Scharkenberg/PurpleDisc/v4/internal/engine"
	"github.com/Scharkenberg/PurpleDisc/v4/internal/i18n"
)

// stationRows are stations as rows: the country, or why one does not play.
func stationRows(sts []deezer.Station) []row {
	rs := make([]row, 0, len(sts))
	for _, st := range sts {
		meta := st.Country
		if !st.Playable {
			meta = i18n.T("This station can't be played.")
		}
		rs = append(rs, row{kind: "station", id: st.ID, title: st.Name, meta: meta, art: st.Picture, station: st})
	}
	return rs
}

func (a *app) radio() {
	a.async(func() ([]row, string, error) {
		page, err := engine.RadioPage()
		if err != nil {
			return nil, i18n.T("Live radio"), err
		}
		favs, _ := page["favorites"].([]deezer.Station)
		secs, _ := page["sections"].([]deezer.StationSection)
		rs := section(i18n.T("Favorite stations"), stationRows(favs))
		for _, s := range secs {
			rs = append(rs, section(s.Title, stationRows(s.Stations))...)
		}
		if len(rs) == 0 {
			rs = []row{{kind: "hint", title: i18n.T("No stations here right now.")}}
		}
		return rs, i18n.T("Live radio"), nil
	})
}

// playStation plays the station of row i, the page's stations as the queue.
func (a *app) playStation(i int) {
	st := a.rows[i].station
	if !st.Playable {
		a.announce(i18n.T("This station can't be played."))
		return
	}
	var list []deezer.Station
	seen := map[string]bool{}
	for _, r := range a.rows {
		if r.kind == "station" && !seen[r.id] {
			seen[r.id] = true
			list = append(list, r.station)
		}
	}
	a.episodeMode = false
	a.playbackTitle, a.playbackTrackID = st.Name, st.ID
	a.playbackStatusActive = true
	a.setStatus(i18n.Tf("Loading: %s", st.Name))
	a.setTick(500)
	a.background(false, func() func() {
		result := engine.PlayStation(st.ID, list)
		return func() {
			if result == engine.PlayFailed {
				a.playbackStatusActive = false
				if p := engine.Player(); p != nil {
					a.announce(p.LastError())
				}
			} else if result == engine.PlayStarted {
				a.refreshPlayer()
			}
		}
	})
}

// liveLabel is the playing station's line: what it plays now, its artist and the station.
func liveLabel(now bridge.Track) string {
	switch {
	case now.Name == now.Station || now.Name == "":
		return now.Station
	case now.ArtistLine != "":
		return now.Name + " — " + now.ArtistLine + " · " + now.Station
	}
	return now.Name + " — " + now.Station
}

// liveTimes is where the times stand for a station: LIVE, or that it reconnects.
func liveTimes(reconnecting bool) string {
	if reconnecting {
		return i18n.T("Reconnecting…")
	}
	return i18n.T("LIVE")
}

// item is a row's item as the engine names it, its kind ("track", "live", "episode", "album",
// ...) and id; "" for a row that is no item.
func item(r row) (kind, id string) {
	switch r.kind {
	case "track", "queued":
		return engine.KindOf(r.track), r.track.ID
	case "episode":
		return "episode", r.track.ID
	case "station":
		return "live", r.id
	case "album", "playlist", "artist", "podcast":
		return r.kind, r.id
	}
	return "", ""
}

// refusedLine is the engine's sentence for a refusal's reason, in the app's language.
func refusedLine(reason string) string { return engine.RefusalText(reason, i18n.Locale()) }
