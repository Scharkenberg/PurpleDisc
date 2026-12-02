package engine

import (
	"errors"

	"github.com/Scharkenberg/PurpleDisc/v4/internal/deezer"
	"github.com/Scharkenberg/PurpleDisc/v4/internal/history"
	"github.com/Scharkenberg/PurpleDisc/v4/internal/i18n"
)

// What an item can do, decided here for every host. A station (kind "live") plays and is a
// favorite; it has no lyrics, file, playlist row, track heart, play order, position or radio of
// its own. Every list the engine hands a host gives each row its kind ("track", "episode",
// "live"); a host plays, hearts and shares a row through that kind (the Item calls), a queue or
// history row through its place (the Row calls), the playing item through the Now calls, and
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
	return ""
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
	const live = "Not for a radio station"
	switch {
	case reason != ReasonLive:
		return ""
	case locale == "":
		return i18n.T(live)
	}
	return i18n.TIn(locale, live)
}

// ---- the playing item ----

// NowCapabilities is what the playing item can do (Capabilities of its kind).
func NowCapabilities() []string { return Capabilities(playingKind()) }

// NowRefusal is the playing item's reason to refuse action, "" when it allows it.
func NowRefusal(action string) string { return Refusal(playingKind(), action) }

// ---- an item, by the kind its list gave it ----

// KindOf is the kind of a track row the engine handed out: "live" a station, else "track".
func KindOf(t deezer.Track) string { return rowKind(t) }

func rowKind(t deezer.Track) string {
	if t.Live {
		return "live"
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

// ItemFavorite is the heart of an item: a track's like, a station's, album's, artist's,
// playlist's or podcast's favorite. 1 yes, 0 no, -1 unknown.
func ItemFavorite(kind, id string) int {
	switch favoritesKind(kind) {
	case "track":
		return favorite("track:" + id)
	case "livestream":
		if stationFavorite(id) {
			return 1
		}
		return 0
	}
	return IsFavorite(kind, id)
}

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

// ---- a queue or history row, by its place ----

// Lists a Row call names.
const (
	ListQueue   = "queue"
	ListHistory = "history"
)

var errNoRow = errors.New("no such row: the list changed")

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
	case ListHistory:
		st := historyStore()
		if st == nil || index < 0 {
			return "", "", 0, false
		}
		es, err := st.Recent(index + 1)
		if err != nil || index >= len(es) || es[index].TrackID != id {
			return "", "", 0, false
		}
		e := es[index]
		kind := e.Kind
		if kind == "" {
			kind = history.KindTrack
		}
		return kind, e.TrackID, e.DurationMS, true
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

// RowPlay plays list's row at index as what it is: the queue's from its place in the queue,
// the history's as an item of its kind.
func RowPlay(list string, index int, id string) PlayResult {
	kind, rid, dur, ok := row(list, index, id)
	switch {
	case !ok:
		return PlayFailed
	case list == ListQueue:
		return startResult(engineQueueJump(index))
	}
	return PlayItem(kind, rid, dur)
}

// RowFavorite is the heart of list's row at index: 1 yes, 0 no, -1 unknown or no such row.
func RowFavorite(list string, index int, id string) int {
	kind, rid, _, ok := row(list, index, id)
	if !ok {
		return -1
	}
	return ItemFavorite(kind, rid)
}

// RowSetFavorite hearts list's row at index (on) or undoes it.
func RowSetFavorite(list string, index int, id string, on bool) error {
	kind, rid, _, ok := row(list, index, id)
	if !ok {
		return errNoRow
	}
	return SetItemFavorite(kind, rid, on)
}

// RowShareURL is the deezer.com link of list's row at index, "" for no such row.
func RowShareURL(list string, index int, id string) string {
	kind, rid, _, ok := row(list, index, id)
	if !ok {
		return ""
	}
	return ItemShareURL(kind, rid)
}

// HeartKey is the favorites key an item's heart likes: its own (ItemKey), and for the playing
// station the song it plays now as a Deezer track ("track:<id>"); "" for a station whose song
// is not known, or that is not playing. A station's own favorite is on its page or menu.
func HeartKey(kind, id string) string {
	if kind != "live" {
		return ItemKey(kind, id)
	}
	if t, ok := NowPlaying(); ok && t.Live && t.ID == id && t.SongID != "" {
		return "track:" + t.SongID
	}
	return ""
}
