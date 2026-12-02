package ui

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/Scharkenberg/PurpleDisc/v4/internal/audio"
	"github.com/Scharkenberg/PurpleDisc/v4/internal/bridge"
	"github.com/Scharkenberg/PurpleDisc/v4/internal/config"
	"github.com/Scharkenberg/PurpleDisc/v4/internal/deezer"
	"github.com/Scharkenberg/PurpleDisc/v4/internal/engine"
	"github.com/Scharkenberg/PurpleDisc/v4/internal/listens"
	"github.com/Scharkenberg/PurpleDisc/v4/internal/update"
	"github.com/charmbracelet/bubbles/list"
	"github.com/charmbracelet/bubbles/spinner"
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
)

// interactionModel builds a model on the engine as it is before a sign-in (no client, no
// player: a play reports PlayFailed, the queue and the settings work), with the production
// browse-list configuration, for exercising key handling. The engine's queue starts empty.
func interactionModel(s screen) *Model {
	_ = engine.QueueSet("[]")
	engine.SetRepeat(0)
	engine.SetShuffle(false)
	engine.SetListenContext("", "")
	m := &Model{screen: s, search: textinput.New(), width: 80, height: 24}
	m.list = newBrowseList(m)
	m.list.SetSize(80, 24)
	m.refresh()
	return m
}

func testTracks(n int) []deezer.Track {
	ts := make([]deezer.Track, n)
	for i := range ts {
		id := string(rune('a' + i))
		ts[i] = deezer.Track{
			ID: id, Name: "Track " + id,
			Artists:   []deezer.Artist{{ID: id, Name: "Artist " + id}},
			AlbumName: "Album " + id, AlbumID: "al" + id,
		}
	}
	return ts
}

func setTrackList(m *Model, ts []deezer.Track) {
	items := make([]list.Item, len(ts))
	for i, t := range ts {
		items[i] = trackRow(t)
	}
	m.browse = ts
	m.list.SetItems(items)
	m.list.ResetSelected()
}

// setQueue makes ts the engine queue at i, as a play from a list does.
func setQueue(m *Model, ts []deezer.Track, i int) {
	_ = engine.QueueSet(tracksJSON(ts))
	engine.QueueSetIndex(i)
	m.ev.read = false
	m.refresh()
}

// queueIDs is the engine queue's ids.
func queueIDs() string {
	ts, _, _ := engine.QueueSnapshot()
	ids := make([]string, len(ts))
	for i, t := range ts {
		ids[i] = t.ID
	}
	return strings.Join(ids, "")
}

// playingAs shows ts with row i playing, as the engine would report it.
func playingAs(m *Model, ts []deezer.Track, i int) {
	m.ev.state, m.ev.queue, m.ev.index, m.ev.read = audio.Playing, ts, i, true
	m.ev.np, m.ev.npOK = bridge.FromTrack(ts[i]), true
}

func keyRunes(m *Model, r rune) {
	_, _ = m.handleKey(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}})
}

// press is a key through Update, which reads the engine after it.
func press(m *Model, r rune) tea.Cmd {
	_, cmd := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}})
	return cmd
}

var keyEnter = tea.KeyMsg{Type: tea.KeyEnter}

func curID(m *Model) string {
	m.ev.read = false
	m.refresh()
	t, _ := m.cur()
	return t.ID
}

func useTempConfig(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("APPDATA", dir)
	t.Setenv("XDG_CONFIG_HOME", dir)
	t.Setenv("HOME", dir)
}

// ---- ctrl+f local filter ----

func TestCtrlFStartsListFilterAndSlashStaysSearch(t *testing.T) {
	m := interactionModel(screenList)
	setTrackList(m, testTracks(3))

	_, _ = m.handleKey(tea.KeyMsg{Type: tea.KeyCtrlF})
	if m.list.FilterState() != list.Filtering {
		t.Fatalf("ctrl+f should start the list filter, state=%v", m.list.FilterState())
	}
	// While filtering, plain keys type into the filter, not global bindings.
	keyRunes(m, 'q')
	if m.screen != screenList {
		t.Fatalf("typing into the filter changed screens: %v", m.screen)
	}

	// "/" (outside filtering) still opens Deezer search.
	m2 := interactionModel(screenList)
	setTrackList(m2, testTracks(3))
	keyRunes(m2, '/')
	if m2.screen != screenSearch {
		t.Fatalf("/ should open Deezer search, got screen %v", m2.screen)
	}
}

func TestCtrlFIgnoredOnOverlays(t *testing.T) {
	m := interactionModel(screenHelp)
	_, _ = m.handleKey(tea.KeyMsg{Type: tea.KeyCtrlF})
	if m.list.FilterState() == list.Filtering {
		t.Fatal("ctrl+f on an overlay must not start filtering the hidden list")
	}
}

