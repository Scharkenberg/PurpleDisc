package ui

import (
	"strings"
	"testing"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/Scharkenberg/PurpleDisc/v4/internal/bridge"
	"github.com/Scharkenberg/PurpleDisc/v4/internal/history"
)

// A tile whose cover is not in yet takes its four rows like the others, so the tiles after it
// stay in their columns (a short first row shifted them by a tile).
func TestTileRowsKeepTheirWidth(t *testing.T) {
	m := interactionModel(screenMenu)
	m.recent = []history.Entry{{TrackID: "1", Title: "One", ArtworkURL: "a"}, {TrackID: "2", Title: "Two", ArtworkURL: "b"}, {TrackID: "3", Title: "Three"}}
	m.tileArt = map[string]string{"a": "xxxxxxxx\nxxxxxxxx\nxxxxxxxx\nxxxxxxxx"}
	lines := m.tilesView(60)
	w := lipgloss.Width(lines[1])
	for i := 2; i <= 5; i++ {
		if got := lipgloss.Width(lines[i]); got != w {
			t.Fatalf("row %d is %d wide, row 1 %d: %q", i, got, w, lines)
		}
	}
	if w != 3*tileW {
		t.Fatalf("three tiles %d wide, want %d", w, 3*tileW)
	}
}

// With the sidebar shown, Home does not list its pages again; without it, Home has them.
func TestHomeLeavesSidebarPagesToTheSidebar(t *testing.T) {
	m := interactionModel(screenMenu)
	has := func() bool {
		for _, it := range m.menuRows() {
			if it.(row).action == actLiked {
				return true
			}
		}
		return false
	}
	m.width, m.height = 120, 36
	if m.layout().side == 0 || has() {
		t.Fatalf("120 columns: side %d, Liked Songs listed %v", m.layout().side, has())
	}
	m.width = 90
	if m.layout().side != 0 || !has() {
		t.Fatalf("90 columns: side %d, Liked Songs listed %v", m.layout().side, has())
	}
}

// A narrower window and back: the tiles it hid come back with their covers, which are neither
// dropped nor left unasked.
func TestTileCoversSurviveResize(t *testing.T) {
	m := interactionModel(screenMenu)
	m.tileArt = map[string]string{}
	for i := range tilesMost {
		u := string(rune('a' + i))
		m.recent = append(m.recent, history.Entry{TrackID: u, ArtworkURL: u})
		m.tileArt[u] = u
	}
	m.tilesView(1 + tileW) // one tile shown
	if len(m.tileArt) != tilesMost {
		t.Fatalf("a narrow window dropped renders: %v", m.tileArt)
	}
	m.tileArt, m.tileImg = nil, nil
	m.width = 70 // six tiles: the covers of all eight are asked for
	m.tileCoversCmd()
	if len(m.tileImg) != tilesMost {
		t.Fatalf("%d of %d covers asked for at 70 columns", len(m.tileImg), tilesMost)
	}
}

// The web remote's chip is in the bar while the remote is on: with the code that waits for a
// phone, and without one once a phone used it.
func TestWebRemoteChip(t *testing.T) {
	m := interactionModel(screenMenu)
	m.webRemote.on, m.webRemote.code = true, "4821"
	if _, right := m.nowParts(); !strings.Contains(right, "4821") {
		t.Fatalf("no code in the bar: %q", right)
	}
	m.webRemote.code = ""
	if _, right := m.nowParts(); !strings.Contains(right, "Web remote") {
		t.Fatalf("no chip once a phone paired: %q", right)
	}
	m.webRemote.on = false
	if _, right := m.nowParts(); strings.Contains(right, "Web remote") {
		t.Fatalf("a chip while off: %q", right)
	}
}

// A station's bar row is as wide as a track's: LIVE where the times stand, no empty track, and
// LIVE not again as a chip.
func TestLiveBarKeepsItsWidth(t *testing.T) {
	m := interactionModel(screenMenu)
	m.width, m.height = 120, 36
	m.ev.npOK, m.ev.np = true, bridge.Track{ID: "1", Name: "Song", ArtistLine: "Artist"}
	track := lipgloss.Width(m.progressFine(m.layout()))
	m.ev.np = bridge.Track{ID: "2", Name: "Show", Station: "Station", Live: true}
	l := m.layout()
	if got := lipgloss.Width(m.progressFine(l)); got != track {
		t.Fatalf("live %d wide, a track %d", got, track)
	}
	if strings.Contains(l.badges, "LIVE") {
		t.Fatalf("LIVE twice: %q", l.badges)
	}
}

// A click on a tile's cover plays that tile, measured on the drawn frame: the column where
// the second tile's cover starts on screen hits it, the gap before it hits nothing.
func TestTileClickMatchesTheDrawing(t *testing.T) {
	depth := artworkDepth
	artworkDepth = func() bool { return true } // a test has no terminal to ask
	t.Cleanup(func() { artworkDepth = depth })
	m := interactionModel(screenMenu)
	m.width, m.height = 120, 36
	m.recent = []history.Entry{{TrackID: "1", Title: "One", ArtworkURL: "a"}, {TrackID: "2", Title: "Two", ArtworkURL: "b"}}
	m.tileArt = map[string]string{"a": "AAAAAAAA\nAAAAAAAA\nAAAAAAAA\nAAAAAAAA", "b": "BBBBBBBB\nBBBBBBBB\nBBBBBBBB\nBBBBBBBB"}
	m.showMenu()
	l := m.layout()
	screen := strings.Split(ansi.Strip(m.View().Content), "\n")
	row := screen[l.top+1]
	col := strings.Index(row, "BBBBBBBB")
	if col < 0 {
		t.Fatalf("second tile not drawn on row %d: %q", l.top+1, row)
	}
	x := len([]rune(row[:col])) // cells before it (ASCII frame chars aside, runes are cells here)
	content := x - l.side - 1
	if _, _, ok := m.clickTile(content, l.main-2); !ok {
		t.Fatalf("a click on the second cover (content column %d) hit nothing", content)
	}
	if _, _, ok := m.clickTile(content-1, l.main-2); ok {
		t.Fatalf("a click on the gap before the second cover (column %d) played a tile", content-1)
	}
}
