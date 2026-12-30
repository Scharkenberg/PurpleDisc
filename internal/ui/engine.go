package ui

// The terminal app is a host of the engine (internal/engine), as every other app is: the
// engine plays, keeps the queue, the favorites, history and listens, tops a Flow or a mix up,
// serves the control API, the web remote and Connect. engineView is what the screens show of
// it, read on each tick and after each command. Podcast episodes are the one list the app
// keeps itself, as every host does: the engine plays one, the app goes on to the next.

import (
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/Scharkenberg/PurpleDisc/v4/internal/audio"
	"github.com/Scharkenberg/PurpleDisc/v4/internal/bridge"
	"github.com/Scharkenberg/PurpleDisc/v4/internal/deezer"
	"github.com/Scharkenberg/PurpleDisc/v4/internal/engine"
	"github.com/Scharkenberg/PurpleDisc/v4/internal/history"
	"github.com/Scharkenberg/PurpleDisc/v4/internal/i18n"
)

type engineView struct {
	state        audio.State
	posMS, durMS int64
	volume       float64
	format       string // "MP3 · 320 kbps"
	chip         string // "MP3": the engine's chip text
	preview      bool
	lastErr      string
	sleepOn      bool
	sleepEOT     bool
	sleepLeftMS  int64

	np    bridge.Track // what plays: a station's song, a routed device's track
	npOK  bool
	npVer int64

	queue    []deezer.Track
	index    int
	queueVer uint64
	read     bool // queue and favorites were read once
	repeat   string
	shuffle  bool

	favVer uint64
	favs   map[string]bool // "track:<id>", "album:<id>", "own:<id>", "livestream:<id>", ...

	device   string // the Connect device playback is routed to, "" local
	finished int
}

// refresh reads the engine. A track change (now-playing's id) returns the commands that
// follow it: the cover, the lyrics on their screen, the next episode's preload.
func (m *Model) refresh() tea.Cmd {
	v := &m.ev
	v.state = audio.State(engine.State())
	v.posMS, v.durMS, v.volume = engine.PositionMS(), engine.DurationMS(), engine.Volume()
	v.format, v.preview = engine.Format(), engine.IsPreview()
	v.chip = engine.FormatChip()
	v.device = engine.ConnectedDevice()
	v.finished = engine.FinishedCount()
	v.lastErr, v.sleepOn, v.sleepEOT, v.sleepLeftMS = "", false, false, 0
	if v.device == "" {
		v.lastErr = engine.LastError()
		v.sleepOn, v.sleepEOT, v.sleepLeftMS = engine.SleepActive(), engine.SleepEndOfTrack(), engine.SleepRemainingMS()
	}
	if qv := engine.QueueVersion(); qv != v.queueVer || !v.read {
		v.queue, v.index, v.queueVer = engine.QueueSnapshot()
	} else {
		v.index = engine.QueueIndex()
	}
	v.repeat, v.shuffle = engine.Repeat(), engine.Shuffle()
	if fv := engine.FavoritesVersion(); fv != v.favVer || !v.read {
		v.favVer = fv
		v.favs = map[string]bool{}
		for _, k := range engine.FavoriteKeys() {
			v.favs[k] = true
		}
	}
	v.read = true
	// The web remote, every few seconds: one started with the app, or a code a phone used up.
	if time.Since(m.remoteRead) > 3*time.Second {
		m.remoteRead = time.Now()
		m.readWebRemote()
	}
	prev := v.np.ID
	if nv := engine.NowPlayingVersion(); nv != v.npVer || !v.npOK {
		v.np, v.npOK = engine.NowPlaying()
		v.npVer = nv
	}
	// Something else plays now (the web remote, the control API, Connect, a queued
	// collection): the episodes are no longer what n, p and the end of a track follow.
	if m.episodeMode && v.npOK && v.np.ID != prev {
		if ep, ok := m.cur(); !ok || ep.ID != v.np.ID || engine.NowKind() != "episode" {
			m.episodeMode, m.episodes = false, nil
		}
	}
	var cmds []tea.Cmd
	if v.np.ID != prev && v.npOK {
		cmds = append(cmds, m.onTrackChanged())
	}
	if m.episodeMode && v.finished != m.epFinished {
		m.epFinished = v.finished
		cmds = append(cmds, m.nextEpisode(1))
	}
	return tea.Batch(cmds...)
}

