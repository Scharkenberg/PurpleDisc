package engine

// Playback settings kept for every host in playback.json (shared with the TUI):
// quality, gapless, crossfade, loudness normalization and single-device playback.
// Applied when the player is made and at each login; every setter saves them.

import (
	"sync/atomic"

	"github.com/Scharkenberg/PurpleDisc/v4/internal/audio"
	"github.com/Scharkenberg/PurpleDisc/v4/internal/config"
	"github.com/Scharkenberg/PurpleDisc/v4/internal/deezer"
	pdlog "github.com/Scharkenberg/PurpleDisc/v4/internal/log"
	"github.com/Scharkenberg/PurpleDisc/v4/internal/queue"
)

// quality is the stream quality (0..2), kept also before a login.
var quality atomic.Int32

// applyPlayback applies playback.json, when it exists, to p and c (either may be nil).
// The client always gets the quality in force; the player always gets the account's
// target loudness, which is then saved when playback.json exists and holds another.
func applyPlayback(p *audio.Player, c *deezer.Client) {
	pb, ok := config.LoadPlayback()
	if ok {
		quality.Store(int32(clampQuality(pb.Quality)))
		playAlongside.Store(pb.PlayAlongside)
		afterSearch.Store(normalAfterSearch(pb.AfterSearch))
		noAutoplay.Store(pb.NoAutoplay)
		if p != nil {
			if pb.Volume != nil {
				p.SetVolume(*pb.Volume)
			}
			p.SetGapless(pb.Gapless)
			p.SetCrossfadeMS(pb.CrossfadeMS)
			p.SetReplayGain(pb.ReplayGain)
			p.SetReplayGainTarget(pb.GainTarget)
			_ = p.SetExclusive(pb.Exclusive)
		}
	}
	if c != nil {
		c.SetQuality(Quality())
		if q := c.Quality(); q != Quality() {
			quality.Store(int32(q))
			savePlayback(func(pb *config.Playback) { pb.Quality = q })
		}
		target := c.GainTarget()
		withPlayer(func(p *audio.Player) { p.SetReplayGainTarget(target) })
		if ok && pb.GainTarget != target {
			savePlayback(func(pb *config.Playback) { pb.GainTarget = target })
		}
	}
}

func clampQuality(q int) int { return min(max(q, deezer.QualityNormal), deezer.QualityLossless) }

// savePlayback saves playback.json with edit applied.
func savePlayback(edit func(*config.Playback)) {
	current := func() config.Playback {
		pb := config.Playback{Quality: Quality(), Gapless: true, PlayAlongside: playAlongside.Load(), AfterSearch: storedAfterSearch(AfterSearch())}
		if p := Player(); p != nil {
			pb.Gapless, pb.CrossfadeMS, pb.ReplayGain, pb.GainTarget = p.Gapless(), p.CrossfadeMS(), p.ReplayGain(), p.ReplayGainTarget()
		}
		return pb
	}
	if err := config.UpdatePlayback(current, edit); err != nil {
		pdlog.Warn("playback.json: %v", err)
	}
}

// SetQuality sets and saves the stream quality: 0 MP3 128, 1 MP3 320, 2 FLAC, capped
// at the signed-in account's plan (MP3 where the track has no FLAC).
func SetQuality(q int) {
	q = clampQuality(q)
	if c := Client(); c != nil {
		c.SetQuality(q)
		q = c.Quality()
	}
	quality.Store(int32(q))
	savePlayback(func(pb *config.Playback) { pb.Quality = q })
}

// Quality returns the stream quality (0..2).
func Quality() int { return int(quality.Load()) }

// What follows a track played from search results (AfterSearch).
const (
	AfterSearchResults = "results" // the results after it, in their order (the default)
	AfterSearchNone    = "none"    // nothing: playback stops after it
	AfterSearchRadio   = "radio"   // the track's song radio, the track first
)

var afterSearch atomic.Value // string, one of the AfterSearch values

func normalAfterSearch(s string) string {
	switch s {
	case AfterSearchNone, AfterSearchRadio:
		return s
	}
	return AfterSearchResults
}

