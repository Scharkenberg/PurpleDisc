package engine

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/Scharkenberg/PurpleDisc/v4/internal/accountdata"
	"github.com/Scharkenberg/PurpleDisc/v4/internal/audio"
	"github.com/Scharkenberg/PurpleDisc/v4/internal/bridge"
	"github.com/Scharkenberg/PurpleDisc/v4/internal/deezer"
	"github.com/Scharkenberg/PurpleDisc/v4/internal/history"
	"github.com/Scharkenberg/PurpleDisc/v4/internal/scrobble"
)

// scrobbleFakes is ListenBrainz on loopback: it records the listen types it took with their
// count; lbStatus makes it answer that status.
type scrobbleFakes struct {
	mu       sync.Mutex
	lb       []string
	lbStatus int
}

func (f *scrobbleFakes) set(lbStatus int) {
	f.mu.Lock()
	f.lbStatus = lbStatus
	f.mu.Unlock()
}

// background swaps spawn for one the test waits on: background runs (the scrobble sends, a smart
// pin) are done once runs.Wait returns.
var runs sync.WaitGroup

func background(t *testing.T) {
	prev := spawn
	spawn = func(f func()) { runs.Go(f) }
	t.Cleanup(func() { runs.Wait(); spawn = prev })
}

// waitScrobbles waits until every queued send went out.
func waitScrobbles(t *testing.T) { runs.Wait() }

func newScrobbleFakes(t *testing.T) *scrobbleFakes {
	t.Helper()
	background(t)
	f := &scrobbleFakes{}
	lb := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Type    string            `json:"listen_type"`
			Payload []json.RawMessage `json:"payload"`
		}
		b, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(b, &body)
		f.mu.Lock()
		defer f.mu.Unlock()
		if f.lbStatus != 0 {
			w.WriteHeader(f.lbStatus)
			_, _ = w.Write([]byte(`{"code":` + strconv.Itoa(f.lbStatus) + `,"error":"refused ` + strconv.Itoa(f.lbStatus) + `"}`))
			return
		}
		f.lb = append(f.lb, body.Type+" "+string(rune('0'+len(body.Payload))))
		_, _ = w.Write([]byte(`{"status":"ok"}`))
	}))
	t.Cleanup(lb.Close)
	prev := scrobble.ListenBrainzAPI
	scrobble.ListenBrainzAPI = lb.URL
	t.Cleanup(func() { scrobble.ListenBrainzAPI = prev })
	SetScrobbleSession(`{"name":"b","key":"tok"}`)
	t.Cleanup(func() {
		waitScrobbles(t) // the last send ended
		scrob.mu.Lock()
		scrob.loaded, scrob.hostKeeps, scrob.session, scrob.playing, scrob.err = false, false, scrobble.Session{}, nil, ""
		scrob.mu.Unlock()
	})
	return f
}

func (f *scrobbleFakes) seen() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.lb)
}

// A: with the private session on, a played track leaves the listen log, the history, the
// query store and the scrobbles unchanged.
func TestPrivateSessionRecordsNothing(t *testing.T) {
	fd := offlineEngine(t, "1001")
	fakes := newScrobbleFakes(t)
	fakes.set(http.StatusServiceUnavailable) // a scrobble would wait in the account file
	useHistoryStore(t, history.New(filepath.Join(t.TempDir(), "history.jsonl")))
	SetPrivate(true)
	t.Cleanup(func() { SetPrivate(false) })
	tr := deezer.Track{ID: "101", Name: "Song", Artists: []deezer.Artist{{Name: "A"}}, DurationMS: 200000}
	setCurrentTrack(tr)
	listenStarted()
	listenEnded(audio.Listen{TrackID: "101", HeardMS: 200000})
	recordListen(tr, "", 200000)
	_ = AddSearchQuery("private query")
	waitScrobbles(t)
	recent, _ := HistoryRecent(10)
	lb := fakes.seen()
	if fd.logs != nil || len(recent) != 0 || len(SearchQueries(10)) != 0 || len(lb) != 0 ||
		len(accountdata.Scrobbles("1001")) != 0 {
		t.Fatalf("recorded: listens %v, history %v, queries %v, scrobbles %v", fd.logs, recent, SearchQueries(10), lb)
	}
	if !engineState().Private {
		t.Fatal("/status does not say private")
	}
}

// C: filter folds case and accents over title, artist and album; sorts are stable; the rows
// played from the result queue in the order shown.
// filterWire is FilterRows with a track list as the wire rows a host gets.
func filterWire(list, text, sort string) any {
	if ts, ok := FilterRows(list, text, sort).([]deezer.Track); ok {
		return bridge.FromTracks(ts)
	}
	return FilterRows(list, text, sort)
}