func TestEscClearsAppliedFilterBeforeNavigating(t *testing.T) {
	m := interactionModel(screenList)
	setTrackList(m, testTracks(3))
	_, _ = m.handleKey(tea.KeyMsg{Type: tea.KeyCtrlF})
	keyRunes(m, 'a')
	_, _ = m.handleKey(tea.KeyMsg{Type: tea.KeyEnter}) // apply the filter
	if m.list.FilterState() != list.FilterApplied {
		t.Fatalf("filter not applied: %v", m.list.FilterState())
	}
	_, _ = m.handleKey(tea.KeyMsg{Type: tea.KeyEsc})
	if m.list.FilterState() != list.Unfiltered || m.screen != screenList {
		t.Fatalf("first esc should only clear the filter (state=%v screen=%v)",
			m.list.FilterState(), m.screen)
	}
	_, _ = m.handleKey(tea.KeyMsg{Type: tea.KeyEsc})
	if m.screen != screenMenu {
		t.Fatalf("second esc should navigate back, got %v", m.screen)
	}
}

func TestFilterValueIncludesArtistAndAlbum(t *testing.T) {
	r := trackRow(deezer.Track{
		Name:      "Song",
		Artists:   []deezer.Artist{{Name: "Some Artist"}},
		AlbumName: "Great Album",
	})
	fv := r.FilterValue()
	if !strings.Contains(fv, "Some Artist") || !strings.Contains(fv, "Great Album") {
		t.Fatalf("FilterValue should include artist and album: %q", fv)
	}
	if sectionRow("Top tracks").FilterValue() != "" {
		t.Fatal("section headers must not match filters")
	}
}

// ---- artist page ----

func TestArtistPageBuildsSectionedList(t *testing.T) {
	m := interactionModel(screenLoading)
	page := &deezer.ArtistPage{
		Artist:  deezer.ArtistInfo{ID: "1", Name: "Artist"},
		Top:     testTracks(2),
		Albums:  []deezer.Album{{ID: "al1", Name: "LP", Artists: []deezer.Artist{{Name: "Artist"}}}},
		Related: []deezer.ArtistInfo{{ID: "2", Name: "Friend"}},
	}
	_, _ = m.Update(artistPageMsg{page: page})

	if m.screen != screenList {
		t.Fatalf("screen = %v, want list", m.screen)
	}
	items := m.list.Items()
	// 3 headers (the later two after a blank row) + 2 tracks + 1 album + 1 related.
	if len(items) != 9 {
		t.Fatalf("items = %d, want 9", len(items))
	}
	want := []rowKind{rowSection, rowTrack, rowTrack, rowSection, rowSection, rowAlbum, rowSection, rowSection, rowArtist}
	for i := range want {
		if k := items[i].(row).kind; k != want[i] {
			t.Fatalf("item %d kind = %v, want %v", i, k, want[i])
		}
	}
	if len(m.browse) != 2 || m.browse[0].ID != "a" {
		t.Fatalf("browse should hold only the top tracks: %+v", m.browse)
	}
	if m.list.Index() != 1 {
		t.Fatalf("selection should start on the first entry, not the header: %d", m.list.Index())
	}
	m.list.Select(5)
	if _, cmd := m.activate(); cmd == nil {
		t.Fatal("activating an album row should return a command")
	}
	m.list.Select(4)
	if _, cmd := m.activate(); cmd != nil {
		t.Fatal("activating a section header should be a no-op")
	}
}

// ---- favorites, likes and b ----

// f on a track row likes or unlikes it by the engine's set; on an album, artist, playlist,
// podcast or station row it is that row's favorite.
func TestFavoriteKeyFollowsTheRow(t *testing.T) {
	m := interactionModel(screenList)
	setTrackList(m, testTracks(2))
	m.ev.favs = map[string]bool{"track:a": true}
	_, cmd := m.handleKey(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'f'}})
	if msg, ok := cmd().(favSetMsg); !ok || !msg.like || msg.on || msg.name != "Track a" {
		t.Fatalf("f on a liked track: %+v", msg)
	}
	m.list.Select(1)
	_, cmd = m.handleKey(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'f'}})
	if msg := cmd().(favSetMsg); !msg.like || !msg.on {
		t.Fatalf("f on an unliked track: %+v", msg)
	}
	m.list.SetItems([]list.Item{albumRow(deezer.Album{ID: "9", Name: "LP"})})
	m.list.ResetSelected()
	_, cmd = m.handleKey(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'f'}})
	if msg := cmd().(favSetMsg); msg.like || !msg.on || msg.name != "LP" {
		t.Fatalf("f on an album: %+v", msg)
	}
}

// b opens the album of the highlighted track, else of the playing track, and does nothing
// else: on an album row it neither opens nor toggles anything.
func TestBOpensTheAlbumOnly(t *testing.T) {
	m := interactionModel(screenList)
	setTrackList(m, testTracks(2))
	m.list.Select(1)
	if _, cmd := m.handleKey(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'b'}}); cmd == nil || !m.loading {
		t.Fatal("b on a track row did not open its album")
	}
	m = interactionModel(screenList)
	m.list.SetItems([]list.Item{albumRow(deezer.Album{ID: "9", Name: "LP"})})
	if _, cmd := m.handleKey(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'b'}}); cmd != nil || m.loading {
		t.Fatal("b on an album row acted")
	}
	m = interactionModel(screenNowPlaying)
	setQueue(m, testTracks(2), 1)
	if _, cmd := m.handleKey(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'b'}}); cmd == nil {
		t.Fatal("b while a track plays did not open its album")
	}
}