// storedAfterSearch leaves the default out of playback.json.
func storedAfterSearch(s string) string {
	if s == AfterSearchResults {
		return ""
	}
	return s
}

// AfterSearch returns what follows a track played from search results: AfterSearchResults
// (also before Init), AfterSearchNone or AfterSearchRadio.
func AfterSearch() string {
	s, _ := afterSearch.Load().(string)
	return normalAfterSearch(s)
}

// SetAfterSearch sets what follows a track played from search results and saves it; an
// unknown value is the default.
func SetAfterSearch(mode string) {
	mode = normalAfterSearch(mode)
	afterSearch.Store(mode)
	savePlayback(func(pb *config.Playback) { pb.AfterSearch = storedAfterSearch(mode) })
}

// noAutoplay is Autoplay switched off.
var noAutoplay atomic.Bool

// Autoplay reports whether the last track's mix follows the end of a queue (on by default).
func Autoplay() bool { return !noAutoplay.Load() }

// SetAutoplay turns Autoplay on or off and saves it.
func SetAutoplay(on bool) {
	noAutoplay.Store(!on)
	savePlayback(func(pb *config.Playback) { pb.NoAutoplay = !on })
}

// SearchPick shapes the play of row index of a search's n tracks: the rows from..to (to
// excluded) to play, starting at index. With radio the host plays the track under its mix's
// listen context ("track_mix_contextual", the track's id), which the engine tops up behind
// it (radioTopUp); otherwise under the search's.
func SearchPick(index, n int) (from, to int, radio bool) {
	return queue.SearchPick(AfterSearch(), index, n)
}

// SetGapless turns gapless playback on or off and saves it.
func SetGapless(on bool) {
	withPlayer(func(p *audio.Player) { p.SetGapless(on) })
	savePlayback(func(pb *config.Playback) { pb.Gapless = on })
}

// Gapless reports whether gapless playback is on (true before Init).
func Gapless() bool {
	p := Player()
	return p == nil || p.Gapless()
}

// SetCrossfadeMS sets the crossfade length (0 = off) and saves it.
func SetCrossfadeMS(ms int) {
	withPlayer(func(p *audio.Player) { p.SetCrossfadeMS(ms) })
	savePlayback(func(pb *config.Playback) { pb.CrossfadeMS = ms })
}

// CrossfadeMS returns the crossfade length (0 before Init).
func CrossfadeMS() int {
	v := 0
	withPlayer(func(p *audio.Player) { v = p.CrossfadeMS() })
	return v
}

// SetExclusive turns exclusive mode on or off (Windows: the output device in WASAPI exclusive
// mode) and saves it.
func SetExclusive(on bool) {
	withPlayer(func(p *audio.Player) {
		if err := p.SetExclusive(on); err != nil {
			pdlog.Warn("exclusive mode: %v", err)
		}
	})
	savePlayback(func(pb *config.Playback) { pb.Exclusive = on })
}

// Exclusive reports whether exclusive mode is on and, while it is, whether the open device
// runs shared because Windows refused it (in use by another app, or not allowed).
func Exclusive() (on, shared bool) {
	asked := false
	withPlayer(func(p *audio.Player) {
		asked = true
		on, shared = p.Exclusive()
	})
	if !asked {
		pb, _ := config.LoadPlayback()
		on = pb.Exclusive
	}
	return on, shared
}

// SetReplayGain turns loudness normalization on or off and saves it.
func SetReplayGain(on bool) {
	withPlayer(func(p *audio.Player) { p.SetReplayGain(on) })
	savePlayback(func(pb *config.Playback) { pb.ReplayGain = on })
}

// ReplayGain reports whether loudness normalization is on.
func ReplayGain() bool {
	p := Player()
	return p != nil && p.ReplayGain()
}

// SetAdsDisabled turns a free account's play reporting (Deezer's ads) off or on, and saves it.
func SetAdsDisabled(off bool) error {
	if c := Client(); c != nil {
		c.SetAdsDisabled(off)
	}
	return config.SaveAdsDisabled(off)
}

// AdsDisabled reports whether a free account's play reporting is off.
func AdsDisabled() bool {
	if c := Client(); c != nil {
		return c.AdsDisabled()
	}
	return config.LoadAdsDisabled()
}
