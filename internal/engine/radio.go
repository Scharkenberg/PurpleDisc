package engine

// Live radio. A station plays as a queue row marked Live: Next and Previous step through
// the stations of the list it was picked from. Its stream has no length, no seek, no cache
// and no preload; a pause disconnects and a resume reconnects at the live edge
// (internal/audio). What it plays now comes from the stream's ICY titles, or for the
// stations Deezer fingerprints from livestream.getMedia. Deezer keeps no favorite
// stations (measured 2026-11-30: no API takes them), so they are kept here, per account,
// as "livestream:<id>" in the favorites set.

import (
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/Scharkenberg/PurpleDisc/v4/internal/accountdata"
	"github.com/Scharkenberg/PurpleDisc/v4/internal/audio"
	"github.com/Scharkenberg/PurpleDisc/v4/internal/control"
	"github.com/Scharkenberg/PurpleDisc/v4/internal/deezer"
	"github.com/Scharkenberg/PurpleDisc/v4/internal/history"
	pdlog "github.com/Scharkenberg/PurpleDisc/v4/internal/log"
)

// stationsSeen keeps every station read from Deezer (lists, searches, a station's data), for
// queue rows and the favorites list. Deezer has a few hundred stations, so none is dropped.
var stationsSeen = struct {
	sync.Mutex
	m map[string]deezer.Station
}{m: map[string]deezer.Station{}}

func rememberStations(sts []deezer.Station) {
	stationsSeen.Lock()
	defer stationsSeen.Unlock()
	for _, st := range sts {
		if old, ok := stationsSeen.m[st.ID]; ok && st.Picture == "" {
			st.Picture = old.Picture
		}
		st.Streams = nil
		stationsSeen.m[st.ID] = st
	}
}

func seenStation(id string) (deezer.Station, bool) {
	stationsSeen.Lock()
	defer stationsSeen.Unlock()
	st, ok := stationsSeen.m[id]
	return st, ok
}

// RadioSections reads the Radio page's rows of stations (the account's country).
func RadioSections() ([]deezer.StationSection, error) {
	c, err := Online()
	if err != nil {
		return nil, err
	}
	secs, err := c.RadioSections()
	if err != nil {
		return nil, err
	}
	for _, s := range secs {
		rememberStations(s.Stations)
	}
	return secs, nil
}

// SearchStations searches stations by name, at most n.
func SearchStations(q string, n int) ([]deezer.Station, error) {
	c, err := Online()
	if err != nil {
		return nil, err
	}
	sts, err := c.SearchStations(q, n)
	if err != nil {
		return nil, err
	}
	rememberStations(sts)
	if sts == nil {
		sts = []deezer.Station{} // a list for the hosts, never null
	}
	return sts, nil
}

// StationInfo reads one station: its name, logo, country, description and whether it plays.
func StationInfo(id string) (*deezer.Station, error) {
	c, err := Online()
	if err != nil {
		return nil, err
	}
	st, err := c.Station(id)
	if err != nil {
		return nil, err
	}
	rememberStations([]deezer.Station{*st})
	return st, nil
}

// stationRow is a station as a queue row.
func stationRow(st deezer.Station) deezer.Track {
	return deezer.Track{ID: st.ID, Name: st.Name, ArtworkURL: st.Picture, Live: true, Unavailable: !st.Playable}
}

// StationRows makes queue rows of stations (the list a station is played from).
func StationRows(sts []deezer.Station) []deezer.Track {
	out := make([]deezer.Track, 0, len(sts))
	for _, st := range sts {
		if st.ID != "" {
			out = append(out, stationRow(st))
		}
	}
	return out
}

// PlayStation plays station id. list is the stations it was picked from, which become the
// queue (Next and Previous step through them); without it the queue is the station alone.
// Reports as Play does.
func PlayStation(id string, list []deezer.Station) PlayResult {
	seq, done := plays.beginUser()
	defer done()
	if rc := routedRemote(); rc != nil {
		return playStationThere(rc, id)
	}
	p := Player()
	if p == nil {
		return PlayFailed
	}
	rememberStations(list)
	rows := StationRows(list)
	start := -1
	for i, r := range rows {
		if r.ID == id {
			start = i
		}
	}
	if start < 0 {
		st, _ := seenStation(id)
		st.ID = id
		st.Playable = true
		rows, start = []deezer.Track{stationRow(st)}, 0
	}
	queueMu.Lock()
	engineQ.Set(rows, start)
	queueMu.Unlock()
	SetListenContext("livestream", id)
	notifyControlState()
	return startResult(playStationRow(p, rows[start], seq))
}

