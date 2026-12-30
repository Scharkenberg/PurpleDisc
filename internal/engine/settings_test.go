package engine

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Scharkenberg/PurpleDisc/v4/internal/audio"
	"github.com/Scharkenberg/PurpleDisc/v4/internal/config"
	"github.com/Scharkenberg/PurpleDisc/v4/internal/deezer"
)

// usePlayer makes p the engine's player for the test.
func usePlayer(t *testing.T, p *audio.Player) {
	t.Helper()
	mu.Lock()
	prev := player
	player = p
	mu.Unlock()
	t.Cleanup(func() {
		mu.Lock()
		player = prev
		mu.Unlock()
	})
}

// The player's own volume is written a second after the last change and set again on the
// next start, the same in every app.
func TestVolumeKeptAcrossStarts(t *testing.T) {
	cacheProfile(t)
	usePlayer(t, &audio.Player{})
	SetVolume(0.3)
	SetVolume(0.6) // a drag: one write, of the last value
	deadline := time.Now().Add(5 * time.Second)
	for {
		if pb, _ := config.LoadPlayback(); pb.Volume != nil && *pb.Volume == 0.6 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("volume not saved")
		}
		time.Sleep(50 * time.Millisecond)
	}
	next := &audio.Player{}
	applyPlayback(next, nil)
	if v := next.Volume(); v != 0.6 {
		t.Fatalf("volume after a restart %v, want 0.6", v)
	}
}

// The control API (the web remote's Settings card) reads and sets Autoplay like the other apps.
func TestAutoplayOverControl(t *testing.T) {
	cacheProfile(t)
	t.Cleanup(func() { SetAutoplay(true) })
	if err := engineSetSetting("autoplay", []byte(`false`)); err != nil || Autoplay() {
		t.Fatalf("set off: %v, autoplay %v", err, Autoplay())
	}
	if s := engineSettings(); s["autoplay"] != false || s["autoplayLabel"] != "Autoplay" || s["autoplayLine"] == "" {
		t.Fatalf("settings %v", s)
	}
	if err := engineCheckSetting("autoplay", []byte(`"yes"`)); err == nil {
		t.Fatal("a string taken for a switch")
	}
}

// The playback setters apply and save quality, gapless, crossfade and
// normalization in playback.json; the getters read them back.
func TestPlaybackSettingsSaved(t *testing.T) {
	cacheProfile(t)
	usePlayer(t, &audio.Player{})
	SetQuality(2)
	SetGapless(false)
	SetCrossfadeMS(4000)
	SetReplayGain(true)
	t.Cleanup(func() { playAlongside.Store(false) })
	SetSingleDevice(false)
	want := config.Playback{Quality: 2, Gapless: false, CrossfadeMS: 4000, ReplayGain: true, PlayAlongside: true}
	if pb, ok := config.LoadPlayback(); !ok || pb != want {
		t.Fatalf("playback.json %+v %v, want %+v", pb, ok, want)
	}
	if Quality() != 2 || Gapless() || CrossfadeMS() != 4000 || !ReplayGain() || SingleDevice() {
		t.Fatalf("getters %d %v %d %v %v", Quality(), Gapless(), CrossfadeMS(), ReplayGain(), SingleDevice())
	}
}

// What follows a search result: saved by name (the default left out), an unknown name
// taken as the default, and applied from the file to a new start.
func TestAfterSearchSaved(t *testing.T) {
	cacheProfile(t)
	t.Cleanup(func() { afterSearch.Store(AfterSearchResults) })
	if AfterSearch() != AfterSearchResults {
		t.Fatalf("default %q, want results", AfterSearch())
	}
	SetAfterSearch(AfterSearchRadio)
	if pb, _ := config.LoadPlayback(); pb.AfterSearch != AfterSearchRadio || AfterSearch() != AfterSearchRadio {
		t.Fatalf("radio: file %q, engine %q", pb.AfterSearch, AfterSearch())
	}
	afterSearch.Store(AfterSearchResults)
	applyPlayback(nil, nil)
	if AfterSearch() != AfterSearchRadio {
		t.Fatalf("applied %q, want radio from playback.json", AfterSearch())
	}
	SetAfterSearch(AfterSearchNone)
	if AfterSearch() != AfterSearchNone {
		t.Fatalf("none: %q", AfterSearch())
	}
	SetAfterSearch("later")
	if pb, _ := config.LoadPlayback(); pb.AfterSearch != "" || AfterSearch() != AfterSearchResults {
		t.Fatalf("unknown: file %q, engine %q, want the default", pb.AfterSearch, AfterSearch())
	}
}

