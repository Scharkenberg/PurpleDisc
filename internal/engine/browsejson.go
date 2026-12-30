package engine

// The JSON replies both native shells give (corelib and mobile hand them on as they are): Home,
// the charts, a search and its best result, the library, offline music, the history, list
// filters, favorites and the format panel.

import (
	"encoding/json"
	"errors"
	"sync"

	"github.com/Scharkenberg/PurpleDisc/v4/internal/audio"
	"github.com/Scharkenberg/PurpleDisc/v4/internal/bridge"
	"github.com/Scharkenberg/PurpleDisc/v4/internal/deezer"
)

// ReplyJSON is v as JSON, or {"error":"..."} when err is set or v does not marshal.
func ReplyJSON(v any, err error) []byte {
	if err == nil {
		b, e := json.Marshal(v)
		if e == nil {
			return b
		}
		err = e
	}
	b, _ := json.Marshal(map[string]string{"error": err.Error(), "kind": ErrorKind(err)})
	return b
}

// ErrorText is the sentence a host shows for err (by its kind, ErrorKind) in the language of
// locale ("" the engine's own); the engine's own text goes to the log, not to a page.
func ErrorText(err error, locale string) string {
	switch kind := ErrorKind(err); kind {
	case "offer", "live":
		return RefusalText(kind, locale)
	default:
		return Text("error"+kind, locale)
	}
}

// Retryable reports whether trying err's call again can change the answer (network, server).
func Retryable(err error) bool {
	k := ErrorKind(err)
	return k == "network" || k == "server"
}

// ErrorKind is the kind of an engine error, for the sentence a host shows (it shows no engine
// text): "network" (no connection), "offline" (offline mode), "offer" (not in the account's
// offer), "live" (not for a radio station), "signin" (no sign-in), "none" (no recap: no story,
// a month not unlocked), "server" (anything else: Deezer refused or did not answer).
func ErrorKind(err error) string {
	switch {
	case deezer.IsNoNetwork(err):
		return "network"
	case errors.Is(err, ErrOfflineMode):
		return "offline"
	case errors.Is(err, deezer.ErrOffer):
		return "offer"
	case errors.Is(err, errLive):
		return "live"
	case errors.Is(err, errNotReady):
		return "signin"
	case errors.Is(err, deezer.ErrNoRecap):
		return "none"
	}
	return "server"
}

// OnlineJSON is fn's answer with the signed-in client, or why there is none
// (offline mode, no login).
func OnlineJSON(fn func(c *deezer.Client) (any, error)) []byte {
	c, err := Online()
	if err != nil {
		return ReplyJSON(nil, err)
	}
	return ReplyJSON(fn(c))
}

// LastErrorJSON is {"error":"...","network":bool}: why the player last stopped or a play
// failed ("" for none), and whether a lost network caused it.
func LastErrorJSON() []byte {
	msg, network := "", false
	withPlayer(func(p *audio.Player) { msg, network = p.LastError(), p.LastErrorNetwork() })
	return ReplyJSON(map[string]any{"error": msg, "network": network}, nil)
}

// HomeJSON is {topTracks, topAlbums} from the charts and the user's {playlists};
// a section that fails to load comes back empty.
func HomeJSON() []byte {
	return OnlineJSON(func(c *deezer.Client) (any, error) {
		var tracks []deezer.Track
		var albums []deezer.Album
		var ps []deezer.Playlist
		var wg sync.WaitGroup
		wg.Go(func() { ps, _ = c.Playlists() }) // beside the charts
		if ch, err := c.Charts("0"); err == nil && ch != nil {
			tracks, albums = ch.Tracks, ch.Albums
		}
		wg.Wait()
		return map[string]any{
			"topTracks": bridge.FromTracks(tracks),
			"topAlbums": bridge.FromAlbums(albums),
			"playlists": bridge.FromPlaylists(ps),
		}, nil
	})
}

// ChartsJSON is the global top {tracks, albums, artists, playlists}.
func ChartsJSON() []byte { return GenreChartsJSON("0") }

// GenreChartsJSON is a genre's top {tracks, albums, artists, playlists}; "0" is all genres.
func GenreChartsJSON(genreID string) []byte {
	return OnlineJSON(func(c *deezer.Client) (any, error) {
		ch, err := c.Charts(genreID)
		if err != nil {
			return nil, err
		}
		return catalog(ch.Tracks, ch.Albums, ch.Artists, ch.Playlists), nil
	})
}

