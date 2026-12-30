// Command deezercore exposes the Purple Disc engine as a C library for native GUIs
// (go build -buildmode=c-archive ./corelib, which also emits the header). List and
// search calls return a malloc'd JSON string the caller releases with DZFree.
package main

/*
#include <stdlib.h>
#include <string.h>
*/
import "C"

import (
	"errors"
	"os"
	"path/filepath"
	"sync"
	"unsafe"

	"github.com/Scharkenberg/PurpleDisc/v4/internal/bridge"
	"github.com/Scharkenberg/PurpleDisc/v4/internal/config"
	"github.com/Scharkenberg/PurpleDisc/v4/internal/engine"
	pdlog "github.com/Scharkenberg/PurpleDisc/v4/internal/log"
	"github.com/Scharkenberg/PurpleDisc/v4/internal/update"
	"github.com/Scharkenberg/PurpleDisc/v4/internal/version"
)

func main() {} // required for buildmode=c-archive

var errNotReady = errors.New("not logged in")

// jsonStr is engine.ReplyJSON as a malloc'd C string.
func jsonStr(v any, err error) *C.char { return cJSON(engine.ReplyJSON(v, err)) }

// cJSON copies b into a malloc'd NUL-terminated C string: one copy, not the two of
// C.CString(string(b)). JSON holds no NUL byte.
func cJSON(b []byte) *C.char {
	p := C.malloc(C.size_t(len(b) + 1))
	s := unsafe.Slice((*byte)(p), len(b)+1)
	copy(s, b)
	s[len(b)] = 0
	return (*C.char)(p)
}

// cBytes copies b into a malloc'd buffer (free with DZFreeBytes) and writes
// its length to outLen; nil for an empty b.
func cBytes(b []byte, outLen *C.int) *C.uchar {
	*outLen = 0
	if len(b) == 0 {
		return nil
	}
	p := C.malloc(C.size_t(len(b)))
	if p == nil {
		return nil
	}
	C.memcpy(p, unsafe.Pointer(&b[0]), C.size_t(len(b)))
	*outLen = C.int(len(b))
	return (*C.uchar)(p)
}

func ok(err error) C.int {
	if err != nil {
		return 0
	}
	return 1
}

func cBool(v bool) C.int {
	if v {
		return 1
	}
	return 0
}

// errorReply is {"error":""} for nil, else {"error":"reason"}.
func errorReply(err error) *C.char { return cJSON(engine.ErrorReplyJSON(err)) }

// ---- exported C API ----

//export DZFree
func DZFree(s *C.char) { C.free(unsafe.Pointer(s)) }

// DZFetch downloads raw bytes (e.g. cover art) for frontends without an HTTP stack.
// Returns a malloc'd buffer (free with DZFreeBytes) with its length in outLen, or
// NULL on error and in offline mode.
//
//export DZFetch
func DZFetch(url *C.char, outLen *C.int) *C.uchar {
	*outLen = 0
	b, err := engine.Fetch(C.GoString(url))
	if err != nil {
		return nil
	}
	return cBytes(b, outLen)
}

// DZCoverWash returns a cover URL's dominant color and the most of it that may lie over
// surface while text (both "#rrggbb") keeps a contrast of 4.5:1 on the mix:
// {"color":"#rrggbb","alpha":0 to 0.45}, or {"error"}. Blocking on the first read of a
// cover. Release with DZFree.
//
//export DZCoverWash
func DZCoverWash(url, surface, text *C.char) *C.char {
	return jsonStr(engine.CoverWash(C.GoString(url), C.GoString(surface), C.GoString(text)))
}

//export DZFreeBytes
func DZFreeBytes(p *C.uchar) { C.free(unsafe.Pointer(p)) }

// logOnce opens the log file at the first DZInit (a re-login reuses it).
var logOnce sync.Once

// DZInit logs in with the ARL and starts the engine: 1 on success, 0 with the reason
// in DZLoginErrorKind. Without a network (kind 2) it starts the player, cache and pins
// in offline mode for the last account; a later successful DZInit turns that off.
//
//export DZInit
func DZInit(arl *C.char) C.int {
	logOnce.Do(func() {
		if base, err := os.UserConfigDir(); err == nil {
			_ = pdlog.OpenFile(filepath.Join(base, "purpledisc"))
		}
	})
	return cBool(engine.Init(C.GoString(arl)))
}

// DZLoginErrorKind returns why the last DZInit failed: 0 ok, 1 ARL expired or invalid,
// 2 no internet, 3 other, 4 no audio output device.
//
//export DZLoginErrorKind
func DZLoginErrorKind() C.int { return C.int(engine.LoginErrorKind()) }

// DZLogout ends the session: playback stops, a Connect device is let go, the control server
// closes and the client is forgotten. The host deletes its saved session and shows its sign-in;
// a later DZInit starts the services again.
//
//export DZLogout
func DZLogout() { engine.Logout() }

// DZLastErrorJSON returns {"error":"...","network":bool}: why the player last stopped or a play
// failed ("" for none), and whether a lost network caused it. Release with DZFree.
//
//export DZLastErrorJSON
func DZLastErrorJSON() *C.char { return cJSON(engine.LastErrorJSON()) }

// DZSetQuality sets and saves the stream quality: 0 Normal (MP3 128), 1 High (MP3 320),
// 2 HiFi (FLAC, MP3 when not entitled). Saved in playback.json, shared with the TUI,
// and applied at each DZInit; it can be called before DZInit.
//
//export DZSetQuality
func DZSetQuality(level C.int) { engine.SetQuality(int(level)) }

// DZQuality returns the quality level (0..2).
//
//export DZQuality
func DZQuality() C.int { return C.int(engine.Quality()) }

// DZFormat returns a human label for the current stream's actual format
// (e.g. "FLAC · lossless", "MP3 · 320 kbps"), or "" if nothing is playing.
//
//export DZFormat
func DZFormat() *C.char { return C.CString(engine.Format()) }

// DZFormatChip returns the chip every app shows for the playing stream: its codec ("MP3",
// "FLAC", "AAC"), "" when nothing plays. Release with DZFree.
//
//export DZFormatChip
func DZFormatChip() *C.char { return C.CString(engine.FormatChip()) }

// DZFormatDetailsJSON returns the format panel's facts: {label, codec, detail, setting,
// live, preview} (engine.FormatDetails). Release with DZFree.
//
//export DZFormatDetailsJSON
func DZFormatDetailsJSON() *C.char { return cJSON(engine.DetailsJSON()) }

//export DZUserID
func DZUserID() *C.char { return C.CString(engine.UserID()) }

// DZFavoritesJSON returns the liked tracks, {"tracks":[...]}, or {"error":"..."}. Release with DZFree.
//
//export DZFavoritesJSON
func DZFavoritesJSON() *C.char { return jsonStr(bridge.Tracks(engine.LikedTracks())) }

