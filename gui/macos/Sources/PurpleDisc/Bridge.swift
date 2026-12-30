import Foundation
import CDeezerCore

// Core wraps the C functions exported by the Go engine (libdeezercore).
// All list/search calls return a malloc'd JSON string that must be DZFree'd.
enum Core {
    // withC passes a Swift string as a mutable C string to a Go-exported call.
    static func withC<T>(_ s: String, _ f: (UnsafeMutablePointer<CChar>) -> T) -> T {
        s.withCString { f(UnsafeMutablePointer(mutating: $0)) }
    }

    // withC2 passes two Swift strings as C strings (e.g. playlistID + trackID).
    static func withC2<T>(_ a: String, _ b: String,
                                  _ f: (UnsafeMutablePointer<CChar>, UnsafeMutablePointer<CChar>) -> T) -> T {
        withC(a) { pa in withC(b) { pb in f(pa, pb) } }
    }

    // takeString copies + frees a malloc'd C string (for non-JSON returns).
    static func takeString(_ ptr: UnsafeMutablePointer<CChar>?) -> String {
        guard let p = ptr else { return "" }
        defer { DZFree(p) }
        return String(cString: p)
    }

    // The engine's reply copied once, straight from its bytes (no String in between).
    static func takeJSON(_ ptr: UnsafeMutablePointer<CChar>?) -> Data? {
        guard let p = ptr else { return nil }
        defer { DZFree(p) }
        return Data(bytes: p, count: strlen(p))
    }

    /// One decoder for every reply.
    nonisolated(unsafe) static let decoder = JSONDecoder()

    static func decode<T: Decodable>(_ type: T.Type, _ data: Data?) -> T? {
        guard let data else { return nil }
        return try? decoder.decode(T.self, from: data)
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
        // What this app is to the account's other players (discovery, take over).
        withC2("macos", "Purple Disc for macOS") { DZSetClientInfo($0, $1) }
        // Deezer's texts and the engine's in the language the app shows (one it ships, else English).
        setLanguage(Bundle.module.preferredLocalizations.first ?? "en")
        return withC(arl) { DZInit($0) } == 1
    }

    /// Why the most recent `initialize` failed — only meaningful when it returned
    /// false: 0 = ok, 1 = ARL expired/invalid (re-auth needed), 2 = no internet
    /// (offer retry), 3 = other. The DZLoginErrorKind symbol lands in
    /// Clib/libdeezercore.h when `make corelib` regenerates it; the engine export
    /// already exists.
    static func loginErrorKind() -> Int { Int(DZLoginErrorKind()) }
    static func logout() { DZLogout() }

    /// A picture's bytes through the engine (its pictures cache, its offline rule); nil for none.
    static func fetch(_ url: String) -> Data? {
        withC(url) { u in
            var n: Int32 = 0
            guard let p = DZFetch(u, &n) else { return nil }
            defer { DZFreeBytes(p) }
            return n > 0 ? Data(bytes: p, count: Int(n)) : nil
        }
    }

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
        return try! decoder.decode(FormatDetails.self, from: Data(bytes: p, count: strlen(p)))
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
    static func playlists() -> [Playlist] {
        decode(PlaylistsResponse.self, takeJSON(DZPlaylistsJSON()))?.playlists ?? []
    }
    /// The account's own playlists, kept by the engine: Add to playlist's list.
    static func ownPlaylists() -> [Playlist] {
        decode(PlaylistsResponse.self, takeJSON(DZOwnPlaylistsJSON()))?.playlists ?? []
    }
    /// A playlist's tracks with its own header (title, picture, owner).
    static func playlistPage(_ id: String) -> TracksResponse? {
        decode(TracksResponse.self, takeJSON(withC(id) { DZPlaylistTracksJSON($0) }))
    }

