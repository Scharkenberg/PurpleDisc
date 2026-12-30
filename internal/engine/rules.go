package engine

import (
	"errors"
	"strings"

	"github.com/Scharkenberg/PurpleDisc/v4/internal/deezer"
	"github.com/Scharkenberg/PurpleDisc/v4/internal/history"
	"github.com/Scharkenberg/PurpleDisc/v4/internal/i18n"
)

// What an item can do, decided here for every host. A station (kind "live") plays and is a
// favorite; it has no lyrics, file, playlist row, track heart, play order, position or radio of
// its own. Every list the engine hands a host gives each row its kind ("track", "episode",
// "live"); a host plays, hearts and shares a row through that kind (the Item calls), a queue
// row through its place (the Row calls), the playing item through the Now calls, and
// shows RefusalText for a refusal. The engine's own calls refuse the same.

// Actions an item may be refused.
const (
	ActLyrics   = "lyrics"
	ActDownload = "download"
	ActOffline  = "offline"
	ActPlaylist = "playlist"
	ActLike     = "like" // a track's heart ("track:<id>"); a station's is its favorite
	ActShuffle  = "shuffle"
	ActRepeat   = "repeat"
	ActSeek     = "seek"
	ActRadio    = "radio"
	ActQueue    = "queue" // play next, add to queue
)

// ReasonLive is the reason every action a station cannot take is refused.
const ReasonLive = "live"

// ReasonOffer is lyrics refused because the account's offer has none (deezer.ErrOffer).
const ReasonOffer = "offer"

// ReasonEpisode is the reason a podcast episode refuses what only a song can take: a like, a
// playlist, a download, offline, radio (each would send the episode's id to a track call).
const ReasonEpisode = "episode"

// errLive is an engine call refused for a station.
var errLive = errors.New("not for a radio station")

var liveRefuses = map[string]bool{
	ActLyrics: true, ActDownload: true, ActOffline: true, ActPlaylist: true, ActLike: true,
	ActShuffle: true, ActRepeat: true, ActSeek: true, ActRadio: true, ActQueue: true,
}

// Refusal is the reason an item of kind ("live" a station, "track", "episode", "album", ...)
// refuses action, "" when it allows it.
func Refusal(kind, action string) string {
	if kind == "live" && liveRefuses[action] {
		return ReasonLive
	}
	if kind == "episode" && episodeRefuses[action] {
		return ReasonEpisode
	}
	return ""
}

var episodeRefuses = map[string]bool{
	ActLike: true, ActPlaylist: true, ActDownload: true, ActOffline: true, ActRadio: true,
}

// Capabilities is what an item of kind can do of the actions above, in their order.
func Capabilities(kind string) []string {
	out := []string{}
	for _, a := range []string{ActLyrics, ActDownload, ActOffline, ActPlaylist, ActLike, ActShuffle, ActRepeat, ActSeek, ActRadio, ActQueue} {
		if Refusal(kind, a) == "" {
			out = append(out, a)
		}
	}
	return out
}

// NowKind is the playing item's kind: "live" while a station plays (here or on the routed
// device), "episode", else "track"; before any play, the kind of the queue's current row.
func NowKind() string { return playingKind() }

func playingKind() string {
	if t, ok := NowPlaying(); ok && t.Live {
		return "live"
	}
	if _, kind := currentTrackSnapshot(); kind != "" {
		return kind
	}
	// Nothing started yet: the queue's current row, the one a play starts.
	queueMu.Lock()
	t, ok := engineQ.Current()
	queueMu.Unlock()
	if ok {
		return rowKind(t)
	}
	return "track"
}

// refusedNow reports that the playing item refuses action.
func refusedNow(action string) bool { return Refusal(playingKind(), action) != "" }

// refusedStation reports that id is a station's and no track's the engine holds: a call that
// takes a track id refuses it.
func refusedStation(id string) bool {
	if _, ok := seenStation(id); !ok {
		return false
	}
	if cur, kind := currentTrackSnapshot(); cur.ID == id && kind != history.KindLive {
		return false
	}
	queueMu.Lock()
	defer queueMu.Unlock()
	for _, t := range engineQ.Tracks() {
		if t.ID == id && !t.Live {
			return false
		}
	}
	return true
}

