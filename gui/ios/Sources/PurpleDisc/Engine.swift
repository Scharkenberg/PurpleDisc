import Foundation
import Pdmobile

/// Errors surfaced by the engine layer to the UI.
enum EngineError: LocalizedError {
    case server(String)
    case decode(String)

    var errorDescription: String? {
        switch self {
        case .server(let message): return message
        case .decode(let message): return String(localized: "Couldn't read the server's response (\(message)).")
        }
    }
}

/// Thin async/await façade over the `Pdmobile*` C functions gomobile generates
/// from `mobile/pdmobile.go`. Every call that can block (network I/O in the Go
/// runtime) is dispatched onto a background serial queue so SwiftUI's main
/// thread never stalls; state getters that are simple field reads are called
/// directly.
enum Engine {
    /// Transport (play, pause, seek, next, volume, modes, preload, a Connect route) and queue edits:
    /// one at a time, in order. Everything else (downloads, the device search, the update check,
    /// writes to the account, settings reads) goes to fetchQueue, so a Pause never waits behind it.
    private static let ioQueue = DispatchQueue(label: "dev.scharkenberg.PurpleDisc.engine.io", qos: .userInitiated)
    /// Browse reads (pages, lists, search, lyrics, history) and artwork run here, concurrently,
    /// so a slow page (15 s on a bad network) never holds a pause, a seek or a Next behind it on
    /// the serial transport queue.
    private static let fetchQueue = DispatchQueue(label: "dev.scharkenberg.PurpleDisc.engine.fetch", qos: .utility, attributes: .concurrent)
    private static let decoder = JSONDecoder()

    private static func run<T: Sendable>(_ body: @escaping @Sendable () -> T) async -> T {
        await withCheckedContinuation { continuation in
            ioQueue.async { continuation.resume(returning: body()) }
        }
    }

    private static func runFetch<T: Sendable>(_ body: @escaping @Sendable () -> T) async -> T {
        await withCheckedContinuation { continuation in
            fetchQueue.async { continuation.resume(returning: body()) }
        }
    }

    /// The reply as T; decoded once (the error shape is read only when T's fails).
    private static func decode<T: Decodable>(_ json: String, as type: T.Type) throws -> T {
        let data = Data(json.utf8)
        do {
            return try decoder.decode(T.self, from: data)
        } catch {
            if let err = try? decoder.decode(ErrorResponse.self, from: data), !err.error.isEmpty {
                throw EngineError.server(err.error)
            }
            throw EngineError.decode(error.localizedDescription)
        }
    }

    // MARK: - Lifecycle / account

    static func initEngine(arl: String) async -> Bool { await run { PdmobileInit(arl) } }
    /// Why the most recent `initEngine` returned false: 0 ok, 1 ARL expired or
    /// invalid, 2 no internet, 3 other. A cheap atomic read engine-side, so
    /// (like `state`/`volume`) it's called directly; only meaningful right after
    /// `initEngine` returns false.
    static func loginErrorKind() -> Int { PdmobileLoginErrorKind() }
    static func setClientInfo(client: String, device: String) { PdmobileSetClientInfo(client, device) }

    static func account() async throws -> Account {
        try decode(await runFetch { PdmobileAccount() }, as: Account.self)
    }

    /// Checks GitHub for a newer release. Network failures decode to
    /// `hasUpdate == false` engine-side, so this rarely throws in practice.
    static func checkUpdate() async -> UpdateInfo? {
        try? decode(await runFetch { PdmobileCheckUpdate() }, as: UpdateInfo.self)
    }

    /// Tears the engine session down: stops playback, closes the control
    /// server (web-remote pairing + same-account auth) and the Connect-host
    /// advertiser, and forgets the Deezer client. A later `initEngine` starts
    /// services fresh for the new account.
    static func logout() async { await run { PdmobileLogout() } }

    /// The Family plan's members this sign-in may enter; empty without a Family plan.
    static func profiles() async -> [FamilyProfile] {
        let json = await runFetch { PdmobileProfilesJSON() }
        return (try? JSONDecoder().decode([FamilyProfile].self, from: Data(json.utf8))) ?? []
    }
    /// Signs in again as the member `userId` and keeps the choice; false when that failed (the
    /// session before it is back).
    static func switchProfile(_ userId: String) async -> Bool { await run { PdmobileSwitchProfile(userId) } }

    // MARK: - Browse

    static func home() async throws -> HomeResponse {
        try decode(await runFetch { PdmobileHome() }, as: HomeResponse.self)
    }
    static func favorites() async throws -> [Track] {
        try decode(await runFetch { PdmobileFavorites() }, as: TracksResponse.self).tracks
    }
    static func playlists() async throws -> [Playlist] {
        try decode(await runFetch { PdmobilePlaylists() }, as: PlaylistsResponse.self).playlists
    }
    /// A playlist's tracks with its own header (title, picture, owner), for a page opened by its id alone.
    static func playlistPage(_ id: String) async throws -> TracksResponse {
        try decode(await runFetch { PdmobilePlaylistTracks(id) }, as: TracksResponse.self)
    }