func TestFilterList(t *testing.T) {
	rows := []bridge.Track{
		{ID: "1", Name: "Halo", ArtistLine: "Beyoncé", AlbumName: "I Am", DurationMS: 260000, AddedAt: 30},
		{ID: "2", Name: "Crazy", ArtistLine: "Gnarls", AlbumName: "St. Elsewhere", DurationMS: 180000, AddedAt: 10},
		{ID: "3", Name: "Déjà vu", ArtistLine: "Beyonce", AlbumName: "B'Day", DurationMS: 240000, AddedAt: 20},
	}
	rememberList(ListLiked, rows)
	ids := func(v any) string {
		var s []string
		for _, t := range v.([]bridge.Track) {
			s = append(s, t.ID)
		}
		return strings.Join(s, ",")
	}
	for _, c := range []struct{ text, sort, want string }{
		{"BEYONCE", "", "1,3"},
		{"deja", "", "3"},
		{"elsewhere", "", "2"},
		{"", "title", "2,3,1"},
		{"", "added", "1,3,2"},
		{"", "length", "2,3,1"},
		{"beyonce", "length", "3,1"},
	} {
		if got := ids(filterWire(ListLiked, c.text, c.sort)); got != c.want {
			t.Errorf("filter %q sort %q: %s, want %s", c.text, c.sort, got, c.want)
		}
	}
	if filterWire("playlist:never", "", "") != nil {
		t.Error("a list never fetched has rows")
	}
	shown := filterWire(ListLiked, "beyonce", "length").([]bridge.Track)
	js, _ := json.Marshal(shown)
	if err := QueueSet(string(js)); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = QueueSet("[]") })
	q, _, _ := QueueSnapshot()
	if len(q) != 2 || q[0].ID != "3" || q[1].ID != "1" {
		t.Fatalf("queue %v, want 3,1 as shown", q)
	}
}

// A fetch's own rows are kept and converted only as a filter returns them; sign-out
// forgets every list.
func TestFilterListKeptRowsAndLogout(t *testing.T) {
	rememberList("playlist:9", []deezer.Track{{ID: "1", Name: "Halo"}, {ID: "2", Name: "Crazy"}})
	got, ok := filterWire("playlist:9", "hal", "").([]bridge.Track)
	if !ok || len(got) != 1 || got[0].ID != "1" {
		t.Fatalf("filter of a fetched playlist: %v", got)
	}
	Logout()
	for _, key := range []string{"playlist:9", ListLiked, ListHistory} {
		if v := filterWire(key, "", ""); v != nil {
			t.Fatalf("after sign-out %s answers %v", key, v)
		}
	}
}

// C: 3,000 tracks, 300 of them Hebrew, filtered and sorted by title with a Latin query, as a host
// asks on each keystroke.
func BenchmarkFilterList3000(b *testing.B) {
	rows := make([]bridge.Track, 3000)
	for i := range rows {
		rows[i] = bridge.Track{ID: strconv.Itoa(i), Name: "Título " + strconv.Itoa(i*7919%3000), ArtistLine: "Artiste " + strconv.Itoa(i%97), AlbumName: "Album " + strconv.Itoa(i%301), DurationMS: int64(i), AddedAt: int64(i)}
		if i%10 == 0 {
			rows[i].Name, rows[i].ArtistLine = "שיר "+strconv.Itoa(i), "עידו מלכה"
		}
	}
	rememberList("bench", rows)
	b.ReportAllocs()
	for b.Loop() {
		filterWire("bench", "ti", "title")
	}
}