// The keys a station cannot take (lyrics, download, repeat, shuffle, seek, radio) do nothing
// on it and say so in one line, the engine's reason.
func TestStationRefusesKeysInOneLine(t *testing.T) {
	m := interactionModel(screenNowPlaying)
	m.acct.Premium = true
	st := deezer.Track{ID: "s1", Name: "Station", Live: true}
	if err := engine.QueueSet(`[{"id":"s1","name":"Station","live":true}]`); err != nil {
		t.Fatal(err)
	}
	engine.QueueSetIndex(0)
	m.ev.np, m.ev.npOK, m.ev.state = bridge.FromTrack(st), true, audio.Playing
	m.ev.np.Live, m.ev.np.Station = true, "Station"
	want := engine.RefusalText(engine.ReasonLive, "en")
	for _, k := range []string{"l", "D", "r", "z", "left", "right", "m"} {
		m.status = ""
		var msg tea.KeyMsg
		switch k {
		case "left":
			msg = tea.KeyMsg{Type: tea.KeyLeft}
		case "right":
			msg = tea.KeyMsg{Type: tea.KeyRight}
		default:
			msg = tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(k)}
		}
		_, cmd := m.handleKey(msg)
		if cmd != nil || m.status != want || m.screen != screenNowPlaying {
			t.Fatalf("%s on a station: command %v, status %q, screen %v", k, cmd != nil, m.status, m.screen)
		}
	}
	if engine.Repeat() != "off" || engine.Shuffle() {
		t.Fatal("a station's keys changed the play order")
	}
}

// ---- add to playlist / playlist CRUD ----

func TestAddToPlaylistPickerFlow(t *testing.T) {
	m := interactionModel(screenList)
	setTrackList(m, testTracks(2))
	_, _ = m.Update(playlistPickMsg{playlists: []deezer.Playlist{{ID: "p1", Name: "Mix"}}, track: m.browse[0]})
	if m.screen != screenPlaylistPick {
		t.Fatalf("screen = %v, want playlist picker", m.screen)
	}
	items := m.list.Items()
	if len(items) != 2 || items[0].(row).action != actNewPlaylist || items[1].(row).kind != rowPlaylist {
		t.Fatalf("picker items wrong: %+v", items)
	}
	m.list.Select(1)
	if _, cmd := m.activate(); cmd == nil {
		t.Fatal("picking a playlist should return the add command")
	}
	if m.screen != screenList || len(m.list.Items()) != 2 || m.list.Items()[0].(row).kind != rowTrack {
		t.Fatalf("picker should restore the browse list: screen=%v items=%d", m.screen, len(m.list.Items()))
	}
}

func TestNewPlaylistEntryOpensTitlePrompt(t *testing.T) {
	m := interactionModel(screenList)
	setTrackList(m, testTracks(1))
	_, _ = m.Update(playlistPickMsg{playlists: nil, track: m.browse[0]})
	_, _ = m.activate() // index 0 = "New playlist…"
	if m.screen != screenPlaylistPrompt || m.plPrompt != plCreateWithTrack {
		t.Fatalf("new-playlist entry: screen=%v prompt=%v", m.screen, m.plPrompt)
	}
	m.search.SetValue("Road trip")
	_, cmd := m.handleKey(tea.KeyMsg{Type: tea.KeyEnter})
	if cmd == nil || m.screen == screenPlaylistPrompt {
		t.Fatalf("prompt enter should create and close (screen=%v)", m.screen)
	}
}

func TestPlaylistOpsKeysOnOwnPlaylistsScreen(t *testing.T) {
	m := interactionModel(screenMenu)
	_, _ = m.Update(playlistsMsg{title: "My playlists", playlists: []deezer.Playlist{{ID: "p1", Name: "Mix"}}})
	if !m.ownPlaylists || m.screen != screenList {
		t.Fatalf("playlists view: own=%v screen=%v", m.ownPlaylists, m.screen)
	}
	keyRunes(m, 'R')
	if m.screen != screenPlaylistPrompt || m.plPrompt != plRename || m.search.Value() != "Mix" {
		t.Fatalf("rename prompt: screen=%v prompt=%v value=%q", m.screen, m.plPrompt, m.search.Value())
	}
	_, _ = m.handleKey(tea.KeyMsg{Type: tea.KeyEsc})
	if m.screen != screenList {
		t.Fatalf("prompt esc should return to the playlists screen, got %v", m.screen)
	}
	keyRunes(m, 'X')
	if !m.plConfirm {
		t.Fatal("X should arm the delete confirmation")
	}
	keyRunes(m, 'n') // must cancel, NOT skip to the next track
	if m.plConfirm {
		t.Fatal("n should cancel the delete confirmation")
	}
	keyRunes(m, 'X')
	if _, cmd := m.handleKey(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'y'}}); m.plConfirm || cmd == nil {
		t.Fatal("y should dispatch the delete command")
	}
	m.loading = false
	keyRunes(m, 'N')
	if m.screen != screenPlaylistPrompt || m.plPrompt != plCreateEmpty {
		t.Fatalf("N should open the new-playlist prompt: screen=%v prompt=%v", m.screen, m.plPrompt)
	}
}

func TestPlaylistOpsIgnoredOffPlaylistsScreen(t *testing.T) {
	m := interactionModel(screenList)
	setTrackList(m, testTracks(1))
	keyRunes(m, 'N')
	if m.screen == screenPlaylistPrompt {
		t.Fatal("N must be inert outside the playlists screen")
	}
	keyRunes(m, 'X')
	if m.plConfirm {
		t.Fatal("X must not arm a delete outside the playlists screen")
	}
}

