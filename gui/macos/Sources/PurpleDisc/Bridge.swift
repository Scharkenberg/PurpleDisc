import Foundation
import CDeezerCore

// Core wraps the C functions exported by the Go engine (libdeezercore).
// All list/search calls return a malloc'd JSON string that must be DZFree'd.
enum Core {
    // withC passes a Swift string as a mutable C string to a Go-exported call.
    private static func withC<T>(_ s: String, _ f: (UnsafeMutablePointer<CChar>) -> T) -> T {
        s.withCString { f(UnsafeMutablePointer(mutating: $0)) }
    }

    // withC2 passes two Swift strings as C strings (e.g. playlistID + trackID).
    private static func withC2<T>(_ a: String, _ b: String,
                                  _ f: (UnsafeMutablePointer<CChar>, UnsafeMutablePointer<CChar>) -> T) -> T {
        withC(a) { pa in withC(b) { pb in f(pa, pb) } }
    }

    // takeString copies + frees a malloc'd C string (for non-JSON returns).
    private static func takeString(_ ptr: UnsafeMutablePointer<CChar>?) -> String {
        guard let p = ptr else { return "" }
        defer { DZFree(p) }
        return String(cString: p)
    }

    private static func takeJSON(_ ptr: UnsafeMutablePointer<CChar>?) -> Data? {
        guard let p = ptr else { return nil }
        defer { DZFree(p) }
        return String(cString: p).data(using: .utf8)
    }

    private static func decode<T: Decodable>(_ type: T.Type, _ data: Data?) -> T? {
        guard let data else { return nil }
        return try? JSONDecoder().decode(T.self, from: data)
    }

    // MARK: cover tint

    private struct WashReply: Decodable { let color: String; let alpha: Double }

    /// A cover's dominant color as 0xRRGGBB and how much of it may lie over surface while text
    /// (both "#rrggbb") keeps 4.5:1 (DZCoverWash); nil when its picture could not be read.
    /// Blocking on the first read of a cover.
    static func coverWash(_ url: String, surface: String, text: String) -> (rgb: UInt32, alpha: Double)? {
        let json = withC(url) { u in withC(surface) { s in withC(text) { t in takeJSON(DZCoverWash(u, s, t)) } } }
        guard let w = decode(WashReply.self, json), w.color.count == 7,
              let rgb = UInt32(w.color.dropFirst(), radix: 16) else { return nil }
        return (rgb, w.alpha)
    }

    // MARK: session

    static func initialize(arl: String) -> Bool {
        withC(arl) { DZInit($0) } == 1
    }

    /// Why the most recent `initialize` failed — only meaningful when it returned
    /// false: 0 = ok, 1 = ARL expired/invalid (re-auth needed), 2 = no internet
    /// (offer retry), 3 = other. The DZLoginErrorKind symbol lands in
    /// Clib/libdeezercore.h when `make corelib` regenerates it; the engine export
    /// already exists.
    static func loginErrorKind() -> Int { Int(DZLoginErrorKind()) }

    static var userID: String {
        guard let p = DZUserID() else { return "" }
        defer { DZFree(p) }
        return String(cString: p)
    }

    /// Human label for the current stream's actual format (e.g. "FLAC · lossless").
    static var format: String {
        guard let p = DZFormat() else { return "" }
        defer { DZFree(p) }
        return String(cString: p)
    }

    /// The chip for the playing stream ("MP3", "FLAC"): the engine's, no app splits the label.
    static var formatChip: String {
        guard let p = DZFormatChip() else { return "" }
        defer { DZFree(p) }
        return String(cString: p)
    }

    /// The format chip's panel: the stream as it plays, what its decoder found, the setting.
    static var formatDetails: FormatDetails? {
        guard let p = DZFormatDetailsJSON() else { return nil }
        defer { DZFree(p) }
        // The engine's own JSON, always well formed.
        return try! JSONDecoder().decode(FormatDetails.self, from: Data(String(cString: p).utf8))
    }

