import Foundation

// Wire models for the Pdmobile (gomobile) engine.
//
// Most browse endpoints (Home/Search/Charts/Playlists/Favorites/Flow/ArtistTop)
// marshal purpose-built DTOs with explicit `json:"..."` tags — lowerCamelCase
// keys (id, name, durationMs, artistLine, artworkUrl, ...).
//
// A few endpoints (ArtistProfile, Lyrics, SearchPodcasts, PodcastEpisodes)
// marshal the engine's internal Go structs directly with NO json tags, so Go's
// default encoding emits the exported field names verbatim (ID, Name,
// DurationMS, ArtworkURL, ...). Track/Album/ArtistInfo below use a
// dual-casing decoder so the same model works for every endpoint regardless
// of which casing the engine used.

// MARK: - Dynamic key decoding helpers

struct AnyCodingKey: CodingKey {
    let stringValue: String
    var intValue: Int? { nil }
    init?(stringValue: String) { self.stringValue = stringValue }
    init?(intValue: Int) { nil }
}

extension KeyedDecodingContainer where Key == AnyCodingKey {
    private func k(_ s: String) -> AnyCodingKey { AnyCodingKey(stringValue: s)! }

    func first(_ keys: [String], default def: String = "") -> String {
        for key in keys { if let v = try? decode(String.self, forKey: k(key)) { return v } }
        return def
    }
    func firstOpt(_ keys: [String]) -> String? {
        for key in keys { if let v = try? decode(String.self, forKey: k(key)) { return v } }
        return nil
    }
    func first(_ keys: [String], default def: Int64 = 0) -> Int64 {
        for key in keys {
            if let v = try? decode(Int64.self, forKey: k(key)) { return v }
            if let v = try? decode(Double.self, forKey: k(key)) { return Int64(v) }
        }
        return def
    }
    func first(_ keys: [String], default def: Int = 0) -> Int {
        for key in keys { if let v = try? decode(Int.self, forKey: k(key)) { return v } }
        return def
    }
    func first(_ keys: [String], default def: Bool = false) -> Bool {
        for key in keys { if let v = try? decode(Bool.self, forKey: k(key)) { return v } }
        return def
    }
    func first<T: Decodable>(_ keys: [String], as type: [T].Type) -> [T] {
        for key in keys { if let v = try? decode([T].self, forKey: k(key)) { return v } }
        return []
    }
}

// MARK: - Core models

struct Artist: Decodable, Hashable {
    let id: String
    let name: String

    init(id: String, name: String) {
        self.id = id
        self.name = name
    }

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: AnyCodingKey.self)
        id = c.first(["id", "ID"])
        name = c.first(["name", "Name"])
    }
}

struct Track: Decodable, Hashable, Identifiable {
    let id: String
    let name: String
    let durationMs: Int64
    let artists: [Artist]
    let artistLine: String
    let artistId: String?
    let albumName: String
    let artworkUrl: String
    let explicit: Bool
    /// A radio station (kind "live"): what it may do is the engine's answer (`Engine.allows`).
    /// A playing station's name is what it plays now, `station` its name.
    var isLive = false
    var station = ""
    var reconnecting = false
    var albumId: String?
    /// A podcast episode adapted to a track (it has a speed, no like).
    var isEpisode = false
    /// The list a queue row was played from (Deezer's listen log), kept by the engine with the row.
    var ctxType = ""
    var ctxId = ""
    /// When a liked or playlist track was added (unix s), 0 when unknown.
    var addedAt: Int64 = 0

