package ui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/Scharkenberg/PurpleDisc/v4/internal/bridge"
	"github.com/Scharkenberg/PurpleDisc/v4/internal/engine"
)

// The year's deck shows one slide at a time: → and ← step, space pauses, the clock moves on,
// and esc closes it.
func TestRecapDeck(t *testing.T) {
	m := interactionModel(screenMenu)
	slides := []engine.Slide{
		{Layout: engine.LayoutText, Chapter: true, Lines: []string{"Your year", "in music"}},
		{Layout: engine.LayoutList, Title: "Top 5", Rows: []engine.SlideRow{{Rank: 1, Title: "Song", Subtitle: "Band", Value: "40 plays"}}},
		{Layout: engine.LayoutCalendar, Title: "35 days", Months: []string{"Jan", "Feb"}, Days: append(make([]int, 31), 1, 2)},
	}
	_, _ = m.Update(recapMsg{slides: slides, title: "My Deezer Year"})
	if m.deck == nil || m.screen != screenList || m.list.Items()[1].(row).title != "in music" {
		t.Fatalf("deck not shown: %+v", m.list.Items())
	}
	_, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyRight})
	if m.deck.at != 1 || !strings.Contains(m.list.Items()[1].(row).title, "1. Song — Band · 40 plays") {
		t.Fatalf("right: slide %d, %+v", m.deck.at, m.list.Items())
	}
	_, _ = m.Update(tea.KeyPressMsg{Code: tea.KeySpace, Text: " "})
	if !m.deck.paused {
		t.Fatal("space did not pause")
	}
	_, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyRight})
	if got := m.list.Items()[1].(row).title; got != "Jan 0 · Feb 2" {
		t.Errorf("calendar line %q", got)
	}
	_, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyLeft})
	if m.deck.at != 1 || !m.deck.paused {
		t.Fatalf("left: slide %d, paused %v", m.deck.at, m.deck.paused)
	}
	// The clock moves a running deck on and leaves a paused one.
	m.deck.paused = false
	m.deck.left = 1
	_, _ = m.Update(deckTickMsg{m.deck.seq})
	if m.deck.at != 2 {
		t.Fatalf("tick: slide %d", m.deck.at)
	}
	_, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyEsc})
	if m.deck != nil {
		t.Fatal("esc did not close the deck")
	}
}

// A month's sections under their headings; its tracks and artists are ordinary rows.
func TestRecapMonthRows(t *testing.T) {
	tr := bridge.Track{ID: "1", Name: "One", ArtistLine: "Ann"}
	rows := monthRows([]engine.Slide{
		{Layout: engine.LayoutList, Heading: "Top tracks", Title: "120 tracks", Rows: []engine.SlideRow{{Rank: 1, Title: "One", Subtitle: "Ann", Value: "3 plays", Kind: "track", ID: "1", Track: &tr}}},
		{Layout: engine.LayoutList, Heading: "Top artists", Rows: []engine.SlideRow{{Rank: 1, Title: "Ann", Value: "2 hours", Kind: "artist", ID: "5"}}},
	})
	var kinds []rowKind
	for _, it := range rows {
		kinds = append(kinds, it.(row).kind)
	}
	want := []rowKind{rowSection, rowInfo, rowTrack, rowSection, rowArtist}
	if len(kinds) != len(want) {
		t.Fatalf("rows %v, want %v", kinds, want)
	}
	for i := range want {
		if kinds[i] != want[i] {
			t.Fatalf("rows %v, want %v", kinds, want)
		}
	}
	if r := rows[2].(row); r.track.ID != "1" || r.right != "3 plays" {
		t.Errorf("track row %+v", r)
	}
}