    // MARK: account

    /// Logged-in plan + entitlements; nil until login completes.
    static func account() -> Account? {
        decode(Account.self, takeJSON(DZAccountJSON()))
    }

    // MARK: browse

    static func favorites() -> [Track] {
        decode(TracksResponse.self, takeJSON(DZFavoritesJSON()))?.tracks ?? []
    }
    /// The engine's favorites set ("track:<id>", "album:<id>", ..., "own:<id>"); nil while it is
    /// not read. Its version moves on every change.
    static func favoriteKeys() -> [String]? { decode([String].self, takeJSON(DZFavoriteKeysJSON())) }
    static func favoritesVersion() -> Int64 { Int64(DZFavoritesVersion()) }
    static func playlists() -> [Playlist] {
        decode(PlaylistsResponse.self, takeJSON(DZPlaylistsJSON()))?.playlists ?? []
    }
    static func playlistTracks(_ id: String) -> [Track] {
        decode(TracksResponse.self, takeJSON(withC(id) { DZPlaylistTracksJSON($0) }))?.tracks ?? []
    }
    static func albumTracks(_ id: String) -> [Track] {
        decode(TracksResponse.self, takeJSON(withC(id) { DZAlbumTracksJSON($0) }))?.tracks ?? []
    }
    static func search(_ q: String) -> SearchResponse? {
        decode(SearchResponse.self, takeJSON(withC(q) { DZSearchJSON($0) }))
    }
    static func bestResult(_ q: String) -> SearchItem? {
        decode(SearchItem.self, takeJSON(withC(q) { DZBestResultJSON($0) })).flatMap { $0.id.isEmpty ? nil : $0 }
    }
    static func charts() -> ChartsResponse? {
        decode(ChartsResponse.self, takeJSON(DZChartsJSON()))
    }
    static func home() -> HomeResponse? {
        decode(HomeResponse.self, takeJSON(DZHomeJSON()))
    }
    static func artistTop(_ id: String) -> [Track] {
        decode(TracksResponse.self, takeJSON(withC(id) { DZArtistTopJSON($0) }))?.tracks ?? []
    }
    static func artistProfile(_ id: String) -> ArtistProfile? {
        decode(ArtistProfile.self, takeJSON(withC(id) { DZArtistProfileJSON($0) }))
    }
    static func lyrics(_ id: String) -> Lyrics? {
        decode(Lyrics.self, takeJSON(withC(id) { DZLyricsJSON($0) }))
    }

    // MARK: playback

    /// Plays an item as its kind says ("track", "episode", "live" a station from the live edge),
    /// leaving the queue the app holds as it is. False only on a failure: 2 (a newer play took
    /// over first) is not one.
    @discardableResult
    static func playItem(_ kind: String, _ id: String, durationMs: Int64) -> Bool {
        withC2(kind, id) { DZPlayItem($0, $1, Int64(durationMs)) } != 0
    }
    static func togglePause() { DZTogglePause() }
    static func stop() { DZStop() }
    static func seek(_ ms: Int64) { DZSeek(ms) }
    static func setVolume(_ v: Double) { DZSetVolume(v) }
    static var volume: Double { DZVolume() }
    static var state: PlayerState { PlayerState(rawValue: Int(DZState())) ?? .stopped }
    static var positionMs: Int64 { DZPositionMS() }
    static var durationMs: Int64 { DZDurationMS() }
    static var finishedCount: Int { Int(DZFinishedCount()) }

    // MARK: downloads

    // Downloads (premium-only) reuse the same C-string idioms as playback. The
    // DZDownload*/DZIsPreview symbols land in Clib/libdeezercore.h when
    // `make corelib` regenerates it; the engine exports already exist.