// cur is the current item: the episode playing, else the engine queue's row.
func (m *Model) cur() (deezer.Track, bool) {
	if m.episodeMode {
		if m.epAt >= 0 && m.epAt < len(m.episodes) {
			return m.episodes[m.epAt], true
		}
		return deezer.Track{}, false
	}
	if v := &m.ev; v.index >= 0 && v.index < len(v.queue) {
		return v.queue[v.index], true
	}
	return deezer.Track{}, false
}

// liked is whether the account likes track id.
func (m *Model) liked(id string) bool { return m.ev.favs["track:"+id] }

// favorite is whether key ("album:<id>", "livestream:<id>", ...) is a favorite.
func (m *Model) favorite(key string) bool { return m.ev.favs[key] }

// own is whether the account owns playlist id.
func (m *Model) own(id string) bool { return m.ev.favs["own:"+id] }

// playList makes ts the engine queue at index and plays that row; ctx names the list for
// the listen log (and Flow or a mix for the radio that tops it up).
func (m *Model) playList(ts []deezer.Track, index int, ctxType, ctxID string) tea.Cmd {
	if index < 0 || index >= len(ts) {
		return nil
	}
	m.episodeMode, m.episodes = false, nil
	engine.SetListenContext(ctxType, ctxID)
	engine.QueueSetTracks(ts)
	engine.QueueSetIndex(index)
	m.ev.read = false
	return m.playTrack(ts[index], 0)
}

// playTrack plays t (the engine queue's current row), at seekMS when it is not 0.
func (m *Model) playTrack(t deezer.Track, seekMS int64) tea.Cmd {
	m.loading = true
	m.status = i18n.Tf("Loading: %s", t.Name)
	kind := engine.KindOf(t) // a queued station plays as a station
	if m.episodeMode {
		kind = "episode"
	}
	return func() tea.Msg {
		r := engine.PlayItem(kind, t.ID, t.DurationMS)
		if r == engine.PlayStarted && seekMS > 0 {
			engine.Seek(seekMS)
		}
		return playedMsg{name: t.Name, result: r}
	}
}

// playedMsg reports a play started off the update loop.
type playedMsg struct {
	name   string
	result engine.PlayResult
}

// playEpisodes plays the episodes of a show from index; the app goes on to the next one
// when the engine reports a finish.
func (m *Model) playEpisodes(es []deezer.Track, index int) tea.Cmd {
	if index < 0 || index >= len(es) {
		return nil
	}
	engine.QueueSetTracks(nil)
	m.ev.read = false
	m.episodeMode, m.episodes, m.epAt = true, es, index
	m.epFinished = engine.FinishedCount()
	return m.playTrack(es[index], 0)
}

// nextEpisode steps through the episodes; nothing past either end.
func (m *Model) nextEpisode(step int) tea.Cmd {
	at := m.epAt + step
	if at < 0 || at >= len(m.episodes) {
		return nil
	}
	m.epAt = at
	return m.playTrack(m.episodes[at], 0)
}

// next and prev step through the queue (the engine's, or the episodes); Previous restarts a
// track played for 3 s or more, as every app does (the engine's rule).
func (m *Model) next() tea.Cmd {
	if m.episodeMode {
		return m.nextEpisode(1)
	}
	return engineCmd(engine.Next)
}

func (m *Model) prev() tea.Cmd {
	if m.episodeMode {
		if m.ev.posMS >= 3000 {
			return engineCmd(func() { engine.Seek(0) })
		}
		return m.nextEpisode(-1)
	}
	return engineCmd(engine.Previous)
}

// engineCmd runs an engine call that can block (a fade, a routed device) off the update
// loop.
func engineCmd(fn func()) tea.Cmd {
	return func() tea.Msg {
		fn()
		return engineDoneMsg{}
	}
}

// queueEdit runs a queue edit: at once on this device, off the update loop while a Connect
// device plays (the edit is a request to it, which a lost device holds for seconds).
func queueEdit(fn func()) tea.Cmd {
	if engine.ConnectedDevice() == "" {
		fn()
		return nil
	}
	return engineCmd(fn)
}