    static func playlistTracks(_ id: String) -> [Track] {
        decode(TracksResponse.self, takeJSON(withC(id) { DZPlaylistTracksJSON($0) }))?.tracks ?? []
    }
    /// An album's tracks with its own title, cover and artist, for a page opened by its id alone.
    static func albumPage(_ id: String) -> TracksResponse? {
        decode(TracksResponse.self, takeJSON(withC(id) { DZAlbumTracksJSON($0) }))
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
    static func charts(genre: String) -> ChartsResponse? {
        decode(ChartsResponse.self, takeJSON(withC(genre) { DZGenreChartsJSON($0) }))
    }
    static func genres() -> [Genre] {
        decode(GenresResponse.self, takeJSON(DZGenresJSON()))?.genres ?? []
    }
    /// The speed episodes play at, 0.5 to 2.
    static var playbackSpeed: Double {
        get { DZPlaybackSpeed() }
        set { DZSetPlaybackSpeed(newValue) }
    }
    static func home() -> HomeResponse? {
        decode(HomeResponse.self, takeJSON(DZHomeJSON()))
    }
    static func artistProfile(_ id: String) -> ArtistProfile? {
        decode(ArtistProfile.self, takeJSON(withC(id) { DZArtistProfileJSON($0) }))
    }
    static func lyrics(_ id: String) -> Lyrics? {
        decode(Lyrics.self, takeJSON(withC(id) { DZLyricsJSON($0) }))
    }

    // MARK: playback

    static func togglePause() { DZTogglePause() }
    static func seek(_ ms: Int64) { DZSeek(ms) }
    static func setVolume(_ v: Double) { DZSetVolume(v) }
    static var volume: Double { DZVolume() }

    /// The poll's fast fields in one engine call (DZPoll), in the engine's order.
    struct Poll {
        var finished = 0, state = PlayerState.stopped, positionMs: Int64 = 0, durationMs: Int64 = 0
        var queueIndex = -1, queueVersion: Int64 = 0, nowPlayingVersion: Int64 = 0, settingsVersion: Int64 = 0
        var favoritesVersion: Int64 = 0, elsewhereVersion: Int64 = 0, offlineVersion: Int64 = 0, downloadsVersion: Int64 = 0
    }

    static func poll() -> Poll {
        var f = [Int64](repeating: 0, count: 12)
        _ = f.withUnsafeMutableBufferPointer { DZPoll($0.baseAddress, Int32($0.count)) }
        return Poll(finished: Int(f[0]), state: PlayerState(rawValue: Int(f[1])) ?? .stopped, positionMs: f[2], durationMs: f[3],
                    queueIndex: Int(f[4]), queueVersion: f[5], nowPlayingVersion: f[6], settingsVersion: f[7],
                    favoritesVersion: f[8], elsewhereVersion: f[9], offlineVersion: f[10], downloadsVersion: f[11])
    }

    // MARK: downloads

    // Downloads (premium-only) reuse the same C-string idioms as playback. The
    // DZDownload*/DZIsPreview symbols land in Clib/libdeezercore.h when
    // `make corelib` regenerates it; the engine exports already exist.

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
        let kind: String?       // "track", "episode", "live"
        let albumId: String?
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
                     reconnecting: np.reconnecting, albumId: np.albumId,
                     wireKind: np.kind == nil || np.kind == "track" ? nil : np.kind)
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
    /// Creates a playlist, with tracks (their ids) in it when given; returns the new id (nil on failure).
    static func createPlaylist(_ title: String, trackIDs: [String] = []) -> String? {
        let ids = String(decoding: try! JSONSerialization.data(withJSONObject: trackIDs), as: UTF8.self) // strings
        return decode(CreatedPlaylist.self, takeJSON(withC2(title, ids) { DZCreatePlaylist($0, $1) }))?.id
    }
    @discardableResult
    static func renamePlaylist(_ playlistID: String, _ title: String) -> Bool {
        withC2(playlistID, title) { DZRenamePlaylist($0, $1) } == 1
    }
    @discardableResult
    static func deletePlaylist(_ playlistID: String) -> Bool {
        withC(playlistID) { DZDeletePlaylist($0) } == 1
    }

    /// What a playlist's clean-up would remove (later copies, tracks Deezer no longer streams)
    /// and the engine's question and lines.
    struct Cleanup: Decodable, Sendable {
        struct Row: Decodable, Sendable { let id: String }
        let duplicates: [Row]
        let unavailable: [Row]
        var question: String? = nil
        let line: String
        var removed: String? = nil
        var ids: [String] { (duplicates + unavailable).map(\.id) }
    }
    static func playlistCleanup(_ playlistID: String) -> Cleanup? {
        decode(Cleanup.self, takeJSON(withC(playlistID) { DZPlaylistCleanupJSON($0) }))
    }
    static func removeFromPlaylistAll(_ playlistID: String, _ ids: [String]) -> Bool {
        let json = String(decoding: (try? JSONSerialization.data(withJSONObject: ids)) ?? Data("[]".utf8), as: UTF8.self)
        return withC2(playlistID, json) { DZRemoveFromPlaylistAll($0, $1) } == 1
    }
    /// Makes playlist title of a CSV file's text; the engine's line says how it went.
    static func importPlaylistCSV(_ data: String, title: String) -> String? {
        struct Reply: Decodable { var line: String? }
        return decode(Reply.self, takeJSON(withC2(data, title) { DZImportPlaylistCSV($0, $1) }))?.line
    }
    static func historyCSV() -> String { takeString(DZHistoryCSV()) }