    /// Downloads `id` into `dir` ("" -> the shared default folder). Returns the
    /// engine's JSON: {"path":"..."} on success or {"error":"..."} on failure.
    static func download(_ id: String, to dir: String) -> String {
        takeString(withC2(id, dir) { DZDownloadTrack($0, $1) })
    }
    /// Current download folder (env / config / default).
    static func downloadDir() -> String { takeString(DZDownloadDir()) }
    /// Persists the download folder ("" resets to the default); true on success.
    static func setDownloadDir(_ p: String) -> Bool { withC(p) { DZSetDownloadDir($0) } == 1 }
    /// True when the current track is Deezer's 30-second preview (fallback).
    static func isPreview() -> Bool { DZIsPreview() == 1 }

    // MARK: free-tier ads (Deezer Free)

    // The DZAdsDisabled / DZSetAdsDisabled symbols land in Clib/libdeezercore.h
    // when `make corelib` regenerates it; the engine exports already exist.
    // Only meaningful for a Deezer Free account — premium plans have no ads.

    /// True when the free-tier ads / play-reporting opt-out is on.
    static func adsDisabled() -> Bool { DZAdsDisabled() == 1 }
    /// Turns the free-tier ads / play-reporting opt-out on (off == true) or off.
    static func setAdsDisabled(_ off: Bool) { _ = DZSetAdsDisabled(off ? 1 : 0) }

    // MARK: now playing (engine truth)

    // DZNowPlayingJSON returns a jTrack-shaped object for the track the engine is
    // ACTUALLY playing. The remote (Purple Disc Connect) variant carries no
    // per-artist ids (artists is null) but does supply artistId (the primary
    // artist's id) so the Artist button can navigate even when routed remotely.
    private struct NowPlayingTrack: Decodable {
        let id: String
        let name: String
        let durationMs: Int64
        let artists: [Artist]?
        let artistId: String?   // primary artist id; set by engine when routed via Connect
        let artistLine: String
        let albumName: String
        let artworkUrl: String
        let explicit: Bool
        let live: Bool?
        let station: String?
        let reconnecting: Bool?
    }

    /// The track the engine is ACTUALLY playing — started on this device via the
    /// control API, or the REMOTE device's current track when routed through
    /// Purple Disc Connect. Returns nil when the engine reports nothing (empty
    /// object / no id) so callers keep their last display.
    static func nowPlaying() -> Track? {
        guard let np = decode(NowPlayingTrack.self, takeJSON(DZNowPlayingJSON())),
              !np.id.isEmpty else { return nil }
        // When routed through Purple Disc Connect the artists list is absent but
        // the engine now supplies artistId. Synthesise a single Artist entry so
        // the Artist button in PlayerBar stays enabled and openArtistForCurrent()
        // can navigate correctly.
        let artists: [Artist]
        if let a = np.artists, !a.isEmpty {
            artists = a
        } else if let aid = np.artistId, !aid.isEmpty {
            artists = [Artist(id: aid, name: np.artistLine)]
        } else {
            artists = []
        }
        return Track(id: np.id, name: np.name, durationMs: np.durationMs,
                     artists: artists, artistLine: np.artistLine,
                     albumName: np.albumName, artworkUrl: np.artworkUrl,
                     explicit: np.explicit, live: np.live, station: np.station,
                     reconnecting: np.reconnecting)
    }

    // MARK: repeat / shuffle (engine forwarding for Purple Disc Connect)

    /// Forwards the repeat-mode change to the connected remote device when routed.
    /// mode: 0 = off, 1 = all, 2 = one — matches RepeatMode.rawValue.
    static func setRepeat(_ mode: Int) { DZSetRepeat(Int32(mode)) }
    /// Forwards the shuffle change to the connected remote device when routed.
    static func setShuffle(_ on: Bool) { DZSetShuffle(on ? 1 : 0) }

    // DZGetRepeat / DZGetShuffle report the mode the engine is ACTUALLY in — the
    // engine queue's when playing here (so a change made by any local client is
    // seen), or the routed device's snapshot when casting. The poll reads these
    // so the displayed repeat/shuffle always reflect the truth.