// DZLibraryJSON returns the favorite albums, artists or podcasts by kind ("album",
// "artist", "podcast"), newest first, e.g. {"albums":[...]}. Release with DZFree.
//
//export DZLibraryJSON
func DZLibraryJSON(kind *C.char) *C.char { return cJSON(engine.LibraryJSON(C.GoString(kind))) }

// DZSetFavorite adds (on=1) or removes an album, artist, playlist or podcast (kind
// "album", "artist", "playlist", "podcast") from the favorites: 1 on success.
//
//export DZSetFavorite
func DZSetFavorite(kind, id *C.char, on C.int) C.int {
	return ok(engine.SetFavorite(C.GoString(kind), C.GoString(id), on != 0))
}

// DZSetRecommendationBan stops (on=1) or allows again a track ("track") or an
// artist ("artist") in the account's recommendations: 1 on success.
//
//export DZSetRecommendationBan
func DZSetRecommendationBan(kind, id *C.char, on C.int) C.int {
	return ok(engine.SetRecommendationBan(C.GoString(kind), C.GoString(id), on != 0))
}

// DZSearchHistoryJSON returns the account's search history, newest first, at
// most n: [{"type":"Track","id":"..."},...]. Release with DZFree.
//
//export DZSearchHistoryJSON
func DZSearchHistoryJSON(n C.int) *C.char { return jsonStr(engine.SearchHistory(int(n))) }

// DZAddSearchHistory records an item picked from a search (type "Track", "Album",
// "Artist", "Playlist", "Podcast", "PodcastEpisode", "Livestream"): 1 on success.
//
//export DZAddSearchHistory
func DZAddSearchHistory(typ, id *C.char) C.int {
	return ok(engine.AddSearchHistory(C.GoString(typ), C.GoString(id)))
}

// DZClearSearchHistory empties the account's search history and the queries this
// device kept for it: 1 on success.
//
//export DZClearSearchHistory
func DZClearSearchHistory() C.int { return ok(engine.ClearSearchHistory()) }

// DZSearchQueriesJSON returns up to n queries the account searched for on this device,
// newest first: [{"q":"daft punk"},...]. Works offline. Release with DZFree.
//
//export DZSearchQueriesJSON
func DZSearchQueriesJSON(n C.int) *C.char { return jsonStr(engine.SearchQueries(int(n)), nil) }

// DZAddSearchQuery records q as the newest query: 1 on success (a blank query too).
//
//export DZAddSearchQuery
func DZAddSearchQuery(q *C.char) C.int { return ok(engine.AddSearchQuery(C.GoString(q))) }

// DZCancelOffline stops the running offline fetches; the pins stay and resume later.
//
//export DZCancelOffline
func DZCancelOffline() { engine.CancelOffline() }

// DZRemoveSearchQuery forgets q: 1 on success.
//
//export DZRemoveSearchQuery
func DZRemoveSearchQuery(q *C.char) C.int { return ok(engine.RemoveSearchQuery(C.GoString(q))) }

// DZCapabilitiesJSON is what an item of kind can do, in a fixed order: ["lyrics",
// "download", "offline", "playlist", "like", "shuffle", "repeat", "seek", "radio", "queue"]
// minus the ones it refuses. Release with DZFree.
//
//export DZCapabilitiesJSON
func DZCapabilitiesJSON(kind *C.char) *C.char {
	return jsonStr(engine.Capabilities(C.GoString(kind)), nil)
}

// DZCoverTintJSON is the dominant color of a cover URL's picture: {"color":"#rrggbb"} or
// {"error"}. Blocking on the first read of a cover. Release with DZFree.
//
//export DZCoverTintJSON
func DZCoverTintJSON(url *C.char) *C.char { return jsonStr(engine.CoverTint(C.GoString(url))) }

// DZEpisodeBookmarksJSON returns the podcast bookmarks by episode id, offsets in
// seconds: {"<id>":{"offset":754,"heard":false},...}. Release with DZFree.
//
//export DZEpisodeBookmarksJSON
func DZEpisodeBookmarksJSON() *C.char { return jsonStr(engine.EpisodeBookmarks()) }

// DZMarkEpisodePlayed marks an episode as played (played=1) or not: 1 on
// success.
//
//export DZMarkEpisodePlayed
func DZMarkEpisodePlayed(id *C.char, played C.int) C.int {
	return ok(engine.MarkEpisodePlayed(C.GoString(id), played != 0))
}

// DZSetPlaybackSpeed sets the speed episodes play at, from 0.5 to 2 (1 is
// normal), at once when an episode plays; songs play at normal speed.
//
//export DZSetPlaybackSpeed
func DZSetPlaybackSpeed(speed C.double) { engine.SetPlaybackSpeed(float64(speed)) }

// DZPlaybackSpeed returns the speed episodes play at.
//
//export DZPlaybackSpeed
func DZPlaybackSpeed() C.double { return C.double(engine.PlaybackSpeed()) }

// DZPlaylistDetailsJSON returns {"id","title","description","isPrivate",
// "isCollaborative","ownerId"} for a playlist. Release with DZFree.
//
//export DZPlaylistDetailsJSON
func DZPlaylistDetailsJSON(id *C.char) *C.char {
	return jsonStr(engine.PlaylistDetails(C.GoString(id)))
}

// DZUpdatePlaylist changes any of "title", "description", "isPrivate",
// "isCollaborative" (from changeJSON) on an owned playlist: 1 on success.
//
//export DZUpdatePlaylist
func DZUpdatePlaylist(id, changeJSON *C.char) C.int {
	return ok(engine.UpdatePlaylist(C.GoString(id), C.GoString(changeJSON)))
}

// DZReorderPlaylist puts a playlist's tracks in the order of idsJSON (a JSON
// array of track ids). 1 on success.
//
//export DZReorderPlaylist
func DZReorderPlaylist(id, idsJSON *C.char) C.int {
	return ok(engine.ReorderPlaylist(C.GoString(id), C.GoString(idsJSON)))
}

// DZFavoriteKeysJSON returns the account's favorites as one JSON array: "track:<id>" for a
// liked track, "album:<id>", "artist:<id>", "playlist:<id>" (another's), "podcast:<id>", and
// "own:<id>" for the account's own playlists; null while they are not read. Release with DZFree.
//
//export DZFavoriteKeysJSON
func DZFavoriteKeysJSON() *C.char { return cJSON(engine.FavoriteKeysJSON()) }

// DZFavoritesVersion moves on every change to DZFavoriteKeysJSON's set.
//
//export DZFavoritesVersion
func DZFavoritesVersion() C.longlong { return C.longlong(engine.FavoritesVersion()) }

// DZBestResultJSON returns a search's best result, {"type","id","title",
// "subtitle","picture"}, or {} when it has none. Release with DZFree.
//
//export DZBestResultJSON
func DZBestResultJSON(query *C.char) *C.char {
	return cJSON(engine.BestResultJSON(C.GoString(query)))
}

