package ui

import (
	"fmt"
	"runtime"
	"slices"

	"charm.land/bubbles/v2/list"
	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"github.com/Scharkenberg/PurpleDisc/v4/internal/config"
	"github.com/Scharkenberg/PurpleDisc/v4/internal/deezer"
	"github.com/Scharkenberg/PurpleDisc/v4/internal/engine"
	"github.com/Scharkenberg/PurpleDisc/v4/internal/i18n"
)

// setting is a Settings row: its label key, its current value, what enter does, the group it
// opens (a heading above it) and the engine's one line on it (engine.Text key), shown in the
// hint line while the row is selected.
type setting struct {
	label  string
	value  func() string
	change func() tea.Cmd
	group  string
	line   string
	hidden bool // not on this OS (exclusive mode outside Windows)
}

// afterSearchLabels names the engine's AfterSearch values.
var afterSearchLabels = map[string]string{engine.AfterSearchResults: "The next results", engine.AfterSearchNone: "Nothing", engine.AfterSearchRadio: "Radio from that track"}

// explicitLabels names the account's explicit-content levels.
var explicitLabels = map[string]string{"explicit_display": "Show explicit content", "explicit_no_recommendation": "Don't recommend explicit content", "explicit_hide": "Hide explicit content"}

// settingMsg is a setting's change made off the update loop: what to say, or why it failed.
type settingMsg struct {
	status string
	err    error
}

// settingCmd runs a setting's change off the update loop.
func settingCmd(f func() (string, error)) tea.Cmd {
	return func() tea.Msg {
		s, err := f()
		return settingMsg{s, err}
	}
}

// cycle is the value after cur in vals, the first after the last or for an unknown one.
func cycle[T comparable](vals []T, cur T) T {
	for i, v := range vals {
		if v == cur {
			return vals[(i+1)%len(vals)]
		}
	}
	return vals[0]
}