    /// Engine repeat mode: "off" | "all" | "one".
    static func getRepeat() -> String { takeString(DZGetRepeat()) }
    /// True when the engine reports shuffle on.
    static func getShuffle() -> Bool { DZGetShuffle() == 1 }

    // MARK: audio quality

    /// Quality level: 0 = Normal (MP3 128), 1 = High (MP3 320), 2 = HiFi (FLAC).
    static func setQuality(_ level: Int) { DZSetQuality(Int32(level)) }
    static var quality: Int { Int(DZQuality()) }

    // MARK: replay gain

    /// Loudness normalization. The engine owns the value; init UI from `replayGain`.
    static func setReplayGain(_ on: Bool) { DZSetReplayGain(on ? 1 : 0) }
    static var replayGain: Bool { DZReplayGain() == 1 }

    // MARK: favorites / playlist mutations

    @discardableResult
    static func addFavorite(_ trackID: String) -> Bool {
        withC(trackID) { DZAddFavorite($0) } == 1
    }
    @discardableResult
    static func removeFavorite(_ trackID: String) -> Bool {
        withC(trackID) { DZRemoveFavorite($0) } == 1
    }
    // An album, artist, playlist or podcast among the favorites (kind "album", ...).
    @discardableResult
    static func setFavorite(_ kind: String, _ id: String, _ on: Bool) -> Bool {
        withC2(kind, id) { DZSetFavorite($0, $1, on ? 1 : 0) } == 1
    }
    @discardableResult
    static func addToPlaylist(_ playlistID: String, _ trackID: String) -> Bool {
        withC2(playlistID, trackID) { DZAddToPlaylist($0, $1) } == 1
    }
    @discardableResult
    static func removeFromPlaylist(_ playlistID: String, _ trackID: String) -> Bool {
        withC2(playlistID, trackID) { DZRemoveFromPlaylist($0, $1) } == 1
    }
    /// Creates an empty playlist; returns the new id (nil on failure).
    static func createPlaylist(_ title: String) -> String? {
        decode(CreatedPlaylist.self, takeJSON(withC2(title, "") { DZCreatePlaylist($0, $1) }))?.id
    }
    @discardableResult
    static func renamePlaylist(_ playlistID: String, _ title: String) -> Bool {
        withC2(playlistID, title) { DZRenamePlaylist($0, $1) } == 1
    }
    @discardableResult
    static func deletePlaylist(_ playlistID: String) -> Bool {
        withC(playlistID) { DZDeletePlaylist($0) } == 1
    }

    // MARK: Flow

    static func flow() -> [Track] {
        decode(TracksResponse.self, takeJSON(withC("") { DZFlowJSON($0) }))?.tracks ?? []
    }

    // MARK: radio / mixes

    // DZTrackMixJSON / DZArtistMixJSON return {tracks:[...]} in the exact same
    // wire shape as DZFlowJSON, so they decode through TracksResponse and feed
    // the identical load+play code path Flow uses.

    /// "Song radio" seeded from a track (the seed track is kept first).
    static func trackMix(_ id: String) -> [Track] {
        decode(TracksResponse.self, takeJSON(withC(id) { DZTrackMixJSON($0) }))?.tracks ?? []
    }
    /// "Artist radio" seeded from an artist.
    static func artistMix(_ id: String) -> [Track] {
        decode(TracksResponse.self, takeJSON(withC(id) { DZArtistMixJSON($0) }))?.tracks ?? []
    }

    // MARK: listening history + stats

    /// Newest `n` entries of the machine-local listening history (newest first);
    /// n <= 0 returns all. Empty/unavailable history yields [].
    static func historyRecent(_ n: Int) -> [HistoryEntry] {
        decode([HistoryEntry].self, takeJSON(DZHistoryRecentJSON(Int32(n)))) ?? []
    }
    /// Local listening stats over the last `sinceDays` (<= 0 = all history).
    static func historyStats(sinceDays: Int) -> HistoryStats? {
        decode(HistoryStats.self, takeJSON(DZHistoryStatsJSON(Int32(sinceDays))))
    }