// DZPinnedJSON returns what the account pinned to Home, in its order:
// {"items":[{"type","id","title","subtitle","picture"},...]}. Release with DZFree.
//
//export DZPinnedJSON
func DZPinnedJSON() *C.char { return jsonStr(bridge.Items(engine.Pinned())) }

// DZSetPinned pins (on=1) or unpins an item on Home (type "Album", "Artist",
// "Playlist", "Podcast", "Track"): 1 on success, 2 when Home is full, 0 otherwise.
//
//export DZSetPinned
func DZSetPinned(typ, id *C.char, on C.int) C.int {
	return C.int(engine.SetPinned(C.GoString(typ), C.GoString(id), on != 0))
}

// DZExplicitJSON returns the explicit-content setting as {"level":"explicit_display",
// "available":[...],"canEdit":true}. Release with DZFree.
//
//export DZExplicitJSON
func DZExplicitJSON() *C.char { return jsonStr(engine.Explicit()) }

// DZSetExplicitLevel changes the account's explicit-content level (one of
// DZExplicitJSON's available): 1 on success.
//
//export DZSetExplicitLevel
func DZSetExplicitLevel(level *C.char) C.int { return ok(engine.SetExplicitLevel(C.GoString(level))) }

// DZPlaylistsJSON returns the user's and followed playlists, {"playlists":[...]}, or {"error":"..."}.
//
//export DZPlaylistsJSON
func DZPlaylistsJSON() *C.char { return jsonStr(bridge.Playlists(engine.Playlists())) }

// DZPlaylistTracksJSON lists a playlist's tracks with its header: {"tracks":[...],"title","picture","owner"}. A playlist pinned
// offline is kept in step: added tracks are pinned and fetched, removed ones unpinned.
//
//export DZPlaylistTracksJSON
func DZPlaylistTracksJSON(id *C.char) *C.char {
	return jsonStr(engine.PlaylistTracksReply(C.GoString(id)))
}

// DZAlbumTracksJSON lists an album's tracks with its header: {"tracks":[...],"title","picture","owner"}. An album pinned
// for offline use is kept in step.
//
//export DZAlbumTracksJSON
func DZAlbumTracksJSON(id *C.char) *C.char {
	return jsonStr(engine.AlbumTracksReply(C.GoString(id)))
}

// DZSearchJSON returns a search's {"tracks","albums","artists","playlists"}, or {"error":"..."}.
//
//export DZSearchJSON
func DZSearchJSON(q *C.char) *C.char { return cJSON(engine.SearchJSON(C.GoString(q))) }

//export DZPause
func DZPause() { engine.Pause() }

//export DZResume
func DZResume() { engine.Resume() }

// DZTogglePause only flips Playing and Paused; from Stopped or Errored the GUI
// calls DZPlayItem again.
//
//export DZTogglePause
func DZTogglePause() { engine.TogglePause() }

//export DZStop
func DZStop() { engine.Stop() }

//export DZSeek
func DZSeek(ms C.longlong) { engine.Seek(int64(ms)) }

// DZSetRepeat sets the repeat mode (0 off, 1 all, 2 one) on the engine queue. It is
// not forwarded to a Connect device: the engine feeds it one track at a time, and
// repeat-all there would loop that track forever.
//
//export DZSetRepeat
func DZSetRepeat(mode C.int) { engine.SetRepeat(int(mode)) }

// DZSetShuffle turns shuffle on (1) or off (0) on the engine queue and forwards it to
// the selected Connect device.
//
//export DZSetShuffle
func DZSetShuffle(on C.int) { engine.SetShuffle(on != 0) }

// DZSetShuffleHostOwned with 1 declares that the GUI owns play order: shuffle changes only
// record the flag (for /status, DZGetShuffle, notifications) and never reorder the
// engine queue. Call before DZInit.
//
//export DZSetShuffleHostOwned
func DZSetShuffleHostOwned(on C.int) { engine.SetShuffleHostOwned(on != 0) }

// DZGetRepeat returns the engine queue's repeat mode ("off", "all", "one"), also while
// routed to a Connect device. Release with DZFree.
//
//export DZGetRepeat
func DZGetRepeat() *C.char { return C.CString(engine.Repeat()) }

// DZGetShuffle returns 1 when shuffle is on, else 0. Routed to a Connect device
// it reflects the routed snapshot; otherwise the engine queue.
//
//export DZGetShuffle
func DZGetShuffle() C.int { return cBool(engine.Shuffle()) }

// DZState returns the playback state: 0 stopped, 1 loading, 2 playing, 3 paused, 4 errored.
//
//export DZState
func DZState() C.int { return C.int(engine.State()) }

//export DZPositionMS
func DZPositionMS() C.longlong { return C.longlong(engine.PositionMS()) }

// DZDurationMS returns the playing track's length: the player's, else (a play
// started without one) the current track's once its metadata has arrived.
//
//export DZDurationMS
func DZDurationMS() C.longlong { return C.longlong(engine.DurationMS()) }

//export DZSetVolume
func DZSetVolume(v C.double) { engine.SetVolume(float64(v)) }

//export DZVolume
func DZVolume() C.double { return C.double(engine.Volume()) }

// DZFinishedCount returns an increasing count of tracks that ended naturally without
// the engine queue advancing; native UIs poll it to drive auto-advance.
//
//export DZFinishedCount
func DZFinishedCount() C.int { return C.int(engine.FinishedCount()) }

// ---- downloads (premium-only, full track to disk) ----

// DZDownloadTrack saves trackID into destDir ("" = DZDownloadDir) and returns
// {"path":"..."} or {"error":"..."}. It blocks, so call it off the UI thread; free
// accounts get an error (premium only). Release with DZFree.
//
//export DZDownloadTrack
func DZDownloadTrack(trackID, destDir *C.char) *C.char {
	return cJSON(engine.DownloadTrackJSON(C.GoString(trackID), C.GoString(destDir)))
}

// DZDownloadAlbum saves every track of albumID not yet in DZDownloadDir and returns
// {"saved":N,"failed":N,"dir":"...","error":""}. It blocks and is premium only, like
// DZDownloadTrack. Release with DZFree.
//
//export DZDownloadAlbum
func DZDownloadAlbum(id *C.char) *C.char { return jsonStr(engine.DownloadAlbum(C.GoString(id))) }

// DZDownloadPlaylist downloads every track of playlistID to the shared download
// folder and returns the same batch summary as DZDownloadAlbum.
//
//export DZDownloadPlaylist
func DZDownloadPlaylist(id *C.char) *C.char { return jsonStr(engine.DownloadPlaylist(C.GoString(id))) }

// DZDownloadStart queues a download of kind ("track", "album", "playlist") and id into
// the download folder, titled title in the list, and returns its job id; the same item
// still queued or running returns its job. 0 when it could not start (signed out,
// offline). Jobs run one at a time.
//
//export DZDownloadStart
func DZDownloadStart(kind, id, title *C.char) C.longlong {
	j, err := engine.StartDownload(C.GoString(kind), C.GoString(id), C.GoString(title))
	if err != nil {
		return 0
	}
	return C.longlong(j)
}