// settings lists the Settings screen's rows in the groups every host shows (Playback,
// Listening, Storage, App), every value the engine's.
func (m *Model) settings() []setting {
	eq, _ := engine.EQ()
	s := []setting{
		{label: "Audio quality", group: "Playback", value: func() string {
			return i18n.T([]string{"Normal (MP3 128)", "High (MP3 320)", "HiFi (FLAC)"}[engine.Quality()])
		}, change: func() tea.Cmd {
			next := (engine.Quality() + 1) % 3
			engine.SetQuality(next)
			if engine.Quality() < next { // the plan stops below it: start over
				engine.SetQuality(0)
			}
			return nil
		}},
		{label: "Crossfade", value: func() string {
			if ms := engine.CrossfadeMS(); ms > 0 {
				return i18n.Tf("%d s", ms/1000)
			}
			return i18n.T("off")
		}, change: func() tea.Cmd {
			engine.SetCrossfadeMS(cycle([]int{0, 3000, 6000, 12000}, engine.CrossfadeMS()))
			return nil
		}},
		{label: "Gapless", value: func() string { return boolLabel(engine.Gapless()) }, change: func() tea.Cmd {
			engine.SetGapless(!engine.Gapless())
			return nil
		}},
		{label: "ReplayGain", line: "setReplayGainLine", value: func() string { return boolLabel(engine.ReplayGain()) }, change: func() tea.Cmd {
			engine.SetReplayGain(!engine.ReplayGain())
			return nil
		}},
		{label: "Equalizer", value: func() string { return boolLabel(eq.Enabled) }, change: func() tea.Cmd {
			engine.SetEQJSON(fmt.Sprintf(`{"enabled":%t}`, !eq.Enabled))
			return nil
		}},
		{label: "EQ preset", value: func() string { return engine.EQPresetLabel(eq.Preset) }, change: func() tea.Cmd {
			if len(eq.Presets) > 0 { // a "custom" state restarts the cycle
				engine.SetEQJSON(fmt.Sprintf(`{"preset":%q}`, cycle(eq.Presets, eq.Preset)))
			}
			return nil
		}},
		{label: "Mono downmix", value: func() string { return boolLabel(eq.Mono) }, change: func() tea.Cmd {
			engine.SetEQJSON(fmt.Sprintf(`{"mono":%t}`, !eq.Mono))
			return nil
		}},
		{label: "Exclusive mode", hidden: runtime.GOOS != "windows", value: func() string { on, _ := engine.Exclusive(); return boolLabel(on) }, change: func() tea.Cmd {
			on, _ := engine.Exclusive() // WASAPI exclusive: Windows only
			engine.SetExclusive(!on)
			return nil
		}},
		{label: "Episode speed", value: func() string { return fmt.Sprintf("%gx", engine.PlaybackSpeed()) }, change: func() tea.Cmd {
			engine.SetPlaybackSpeed(cycle(engine.Choices("speed"), engine.PlaybackSpeed()))
			return nil
		}},
		{label: "Autoplay", line: "setAutoplayLine", value: func() string { return boolLabel(engine.Autoplay()) }, change: func() tea.Cmd {
			engine.SetAutoplay(!engine.Autoplay())
			return nil
		}},
		{label: "After a track from search", value: func() string {
			return i18n.T(afterSearchLabels[engine.AfterSearch()])
		}, change: func() tea.Cmd {
			engine.SetAfterSearch(cycle([]string{engine.AfterSearchResults, engine.AfterSearchNone, engine.AfterSearchRadio}, engine.AfterSearch()))
			return nil
		}},
		{label: "Other lyrics source", line: "lyricsOtherLine", value: func() string { return boolLabel(engine.LyricsOther()) }, change: func() tea.Cmd {
			engine.SetLyricsOther(!engine.LyricsOther())
			return nil
		}},
		{label: "Output device", value: func() string { return "" }, change: func() tea.Cmd {
			m.loading = true
			m.status = i18n.T("Loading…")
			return m.navCmd(m.devicesCmd())
		}},
	}
	s = append(s, m.listeningSettings()...)
	s = append(s,
		setting{label: "Hide AI-generated music from search results", value: func() string {
			if m.aiFilter == nil {
				return ""
			}
			return boolLabel(*m.aiFilter)
		}, change: func() tea.Cmd {
			if m.aiFilter == nil { // the read after sign-in failed: read it again
				return func() tea.Msg {
					on, err := engine.AIFilter()
					return aiFilterMsg{on, err}
				}
			}
			on := !*m.aiFilter
			return func() tea.Msg { return aiFilterMsg{on, engine.SetAIFilter(on)} }
		}},
	)
	if ex, err := engine.Explicit(); err == nil && ex.CanEdit && len(ex.Available) > 0 {
		s = append(s, setting{label: "Explicit content", value: func() string { return i18n.T(explicitLabels[ex.Level]) }, change: func() tea.Cmd {
			next := cycle(ex.Available, ex.Level)
			return settingCmd(func() (string, error) { return "", engine.SetExplicitLevel(next) })
		}})
	}
	s = append(s,
		setting{label: "Clear search history", value: func() string { return "" }, change: func() tea.Cmd {
			return settingCmd(func() (string, error) { return i18n.T("Cleared."), engine.ClearSearchHistory() })
		}},
		setting{label: "Export history", group: "Storage", value: func() string { return "" }, change: func() tea.Cmd {
			return settingCmd(func() (string, error) {
				path, err := engine.ExportHistory()
				return i18n.Tf("Saved to %s", path), err
			})
		}},
		setting{label: "Offline mode", line: "setOfflineLine", value: func() string { return boolLabel(engine.OfflineMode()) }, change: func() tea.Cmd {
			engine.SetOfflineMode(!engine.OfflineMode())
			return nil
		}},
		setting{label: "Keep my newest liked tracks offline", line: "setSmartLine", value: func() string {
			if n, _ := engine.SmartDownloads(); n > 0 {
				return i18n.Tn("%d track", "%d tracks", n)
			}
			return i18n.T("Off")
		}, change: func() tea.Cmd {
			n, _ := engine.SmartDownloads()
			engine.SetSmartDownloads(cycle(engine.SmartDownloadCounts, n), false)
			return nil
		}},
		setting{label: "Download folder", value: engine.DownloadDir, change: func() tea.Cmd {
			m.plPrompt, m.plReturn = plDownloadDir, screenSettings
			m.search.SetValue(engine.DownloadDir())
			m.search.CursorEnd()
			m.search.Focus()
			m.screen = screenPlaylistPrompt
			return nil
		}},
		setting{label: "Stream cache", value: func() string {
			if mb := config.LoadMedia().MediaCacheMB; mb > 0 {
				return i18n.Tf("%d GB", mb>>10)
			}
			return i18n.T("off")
		}, change: func() tea.Cmd {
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
		setting{label: "Remove unplayed tracks after", value: func() string {
			if d := engine.MediaCacheMaxAgeDays(); d > 0 {
				return i18n.Tf("%d days", d)
			}
			return i18n.T("Any age")
		}, change: func() tea.Cmd {
			// any age → 7 → 30 → 90 days → any age, applied at once.
			return settingCmd(func() (string, error) {
				return "", engine.Caches().SetMaxAgeDays(cycle(cacheAgesDays, engine.MediaCacheMaxAgeDays()))
			})
		}},
		setting{label: "Cache folder", value: func() string { return config.LoadMedia().MediaCacheDir }, change: func() tea.Cmd {
			m.plPrompt, m.plReturn = plCacheDir, screenSettings
			m.search.SetValue(config.LoadMedia().MediaCacheDir)
			m.search.CursorEnd()
			m.search.Focus()
			m.screen = screenPlaylistPrompt
			return nil
		}},
		setting{label: "Offline storage", value: offlineSummary, change: func() tea.Cmd {
			return m.navCmd(offlineStorageCmd())
		}},
		setting{label: "Clear cache", value: func() string { return "" }, change: func() tea.Cmd {
			return settingCmd(func() (string, error) { return i18n.T("Cleared."), engine.ClearCache(false) })
		}},
		setting{label: "Theme", group: "App", value: func() string { return palettes[m.theme].name }, change: func() tea.Cmd {
			m.cycleTheme()
			return nil
		}},
		setting{label: "Language", value: currentLanguageName, change: func() tea.Cmd {
			m.cycleLanguage()
			return nil
		}},
		setting{label: "Screen reader mode", value: func() string { return boolLabel(m.sr) }, change: m.toggleScreenReader},
		setting{label: "About", value: func() string { return "" }, change: func() tea.Cmd {
			m.toggleScreen(screenCredits)
			return nil
		}},
		setting{label: "Switch account", value: func() string { return m.acct.Name }, change: func() tea.Cmd {
			m.plPrompt, m.plReturn = plSwitchAccount, screenSettings
			m.search.SetValue("")
			m.search.EchoMode = textinput.EchoPassword // a credential: never shown as typed
			m.search.Focus()
			m.screen = screenPlaylistPrompt
			m.status = ""
			return nil
		}},
		setting{label: "Who's listening?", hidden: len(m.profiles) < 2, value: func() string {
			for _, p := range m.profiles {
				if p.Current {
					return p.Name
				}
			}
			return ""
		}, change: func() tea.Cmd {
			return func() tea.Msg { return pickProfileMsg{} }
		}},
		setting{label: "Sign out device", value: func() string { return "" }, change: func() tea.Cmd {
			m.signOutConfirm = true
			return nil
		}},
	)
	return slices.DeleteFunc(s, func(x setting) bool { return x.hidden })
}

// signOutQuestion asks before the saved ARL goes; on Windows the desktop app reads the
// same file, so it says that app is signed out too.
func signOutQuestion() string {
	if runtime.GOOS == "windows" {
		return i18n.T("Sign out? The Windows app signs out too. (y/n)")
	}
	return i18n.T("Sign out? (y/n)")
}

// promptLabel names the text prompt open (screenPlaylistPrompt), one label per kind.
func (m *Model) promptLabel() string {
	switch m.plPrompt {
	case plRename:
		return i18n.T("Rename playlist")
	case plFilter:
		return i18n.T("Filter")
	case plScrobble:
		return i18n.T("User token")
	case plDownloadDir:
		return i18n.T("Download folder")
	case plCacheDir:
		return i18n.T("Cache folder")
	case plSwitchAccount:
		return i18n.T("Paste your Deezer ARL")
	case plJoinGroup:
		return i18n.T("A group's link")
	case plDescribe:
		return i18n.T("Description")
	case plSaveQueue:
		return i18n.T("Save queue as playlist")
	case plImportCSV:
		return i18n.T("Import playlist")
	}
	return i18n.T("New playlist")
}

// leaveQuestion asks before leaving a Music Together group.
func leaveQuestion(g deezer.Group) string {
	return g.Name + ": " + i18n.T("Leave the group") + " (y/n)"
}

// clearQuestion asks before Clear queue empties what follows the playing track.
func clearQuestion() string {
	return i18n.T("Clear queue?") + " " + i18n.T("This will clear all upcoming tracks from your queue.") + " (y/n)"
}

// signOut deletes the saved ARL and quits; a failure stays on screen.
func (m *Model) signOut() tea.Cmd {
	if err := DeleteARL(); err != nil {
		m.status = i18n.Tf("Error: %s", err.Error())
		return nil
	}
	m.signedOut = true
	DeleteResume()
	engine.Logout()
	return tea.Quit
}

// SignedOut reports whether the program ended by signing out.
func (m *Model) SignedOut() bool { return m.signedOut }

// showSettings lists the settings with their current values under their groups' headings,
// the cursor on list row i (the first setting when i is a heading).
func (m *Model) showSettings(i int) {
	var items []list.Item
	for n, s := range m.settings() {
		if s.group != "" {
			items = append(items, sectionRow(i18n.T(s.group)))
		}
		items = append(items, row{kind: rowSetting, title: i18n.T(s.label), right: s.value(), setting: n, text: s.line})
	}
	m.setList(i18n.T("Settings"), items)
	for i < len(items)-1 && items[i].(row).kind == rowSection {
		i++
	}
	m.list.Select(i)
}

// settingLine is the engine's line on the selected setting, "" for none: its key is in the
// row, so a frame does not build every setting again.
func (m *Model) settingLine() string {
	if it, ok := m.list.SelectedItem().(row); ok && it.kind == rowSetting && it.text != "" {
		return engine.Text(it.text, "")
	}
	return ""
}