    /// An album's tracks with its own title, cover and artist, for a page opened by its id alone.
    static func albumPage(_ id: String) async throws -> TracksResponse {
        try decode(await runFetch { PdmobileAlbumTracks(id) }, as: TracksResponse.self)
    }
    /// Flow, or one of its moods and genres (a `flowMoods` id).
    static func flow(_ mood: String = "") async throws -> [Track] {
        try decode(await runFetch { PdmobileFlow(mood) }, as: TracksResponse.self).tracks
    }
    static func flowMoods() async -> [FlowMood] {
        (try? decode(await runFetch { PdmobileFlowMoodsJSON() }, as: [FlowMood]?.self)) ?? []
    }
    /// A Flow's genres, each on or off.
    static func flowTuning(_ flow: String) async -> [FlowGenre] {
        (try? decode(await runFetch { PdmobileFlowTuningJSON(flow) }, as: [FlowGenre]?.self)) ?? []
    }
    /// Turns a Flow's genres on or off (genre id: on); reset gives it Deezer's own genres back.
    static func setFlowTuning(_ flow: String, _ set: [String: Bool], reset: Bool = false) async -> Bool {
        let json = String(decoding: try! JSONSerialization.data(withJSONObject: set), as: UTF8.self) // bools
        return await runFetch { PdmobileSetFlowTuning(flow, json, reset) }
    }
    /// "Song radio" seeded from a track — `{tracks:[...]}` like Flow, seed first.
    static func trackMix(_ id: String) async throws -> [Track] {
        try decode(await runFetch { PdmobileTrackMixJSON(id) }, as: TracksResponse.self).tracks
    }
    /// "Artist radio" seeded from an artist — `{tracks:[...]}` like Flow.
    static func artistMix(_ id: String) async throws -> [Track] {
        try decode(await runFetch { PdmobileArtistMixJSON(id) }, as: TracksResponse.self).tracks
    }
    static func charts(genre: String = "0") async throws -> ChartsResponse {
        try decode(await runFetch { PdmobileGenreCharts(genre) }, as: ChartsResponse.self)
    }
    static func genres() async -> [Genre] {
        (try? decode(await runFetch { PdmobileGenres() }, as: GenresResponse.self))?.genres ?? []
    }
    /// The speed episodes play at, 0.5 to 2.
    static var playbackSpeed: Double {
        get { PdmobilePlaybackSpeed() }
        set { PdmobileSetPlaybackSpeed(newValue) }
    }
    static func search(_ query: String) async throws -> SearchResponse {
        try decode(await runFetch { PdmobileSearch(query) }, as: SearchResponse.self)
    }
    static func artistProfile(_ id: String) async throws -> ArtistProfilePage {
        try decode(await runFetch { PdmobileArtistProfile(id) }, as: ArtistProfilePage.self)
    }
    /// The poll's fast fields in one engine call (PdmobilePollSnapshot), in the engine's order.
    struct Poll {
        var finished = 0, state = 0, positionMs: Int64 = 0, durationMs: Int64 = 0
        var queueIndex = -1, queueVersion: Int64 = 0, nowPlayingVersion: Int64 = 0, settingsVersion: Int64 = 0
        var favoritesVersion: Int64 = 0, elsewhereVersion: Int64 = 0, offlineVersion: Int64 = 0, downloadsVersion: Int64 = 0
    }

    /// Every track of the account available offline (OfflineIDsJSON), on the fetch queue.
    static func offlineIDs() async -> Set<String> {
        struct Reply: Decodable { let ids: [String]? }
        let json = await runFetch { PdmobileOfflineIDsJSON() }
        return Set((try? JSONDecoder().decode(Reply.self, from: Data(json.utf8)))?.ids ?? [])
    }

    static func poll() -> Poll {
        let f = PdmobilePollSnapshot().split(separator: ",").map { Int64($0) ?? 0 }
        func at(_ i: Int) -> Int64 { i < f.count ? f[i] : 0 }
        return Poll(finished: Int(at(0)), state: Int(at(1)), positionMs: at(2), durationMs: at(3),
                    queueIndex: Int(at(4)), queueVersion: at(5), nowPlayingVersion: at(6), settingsVersion: at(7),
                    favoritesVersion: at(8), elsewhereVersion: at(9), offlineVersion: at(10), downloadsVersion: at(11))
    }

    static func lyrics(_ id: String) async throws -> Lyrics {
        try decode(await runFetch { PdmobileLyrics(id) }, as: Lyrics.self)
    }
    /// The second lyrics source (LRCLIB), engine-side.
    static var lyricsOther: Bool {
        get { PdmobileLyricsOther() }
        set { PdmobileSetLyricsOther(newValue) }
    }
    /// Blocks until the engine reports a change (its state, the favorites, offline music,
    /// downloads, a Connect device) or timeoutMs pass, and returns the generation to wait on next.
    /// Call off the main actor.
    static func waitChange(_ gen: Int64, _ timeoutMs: Int64) -> Int64 { PdmobileWaitChange(gen, timeoutMs) }
    /// Ends a waitChange at once.
    static func wakeChange() { PdmobileWakeChange() }
    /// Autoplay: the last track's mix after the end of a queue (engine-side, on by default).
    static var autoplay: Bool {
        get { PdmobileAutoplay() }
        set { PdmobileSetAutoplay(newValue) }
    }
    /// The engine's sentence for key (engine.Text) and a refusal's, in the engine's language.
    static func text(_ key: String) -> String { PdmobileText(key, "") }
    static func refusalText(_ reason: String) -> String { PdmobileRefusalText(reason, "") }
    /// What a lyrics page says for a failed or refused read (kind: engine.ErrorKind).
    static func lyricsNote(_ kind: String) -> String {
        guard kind == "offer" || kind == "live" else { return text("error" + kind) }
        let why = refusalText(kind)
        return kind == "offer" && !lyricsOther ? why + "\n" + text("lyricsOfferHint") : why
    }
    static func searchPodcasts(_ query: String) async throws -> [Podcast] {
        try decode(await runFetch { PdmobileSearchPodcasts(query) }, as: PodcastsResponse.self).podcasts
    }
    static func podcastEpisodes(_ id: String) async throws -> [Episode] {
        try decode(await runFetch { PdmobilePodcastEpisodes(id) }, as: EpisodesResponse.self).episodes
    }

    // MARK: - Listening history (machine-local)

    /// The newest `n` history entries (newest first; `n <= 0` = all). Reads a
    /// local log off the main thread. Empty/unavailable history decodes to [].
    static func historyRecent(_ n: Int) async -> [HistoryEntry] {
        (try? decode(await runFetch { PdmobileHistoryRecentJSON(n) }, as: [HistoryEntry].self)) ?? []
    }
    /// The listening stats over `period` ("4w", "6m", "year", "all").
    static func stats(_ period: String) async -> ListeningStats {
        (try? decode(await runFetch { PdmobileStatsJSON(period) }, as: ListeningStats.self)) ?? .empty
    }

    /// rows in the order the engine filters and sorts a list as it last fetched it (FilterListIDs:
    /// the ids to show).
    static func filterRows<Row>(_ list: String, _ text: String, _ sort: String, _ rows: [Row], id: (Row) -> String) async -> [Row] {
        let ids = (try? decode(await runFetch { PdmobileFilterListIDs(list, text, sort) }, as: [String].self)) ?? []
        return inOrder(rows, ids, id: id)
    }
    /// The places of the texts that match query, as every list's filter matches (case and accents
    /// ignored), in order.
    static func filterTexts(_ query: String, _ texts: [String]) async -> [Int] {
        let json = String(decoding: try! JSONSerialization.data(withJSONObject: texts), as: UTF8.self) // strings
        return (try? decode(await runFetch { PdmobileFilterTextsJSON(query, json) }, as: [Int].self)) ?? []
    }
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