// D: the smart pin follows the newest liked tracks through a like, an unlike and a count
// change; nothing is fetched while the network is metered under Only on Wi-Fi.
func TestSmartDownloads(t *testing.T) {
	fd := offlineEngine(t, "1001")
	fd.mu.Lock()
	fd.liked = []string{"101", "102", "103"}
	fd.mu.Unlock()
	background(t)
	smart := func() string {
		ts, _ := OfflineTracks(smartKind, smartID)
		var s []string
		for _, t := range ts {
			s = append(s, t.ID)
		}
		return strings.Join(s, ",")
	}
	expect := func(want string) {
		t.Helper()
		runs.Wait()
		waitJobsDone(t)
		if got := smart(); got != want {
			t.Fatalf("smart pin %s, want %s", got, want)
		}
	}
	SetSmartDownloads(2, false)
	t.Cleanup(func() { SetSmartDownloads(0, true); metered.Store(false) })
	expect("101,102")
	fd.mu.Lock()
	fd.liked = append([]string{"104"}, fd.liked...)
	fd.mu.Unlock()
	keep("track:104", true)
	expect("104,101")
	fd.mu.Lock()
	fd.liked = slices.DeleteFunc(fd.liked, func(id string) bool { return id == "101" })
	fd.mu.Unlock()
	keep("track:101", false)
	expect("104,102")
	SetSmartDownloads(3, false)
	expect("104,102,103")

	SetSmartDownloads(3, true)
	expect("104,102,103")
	SetNetworkMetered(true)
	streams := fd.streams.Load()
	fd.mu.Lock()
	fd.liked = append([]string{"105"}, fd.liked...)
	fd.mu.Unlock()
	keep("track:105", true)
	SetSmartDownloads(4, true)
	runs.Wait()
	waitJobsDone(t)
	if smart() != "104,102,103" || fd.streams.Load() != streams {
		t.Fatalf("metered: pin %s, %d streams fetched", smart(), fd.streams.Load()-streams)
	}
	SetNetworkMetered(false)
	expect("105,104,102,103")

	// An unmetered report while unmetered fetches nothing; Only on Wi-Fi switched
	// on while metered stops the pin's fetch.
	calls := fd.calls.Load()
	SetNetworkMetered(false)
	runs.Wait()
	if n := fd.calls.Load() - calls; n != 0 {
		t.Fatalf("unmetered again: %d requests", n)
	}
	smartFetching := func() bool {
		jobMu.Lock()
		defer jobMu.Unlock()
		return slices.ContainsFunc(jobs, func(j *offlineJob) bool { return j.Kind == smartKind && !j.dropped })
	}
	release := make(chan struct{})
	fd.mu.Lock()
	fd.onTrack = func() { <-release }
	fd.mu.Unlock()
	metered.Store(true)
	fd.mu.Lock()
	fd.liked = append([]string{"106"}, fd.liked...)
	fd.mu.Unlock()
	SetSmartDownloads(5, false) // any network: it fetches while metered
	waitFor(t, "a smart fetch", smartFetching)
	SetSmartDownloads(5, true)
	stillFetching := smartFetching()
	close(release)
	waitJobsDone(t)
	fd.mu.Lock()
	fd.onTrack = nil
	fd.mu.Unlock()
	metered.Store(false)
	if stillFetching {
		t.Fatal("Only on Wi-Fi while metered left the smart fetch running")
	}
	SetSmartDownloads(0, true)
	waitFor(t, "the pin removed", func() bool { _, ok := collection(smartKind, smartID); return !ok })
}

// F: on the fakes, now-playing at a start, a scrobble once half the track was heard, a send
// that failed delivered with the next, nothing for a station.
func TestScrobbling(t *testing.T) {
	offlineEngine(t, "1001")
	fakes := newScrobbleFakes(t)
	tr := deezer.Track{ID: "101", Name: "Song", Artists: []deezer.Artist{{Name: "A"}}, AlbumName: "Al", DurationMS: 200000}
	play := func(heardMS int64) {
		scrobbleStarted(tr, "")
		scrobbleEnded(audio.Listen{TrackID: tr.ID, HeardMS: heardMS})
		waitScrobbles(t)
	}
	waitSeen := func(n int) []string {
		t.Helper()
		var lb []string
		waitFor(t, "scrobble requests", func() bool { lb = fakes.seen(); return len(lb) >= n })
		return lb
	}
	play(99000) // under half: now-playing only
	lb := waitSeen(1)
	if len(lb) != 1 || lb[0] != "playing_now 1" {
		t.Fatalf("now playing: %v", lb)
	}
	play(100000)
	lb = waitSeen(3)
	if lb[2] != "single 1" {
		t.Fatalf("scrobble at half: %v", lb)
	}
	fakes.set(http.StatusServiceUnavailable)
	play(200000)
	if q := accountdata.Scrobbles("1001"); len(q) != 1 {
		t.Fatalf("failed send waits: %v", q)
	}
	fakes.set(0)
	play(200000)
	lb = waitSeen(5)
	if lb[len(lb)-1] != "import 2" || len(accountdata.Scrobbles("1001")) != 0 {
		t.Fatalf("waiting send delivered with the next: %v", lb)
	}
	scrobbleStarted(deezer.Track{ID: "s1", Name: "Station", Live: true}, "live")
	scrobbleEnded(audio.Listen{TrackID: "s1", HeardMS: 600000})
	waitScrobbles(t)
	if b2 := fakes.seen(); len(b2) != len(lb) {
		t.Fatalf("a station was sent: %v", b2)
	}
}

