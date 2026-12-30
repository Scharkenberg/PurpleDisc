// Package pdmobile exposes the Purple Disc engine to gomobile for native Android and iOS
// apps (gomobile bind -target=android ./mobile). Browse calls return JSON strings; the
// engine plays the queue and advances it, the app follows on FinishedCount.
package pdmobile

import (
	"fmt"
	"path/filepath"
	"time"

	"github.com/Scharkenberg/PurpleDisc/v4/internal/bridge"
	"github.com/Scharkenberg/PurpleDisc/v4/internal/config"
	"github.com/Scharkenberg/PurpleDisc/v4/internal/engine"
	"github.com/Scharkenberg/PurpleDisc/v4/internal/pagetrackers"
	"github.com/Scharkenberg/PurpleDisc/v4/internal/translit"
	"github.com/Scharkenberg/PurpleDisc/v4/internal/update"
	"github.com/Scharkenberg/PurpleDisc/v4/internal/version"
)

// Version is the engine/app version (single source: internal/version).
const Version = version.Number

// The engine advances the queue (the app follows on FinishedCount), and the app has a
// Connect host switch (ConnectHostSetEnabled).
func init() {
	engine.SetHostAdvances(false) // the engine plays the queue (and advances it)
	engine.SetConnectHostSwitch(true)
}

func jstr(v any, err error) string { return string(engine.ReplyJSON(v, err)) }

func ok(err error) bool { return err == nil }

// ---- lifecycle ----

// SetDataDir points the engine's config at dir, an app-private, persistent directory
// (Android: getFilesDir(); iOS: Application Support). Call it once at startup before
// Init, since os.UserConfigDir is not such a path on Android.
func SetDataDir(dir string) {
	if dir != "" {
		config.SetBaseDir(filepath.Join(dir, "purpledisc"))
		// Where the Android app kept its queue before the engine did: taken over at sign-in.
		engine.SetLegacyQueueFile(filepath.Join(dir, "queue.json"))
	}
}

// Transliterator spells text in Latin letters by an ICU transform id, "" when it cannot.
type Transliterator interface {
	Latin(text, id string) string
}

// SetTransliterator gives the engine the system's ICU for lyrics in scripts it does not spell
// itself (Chinese, Arabic, Hebrew, the Indic scripts, Thai). Android sets it at startup; iOS
// needs none, the engine reaches Apple's.
func SetTransliterator(t Transliterator) {
	if t == nil {
		translit.SetBackend(nil)
		return
	}
	translit.SetBackend(t.Latin)
}

// SetCacheDir points stream temp files and the default media cache at dir/purpledisc,
// the app's cache directory (Android: getCacheDir()). Call it at startup before Init on
// Android; on iOS the default is already the app's.
func SetCacheDir(dir string) {
	if dir != "" {
		config.SetCacheBaseDir(filepath.Join(dir, "purpledisc"))
	}
}

// Init logs in with the ARL and starts the engine. Returns true on success.
func Init(arl string) bool { return engine.Init(arl) }

// LoginErrorKind returns why the most recent Init failed so the UI shows a
// No-Internet retry screen instead of forcing re-auth: 0 = ok, 1 = ARL expired
// or invalid, 2 = no internet, 3 = other, 4 = no audio output device.
func LoginErrorKind() int { return engine.LoginErrorKind() }

// Logout ends the engine session: stops playback, closes the control server (dropping
// pairing sessions and same-account auth), stops Connect-host advertising and forgets
// the client. A later Init starts the services again.
func Logout() { engine.Logout() }

// CheckUpdate checks GitHub for a newer release; returns JSON
// {current, latest, hasUpdate, url, notes}, or {error, kind} when the check failed
// (offline, rate limited) so the app never says it is up to date then.
func CheckUpdate() string {
	info, err := update.Check(Version)
	return jstr(info, err)
}

// ---- account / settings ----

func Account() string { return jstr(engine.Account()) }
func UserID() string  { return engine.UserID() }

// SetQuality sets and saves the stream quality (0 MP3 128, 1 MP3 320, 2 FLAC);
// the engine keeps it with the other playback settings in playback.json and
// applies them at each Init. The other setters below save theirs alike.
func SetQuality(level int)  { engine.SetQuality(level) }
func Quality() int          { return engine.Quality() }
func SetReplayGain(on bool) { engine.SetReplayGain(on) }
func ReplayGain() bool      { return engine.ReplayGain() }
func SetGapless(on bool)    { engine.SetGapless(on) }

// SetLyricsOther turns the second lyrics source (LRCLIB) on or off; LyricsOther reads it.
func SetLyricsOther(on bool) { engine.SetLyricsOther(on) }

// CanFavorite reports whether an item has a heart (engine.CanFavorite): not a smart tracklist.
func CanFavorite(kind, id string) bool { return engine.CanFavorite(kind, id) }

// ListSort is the sort kept for a list across runs; SetListSort keeps one (engine.ListSort).
func ListSort(list string) string   { return engine.ListSort(list) }
func SetListSort(list, sort string) { engine.SetListSort(list, sort) }
func LyricsOther() bool             { return engine.LyricsOther() }

// Text is the engine's sentence for key (engine.Text) in the language of locale ("" the
// engine's own); RefusalText a refusal's.
func Text(key, locale string) string           { return engine.Text(key, locale) }
func RefusalText(reason, locale string) string { return engine.RefusalText(reason, locale) }
func Gapless() bool                            { return engine.Gapless() }
func SetCrossfadeMS(ms int)                    { engine.SetCrossfadeMS(ms) }
func CrossfadeMS() int                         { return engine.CrossfadeMS() }