    // MARK: - Private session, smart downloads, scrobbling

    static func setPrivate(_ on: Bool) { PdmobileSetPrivateSession(on) }

    // My Deezer Year: its slides (JSON for RecapDeck), the Library banner, the deck's Mute.
    static func recapAvailable() async -> Bool { await runFetch { PdmobileRecapAvailable() } }
    static func recapBanner() async -> Bool { await runFetch { PdmobileRecapBanner() } }
    static func recapYearJSON() async -> String { await runFetch { PdmobileRecapYearJSON() } }
    static func channelJSON(_ page: String) async -> String { await runFetch { PdmobileChannelJSON(page) } }
    static func recapMonthJSON(year: Int, month: Int) async -> String { await runFetch { PdmobileRecapMonthJSON(year, month) } }
    static func recapMuted() -> Bool { PdmobileRecapMuted() }
    static func setRecapMuted(_ on: Bool) { PdmobileSetRecapMuted(on) }
    /// Deezer's texts and the engine's own sentences in the app's language.
    static func setLanguage(_ locale: String) { PdmobileSetLanguage(locale) }
    static func dismissRecapBanner() { PdmobileDismissRecapBanner() }
    /// A month's banner closed for the account (kept across runs); dismissMonthBanner closes it.
    static func monthBannerClosed(_ m: MonthRecap) -> Bool { PdmobileMonthBannerClosed(m.year, m.month) }
    static func dismissMonthBanner(_ m: MonthRecap) { PdmobileDismissMonthBanner(m.year, m.month) }
    static func recapYear() -> Int { PdmobileRecapYear() }
    /// A web page of Deezer's opened or closed over what plays: a network call while a Connect
    /// device plays, so off the main thread.
    static func recapOpened() { Task.detached { PdmobileRecapOpened() } }
    static func recapClosed() { Task.detached { PdmobileRecapClosed() } }
    /// The favorites key a heart likes (the engine's HeartKey), "" for none.
    static func heartKey(_ kind: String, _ id: String) -> String { PdmobileHeartKey(kind, id) }
    static func favoriteLink(_ link: String) async -> Bool { await runFetch { PdmobileFavoriteLink(link) } }
    /// The URL to play for a slide's sound or a page's playAudio (a URL, or a track id: its preview), nil for none.
    static func recapSound(_ content: String) async -> URL? {
        let s = await runFetch { PdmobileRecapSound(content) }
        return s.isEmpty ? nil : URL(string: s)
    }
    /// The item a Deezer link names: kind and id, or nil.
    static func parseLink(_ link: String) -> (String, String)? {
        let s = PdmobileParseLink(link)
        guard let i = s.firstIndex(of: ":") else { return nil }
        return (String(s[..<i]), String(s[s.index(after: i)...]))
    }

    // My Deezer Month, Deezer's other pages (kind "quiz" with a playlist or "", "aiplaylist"), the
    // notification center, new releases, an album's versions, an artist's biography and concerts.
    /// The last n months (1 for the banner), newest first.
    static func monthRecaps(_ n: Int = 12) async throws -> [MonthRecap] {
        try decode(await runFetch { PdmobileMonthRecapsJSON(n) }, as: [MonthRecap]?.self) ?? []
    }
    static func webPage(_ kind: String, _ id: String, lang: String, dark: Bool) async -> String {
        await runFetch { PdmobileWebPage(kind, id, "iOS", lang, dark) }
    }
    static func inbox() async throws -> Inbox { try decode(await runFetch { PdmobileNotificationsJSON() }, as: Inbox.self) }
    /// Marks the last read's notifications seen (the engine knows the newest).
    static func inboxSeen() async { await runFetch { PdmobileNotificationsSeen("") } }
    static func newReleases() async -> [Album] {
        (try? decode(await runFetch { PdmobileNewReleasesJSON() }, as: AlbumsResponse.self))?.albums ?? []
    }
    static func albumVersions(_ id: String) async -> [Album] {
        (try? decode(await runFetch { PdmobileAlbumVersionsJSON(id) }, as: AlbumsResponse.self))?.albums ?? []
    }
    static func artistAbout(_ id: String) async -> ArtistAbout? {
        try? decode(await runFetch { PdmobileArtistAboutJSON(id) }, as: ArtistAbout.self)
    }
    /// 1 when AI-generated music is filtered, 0 when not, -1 unknown.
    static func aiFilter() async -> Int { await runFetch { PdmobileAIFilter() } }
    static func setAIFilter(_ on: Bool) async -> Bool { await runFetch { PdmobileSetAIFilter(on) } }
    /// Reports a problem with a track (trackProblems); true when sent.
    static func reportTrack(_ id: String, _ problem: String) async -> Bool { await runFetch { PdmobileReportTrack(id, problem) } }

    // Music Together: the account's groups, a new one, a change (join with an id or its link,
    // leave, refresh the mix) and a group's mix.
    static func groups() async throws -> [MusicGroup] {
        try decode(await runFetch { PdmobileGroupsJSON() }, as: [MusicGroup]?.self) ?? []
    }
    static func createGroup() async -> Bool { (try? decode(await runFetch { PdmobileCreateGroupJSON("") }, as: MusicGroup.self)) != nil }
    static func groupChange(_ action: String, _ group: String) async -> Bool { await runFetch { PdmobileGroupChange(action, group) } }
    static func groupMix(_ id: String) async -> [Track] {
        (try? decode(await runFetch { PdmobileGroupMixJSON(id) }, as: TracksResponse.self))?.tracks ?? []
    }