    // MARK: batch downloads

    // Album / playlist downloads reuse the single-track idioms: blocking + JSON
    // out ({"saved":N,"failed":N,"dir":"...","error":""}), premium-gated the same
    // way, so callers must invoke them off the main thread like download(_:to:).

    /// Downloads every track of `albumID` to the shared download folder; returns
    /// the engine's batch-summary JSON.
    static func downloadAlbum(_ albumID: String) -> String {
        takeString(withC(albumID) { DZDownloadAlbum($0) })
    }
    /// Downloads every track of `playlistID` to the shared download folder.
    static func downloadPlaylist(_ playlistID: String) -> String {
        takeString(withC(playlistID) { DZDownloadPlaylist($0) })
    }

    // MARK: media cache

    /// On-disk raw-stream cache budget in MB (0 = off, the default).
    static func mediaCacheMB() -> Int { Int(DZMediaCacheMB()) }
    /// Persists the raw-stream cache budget (0/negative disables it). The cache
    /// is attached to the player once at startup, so a change takes effect at the
    /// next launch. True on success.
    @discardableResult
    static func setMediaCacheMB(_ mb: Int) -> Bool { DZSetMediaCacheMB(Int32(mb)) == 1 }

    // MARK: queue sync

    // Mirror the GUI's play queue into the engine so remote /status and the
    // engine's gapless-promote path see — and can drive — the real queue. The
    // JSON is an array of the same track objects the DZ*JSON endpoints return
    // ({id,name,durationMs,artistLine,artists,albumName,artworkUrl,explicit});
    // encoding [Track] produces exactly that (artistId is optional server-side).

    /// Replaces the engine-side queue with `tracks`. Pass [] to clear. True on ok.
    @discardableResult
    static func queueSet(_ tracks: [Track]) -> Bool {
        let js = String(decoding: try! JSONEncoder().encode(tracks), as: UTF8.self) // plain values: cannot fail
        return withC(js) { DZQueueSet($0) } == 1
    }
    /// Moves the engine queue's cursor to `i` (clamped engine-side).
    static func queueSetIndex(_ i: Int) { DZQueueSetIndex(Int32(i)) }

    // MARK: queue editing: one row at a time, as every app does it

    /// Full engine-queue snapshot: content-version, cursor and tracks — lets a
    /// GUI adopt queue edits made by a remote controller.
    struct QueueSnapshot: Decodable {
        let version: Int64
        let index: Int
        let tracks: [Track]
    }
    static func queueJSON() -> QueueSnapshot? {
        decode(QueueSnapshot.self, takeJSON(DZQueueJSON()))
    }
    /// Content-mutation counter (bumped by set/add/remove/move, not cursor moves).
    static var queueVersion: Int64 { Int64(DZQueueVersion()) }
    /// Moves exactly when nowPlaying()'s payload changes.
    static var nowPlayingVersion: Int64 { Int64(DZNowPlayingVersion()) }
    /// Engine queue cursor (-1 when empty / unsynced).
    static var queueIndex: Int { Int(DZQueueIndex()) }

    /// Removes the engine queue's track at `i` (the playing row is guarded engine-side).
    static func queueRemove(_ i: Int) { DZQueueRemove(Int32(i)) }
    /// Reorders the engine queue, moving `from` to `to` (cursor follows the moved track).
    static func queueMove(from: Int, to: Int) { DZQueueMove(Int32(from), Int32(to)) }
    /// Appends `track` to the engine queue ("add to queue").
    static func queueAppend(_ track: Track) {
        let js = String(decoding: try! JSONEncoder().encode([track]), as: UTF8.self)
        _ = withC(js) { DZQueueAppend($0) }
    }
    /// Splices `track` into the engine queue right after the playing row ("play next").
    static func queueInsertNext(_ track: Track) {
        let js = String(decoding: try! JSONEncoder().encode(track), as: UTF8.self)
        withC(js) { DZQueueInsertNext($0) }
    }