// An available update is the home menu's first row, added when the check answers.
func TestUpdateNoticeIsFirstMenuRow(t *testing.T) {
	useTempConfig(t)
	m := interactionModel(screenMenu)
	m.showMenu()
	_, _ = m.Update(updateCheckMsg{info: update.Info{Latest: "9.9.9", HasUpdate: true, URL: "https://example.invalid"}})
	if r := m.list.Items()[0].(row); r.action != actUpdate || !strings.Contains(r.title, "9.9.9") {
		t.Fatalf("first menu row %+v", r)
	}
}

// ---- the queue view and queue building, on the engine queue ----

func TestQueueScreenNavigationAndEditing(t *testing.T) {
	m := interactionModel(screenList)
	setQueue(m, testTracks(4), 0)

	press(m, 'u') // open the queue view with the cursor on the playing row
	if m.screen != screenQueue || m.queueSel != 0 {
		t.Fatalf("queue open: screen=%v sel=%d", m.screen, m.queueSel)
	}
	press(m, 'j')
	press(m, 'j')
	press(m, 'k')
	if m.queueSel != 1 {
		t.Fatalf("j j k -> sel %d, want 1", m.queueSel)
	}
	press(m, 'x') // removes row 1 (b)
	if queueIDs() != "acd" {
		t.Fatalf("x: queue %q, want acd", queueIDs())
	}
	m.queueSel = 0
	press(m, 'x') // the playing row is refused
	if queueIDs() != "acd" || m.status == "" {
		t.Fatalf("x on the playing row: queue %q, status %q", queueIDs(), m.status)
	}
	m.queueSel = 1 // c
	press(m, 'J')
	if queueIDs() != "adc" || m.queueSel != 2 {
		t.Fatalf("J: queue %q sel %d", queueIDs(), m.queueSel)
	}
	press(m, 'K')
	if queueIDs() != "acd" || m.queueSel != 1 {
		t.Fatalf("K: queue %q sel %d", queueIDs(), m.queueSel)
	}
	if _, cmd := m.Update(keyEnter); cmd == nil || engine.QueueIndex() != 1 {
		t.Fatalf("enter should jump to row 1 and start a play: index %d", engine.QueueIndex())
	}
	press(m, 'G')
	if m.queueSel != 2 {
		t.Fatalf("G -> sel %d", m.queueSel)
	}
	press(m, 'g')
	if m.queueSel != 0 {
		t.Fatalf("g -> sel %d", m.queueSel)
	}
}

// E puts the highlighted track after the playing one, e at the end, through the engine; n
// steps the engine queue.
func TestBrowsePlayNextAndAddToEnd(t *testing.T) {
	m := interactionModel(screenList)
	setTrackList(m, testTracks(3))
	setQueue(m, []deezer.Track{{ID: "z", Name: "Playing"}}, 0)
	m.list.Select(1) // b
	press(m, 'E')
	if queueIDs() != "zb" || engine.QueueIndex() != 0 {
		t.Fatalf("play-next: queue %q at %d", queueIDs(), engine.QueueIndex())
	}
	m.list.Select(2) // c
	press(m, 'e')
	if queueIDs() != "zbc" {
		t.Fatalf("append: queue %q", queueIDs())
	}
	if cmd := press(m, 'n'); cmd != nil {
		for _, msg := range msgs(cmd) {
			_, _ = m.Update(msg)
		}
	}
	if engine.QueueIndex() != 1 {
		t.Fatalf("n should advance the engine queue: index %d", engine.QueueIndex())
	}
}

// ---- mouse ----

func TestMouseWheelScrollsListAndClickSelectsRow(t *testing.T) {
	m := interactionModel(screenList)
	setTrackList(m, testTracks(5))
	m.list.SetSize(80, 20)
	_, _ = m.Update(tea.MouseMsg{Button: tea.MouseButtonWheelDown})
	if m.list.Index() != 1 {
		t.Fatalf("wheel down should move the cursor, index=%d", m.list.Index())
	}
	_, _ = m.Update(tea.MouseMsg{Button: tea.MouseButtonWheelUp})
	if m.list.Index() != 0 {
		t.Fatalf("wheel up should move the cursor back, index=%d", m.list.Index())
	}
	for _, w := range []int{80, 120} {
		m.width = w
		m.list.Select(0)
		l := m.layout()
		if (w == 120) != (l.panel > 0) || l.head != 1 {
			t.Fatalf("width %d: panel %d, head %d", w, l.panel, l.head)
		}
		y := l.top + l.head + 2
		_, _ = m.Update(tea.MouseMsg{X: 4, Y: y, Action: tea.MouseActionPress, Button: tea.MouseButtonLeft})
		if m.list.Index() != 2 {
			t.Fatalf("width %d: click should select row 2, index=%d", w, m.list.Index())
		}
		for _, y := range []int{0, l.top, l.top + l.head + 5} {
			_, _ = m.Update(tea.MouseMsg{X: 4, Y: y, Action: tea.MouseActionPress, Button: tea.MouseButtonLeft})
			if m.list.Index() != 2 || m.screen != screenList {
				t.Fatalf("width %d: click on row %d must be ignored, index=%d", w, y, m.list.Index())
			}
		}
	}
	// A second click on the selected row activates it: the list becomes the engine queue.
	m.width = 80
	_, cmd := m.Update(tea.MouseMsg{X: 4, Y: 4, Action: tea.MouseActionPress, Button: tea.MouseButtonLeft})
	if cmd == nil || queueIDs() != "abcde" || engine.QueueIndex() != 2 {
		t.Fatalf("click-on-selected should activate: queue %q at %d", queueIDs(), engine.QueueIndex())
	}
}