// A refused batch is dropped and the play after it arrives; a 503 keeps it; the refusal is the
// row's error until a send goes through; a 401 forgets the session, so the row offers Connect.
func TestScrobbleRefusals(t *testing.T) {
	offlineEngine(t, "1001")
	fakes := newScrobbleFakes(t)
	tr := deezer.Track{ID: "101", Name: "Song", Artists: []deezer.Artist{{Name: "A"}}, DurationMS: 200000}
	play := func() {
		scrobbleStarted(tr, "")
		scrobbleEnded(audio.Listen{TrackID: tr.ID, HeardMS: 200000})
		waitScrobbles(t)
	}
	waiting := func() int { return len(accountdata.Scrobbles("1001")) }
	fakes.set(http.StatusBadRequest)
	play()
	if waiting() != 0 || ScrobbleState().Error != "refused 400" {
		t.Fatalf("refused: %d waiting, row %+v", waiting(), ScrobbleState())
	}
	fakes.set(http.StatusServiceUnavailable)
	play()
	if waiting() != 1 {
		t.Fatalf("503: %d waiting, want 1", waiting())
	}
	fakes.set(0)
	play()
	lb := fakes.seen()
	if waiting() != 0 || lb[len(lb)-1] != "import 2" || ScrobbleState().Error != "" {
		t.Fatalf("after: %d waiting, sent %v, row %+v", waiting(), lb, ScrobbleState())
	}
	fakes.set(http.StatusUnauthorized)
	play()
	if r := ScrobbleState(); r.Name != "" || r.Error != "refused 401" {
		t.Fatalf("401: row %+v", r)
	}
}

// A send queued before Disconnect neither goes out with the old token nor leaves plays
// waiting for the next account.
func TestScrobbleAfterDisconnect(t *testing.T) {
	offlineEngine(t, "1001")
	fakes := newScrobbleFakes(t)
	old, ok := connectedScrobble()
	if !ok {
		t.Fatal("no session to start with")
	}
	before := len(fakes.seen())
	fakes.set(http.StatusServiceUnavailable)
	if err := ScrobbleDisconnect(); err != nil {
		t.Fatal(err)
	}
	sendScrobbles("1001", old, scrobble.Track{Artist: "A", Title: "Song", Duration: 200, Played: 1})
	if n := len(fakes.seen()); n != before {
		t.Fatalf("%d sends after Disconnect", n-before)
	}
	if q := accountdata.Scrobbles("1001"); len(q) != 0 {
		t.Fatalf("plays written back after Disconnect: %v", q)
	}
}

// G1: Clear queue keeps the playing track and those before it.
func TestClearQueueKeepsPlaying(t *testing.T) {
	ts := []deezer.Track{{ID: "1"}, {ID: "2"}, {ID: "3"}, {ID: "4"}, {ID: "5"}}
	queueMu.Lock()
	engineQ.Set(ts, 2)
	queueMu.Unlock()
	t.Cleanup(func() { queueMu.Lock(); engineQ.Set(nil, -1); queueMu.Unlock() })
	ClearQueue()
	q, i, _ := QueueSnapshot()
	if len(q) != 3 || i != 2 || q[2].ID != "3" {
		t.Fatalf("queue %v at %d, want 1,2,3 at 2", q, i)
	}
}

// 500 texts, 100 of them Hebrew, against a Latin query that meets the Hebrew ones by sound.
func BenchmarkFilterTexts500(b *testing.B) {
	texts := make([]string, 500)
	for i := range texts {
		texts[i] = "Playlist " + strconv.Itoa(i) + " Somebody"
		if i%5 == 0 {
			texts[i] = "עידו מלכה " + strconv.Itoa(i)
		}
	}
	b.ReportAllocs()
	for b.Loop() {
		FilterTexts("ido malka", texts)
	}
}

// What a host gets for one filter of a 3 000-row list sorted by title.
func BenchmarkFilterListReply3000(b *testing.B) {
	rows := make([]bridge.Track, 3000)
	for i := range rows {
		rows[i] = bridge.Track{ID: strconv.Itoa(i), Name: "Título " + strconv.Itoa(i*7919%3000), ArtistLine: "Artiste " + strconv.Itoa(i%97), AlbumName: "Album " + strconv.Itoa(i%301), DurationMS: int64(i), AddedAt: int64(i)}
	}
	rememberList("bench-reply", rows)
	b.ReportAllocs()
	var n int
	for b.Loop() {
		n = len(FilterIDsJSON("bench-reply", "", "title"))
	}
	b.ReportMetric(float64(n), "reply-bytes")
}