    /// Manual constructor (e.g. adapting a podcast `Episode` to a `Track` for
    /// the player queue) — the engine only ever adapts episodes client-side.
    init(id: String, name: String, durationMs: Int64, artists: [Artist] = [],
         artistLine: String? = nil, artistId: String? = nil, albumName: String = "",
         artworkUrl: String = "", explicit: Bool = false, isLive: Bool = false, station: String = "") {
        self.isLive = isLive
        self.station = station
        self.id = id
        self.name = name
        self.durationMs = durationMs
        self.artists = artists
        self.artistLine = artistLine ?? artists.map(\.name).joined(separator: ", ")
        self.artistId = artistId ?? artists.first?.id
        self.albumName = albumName
        self.artworkUrl = artworkUrl
        self.explicit = explicit
    }

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: AnyCodingKey.self)
        id = c.first(["id", "ID"])
        name = c.first(["name", "Name", "title", "Title"])
        durationMs = c.first(["durationMs", "DurationMS"])
        let artists: [Artist] = c.first(["artists", "Artists"], as: [Artist].self)
        self.artists = artists
        artistLine = c.firstOpt(["artistLine"]) ?? artists.map(\.name).joined(separator: ", ")
        artistId = c.firstOpt(["artistId"]) ?? artists.first?.id
        albumName = c.first(["albumName", "AlbumName"])
        artworkUrl = c.first(["artworkUrl", "ArtworkURL"])
        explicit = c.first(["explicit", "Explicit"])
        isLive = c.first(["live"], default: false)
        station = c.first(["station"], default: "")
        reconnecting = c.first(["reconnecting"], default: false)
        albumId = c.firstOpt(["albumId", "AlbumID"])
        isEpisode = c.first(["kind"], default: "") == "episode"
        ctxType = c.first(["ctxType"], default: "")
        ctxId = c.first(["ctxId"], default: "")
        addedAt = c.first(["addedAt"], default: Int64(0))
    }

    /// The kind the engine's rules and calls take: "live" a station, "episode", else "track".
    var kind: String { isLive ? "live" : isEpisode ? "episode" : "track" }

    /// Line two of a playing item: a station's song artist and the station (just the artist
    /// when the title already is the station), else the artist.
    var secondLine: String {
        guard isLive else { return artistLine }
        return [artistLine, station == name ? "" : station].filter { !$0.isEmpty }.joined(separator: " · ")
    }

    var durationText: String { Self.timeText(durationMs) }

    static func timeText(_ ms: Int64) -> String {
        let s = max(0, ms) / 1000
        return String(format: "%d:%02d", s / 60, s % 60)
    }
}

struct Album: Decodable, Hashable, Identifiable {
    let id: String
    let name: String
    let artists: [Artist]
    let artworkUrl: String
    var artistLine: String { artists.map(\.name).joined(separator: ", ") }

    /// An album known by its id and name only (a Stats row): its page reads the rest.
    init(id: String, name: String, artworkUrl: String) {
        self.id = id
        self.name = name
        self.artists = []
        self.artworkUrl = artworkUrl
    }

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: AnyCodingKey.self)
        id = c.first(["id", "ID"])
        name = c.first(["name", "Name"])
        artists = c.first(["artists", "Artists"], as: [Artist].self)
        artworkUrl = c.first(["artworkUrl", "ArtworkURL"])
    }
}

struct ArtistInfo: Decodable, Hashable, Identifiable {
    let id: String
    let name: String
    let artworkUrl: String
    let nbFans: Int

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: AnyCodingKey.self)
        id = c.first(["id", "ID"])
        name = c.first(["name", "Name"])
        artworkUrl = c.first(["artworkUrl", "ArtworkURL"])
        nbFans = c.first(["nbFans", "NbFans"])
    }
}

struct Playlist: Decodable, Hashable, Identifiable {
    let id: String
    let name: String
    let owner: String
    let trackCount: Int
    let artworkUrl: String
}

// MARK: - Response wrappers

/// A tracks reply; an album's or playlist's also names its title, picture and owner.
struct TracksResponse: Decodable { let tracks: [Track]; var title: String? = nil; var picture: String? = nil; var owner: String? = nil }
struct AlbumsResponse: Decodable { let albums: [Album]? }
struct PlaylistsResponse: Decodable { let playlists: [Playlist] }
struct ErrorResponse: Decodable { let error: String }
struct CreatedPlaylist: Decodable { let id: String }

struct SearchResponse: Decodable {
    let tracks: [Track]
    let albums: [Album]
    let playlists: [Playlist]
    let artists: [ArtistInfo]?
}

