package ui

import (
	"testing"

	"github.com/Scharkenberg/PurpleDisc/v4/internal/config"
	"github.com/Scharkenberg/PurpleDisc/v4/internal/engine"
)

// changeSetting presses enter on the Settings row labeled label.
func changeSetting(t *testing.T, m *Model, label string) {
	t.Helper()
	m.showSettings(0)
	m.screen = screenSettings
	all := m.settings()
	for i, it := range m.list.Items() { // the list has group headings between the settings
		if r := it.(row); r.kind == rowSetting && all[r.setting].label == label {
			m.list.Select(i)
			_, _ = m.activate()
			return
		}
	}
	t.Fatalf("no setting %q", label)
}

// The Stream cache setting cycles the engine's budget, saves it and applies it at once.
func TestCacheSettingCyclesBudget(t *testing.T) {
	config.SetBaseDir(t.TempDir())
	config.SetCacheBaseDir(t.TempDir())
	t.Cleanup(func() {
		_ = engine.Caches().SetMB(0)
		config.SetBaseDir("")
		config.SetCacheBaseDir("")
	})
	m := interactionModel(screenMenu)
	for _, mb := range []int{1 << 10, 2 << 10, 5 << 10, 10 << 10, 20 << 10, 0} {
		changeSetting(t, m, "Stream cache")
		if got := config.LoadMedia().MediaCacheMB; got != mb {
			t.Fatalf("budget after enter = %d MB, want %d", got, mb)
		}
		if on := engine.Caches().Current() != nil; on != (mb > 0) {
			t.Fatalf("cache attached %v with a budget of %d MB", on, mb)
		}
	}
}