// A pick from five results: every row, starting at the pick (results), the pick alone
// (none), or the pick alone under its mix's context (radio).
func TestSearchPick(t *testing.T) {
	cacheProfile(t)
	t.Cleanup(func() { afterSearch.Store(AfterSearchResults) })
	for _, tc := range []struct {
		mode     string
		from, to int
		radio    bool
	}{
		{AfterSearchResults, 0, 5, false},
		{AfterSearchNone, 2, 3, false},
		{AfterSearchRadio, 2, 3, true},
	} {
		SetAfterSearch(tc.mode)
		if from, to, radio := SearchPick(2, 5); from != tc.from || to != tc.to || radio != tc.radio {
			t.Fatalf("%s: %d..%d %v, want %d..%d %v", tc.mode, from, to, radio, tc.from, tc.to, tc.radio)
		}
	}
}

// Until playback.json exists the values in force stand (a host applied its
// own); the first setter writes them with its change.
func TestFirstPlaybackSetterMigrates(t *testing.T) {
	cacheProfile(t)
	p := &audio.Player{}
	p.SetGapless(true)
	p.SetReplayGain(true)
	usePlayer(t, p)
	if _, ok := config.LoadPlayback(); ok {
		t.Fatal("playback.json exists before any setter")
	}
	SetCrossfadeMS(3000)
	want := config.Playback{Quality: Quality(), Gapless: true, CrossfadeMS: 3000, ReplayGain: true}
	if pb, _ := config.LoadPlayback(); pb != want {
		t.Fatalf("playback.json %+v, want %+v", pb, want)
	}
}

// With no playback.json, the terminal UI's older files (quality.txt,
// gapless.txt, crossfade.txt, replaygain.txt) are moved into it when the
// engine loads its settings, whichever client starts first.
func TestPlaybackLoadMigratesTUIFiles(t *testing.T) {
	cacheProfile(t)
	dir, _ := config.Dir()
	for name, v := range map[string]string{"quality.txt": "hifi\n", "gapless.txt": "0\n", "crossfade.txt": "6000\n", "replaygain.txt": "1\n"} {
		if err := config.WriteFile(name, v); err != nil {
			t.Fatal(err)
		}
	}
	p := &audio.Player{}
	p.SetGapless(true)
	applyPlayback(p, nil)
	want := config.Playback{Quality: 2, Gapless: false, CrossfadeMS: 6000, ReplayGain: true}
	if pb, ok := config.LoadPlayback(); !ok || pb != want {
		t.Fatalf("playback.json %+v %v in %s, want the migrated %+v", pb, ok, dir, want)
	}
	if Quality() != 2 || p.Gapless() || p.CrossfadeMS() != 6000 || !p.ReplayGain() {
		t.Fatalf("applied %d %v %d %v", Quality(), p.Gapless(), p.CrossfadeMS(), p.ReplayGain())
	}
}

// The engine applies playback.json to a new player and to the client of each
// login.
func TestPlaybackFileApplied(t *testing.T) {
	fd := offlineEngine(t, "1004")
	_ = fd
	if err := config.SavePlayback(config.Playback{Quality: 2, Gapless: false, CrossfadeMS: 5000, ReplayGain: true, PlayAlongside: true}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { playAlongside.Store(false) })
	p := &audio.Player{}
	p.SetGapless(true)
	applyPlayback(p, nil)
	if p.Gapless() || p.CrossfadeMS() != 5000 || !p.ReplayGain() || SingleDevice() {
		t.Fatalf("player %v %d %v, single device %v", p.Gapless(), p.CrossfadeMS(), p.ReplayGain(), SingleDevice())
	}
	t.Cleanup(Logout)
	if !Init("1004") || Client().Quality() != 2 || Quality() != 2 {
		t.Fatalf("client quality %d, engine %d after a login", Client().Quality(), Quality())
	}
}