// DZDownloadJobsJSON returns the download jobs, newest first: [{"id","kind","itemId",
// "title","state" (queued|running|done|failed|canceled),"done","total","saved","failed",
// "error","dir","path"},...]. Release with DZFree.
//
//export DZDownloadJobsJSON
func DZDownloadJobsJSON() *C.char { return jsonStr(engine.DownloadJobs(), nil) }

// DZDownloadJobsVersion moves whenever a job starts, progresses or ends.
//
//export DZDownloadJobsVersion
func DZDownloadJobsVersion() C.longlong { return C.longlong(engine.DownloadJobsVersion()) }

// DZDownloadCancel stops job id (a batch between tracks): 1 when it was queued or running.
//
//export DZDownloadCancel
func DZDownloadCancel(id C.longlong) C.int {
	if engine.CancelDownload(int64(id)) {
		return 1
	}
	return 0
}

// DZDownloadDir returns the current download folder (env/config/default). The
// result must be released with DZFree.
//
//export DZDownloadDir
func DZDownloadDir() *C.char { return C.CString(engine.DownloadDir()) }

// DZSetDownloadDir persists the download folder ("" resets to the default) and
// returns 1 on success, 0 on failure.
//
//export DZSetDownloadDir
func DZSetDownloadDir(path *C.char) C.int { return ok(engine.SetDownloadDir(C.GoString(path))) }

// DZMediaCacheMB returns the on-disk raw-stream cache budget in megabytes
// (media.json; 0 = cache disabled, the default).
//
//export DZMediaCacheMB
func DZMediaCacheMB() C.int { return C.int(engine.MediaCacheMB()) }

// DZSetMediaCacheMB saves the cache budget in MB and applies it: a lower budget evicts
// the least recent tracks, <= 0 removes all unpinned tracks and stops caching. Pinned
// tracks are outside the budget. 1 on success, 0 on failure.
//
//export DZSetMediaCacheMB
func DZSetMediaCacheMB(mb C.int) C.int { return ok(engine.Caches().SetMB(int(mb))) }

// DZMediaCacheMaxAgeDays returns how many days a cached track may go
// unplayed before it is removed (media.json; 0 = kept at any age, the default).
//
//export DZMediaCacheMaxAgeDays
func DZMediaCacheMaxAgeDays() C.int { return C.int(engine.MediaCacheMaxAgeDays()) }

// DZSetMediaCacheMaxAgeDays saves that age (<= 0: no limit) and applies it: tracks not
// played or downloaded for longer are removed at once, then at most hourly during
// playback. 1 on success, 0 on failure.
//
//export DZSetMediaCacheMaxAgeDays
func DZSetMediaCacheMaxAgeDays(days C.int) C.int {
	return ok(engine.Caches().SetMaxAgeDays(int(days)))
}

// DZMediaCacheStatsJSON returns {"entries","bytes","pinnedBytes","maxBytes","dir"}:
// bytes includes pinned tracks, maxBytes 0 means off, dir is the chosen folder (the
// cache is its purpledisc-cache subfolder). Release with DZFree.
//
//export DZMediaCacheStatsJSON
func DZMediaCacheStatsJSON() *C.char { return jsonStr(engine.Caches().Stats(), nil) }

// DZClearMediaCache removes every unpinned cached track; includePinned also removes
// the offline tracks with every account's pins. 1 on success, 0 on failure.
//
//export DZClearMediaCache
func DZClearMediaCache(includePinned C.int) C.int { return ok(engine.ClearCache(includePinned != 0)) }

// DZSetMediaCacheDir moves the cache to dir\purpledisc-cache (dir absolute, "" =
// default), copying pinned tracks first; on any error the old folder stays in use.
// Returns {"error":""} or {"error":"reason"}. Release with DZFree.
//
//export DZSetMediaCacheDir
func DZSetMediaCacheDir(dir *C.char) *C.char {
	return errorReply(engine.SetMediaCacheDir(C.GoString(dir)))
}

// DZIsPreview returns 1 when the current track is Deezer's 30-second preview
// (the free-account fallback) rather than the full stream, else 0.
//
//export DZIsPreview
func DZIsPreview() C.int { return cBool(engine.IsPreview()) }

// DZSetAdsDisabled turns play reporting (gw log.listen) off (1) or on (0) and saves
// it. Reporting credits artists and drives free-tier ad accounting; disabling it is
// at the user's own risk.
//
//export DZSetAdsDisabled
func DZSetAdsDisabled(disabled C.int) C.int { return ok(engine.SetAdsDisabled(disabled != 0)) }

// DZAdsDisabled returns 1 when play reporting is turned off.
//
//export DZAdsDisabled
func DZAdsDisabled() C.int { return cBool(engine.AdsDisabled()) }

// ---- account / browse / lyrics / loudness ----

// DZAccountJSON returns the plan and entitlements as {userId,name,offer,canHq,canHifi,
// loggedIn}, so GUIs can show the tier and why a quality is unavailable.
//
//export DZAccountJSON
func DZAccountJSON() *C.char { return jsonStr(engine.Account()) }

// DZChartsJSON returns the global top tracks/albums/artists/playlists.
//
//export DZChartsJSON
func DZChartsJSON() *C.char { return cJSON(engine.ChartsJSON()) }

// DZGenresJSON returns {"genres":[{"id","name"}]}, "All" (id "0") first. Release with DZFree.
//
//export DZGenresJSON
func DZGenresJSON() *C.char { return cJSON(engine.GenresJSON()) }

// DZGenreChartsJSON returns a genre's top tracks/albums/artists/playlists ("0": all genres).
// Release with DZFree.
//
//export DZGenreChartsJSON
func DZGenreChartsJSON(genreID *C.char) *C.char {
	return cJSON(engine.GenreChartsJSON(C.GoString(genreID)))
}

// DZHomeJSON returns the Home sections in one call: {topTracks, topAlbums} from the
// charts and the user's {playlists}. A section that fails to load comes back empty.
// Greeting and quick-pick cards are client-side.
//
//export DZHomeJSON
func DZHomeJSON() *C.char { return cJSON(engine.HomeJSON()) }

// DZCheckUpdateJSON checks GitHub for a newer Purple Disc release and returns
// {current, latest, hasUpdate, url, notes, installer, installerSha256}; the last two
// only when the release has a Windows installer. Network failure -> hasUpdate:false.
//
//export DZCheckUpdateJSON
func DZCheckUpdateJSON() *C.char {
	info, err := update.Check(version.Number) // a failed check is {error}, never "up to date"
	return jsonStr(info, err)
}

// DZDownloadUpdate writes the release installer at url to path, checked against its
// SHA-256 (hex); {} or {error}. Blocking; DZUpdateProgress reports it meanwhile.
//
//export DZDownloadUpdate
func DZDownloadUpdate(url, sum, path *C.char) *C.char {
	return jsonStr(struct{}{}, update.Download(C.GoString(url), C.GoString(sum), C.GoString(path)))
}