// GenresJSON is {genres: [{id, name}]}, "All" (id "0") first.
func GenresJSON() []byte {
	return OnlineJSON(func(c *deezer.Client) (any, error) {
		gs, err := c.Genres()
		if err != nil {
			return nil, err
		}
		return map[string]any{"genres": gs}, nil
	})
}

// SearchJSON is a search's {tracks, albums, artists, playlists}.
func SearchJSON(q string) []byte {
	return OnlineJSON(func(c *deezer.Client) (any, error) {
		r, err := searchAcross(c, q)
		if err != nil {
			return nil, err
		}
		return catalog(r.Tracks, r.Albums, r.Artists, r.Playlists), nil
	})
}

// BestResultJSON is a search's best result, {"type","id","title","subtitle",
// "picture"}, or {} when it has none.
func BestResultJSON(q string) []byte {
	return OnlineJSON(func(c *deezer.Client) (any, error) {
		best, err := c.BestResult(q)
		if best == nil {
			return map[string]any{}, err
		}
		return best, err
	})
}

func catalog(tracks []deezer.Track, albums []deezer.Album, artists []deezer.ArtistInfo, playlists []deezer.Playlist) map[string]any {
	return map[string]any{
		"tracks": bridge.FromTracks(tracks), "albums": bridge.FromAlbums(albums),
		"artists": bridge.FromArtistInfos(artists), "playlists": bridge.FromPlaylists(playlists),
	}
}

// ErrorReplyJSON is {"error":""} for nil, else {"error":"reason"}.
func ErrorReplyJSON(err error) []byte {
	msg := ""
	if err != nil {
		msg = err.Error()
	}
	return ReplyJSON(map[string]string{"error": msg}, nil)
}

// LibraryJSON is the account's albums, artists or podcasts (kind) as the shells list them.
func LibraryJSON(kind string) []byte {
	l, err := Library(kind)
	return ReplyJSON(bridge.Library(kind, l.Albums, l.Artists, l.Podcasts, err))
}

// OfflineProgressJSON is {"active","jobs":[...],"error":""}.
func OfflineProgressJSON() []byte {
	active, jobs := OfflineProgress()
	return ReplyJSON(map[string]any{"active": active, "jobs": jobs, "error": ""}, nil)
}

// OfflineCollectionsJSON is {"collections":[...],"error":""}.
func OfflineCollectionsJSON() []byte {
	return ReplyJSON(map[string]any{"collections": OfflineCollections(), "error": ""}, nil)
}

// OfflineTracksJSON is {"tracks":[...],"error":""} for the pin of kind and id, or {"error"}.
func OfflineTracksJSON(kind, id string) []byte {
	ts, err := OfflineTracks(kind, id)
	if err != nil {
		return ReplyJSON(nil, err)
	}
	return ReplyJSON(map[string]any{"tracks": ts, "error": ""}, nil)
}

// OfflineIDsJSON is {"ids":[...],"error":""}.
func OfflineIDsJSON() []byte {
	return ReplyJSON(map[string]any{"ids": OfflineIDs(), "error": ""}, nil)
}

// DownloadTrackJSON saves trackID into destDir: {"path":"..."} or {"error":"..."}.
func DownloadTrackJSON(trackID, destDir string) []byte {
	path, err := DownloadTrack(trackID, destDir)
	if err != nil {
		return ReplyJSON(nil, err)
	}
	return ReplyJSON(map[string]string{"path": path}, nil)
}

// HistoryRecentJSON is the newest n history entries (n <= 0: all), [] when none.
func HistoryRecentJSON(n int) []byte {
	entries, err := HistoryRecent(n)
	if err != nil {
		return []byte("[]")
	}
	return ReplyJSON(entries, nil)
}

// FilterTextsJSON is FilterTexts over textsJSON, a JSON array of strings.
func FilterTextsJSON(query, textsJSON string) []byte {
	var texts []string
	_ = json.Unmarshal([]byte(textsJSON), &texts)
	return ReplyJSON(FilterTexts(query, texts), nil)
}

// FilterIDsJSON is FilterIDs as a JSON array, [] when the list was not fetched.
func FilterIDsJSON(list, text, sort string) []byte {
	ids := FilterIDs(list, text, sort)
	if ids == nil {
		return []byte("[]")
	}
	return ReplyJSON(ids, nil)
}

// FavoriteKeysJSON is the favorites set as one JSON array, null while it is not read.
func FavoriteKeysJSON() []byte {
	b, _ := json.Marshal(FavoriteKeys())
	return b
}

// DetailsJSON is the format panel's facts (Details).
func DetailsJSON() []byte { return ReplyJSON(Details(), nil) }
