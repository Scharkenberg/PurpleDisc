package ui

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
)

// Every screen of the framed form fills the window exactly: each line as wide as the window,
// the bottom edge closed at its corner, whatever the size and with the sidebar focused or not.
func TestFramedScreensFillTheWindow(t *testing.T) {
	screens := []screen{screenMenu, screenList, screenSearch, screenNowPlaying, screenCredits, screenQueue,
		screenLyrics, screenHelp, screenDevices, screenRemote, screenRemoteInput, screenWebRemote,
		screenPlaylistPrompt, screenSettings}
	for _, size := range [][2]int{{80, 24}, {120, 36}, {160, 48}} {
		for _, playing := range []bool{false, true} {
			for _, side := range []bool{false, true} {
				for _, s := range screens {
					m := frameModel(size[0], size[1], playing)
					if s == screenSettings {
						m.showSettings(0)
					}
					if s == screenMenu {
						m.showMenu()
					}
					m.screen = s
					m.sideFocus = side && m.layout().side > 0
					lines := strings.Split(m.View().Content, "\n")
					if len(lines) != size[1] {
						t.Fatalf("%dx%d screen %d: %d lines", size[0], size[1], s, len(lines))
					}
					for i, ln := range lines {
						if w := ansi.StringWidth(ln); w != size[0] {
							t.Fatalf("%dx%d screen %d playing %v line %d is %d wide: %q", size[0], size[1], s, playing, i, w, ansi.Strip(ln))
						}
					}
					if last := ansi.Strip(lines[len(lines)-1]); !strings.HasSuffix(last, "─╯") {
						t.Fatalf("%dx%d screen %d: bottom edge not closed: %q", size[0], size[1], s, last)
					}
				}
			}
		}
	}
}

// One active selection at a time: with the sidebar focused the content's selected row keeps a
// faint edge only, and with the content focused the sidebar shows no cursor.
func TestOneActiveSelection(t *testing.T) {
	m := frameModel(120, 36, false)
	m.showMenu()
	m.list.Select(1)
	sel := func() string { return ansi.Strip(m.rowLine(m.list.SelectedItem().(row), 0, false, true, 60, 0)) }
	if !strings.HasPrefix(sel(), "▌") {
		t.Fatalf("content focused: %q", sel())
	}
	m.sideFocus = true
	if s := sel(); !strings.HasPrefix(s, "▏") {
		t.Fatalf("sidebar focused, the content's row: %q", s)
	}
}