// DZUpdateProgress is the running DZDownloadUpdate's progress in percent, 0 while its size is unknown.
//
//export DZUpdateProgress
func DZUpdateProgress() C.int {
	done, total := update.Progress()
	if total == 0 {
		return 0
	}
	return C.int(done * 100 / total)
}

// DZArtistTopJSON returns an artist's most popular tracks.
//
//export DZArtistTopJSON
func DZArtistTopJSON(id *C.char) *C.char {
	return jsonStr(bridge.Tracks(engine.ArtistTop(C.GoString(id))))
}

// DZArtistAlbumsJSON returns one page of an artist's albums from REST position index:
// {albums, next} (next: the index after it, 0 when it is the last). Release with DZFree.
//
//export DZArtistAlbumsJSON
func DZArtistAlbumsJSON(id *C.char, index C.int) *C.char {
	return jsonStr(bridge.ArtistAlbums(engine.ArtistAlbums(C.GoString(id), int(index))))
}

// DZArtistProfileJSON returns an artist profile with top tracks, albums and related
// artists: {artist,top,albums,related,albumsNext} (albumsNext: the index DZArtistAlbumsJSON
// continues from, 0 when the profile holds every album).
//
//export DZArtistProfileJSON
func DZArtistProfileJSON(id *C.char) *C.char {
	return jsonStr(bridge.ArtistPage(engine.ArtistProfile(C.GoString(id))))
}

// DZTrackInfoJSON returns everything known about one track (bridge.TrackInfo): title,
// artists with roles, album, numbers, BPM, gain, ISRC and credits, the loudness and what
// ReplayGain does to it, and for the playing track the player's volume (engine.TrackDetails).
// Fields that are unknown or whose source failed are omitted.
//
//export DZTrackInfoJSON
func DZTrackInfoJSON(id *C.char) *C.char {
	return jsonStr(engine.TrackDetails(C.GoString(id)))
}

// DZLyricsJSON returns a track's lyrics: {plain, synced:[{timeMs,text}], isSynced}.
//
//export DZLyricsJSON
func DZLyricsJSON(trackID *C.char) *C.char {
	return jsonStr(bridge.Lyrics(engine.Lyrics(C.GoString(trackID))))
}

// DZSetReplayGain enables (1) / disables (0) loudness normalization and saves
// it (playback.json).
//
//export DZSetReplayGain
func DZSetReplayGain(on C.int) { engine.SetReplayGain(on != 0) }

// DZReplayGain reports whether ReplayGain is enabled (1/0).
//
//export DZReplayGain
func DZReplayGain() C.int { return cBool(engine.ReplayGain()) }

// ---- library write ops: 1 on success, 0 on failure ----

//export DZAddFavorite
func DZAddFavorite(trackID *C.char) C.int { return ok(engine.SetTrackLiked(C.GoString(trackID), true)) }

//export DZRemoveFavorite
func DZRemoveFavorite(trackID *C.char) C.int {
	return ok(engine.SetTrackLiked(C.GoString(trackID), false))
}

//export DZAddToPlaylist
func DZAddToPlaylist(playlistID, trackID *C.char) C.int {
	return ok(engine.AddToPlaylist(C.GoString(playlistID), C.GoString(trackID)))
}

// DZAddCollectionToPlaylist adds every playable track of an album or a playlist (kind "album"
// or "playlist") to the playlist playlistID in one request: the count added, -1 on failure.
//
//export DZAddCollectionToPlaylist
func DZAddCollectionToPlaylist(kind, id, playlistID *C.char) C.int {
	n, err := engine.AddCollectionToPlaylist(C.GoString(kind), C.GoString(id), C.GoString(playlistID))
	if err != nil {
		return -1
	}
	return C.int(n)
}

// DZQueueCollection queues every playable track of an album or a playlist after the playing
// one (next 1) or as Add to queue does (0); with nothing queued it plays them. The count
// queued, -1 on failure. The host follows the engine queue by DZQueueVersion.
//
//export DZQueueCollection
func DZQueueCollection(kind, id *C.char, next C.int) C.int {
	n, err := engine.QueueCollection(C.GoString(kind), C.GoString(id), next != 0)
	if err != nil {
		return -1
	}
	return C.int(n)
}

// ---- live radio ----

// DZRadioJSON returns the Radio page: {favorites:[station], sections:[{title,
// stations:[station]}]}, a station being {id,name,country,picture,playable,...}; favorites
// (kept on this device) come first, the rows are Deezer's for the account's country.
// Release with DZFree.
//
//export DZRadioJSON
func DZRadioJSON() *C.char { return jsonStr(engine.RadioPage()) }

// DZSearchStationsJSON returns up to n stations matching query, as a JSON array. Release
// with DZFree.
//
//export DZSearchStationsJSON
func DZSearchStationsJSON(query *C.char, n C.int) *C.char {
	return jsonStr(engine.SearchStations(C.GoString(query), int(n)))
}

//export DZRemoveFromPlaylist
func DZRemoveFromPlaylist(playlistID, trackID *C.char) C.int {
	return ok(engine.RemoveFromPlaylist(C.GoString(playlistID), C.GoString(trackID)))
}

// DZRemoveFromPlaylistAll removes the tracks of idsJSON (a JSON array of ids) from a playlist.
//
//export DZRemoveFromPlaylistAll
func DZRemoveFromPlaylistAll(playlistID, idsJSON *C.char) C.int {
	return ok(engine.RemoveFromPlaylistAll(C.GoString(playlistID), bridge.IDs(C.GoString(idsJSON))))
}

// DZImportPlaylistCSV creates playlist title from CSV text: {"playlistId","matched","unmatched":[...]}
// or {"error"}. Blocks while each row is looked up. Release with DZFree.
//
//export DZImportPlaylistCSV
func DZImportPlaylistCSV(data, title *C.char) *C.char {
	return jsonStr(engine.ImportPlaylistCSV(C.GoString(data), C.GoString(title)))
}

// DZPlaylistCleanupJSON is what a playlist could lose: {"duplicates":[track],"unavailable":[track]}
// or {"error"}. Release with DZFree.
//
//export DZPlaylistCleanupJSON
func DZPlaylistCleanupJSON(id *C.char) *C.char {
	return jsonStr(engine.PlaylistCleanup(C.GoString(id)))
}

// DZHistoryCSV is the local listening history as CSV, "" when there is none. Release with DZFree.
//
//export DZHistoryCSV
func DZHistoryCSV() *C.char {
	s, _ := engine.HistoryCSV()
	return C.CString(s)
}

// DZQRPNG returns a malloc'd size×size PNG of text's QR code (free with DZFreeBytes), its size in
// *outLen; nil/0 when text does not fit one.
//
//export DZQRPNG
func DZQRPNG(text *C.char, size C.int, outLen *C.int) *C.uchar {
	return cBytes(engine.QRPNG(C.GoString(text), int(size)), outLen)
}