// RefusalText is reason in the language of locale ("fr", "zh-Hans"; "" the engine's current
// language, English by default): the one sentence every host shows when it refuses an action.
func RefusalText(reason, locale string) string {
	text := map[string]string{ReasonLive: "Not for a radio station", ReasonEpisode: "Not for a podcast episode",
		ReasonOffer: "Lyrics are part of Deezer Premium."}[reason]
	switch {
	case text == "":
		return ""
	case locale == "":
		return i18n.T(text)
	}
	return i18n.TIn(locale, text)
}

// texts are the sentences hosts take from the engine by key (Text), so each says them alike in
// every language without a catalog of its own.
var texts = map[string]string{
	"lyricsNone":       "No lyrics for this track",
	"errornone":        "Not available right now",
	"recapOpenWeb":     "Open on deezer.com",
	"recapPause":       "Pause",
	"recapPlay":        "Play",
	"recapMute":        "Mute",
	"recapUnmute":      "Unmute",
	"recapShare":       "Share",
	"recapCopyLink":    "Copy link",
	"recapNext":        "Next",
	"recapPrevious":    "Previous",
	"recapClose":       "Close",
	"recapLinkCopied":  "Link copied",
	"recapShowAll":     "Show all",
	"recapChannel":     "The year on Deezer",
	"recapsTitle":      "My Deezer recaps",
	"recapYear":        "My Deezer Year",
	"recapYearLine":    "Dive into your highlight reel",
	"recapChannelLine": "The playlists, albums and podcasts that marked the year",
	"errornetwork":     "No internet connection",
	"erroroffline":     "Offline mode is on.",
	"errorserver":      "Deezer did not answer. Try again.",
	"errorsignin":      "Sign in to Deezer first.",
	"errornoaudio":     "No audio output device was found.",
	"lyricsOffer":      "Lyrics are part of Deezer Premium.",
	"lyricsOfferHint":  "Or turn on Other lyrics source in Settings.",
	"lyricsSource":     "Lyrics from LRCLIB",
	"lyricsOther":      "Other lyrics source",
	"lyricsOtherLine":  "Used when Deezer has none. Sends track details to lrclib.net.",
	// Settings, one short line each, for every host.
	"noFavorite":        "This playlist can't be added to favorites.",
	"setReportOff":      "Don't report my plays",
	"setReportOffLine":  "Artists aren't paid for these plays. Breaks Deezer's terms.",
	"setPrivateLine":    "No history, no reported plays, no scrobbles.",
	"setSmartLine":      "New likes stay offline; the oldest make room.",
	"setSingleLine":     "Only one player on your account plays at a time.",
	"setLastfmLine":     "Connect Last.fm in your Deezer account settings.",
	"setOfflineLine":    "Play only what's on this device.",
	"setReplayGainLine": "Turns tracks louder than the target down to it; never makes a quiet one louder.",
	"setAutoplay":       "Autoplay",
	"setAutoplayLine":   "When your music ends, similar songs keep playing",
	// Pairing with a Connect device that requires it, and the switch that makes this one do so.
	"pairAsk":        "The other device requires pairing. Choose “Pair a device” in its settings and type the 6-digit code it shows.",
	"pairWrong":      "Wrong or expired code",
	"pair":           "Pair",
	"setPairing":     "Require pairing",
	"setPairingLine": "Other devices need a code before they can control this one. While this is off, anyone on your network who knows your Deezer user ID can.",
	// The code this device shows for another one (PairingHost).
	"pairDevice": "Pair a device",
	"pairHost":   "Type this code on the other device. It pairs one device and is good for 5 minutes.",
	"pairOff":    "Other devices can't reach this one. Turn on Connect, the web remote or the control API for your network first.",
	"pairNoCode": "Couldn't make a code. Try again.",
	"pairList":   "Paired now:",
	"pairForget": "Forget paired devices",
	// The list tools' commands, for the hosts that take their words from the engine.
	"importPlaylist": "Import playlist",
	"cleanUp":        "Clean up",
	"exportHistory":  "Export history",
	"saved":          "Saved",
	"updateFailed":   "Couldn't check for updates",
}