// A login caps the quality at the account's plan and saves it; a later ask above the
// plan is capped too.
func TestLoginCapsQualityToPlan(t *testing.T) {
	offlineEngine(t, "1001")
	if err := config.SavePlayback(config.Playback{Quality: 1, Gapless: true}); err != nil {
		t.Fatal(err)
	}
	applyPlayback(nil, nil)
	t.Cleanup(Logout)
	if !Init("1001") || Quality() != 0 || Client().Quality() != 0 {
		t.Fatalf("free account after login: engine %d, client %d, want 0", Quality(), Client().Quality())
	}
	if pb, _ := config.LoadPlayback(); pb.Quality != 0 {
		t.Fatalf("playback.json quality %d, want 0", pb.Quality)
	}
	if SetQuality(2); Quality() != 0 {
		t.Fatalf("free account asked for FLAC: %d, want 0", Quality())
	}
}

// A login hands the account's target loudness (GAIN.TARGET) to the player and,
// once playback.json exists, keeps it there, so a start without a login
// (offline) applies it.
func TestLoginAppliesGainTarget(t *testing.T) {
	offlineEngine(t, "1001")
	p := &audio.Player{}
	usePlayer(t, p)
	t.Cleanup(Logout)
	SetCrossfadeMS(0)
	if !Init("1001") {
		t.Fatal("login failed")
	}
	if got := p.ReplayGainTarget(); got != -15 {
		t.Fatalf("player target %v after a login, want -15", got)
	}
	if pb, ok := config.LoadPlayback(); !ok || pb.GainTarget != -15 {
		t.Fatalf("playback.json %+v %v, want gainTarget -15", pb, ok)
	}
	q := &audio.Player{}
	applyPlayback(q, nil)
	if got := q.ReplayGainTarget(); got != -15 {
		t.Fatalf("a new player's target %v, want the saved -15", got)
	}
}

// A login applies the account's target loudness without creating playback.json
// (a host sends its defaults while the file is missing), and an unchanged
// target writes nothing.
func TestLoginKeepsPlaybackFileAsIs(t *testing.T) {
	cacheProfile(t)
	usePlayer(t, &audio.Player{})
	applyPlayback(nil, deezer.New("arl"))
	if _, ok := config.LoadPlayback(); ok {
		t.Fatal("a login created playback.json")
	}
	SetCrossfadeMS(3000)
	dir, _ := config.Dir()
	path := filepath.Join(dir, "playback.json")
	old := time.Now().Add(-time.Hour)
	if err := os.Chtimes(path, old, old); err != nil {
		t.Fatal(err)
	}
	applyPlayback(nil, deezer.New("arl"))
	if fi, err := os.Stat(path); err != nil || !fi.ModTime().Equal(old) {
		t.Fatalf("a login with the same target rewrote playback.json (%v)", err)
	}
}

// A list's sort is kept across runs: read again from playback.json it is the one set; an
// unknown sort or the list's own order is not kept.
func TestListSortKept(t *testing.T) {
	cacheProfile(t)
	SetListSort("playlist:7", "added")
	SetListSort(ListLiked, "artist")
	SetListSort(ListLiked, "")
	SetListSort("album:1", "nonsense")
	sortsMu.Lock()
	sortsRead, sorts = false, nil // as at the next run
	sortsMu.Unlock()
	if got := ListSort("playlist:7"); got != "added" {
		t.Fatalf("playlist sort = %q, want added", got)
	}
	if got := ListSort(ListLiked) + ListSort("album:1"); got != "" {
		t.Fatalf("liked and album sorts = %q, want none", got)
	}
	if pb, _ := config.LoadPlayback(); pb.ListSorts != "playlist:7=added" {
		t.Fatalf("saved = %q", pb.ListSorts)
	}
}