struct HomeResponse: Decodable {
    let topTracks: [Track]
    let topAlbums: [Album]
    let playlists: [Playlist]
}

struct ChartsResponse: Decodable {
    let tracks: [Track]
    let albums: [Album]
    let artists: [ArtistInfo]
    let playlists: [Playlist]
}

/// A charts genre; "0" is all genres.
struct Genre: Decodable, Hashable, Identifiable { let id: String; let name: String }
struct GenresResponse: Decodable { let genres: [Genre] }

// ArtistProfile: {artist, top, albums, related}.
struct ArtistProfilePage: Decodable {
    let artist: ArtistInfo
    let top: [Track]
    let albums: [Album]
    let related: [ArtistInfo]
}

// Lyrics: {plain, synced: [{timeMs, text}], isSynced}.
struct LyricLine: Decodable, Hashable {
    let timeMs: Int64
    let text: String
    /// The line spelled in Latin letters when it is in another script.
    let latin: String?
}

/// A failure or a refusal decodes as the error's kind (engine.ErrorKind) with no lines; source is
/// "lrclib" for the engine's second source.
struct Lyrics: Decodable {
    var plain = ""
    var synced: [LyricLine] = []
    var source = ""
    var kind = ""
    /// Each line of plain in Latin letters ("" for one in them already); empty when none is.
    var plainLatin: [String] = []
    var isSynced: Bool { !synced.isEmpty }

    enum CodingKeys: String, CodingKey { case plain, synced, source, kind, plainLatin }

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        plain = try c.decodeIfPresent(String.self, forKey: .plain) ?? ""
        synced = try c.decodeIfPresent([LyricLine].self, forKey: .synced) ?? []
        source = try c.decodeIfPresent(String.self, forKey: .source) ?? ""
        kind = try c.decodeIfPresent(String.self, forKey: .kind) ?? ""
        plainLatin = try c.decodeIfPresent([String].self, forKey: .plainLatin) ?? []
    }
}

// Podcasts (documented lowercase wire contract, same keys as pdmobile/corelib).
struct Podcast: Decodable, Hashable, Identifiable {
    let id: String
    let name: String
    let description: String
    let artworkUrl: String
    let episodeCount: Int
}
struct PodcastsResponse: Decodable { let podcasts: [Podcast] }

/// An item a search, the search history or Home's pins name: type "Track", "Album", "Artist",
/// "Playlist" or "Podcast".
struct SearchItem: Decodable, Hashable {
    let type: String
    let id: String
    var title: String? = nil
    var subtitle: String? = nil
    var picture: String? = nil
}

/// A track's details (TrackInfoJSON); fields Deezer does not give are absent.
struct TrackInfo: Decodable {
    struct Credit: Decodable, Hashable { let id: String; let name: String; var role: String? = nil }
    struct AlbumInfo: Decodable { var id: String? = nil; var title: String? = nil; var releaseDate: String? = nil; var label: String? = nil; var genres: [String]? = nil }
    struct Contributor: Decodable, Hashable { let roleKey: String; let names: [String] }
    let id: String
    let title: String
    var version: String? = nil
    var artists: [Credit]? = nil
    var album: AlbumInfo? = nil
    var trackNumber: Int? = nil
    var diskNumber: Int? = nil
    var durationMs: Int64? = nil
    var releaseDate: String? = nil
    var bpm: Double? = nil
    var isrc: String? = nil
    var copyright: String? = nil
    var contributors: [Contributor]? = nil
    /// The engine's lines: loudness and ReplayGain, and for the playing track the player's volume.
    var loudnessLine: String? = nil
    var volumeLine: String? = nil
}

/// An episode's bookmark: where it was left (seconds) and whether it was heard.
struct Bookmark: Hashable { let offsetSec: Int64; let heard: Bool }

/// A pinned album or playlist, or the single-track pins (kind "track", id "").
struct OfflineCollection: Decodable, Hashable, Identifiable {
    let kind: String
    let id: String
    var title: String? = nil
    var cover: String? = nil
    var trackCount: Int? = nil
    var fetched: Int? = nil
    var bytes: Int64? = nil
    var key: String { kind + ":" + id }
}