    // MARK: offline (pinned tracks play with zero network)

    private struct ErrorReply: Decodable { let error: String? }
    private struct OfflineIDsReply: Decodable { let ids: [String]? }

    // DZPinOffline("track", id) records the pin and fetches the track into the
    // engine's offline store in the background. It may resolve over the network
    // first, so call it off the main thread. "" once the pin is taken, else the
    // reason; nil when the reply does not parse.
    static func pinOffline(_ id: String) -> String? {
        let js = takeString(withC2("track", id) { DZPinOffline($0, $1) })
        return decode(ErrorReply.self, Data(js.utf8)).map { $0.error ?? "" }
    }

    // Every track of this account available offline (DZOfflineIDsJSON).
    static func offlineIDs() -> [String] {
        decode(OfflineIDsReply.self, takeJSON(DZOfflineIDsJSON()))?.ids ?? []
    }

    // MARK: podcasts

    static func searchPodcasts(_ q: String) -> [Podcast] {
        decode(PodcastsResponse.self, takeJSON(withC(q) { DZSearchPodcastsJSON($0) }))?.podcasts ?? []
    }
    static func podcastEpisodes(_ id: String) -> [Episode] {
        decode(EpisodesResponse.self, takeJSON(withC(id) { DZPodcastEpisodesJSON($0) }))?.episodes ?? []
    }


    // MARK: audio output device

    static func audioDevices() -> [AudioDevice] {
        decode(AudioDevicesResponse.self, takeJSON(DZAudioDevicesJSON()))?.devices ?? []
    }
    @discardableResult
    static func setAudioDevice(_ id: String) -> Bool {
        withC(id) { DZSetAudioDevice($0) } == 1
    }
    /// Selected output device id ("" = system default).
    static var currentAudioDevice: String { takeString(DZCurrentAudioDevice()) }

    // MARK: gapless / crossfade / preload

    static func setGapless(_ on: Bool) { DZSetGapless(on ? 1 : 0) }
    static var gapless: Bool { DZGapless() == 1 }
    static func setCrossfadeMS(_ ms: Int) { DZSetCrossfadeMS(Int32(ms)) }
    static var crossfadeMS: Int { Int(DZCrossfadeMS()) }
    // MARK: live radio

    /// The Radio page: favorite stations first, then Deezer's rows; nil on failure.
    static func radio() -> RadioPage? { decode(RadioPage.self, takeJSON(DZRadioJSON())) }
    /// Stations whose name matches `q`.
    static func searchStations(_ q: String) -> [Station] {
        decode([Station].self, takeJSON(withC(q) { DZSearchStationsJSON($0, 20) })) ?? []
    }

    /// Whether an item of kind ("live" a station, "track", "episode") may take action: the engine's
    /// rule for every app (DZRefusal answers "" when it allows it).
    static func allows(_ kind: String, _ action: String) -> Bool {
        withC2(kind, action) { takeString(DZRefusal($0, $1)) }.isEmpty
    }


    /// An item's key in the favorites set: "track:<id>", "livestream:<id>" for a station, ...
    static func itemKey(_ kind: String, _ id: String) -> String {
        withC2(kind, id) { takeString(DZItemKey($0, $1)) }
    }

    /// What an item's heart likes: its own key, or a playing station's song ("track:<id>"); "" for none.
    static func heartKey(_ kind: String, _ id: String) -> String {
        withC2(kind, id) { takeString(DZHeartKey($0, $1)) }
    }

