package ui

import (
	"strings"
	"testing"

	"github.com/charmbracelet/bubbles/list"
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
)

func navigationModel(s screen) *Model {
	return &Model{
		screen: s,
		list:   list.New(nil, list.NewDefaultDelegate(), 80, 20),
		search: textinput.New(),
	}
}

func TestGlobalSearchResetsPodcastModeAndReturnsToOrigin(t *testing.T) {
	m := navigationModel(screenList)
	m.searchPodcast = true

	_, _ = m.handleKey(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'/'}})
	if m.screen != screenSearch || m.searchPodcast {
		t.Fatalf("global search state = (screen %v, podcasts %v)", m.screen, m.searchPodcast)
	}
	if m.searchReturn != screenList || !m.search.Focused() {
		t.Fatalf("search should remember and focus its originating list")
	}

	_, _ = m.handleKey(tea.KeyMsg{Type: tea.KeyEsc})
	if m.screen != screenList || m.search.Focused() {
		t.Fatalf("escape should restore the originating list and blur search")
	}
}

func TestSearchDoesNotOverwriteOverlayReturnScreen(t *testing.T) {
	m := navigationModel(screenHelp)
	m.prevScreen = screenList

	_, _ = m.handleKey(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'/'}})
	_, _ = m.handleKey(tea.KeyMsg{Type: tea.KeyEsc})
	if m.screen != screenHelp || m.prevScreen != screenList {
		t.Fatalf("search return changed overlay history: screen=%v prev=%v", m.screen, m.prevScreen)
	}

	_, _ = m.handleKey(tea.KeyMsg{Type: tea.KeyEsc})
	if m.screen != screenList {
		t.Fatalf("overlay escape returned to %v, want list", m.screen)
	}
}

func TestHelpKeysScrollOverlayInsteadOfHiddenList(t *testing.T) {
	m := navigationModel(screenHelp)

	_, _ = m.handleKey(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'j'}})
	if m.helpOffset != 1 {
		t.Fatalf("help offset = %d, want 1", m.helpOffset)
	}
	_, _ = m.handleKey(tea.KeyMsg{Type: tea.KeyPgUp})
	if m.helpOffset != 0 {
		t.Fatalf("page up should clamp help offset to zero, got %d", m.helpOffset)
	}
}

func TestSearchUpDownBrowsesRecentQueries(t *testing.T) {
	m := navigationModel(screenList)
	_, _ = m.handleKey(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'/'}})
	m.searchHist = []string{"newest", "older"}

	steps := []struct {
		key  tea.KeyType
		want string
	}{
		{tea.KeyUp, "newest"}, {tea.KeyUp, "older"}, {tea.KeyUp, "older"},
		{tea.KeyDown, "newest"}, {tea.KeyDown, ""}, {tea.KeyDown, ""},
	}
	for i, s := range steps {
		_, _ = m.handleKey(tea.KeyMsg{Type: s.key})
		if got := m.search.Value(); got != s.want {
			t.Fatalf("step %d: input %q, want %q", i, got, s.want)
		}
	}
	if m.screen != screenSearch {
		t.Fatalf("arrows left the search screen: %v", m.screen)
	}
}

// D while a download job runs cancels it; the footer follows the job until it ends.
func TestDownloadKeyAgainCancels(t *testing.T) {
	m := interactionModel(screenList)
	m.dlJob = 42
	_, cmd := m.handleKey(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'D'}})
	if cmd == nil {
		t.Fatal("D during a download did not cancel it")
	}
	if _, ok := cmd().(engineDoneMsg); !ok {
		t.Fatal("the cancel did not go to the engine")
	}
	m.followDownload() // the engine knows no job 42: the footer stops following it
	if m.dlJob != 0 {
		t.Fatalf("still following job %d", m.dlJob)
	}
	if !strings.Contains(volStatus(0.5), "50") {
		t.Fatal("volume status")
	}
}