    static var isPrivate: Bool { PdmobilePrivateSession() }
    static var smartDownloads: Int { PdmobileSmartDownloadsCount() }
    static var smartWifiOnly: Bool { PdmobileSmartDownloadsWifiOnly() }
    static func setSmartDownloads(_ count: Int, wifiOnly: Bool) async { await runFetch { PdmobileSetSmartDownloads(count, wifiOnly) } }
    static func setNetworkMetered(_ on: Bool) { Task { await runFetch { PdmobileSetNetworkMetered(on) } } }
    static func setScrobbleSession(_ json: String) { PdmobileSetScrobbleSession(json) }
    static var scrobbleSession: String { PdmobileScrobbleSession() }
    static func scrobble() async -> Scrobbling {
        (try? decode(await runFetch { PdmobileScrobbleJSON() }, as: Scrobbling.self)) ?? Scrobbling()
    }
    /// The reason connecting ListenBrainz failed ("token" when refused), "" once it took the token.
    static func scrobbleConnect(token: String) async -> String { errorOf(await runFetch { PdmobileScrobbleConnect(token) }) }
    static func scrobbleDisconnect() async -> String { errorOf(await runFetch { PdmobileScrobbleDisconnect() }) }
    private static func errorOf(_ js: String) -> String {
        (try? decoder.decode(ErrorResponse.self, from: Data(js.utf8)))?.error ?? ""
    }
    /// Clear queue: the playing row and those before it stay.
    static func clearQueue() async { await run { PdmobileClearQueue() } }

    // MARK: - Playback

    /// Plays an item as its kind says ("track", "episode", "live" a station from the live edge),
    /// leaving the queue the app holds as it is. False only on a failure: the engine answers 1
    /// started, 0 failed, 2 when a newer play (another tap, a remote) took over first.
    static func playItem(_ kind: String, _ id: String, durationMs: Int64) async -> Bool {
        await run { PdmobilePlayItem(kind, id, durationMs) != 0 }
    }

    // MARK: - Live radio

    /// The Radio page: favorite stations first, then Deezer's rows.
    static func radio() async throws -> RadioPage { try decode(await runFetch { PdmobileRadioJSON() }, as: RadioPage.self) }
    /// Stations whose name matches `query`; empty on failure.
    static func searchStations(_ query: String) async -> [Station] {
        (try? decode(await runFetch { PdmobileSearchStationsJSON(query, 20) }, as: [Station].self)) ?? []
    }
    static func pause() async { await run { PdmobilePause() } }
    static func resume() async { await run { PdmobileResume() } }
    static func stop() async { await run { PdmobileStop() } }
    static func seek(ms: Int64) async { await run { PdmobileSeek(ms) } }
    /// Async: when routed to a Connect device this becomes a blocking HTTP
    /// POST (15s timeout) engine-side — it must never run on the main thread.
    static func setVolume(_ v: Double) async { await run { PdmobileSetVolume(v) } }
    /// Suspends/resumes the local OS audio device (never Connect-routed);
    /// cheap and local, safe to call synchronously.
    static func setOutputSuspended(_ on: Bool) { PdmobileSetOutputSuspended(on) }
    static func volume() -> Double { PdmobileVolume() }
    static func state() -> Int { PdmobileState() }
    /// Moves when the format, repeat, shuffle, preview, volume, Connect device, private session or
    /// the session's end changes: the tick reads those only then.
    static func settingsVersion() -> Int64 { PdmobileSettingsVersion() }
    static func format() -> String { PdmobileFormat() }
    /// The chip for the playing stream ("MP3", "FLAC"): the engine's, no app splits the label.
    static func formatChip() -> String { PdmobileFormatChip() }

    /// The format chip's panel: the stream as it plays, what its decoder found, the setting.
    static func formatDetails() async -> FormatDetails? {
        let json = await runFetch { PdmobileFormatDetailsJSON() }
        return try! JSONDecoder().decode(FormatDetails.self, from: Data(json.utf8)) // the engine's own JSON
    }

    static func nowPlaying() async -> Track? {
        let json = await run { PdmobileNowPlaying() }
        guard let track = try? decode(json, as: Track.self), !track.id.isEmpty else { return nil }
        return track
    }

    // MARK: - Library writes

    static func addFavorite(_ id: String) async -> Bool { await runFetch { PdmobileAddFavorite(id) } }
    static func removeFavorite(_ id: String) async -> Bool { await runFetch { PdmobileRemoveFavorite(id) } }
    /// A search's top result; nil when there is none.
    static func bestResult(_ query: String) async -> SearchItem? {
        let item = try? decoder.decode(SearchItem.self, from: Data(await runFetch { PdmobileBestResultJSON(query) }.utf8))
        return item?.id.isEmpty == false ? item : nil
    }
    /// An album, artist, playlist or podcast among the favorites (kind "album", ...).
    static func setFavorite(_ kind: String, _ id: String, _ on: Bool) async -> Bool {
        await runFetch { PdmobileSetFavorite(kind, id, on) }
    }
    /// The engine's favorites set ("track:<id>", "album:<id>", ..., "own:<id>"); nil while it is
    /// not read. Its version moves on every change; both are memory reads.
    static func favoriteKeys() -> [String]? {
        try! decoder.decode([String]?.self, from: Data(PdmobileFavoriteKeysJSON().utf8)) // the engine's own JSON
    }
    static func addToPlaylist(_ playlistID: String, trackID: String) async -> Bool {
        await runFetch { PdmobileAddToPlaylist(playlistID, trackID) }
    }
    static func removeFromPlaylist(_ playlistID: String, trackID: String) async -> Bool {
        await runFetch { PdmobileRemoveFromPlaylist(playlistID, trackID) }
    }
    /// A new playlist, with tracks (their ids) in it when given.
    static func createPlaylist(_ title: String, trackIDs: [String] = []) async throws -> String {
        let ids = String(decoding: try! JSONSerialization.data(withJSONObject: trackIDs), as: UTF8.self) // strings
        return try decode(await runFetch { PdmobileCreatePlaylist(title, ids) }, as: CreatedPlaylist.self).id
    }
    static func deletePlaylist(_ id: String) async -> Bool { await runFetch { PdmobileDeletePlaylist(id) } }

    // MARK: - Settings

    static func setQuality(_ level: Int) { PdmobileSetQuality(level) }
    static func quality() -> Int { PdmobileQuality() }
    static func setReplayGain(_ on: Bool) { PdmobileSetReplayGain(on) }
    static func replayGain() -> Bool { PdmobileReplayGain() }
    static func setGapless(_ on: Bool) { PdmobileSetGapless(on) }
    static func gapless() -> Bool { PdmobileGapless() }
    static func setCrossfadeMS(_ ms: Int) { PdmobileSetCrossfadeMS(ms) }
    static func crossfadeMS() -> Int { PdmobileCrossfadeMS() }
    /// What follows a track played from search results: 0 the next results, 1 nothing,
    /// 2 the track's song radio.
    static func setAfterSearch(_ mode: String) { PdmobileSetAfterSearch(mode) }
    static func afterSearch() -> String { PdmobileAfterSearch() }