    /// An item's deezer.com link by its kind ("track", "live", "album", "artist", "playlist",
    /// "podcast", "episode", "livestream"); "" when it has none.
    static func shareURL(_ kind: String, _ id: String) -> String {
        withC2(kind, id) { takeString(DZItemShareURL($0, $1)) }
    }
    /// A whole album or playlist ("album", "playlist") into a playlist in one request: the count
    /// added, -1 on failure.
    static func addCollectionToPlaylist(_ kind: String, _ id: String, _ playlistID: String) -> Int {
        withC2(kind, id) { k, i in withC(playlistID) { Int(DZAddCollectionToPlaylist(k, i, $0)) } }
    }
    /// A whole album or playlist queued after the playing track (next) or at the end of the
    /// engine queue, played when nothing is queued: the count, -1 on failure.
    static func queueCollection(_ kind: String, _ id: String, next: Bool) -> Int {
        withC2(kind, id) { Int(DZQueueCollection($0, $1, next ? 1 : 0)) }
    }
    /// The list the next plays come from, for the listen log and the engine's radio top-up.
    static func setListenContext(_ type: String, _ id: String) { withC2(type, id) { DZSetListenContext($0, $1) } }
    /// What follows a track played from search results: "results" the next results,
    /// "none" nothing, "radio" the track's song radio. Setting it also saves it.
    static func setAfterSearch(_ mode: String) { withC(mode) { DZSetAfterSearch($0) } }
    static var afterSearch: String { takeString(DZAfterSearch()) }
    /// Preloads the next track for a gapless/crossfaded transition.
    static func preload(_ trackID: String, durationMs: Int64) {
        withC(trackID) { DZPreload($0, Int64(durationMs)) }
    }
    /// Discards a preloaded next track. Call when the upcoming track is no
    /// longer deterministic (shuffle/repeat toggled after a preload was armed)
    /// so a stale preload can't be gaplessly swapped in.
    static func clearPreload() { DZClearPreload() }

    // MARK: sleep timer

    /// Arms the sleep timer. `minutes` > 0 pauses playback (with an automatic
    /// fade-out) after that many minutes; `endOfTrack` pauses when the current
    /// track ends (minutes ignored). minutes <= 0 with endOfTrack == false cancels.
    static func setSleepTimer(minutes: Int, endOfTrack: Bool) {
        DZSetSleepTimer(Int32(minutes), endOfTrack ? 1 : 0)
    }
    /// Cancels any armed sleep timer.
    static func cancelSleepTimer() { DZCancelSleepTimer() }
    /// True while a sleep timer (minutes or end-of-track) is armed.
    static func sleepActive() -> Bool { DZSleepTimerActive() == 1 }
    /// True when the armed timer fires at the end of the current track.
    static func sleepEndOfTrack() -> Bool { DZSleepTimerEndOfTrack() == 1 }
    /// Milliseconds until a minutes-based timer fires (0 for end-of-track / off).
    static func sleepRemainingMS() -> Int64 { DZSleepTimerRemainingMS() }

    // MARK: equalizer / mono downmix

    // The DZEQJSON / DZSetEQJSON symbols land in Clib/libdeezercore.h when
    // `make corelib` regenerates it; the engine exports already exist.

    /// Full EQ snapshot: current settings plus the core-owned band frequencies
    /// and preset names, so the UI never hardcodes them.
    struct EQState: Decodable {
        let enabled: Bool
        let mono: Bool
        let preampDb: Double
        let gainsDb: [Double]
        let preset: String
        let bands: [Double]
        let presets: [String]
    }

    /// Current EQ state; nil until the engine is up. The engine owns the values
    /// (persisted in ~/.config/purpledisc/eq.json) — re-read on panel open.
    static func eqState() -> EQState? {
        decode(EQState.self, takeJSON(DZEQJSON()))
    }

    // setEQ sends a partial-update JSON object to DZSetEQJSON. Every key is
    // optional; the engine flips preset to "custom" on manual band edits and
    // debounces persistence itself.
    @discardableResult
    private static func setEQ(_ obj: [String: Any]) -> Bool {
        let js = String(decoding: try! JSONSerialization.data(withJSONObject: obj), as: UTF8.self) // numbers, strings, bools
        return withC(js) { DZSetEQJSON($0) } == 1
    }