// A click on a header view opens it; Browse goes back to the list. A click on the
// queue's row n selects entry n. A click in the side panel opens Now Playing.
func TestMouseClickHeaderViewsQueueRowsAndPanel(t *testing.T) {
	m := interactionModel(screenList)
	setTrackList(m, testTracks(3))
	setQueue(m, testTracks(4), 0)
	click := func(x, y int) {
		_, _ = m.Update(tea.MouseMsg{X: x, Y: y, Action: tea.MouseActionPress, Button: tea.MouseButtonLeft})
	}
	tabs := m.layout().tabs
	if len(tabs) != len(views) {
		t.Fatal("no view switches at 80 columns")
	}
	click(tabs[2][0], 0)
	if m.screen != screenQueue {
		t.Fatalf("click on Queue opened %v", m.screen)
	}
	click(2, 4) // under the header and the column header: entry 2 ("c")
	if m.queueSel != 2 {
		t.Fatalf("queue click selected %d, want 2", m.queueSel)
	}
	click(tabs[0][0], 0)
	if m.screen != screenList {
		t.Fatalf("click on Browse went to %v", m.screen)
	}
	m.width = 120
	click(110, 5)
	if m.screen != screenNowPlaying {
		t.Fatalf("click in the panel opened %v", m.screen)
	}
}

// The progress bar is the footer's first row: position, the bar with its knob, length.
// A click at a quarter of the bar asks a seek to a quarter of the track.
func TestProgressBarRowAndSeek(t *testing.T) {
	m := interactionModel(screenList)
	m.ready = true
	l := m.layout()
	bar := ansi.Strip(strings.Split(m.View(), "\n")[l.bar])
	if !strings.HasPrefix(bar, " 0:00 ●─") || !strings.HasSuffix(bar, "─ 0:00") {
		t.Fatalf("bar row %q", bar)
	}
	if ms, ok := l.seekAt(l.barX+l.barW/4, 240000); !ok || ms != 60000 {
		t.Fatalf("a click at 25%% seeks to %d (%v)", ms, ok)
	}
	if _, ok := l.seekAt(l.barX-1, 240000); ok {
		t.Fatal("a click on the position seeks")
	}
}

func TestMouseWheelScrollsHelpAndQueue(t *testing.T) {
	m := interactionModel(screenHelp)
	_, _ = m.Update(tea.MouseMsg{Button: tea.MouseButtonWheelDown})
	if m.helpOffset != 1 {
		t.Fatalf("wheel should scroll help, offset=%d", m.helpOffset)
	}
	q := interactionModel(screenQueue)
	setQueue(q, testTracks(3), 0)
	_, _ = q.Update(tea.MouseMsg{Button: tea.MouseButtonWheelDown})
	if q.queueSel != 1 {
		t.Fatalf("wheel should move the queue cursor, sel=%d", q.queueSel)
	}
}

// The ARL and theme files are replaced whole, with no temp file left.
func TestSettingsFilesWrittenAtomically(t *testing.T) {
	useTempConfig(t)
	for range 2 {
		if err := SaveARL(" arl-value "); err != nil {
			t.Fatal(err)
		}
		if err := SaveTheme("nord"); err != nil {
			t.Fatal(err)
		}
	}
	if LoadARL() != "arl-value" || LoadTheme() != "nord" {
		t.Fatalf("read back %q %q", LoadARL(), LoadTheme())
	}
	dir, _ := config.Dir()
	if tmps, _ := filepath.Glob(filepath.Join(dir, "*.tmp*")); len(tmps) != 0 {
		t.Fatalf("temp files left: %v", tmps)
	}
}

// A queue edit must not change what Enter on a row plays.
func TestEnterPlaysRowTrackAfterQueueRemoval(t *testing.T) {
	m := interactionModel(screenList)
	setTrackList(m, testTracks(3))
	_, _ = m.Update(keyEnter) // queue a b c, playing a
	_ = m.queueRemove(1)      // drop b from the queue
	m.list.Select(1)          // row b
	_, _ = m.Update(keyEnter)
	if curID(m) != "b" {
		t.Fatalf("Enter on row b played %q", curID(m))
	}
}

// A row whose track is not in the browse slice plays that track alone.
func TestEnterOnRowMissingFromBrowsePlaysRowTrack(t *testing.T) {
	m := interactionModel(screenList)
	setTrackList(m, testTracks(2))
	m.browse = testTracks(1)
	m.list.Select(1)
	_, _ = m.Update(keyEnter)
	if curID(m) != "b" || queueIDs() != "b" {
		t.Fatalf("played %q (queue %q), want b alone", curID(m), queueIDs())
	}
}

