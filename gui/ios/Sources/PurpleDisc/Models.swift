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
    }

    /// The kind the engine's rules and calls take: "live" a station, else "track".
    var kind: String { isLive ? "live" : "track" }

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

struct TracksResponse: Decodable { let tracks: [Track] }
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
}

struct Lyrics: Decodable {
    let plain: String
    let synced: [LyricLine]
    var isSynced: Bool { !synced.isEmpty }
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

/// A search's top result (BestResultJSON): type "Track", "Album", "Artist", "Playlist" or "Podcast".
struct SearchItem: Decodable, Hashable {
    let type: String
    let id: String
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

// Aggregated listening stats (PdmobileHistoryStatsJSON — tagged lowerCamelCase).
struct HistoryTrackStat: Decodable, Hashable, Identifiable {
    let trackId: String
    let title: String
    let artist: String
    let plays: Int
    let totalSec: Int64
    var id: String { trackId }

    var asTrack: Track {
        Track(id: trackId, name: title, durationMs: 0, artistLine: artist)
    }
}

struct HistoryArtistStat: Decodable, Hashable, Identifiable {
    let artist: String
    let plays: Int
    let totalSec: Int64
    var id: String { artist }
}

struct HistoryStats: Decodable {
    let topTracks: [HistoryTrackStat]
    let topArtists: [HistoryArtistStat]
    let totalSeconds: Int64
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