/// An offline fetch: running, or stopped with its reason.
struct OfflineJob: Decodable, Hashable {
    let kind: String
    let id: String
    var done: Int? = nil
    var total: Int? = nil
    var failed: Int? = nil
    var error: String? = nil
}

/// A download job (DownloadJobsJSON): state "queued", "running", "done", "failed" or "canceled".
struct DownloadJob: Decodable, Hashable, Identifiable {
    let id: Int64
    var kind: String? = nil
    var title: String? = nil
    let state: String
    var done: Int? = nil
    var total: Int? = nil
    var saved: Int? = nil
    var failed: Int? = nil
    var error: String? = nil
    var path: String? = nil
    var dir: String? = nil
    var active: Bool { state == "queued" || state == "running" }
}

/// What another session of the account plays (ElsewhereJSON); no track for an unnamed one.
struct Elsewhere: Decodable, Equatable {
    var track: Track? = nil
    var untilMs: Int64 = 0
}

/// The queue of the Purple Disc host that plays a track (TakeOverJSON).
struct TakeOver: Decodable {
    let tracks: [Track]
    var index: Int? = nil
    var positionMs: Int64? = nil
    var shuffle: Bool? = nil
    var `repeat`: String? = nil
}

/// The account's explicit-content level and the levels it may choose.
struct ExplicitSetting: Decodable, Equatable {
    let level: String
    var available: [String]? = nil
    var canEdit: Bool? = nil
}

struct Episode: Decodable, Hashable, Identifiable {
    let id: String
    let title: String
    let description: String
    let artworkUrl: String
    let durationMs: Int64
    let releaseDate: String
    let podcastName: String
    var durationText: String { Track.timeText(durationMs) }
}
struct EpisodesResponse: Decodable { let episodes: [Episode] }

// Account (DZAccountJSON — tagged lowerCamelCase).
/// A member of the Family plan (ProfilesJSON). `picture` is "" when the member has none.
struct FamilyProfile: Decodable, Identifiable, Sendable {
    let userId: String
    let name: String
    let picture: String
    let current: Bool
    var id: String { userId }
}

struct Account: Decodable {
    let userId: String
    let name: String
    let offer: String
    let canHq: Bool
    let canHifi: Bool
    let premium: Bool
    let loggedIn: Bool
}

// Connect device (bare JSON array from PdmobileDiscoverDevices).
struct Device: Decodable, Hashable, Identifiable {
    let name: String
    let addr: String
    let client: String
    let version: String
    var id: String { addr }

    var typeLabel: String {
        switch client {
        case "tui": return String(localized: "Terminal")
        case "darwin", "macos": return String(localized: "Mac")
        case "windows": return String(localized: "Windows")
        case "linux", "gnome", "kde": return String(localized: "Linux")
        case "android": return String(localized: "Android")
        case "ios": return String(localized: "iPhone/iPad")
        default: return client.isEmpty ? String(localized: "Device") : client.capitalized
        }
    }
    var symbol: String {
        switch client {
        case "tui": return "terminal"
        case "darwin", "macos": return "laptopcomputer"
        case "windows": return "pc"
        case "linux", "gnome", "kde": return "desktopcomputer"
        case "android": return "candybarphone"
        case "ios": return "iphone"
        default: return "hifispeaker.fill"
        }
    }
}

// Phone remote / web remote pairing info.
struct WebRemoteInfo: Decodable {
    let enabled: Bool
    let code: String
    let url: String
    let port: Int
}

// Purple Disc Connect host info (PdmobileConnectHostInfo) — this device advertised
// as a controllable Connect target on the LAN. addr/name empty when disabled.
struct ConnectHostInfo: Decodable {
    let enabled: Bool
    let addr: String
    let port: Int
    let name: String
}