// A new list clears the filter of the previous one.
func TestNewListClearsFilter(t *testing.T) {
	m := interactionModel(screenList)
	setTrackList(m, testTracks(3))
	m.list.SetFilterText("Track a")
	_, _ = m.Update(tracksMsg{title: "Album", tracks: testTracks(2)})
	if m.list.FilterState() != list.Unfiltered || len(m.list.VisibleItems()) != 2 {
		t.Fatalf("filter state %v, %d visible", m.list.FilterState(), len(m.list.VisibleItems()))
	}
}

// Enter, g/G, list keys and D on an overlay leave the hidden list alone.
func TestOverlayKeysDoNotActOnHiddenList(t *testing.T) {
	for _, s := range []screen{screenNowPlaying, screenHelp, screenCredits} {
		m := interactionModel(s)
		setTrackList(m, testTracks(3))
		m.acct.Premium = true
		_, _ = m.handleKey(keyEnter)
		if queueIDs() != "" {
			t.Fatalf("screen %v: Enter replaced the queue", s)
		}
		keyRunes(m, 'G')
		_, _ = m.handleKey(tea.KeyMsg{Type: tea.KeyDown})
		if m.list.Index() != 0 {
			t.Fatalf("screen %v: list cursor moved to %d", s, m.list.Index())
		}
		if _, cmd := m.handleKey(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'D'}}); cmd != nil {
			t.Fatalf("screen %v: D downloaded the hidden row", s)
		}
	}
}

// G with a filter applied selects the last visible row.
func TestGWithFilterSelectsLastVisible(t *testing.T) {
	m := interactionModel(screenList)
	setTrackList(m, []deezer.Track{{ID: "1", Name: "Alpha"}, {ID: "2", Name: "Beta"}, {ID: "3", Name: "Gamma"}})
	m.list.SetFilterText("Beta")
	keyRunes(m, 'G')
	if it, ok := m.list.SelectedItem().(row); !ok || it.track.ID != "2" {
		t.Fatalf("G selected %v", m.list.SelectedItem())
	}
}

// A new item on the lyrics screen loads its lyrics.
func TestTrackChangeOnLyricsScreenReloadsLyrics(t *testing.T) {
	m := interactionModel(screenLyrics)
	m.lyricsTrack = "a"
	m.ev.np, m.ev.npOK = bridge.FromTrack(testTracks(2)[1]), true
	if cmd := m.onTrackChanged(); m.lyricsTrack != "b" || cmd == nil {
		t.Fatalf("lyricsTrack = %q, cmd nil = %v", m.lyricsTrack, cmd == nil)
	}
}

// The delete prompt is visible, and is dropped by a mouse action or a screen
// change, so a later y cannot delete.
func TestPlaylistDeletePromptVisibleAndDisarmed(t *testing.T) {
	m := interactionModel(screenMenu)
	m.ready = true
	_, _ = m.Update(playlistsMsg{title: "My playlists", playlists: []deezer.Playlist{{ID: "p1", Name: "Mix"}}})
	keyRunes(m, 'X')
	m.status = "something else"
	if !strings.Contains(m.View(), "Delete playlist Mix?") {
		t.Fatal("delete prompt not rendered")
	}
	_, _ = m.Update(tea.MouseMsg{Button: tea.MouseButtonWheelDown})
	if m.plConfirm {
		t.Fatal("mouse action left the delete armed")
	}
	keyRunes(m, 'X')
	_, _ = m.Update(tracksMsg{title: "Album", tracks: testTracks(1)})
	if m.plConfirm {
		t.Fatal("list change left the delete armed")
	}
}

// Ctrl+C quits from every input, including a pending confirm and an active filter.
func TestCtrlCAlwaysQuits(t *testing.T) {
	ctrlC := tea.KeyMsg{Type: tea.KeyCtrlC}
	for _, s := range []screen{screenSearch, screenRemoteInput, screenPlaylistPrompt, screenList} {
		m := interactionModel(s)
		m.plConfirm = s == screenList
		_, cmd := m.handleKey(ctrlC)
		if cmd == nil {
			t.Fatalf("screen %v: ctrl+c did nothing", s)
		}
		if _, ok := cmd().(tea.QuitMsg); !ok {
			t.Fatalf("screen %v: ctrl+c did not quit", s)
		}
	}
	m := interactionModel(screenList)
	setTrackList(m, testTracks(2))
	_, _ = m.handleKey(tea.KeyMsg{Type: tea.KeyCtrlF})
	if _, cmd := m.handleKey(ctrlC); cmd == nil {
		t.Fatal("ctrl+c while filtering did nothing")
	} else if _, ok := cmd().(tea.QuitMsg); !ok {
		t.Fatal("ctrl+c while filtering did not quit")
	}
}