// SetSingleDevice turns single-device playback on (default) or off and saves it: when
// on, playback pauses as another session of the account starts a track, and local
// starts are announced so those sessions pause.
func SetSingleDevice(on bool) { engine.SetSingleDevice(on) }

// AfterSearch is what follows a track played from search results: "results" the results
// after it in their order (the default), "none" nothing, "radio" the track's song radio.
// SetAfterSearch sets and saves it (another value is "results").
func AfterSearch() string        { return engine.AfterSearch() }
func SetAfterSearch(mode string) { engine.SetAfterSearch(mode) }

// Autoplay reports whether the last track's mix follows the end of a queue (on by default);
// SetAutoplay sets and saves it.
func Autoplay() bool      { return engine.Autoplay() }
func SetAutoplay(on bool) { engine.SetAutoplay(on) }
func SingleDevice() bool  { return engine.SingleDevice() }

// SearchPicked is SearchPick's answer: play rows From to To (excluded), starting at the
// picked row; Radio: under the track's mix context ("track_mix_contextual", its id), which
// the engine tops up behind it.
type SearchPicked struct {
	From, To int
	Radio    bool
}

// SearchPick shapes the play of row index of a search's n tracks by AfterSearch.
func SearchPick(index, n int) *SearchPicked {
	f, t, radio := engine.SearchPick(index, n)
	return &SearchPicked{From: f, To: t, Radio: radio}
}

// SessionExpired reports that Deezer refused the signed-in account's ARL since
// it signed in: the host asks for a new sign-in.
func SessionExpired() bool { return engine.SessionExpired() }

// SetListenContext sets the page type ("playlist_page", "album_page", ...) and id that
// Deezer's listen log gets for every start until the next call; "" for both clears it.
func SetListenContext(pageType, id string) { engine.SetListenContext(pageType, id) }

// ElsewhereJSON returns what another session of the account plays as {"track",
// "sinceMs", "untilMs"} ("{}" when none since login; no "track" for an unnamed track).
// ElsewhereVersion changes exactly when that payload changes.
func ElsewhereJSON() string   { return engine.ElsewhereJSON() }
func ElsewhereVersion() int64 { return engine.ElsewhereVersion() }

// ProfilesJSON lists the Family plan's members this sign-in may enter, as
// [{"userId","name","picture","isKid","isAdmin","current"}]; "[]" without a Family plan.
func ProfilesJSON() string { return engine.ProfilesJSON() }

// TrackerBlocked reports whether url, asked for by one of Deezer's pages in the app (not
// navigated to: mainFrame false), goes to an advertising, analytics, A/B testing or survey service.
func TrackerBlocked(url string, mainFrame bool) bool { return pagetrackers.Blocked(url, mainFrame) }

// TrackerRulesJSON is the same list as WebKit content-blocker rules (WKContentRuleList).
func TrackerRulesJSON() string { return pagetrackers.ContentRules() }

// SwitchProfile signs in again as the Family profile userID ("" = the account's own) and keeps
// the choice; false when it failed (the session before it is back).
func SwitchProfile(userID string) bool { return engine.SwitchProfile(userID) }

// SetSleepTimer arms the sleep timer: pause after `minutes` (with a fade-out), or
// when the current track ends if endOfTrack != 0 (minutes ignored). minutes <= 0
// with endOfTrack == 0 cancels it.
func SetSleepTimer(minutes int, endOfTrack int) { engine.SetSleepTimer(minutes, endOfTrack != 0) }

// CancelSleepTimer disarms the sleep timer.
func CancelSleepTimer() { engine.CancelSleepTimer() }

// SleepActive reports whether a sleep timer is armed (1) or not (0).
func SleepActive() int { return oneIf(engine.SleepActive()) }

// SleepEndOfTrack reports whether the armed timer is end-of-track mode (1/0).
func SleepEndOfTrack() int { return oneIf(engine.SleepEndOfTrack()) }

func oneIf(b bool) int {
	if b {
		return 1
	}
	return 0
}

// SleepRemainingMS returns milliseconds until the timer fires (0 if none).
func SleepRemainingMS() int64 { return engine.SleepRemainingMS() }

// Preload records trackID to follow the current track (gapless or crossfade), with the
// synced queue's length for it; it is fetched once max(30 s, crossfade + 20 s) remain.
// A new request replaces it; no-op when routed.
func Preload(id string) { engine.Preload(id, 0) }

// ClearPreload discards a preloaded next track. Call it when the upcoming track changes
// (shuffle/repeat toggled, queue edited) so a stale preload is not swapped in.
func ClearPreload() { engine.ClearPreload() }

// ---- browse ----

func Favorites() string { return jstr(bridge.Tracks(engine.LikedTracks())) }

// LibraryJSON returns the account's favorite albums ({"albums":[...]}),
// artists ({"artists":[...]}) or podcasts ({"podcasts":[...]}) by kind
// ("album", "artist", "podcast"), newest first.
func LibraryJSON(kind string) string { return string(engine.LibraryJSON(kind)) }

// SetFavorite adds (on) or removes an album, artist, playlist or podcast (kind
// "album", "artist", "playlist", "podcast") from the favorites.
func SetFavorite(kind, id string, on bool) bool { return ok(engine.SetFavorite(kind, id, on)) }

