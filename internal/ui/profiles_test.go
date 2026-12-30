package ui

import (
	"slices"
	"strings"
	"testing"

	"github.com/Scharkenberg/PurpleDisc/v4/internal/deezer"
)

// "Who's listening?" shows only on a Family plan of two members or more, lists them with the one
// listening now marked, and choosing that one changes nothing.
func TestProfilePicker(t *testing.T) {
	m := interactionModel(screenMenu)
	has := func() bool {
		return slices.ContainsFunc(m.settings(), func(s setting) bool { return s.label == "Who's listening?" })
	}
	if has() {
		t.Fatal("picker shown without a Family plan")
	}
	m.profiles = []deezer.Profile{{UserID: "1", Name: "Ana", Current: true}, {UserID: "2", Name: "Ben"}}
	if !has() {
		t.Fatal("no picker on a Family plan")
	}
	changeSetting(t, m, "Who's listening?")
	m.Update(pickProfileMsg{})
	if m.screen != screenDevices || len(m.list.Items()) != 2 {
		t.Fatalf("screen %v, %d rows", m.screen, len(m.list.Items()))
	}
	first := m.list.Items()[0].(row)
	if first.kind != rowProfile || !strings.HasPrefix(first.title, "● ") || first.deviceID != "1" {
		t.Fatalf("first row %+v", first)
	}
	m.list.Select(0)
	if _, cmd := m.activate(); cmd != nil || m.screen == screenLoading {
		t.Fatal("choosing the member listening now switched")
	}
}