// Update-check result (PdmobileCheckUpdate) — tagged lowerCamelCase.
// A network failure comes back with hasUpdate == false.
struct UpdateInfo: Decodable {
    let current: String
    let latest: String
    let hasUpdate: Bool
    let url: String
    let notes: String
}

// Equalizer + mono-downmix state (PdmobileEQJSON — tagged lowerCamelCase,
// same wire shape on every client). `gainsDb` has exactly 10 values matching
// the band centers in `bands`; `preset` is one of `presets` or "custom".
struct EQState: Decodable {
    let enabled: Bool
    let mono: Bool
    let preampDb: Double
    let gainsDb: [Double]
    let preset: String
    let bands: [Double]
    let presets: [String]
}

// PlayerState mirrors audio.State in the Go core.
enum PlayerState: Int {
    case stopped = 0, loading, playing, paused, errored
}

// MARK: - Listening history (machine-local)

// One listened-to track from the local history log (PdmobileHistoryRecentJSON —
// tagged lowerCamelCase, same shape the control API's /history/recent serves).
struct HistoryEntry: Decodable, Hashable, Identifiable {
    let trackId: String
    let title: String
    let artist: String
    let album: String?
    let startedAt: Int64        // unix seconds
    let durationPlayedSec: Int64 // seconds actually listened
    // "" / "track" = song, "episode" = podcast. Absent on legacy rows (the field
    // is omitempty engine-side), so it's optional and decodes to nil there.
    let kind: String?

    // Distinct rows even when the same track appears multiple times.
    var id: String { "\(trackId)-\(startedAt)" }

    /// A podcast episode rather than a song: replay routes through the episode player.
    var isEpisode: Bool { kind == "episode" }

    /// Adapt a history row to a Track so it can flow through the normal player
    /// queue (duration is unknown here: the engine resolves the real one). A station
    /// stays a station, under its name.
    var asTrack: Track {
        kind == "live"
            ? Track(id: trackId, name: title, durationMs: 0, isLive: true, station: title)
            : Track(id: trackId, name: title, durationMs: 0, artistLine: artist, albumName: album ?? "")
    }

    /// Adapt an episode history row to an Episode so it replays via the podcast
    /// player. Total duration isn't stored in history (the engine reports 0 for
    /// podcasts and resolves what it can), so it's left 0.
    var asEpisode: Episode {
        Episode(id: trackId, title: title, description: "", artworkUrl: "",
                durationMs: 0, releaseDate: "", podcastName: artist)
    }
}

// The stats' rows (PdmobileStatsJSON — tagged lowerCamelCase).
struct HistoryTrackStat: Decodable, Hashable, Identifiable {
    let trackId: String
    let title: String
    let artist: String
    let plays: Int
    let totalSec: Int64
    let album: String?
    /// The track id, or artist and title for an entry without one (the engine groups those so).
    var id: String { trackId.isEmpty ? "\(artist)\u{0}\(title)" : trackId }

    var asTrack: Track {
        Track(id: trackId, name: title, durationMs: 0, artistLine: artist, albumName: album ?? "")
    }
}

struct HistoryArtistStat: Decodable, Hashable, Identifiable {
    let artist: String
    let plays: Int
    let totalSec: Int64
    let pictureUrl: String?
    var id: String { artist }
}

struct HistoryAlbumStat: Decodable, Hashable, Identifiable {
    let album: String
    let albumId: String?
    let artist: String
    let artworkUrl: String?
    let plays: Int
    var id: String { album + "\u{1}" + artist }
}

/// The listening stats over a period (PdmobileStatsJSON): weekdays Monday first and hours count
/// song plays.
struct ListeningStats: Decodable {
    let seconds: Int64
    let tracks: [HistoryTrackStat]
    let artists: [HistoryArtistStat]
    let albums: [HistoryAlbumStat]
    let weekdays: [Int]
    let hours: [Int]

    static let empty = ListeningStats(seconds: 0, tracks: [], artists: [], albums: [], weekdays: Array(repeating: 0, count: 7), hours: Array(repeating: 0, count: 24))
}

