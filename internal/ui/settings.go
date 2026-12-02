package ui

import (
	"fmt"
	"runtime"

	"github.com/Scharkenberg/PurpleDisc/v4/internal/config"
	"github.com/Scharkenberg/PurpleDisc/v4/internal/engine"
	"github.com/Scharkenberg/PurpleDisc/v4/internal/i18n"
	"github.com/charmbracelet/bubbles/list"
	tea "github.com/charmbracelet/bubbletea"
)

// setting is a Settings row: its label key, its current value and what enter does.
type setting struct {
	label  string
	value  func() string
	change func() tea.Cmd
}

// afterSearchLabels names the engine's AfterSearch values.
var afterSearchLabels = map[string]string{engine.AfterSearchResults: "The next results", engine.AfterSearchNone: "Nothing", engine.AfterSearchRadio: "Radio from that track"}

// eqSet applies a partial equalizer change through the engine.
func eqSet(js string) { engine.SetEQJSON(js) }

// settings lists the Settings screen's rows, every value the engine's; play reporting only
// for free accounts.
func (m *Model) settings() []setting {
	eq, _ := engine.EQ()
	s := []setting{
		{"Audio quality", func() string {
			return i18n.T([]string{"Normal (MP3 128)", "High (MP3 320)", "HiFi (FLAC)"}[engine.Quality()])
		}, func() tea.Cmd {
			next := (engine.Quality() + 1) % 3
			engine.SetQuality(next)
			if engine.Quality() < next { // the plan stops below it: start over
				engine.SetQuality(0)
			}
			return nil
		}},
		{"ReplayGain", func() string { return boolLabel(engine.ReplayGain()) }, func() tea.Cmd {
			engine.SetReplayGain(!engine.ReplayGain())
			return nil
		}},
		{"Equalizer", func() string { return boolLabel(eq.Enabled) }, func() tea.Cmd {
			eqSet(fmt.Sprintf(`{"enabled":%t}`, !eq.Enabled))
			return nil
		}},
		{"EQ preset", func() string { return eq.Preset }, func() tea.Cmd {
			// Wraps to the first after the last (a "custom" state restarts the cycle).
			if len(eq.Presets) == 0 {
				return nil
			}
			next := eq.Presets[0]
			for i, n := range eq.Presets {
				if n == eq.Preset {
					next = eq.Presets[(i+1)%len(eq.Presets)]
					break
				}
			}
			eqSet(fmt.Sprintf(`{"preset":%q}`, next))
			return nil
		}},
		{"Mono downmix", func() string { return boolLabel(eq.Mono) }, func() tea.Cmd {
			eqSet(fmt.Sprintf(`{"mono":%t}`, !eq.Mono))
			return nil
		}},
		{"Crossfade", func() string {
			if ms := engine.CrossfadeMS(); ms > 0 {
				return i18n.Tf("%d s", ms/1000)
			}
			return i18n.T("off")
		}, func() tea.Cmd {
			engine.SetCrossfadeMS(map[int]int{0: 3000, 3000: 6000, 6000: 12000, 12000: 0}[engine.CrossfadeMS()])
			return nil
		}},
		{"Gapless", func() string { return boolLabel(engine.Gapless()) }, func() tea.Cmd {
			engine.SetGapless(!engine.Gapless())
			return nil
		}},
		{"After a track from search", func() string {
			return i18n.T(afterSearchLabels[engine.AfterSearch()])
		}, func() tea.Cmd {
			engine.SetAfterSearch(map[string]string{engine.AfterSearchResults: engine.AfterSearchNone,
				engine.AfterSearchNone: engine.AfterSearchRadio, engine.AfterSearchRadio: engine.AfterSearchResults}[engine.AfterSearch()])
			return nil
		}},
		{"Output device", func() string { return "" }, func() tea.Cmd {
			m.loading = true
			m.status = i18n.T("Loading…")
			return m.navCmd(m.devicesCmd())
		}},
		{"Stream cache", func() string {
			if mb := config.LoadMedia().MediaCacheMB; mb > 0 {
				return i18n.Tf("%d GB", mb>>10)
			}
			return i18n.T("off")
		}, func() tea.Cmd {
			// off → 1 → 2 → 5 → 10 → 20 GB → off, applied at once.
			media := config.LoadMedia()
			next := 0
			for _, mb := range cacheSizesMB {
				if mb > media.MediaCacheMB {
					next = mb
					break
				}
			}
			if err := engine.Caches().SetMB(next); err != nil {
				m.status = i18n.Tf("Error: %s", err.Error())
			}
			return nil
		}},
		{"Theme", func() string { return palettes[m.theme].name }, func() tea.Cmd {
			m.cycleTheme()
			return nil
		}},
		{"Language", currentLanguageName, func() tea.Cmd {
			m.cycleLanguage()
			return nil
		}},
		{"Screen reader mode", func() string { return boolLabel(m.sr) }, m.toggleScreenReader},
	}
	if !m.acct.Premium {
		s = append(s, setting{"Play reporting", func() string { return boolLabel(!engine.AdsDisabled()) }, func() tea.Cmd {
			off := !engine.AdsDisabled()
			if err := engine.SetAdsDisabled(off); err != nil {
				m.status = i18n.Tf("Error: %s", err.Error())
			} else if off {
				m.status = i18n.T("Ads off — plays no longer reported (at your own risk: breaks Deezer's terms, denies artists their play count)")
			} else {
				m.status = i18n.T("Ads on — plays reported to Deezer (supports artists)")
			}
			return nil
		}})
	}
	return append(s, setting{"About", func() string { return "" }, func() tea.Cmd {
		m.toggleScreen(screenCredits)
		return nil
	}}, setting{"Sign out device", func() string { return "" }, func() tea.Cmd {
		m.signOutConfirm = true
		return nil
	}})
}

// signOutQuestion asks before the saved ARL goes; on Windows the desktop app reads the
// same file, so it says that app is signed out too.
func signOutQuestion() string {
	if runtime.GOOS == "windows" {
		return i18n.T("Sign out this device? The Windows app on this computer is signed out too. (y/n)")
	}
	return i18n.T("Sign out this device? (y/n)")
}

// signOut deletes the saved ARL and quits; a failure stays on screen.
func (m *Model) signOut() tea.Cmd {
	if err := DeleteARL(); err != nil {
		m.status = i18n.Tf("Error: %s", err.Error())
		return nil
	}
	m.signedOut = true
	engine.Logout()
	return tea.Quit
}

// SignedOut reports whether the program ended by signing out.
func (m *Model) SignedOut() bool { return m.signedOut }

// showSettings lists the settings with their current values, the cursor on row i.
func (m *Model) showSettings(i int) {
	var items []list.Item
	for n, s := range m.settings() {
		items = append(items, row{kind: rowSetting, title: i18n.T(s.label), right: s.value(), setting: n})
	}
	m.setList(i18n.T("Settings"), items)
	m.list.Select(i)
}
