package ui

import (
	"image"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/Scharkenberg/PurpleDisc/v4/internal/history"
	"github.com/Scharkenberg/PurpleDisc/v4/internal/i18n"
)

// Home, in the framed form from 24 rows, starts with Continue listening: the latest plays as
// small cover tiles with their titles, a click plays one again. The covers are fetched off the
// update loop (tileCoverMsg) and drawn once each.

const (
	tileW      = 11 // a tile's width with its gap
	tilesRows  = 7  // the heading, four cover rows, the title, a blank
	tilesFirst = 24 // body rows from which Home shows them
	tilesMost  = 8  // the most tiles Home shows, at any width
)

// tileCoverMsg brings the cover at url.
type tileCoverMsg struct {
	url string
	img image.Image
}

// tileEntries are the plays the tiles show, one per track, newest first.
func (m *Model) tileEntries(inner int) []history.Entry {
	n := min(tilesMost, max(0, (inner-1)/tileW))
	var out []history.Entry
	seen := map[string]bool{}
	for _, e := range m.recent {
		if len(out) >= n {
			break
		}
		if e.TrackID == "" || seen[e.TrackID] {
			continue
		}
		seen[e.TrackID] = true
		out = append(out, e)
	}
	return out
}

// tilesOn reports whether Home shows its tiles in a body of rows.
func (m *Model) tilesOn(rows int) bool {
	return m.screen == screenMenu && rows >= tilesFirst && len(m.recent) > 0 && artworkSupported()
}

// tileCoversCmd fetches the covers of the tiles not asked for yet.
func (m *Model) tileCoversCmd() tea.Cmd {
	if m.screen != screenMenu || m.width < 60 {
		return nil
	}
	if m.tileImg == nil {
		m.tileImg = map[string]image.Image{}
		m.tileArt = map[string]string{}
	}
	var cmds []tea.Cmd
	// Every tile Home can show, not only those the width shows now: a wider window has them.
	for _, e := range m.tileEntries(1 + tilesMost*tileW) {
		url := e.ArtworkURL
		if _, asked := m.tileImg[url]; url == "" || asked {
			continue
		}
		m.tileImg[url] = nil // asked
		cmds = append(cmds, func() tea.Msg {
			img, err := fetchCover(url)
			if err != nil {
				return nil
			}
			return tileCoverMsg{url, img}
		})
	}
	return tea.Batch(cmds...)
}

// tilesView is the tiles' lines, inner wide.
func (m *Model) tilesView(inner int) []string {
	out := []string{" " + accent.Bold(true).Render(i18n.T("Continue listening")), "", "", "", "", "", ""}
	es := m.tileEntries(inner)
	for _, e := range es {
		art := m.tileArt[e.ArtworkURL]
		if art == "" {
			if img := m.tileImg[e.ArtworkURL]; img != nil {
				art, _ = renderCover(img, 8, 4)
				m.tileArt[e.ArtworkURL] = art
				m.tileImg[e.ArtworkURL] = nil // the render is kept, not the decoded picture
			}
		}
		var cover []string
		if art != "" {
			cover = strings.Split(art, "\n")
		}
		for len(cover) < 4 {
			cover = append(cover, dim.Render(strings.Repeat("░", 8)))
		}
		for i := range 4 { // each row exactly 8 cells: a short one would shift the tiles after it
			out[1+i] += "  " + fit(cover[i], 8) + " "
		}
		out[5] += "  " + fit(tileTitle(e.Title), 8) + " "
	}
	// Renders are kept for every tile Home can show (a resize brings them back as they were),
	// and dropped once their plays have left the latest ones.
	keep := map[string]bool{}
	for _, e := range m.tileEntries(1 + tilesMost*tileW) {
		keep[e.ArtworkURL] = true
	}
	for url := range m.tileArt {
		if !keep[url] {
			delete(m.tileArt, url)
		}
	}
	// Decoded covers (and failed fetches' markers) whose plays left before being drawn.
	for url := range m.tileImg {
		if !keep[url] {
			delete(m.tileImg, url)
		}
	}
	return out
}

// clickTile plays the tile under column x (in the content), true when x is on one.
func (m *Model) clickTile(x, inner int) (tea.Model, tea.Cmd, bool) {
	es := m.tileEntries(inner)
	// Tile i is drawn in columns 11i to 11i+10: two spaces, the 8-cell cover, a space.
	i := x / tileW
	if x < 0 || i >= len(es) || x%tileW < 2 || x%tileW > 9 {
		return m, nil, false
	}
	rs := historyRows(es[i : i+1])
	if len(rs) == 0 {
		return m, nil, false
	}
	mm, cmd := m.activateRow(rs[0].(row))
	return mm, cmd, true
}

// tileTitle is a tile's title, cut to its width.
func tileTitle(s string) string { return ansi.Truncate(s, 8, "…") }