// SetRecommendationBan stops (on) or allows again a track ("track") or an
// artist ("artist") in the account's recommendations.
func SetRecommendationBan(kind, id string, on bool) bool {
	return ok(engine.SetRecommendationBan(kind, id, on))
}

// SearchHistoryJSON returns the account's search history, newest first, at
// most n: [{"type":"Track","id":"..."},...].
func SearchHistoryJSON(n int) string { return jstr(engine.SearchHistory(n)) }

// AddSearchHistory records that an item (type "Track", "Album", "Artist",
// "Playlist", "Podcast", "PodcastEpisode", "Livestream") was picked from a
// search.
func AddSearchHistory(typ, id string) bool { return ok(engine.AddSearchHistory(typ, id)) }

// ClearSearchHistory empties the account's search history and the queries this
// device kept for it.
func ClearSearchHistory() bool { return ok(engine.ClearSearchHistory()) }

// SearchQueriesJSON returns up to n queries the account searched for on this device,
// newest first: [{"q":"daft punk"},...]. Works offline.
func SearchQueriesJSON(n int) string { return string(engine.ReplyJSON(engine.SearchQueries(n), nil)) }

// AddSearchQuery records q as the newest query.
func AddSearchQuery(q string) bool { return ok(engine.AddSearchQuery(q)) }

// RemoveSearchQuery forgets q.
func RemoveSearchQuery(q string) bool { return ok(engine.RemoveSearchQuery(q)) }

// ---- the calls the desktop library has (corelib), for the same features ----

// ReorderPlaylist sets the order of a playlist the account owns (idsJSON: a JSON array of
// track ids).
func ReorderPlaylist(id, idsJSON string) bool { return ok(engine.ReorderPlaylist(id, idsJSON)) }

// TrackInfoJSON returns a track's credits and details with its loudness and, playing, the
// player's volume (engine.TrackDetails).
func TrackInfoJSON(id string) string { return jstr(engine.TrackDetails(id)) }

// SetExplicitLevel saves the explicit-content level (one of ExplicitJSON's available).
func SetExplicitLevel(level string) bool { return ok(engine.SetExplicitLevel(level)) }

// MediaCacheMaxAgeDays is how many days a cached track may stay unplayed (0: any age).
func MediaCacheMaxAgeDays() int { return engine.MediaCacheMaxAgeDays() }

// SetMediaCacheMaxAgeDays saves that age (<= 0: no limit) and applies it at once.
func SetMediaCacheMaxAgeDays(days int) bool { return ok(engine.Caches().SetMaxAgeDays(days)) }

// ControlConfigJSON returns the remote-control settings: {enabled, addr, hasToken, lan, running}.
func ControlConfigJSON() string { return jstr(engine.ControlConfig(), nil) }

// SetControlConfig saves the remote-control settings and applies them.
func SetControlConfig(enabled bool, addr, token string) {
	engine.SetControlConfig(enabled, addr, token)
}

// DownloadUpdate writes the release package at url to path, checked against its SHA-256
// (hex): {} or {error}. Blocking; UpdateProgress reports it meanwhile.
func DownloadUpdate(url, sum, path string) string {
	return jstr(struct{}{}, update.Download(url, sum, path))
}

// UpdateProgress is the running DownloadUpdate's progress in percent, 0 while its size is unknown.
func UpdateProgress() int {
	done, total := update.Progress()
	if total == 0 {
		return 0
	}
	return int(done * 100 / total)
}

// ArtistAlbumsJSON returns an artist's albums from index on: {albums, next} (next: 0 at the end).
func ArtistAlbumsJSON(id string, index int) string {
	return jstr(bridge.ArtistAlbums(engine.ArtistAlbums(id, index)))
}

// CancelOffline stops the running offline fetches; the pins stay and resume later.
func CancelOffline() { engine.CancelOffline() }

// NowRefusal is the playing item's reason to refuse action, "" when it allows it.
func NowRefusal(action string) string { return engine.NowRefusal(action) }

// EpisodeBookmarksJSON returns the account's podcast bookmarks by episode id:
// {"<id>":{"offset":754,"heard":false},...} (seconds).
func EpisodeBookmarksJSON() string { return jstr(engine.EpisodeBookmarks()) }

// MarkEpisodePlayed marks an episode as played, or as not played.
func MarkEpisodePlayed(id string, played bool) bool { return ok(engine.MarkEpisodePlayed(id, played)) }

// SetPlaybackSpeed sets the speed episodes play at, from 0.5 to 2 (1 is
// normal), at once when an episode plays; songs play at normal speed.
func SetPlaybackSpeed(speed float64) { engine.SetPlaybackSpeed(speed) }

// PlaybackSpeed returns the speed episodes play at.
func PlaybackSpeed() float64 { return engine.PlaybackSpeed() }

// PlaylistDetailsJSON returns a playlist's details:
// {"id","title","description","isPrivate","isCollaborative","ownerId"}.
func PlaylistDetailsJSON(id string) string { return jstr(engine.PlaylistDetails(id)) }

// UpdatePlaylist changes a playlist the account owns: changeJSON holds the
// fields to change ({"title","description","isPrivate","isCollaborative"}).
func UpdatePlaylist(id, changeJSON string) bool { return ok(engine.UpdatePlaylist(id, changeJSON)) }