// engineDoneMsg makes the screens read the engine again after a command.
type engineDoneMsg struct{}

// refusal is the engine's sentence for why the playing item refuses action, "" when it allows
// it.
func (m *Model) refusal(action string) string {
	return engine.RefusalText(engine.NowRefusal(action), i18n.Locale())
}

// tickDelay follows the engine's poll schedule. While playing: the time until the clock shows
// the next second or the bar fills its next cell, whichever is first, between 50 ms and 1 s
// (synced lyrics: up to the next line, at most 250 ms). A second while loading, routed or in
// episodes, else 5 s (a remote's change shows).
func (m *Model) tickDelay() time.Duration {
	clamp := func(ms, most int64) time.Duration {
		return time.Duration(min(most, max(50, ms))) * time.Millisecond
	}
	switch {
	case m.ev.state == audio.Playing && m.ev.device == "":
		pos := m.ev.posMS
		if m.screen == screenLyrics && m.lyrics != nil && m.lyrics.IsSynced() {
			if next := m.lyrics.Active(pos) + 1; next < len(m.lyrics.Synced) {
				return clamp(m.lyrics.Synced[next].TimeMS-pos, 250)
			}
			return 250 * time.Millisecond
		}
		wait := 1000 - pos%1000
		// The bar's steps as drawn: its cells, eighths of a cell in the framed bar.
		l := m.layout()
		steps := int64(l.barW)
		if l.framed {
			steps *= 8
		}
		if cell := m.ev.durMS / max(1, steps); l.barW >= 2 && cell > 0 {
			wait = min(wait, cell-pos%cell)
		}
		return clamp(wait+5, 1000) // a little past the change, not just before it
	case m.ev.state == audio.Loading: // the next song is starting: show it as it does
		return 250 * time.Millisecond
	case m.ev.device != "" && m.ev.state == audio.Playing:
		return time.Second
	case m.screen == screenWebRemote: // its pairing and clients are read on the tick
		return 5 * time.Second
	}
	return 0 // nothing moves: wait for the engine to report a change (waitChangeCmd)
}

// nowTrack is what plays, here or on the Connect device (the engine's now-playing), as a
// track; a station's carries what it plays now. ok is false when nothing plays.
func (m *Model) nowTrack() (deezer.Track, bool) {
	if !m.ev.npOK {
		return deezer.Track{}, false
	}
	np := m.ev.np
	t := deezer.Track{ID: np.ID, Name: np.Name, AlbumID: np.AlbumID, AlbumName: np.AlbumName,
		ArtworkURL: np.ArtworkURL, DurationMS: np.DurationMS, Explicit: np.Explicit, Live: np.Live}
	if np.ArtistLine != "" {
		t.Artists = []deezer.Artist{{ID: np.ArtistID, Name: np.ArtistLine}}
	}
	return t, true
}

// isPlaying reports that something is loaded: playing, paused or loading.
func (m *Model) isPlaying() bool {
	switch m.ev.state {
	case audio.Playing, audio.Paused, audio.Loading:
		return m.ev.npOK
	}
	return false
}

// queueTracks and queueIndex are the list the queue view shows: the episodes playing, else
// the engine queue.
func (m *Model) queueTracks() []deezer.Track {
	if m.episodeMode {
		return m.episodes
	}
	return m.ev.queue
}

func (m *Model) queueIndex() int {
	if m.episodeMode {
		return m.epAt
	}
	return m.ev.index
}

// liveNow is what the playing station plays now: the song's title and artist (empty until it
// says) and the station's name; ok is false when no station plays.
func (m *Model) liveNow() (title, artist, station string, ok bool) {
	np := m.ev.np
	if !m.ev.npOK || !np.Live {
		return "", "", "", false
	}
	if np.Name == np.Station {
		return "", "", np.Station, true
	}
	return np.Name, np.ArtistLine, np.Station, true
}

// recentMsg is the latest plays the idle panel lists.
type recentMsg struct{ entries []history.Entry }

// recentCmd reads the latest plays, after a sign-in and each new track.
func recentCmd() tea.Cmd {
	return func() tea.Msg {
		es, _ := engine.HistoryRecent(20)
		return recentMsg{entries: es}
	}
}