    /// On-disk raw-stream cache budget in MB (0 = disabled). Both read and write
    /// touch `media.json`, so they run off the main thread. The cache attaches to
    /// the player once at startup, so a change takes effect only at next launch.
    static func mediaCacheMB() async -> Int { await runFetch { PdmobileMediaCacheMB() } }
    @discardableResult
    static func setMediaCacheMB(_ mb: Int) async -> Bool { await runFetch { PdmobileSetMediaCacheMB(mb) } }

    // MARK: - Equalizer

    /// Full EQ + mono-downmix state. The DSP, persistence and the
    /// preset→"custom" flip on manual band edits all live engine-side; the UI
    /// only renders this state and forwards changes.
    static func eqState() async -> EQState? {
        let json = await runFetch { PdmobileEQJSON() }
        return try? decode(json, as: EQState.self)
    }

    /// EQ setters are cheap in-memory DSP-parameter writes (the engine
    /// debounces its own persistence), so they're safe to call synchronously.
    static func setEQEnabled(_ on: Bool) { applyEQ(["enabled": on]) }
    static func setEQMono(_ on: Bool) { applyEQ(["mono": on]) }
    static func setEQPreset(_ name: String) { applyEQ(["preset": name]) }
    static func setEQBand(index: Int, gainDb: Double) { applyEQ(["band": ["index": index, "gainDb": gainDb]]) }
    static func setEQPreamp(_ db: Double) { applyEQ(["preampDb": db]) }

    /// Serializes a partial EQ update for `PdmobileSetEQJSON` (every key optional).
    private static func applyEQ(_ fields: [String: Any]) {
        let json = String(decoding: try! JSONSerialization.data(withJSONObject: fields), as: UTF8.self) // numbers, strings, bools
        _ = PdmobileSetEQJSON(json)
    }

    // MARK: - Sleep timer

    /// Pause after `minutes` (with fade-out), or when the current track ends if
    /// `endOfTrack` is true. Passing `minutes <= 0` with `endOfTrack == false`
    /// cancels any pending timer.
    static func setSleepTimer(minutes: Int, endOfTrack: Bool) {
        PdmobileSetSleepTimer(minutes, endOfTrack ? 1 : 0)
    }
    static func cancelSleepTimer() { PdmobileCancelSleepTimer() }
    /// The sleep choice a running timer shows as (0 none, -1 end of track).
    static var sleepChoice: Int { Int(PdmobileSleepChoice()) }
    /// The values a setting offers, in order ("sleep" minutes with 0 off and -1 end of track,
    /// "speed", "smart" counts, "crossfade" ms): the engine's, the same in every app.
    static func choices(_ name: String) -> [Double] {
        (try? decoder.decode([Double].self, from: Data(PdmobileChoicesJSON(name).utf8))) ?? []
    }

    // MARK: - Connect

    static func discoverDevices(timeoutMs: Int) async -> [Device] {
        let json = await runFetch { PdmobileDiscoverDevices(timeoutMs) }
        return (try? decode(json, as: [Device].self)) ?? []
    }
    static func connectDevice(_ addr: String) async -> Bool { await run { PdmobileConnectDevice(addr) } }
    /// The last connectDevice failed because that device takes paired devices only.
    static var connectNeedsPairing: Bool { PdmobileConnectNeedsPairing() }
    /// Trades the 6-digit code the device shows for a session connectDevice uses.
    static func pairDevice(_ addr: String, code: String) async -> Bool { await run { PdmobilePairDevice(addr, code) } }
    /// A new code for another device: what the dialog says, and its Forget button's label ("" none).
    static func pairingHost() async -> (text: String, forget: String) {
        let json = await runFetch { PdmobilePairingHostJSON("") }
        let d = (try? JSONDecoder().decode([String: String].self, from: Data(json.utf8))) ?? [:]
        return (d["text"] ?? "", d["forget"] ?? "")
    }
    static func forgetPairedDevices() async { await run { PdmobileForgetPairedDevices() } }
    static func requirePairing() async -> Bool { await runFetch { PdmobileRequirePairing() } }
    static func setRequirePairing(_ on: Bool) async -> Bool {
        await runFetch { PdmobileSetRequirePairing(on); return PdmobileRequirePairing() }
    }
    static func disconnectDevice() async { await run { PdmobileDisconnectDevice() } }
    static func connectedDevice() -> String { PdmobileConnectedDevice() }
    /// Async like setVolume: Connect-routed, so a blocking HTTP POST engine-side.
    static func setRepeat(_ mode: Int) async { await run { PdmobileSetRepeat(mode) } }
    static func setShuffle(_ on: Bool) async { await run { PdmobileSetShuffle(on ? 1 : 0) } }
    /// The engine's current repeat mode ("off"|"all"|"one"). While routed to a
    /// Connect device this is the *remote host's* mode (its routed snapshot), so
    /// the UI can reflect casting/external changes. A cheap mutex-guarded read
    /// (no network), so — like `state`/`connectedDevice` — it's called directly.
    static func getRepeat() -> String { PdmobileGetRepeat() }
    /// Whether shuffle is on per the engine (the remote host's flag while
    /// casting). Cheap synchronous read, same as `getRepeat`.
    static func getShuffle() -> Bool { PdmobileGetShuffle() }

    // MARK: - The engine's queue

    /// Replaces the queue with `rows` and plays the row at `start`; false when it did not start
    /// (the engine answers 1 started, 0 failed, 2 when a newer play took over first).
    static func queuePlay(_ rows: [Track], start: Int) async -> Bool {
        let json = queueJSON(rows)
        return await run { PdmobileQueuePlay(json, start) != 0 }
    }
    /// Plays the queue's row at `index` (its place in the engine queue), as queuePlay answers.
    static func queueJump(_ index: Int) async -> Bool { await run { PdmobileQueueJump(index) != 0 } }
    /// Step the queue (shuffle and repeat applied) and play; Previous restarts a track played 3 s or more.
    static func next() async { await run { PdmobileNext() } }
    static func previous() async { await run { PdmobilePrevious() } }
    /// Where a restored queue's row starts when played, 0 when none waits.
    static func queueResumeMS() -> Int64 { PdmobileQueueResumeMS() }