// DZCreatePlaylist creates a playlist with the tracks of idsJSON (a JSON array
// of ids; "" or "[]" for none) and returns {"id":"..."}. Release with DZFree.
//
//export DZCreatePlaylist
func DZCreatePlaylist(title, idsJSON *C.char) *C.char {
	return jsonStr(bridge.CreatedPlaylist(engine.CreatePlaylist(C.GoString(title), bridge.IDs(C.GoString(idsJSON)))))
}

//export DZRenamePlaylist
func DZRenamePlaylist(playlistID, title *C.char) C.int {
	return ok(engine.RenamePlaylist(C.GoString(playlistID), C.GoString(title)))
}

//export DZDeletePlaylist
func DZDeletePlaylist(playlistID *C.char) C.int {
	return ok(engine.DeletePlaylist(C.GoString(playlistID)))
}

// DZFlowJSON returns a batch of Flow, or of a mood ("" for Flow itself), as
// {tracks:[...]}. Played with listen context "dynamic_page_user_radio" or
// "dynamic_page_flow_config", the engine refills the queue as it runs low.
//
//export DZFlowJSON
func DZFlowJSON(mood *C.char) *C.char { return jsonStr(bridge.Tracks(engine.Flow(C.GoString(mood)))) }

// DZTrackMixJSON returns a song mix seeded from a track (seed first) as {tracks:[...]},
// like DZFlowJSON. It fetches locally even when routed to a device. Release with
// DZFree.
//
//export DZTrackMixJSON
func DZTrackMixJSON(id *C.char) *C.char {
	return jsonStr(bridge.Tracks(engine.TrackMix(C.GoString(id))))
}

// DZFlowMoodsJSON lists Flow's moods: [{"id","title"},...]. Release
// with DZFree.
//
//export DZFlowMoodsJSON
func DZFlowMoodsJSON() *C.char { return jsonStr(engine.FlowMoods()) }

// DZArtistMixJSON returns an "artist radio" mix seeded from an artist:
// {tracks:[...]} in the shared wire shape, as DZFlowJSON.
//
//export DZArtistMixJSON
func DZArtistMixJSON(id *C.char) *C.char {
	return jsonStr(bridge.Tracks(engine.ArtistMix(C.GoString(id))))
}

// DZHistoryRecentJSON returns the newest n local history entries (n <= 0: all, "[]"
// when none), as /history/recent serves them. "kind" is the row's ("track", "episode", "live"
// a station), which DZPlayItem replays it as. Release with DZFree.
//
//export DZHistoryRecentJSON
func DZHistoryRecentJSON(n C.int) *C.char { return cJSON(engine.HistoryRecentJSON(int(n))) }

// DZStatsJSON returns the listening stats over period ("4w", "6m", "year", else all) as
// {seconds, tracks, artists, albums, weekdays, hours}: the seconds of everything listened,
// the top 20 tracks and artists and top 10 albums of the songs, and song plays by weekday
// (Monday first) and hour. It reads no network: the artists carry the pictures already looked
// up; DZStatsArtistsJSON looks up the others. Release with DZFree.
//
//export DZStatsJSON
func DZStatsJSON(period *C.char) *C.char {
	return jsonStr(engine.Stats(C.GoString(period)), nil)
}

// DZStatsArtistsJSON returns DZStatsJSON's artists with their pictures, looked up over the
// network; ask it once the page shows DZStatsJSON. Release with DZFree.
//
//export DZStatsArtistsJSON
func DZStatsArtistsJSON(period *C.char) *C.char {
	return jsonStr(engine.StatsArtists(C.GoString(period)), nil)
}

// ---- podcasts ----

// DZSearchPodcastsJSON returns {podcasts:[...]} for a query.
//
//export DZSearchPodcastsJSON
func DZSearchPodcastsJSON(q *C.char) *C.char {
	return jsonStr(bridge.Podcasts(engine.SearchPodcasts(C.GoString(q))))
}

// DZPodcastEpisodesJSON returns {episodes:[...]} for a show id.
//
//export DZPodcastEpisodesJSON
func DZPodcastEpisodesJSON(podcastID *C.char) *C.char {
	return jsonStr(bridge.Episodes(engine.PodcastEpisodes(C.GoString(podcastID))))
}

// ---- audio: devices, gapless, crossfade, preload ----

// DZAudioDevicesJSON returns the available output devices:
// {devices:[{id,name,isDefault}]}. id "" is the system default.
//
//export DZAudioDevicesJSON
func DZAudioDevicesJSON() *C.char {
	p := engine.Player()
	if p == nil {
		return jsonStr(nil, errNotReady)
	}
	ds, err := p.Devices()
	if err != nil {
		return jsonStr(nil, err)
	}
	type jDev struct {
		ID        string `json:"id"`
		Name      string `json:"name"`
		IsDefault bool   `json:"isDefault"`
	}
	out := make([]jDev, len(ds))
	for i, d := range ds {
		out[i] = jDev{ID: d.ID, Name: d.Name, IsDefault: d.IsDefault}
	}
	return jsonStr(map[string]any{"devices": out}, nil)
}

// DZSetAudioDevice switches output to the given device id ("" = default).
//
//export DZSetAudioDevice
func DZSetAudioDevice(id *C.char) C.int {
	p := engine.Player()
	if p == nil {
		return 0
	}
	return ok(p.SetDevice(C.GoString(id)))
}

// DZCurrentAudioDevice returns the selected device id ("" = default).
//
//export DZCurrentAudioDevice
func DZCurrentAudioDevice() *C.char { return C.CString(engine.CurrentAudioDevice()) }

// DZSetGapless turns gapless playback on (1) or off (0) and saves it
// (playback.json).
//
//export DZSetGapless
func DZSetGapless(on C.int) { engine.SetGapless(on != 0) }

// DZGapless returns 1 while gapless playback is on.
//
//export DZGapless
func DZGapless() C.int { return cBool(engine.Gapless()) }

// DZCanFavorite returns 1 when an item has a heart (engine.CanFavorite): not a smart tracklist.
//
//export DZCanFavorite
func DZCanFavorite(kind, id *C.char) C.int {
	return cBool(engine.CanFavorite(C.GoString(kind), C.GoString(id)))
}

// DZListSort is the sort kept for list (engine.ListSort): "", "title", "artist", "album",
// "added" or "length". Free with DZFree.
//
//export DZListSort
func DZListSort(list *C.char) *C.char { return C.CString(engine.ListSort(C.GoString(list))) }

// DZSetListSort keeps a list's sort across runs (engine.SetListSort).
//
//export DZSetListSort
func DZSetListSort(list, sort *C.char) { engine.SetListSort(C.GoString(list), C.GoString(sort)) }

// DZSetLyricsOther turns the second lyrics source (LRCLIB) on (1) or off (0) and saves it.
//
//export DZSetLyricsOther
func DZSetLyricsOther(on C.int) { engine.SetLyricsOther(on != 0) }

