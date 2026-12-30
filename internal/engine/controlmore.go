package engine

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/Scharkenberg/PurpleDisc/v4/internal/audio"
	"github.com/Scharkenberg/PurpleDisc/v4/internal/bridge"
	"github.com/Scharkenberg/PurpleDisc/v4/internal/control"
	"github.com/Scharkenberg/PurpleDisc/v4/internal/deezer"
	"github.com/Scharkenberg/PurpleDisc/v4/internal/i18n"
)

// errEpisodeRouted refuses an episode while playback is on a Connect device.
var errEpisodeRouted = errors.New("episodes play on this device only; disconnect first")

// errNoPlayer: no audio output yet (the engine is starting, or no device).
var errNoPlayer = errors.New("the player is not ready")

// playErr is a play's error for a controller: a newer play taking over is no failure.
func playErr(err error) error {
	if errors.Is(err, errSuperseded) {
		return nil
	}
	return err
}

// formatText is a stream format's label ("FLAC · lossless", "MP3 · 320 kbps") in the
// engine's language.
func formatText(raw string) string {
	return strings.NewReplacer("lossless", i18n.T("lossless"), "kbps", i18n.T("kbps")).Replace(deezer.FormatLabel(raw))
}

// maxCrossfadeMS bounds a crossfade a controller sets.
const maxCrossfadeMS = audio.MaxCrossfadeMS

// engineMore is the control server's settings and track-menu callbacks.
func engineMore() control.More {
	return control.More{
		Settings:     engineSettings,
		SetSetting:   engineSetSetting,
		CheckSetting: engineCheckSetting,
		Find:         engineFind,
		Stations:     func() (any, error) { return FavoriteStations(), nil },
		Lyrics:       func(id string) (any, error) { return bridge.Lyrics(Lyrics(orPlaying(id))) },
		TrackAction:  engineTrackAction,
		SaveQueue:    SaveQueue,
		Problems:     func(locale string) any { return TrackProblems(locale) },
	}
}

// engineSettings is GET /settings.
func engineSettings() map[string]any {
	devs, _ := AudioDevices()
	list := make([]map[string]string, 0, len(devs))
	for _, d := range devs {
		list = append(list, map[string]string{"id": d.ID, "name": d.Name})
	}
	s := map[string]any{
		"crossfadeMs": CrossfadeMS(), "gapless": Gapless(), "normalize": ReplayGain(),
		"normalizeLine": Text("setReplayGainLine", ""),
		"autoplay":      Autoplay(), "autoplayLabel": Text("setAutoplay", ""), "autoplayLine": Text("setAutoplayLine", ""),
		"quality": Quality(), "device": CurrentAudioDevice(), "devices": list,
		"speed": PlaybackSpeed(), "private": Private(),
	}
	// The playing track's loudness and the player's volume, as its track details say them.
	withPlayer(func(p *audio.Player) {
		if st := p.State(); st == audio.Stopped || st == audio.Errored || routedRemote() != nil {
			return
		}
		var out bridge.TrackInfo
		addLoudness(&out, p.GainDB(), p.ReplayGainTarget(), p.ReplayGain(), true, p.Volume())
		s["loudnessLine"], s["volumeLine"] = out.LoudnessLine, out.VolumeLine
	})
	return s
}

// settingValue is one key of POST /settings read and checked, nothing changed.
type settingValue struct {
	b bool
	n float64
	s string
}

// engineCheckSetting checks one key of POST /settings; it changes nothing.
func engineCheckSetting(key string, raw json.RawMessage) error {
	_, err := parseSetting(key, raw)
	return err
}

func parseSetting(key string, raw json.RawMessage) (settingValue, error) {
	var v settingValue
	switch key {
	case "gapless", "normalize", "private", "autoplay":
		if json.Unmarshal(raw, &v.b) != nil {
			return v, errors.New("must be true or false")
		}
	case "crossfadeMs", "quality", "speed":
		if json.Unmarshal(raw, &v.n) != nil {
			return v, errors.New("must be a number")
		}
	case "device":
		if json.Unmarshal(raw, &v.s) != nil {
			return v, errors.New("must be a device id")
		}
	default:
		return v, errors.New("unknown setting")
	}
	switch key {
	case "crossfadeMs":
		if v.n < 0 || v.n > maxCrossfadeMS {
			return v, fmt.Errorf("must be 0 to %d", maxCrossfadeMS)
		}
	case "quality":
		if v.n != 0 && v.n != 1 && v.n != 2 {
			return v, errors.New("must be 0, 1 or 2")
		}
	case "speed":
		if v.n < 0.5 || v.n > 2 {
			return v, errors.New("must be 0.5 to 2")
		}
	case "device":
		if v.s != "" {
			devs, _ := AudioDevices()
			if !slices.ContainsFunc(devs, func(d audio.Device) bool { return d.ID == v.s }) {
				return v, errors.New("no such device")
			}
		}
	}
	return v, nil
}

// engineSetSetting is one key of POST /settings.
func engineSetSetting(key string, raw json.RawMessage) error {
	v, err := parseSetting(key, raw)
	if err != nil {
		return err
	}
	switch key {
	case "gapless":
		SetGapless(v.b)
	case "normalize":
		SetReplayGain(v.b)
	case "private":
		SetPrivate(v.b)
	case "autoplay":
		SetAutoplay(v.b)
	case "crossfadeMs":
		SetCrossfadeMS(int(v.n))
	case "quality":
		SetQuality(int(v.n))
	case "speed":
		SetPlaybackSpeed(v.n)
	case "device":
		return SetAudioDevice(v.s)
	}
	return nil
}

// engineFind is GET /find: podcasts, stations or the top result.
func engineFind(kind, q string) (any, error) {
	switch kind {
	case "podcasts":
		return bridge.Podcasts(SearchPodcasts(q))
	case "stations":
		return SearchStations(q, 25)
	default:
		return json.RawMessage(BestResultJSON(q)), nil
	}
}

// orPlaying is id, or the playing track's when id is "".
func orPlaying(id string) string {
	if id == "" {
		if t, ok := NowPlaying(); ok && !t.Live {
			return t.ID
		}
	}
	return id
}

// engineTrackAction runs a track-menu action for a controller.
func engineTrackAction(action, id, arg string) error {
	if id = orPlaying(id); id == "" {
		return errors.New("nothing is playing")
	}
	if refusedStation(id) {
		return errLive
	}
	switch action {
	case "dontRecommend":
		return SetRecommendationBan("track", id, true)
	case "report":
		return ReportTrack(id, arg)
	default:
		return AddToPlaylist(arg, id)
	}
}

// SaveQueue saves the queue's tracks (not its stations or episodes) as a new playlist and
// returns its id.
func SaveQueue(title string) (string, error) {
	queueMu.Lock()
	var ids []string
	for _, t := range engineQ.Tracks() {
		if !t.Live && !t.Episode {
			ids = append(ids, t.ID)
		}
	}
	queueMu.Unlock()
	if len(ids) == 0 {
		return "", errors.New("the queue has no tracks")
	}
	return CreatePlaylist(title, ids)
}