    /// The engine queue: its rows, cursor and content version and, while shuffle is on, the play
    /// order from the playing row (places in tracks).
    struct QueueSnapshot: Decodable { let version: Int64; let index: Int; let tracks: [Track]; let order: [Int]? }
    /// Read and decoded off the main thread: a long queue is a large reply.
    static func queueSnapshot() async -> QueueSnapshot? {
        await runFetch { try? JSONDecoder().decode(QueueSnapshot.self, from: Data(PdmobileQueueJSON().utf8)) }
    }

    /// The list the next plays come from, for the listen log and the engine's radio top-up.
    static func setListenContext(_ type: String, _ id: String) { PdmobileSetListenContext(type, id) }

    /// An item's deezer.com link by its kind ("track", "live", "album", "artist", "playlist",
    /// "podcast", "episode"); empty when it has none.
    static func shareURL(_ kind: String, _ id: String) -> String { PdmobileItemShareURL(kind, id) }


    /// Whether an item of kind ("live" a station, "track", "episode") may take action: the engine's
    /// rule for every app.
    static func allows(_ kind: String, _ action: String) -> Bool { PdmobileRefusal(kind, action).isEmpty }

    /// A whole album or playlist queued after the playing track (next) or at the end of the
    /// engine queue (played when nothing is queued): the count, -1 on failure.
    /// Its tracks are a network read: it runs on the fetch queue so transport never waits behind it.
    static func queueCollection(_ kind: String, _ id: String, next: Bool) async -> Int {
        await runFetch { PdmobileQueueCollection(kind, id, next) }
    }
    /// A whole album or playlist into a playlist in one request: the count, -1 on failure.
    static func addCollectionToPlaylist(_ kind: String, _ id: String, _ playlistID: String) async -> Int {
        await runFetch { PdmobileAddCollectionToPlaylist(kind, id, playlistID) }
    }

    // MARK: - Engine queue edits (Up-Next screen)

    /// Removes the engine-queue row at `index` (the engine ignores the currently
    /// playing row and out-of-range indices, and bumps the queue version so
    /// remotes see the edit). Runs on the IO queue.
    static func queueRemove(_ index: Int) async { await run { PdmobileQueueRemove(index) } }
    /// Reorders the engine queue (`from` -> final index `to`); the cursor follows
    /// the tracks it referenced. Out-of-range / `from == to` are engine no-ops.
    static func queueMove(from: Int, to: Int) async { await run { PdmobileQueueMove(from, to) } }
    /// "Add to queue": after the playing row and the rows placed there before (Deezer's).
    static func queueAppend(_ tracks: [Track]) async {
        let json = queueJSON(tracks)
        await run {
            var err: NSError?
            _ = PdmobileAppendQueueJSON(json, &err)
        }
    }
    /// "Play next": right after the playing row, in order.
    static func queueInsertNext(_ tracks: [Track]) async {
        let json = queueJSON(tracks)
        await run { PdmobileQueueInsertNext(json) }
    }

    /// Rows as the engine queue takes them (bridge.Track): each with its kind and its list.
    static func queueJSON(_ tracks: [Track]) -> String {
        let arr: [[String: Any]] = tracks.map { t in
            [
                "id": t.id,
                "name": t.name,
                "durationMs": t.durationMs,
                "artistLine": t.artistLine,
                "artistId": t.artistId ?? "",
                "artists": t.artists.map { ["id": $0.id, "name": $0.name] },
                "albumId": t.albumId ?? "",
                "albumName": t.albumName,
                "artworkUrl": t.artworkUrl,
                "explicit": t.explicit,
                "live": t.isLive,
                "station": t.station,
                "kind": t.kind,
                "ctxType": t.ctxType,
                "ctxId": t.ctxId,
            ]
        }
        return String(decoding: try! JSONSerialization.data(withJSONObject: arr), as: UTF8.self) // plain values
    }

    // MARK: - The account's lists, pins, search history, episodes

    /// The account's own playlists (Add to playlist's list, what may be edited); nil when unread.
    static func ownPlaylists() async -> [Playlist]? {
        try? decode(await runFetch { PdmobileOwnPlaylistsJSON() }, as: PlaylistsResponse.self).playlists
    }
    /// Favorite albums, artists or podcasts (kind "album", "artist", "podcast"), newest first; nil when unread.
    struct LibraryReply: Decodable { var albums: [Album]? = nil; var artists: [ArtistInfo]? = nil; var podcasts: [Podcast]? = nil; var error: String? = nil }
    static func library(_ kind: String) async -> LibraryReply? {
        let r = try? decode(await runFetch { PdmobileLibraryJSON(kind) }, as: LibraryReply.self)
        return r?.error?.isEmpty == false ? nil : r
    }
    /// The sort a list was left in, kept across runs; setListSort keeps one.
    static func listSort(_ list: String) -> String { PdmobileListSort(list) }
    static func setListSort(_ list: String, _ sort: String) { PdmobileSetListSort(list, sort) }

    /// What the account pinned to Home, in its order; nil when the reply failed.
    static func pinned() async -> [SearchItem]? {
        struct Reply: Decodable { let items: [SearchItem]? }
        return (try? decode(await runFetch { PdmobilePinnedJSON() }, as: Reply.self))?.items
    }
    /// Pins an item to Home or unpins it (type "Album", "Playlist", ...): 1 done, 2 Home is full, 0 failed.
    static func setPinned(_ type: String, _ id: String, _ on: Bool) async -> Int { await runFetch { PdmobileSetPinned(type, id, on) } }
    /// Keeps a track ("track") or an artist ("artist") out of the recommendations.
    static func setRecommendationBan(_ kind: String, _ id: String, _ on: Bool) async -> Bool {
        await runFetch { PdmobileSetRecommendationBan(kind, id, on) }
    }