// DZLyricsOther returns 1 while LRCLIB is asked for lyrics Deezer has none of.
//
//export DZLyricsOther
func DZLyricsOther() C.int { return cBool(engine.LyricsOther()) }

// DZText is the engine's sentence for key (engine.Text) in the language of locale ("" the
// engine's own).
//
//export DZText
func DZText(key, locale *C.char) *C.char {
	return C.CString(engine.Text(C.GoString(key), C.GoString(locale)))
}

// DZSetSingleDevice turns single-device playback on (1, default) or off (0) and saves
// it: when on, playback pauses as another session of the account starts a track, and
// local starts are announced so those sessions pause.
//
//export DZSetSingleDevice
func DZSetSingleDevice(on C.int) { engine.SetSingleDevice(on != 0) }

// DZSessionExpired reports (1) that Deezer refused the signed-in account's ARL
// since it signed in: the host asks for a new sign-in. 0 otherwise.
//
//export DZSessionExpired
func DZSessionExpired() C.int { return cBool(engine.SessionExpired()) }

// DZSetListenContext sets the page type ("playlist_page", "album_page", ...) and id
// that Deezer's listen log gets for every start until the next call; "" for both
// clears it.
//
//export DZSetListenContext
func DZSetListenContext(pageType, id *C.char) {
	engine.SetListenContext(C.GoString(pageType), C.GoString(id))
}

// DZAfterSearch returns what follows a track played from search results: "results" the
// results after it in their order (the default), "none" nothing, "radio" the track's
// song radio. Release with DZFree.
//
//export DZAfterSearch
func DZAfterSearch() *C.char { return C.CString(engine.AfterSearch()) }

// DZSetAfterSearch sets it (DZAfterSearch's values; another is "results") and saves it.
//
//export DZSetAfterSearch
func DZSetAfterSearch(mode *C.char) { engine.SetAfterSearch(C.GoString(mode)) }

// DZAutoplay reports whether the last track's mix follows the end of a queue (on by default).
//
//export DZAutoplay
func DZAutoplay() C.int { return cBool(engine.Autoplay()) }

// DZSetAutoplay turns Autoplay on (nonzero) or off and saves it.
//
//export DZSetAutoplay
func DZSetAutoplay(on C.int) { engine.SetAutoplay(on != 0) }

// DZSearchPick shapes the play of row index of a search's n tracks by DZAfterSearch: the
// host plays rows *from to *to (excluded), starting at index. It returns 1 when the track
// is to play under its mix's listen context ("track_mix_contextual", its id): the engine
// then appends the mix behind it. 0: under the search's.
//
//export DZSearchPick
func DZSearchPick(index, n C.int, from, to *C.int) C.int {
	f, t, radio := engine.SearchPick(int(index), int(n))
	*from, *to = C.int(f), C.int(t)
	return cBool(radio)
}

// DZSingleDevice returns 1 while single-device playback is on.
//
//export DZSingleDevice
func DZSingleDevice() C.int { return cBool(engine.SingleDevice()) }

// DZSetCrossfadeMS sets the crossfade length in ms (0 = off) and saves it
// (playback.json).
//
//export DZSetCrossfadeMS
func DZSetCrossfadeMS(ms C.int) { engine.SetCrossfadeMS(int(ms)) }

// DZCrossfadeMS returns the crossfade length in ms.
//
//export DZCrossfadeMS
func DZCrossfadeMS() C.int { return C.int(engine.CrossfadeMS()) }

// DZSetSleepTimer pauses after `minutes` with a fade-out, or at the end of the track
// when endOfTrack != 0. minutes <= 0 with endOfTrack == 0 cancels.
//
//export DZSetSleepTimer
func DZSetSleepTimer(minutes C.int, endOfTrack C.int) {
	engine.SetSleepTimer(int(minutes), endOfTrack != 0)
}

// DZCancelSleepTimer disarms the sleep timer.
//
//export DZCancelSleepTimer
func DZCancelSleepTimer() { engine.CancelSleepTimer() }

// DZSleepTimerActive returns 1 if a sleep timer is armed, else 0.
//
//export DZSleepTimerActive
func DZSleepTimerActive() C.int { return cBool(engine.SleepActive()) }

// DZSavedArl is the saved Deezer session every app shares: $DEEZER_ARL first when env is 1, then
// the config dir's arl.txt; "" when none. DZSaveArl writes it (0600, atomically; 1 when it did),
// DZForgetArl removes it.
//
//export DZSavedArl
func DZSavedArl(env C.int) *C.char { return C.CString(config.LoadARL(env != 0)) }

//export DZSaveArl
func DZSaveArl(arl *C.char) C.int { return cBool(config.SaveARL(C.GoString(arl)) == nil) }

//export DZForgetArl
func DZForgetArl() { _ = config.DeleteARL() }

// DZOwnPlaylistsJSON is the account's own playlists as {"playlists":[...]}: Add to playlist's
// list, kept by the engine from its last read and its playlist edits.
//
//export DZOwnPlaylistsJSON
func DZOwnPlaylistsJSON() *C.char { return jsonStr(bridge.Playlists(engine.OwnPlaylists())) }

// DZTrackProblemsJSON is Report a problem's choices, [{code, label}] with the labels in the
// language of locale ("" the engine's own).
//
//export DZTrackProblemsJSON
func DZTrackProblemsJSON(locale *C.char) *C.char {
	return jsonStr(engine.TrackProblems(C.GoString(locale)), nil)
}

// DZChoicesJSON is the values a setting offers as a JSON array (engine.Choices: "sleep",
// "speed", "smart", "crossfade"); DZSleepChoice the sleep choice a running timer shows as.
//
//export DZChoicesJSON
func DZChoicesJSON(name *C.char) *C.char { return jsonStr(engine.Choices(C.GoString(name)), nil) }

//export DZSleepChoice
func DZSleepChoice() C.double { return C.double(engine.SleepChoice()) }

// DZSleepTimerEndOfTrack returns 1 if the armed timer is end-of-track mode.
//
//export DZSleepTimerEndOfTrack
func DZSleepTimerEndOfTrack() C.int { return cBool(engine.SleepEndOfTrack()) }

// DZSleepTimerRemainingMS returns milliseconds until the timer fires (0 if none).
//
//export DZSleepTimerRemainingMS
func DZSleepTimerRemainingMS() C.longlong { return C.longlong(engine.SleepRemainingMS()) }

// DZPreload records the track to follow the current one (gapless or crossfade); the
// engine fetches it once max(30 s, crossfade + 20 s) remain. A new request replaces it;
// no-op when routed to a Connect device.
//
//export DZPreload
func DZPreload(trackID *C.char, durationMS C.longlong) {
	engine.Preload(C.GoString(trackID), int64(durationMS))
}

// ---- equalizer + mono downmix ----

// DZEQJSON returns the equalizer state:
// {enabled,mono,preampDb,gainsDb:[10],preset,bands:[10],presets:[...]}.
//
//export DZEQJSON
func DZEQJSON() *C.char {
	st, _ := engine.EQ()
	return jsonStr(st, nil)
}