// A list that arrives after the user has moved on does not switch the screen,
// so the keys typed meanwhile stay in the search box.
func TestLateResultDoesNotSwitchScreen(t *testing.T) {
	m := interactionModel(screenList)
	m.list.SetItems([]list.Item{albumRow(deezer.Album{ID: "al", Name: "LP"})})
	_, _ = m.Update(keyEnter) // request the album
	gen := m.nav
	_, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'/'}})
	_, _ = m.Update(navMsg{gen: gen, msg: tracksMsg{title: "LP", tracks: testTracks(2)}})
	if m.screen != screenSearch {
		t.Fatalf("late result switched the screen to %v", m.screen)
	}
	_, cmd := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'q'}})
	if m.search.Value() != "q" {
		t.Fatalf("q did not reach the search box (value %q)", m.search.Value())
	}
	for _, msg := range msgs(cmd) {
		if _, quit := msg.(tea.QuitMsg); quit {
			t.Fatal("q quit")
		}
	}
	_, _ = m.Update(navMsg{gen: m.nav, msg: tracksMsg{title: "LP", tracks: testTracks(2)}})
	if m.screen != screenList {
		t.Fatalf("current result not shown: screen %v", m.screen)
	}
}

// A stale result keeps the spinner of a newer request; a result made stale
// only by leaving the screen stops it.
func TestStaleResultKeepsNewerRequestLoading(t *testing.T) {
	m := interactionModel(screenMenu)
	first := m.navCmd(func() tea.Msg { return tracksMsg{title: "A"} })
	_ = m.navCmd(func() tea.Msg { return tracksMsg{title: "B"} })
	m.loading = true
	_, _ = m.Update(first())
	if !m.loading {
		t.Fatal("a stale result stopped the newer request's spinner")
	}
	m.nav++ // the user leaves the screen: the newer result is stale too
	_, _ = m.Update(navMsg{gen: m.navReq, msg: tracksMsg{title: "B"}})
	if m.loading {
		t.Fatal("the last request's stale result left the spinner on")
	}
}

// Shutdown with nothing playing clears a saved resume point; a second call does nothing.
func TestShutdownIdempotent(t *testing.T) {
	useTempConfig(t)
	m := interactionModel(screenList)
	if err := SaveResume(testTracks(1)[0], 5000, false); err != nil {
		t.Fatal(err)
	}
	m.Shutdown()
	if LoadResume() == nil {
		t.Fatal("Shutdown with nothing playing removed the saved point")
	}
	m.shutDown = false
	setQueue(m, testTracks(1), 0)
	playingAs(m, testTracks(1), 0)
	m.ev.posMS = 1000
	m.shutDown = true // a second call
	m.Shutdown()
	if r := LoadResume(); r == nil || r.PositionMS != 5000 {
		t.Fatalf("a second Shutdown wrote the resume state: %+v", r)
	}
}

// Resuming a podcast episode plays it as an episode.
func TestResumeRestoresEpisodeMode(t *testing.T) {
	useTempConfig(t)
	ep := deezer.Track{ID: "ep1", Name: "Episode", DurationMS: 600000}
	if err := SaveResume(ep, 5000, true); err != nil {
		t.Fatal(err)
	}
	m := interactionModel(screenMenu)
	m.showMenu()
	_, _ = m.Update(keyEnter) // the Resume row
	if !m.episodeMode || curID(m) != "ep1" || queueIDs() != "" {
		t.Fatalf("episodeMode %v, current %q, engine queue %q", m.episodeMode, curID(m), queueIDs())
	}
}

// The spinner ticks only while loading.
func TestSpinnerTicksOnlyWhileLoading(t *testing.T) {
	m := interactionModel(screenList)
	m.spinning = true
	if _, cmd := m.Update(spinner.TickMsg{}); m.spinning {
		t.Fatalf("idle spinner kept ticking (%v)", cmd != nil)
	}
	setTrackList(m, testTracks(1))
	_, _ = m.Update(keyEnter) // a play starts loading
	if !m.spinning {
		t.Fatal("loading did not restart the spinner")
	}
}

// The tick follows the engine's schedule: fast while playing, slow otherwise, never off.
func TestTickFollowsPlayback(t *testing.T) {
	m := interactionModel(screenList)
	idle := m.tickDelay()
	playingAs(m, testTracks(1), 0)
	if fast := m.tickDelay(); fast >= idle || fast <= 0 || idle <= 0 {
		t.Fatalf("tick %v playing, %v idle", fast, idle)
	}
}

// The token editor takes tokens longer than a search.
func TestTokenEditorHasNoLengthLimit(t *testing.T) {
	useTempConfig(t)
	m := interactionModel(screenWebRemote)
	m.search.CharLimit = searchCharLimit
	keyRunes(m, 't')
	tok := strings.Repeat("x", 200)
	_, _ = m.handleKey(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(tok)})
	if m.search.Value() != tok {
		t.Fatalf("token cut to %d characters", len(m.search.Value()))
	}
	_, _ = m.handleKey(tea.KeyMsg{Type: tea.KeyEsc})
	if m.search.CharLimit != searchCharLimit {
		t.Fatalf("search limit %d after editing", m.search.CharLimit)
	}
}

// A device switch runs in a command and puts the list back.
func TestDeviceSwitchLeavesUpdate(t *testing.T) {
	d := interactionModel(screenDevices)
	d.prevScreen = screenList
	d.list.SetItems([]list.Item{deviceRow("x", "X", false)})
	if _, cmd := d.Update(keyEnter); cmd == nil || d.screen != screenList {
		t.Fatalf("device switch: command %v, screen %v; want a command and the list back", cmd != nil, d.screen)
	}
}