    // MARK: Flow

    /// Flow, or one of its moods and genres (a flowMoods id).
    static func flow(_ mood: String = "") -> [Track] {
        decode(TracksResponse.self, takeJSON(withC(mood) { DZFlowJSON($0) }))?.tracks ?? []
    }
    static func flowMoods() -> [FlowMood] { (decode([FlowMood]?.self, takeJSON(DZFlowMoodsJSON())) ?? nil) ?? [] }
    /// A Flow's genres, each on or off; nil when they could not be read.
    static func flowTuning(_ flow: String) -> [FlowGenre]? {
        decode([FlowGenre]?.self, takeJSON(withC(flow) { DZFlowTuningJSON($0) })).map { $0 ?? [] }
    }
    /// Turns a Flow's genres on or off (genre id: on); reset gives it Deezer's own genres back.
    @discardableResult
    static func setFlowTuning(_ flow: String, _ set: [String: Bool], reset: Bool = false) -> Bool {
        let js = String(decoding: try! JSONSerialization.data(withJSONObject: set), as: UTF8.self) // bools
        return withC2(flow, js) { DZSetFlowTuning($0, $1, reset ? 1 : 0) } == 1
    }

    // MARK: discover: Deezer's web pages, My Deezer Month, notifications, Music Together

    private struct WebFrame: Decodable { let page: String; let at: String }