    /// The account's last search picks, newest first.
    static func searchHistory(_ n: Int) async -> [SearchItem] {
        (try? decode(await runFetch { PdmobileSearchHistoryJSON(n) }, as: [SearchItem]?.self)) ?? []
    }
    /// Records a pick from a search; it outlives the page that made it.
    static func addSearchHistory(_ type: String, _ id: String) { Task.detached { _ = PdmobileAddSearchHistory(type, id) } }
    /// Empties the account's search history and the queries kept on this device.
    static func clearSearchHistory() async -> Bool { await runFetch { PdmobileClearSearchHistory() } }
    /// The queries searched on this device, newest first; also offline.
    static func searchQueries(_ n: Int) async -> [String] {
        struct Q: Decodable { let q: String }
        return ((try? decode(await runFetch { PdmobileSearchQueriesJSON(n) }, as: [Q]?.self)) ?? []).map(\.q)
    }
    static func addSearchQuery(_ q: String) {
        guard !q.trimmingCharacters(in: .whitespaces).isEmpty else { return }
        Task.detached { _ = PdmobileAddSearchQuery(q) }
    }
    static func removeSearchQuery(_ q: String) async -> Bool { await runFetch { PdmobileRemoveSearchQuery(q) } }

    /// An own playlist's title, description and flags; nil when unread.
    struct PlaylistInfo: Codable, Equatable { var title = ""; var description = ""; var isPrivate = false; var isCollaborative = false }
    static func playlistDetails(_ id: String) async -> PlaylistInfo? {
        try? decode(await runFetch { PdmobilePlaylistDetailsJSON(id) }, as: PlaylistInfo.self)
    }
    static func updatePlaylist(_ id: String, _ info: PlaylistInfo) async -> Bool {
        let json = String(decoding: try! JSONEncoder().encode(info), as: UTF8.self) // plain values
        return await runFetch { PdmobileUpdatePlaylist(id, json) }
    }
    /// The playlist's tracks in this order (their ids).
    static func reorderPlaylist(_ id: String, _ ids: [String]) async -> Bool {
        let json = String(decoding: try! JSONSerialization.data(withJSONObject: ids), as: UTF8.self) // strings
        return await runFetch { PdmobileReorderPlaylist(id, json) }
    }
    /// What a playlist's clean-up would remove and the engine's question; nil when unread.
    struct Cleanup: Decodable {
        struct Row: Decodable { let id: String }
        var duplicates: [Row] = []
        var unavailable: [Row] = []
        var question: String? = nil
        var line: String = ""
        var removed: String? = nil
        var ids: [String] { (duplicates + unavailable).map(\.id) }
    }
    static func playlistCleanup(_ id: String) async -> Cleanup? {
        try? decode(await runFetch { PdmobilePlaylistCleanup(id) }, as: Cleanup.self)
    }
    static func removeFromPlaylistAll(_ id: String, _ ids: [String]) async -> Bool {
        let json = String(decoding: try! JSONSerialization.data(withJSONObject: ids), as: UTF8.self) // strings
        return await runFetch { PdmobileRemoveFromPlaylistAll(id, json) }
    }
    /// Makes playlist title of a CSV file's text; the engine's line says how it went.
    static func importPlaylistCSV(_ data: String, title: String) async -> String? {
        struct Reply: Decodable { var line: String? }
        return (try? decode(await runFetch { PdmobileImportPlaylistCSV(data, title) }, as: Reply.self))?.line
    }
    static func historyCSV() async -> String { await runFetch { PdmobileHistoryCSV() } }
    /// A track's details (artists, album, number, length, date, BPM, ISRC, credits); nil on failure.
    static func trackInfo(_ id: String) async -> TrackInfo? {
        let info = try? decode(await runFetch { PdmobileTrackInfoJSON(id) }, as: TrackInfo.self)
        return info?.id.isEmpty == false ? info : nil
    }

    /// Where each episode was left (seconds) and whether it was heard, by episode id.
    static func bookmarks() async -> [String: Bookmark] {
        let json = await runFetch { PdmobileEpisodeBookmarksJSON() }
        guard let o = try? JSONSerialization.jsonObject(with: Data(json.utf8)) as? [String: Any] else { return [:] }
        var out: [String: Bookmark] = [:]
        for (k, v) in o {
            guard let b = v as? [String: Any] else { continue } // "error" is a string
            out[k] = Bookmark(offsetSec: (b["offset"] as? NSNumber)?.int64Value ?? 0, heard: b["heard"] as? Bool ?? false)
        }
        return out
    }
    static func markEpisodePlayed(_ id: String, _ played: Bool) async -> Bool { await runFetch { PdmobileMarkEpisodePlayed(id, played) } }

    // MARK: - Offline music

    /// Pins an album, playlist or track for offline play: the reason it was refused, "" when taken.
    static func pinOffline(_ kind: String, _ id: String) async -> String { errorOf(await runFetch { PdmobilePinOffline(kind, id) }) }
    static func unpinOffline(_ kind: String, _ id: String) async -> String { errorOf(await runFetch { PdmobileUnpinOffline(kind, id) }) }
    /// The pins, newest first (the single tracks as kind "track", id ""); nil when unread.
    static func offlineCollections() async -> [OfflineCollection]? {
        struct Reply: Decodable { let collections: [OfflineCollection]?; let error: String? }
        guard let r = try? decode(await runFetch { PdmobileOfflineCollectionsJSON() }, as: Reply.self), r.error?.isEmpty != false else { return nil }
        return r.collections ?? []
    }
    static func offlineTracks(_ kind: String, _ id: String) async -> [Track]? {
        try? decode(await runFetch { PdmobileOfflineTracksJSON(kind, id) }, as: TracksResponse.self).tracks
    }
    /// The offline fetches running or stopped with a reason.
    static func offlineProgress() async -> [OfflineJob] {
        struct Reply: Decodable { let jobs: [OfflineJob]? }
        return (try? decode(await runFetch { PdmobileOfflineProgressJSON() }, as: Reply.self))?.jobs ?? []
    }
    static var offlineMode: Bool {
        get { PdmobileOfflineMode() }
        set { PdmobileSetOfflineMode(newValue) }
    }

    // MARK: - Another player of the account