// DZSetEQJSON applies a partial EQ update with optional keys enabled, mono, preampDb,
// gainsDb ([10]), preset, band ({"index","gainDb"}). 1 on success, 0 when a key fails.
//
//export DZSetEQJSON
func DZSetEQJSON(js *C.char) C.int { return cBool(engine.SetEQJSON(C.GoString(js))) }

// DZClearPreload discards a preloaded next track; call it when the upcoming track
// changes (shuffle or repeat toggled) so a stale preload is not swapped in.
//
//export DZClearPreload
func DZClearPreload() { engine.ClearPreload() }

// ---- engine queue sync (GUI queue -> engine) ----

// DZQueueSet replaces the engine queue with the GUI's (a JSON array of wire tracks,
// "[]" clears) and resets the cursor to 0. Once the cursor matches the playing track
// the engine owns auto-advance. 1 on success, 0 on a parse error.
//
//export DZQueueSet
func DZQueueSet(js *C.char) C.int { return ok(engine.QueueSet(C.GoString(js))) }

// DZQueueAppend adds a JSON array of tracks to the end of the engine queue; the cursor
// stays put and DZQueueVersion bumps when anything was added. 1 on success, 0 on a
// parse error (queue unchanged).
//
//export DZQueueAppend
func DZQueueAppend(js *C.char) C.int { return ok(engine.QueueAppend(C.GoString(js))) }

// DZQueueSetIndex moves the engine queue's cursor to i (clamped). Call it when the GUI
// changes the playing row so the engine can own auto-advance.
//
//export DZQueueSetIndex
func DZQueueSetIndex(i C.int) { engine.QueueSetIndex(int(i)) }

// DZQueueIndex returns the engine queue's cursor (-1 when empty), so a GUI can resync
// after an engine-driven advance.
//
//export DZQueueIndex
func DZQueueIndex() C.int { return C.int(engine.QueueIndex()) }

// DZQueueVersion returns a counter bumped on every engine-queue content change (not on
// cursor moves), so a GUI pulls DZQueueJSON only after a remote edit.
//
//export DZQueueVersion
func DZQueueVersion() C.longlong { return C.longlong(engine.QueueVersion()) }

// DZQueueJSON returns the engine queue as {"version":N,"index":I,"tracks":[...]}.
// Release with DZFree.
//
//export DZQueueJSON
func DZQueueJSON() *C.char { return cJSON(engine.QueueJSON()) }

// ---- engine queue edits (GUI Up-Next) ----

// DZQueueRemove removes the track at index i from the engine queue (not the playing
// row); when routed it forwards to the Connect device. Resync via DZQueueVersion.
//
//export DZQueueRemove
func DZQueueRemove(i C.int) { _ = engine.QueueRemove(int(i)) }

// DZQueueMove moves the track at `from` to `to`; cursor, history and shuffle cycle
// follow it. Forwards to a routed Connect device and bumps the version.
//
//export DZQueueMove
func DZQueueMove(from, to C.int) { _ = engine.QueueMove(int(from), int(to)) }

// DZQueuePlay replaces the queue with js's rows (DZQueueSet's shape) and plays the row at
// start, as DZPlayItem reports (1 started, 0 failed: DZLastErrorJSON, 2 superseded).
//
//export DZQueuePlay
func DZQueuePlay(js *C.char, start C.int) C.int {
	return C.int(engine.QueuePlay(C.GoString(js), int(start)))
}

// DZQueueJump plays the queue's row at index, as DZPlayItem reports.
//
//export DZQueueJump
func DZQueueJump(index C.int) C.int { return C.int(engine.QueueJump(int(index))) }

// DZNext and DZPrevious step the queue (shuffle and repeat applied) and play; Previous
// restarts a track played 3 s or more. Blocking: off the UI thread.
//
//export DZNext
func DZNext() { engine.Next() }

//export DZPrevious
func DZPrevious() { engine.Previous() }

// DZQueueResumeMS is where the restored current row starts when played, 0 when none waits.
//
//export DZQueueResumeMS
func DZQueueResumeMS() C.longlong { return C.longlong(engine.QueueResumeMS()) }

// DZQueueInsertNext inserts one wire track or a JSON array of them right after the
// playing row, drops the preloaded next and bumps the version.
//
//export DZQueueInsertNext
func DZQueueInsertNext(js *C.char) { engine.QueueInsertNext(C.GoString(js)) }

// ---- what a row can do, decided by the engine for every host ----
//
// Every list the engine hands a host gives each row its "kind" ("track", "episode", "live" a
// radio station, "album", ...). A queue row is acted on by its place (list "queue", its index
// and the id the host shows there, so a queue that changed meanwhile refuses); any other row,
// a history row too, by its kind; the playing item by the Now calls.

// DZRefusal returns why an item of kind refuses action ("live": not for a radio station), ""
// when it allows it. Release with DZFree.
//
//export DZRefusal
func DZRefusal(kind, action *C.char) *C.char {
	return C.CString(engine.Refusal(C.GoString(kind), C.GoString(action)))
}

// DZRefusalText is a refusal's reason as the one sentence every host shows, in the language
// of locale ("fr", "zh-Hans"; "" the engine's current language). Release with DZFree.
//
//export DZRefusalText
func DZRefusalText(reason, locale *C.char) *C.char {
	return C.CString(engine.RefusalText(C.GoString(reason), C.GoString(locale)))
}

// DZNowRefusal is the playing item's reason to refuse action, "" when it allows it. Release
// with DZFree.
//
//export DZNowRefusal
func DZNowRefusal(action *C.char) *C.char { return C.CString(engine.NowRefusal(C.GoString(action))) }

// DZHeartKey is the favorites key an item's heart likes (the playing station's: its song as a
// track; "" when none). Release with DZFree.
//
//export DZHeartKey
func DZHeartKey(kind, id *C.char) *C.char {
	return C.CString(engine.HeartKey(C.GoString(kind), C.GoString(id)))
}

// DZItemKey is an item's key in the favorites set (DZFavoriteKeysJSON's keys): "track:<id>",
// "livestream:<id>" for a station, "<kind>:<id>" for the rest. Release with DZFree.
//
//export DZItemKey
func DZItemKey(kind, id *C.char) *C.char {
	return C.CString(engine.ItemKey(C.GoString(kind), C.GoString(id)))
}

// DZItemShareURL is an item's deezer.com link. Release with DZFree.
//
//export DZItemShareURL
func DZItemShareURL(kind, id *C.char) *C.char {
	return C.CString(engine.ItemShareURL(C.GoString(kind), C.GoString(id)))
}

// DZPlayItem plays an item as what it is (a station from the live edge, an episode, a track):
// 1 started, 0 failed, 2 when a newer play took over first.
//
//export DZPlayItem
func DZPlayItem(kind, id *C.char, durationMS C.longlong) C.int {
	return C.int(engine.PlayItem(C.GoString(kind), C.GoString(id), int64(durationMS)))
}