// BestResultJSON returns a search's best result, {"type","id","title",
// "subtitle","picture"}, or {} when it has none.
func BestResultJSON(query string) string { return string(engine.BestResultJSON(query)) }

// PinnedJSON returns what the account pinned to Home, in its order:
// {"items":[{"type","id","title","subtitle","picture"},...]}.
func PinnedJSON() string { return jstr(bridge.Items(engine.Pinned())) }

// SetPinned pins an item to Home or unpins it (type "Album", "Artist",
// "Playlist", "Podcast", "Track"): 1 on success, 2 when Home holds no more,
// 0 on another failure.
func SetPinned(typ, id string, on bool) int { return engine.SetPinned(typ, id, on) }

// FavoriteKeysJSON returns the account's favorites as one JSON array ("track:<id>",
// "album:<id>", "artist:<id>", "playlist:<id>", "podcast:<id>", "own:<id>" for its own
// playlists); "null" while they are not read.
func FavoriteKeysJSON() string { return string(engine.FavoriteKeysJSON()) }

// FavoritesVersion moves on every change to FavoriteKeysJSON's set.
func FavoritesVersion() int64 { return int64(engine.FavoritesVersion()) }

// ExplicitJSON returns the account's explicit-content setting:
// {"level":"explicit_display","available":[...],"canEdit":true}.
func ExplicitJSON() string { return jstr(engine.Explicit()) }

func Playlists() string { return jstr(bridge.Playlists(engine.Playlists())) }

// PlaylistTracks lists a playlist's tracks; a pinned playlist is kept in
// step with the list.
func PlaylistTracks(id string) string {
	return jstr(engine.PlaylistTracksReply(id))
}

// AlbumTracks lists an album's tracks; a pinned album is kept in step with
// the list.
func AlbumTracks(id string) string {
	return jstr(engine.AlbumTracksReply(id))
}

// Flow returns a batch of the account's Flow, or of one of its moods (a
// FlowMoodsJSON id; "" for Flow itself): {tracks:[...]}.
func Flow(mood string) string { return jstr(bridge.Tracks(engine.Flow(mood))) }

// TrackMixJSON returns a "song radio" mix seeded from a track (the seed kept as
// the first entry): {tracks:[...]} in the shared wire shape, mirroring Flow.
func TrackMixJSON(id string) string { return jstr(bridge.Tracks(engine.TrackMix(id))) }

// FlowMoodsJSON lists Flow's moods: [{"id","title"},...].
func FlowMoodsJSON() string { return jstr(engine.FlowMoods()) }

// ArtistMixJSON returns an "artist radio" mix seeded from an artist:
// {tracks:[...]} in the shared wire shape, mirroring Flow.
func ArtistMixJSON(id string) string { return jstr(bridge.Tracks(engine.ArtistMix(id))) }
func ArtistProfile(id string) string { return jstr(bridge.ArtistPage(engine.ArtistProfile(id))) }
func Lyrics(id string) string        { return jstr(bridge.Lyrics(engine.Lyrics(id))) }

func Search(q string) string { return string(engine.SearchJSON(q)) }
func Charts() string         { return string(engine.ChartsJSON()) }

// Genres returns {"genres":[{"id","name"}]}, "All" (id "0") first.
func Genres() string { return string(engine.GenresJSON()) }

// GenreCharts returns a genre's charts like Charts ("0": all genres).
func GenreCharts(id string) string { return string(engine.GenreChartsJSON(id)) }

// Home returns the Home sections (chart top tracks and albums, the user's playlists) in
// one call, like corelib DZHomeJSON. A section that fails comes back empty.
func Home() string { return string(engine.HomeJSON()) }

// ---- podcasts ----

func SearchPodcasts(q string) string   { return jstr(bridge.Podcasts(engine.SearchPodcasts(q))) }
func PodcastEpisodes(id string) string { return jstr(bridge.Episodes(engine.PodcastEpisodes(id))) }

// ---- library writes ----

func AddFavorite(id string) bool    { return ok(engine.SetTrackLiked(id, true)) }
func RemoveFavorite(id string) bool { return ok(engine.SetTrackLiked(id, false)) }
func AddToPlaylist(playlistID, trackID string) bool {
	return ok(engine.AddToPlaylist(playlistID, trackID))
}
func RemoveFromPlaylist(playlistID, trackID string) bool {
	return ok(engine.RemoveFromPlaylist(playlistID, trackID))
}

// RemoveFromPlaylistAll removes the tracks of idsJSON (a JSON array of ids) from a playlist.
func RemoveFromPlaylistAll(playlistID, idsJSON string) bool {
	return ok(engine.RemoveFromPlaylistAll(playlistID, bridge.IDs(idsJSON)))
}

// ImportPlaylistCSV creates playlist title from CSV text: {playlistId, matched, unmatched:[...]}.
func ImportPlaylistCSV(data, title string) string { return jstr(engine.ImportPlaylistCSV(data, title)) }

// PlaylistCleanup is what a playlist could lose: {duplicates:[track], unavailable:[track]}.
func PlaylistCleanup(id string) string { return jstr(engine.PlaylistCleanup(id)) }

// HistoryCSV is the local listening history as CSV, "" when there is none.
func HistoryCSV() string {
	s, _ := engine.HistoryCSV()
	return s
}

// QRPNG is a size×size PNG of text's QR code, nil when text does not fit one.
func QRPNG(text string, size int) []byte { return engine.QRPNG(text, size) }

// ---- live radio ----