// errNoStationsThere is a Connect device that cannot play a station (one older than live
// radio answers its request with 404).
var errNoStationsThere = errors.New("the connected device cannot play radio stations")

// playStationThere plays station id on the Connect device; one that cannot is the player's
// error, said as such.
func playStationThere(rc *control.Client, id string) PlayResult {
	st, err := rc.PlayStation(id)
	if err != nil {
		if p := Player(); p != nil {
			p.SetError(fmt.Errorf("%w: %v", errNoStationsThere, err))
		}
		return PlayFailed
	}
	setRemoteState(rc, st)
	return PlayStarted
}

// playStationRow reads the station's streams and starts the one for the quality setting.
// A failure is the player's error, unless a newer play started meanwhile.
func playStationRow(p *audio.Player, row deezer.Track, seq uint64) error {
	fail := func(err error) error {
		if plays.superseded(seq) {
			return errSuperseded
		}
		p.SetError(err)
		return err
	}
	c, err := Online()
	if err != nil {
		return fail(err)
	}
	st, err := c.Station(row.ID)
	if err != nil {
		pdlog.Warn("station %s: %v", row.ID, err)
		return fail(err)
	}
	rememberStations([]deezer.Station{*st})
	plan, err := c.StationPlan(st)
	if err != nil {
		return fail(err)
	}
	cur := stationRow(*st)
	if cur.ArtworkURL == "" {
		cur.ArtworkURL = row.ArtworkURL
	}
	return startPlay(p, plan, 0, seq, func() { setCurrentStation(cur, st.Fingerprinted) })
}

// liveNow is what the playing station plays now, from its stream's titles or Deezer.
var liveNow struct {
	sync.Mutex
	gen          uint64 // the curGen of the station it belongs to
	song         deezer.Track
	reconnecting bool
}

// setCurrentStation makes st the playing station and starts following its titles.
func setCurrentStation(st deezer.Track, fingerprinted bool) {
	curMu.Lock()
	curGen++
	curTrack = st
	curKind = history.KindLive
	gen := curGen
	curMu.Unlock()
	liveNow.Lock()
	liveNow.gen, liveNow.song, liveNow.reconnecting = gen, deezer.Track{}, false
	liveNow.Unlock()
	npUpdate()
	notifyControlState()
	go followStation(gen, st.ID, fingerprinted)
}

// liveSong is the song the station of generation gen plays now ("" title when unknown),
// and whether it waits to reconnect.
func liveSong(gen uint64) (deezer.Track, bool) {
	liveNow.Lock()
	defer liveNow.Unlock()
	if liveNow.gen != gen {
		return deezer.Track{}, false
	}
	return liveNow.song, liveNow.reconnecting
}

// The stream tells when a title or the connection changes (LiveNews); liveStartTick is how often
// the follower looks while the stream has yet to start, liveTick how often it looks otherwise
// (the station stopped or replaced), fingerprintTick how often Deezer is asked for a
// fingerprinted station's song.
const (
	liveStartTick   = time.Second
	liveTick        = 15 * time.Second
	fingerprintTick = 30 * time.Second
)