// Text is the engine's sentence for key in the language of locale ("" the engine's current
// language), "" for an unknown key. "eq.<preset>" is an equalizer preset's name.
func Text(key, locale string) string {
	text := texts[key]
	if name, ok := strings.CutPrefix(key, "eq."); ok {
		text = eqPresetLabels[name]
		if name == "custom" {
			text = "Custom"
		}
	}
	switch {
	case text == "":
		return ""
	case locale == "":
		return i18n.T(text)
	}
	return i18n.TIn(locale, text)
}

// ---- the playing item ----

// NowRefusal is the playing item's reason to refuse action, "" when it allows it.
func NowRefusal(action string) string { return Refusal(playingKind(), action) }

// ---- an item, by the kind its list gave it ----

// KindOf is the kind of a track row the engine handed out: "live" a station, else "track".
func KindOf(t deezer.Track) string { return rowKind(t) }

func rowKind(t deezer.Track) string {
	switch {
	case t.Live:
		return "live"
	case t.Episode:
		return "episode"
	}
	return "track"
}

// favoritesKind is the favorites set's kind for a row's: a station is a "livestream".
func favoritesKind(kind string) string {
	switch kind {
	case "live":
		return "livestream"
	case "":
		return "track"
	}
	return kind
}

// ItemKey is an item's key in the favorites set (FavoriteKeys): "track:<id>" for a track's
// like, "livestream:<id>" for a station, "<kind>:<id>" for the rest.
func ItemKey(kind, id string) string { return favoritesKind(kind) + ":" + id }

// SetItemFavorite likes a track or makes anything else a favorite (on), or undoes it.
func SetItemFavorite(kind, id string, on bool) error {
	if k := favoritesKind(kind); k != "track" {
		return SetFavorite(k, id, on)
	}
	return SetTrackLiked(id, on)
}

// ItemShareURL is an item's deezer.com link.
func ItemShareURL(kind, id string) string { return deezer.ShareURL(favoritesKind(kind), id) }

// PlayItem plays an item as what it is: a station from the live edge, an episode, a track.
func PlayItem(kind, id string, durationMS int64) PlayResult {
	switch kind {
	case "live":
		return PlayStationRow(id)
	case "episode":
		return PlayEpisode(id, durationMS)
	}
	return Play(id, durationMS)
}

// ---- a queue row, by its place ----

// ListQueue is the list a Row call names; ListHistory names the history's rows for a filter
// (FilterRows), which play by their kind.
const (
	ListQueue   = "queue"
	ListHistory = "history"
)

// row is list's row at index as kind and id; id is the row the host shows there, and a row
// that is another by now (the list changed) is no row.
func row(list string, index int, id string) (kind, rowID string, durationMS int64, ok bool) {
	switch list {
	case ListQueue:
		queueMu.Lock()
		ts := engineQ.Tracks()
		var t deezer.Track
		if index >= 0 && index < len(ts) {
			t, ok = ts[index], true
		}
		queueMu.Unlock()
		if !ok || t.ID != id {
			return "", "", 0, false
		}
		return rowKind(t), t.ID, t.DurationMS, true
	}
	return "", "", 0, false
}

// RowCapabilities is what list's row at index (showing id) can do; nil for no such row.
func RowCapabilities(list string, index int, id string) []string {
	kind, _, _, ok := row(list, index, id)
	if !ok {
		return nil
	}
	return Capabilities(kind)
}

// RowPlay plays the queue's row at index from its place in the queue.
func RowPlay(list string, index int, id string) PlayResult {
	if _, _, _, ok := row(list, index, id); !ok {
		return PlayFailed
	}
	return startResult(engineQueueJump(index))
}

// HeartKey is the favorites key an item's heart likes: its own (ItemKey), and for the playing
// station the song it plays now as a Deezer track ("track:<id>"); "" for a station whose song
// is not known, or that is not playing. A station's own favorite is on its page or menu.
func HeartKey(kind, id string) string {
	if !CanFavorite(kind, id) {
		return ""
	}
	if kind != "live" {
		return ItemKey(kind, id)
	}
	if t, ok := NowPlaying(); ok && t.Live && t.ID == id && t.SongID != "" {
		return "track:" + t.SongID
	}
	return ""
}