// RadioJSON is the Radio page: {favorites:[station], sections:[{title, stations:[station]}]},
// a station being {id,name,country,picture,playable,...}; favorites (kept on this device)
// first, then Deezer's rows for the account's country.
func RadioJSON() string { return jstr(engine.RadioPage()) }

// SearchStationsJSON is up to n stations matching query, as a JSON array.
func SearchStationsJSON(query string, n int) string { return jstr(engine.SearchStations(query, n)) }

// AddCollectionToPlaylist adds every playable track of an album or a playlist (kind "album"
// or "playlist") to playlistID in one request: the count added, -1 on failure.
func AddCollectionToPlaylist(kind, id, playlistID string) int {
	n, err := engine.AddCollectionToPlaylist(kind, id, playlistID)
	if err != nil {
		return -1
	}
	return n
}

// QueueCollection queues every playable track of an album or a playlist after the playing one
// (next) or as Add to queue does; with nothing queued it plays them. The count queued, -1 on
// failure. The host follows the engine queue by QueueVersion.
func QueueCollection(kind, id string, next bool) int {
	n, err := engine.QueueCollection(kind, id, next)
	if err != nil {
		return -1
	}
	return n
}

// CreatePlaylist creates a playlist with the tracks of idsJSON (a JSON array
// of ids; "" or "[]" for none) and returns {"id":"..."}.
func CreatePlaylist(title, idsJSON string) string {
	return jstr(bridge.CreatedPlaylist(engine.CreatePlaylist(title, bridge.IDs(idsJSON))))
}
func RenamePlaylist(id, title string) bool { return ok(engine.RenamePlaylist(id, title)) }
func DeletePlaylist(id string) bool        { return ok(engine.DeletePlaylist(id)) }

// ---- playback ----

// ---- downloads (premium-only, full track to disk) ----

// DownloadTrack saves trackID into destDir ("" = DownloadDir) and returns
// {"path":"..."} or {"error":"..."}. It blocks, so call it off the UI thread. Premium
// only.
func DownloadTrack(trackID, destDir string) string {
	return string(engine.DownloadTrackJSON(trackID, destDir))
}

// DownloadAlbum saves every track of albumID not yet in DownloadDir and returns
// {"saved":N,"failed":N,"dir":"...","error":""}. It blocks (call it off the UI thread)
// and is premium only, like DownloadTrack.
func DownloadAlbum(id string) string { return jstr(engine.DownloadAlbum(id)) }

// DownloadPlaylist downloads every track of playlistID to the shared download
// folder and returns the same batch summary as DownloadAlbum.
func DownloadPlaylist(id string) string { return jstr(engine.DownloadPlaylist(id)) }

// DownloadStart queues a download of kind ("track", "album", "playlist") and id into the
// download folder and returns its job id (the running job of the same item, if any);
// 0 when it could not start. Jobs run one at a time.
func DownloadStart(kind, id, title string) int64 {
	j, err := engine.StartDownload(kind, id, title)
	if err != nil {
		return 0
	}
	return j
}

// DownloadJobsJSON returns the download jobs, newest first: [{"id","kind","itemId",
// "title","state" (queued|running|done|failed|canceled),"done","total","saved","failed",
// "error","dir","path"},...].
func DownloadJobsJSON() string { return jstr(engine.DownloadJobs(), nil) }

// DownloadJobsVersion moves whenever a job starts, progresses or ends.
func DownloadJobsVersion() int64 { return engine.DownloadJobsVersion() }

// DownloadCancel stops job id (a batch between tracks); false when it had ended.
func DownloadCancel(id int64) bool { return engine.CancelDownload(id) }

// DownloadDir returns the current download folder (env/config/default).
func DownloadDir() string { return engine.DownloadDir() }

// SetDownloadDir saves downloads to dir (\"\" the platform's folder): the phone offers its own
// storage and a memory card's app folder.
func SetDownloadDir(dir string) bool { return ok(engine.SetDownloadDir(dir)) }

// MediaCacheMB returns the on-disk raw-stream cache budget in megabytes
// (media.json; 0 = cache disabled, the default).
func MediaCacheMB() int { return engine.MediaCacheMB() }

// SetMediaCacheMB saves the cache budget in MB and applies it: a lower budget evicts
// the least recent tracks, <= 0 removes all unpinned tracks and stops caching. Pinned
// tracks are outside the budget.
func SetMediaCacheMB(mb int) bool { return ok(engine.Caches().SetMB(mb)) }

// MediaCacheStatsJSON returns {"entries","bytes","pinnedBytes","maxBytes","dir"}: bytes
// includes pinned tracks, maxBytes 0 means off, dir is the chosen folder (the cache is
// its purpledisc-cache subfolder).
func MediaCacheStatsJSON() string { return jstr(engine.Caches().Stats(), nil) }

// ClearMediaCache removes every cached track not pinned; includePinned also
// removes the tracks kept for offline use, the pins of every account with
// them. Returns 1 on success, 0 on failure.
func ClearMediaCache(includePinned int) int {
	if engine.ClearCache(includePinned != 0) != nil {
		return 0
	}
	return 1
}

// IsPreview reports whether the current track is Deezer's 30-second preview (the
// free-account fallback) rather than the full stream.
func IsPreview() bool { return engine.IsPreview() }

// SetAdsDisabled turns free-tier play reporting (log.listen) off or on and saves it.
// Reporting credits artists and drives the ad schedule; disabling it is the user's own
// risk. Paid accounts are unaffected.
func SetAdsDisabled(disabled bool) bool { return ok(engine.SetAdsDisabled(disabled)) }