    static func setEQEnabled(_ on: Bool) { setEQ(["enabled": on]) }
    /// Mono downmix — independent of the EQ enable flag.
    static func setEQMono(_ on: Bool) { setEQ(["mono": on]) }
    /// Applies a named preset (one of EQState.presets); the engine sets all bands.
    @discardableResult
    static func setEQPreset(_ name: String) -> Bool { setEQ(["preset": name]) }
    /// Sets one band's gain (dB, -12..+12); the engine flips preset to "custom".
    static func setEQBand(_ index: Int, gainDb: Double) {
        setEQ(["band": ["index": index, "gainDb": gainDb]])
    }
    /// Output preamp in dB (-12..+12).
    static func setEQPreamp(_ db: Double) { setEQ(["preampDb": db]) }

    // MARK: Purple Disc Connect (device picker)

    /// Discovers Purple Disc devices on the LAN (~700ms). Returns [] on none/error.
    /// The engine returns a bare JSON array; decode it directly.
    static func discoverDevices(timeoutMS: Int32 = 700) -> [Device] {
        decode([Device].self, takeJSON(DZDiscoverDevices(timeoutMS))) ?? []
    }
    /// Routes playback to the device at host:port; true on success. Once connected
    /// the existing transport calls transparently drive the chosen device.
    @discardableResult
    static func connectDevice(_ addr: String) -> Bool {
        withC(addr) { DZConnectDevice($0) } == 1
    }
    /// Returns playback to this computer.
    static func disconnectDevice() { DZDisconnectDevice() }
    /// Connected device's host:port ("" when playing on this computer).
    static var connectedDevice: String { takeString(DZConnectedDevice()) }

    // MARK: phone web remote

    struct WebRemoteInfo: Decodable {
        let enabled: Bool
        let code: String
        let url: String
        let port: Int
    }

    /// Enables (on=true) or disables the LAN web remote server.
    static func setWebRemoteEnabled(_ on: Bool) {
        DZWebRemoteSetEnabled(on ? 1 : 0)
    }

    /// Current web remote state: enabled flag, 6-digit pairing code, URL and port.
    static func webRemoteInfo() -> WebRemoteInfo? {
        decode(WebRemoteInfo.self, takeJSON(DZWebRemoteInfoJSON()))
    }

    /// PNG bytes of a QR code encoding the remote URL; nil when the remote is
    /// disabled or the engine returns nothing. Caller owns nothing — freed here.
    static func webRemoteQRPNG() -> Data? {
        var length: Int32 = 0
        guard let ptr = DZWebRemoteQRPNG(&length), length > 0 else { return nil }
        defer { DZFreeBytes(ptr) }
        return Data(bytes: ptr, count: Int(length))
    }

    // MARK: remote control (control API)

    struct ControlConfig: Decodable {
        let enabled: Bool
        let addr: String
        let token: String
        let lan: Bool
        let running: Bool
    }

    /// Current remote-control (control API) settings, for populating Settings.
    static func controlConfig() -> ControlConfig? {
        decode(ControlConfig.self, takeJSON(DZControlConfigJSON()))
    }

    /// Persists and applies the remote-control settings. addr: "" = localhost
    /// only, ":7654" = LAN (all interfaces), or a full host:port. token: "" = no
    /// token required.
    static func setControlConfig(enabled: Bool, addr: String, token: String) {
        withC2(addr, token) { a, t in DZSetControlConfig(enabled ? 1 : 0, a, t) }
    }

    // MARK: update check

    /// Checks GitHub for a newer Purple Disc release. Never downloads or installs
    /// anything — just reports whether one exists so the caller can point the
    /// user at the release page. Network failure -> hasUpdate == false.
    static func checkUpdate() -> UpdateInfo? {
        decode(UpdateInfo.self, takeJSON(DZCheckUpdateJSON()))
    }
}
