package ui

import (
	"image"
	"math/rand/v2"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/Scharkenberg/PurpleDisc/v4/internal/engine"
	"github.com/Scharkenberg/PurpleDisc/v4/internal/i18n"
)

// An album's or playlist's page starts, in the framed form, with its header: the cover in
// half blocks, the title in bold, a line of counts and Play and Shuffle as chips (a click on
// one does what it says). The cover is fetched off the update loop (collCoverMsg).

// collHeadRows is the header's height with the blank row under it; under 26 rows it is one
// line (the counts and the chips; the title is in the panel's edge), so the list keeps its rows.
const collHeadRows = 5

// collHeadHeight is the header's height in a body of rows.
func (m *Model) collHeadHeight(rows int) int {
	if rows >= 26 {
		return collHeadRows
	}
	return 1
}

// collCoverMsg brings the cover of the collection whose list key is list.
type collCoverMsg struct {
	list string
	img  image.Image
}

// collCoverCmd fetches the cover at url for list.
func collCoverCmd(list, url string) tea.Cmd {
	if url == "" || !artworkSupported() {
		return nil
	}
	return func() tea.Msg {
		img, err := fetchCover(url)
		if err != nil {
			return nil
		}
		return collCoverMsg{list, img}
	}
}

// collHead reports whether the page shown is an album or playlist with its header.
func (m *Model) collHead(rows int) bool {
	return m.screen == screenList && rows >= 16 && m.listKey != "" && m.filterText == "" &&
		(strings.HasPrefix(m.listKey, "playlist:") || strings.HasPrefix(m.listKey, "album:"))
}

// collChips are the header's chips: their labels and what a click does.
func (m *Model) collChips() []struct {
	label   string
	shuffle bool
} {
	return []struct {
		label   string
		shuffle bool
	}{{"► " + i18n.T("Play"), false}, {"≡ " + i18n.T("Shuffle"), true}}
}

// collChipsX is where the chips start in the content (after the cover and its gap).
const collChipsX = 12

// collHeaderView is the header's lines, w wide.
func (m *Model) collHeaderView(w int) []string {
	var cover []string
	if m.collFor == m.listKey {
		if m.collArt == "" && m.collImg != nil {
			m.collArt, _ = renderCover(m.collImg, 8, 4)
			m.collImg = nil // the render is kept; the decoded picture (about 1 MB) is not
		}
		if m.collArt != "" {
			cover = strings.Split(m.collArt, "\n")
		}
	}
	for len(cover) < 4 {
		cover = append(cover, dim.Render(strings.Repeat("░", 8)))
	}
	var ms int64
	n := 0
	for _, t := range m.browse {
		ms += t.DurationMS
		n++
	}
	meta := i18n.Tn("%d track", "%d tracks", n)
	if mins := ms / 60000; mins > 0 {
		meta += " · " + i18n.Tf("%d min", mins)
	}
	var chips string
	for i, c := range m.collChips() {
		if i > 0 {
			chips += " "
		}
		if i == 0 {
			chips += chip(c.label, accentColor)
		} else {
			chips += chip(c.label, selBg)
		}
	}
	if m.compactHead {
		return []string{" " + chips + "  " + dim.Render(meta)}
	}
	right := []string{boldSty.Render(ansi.Truncate(m.listTitle, w-collChipsX-1, "…")), dim.Render(meta), "", chips}
	out := make([]string, collHeadRows)
	for i := range 4 {
		out[i] = " " + cover[i] + "   " + right[i]
	}
	return out
}

// clickCollHead runs the chip under column x of the header's chip row.
func (m *Model) clickCollHead(x int) (tea.Model, tea.Cmd) {
	if m.compactHead {
		x -= 1
	} else {
		x -= collChipsX
	}
	for _, c := range m.collChips() {
		w := ansi.StringWidth(c.label) + 2
		if x >= 0 && x < w {
			if len(m.browse) == 0 {
				return m, nil
			}
			engine.SetShuffle(c.shuffle) // before the play below; routed, the play is a request too
			at := 0
			if c.shuffle { // from a random track, as the other apps start a shuffle
				at = rand.IntN(len(m.browse))
			}
			return m.activateRow(trackRow(m.browse[at]))
		}
		x -= w + 1
	}
	return m, nil
}