// AdsDisabled reports whether the free-tier ads/play-reporting opt-out is on.
func AdsDisabled() bool { return engine.AdsDisabled() }

func Pause()       { engine.Pause() }
func Resume()      { engine.Resume() }
func TogglePause() { engine.TogglePause() }
func Stop()        { engine.Stop() }

// SetOutputSuspended suspends (true) or resumes (false) the local audio device while
// keeping playback state, for audio-focus handling. It never routes to a Connect
// device.
func SetOutputSuspended(on bool) {
	if p := engine.Player(); p != nil {
		_ = p.SetOutputSuspended(on)
	}
}
func Seek(ms int64) { engine.Seek(ms) }

// SetBackground tells the engine whether the app is out of sight (engine.SetBackground).
func SetBackground(on bool) { engine.SetBackground(on) }

// ReopenOutput opens the audio output afresh once a new route (headphones connected or gone)
// has settled; false without a player or when no output opens.
func ReopenOutput() bool {
	p := engine.Player()
	return p != nil && p.ReopenOutput() == nil
}

func SetVolume(v float64) { engine.SetVolume(v) }
func Volume() float64     { return engine.Volume() }

// LastErrorJSON is {"error":"...","network":bool}, as corelib's DZLastErrorJSON.
func LastErrorJSON() string { return string(engine.LastErrorJSON()) }

// State is the playback state: 0 stopped, 1 loading, 2 playing, 3 paused, 4 errored.
func State() int        { return engine.State() }
func PositionMS() int64 { return engine.PositionMS() }
func DurationMS() int64 { return engine.DurationMS() }
func Format() string    { return engine.Format() }

// FormatChip is the chip every app shows for the playing stream: its codec ("MP3", "FLAC",
// "AAC"), "" when nothing plays.
func FormatChip() string { return engine.FormatChip() }

// FormatDetailsJSON is the format panel's facts: {label, codec, detail, setting, live, preview}.
func FormatDetailsJSON() string { return string(engine.DetailsJSON()) }
func FinishedCount() int        { return engine.FinishedCount() }

// NowPlaying returns the track actually playing (remote when routed, else
// local), "{}" when nothing plays.
func NowPlaying() string { return engine.NowPlayingJSON() }

// NowPlayingVersion returns a counter that moves exactly when NowPlaying's
// result changes: poll it and fetch NowPlaying only then.
func NowPlayingVersion() int64 { return engine.NowPlayingVersion() }

// ---- engine queue sync (app queue -> engine) ----

// SetQueueJSON replaces the engine queue with the app's (a JSON array of wire tracks,
// "[]" clears) and resets the cursor to 0; follow with SetQueueIndex. Returns an error
// on a parse failure.
func SetQueueJSON(js string) error { return engine.QueueSet(js) }

// AppendQueueJSON adds a JSON array of tracks to the end of the engine queue; the
// cursor stays and QueueVersion bumps when anything was added. Returns an error on a
// parse failure (queue unchanged).
func AppendQueueJSON(js string) error { return engine.QueueAppend(js) }

// SetQueueIndex aligns the engine queue's cursor to i (clamped; no-op when the
// queue is empty). Call it whenever the app changes the playing row so the
// engine queue tracks what is audible.
func SetQueueIndex(i int) { engine.QueueSetIndex(i) }

// QueueIndex returns the engine queue's cursor (-1 when empty/unsynced), so the
// app can resync its own cursor after an engine-driven move (remote
// /next|/prev, gapless promote).
func QueueIndex() int { return engine.QueueIndex() }

// QueueVersion returns a counter bumped on every engine-queue content change (not on
// cursor moves), so the app pulls QueueJSON only after a remote edit.
func QueueVersion() int64 { return int64(engine.QueueVersion()) }

// QueueJSON returns the engine queue as {"version":N,"index":I,"tracks":[..]}
// (tracks in the shared wire shape), so the app can adopt remote queue edits.
func QueueJSON() string { return string(engine.QueueJSON()) }

// OwnPlaylistsJSON is the account's own playlists, {"playlists":[...]}: Add to playlist's list.
func OwnPlaylistsJSON() string { return jstr(bridge.Playlists(engine.OwnPlaylists())) }

// TrackProblemsJSON is Report a problem's choices, [{code, label}], labels in locale's language.
func TrackProblemsJSON(locale string) string { return jstr(engine.TrackProblems(locale), nil) }

// ChoicesJSON is the values a setting offers (engine.Choices) as a JSON array; SleepChoice the
// sleep choice a running timer shows as.
func ChoicesJSON(name string) string { return jstr(engine.Choices(name), nil) }
func SleepChoice() float64           { return engine.SleepChoice() }

// QueuePlay replaces the queue with js's rows and plays the row at start; QueueJump plays the
// row at index; both report as PlayItem does. Next and Previous step the queue and play.
// QueueResumeMS is where the restored current row starts, 0 when none waits.
func QueuePlay(js string, start int) int { return int(engine.QueuePlay(js, start)) }
func QueueJump(index int) int            { return int(engine.QueueJump(index)) }
func Next()                              { engine.Next() }
func Previous()                          { engine.Previous() }
func QueueResumeMS() int64               { return engine.QueueResumeMS() }

