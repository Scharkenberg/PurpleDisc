package engine

import (
	"errors"
	"github.com/Scharkenberg/PurpleDisc/v4/internal/preload"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Scharkenberg/PurpleDisc/v4/internal/accountdata"
	"github.com/Scharkenberg/PurpleDisc/v4/internal/audio"
	"github.com/Scharkenberg/PurpleDisc/v4/internal/deezer"
	"github.com/Scharkenberg/PurpleDisc/v4/internal/history"
)

// stationEngine is offlineEngine with a player that plays (silently), for stations.
func stationEngine(t *testing.T) *fakeDeezer {
	t.Helper()
	fd := offlineEngine(t, "1001")
	p := audio.NewSilentPlayer()
	mu.Lock()
	player = p
	mu.Unlock()
	t.Cleanup(func() {
		p.Close()
		resetEngineQueue()
	})
	return fd
}

func stations(ids ...string) []deezer.Station {
	out := make([]deezer.Station, len(ids))
	for i, id := range ids {
		out[i] = deezer.Station{ID: id, Name: "Station " + id, Picture: "logo" + id, Playable: true}
	}
	return out
}

func waitUntil(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// A station plays from the row it was picked from: the queue holds the row's stations, the
// state says live with no seek, the stream asked for is the quality's, and Next and Previous
// step through the stations (Previous never restarts one).
func TestStationQueueAndState(t *testing.T) {
	fd := stationEngine(t)
	if r := PlayStation("s1", stations("s1", "s2", "s3")); r != PlayStarted {
		t.Fatalf("PlayStation = %v", r)
	}
	ts, idx, _ := QueueSnapshot()
	if len(ts) != 3 || idx != 0 || !ts[1].Live || ts[1].Name != "Station s2" {
		t.Fatalf("queue %+v at %d", ts, idx)
	}
	st := engineState()
	if st.Kind != "live" || !st.Live || st.CanSeek || st.Track == nil || st.Track.Kind != "live" ||
		!strings.Contains(st.Track.Link, "/livestream/s1") || st.DurationMS != 0 {
		t.Fatalf("state %+v, track %+v", st, st.Track)
	}
	np, ok := NowPlaying()
	if !ok || !np.Live || np.Station != "Station s1" || np.Kind != "live" {
		t.Fatalf("now playing %+v", np)
	}
	// The player connects on its own goroutine: the 128 kbps MP3 at Normal quality.
	waitUntil(t, "the stream request", func() bool {
		fd.mu.Lock()
		defer fd.mu.Unlock()
		return strings.Contains(strings.Join(fd.logs, "\n"), "stream /live/s1/128")
	})

	Next()
	if cur, kind := currentTrackSnapshot(); cur.ID != "s2" || kind != history.KindLive {
		t.Fatalf("after Next: %s (%s)", cur.ID, kind)
	}
	time.Sleep(50 * time.Millisecond)
	Previous()
	if cur, _ := currentTrackSnapshot(); cur.ID != "s1" {
		t.Fatalf("after Previous: %s, want s1", cur.ID)
	}

	// The listen goes to the log as a station.
	waitUntil(t, "the listen log", func() bool {
		fd.mu.Lock()
		defer fd.mu.Unlock()
		for _, l := range fd.logs {
			if strings.HasPrefix(l, "log.listen") && strings.Contains(l, `"live_stream"`) {
				return true
			}
		}
		return false
	})
}

// A favorite station is kept on this device, in the favorites set, and taken back.
func TestStationFavorites(t *testing.T) {
	stationEngine(t)
	rememberStations(stations("s7"))
	if err := SetFavorite("livestream", "s7", true); err != nil {
		t.Fatal(err)
	}
	favs := FavoriteStations()
	if len(favs) != 1 || favs[0].ID != "s7" || favs[0].Name != "Station s7" {
		t.Fatalf("favorites %+v", favs)
	}
	if IsFavorite("livestream", "s7") != 1 || !accountdata.HasStation("1001", "s7") {
		t.Fatal("the favorite is not known")
	}
	// One not seen before is read from Deezer for its name.
	if err := SetFavorite("livestream", "s9", true); err != nil {
		t.Fatal(err)
	}
	if favs = FavoriteStations(); len(favs) != 2 || favs[0].ID != "s9" || favs[0].Name != "Station s9" {
		t.Fatalf("favorites %+v, the newest first", favs)
	}
	if err := SetFavorite("livestream", "s7", false); err != nil {
		t.Fatal(err)
	}
	if IsFavorite("livestream", "s7") != 0 || len(FavoriteStations()) != 1 {
		t.Fatalf("s7 still a favorite: %+v", FavoriteStations())
	}
	// The remote's heart on a playing station is its favorite.
	if PlayStation("s9", nil) != PlayStarted {
		t.Fatal("play")
	}
	if st := engineState(); st.Liked == nil || !*st.Liked {
		t.Fatalf("liked %v, want the favorite", st.Liked)
	}
	if err := likeCurrent(false); err != nil || IsFavorite("livestream", "s9") != 0 {
		t.Fatalf("likeCurrent(false): %v, favorite %d", err, IsFavorite("livestream", "s9"))
	}
	// Another account sees none of them.
	if accountdata.HasStation("1002", "s9") || len(accountdata.Stations("1002")) != 0 {
		t.Fatal("another account sees the favorites")
	}
}

// A favorite station another app of the device added shows in this one's status at once: the
// engine keeps no copy of its own.
func TestStationFavoriteFromAnotherApp(t *testing.T) {
	stationEngine(t)
	rememberStations(stations("s7"))
	if PlayStation("s7", nil) != PlayStarted {
		t.Fatal("play")
	}
	if st := engineState(); st.Liked == nil || *st.Liked {
		t.Fatalf("liked %v before anyone added it", st.Liked)
	}
	if err := accountdata.SetStation("1001", deezer.Station{ID: "s7"}, true); err != nil {
		t.Fatal(err)
	}
	if st := engineState(); st.Liked == nil || !*st.Liked {
		t.Fatalf("liked %v after another app added it", st.Liked)
	}
}

// A station's listen is one history entry under its name, replayed as a station.
func TestStationHistoryEntry(t *testing.T) {
	e, ok := listenEntry(deezer.Track{ID: "s1", Name: "Station s1", ArtworkURL: "logo", Live: true}, history.KindLive, 90000)
	if !ok || e.Kind != history.KindLive || e.Title != "Station s1" || e.DurationPlayedSec != 90 {
		t.Fatalf("entry %+v", e)
	}
}

// A station seen again keeps its picture, and its streams are not kept.
func TestStationsSeenKeepPicture(t *testing.T) {
	rememberStations([]deezer.Station{{ID: "b60", Picture: "p", Streams: []deezer.StationStream{{URL: "u"}}}})
	if st, _ := seenStation("b60"); len(st.Streams) != 0 {
		t.Fatal("a station's streams are kept")
	}
	rememberStations([]deezer.Station{{ID: "b60"}})
	if st, _ := seenStation("b60"); st.Picture != "p" {
		t.Fatal("a station seen again lost its picture")
	}
}

// A station refuses what it cannot take, in every engine call and with one reason, and its
// queue row is played, shared and hearted as a station.
func TestStationRefusalsAndRowCalls(t *testing.T) {
	stationEngine(t)
	if r := PlayStation("s1", stations("s1", "s2")); r != PlayStarted {
		t.Fatalf("PlayStation = %v", r)
	}
	if got := Capabilities("live"); len(got) != 0 {
		t.Fatalf("a station can %v", got)
	}
	if got := Capabilities("track"); len(got) != 10 {
		t.Fatalf("a track can %v", got)
	}
	for _, a := range []string{ActLyrics, ActDownload, ActOffline, ActPlaylist, ActLike, ActShuffle, ActRepeat, ActSeek, ActRadio, ActQueue} {
		if Refusal("live", a) != ReasonLive || Refusal("track", a) != "" {
			t.Fatalf("%s: %q for a station, %q for a track", a, Refusal("live", a), Refusal("track", a))
		}
	}
	SetRepeat(1)
	SetShuffle(true)
	if Repeat() != "off" || Shuffle() {
		t.Fatalf("a station took repeat %s, shuffle %v", Repeat(), Shuffle())
	}
	if err := SetTrackLiked("s1", true); !errors.Is(err, errLive) {
		t.Fatalf("liked the station as a track: %v", err)
	}
	if _, err := StartDownload("track", "s1", "Station s1"); !errors.Is(err, errLive) {
		t.Fatalf("downloaded the station: %v", err)
	}
	for name, err := range map[string]error{"lyrics": second(Lyrics("s1")), "mix": second(TrackMix("s1")),
		"playlist": AddToPlaylist("p", "s1"), "offline": PinOffline("track", "s1")} {
		if !errors.Is(err, errLive) {
			t.Fatalf("%s of the station: %v", name, err)
		}
	}
	if got := RowShareURL(ListQueue, 1, "s2"); !strings.Contains(got, "/livestream/s2") {
		t.Fatalf("share of the station row %q", got)
	}
	if got := RowCapabilities(ListQueue, 1, "s2"); got == nil || len(got) != 0 {
		t.Fatalf("the station row can %v", got)
	}
	if err := RowSetFavorite(ListQueue, 1, "s2", true); err != nil || RowFavorite(ListQueue, 1, "s2") != 1 {
		t.Fatalf("the station row's heart: %v, %d", err, RowFavorite(ListQueue, 1, "s2"))
	}
	// A row the host shows that is another by now is no row.
	if RowCapabilities(ListQueue, 1, "s1") != nil || RowPlay(ListQueue, 1, "s1") != PlayFailed {
		t.Fatal("a stale row was taken")
	}
	if got := NowCapabilities(); len(got) != 0 || NowRefusal(ActLyrics) != ReasonLive {
		t.Fatalf("the playing station can %v", got)
	}
	if RefusalText(ReasonLive, "fr") == RefusalText(ReasonLive, "en") || RefusalText(ReasonLive, "en") != "Not for a radio station" {
		t.Fatalf("the reason in French %q, in English %q", RefusalText(ReasonLive, "fr"), RefusalText(ReasonLive, "en"))
	}
}

// A station in the listening history is a station: its row says so, plays it from the live
// edge, hearts it as a favorite station and shares its link.
func TestStationHistoryRow(t *testing.T) {
	stationEngine(t)
	rememberStations(stations("s3"))
	st := history.New(filepath.Join(t.TempDir(), "history.jsonl"))
	setHistoryStore(st)
	t.Cleanup(func() { setHistoryStore(nil) })
	e, _ := listenEntry(deezer.Track{ID: "s3", Name: "Station s3", Live: true}, history.KindLive, 90000)
	if err := st.Record(e); err != nil {
		t.Fatal(err)
	}
	es, err := HistoryRecent(1)
	if err != nil || len(es) != 1 || es[0].Kind != "live" {
		t.Fatalf("history %+v, %v", es, err)
	}
	if got := RowCapabilities(ListHistory, 0, "s3"); got == nil || len(got) != 0 {
		t.Fatalf("the history station can %v", got)
	}
	if !strings.Contains(RowShareURL(ListHistory, 0, "s3"), "/livestream/s3") {
		t.Fatalf("share %q", RowShareURL(ListHistory, 0, "s3"))
	}
	if err := RowSetFavorite(ListHistory, 0, "s3", true); err != nil || !stationFavorite("s3") {
		t.Fatalf("heart: %v", err)
	}
	if RowPlay(ListHistory, 0, "s3") != PlayStarted || playingKind() != "live" {
		t.Fatalf("the history row played as %q", playingKind())
	}
}

// A track whose id is also a station's stays a track for the track calls; a station id
// nothing holds as a track is refused, the preload included.
func TestStationIDsRefused(t *testing.T) {
	stationEngine(t)
	rememberStations(stations("77", "78"))
	if err := QueueSet(`[{"id":"77","name":"A song"}]`); err != nil {
		t.Fatal(err)
	}
	if refusedStation("77") {
		t.Fatal("a queued track sharing a station's id was refused")
	}
	if !refusedStation("78") {
		t.Fatal("a station id no track has was taken")
	}
	prev := preloads
	p := &audio.Player{}
	p.SetGapless(true)
	var asked []string
	preloads = preload.New(func() *audio.Player { return p }, func(req deezer.Track) (*deezer.StreamPlan, deezer.Track, error) {
		asked = append(asked, req.ID)
		return &deezer.StreamPlan{TrackID: req.ID}, req, nil
	})
	t.Cleanup(func() { preloads = prev })
	Preload("78", 0)
	preloads.Resolve()
	if len(asked) != 0 {
		t.Fatalf("a station was preloaded: %v", asked)
	}
}

func second(_ any, err error) error { return err }