// A track played from search results is followed by the results, nothing, or its song
// radio, as the engine's setting says; another list always plays on.
func TestAfterSearchShapesTheQueue(t *testing.T) {
	useTempConfig(t)
	search := listens.Context{Type: "search_track", ID: "abc"}
	for _, tc := range []struct {
		mode  string
		ctx   listens.Context
		queue string
		radio bool
	}{
		{engine.AfterSearchResults, search, "abc", false},
		{engine.AfterSearchNone, search, "b", false},
		{engine.AfterSearchRadio, search, "b", true},
		{engine.AfterSearchNone, listens.Context{Type: "playlist_page", ID: "9"}, "abc", false},
	} {
		engine.SetAfterSearch(tc.mode)
		m := interactionModel(screenList)
		setTrackList(m, testTracks(3))
		m.browseCtx = tc.ctx
		m.list.Select(1)
		_, cmd := m.activate()
		if queueIDs() != tc.queue || curID(m) != "b" || cmd == nil {
			t.Fatalf("%q from %s: queue %q playing %q, want %q playing b", tc.mode, tc.ctx.Type, queueIDs(), curID(m), tc.queue)
		}
		if typ, id := engine.ListenContext(); tc.radio && (typ != "track_mix_contextual" || id != "b") {
			t.Fatalf("radio: listen context %s %s", typ, id)
		}
	}
	engine.SetAfterSearch(engine.AfterSearchResults)
}

func activateMenuRow(m *Model, r row) tea.Cmd {
	m.list.SetItems([]list.Item{r})
	m.list.ResetSelected()
	_, cmd := m.activate()
	return cmd
}

// Flow is one tap: choosing it requests a stream that plays at once, with no tracklist
// in between; choosing it again while it plays toggles play/pause.
func TestFlowPlaysAtOnceAndTogglesWhenPlaying(t *testing.T) {
	m := interactionModel(screenMenu)
	flowRow := row{kind: rowMenu, action: actFlow}
	if cmd := activateMenuRow(m, flowRow); cmd == nil || !m.loading || m.screen != screenMenu || queueIDs() != "" {
		t.Fatalf("flow: cmd %v, loading %v, screen %v, queue %q", cmd != nil, m.loading, m.screen, queueIDs())
	}
	flow := listens.Context{Type: "dynamic_page_user_radio", ID: "7"}
	if _, cmd := m.Update(navMsg{gen: m.nav, msg: playNowMsg{tracks: testTracks(3), ctx: flow}}); cmd == nil {
		t.Fatal("the Flow batch did not start playing")
	}
	if typ, _ := engine.ListenContext(); curID(m) != "a" || typ != flow.Type {
		t.Fatalf("playing %q from %s", curID(m), typ)
	}
	m.loading = false
	playingAs(m, testTracks(3), 0)
	if cmd := activateMenuRow(m, flowRow); cmd == nil || m.loading || queueIDs() != "abc" {
		t.Fatalf("flow while playing restarted it: loading %v, queue %q", m.loading, queueIDs())
	}
}

// A mood starts its own stream unless that mood is what plays.
func TestFlowMoodTogglesOnlyItself(t *testing.T) {
	m := interactionModel(screenList)
	setQueue(m, testTracks(2), 0)
	playingAs(m, testTracks(2), 0)
	engine.SetListenContext("dynamic_page_flow_config", "chill")
	if _ = activateMenuRow(m, row{kind: rowMenu, action: actFlowMood, id: "chill"}); m.loading {
		t.Fatal("the playing mood was restarted")
	}
	if cmd := activateMenuRow(m, row{kind: rowMenu, action: actFlowMood, id: "focus"}); cmd == nil || !m.loading {
		t.Fatal("another mood did not start")
	}
	m.loading = false
	if cmd := activateMenuRow(m, row{kind: rowMenu, action: actFlow}); cmd == nil || !m.loading {
		t.Fatal("Flow did not start while a mood played")
	}
}

// The moods list offers each mood as a row that starts it.
func TestFlowMoodsList(t *testing.T) {
	m := interactionModel(screenMenu)
	_, _ = m.Update(flowMoodsMsg{moods: []deezer.FlowMood{{ID: "chill", Title: "Chill"}, {ID: "focus"}}})
	items := m.list.Items()
	if m.screen != screenList || len(items) != 2 {
		t.Fatalf("screen %v, %d rows", m.screen, len(items))
	}
	for i, want := range []row{{title: "Chill", id: "chill"}, {title: "focus", id: "focus"}} {
		r := items[i].(row)
		if r.kind != rowMenu || r.action != actFlowMood || r.id != want.id || r.title != want.title {
			t.Fatalf("row %d: %+v", i, r)
		}
	}
	found := false
	for _, it := range m.menuRows() {
		found = found || it.(row).action == actFlowMoods
	}
	if !found {
		t.Fatal("no Flow moods row on the home menu")
	}
}

// The sleep timer cycles through the apps' presets.
func TestSleepTimerPresets(t *testing.T) {
	var got []int
	for _, mins := range sleepMinutes {
		got = append(got, mins)
	}
	if want := []int{0, 5, 10, 20, 30, 45, 60, -1}; len(got) != len(want) {
		t.Fatalf("presets %v, want %v", got, want)
	}
	for i, want := range []int{0, 5, 10, 20, 30, 45, 60, -1} {
		if got[i] != want {
			t.Fatalf("presets %v", got)
		}
	}
}