// QueueRemove removes the track at index from the engine queue (if valid and
// not the playing row); routed to a Connect device, the edit goes to it.
func QueueRemove(index int) { _ = engine.QueueRemove(index) }

// QueueMove reorders the engine queue (from -> to). Cursor/history follow.
// from==to and out-of-range are no-ops.
func QueueMove(from, to int) { _ = engine.QueueMove(from, to) }

// QueueInsertNext inserts the track or tracks described by trackJSON (a single
// wire track object or an array of them) right after the current row, in
// order. Bumps the version.
func QueueInsertNext(trackJSON string) { engine.QueueInsertNext(trackJSON) }

// ---- network helper (cover art) ----

// CoverTint returns the dominant color of a cover URL's picture: {"color":"#rrggbb"}, or
// {"error"}. Blocking on the first read of a cover.
func CoverTint(url string) string { return string(engine.ReplyJSON(engine.CoverTint(url))) }

// CoverWash returns a cover URL's dominant color and the most of it that may lie over
// surface while text (both "#rrggbb") keeps a contrast of 4.5:1 on the mix:
// {"color":"#rrggbb","alpha":0 to 0.45}, or {"error"}. Blocking on the first read of a cover.
func CoverWash(url, surface, text string) string {
	return string(engine.ReplyJSON(engine.CoverWash(url, surface, text)))
}

// Fetch downloads raw bytes (e.g. cover art); nil on any failure and in offline mode.
func Fetch(url string) []byte {
	b, err := engine.Fetch(url)
	if err != nil {
		return nil
	}
	return b
}

// ---- Purple Disc Connect (controller side) ----

// SetClientInfo overrides the advertised client id + device label (before Init).
func SetClientInfo(clientName, device string) { engine.SetClientInfo(clientName, device) }

// DiscoverDevices returns LAN + configured Connect devices as a JSON array.
func DiscoverDevices(timeoutMS int) string {
	if timeoutMS <= 0 {
		timeoutMS = 700
	}
	return jstr(engine.DiscoverDevices(time.Duration(timeoutMS)*time.Millisecond), nil)
}

// ConnectDevice routes playback to the device at addr ("host", "host:port" or
// a URL). Stops local playback (audio moves to the device). Returns true on
// success.
func ConnectDevice(addr string) bool { return engine.ConnectDevice(addr) }

// TakeOverJSON finds the Purple Disc host of the account on the LAN that plays trackID
// and returns its queue ({"tracks","index","positionMs","shuffle","repeat"}), for
// playing it on here; "" when no host plays it.
func TakeOverJSON(trackID string) string { return engine.TakeOverJSON(trackID) }

// DisconnectDevice returns control to local playback. Stops the remote device
// (so it doesn't keep playing unattended) before clearing the connection.
func DisconnectDevice() { engine.DisconnectDevice() }

// ConnectedDevice returns the connected device address ("" if local).
func ConnectedDevice() string { return engine.ConnectedDevice() }

// SetRepeat sets the repeat mode (0 off, 1 all, 2 one) on the engine queue. It is not
// forwarded to a Connect device, whose single-track queue would loop.
func SetRepeat(mode int) { engine.SetRepeat(mode) }

// GetRepeat returns the engine queue's repeat mode ("off"|"all"|"one"), also
// while routed to a Connect device (repeat is never forwarded).
func GetRepeat() string { return engine.Repeat() }

// GetShuffle reports whether shuffle is on. When routed to a Connect device it
// returns the remote host's flag (the routed snapshot); otherwise the engine
// queue's flag.
func GetShuffle() bool { return engine.Shuffle() }

// SetShuffle sets shuffle on (non-zero) or off (0). The flag is always recorded
// on the engine-side queue and forwarded to the connected remote device when
// one is selected.
func SetShuffle(on int) { engine.SetShuffle(on != 0) }

// SetShuffleHostOwned with true declares that the app owns the play order: SetShuffle
// only records the flag and never reorders the engine queue. Call before Init.
func SetShuffleHostOwned(on bool) { engine.SetShuffleHostOwned(on) }

// ---- Web remote (pairing-based phone remote) ----

// WebRemoteSetEnabled turns the web remote on (on!=0) or off. On starts the control
// server on a LAN address if needed and activates pairing; off ends pairing and
// restores the previous server unless the Connect host is on.
func WebRemoteSetEnabled(on int) { engine.WebRemoteSetEnabled(on != 0) }

// WebRemoteInfo returns a JSON string:
// {"enabled":bool,"code":"123456","url":"http://<lanip>:<port>/remote","port":<int>}.
// code and url are empty when the remote is disabled.
func WebRemoteInfo() string { return jstr(engine.WebRemoteInfo(), nil) }

// WebRemoteQRPNG returns a PNG-encoded QR code for the web remote URL, or nil
// when the remote is disabled.
func WebRemoteQRPNG() []byte { return engine.WebRemoteQRPNG() }

// ---- Purple Disc Connect host (make this device controllable) ----

// ConnectHostSetEnabled with a nonzero on advertises this device on the LAN as a Connect target
// for the account's other devices (control server on a LAN address, same-account
// auth); 0 stops advertising. Idempotent.
func ConnectHostSetEnabled(on int) { engine.ConnectHostSetEnabled(on != 0) }

// ConnectHostInfo returns a JSON string:
// {"enabled":bool,"addr":"<lanip>:<port>","port":<int>,"name":"<account>"}.
// addr/name are empty when the Connect host is disabled.
func ConnectHostInfo() string { return jstr(engine.ConnectHostInfo(), nil) }