    /// What another session of the account plays, nil when none.
    static func elsewhere() -> Elsewhere? {
        guard let e = try? decoder.decode(Elsewhere.self, from: Data(PdmobileElsewhereJSON().utf8)), e.untilMs > 0 else { return nil }
        return e
    }
    /// The queue of the Purple Disc host on the network that plays trackID, nil when none does.
    static func takeOver(_ trackID: String) async -> TakeOver? {
        let json = await runFetch { PdmobileTakeOverJSON(trackID) }
        guard !json.isEmpty, let t = try? decode(json, as: TakeOver.self), !t.tracks.isEmpty else { return nil }
        return t
    }

    // MARK: - Account settings, cache, control API

    /// The account's explicit-content level and the levels it may choose; nil when unread.
    static func explicit() async -> ExplicitSetting? {
        try? decode(await runFetch { PdmobileExplicitJSON() }, as: ExplicitSetting.self)
    }
    static func setExplicitLevel(_ level: String) async -> Bool { await runFetch { PdmobileSetExplicitLevel(level) } }
    /// One player at a time: another session of the account stops this one.
    static var singleDevice: Bool {
        get { PdmobileSingleDevice() }
        set { PdmobileSetSingleDevice(newValue) }
    }
    /// Cached songs not played for this many days are removed (0: never).
    static func mediaCacheMaxAgeDays() async -> Int { await runFetch { PdmobileMediaCacheMaxAgeDays() } }
    @discardableResult
    static func setMediaCacheMaxAgeDays(_ days: Int) async -> Bool { await runFetch { PdmobileSetMediaCacheMaxAgeDays(days) } }
    /// Clears the stream cache, keeping the offline copies.
    static func clearMediaCache() async -> Bool { await runFetch { PdmobileClearMediaCache(0) != 0 } }
    /// The local control API: on or off, its address and token.
    struct ControlConfig: Decodable, Equatable { var enabled = false; var addr = ""; var token = "" }
    static func controlConfig() async -> ControlConfig {
        (try? decode(await runFetch { PdmobileControlConfigJSON() }, as: ControlConfig.self)) ?? ControlConfig()
    }
    static func setControlConfig(_ c: ControlConfig) async { await runFetch { PdmobileSetControlConfig(c.enabled, c.addr, c.token) } }
    /// Opens the audio output afresh (after the system's media services reset).
    static func reopenOutput() async -> Bool { await run { PdmobileReopenOutput() } }

    // MARK: - Web remote

    static func webRemoteSetEnabled(_ on: Bool) { PdmobileWebRemoteSetEnabled(on ? 1 : 0) }
    static func webRemoteInfo() async -> WebRemoteInfo? {
        let json = await runFetch { PdmobileWebRemoteInfo() }
        return try? decode(json, as: WebRemoteInfo.self)
    }
    static func webRemoteQRPNG() async -> Data? { await runFetch { PdmobileWebRemoteQRPNG() } }

    // MARK: - Purple Disc Connect host (make this device controllable)

    static func connectHostSetEnabled(_ on: Bool) { PdmobileConnectHostSetEnabled(on ? 1 : 0) }
    static func connectHostInfo() async -> ConnectHostInfo? {
        let json = await runFetch { PdmobileConnectHostInfo() }
        return try? decode(json, as: ConnectHostInfo.self)
    }

    // MARK: - Downloads (premium-only)

    /// Starts downloading a track, album or playlist (kind "track", "album", "playlist") as a job:
    /// its id; the same item already running answers that job's.
    static func downloadStart(_ kind: String, _ id: String, title: String) async -> Int64 {
        await runFetch { PdmobileDownloadStart(kind, id, title) }
    }
    /// The download jobs, newest first.
    static func downloadJobs() async -> [DownloadJob] {
        (try? decode(await runFetch { PdmobileDownloadJobsJSON() }, as: [DownloadJob]?.self)) ?? []
    }
    static func downloadCancel(_ id: Int64) async -> Bool { await runFetch { PdmobileDownloadCancel(id) } }

    /// The current download folder (env / config / default).
    static func downloadDir() async -> String { await runFetch { PdmobileDownloadDir() } }
    /// Downloads go to dir ("" the default); false when it is refused.
    @discardableResult
    static func setDownloadDir(_ dir: String) -> Bool { PdmobileSetDownloadDir(dir) }
    /// True when the current track is Deezer's 30-second preview fallback — rare;
    /// a Free account normally streams the full 128 kbps track. Cheap engine read,
    /// so (like `state`/`volume`) it's called directly.
    static func isPreview() -> Bool { PdmobileIsPreview() }

    // MARK: - Free-tier ads / play reporting (Deezer Free only)

    /// Whether the Free-tier ads / play-reporting opt-out is on. Only meaningful
    /// for a Deezer Free account — paid plans carry no ads.
    static func adsDisabled() async -> Bool { await runFetch { PdmobileAdsDisabled() } }
    @discardableResult
    static func setAdsDisabled(_ disabled: Bool) async -> Bool { await runFetch { PdmobileSetAdsDisabled(disabled) } }

    // MARK: - Misc

    static func fetch(_ url: String) async -> Data? { await runFetch { PdmobileFetch(url) } }

    /// Out of sight the engine runs its goroutines on one thread; in sight again, on all.
    static func setBackground(_ on: Bool) { PdmobileSetBackground(on) }

    private struct WashReply: Decodable { let color: String; let alpha: Double }

    /// A cover's dominant color as 0xRRGGBB and how much of it may lie over the background
    /// behind text (black under white text in dark mode, white under black) while the text
    /// keeps 4.5:1 (CoverWash); nil when its picture could not be read.
    static func coverWash(_ url: String, dark: Bool) async -> (rgb: UInt32, alpha: Double)? {
        let json = await runFetch { PdmobileCoverWash(url, dark ? "#000000" : "#ffffff", dark ? "#ffffff" : "#000000") }
        guard let w = try? decode(json, as: WashReply.self), w.color.count == 7,
              let rgb = UInt32(w.color.dropFirst(), radix: 16) else { return nil }
        return (rgb, w.alpha)
    }

    /// The same over a given surface with a given text color ("#rrggbb"), as the widget uses.
    static func coverWash(_ url: String, surface: String, text: String) async -> (rgb: UInt32, alpha: Double)? {
        let json = await runFetch { PdmobileCoverWash(url, surface, text) }
        guard let w = try? decode(json, as: WashReply.self), w.color.count == 7,
              let rgb = UInt32(w.color.dropFirst(), radix: 16) else { return nil }
        return (rgb, w.alpha)
    }
}