    /// The frame page for one of Deezer's web pages (WebPage) and the address it loads at; nil when
    /// Deezer offers none. Blocking: it reads the page's address.
    static func webFrame(_ kind: String, _ id: String, lang: String, dark: Bool) -> (page: String, at: URL)? {
        let json = withC2(kind, id) { k, i in withC(lang) { takeJSON(DZWebFrameJSON(k, i, $0, dark ? 1 : 0)) } }
        guard let f = decode(WebFrame.self, json), !f.page.isEmpty, let at = URL(string: f.at) else { return nil }
        return (f.page, at)
    }
    /// My Deezer Year's slides and a month's sections as JSON (RecapDeck decodes them).
    static func recapYearJSON() -> String { takeString(DZRecapYearJSON()) }
    static func channelJSON(_ page: String) -> String { withC(page) { takeString(DZChannelJSON($0)) } }
    static func recapMonthJSON(year: Int, month: Int) -> String { takeString(DZRecapMonthJSON(Int32(year), Int32(month))) }
    static func recapSound(_ content: String) -> String { withC(content) { takeString(DZRecapSound($0)) } }
    static func recapMuted() -> Bool { DZRecapMuted() != 0 }
    static func setRecapMuted(_ on: Bool) { DZSetRecapMuted(on ? 1 : 0) }
    /// Deezer's texts and the engine's own sentences in the app's language.
    static func setLanguage(_ locale: String) { withC(locale) { DZSetLanguage($0) } }
    /// The last n months (1 for the banner), newest first.
    static func monthRecaps(_ n: Int = 12) -> [MonthRecap]? {
        decode([MonthRecap]?.self, takeJSON(DZMonthRecapsJSON(Int32(n)))).map { $0 ?? [] }
    }
    static func inbox() -> Inbox? { decode(Inbox.self, takeJSON(DZNotificationsJSON())) }
    /// Marks the last read's notifications seen (the engine knows the newest).
    static func inboxSeen() { withC("") { DZNotificationsSeen($0) } }
    static func newReleases() -> [Album] { decode(AlbumsResponse.self, takeJSON(DZNewReleasesJSON()))?.albums ?? [] }
    static func albumVersions(_ id: String) -> [Album] {
        decode(AlbumsResponse.self, takeJSON(withC(id) { DZAlbumVersionsJSON($0) }))?.albums ?? []
    }
    static func artistAbout(_ id: String) -> ArtistAbout? { decode(ArtistAbout.self, takeJSON(withC(id) { DZArtistAboutJSON($0) })) }
    /// 1 when AI-generated music is filtered, 0 when not, -1 unknown.
    static var aiFilter: Int { Int(DZAIFilter()) }
    static func setAIFilter(_ on: Bool) -> Bool { DZSetAIFilter(on ? 1 : 0) == 1 }
    /// Reports a problem with a track (trackProblems): true when sent.
    static func reportTrack(_ id: String, _ problem: String) -> Bool { withC2(id, problem) { DZReportTrack($0, $1) } == 1 }
    static func groups() -> [MusicGroup]? { decode([MusicGroup]?.self, takeJSON(DZGroupsJSON())).map { $0 ?? [] } }
    static func createGroup() -> Bool { decode(MusicGroup.self, takeJSON(withC("") { DZCreateGroupJSON($0) })) != nil }
    /// Joins ("join": the id or its link), leaves ("leave") or asks a new mix for ("refresh") a group.
    static func groupChange(_ action: String, _ group: String) -> Bool { withC2(action, group) { DZGroupChange($0, $1) } == 1 }
    static func groupMix(_ id: String) -> [Track] {
        decode(TracksResponse.self, takeJSON(withC(id) { DZGroupMixJSON($0) }))?.tracks ?? []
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
    /// The listening stats over `period` ("4w", "6m", "year", "all").
    static func stats(_ period: String) -> ListeningStats? {
        decode(ListeningStats.self, takeJSON(withC(period) { DZStatsJSON($0) }))
    }

    /// The ids of a list as the engine last fetched it ("liked", "playlist:<id>", "album:<id>",
    /// "history"), filtered and sorted, in the order to show (DZFilterListIDs); the view shows its
    /// own rows in that order (inOrder).
    static func filterIds(_ list: String, _ text: String, _ sort: String) -> [String] {
        decode([String].self, takeJSON(withC(list) { l in withC2(text, sort) { DZFilterListIDs(l, $0, $1) } })) ?? []
    }
    /// A list's sort as it was left, on every host ("" its own order; DZListSort), and keeping it.
    static func listSort(_ list: String) -> String { takeString(withC(list) { DZListSort($0) }) }
    static func setListSort(_ list: String, _ sort: String) { withC2(list, sort) { DZSetListSort($0, $1) } }
    /// rows in the order of ids: each id takes the first row with it not taken yet; an id no row has
    /// (one the view dropped since the engine's fetch) is skipped.
    static func inOrder<Row>(_ rows: [Row], _ ids: [String], id: (Row) -> String) -> [Row] {
        var at: [String: [Int]] = [:]
        for (i, r) in rows.enumerated() { at[id(r), default: []].append(i) }
        var used: [String: Int] = [:]
        return ids.compactMap { k in
            guard let places = at[k] else { return nil }
            let n = used[k, default: 0]
            guard n < places.count else { return nil }
            used[k] = n + 1
            return rows[places[n]]
        }
    }

    // MARK: private session, smart downloads, exclusive mode, scrobbling, Clear queue

    static func setPrivate(_ on: Bool) { DZSetPrivate(on ? 1 : 0) }
    static var isPrivate: Bool { DZPrivate() != 0 }
    // My Deezer Year: the story in its web mode, the Favorites banner, the links it opens.
    static var recapAvailable: Bool { DZRecapAvailable() != 0 }
    static var recapBanner: Bool { DZRecapBanner() != 0 }
    static var recapYear: Int { Int(DZRecapYear()) }
    static func dismissRecapBanner() { DZDismissRecapBanner() }
    // What a navigation from a web page's frame (webFrame) asks: ("close", ""), ("open", link),
    // ("like", link), or nil.
    static func recapAction(_ uri: String) -> (String, String)? {
        let s = withC(uri) { takeString(DZRecapAction($0)) }
        guard !s.isEmpty else { return nil }
        let parts = s.split(separator: " ", maxSplits: 1).map(String.init)
        return (parts[0], parts.count > 1 ? parts[1] : "")
    }
    static func favoriteLink(_ link: String) { withC(link) { _ = DZFavoriteLink($0) } }
    /// A page of Deezer's opened or closed over what plays: a network call while a Connect device
    /// plays, so off the main thread.
    static func recapOpened() { Task.detached { DZRecapOpened() } }
    static func recapClosed() { Task.detached { DZRecapClosed() } }
    static func parseLink(_ link: String) -> (String, String)? {
        let s = withC(link) { takeString(DZParseLink($0)) }
        guard let i = s.firstIndex(of: ":") else { return nil }
        return (String(s[..<i]), String(s[s.index(after: i)...]))
    }
    static var smartDownloads: Int { Int(DZSmartDownloads()) }
    static func setSmartDownloads(_ count: Int) { DZSetSmartDownloads(Int32(count)) }
    static func scrobble() -> Scrobbling { decode(Scrobbling.self, takeJSON(DZScrobbleJSON())) ?? Scrobbling() }
    /// "" when done, else the reason ("token" when ListenBrainz refused it).
    static func scrobbleConnect(_ token: String) -> String {
        decode(ErrorReply.self, takeJSON(withC(token) { DZScrobbleConnect($0) }))?.error ?? ""
    }
    static func scrobbleDisconnect() -> String { decode(ErrorReply.self, takeJSON(DZScrobbleDisconnect()))?.error ?? "" }
    static func clearQueue() { DZClearQueue() }

    // MARK: media cache

    /// On-disk raw-stream cache budget in MB (0 = off, the default).
    static func mediaCacheMB() -> Int { Int(DZMediaCacheMB()) }
    /// Persists the raw-stream cache budget (0/negative disables it). The cache
    /// is attached to the player once at startup, so a change takes effect at the
    /// next launch. True on success.
    @discardableResult
    static func setMediaCacheMB(_ mb: Int) -> Bool { DZSetMediaCacheMB(Int32(mb)) == 1 }

    // MARK: the engine's queue

    // The queue is the engine's: it plays, advances, preloads, skips what Deezer streams nowhere,
    // shuffles and keeps it across launches. Rows go to it as the same track objects the DZ*JSON
    // endpoints return, with their kind and list (encoding [Track]).

    /// Replaces the queue with `tracks` and plays the row at `start`; false when it did not start
    /// (1 started, 0 failed, 2 a newer play took over first).
    @discardableResult
    static func queuePlay(_ tracks: [Track], start: Int) -> Bool {
        let js = String(decoding: try! JSONEncoder().encode(tracks), as: UTF8.self) // plain values: cannot fail
        return withC(js) { DZQueuePlay($0, Int32(start)) } != 0
    }
    /// Plays the queue's row at `index` (its place in the engine queue), as queuePlay answers.
    @discardableResult
    static func queueJump(_ index: Int) -> Bool { DZQueueJump(Int32(index)) != 0 }
    /// Step the queue (shuffle and repeat applied) and play; Previous restarts a track played
    /// 3 s or more. Blocking.
    static func next() { DZNext() }
    static func previous() { DZPrevious() }
    /// Where a restored queue's row starts when played, 0 when none waits.
    static var queueResumeMS: Int64 { Int64(DZQueueResumeMS()) }

    /// The engine queue: its rows, cursor and content version and, while shuffle is on, the play
    /// order from the playing row (places in tracks).
    struct QueueSnapshot: Decodable {
        let version: Int64
        let index: Int
        let tracks: [Track]
        let order: [Int]?
    }
    static func queueJSON() -> QueueSnapshot? {
        decode(QueueSnapshot.self, takeJSON(DZQueueJSON()))
    }
    /// Removes the engine queue's track at `i` (the playing row is guarded engine-side).
    static func queueRemove(_ i: Int) { DZQueueRemove(Int32(i)) }
    /// Reorders the engine queue, moving `from` to `to` (cursor follows the moved track).
    static func queueMove(from: Int, to: Int) { DZQueueMove(Int32(from), Int32(to)) }
    /// "Add to queue": after the playing row and the rows placed there before (Deezer's).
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

    // DZPinOffline records the pin of a track, album or playlist and fetches it into the engine's
    // offline store in the background. It may resolve over the network first, so call it off the
    // main thread. "" once the pin is taken, else the reason.
    static func pinOffline(_ kind: String, _ id: String) -> String {
        decode(ErrorReply.self, takeJSON(withC2(kind, id) { DZPinOffline($0, $1) }))?.error ?? ""
    }
    static func unpinOffline(_ kind: String, _ id: String) -> String {
        decode(ErrorReply.self, takeJSON(withC2(kind, id) { DZUnpinOffline($0, $1) }))?.error ?? ""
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


    // MARK: gapless / crossfade / preload

    static func setGapless(_ on: Bool) { DZSetGapless(on ? 1 : 0) }
    static var gapless: Bool { DZGapless() == 1 }

    /// The saved session every app shares (DEEZER_ARL first, then the engine's arl.txt), "" for none.
    static var savedArl: String { takeString(DZSavedArl(1)) }
    static func saveArl(_ arl: String) { _ = withC(arl) { DZSaveArl($0) } }
    static func forgetArl() { DZForgetArl() }
    static var lyricsOther: Bool {
        get { DZLyricsOther() == 1 }
        set { DZSetLyricsOther(newValue ? 1 : 0) }
    }
    /// Blocks until the engine reports a change (its state, the favorites, offline music,
    /// downloads, a Connect device) or timeoutMs pass, and returns the generation to wait on next.
    /// Call off the main actor.
    static func waitChange(_ gen: Int64, _ timeoutMs: Int32) -> Int64 { Int64(DZWaitChange(gen, timeoutMs)) }
    /// Out of sight the engine runs its goroutines on one thread; in sight again, on all.
    static func setBackground(_ on: Bool) { DZSetBackground(on ? 1 : 0) }
    /// Autoplay: the last track's mix after the end of a queue (engine-side, on by default).
    static var autoplay: Bool {
        get { DZAutoplay() == 1 }
        set { DZSetAutoplay(newValue ? 1 : 0) }
    }
    /// The engine's sentence for key (engine.Text) and a refusal's, in the engine's language.
    static func text(_ key: String) -> String { withC2(key, "") { takeString(DZText($0, $1)) } }
    static func refusalText(_ reason: String) -> String { withC2(reason, "") { takeString(DZRefusalText($0, $1)) } }
    /// What a lyrics page says for a failed or refused read (kind: engine.ErrorKind).
    static func lyricsNote(_ kind: String) -> String {
        guard kind == "offer" || kind == "live" else { return text("error" + kind) }
        let why = refusalText(kind)
        return kind == "offer" && !lyricsOther ? why + "\n" + text("lyricsOfferHint") : why
    }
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
    /// The values a setting offers, in order ("sleep" minutes with 0 off and -1 end of track,
    /// "speed", "smart" counts, "crossfade" ms): the engine's, the same in every app.
    static func choices(_ name: String) -> [Double] {
        decode([Double].self, takeJSON(withC(name) { DZChoicesJSON($0) })) ?? []
    }
    /// The sleep choice a running timer shows as (0 none, -1 end of track).
    static var sleepChoice: Int { Int(DZSleepChoice()) }

    // MARK: sleep timer

    /// Arms the sleep timer. `minutes` > 0 pauses playback (with an automatic
    /// fade-out) after that many minutes; `endOfTrack` pauses when the current
    /// track ends (minutes ignored). minutes <= 0 with endOfTrack == false cancels.
    static func setSleepTimer(minutes: Int, endOfTrack: Bool) {
        DZSetSleepTimer(Int32(minutes), endOfTrack ? 1 : 0)
    }
    /// True while a sleep timer (minutes or end-of-track) is armed.
    static func sleepActive() -> Bool { DZSleepTimerActive() == 1 }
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
    /// The last connectDevice failed because that device takes paired devices only.
    static var connectNeedsPairing: Bool { DZConnectNeedsPairing() == 1 }
    /// Trades the 6-digit code the device shows for a session connectDevice uses. Blocks.
    static func pairDevice(_ addr: String, code: String) -> Bool {
        withC2(addr, code) { DZPairDevice($0, $1) } == 1
    }
    /// A new code for another device: what the dialog says, and its Forget button's label ("" none).
    static func pairingHost() -> (text: String, forget: String) {
        let json = withC("") { takeString(DZPairingHostJSON($0)) }
        let d = (try? JSONDecoder().decode([String: String].self, from: Data(json.utf8))) ?? [:]
        return (d["text"] ?? "", d["forget"] ?? "")
    }
    static func forgetPairedDevices() { DZForgetPairedDevices() }
    static var requirePairing: Bool { DZRequirePairing() == 1 }
    static func setRequirePairing(_ on: Bool) { DZSetRequirePairing(on ? 1 : 0) }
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