// followStation follows the titles of the station of generation gen while it is the
// current track: the stream's ICY titles, and for a fingerprinted station Deezer's
// recognised song, which carries a cover.
func followStation(gen uint64, id string, fingerprinted bool) {
	var seenSeq uint64
	var lastAsk time.Time
	t := time.NewTimer(liveStartTick)
	defer t.Stop()
	var news <-chan struct{}
	for {
		select {
		case <-t.C:
		case <-news:
			t.Stop()
		}
		// The next look: at the stream's news, else after liveTick, or while the stream has yet
		// to start, liveStartTick; a fingerprinted station's next ask.
		next := liveTick
		playing := false
		if p := Player(); p != nil {
			news = p.LiveNews()
			playing = p.State() == audio.Playing
		}
		if news == nil {
			next = liveStartTick
		}
		if fingerprinted && playing {
			next = min(next, max(fingerprintTick-time.Since(lastAsk), liveStartTick))
		}
		t.Reset(next)
		curMu.Lock()
		still := curGen == gen
		curMu.Unlock()
		p := Player()
		if !still || p == nil || routedRemote() != nil {
			return
		}
		if !p.IsLive() {
			if st := p.State(); st == audio.Stopped || st == audio.Errored {
				return
			}
			continue // the stream has yet to start
		}
		song, reconnecting := liveSong(gen)
		changed := false
		if r := p.LiveReconnecting(); r != reconnecting {
			reconnecting, changed = r, true
		}
		if title, seq := p.LiveTitle(); seq != seenSeq {
			seenSeq = seq
			artist, name := deezer.SplitStreamTitle(title)
			if !fingerprinted || song.Name == "" {
				song = deezer.Track{ID: findSong(artist, name), Name: name}
				if artist != "" {
					song.Artists = []deezer.Artist{{Name: artist}}
				}
				changed = true
			}
		}
		if fingerprinted && p.State() == audio.Playing && time.Since(lastAsk) >= fingerprintTick {
			lastAsk = time.Now()
			if c := netClient(); c != nil {
				if got, err := c.StationNowPlaying(id); err == nil && got.Name != "" && got.Name != song.Name {
					song, changed = got, true
				}
			}
		}
		if changed {
			liveNow.Lock()
			if liveNow.gen == gen {
				liveNow.song, liveNow.reconnecting = song, reconnecting
			}
			liveNow.Unlock()
			npUpdate()
			notifyControlState()
		}
	}
}

// ---- favorite stations (this device, per account: internal/accountdata) ----

// FavoriteStations is the account's favorite stations, newest first.
func FavoriteStations() []deezer.Station { return accountdata.Stations(offlineUser()) }

// stationFavKeys is the account's favorite stations as favorites-set keys.
func stationFavKeys(uid string) []string {
	var out []string
	for _, st := range accountdata.Stations(uid) {
		out = append(out, "livestream:"+st.ID)
	}
	return out
}

// stationFavorite reports whether station id is a favorite of the account: from accountdata's
// copy in memory, which follows the file when another app changes it.
func stationFavorite(id string) bool { return accountdata.HasStation(offlineUser(), id) }

// setStationFavorite adds (on) or removes a favorite station of the signed-in account.
// What the list shows of it comes from the stations read before, else from Deezer.
func setStationFavorite(id string, on bool) error {
	uid := offlineUser()
	if uid == "" {
		return errNotReady
	}
	st := deezer.Station{ID: id}
	if on {
		var ok bool
		if st, ok = seenStation(id); !ok {
			got, err := StationInfo(id)
			if err != nil {
				return err
			}
			st = *got
		}
	}
	if err := accountdata.SetStation(uid, st, on); err != nil {
		return err
	}
	keep("livestream:"+id, on)
	return nil
}

// RadioPage is the Radio page: the favorite stations first, then Deezer's rows for the
// account's country. Offline, or when the rows cannot be read, the favorites alone (an
// error only when there are none either).
func RadioPage() (map[string]any, error) {
	favs := FavoriteStations()
	secs, err := RadioSections()
	if err != nil && len(favs) == 0 {
		return nil, err
	}
	if secs == nil {
		secs = []deezer.StationSection{}
	}
	return map[string]any{"favorites": favs, "sections": secs}, nil
}

// PlayStationRow plays station id and leaves the queue as it is: for a host whose own queue
// holds the station and is mirrored to the engine's. Reports as Play does.
func PlayStationRow(id string) PlayResult {
	seq, done := plays.beginUser()
	defer done()
	if rc := routedRemote(); rc != nil {
		return playStationThere(rc, id)
	}
	p := Player()
	if p == nil {
		return PlayFailed
	}
	st, _ := seenStation(id)
	st.ID, st.Playable = id, true
	return startResult(playStationRow(p, stationRow(st), seq))
}

// findSong is the Deezer track a station's title names: the first search result whose title
// and artist are the title's, ignoring case, either way round (some stations send "Title -
// Artist"); "" when none is, or when the title names no artist. One search per song change.
func findSong(artist, name string) string {
	c := netClient()
	if c == nil || artist == "" || name == "" {
		return ""
	}
	// Tracks only: one search, not the four of a full Search (albums, artists, playlists).
	tracks, err := c.SearchTracks("", artist+" "+name)
	if err != nil {
		return ""
	}
	is := func(t deezer.Track, title, by string) bool {
		return strings.EqualFold(t.Name, title) && strings.Contains(strings.ToLower(t.ArtistLine()), strings.ToLower(by))
	}
	for _, t := range tracks {
		if is(t, name, artist) || is(t, artist, name) {
			return t.ID
		}
	}
	return ""
}