// ---- equalizer + mono downmix ----

// EQJSON returns the equalizer state:
// {enabled,mono,preampDb,gainsDb:[10],preset,bands:[10],presets:[...]}.
// Same wire shape as corelib's DZEQJSON so every client renders the same UI.
func EQJSON() string {
	st, ok := engine.EQ()
	if !ok {
		return jstr(nil, fmt.Errorf("engine not ready"))
	}
	return jstr(st, nil)
}

// SetEQJSON applies a partial EQ update with optional keys enabled, mono, preampDb,
// gainsDb ([10]), preset, band ({"index","gainDb"}). False when a key fails.
func SetEQJSON(js string) bool { return engine.SetEQJSON(js) }

// ---- local listening history ----

// HistoryRecentJSON returns the newest n local history entries (n <= 0: all, "[]" when
// none), as /history/recent serves them. "kind" is the row's ("track", "episode", "live" a
// station), which PlayItem replays it as.
func HistoryRecentJSON(n int) string { return string(engine.HistoryRecentJSON(n)) }

// StatsJSON returns the listening stats over period ("4w", "6m", "year", else all) as
// {seconds, tracks, artists, albums, weekdays, hours} (corelib's DZStatsJSON).
func StatsJSON(period string) string { return jstr(engine.Stats(period), nil) }

// StatsArtistsJSON returns StatsJSON's artists with their pictures, looked up over the network
// (StatsJSON gives only those already known); ask it once the page shows StatsJSON.
func StatsArtistsJSON(period string) string { return jstr(engine.StatsArtists(period), nil) }

// ---- offline music ----

// errorReply is {"error":""} for nil, else {"error":"reason"}.
func errorReply(err error) string { return string(engine.ErrorReplyJSON(err)) }

// PinOffline pins a track, album or playlist (episodes are refused) for the account and
// fetches it in the background (OfflineProgressJSON); offline, a collection's list must
// be stored already. Returns {"error":""} or {"error":"reason"}.
func PinOffline(kind, id string) string { return errorReply(engine.PinOffline(kind, id)) }

// UnpinOffline removes the account's pin of kind and id (kind "track", id "": every
// single-track pin); tracks pinned through a collection stay. Returns {"error":...}.
func UnpinOffline(kind, id string) string { return errorReply(engine.UnpinOffline(kind, id)) }

// OfflineProgressJSON returns {"active","jobs":[{"kind","id","done","total","failed",
// "error"}],"error"}. A stopped job keeps its reason until the next pin, unpin or
// cancel.
func OfflineProgressJSON() string { return string(engine.OfflineProgressJSON()) }

// OfflineCollectionsJSON returns the account's pins newest first as {"collections":
// [{"kind","id","title","cover","trackCount","fetched","pinnedAt"}]}. Single-track pins
// form one entry (kind "track", id ""); cover is a local file once stored.
func OfflineCollectionsJSON() string { return string(engine.OfflineCollectionsJSON()) }

// OfflineTracksJSON returns the tracks of the account's pin of kind and id in
// order ({"tracks":[...],"error":""}; kind "track", id "": the single-track
// pins, newest first), pictures local once stored. Needs no network.
func OfflineTracksJSON(kind, id string) string { return string(engine.OfflineTracksJSON(kind, id)) }

// OfflineIDsJSON returns {"ids":[...],"error":""}: every track the account can
// play offline (pinned and fetched).
func OfflineIDsJSON() string { return string(engine.OfflineIDsJSON()) }

// SetOfflineMode turns offline mode on or off: nothing is requested in it and
// only pinned or cached tracks play. Init turns it on when the login fails
// for want of a network.
func SetOfflineMode(on bool) { engine.SetOfflineMode(on) }

// OfflineMode reports whether offline mode is on.
func OfflineMode() bool { return engine.OfflineMode() }

// ---- what a row can do, decided by the engine for every host ----
//
// Every list the engine hands a host gives each row its "kind" ("track", "episode", "live" a
// radio station, "album", ...). A queue row is acted on by its place (list "queue", its index
// and the id the host shows there, so a queue that changed meanwhile refuses); any other row,
// a history row too, by its kind; the playing item by the Now calls.

// CapabilitiesJSON is what an item of kind can do, as a JSON array of the engine's actions
// ("lyrics", "download", "offline", "playlist", "like", "shuffle", "repeat", "seek", "radio",
// "queue").
func CapabilitiesJSON(kind string) string { return jstr(engine.Capabilities(kind), nil) }

// Refusal is why an item of kind refuses action ("live": not for a radio station), "" when
// it allows it.
func Refusal(kind, action string) string { return engine.Refusal(kind, action) }

// HeartKey is the favorites key an item's heart likes (the playing station's: its song as a
// track; "" when none).
func HeartKey(kind, id string) string { return engine.HeartKey(kind, id) }

// ItemKey is an item's key in the favorites set: "track:<id>", "livestream:<id>" for a
// station, "<kind>:<id>" for the rest.
func ItemKey(kind, id string) string { return engine.ItemKey(kind, id) }

// ItemShareURL is an item's deezer.com link.
func ItemShareURL(kind, id string) string { return engine.ItemShareURL(kind, id) }

// PlayItem plays an item as what it is. Returns as Play does.
func PlayItem(kind, id string, durationMS int64) int {
	return int(engine.PlayItem(kind, id, durationMS))
}