/// ListenBrainz's settings row: name the connected account (none while not connected); error its
/// last refusal; lastfm the Deezer page where the account connects Last.fm.
struct Scrobbling: Decodable {
    var name: String?
    var error: String?
    var lastfm: String?
}

// MARK: - Discover

/// A month of My Deezer Month; its story opens once available.
struct MonthRecap: Decodable, Hashable {
    let year: Int
    let month: Int
    let available: Bool
    let seen: Bool
    let message: String?
    let picture: String?
    /// The web page's id for the month.
    var key: String { "\(year)-\(month)" }
}

/// An entry of the notification center; kind and itemId name what it opens.
struct InboxItem: Decodable, Hashable, Identifiable {
    let id: String
    let title: String
    let subtitle: String?
    let footer: String?
    let picture: String?
    let kind: String?
    let itemId: String?
    let date: String
    let read: Bool
}

/// The notification center, newest first, and how many came since the last look.
struct Inbox: Decodable {
    let items: [InboxItem]
    let unseen: Int

    enum CodingKeys: String, CodingKey { case items, unseen }

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        items = try c.decodeIfPresent([InboxItem].self, forKey: .items) ?? []
        unseen = try c.decode(Int.self, forKey: .unseen)
    }
}

struct Concert: Decodable, Hashable, Identifiable {
    let id: String
    let name: String
    let date: String
    let venue: String?
    let city: String?
    let country: String?
    var place: String { [venue, city, country].compactMap { $0 }.filter { !$0.isEmpty }.joined(separator: ", ") }
}

struct ArtistAbout: Decodable {
    let bio: String?
    let concerts: [Concert]?
}

/// One of the account's Flows: a mood, or a genre (group).
struct FlowMood: Decodable, Hashable, Identifiable {
    let id: String
    let title: String
    let group: String?
}

/// A genre a Flow draws from, on or off.
struct FlowGenre: Decodable, Hashable, Identifiable {
    let id: String
    let title: String
    let artists: [String]?
    let on: Bool
}

/// A Music Together group: its mix plays once ready (a friend joined).
struct MusicGroup: Decodable, Hashable, Identifiable {
    let id: String
    let name: String
    let ready: Bool
    let members: [String]?
    let playlist: String?
    let link: String
}

// MARK: - Live radio

/// A radio station; `playable` is false for one the engine cannot decode.
struct Station: Decodable, Hashable, Identifiable {
    let id: String
    let name: String
    var country: String? = nil
    var picture: String? = nil
    var playable: Bool? = nil

    var canPlay: Bool { playable == true }
    var asTrack: Track { Track(id: id, name: name, durationMs: 0, artworkUrl: picture ?? "", isLive: true, station: name) }
}

struct StationSection: Decodable, Hashable { let title: String; let stations: [Station] }

/// The Radio page: favorite stations (kept on this device), then Deezer's rows.
struct RadioPage: Decodable { let favorites: [Station]; let sections: [StationSection] }

/// The format chip's panel (engine FormatDetails): the stream as it plays ("HE-AAC v2 · 48 kbps"),
/// what else its decoder found ("44.1 kHz"), and the quality setting when a track plays below it.
struct FormatDetails: Decodable, Sendable {
    var label = ""
    var codec = ""
    var detail = ""
    var setting = ""
    var preview = false

    enum CodingKeys: String, CodingKey { case label, codec, detail, setting, preview }

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        label = try c.decodeIfPresent(String.self, forKey: .label) ?? ""
        codec = try c.decodeIfPresent(String.self, forKey: .codec) ?? ""
        detail = try c.decodeIfPresent(String.self, forKey: .detail) ?? ""
        setting = try c.decodeIfPresent(String.self, forKey: .setting) ?? ""
        preview = try c.decodeIfPresent(Bool.self, forKey: .preview) ?? false
    }

    /// The line under the label: what the decoder found, a preview.
    func facts(preview previewText: String) -> String {
        var parts: [String] = []
        if !detail.isEmpty { parts.append(detail) }
        if preview { parts.append(previewText) }
        return parts.joined(separator: " · ")
    }
}