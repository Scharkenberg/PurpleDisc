import Foundation

// Wire models — match the JSON emitted by corelib (jTrack/jAlbum/jPlaylist).

struct Artist: Codable, Hashable {
    let id: String
    let name: String
}

struct Track: Codable, Hashable, Identifiable {
    let id: String
    let name: String
    let durationMs: Int64
    let artists: [Artist]
    let artistLine: String
    let albumName: String
    let artworkUrl: String
    let explicit: Bool   // explicit lyrics/content — shows an "E" badge
    // A radio station (kind "live"): what it may do is the engine's answer (`Core.allows`).
    // A playing station's name is what it plays now, `station` its name.
    var live: Bool? = nil
    var station: String? = nil
    var reconnecting: Bool? = nil
    var albumId: String? = nil
    // The engine's kind when it is not a track ("episode"); the list a queue row was played
    // from (Deezer's listen log), kept by the engine with the row.
    var wireKind: String? = nil
    var ctxType: String? = nil
    var ctxId: String? = nil
    /// When a liked or playlist track was added (unix s); nil when unknown.
    var addedAt: Int64? = nil

    enum CodingKeys: String, CodingKey {
        case id, name, durationMs, artists, artistLine, albumName, artworkUrl, explicit
        case live, station, reconnecting, albumId, ctxType, ctxId, addedAt
        case wireKind = "kind"
    }

    var isLive: Bool { live == true }
    var isEpisode: Bool { wireKind == "episode" }
    /// The kind the engine's rules and calls take: "live" a station, "episode", else "track".
    var kind: String { isLive ? "live" : isEpisode ? "episode" : "track" }
    var durationText: String { Self.timeText(durationMs) }

    static func timeText(_ ms: Int64) -> String {
        let s = max(0, ms) / 1000
        return String(format: "%d:%02d", s / 60, s % 60)
    }
}

/// A radio station (live radio); `playable` is false for one the engine cannot decode.
struct Station: Codable, Hashable, Identifiable {
    let id: String
    let name: String
    var country: String? = nil
    var picture: String? = nil
    var playable: Bool? = nil

    var canPlay: Bool { playable == true }
    var asTrack: Track {
        Track(id: id, name: name, durationMs: 0, artists: [], artistLine: "", albumName: "",
              artworkUrl: picture ?? "", explicit: false, live: true, station: name)
    }
}

struct StationSection: Codable, Hashable { let title: String; let stations: [Station] }

/// The Radio page: favorite stations (kept on this device), then Deezer's rows.
struct RadioPage: Codable { let favorites: [Station]; let sections: [StationSection] }

struct Album: Codable, Hashable, Identifiable {
    let id: String
    let name: String
    let artists: [Artist]
    let artworkUrl: String
    var artistLine: String { artists.first?.name ?? "" }
}

struct Playlist: Codable, Hashable, Identifiable {
    let id: String
    let name: String
    let owner: String
    let trackCount: Int
    let artworkUrl: String
}

/// A tracks reply; an album's or playlist's also names its title, picture and owner.
struct TracksResponse: Codable { let tracks: [Track]; var title: String? = nil; var picture: String? = nil; var owner: String? = nil }
struct AlbumsResponse: Codable { let albums: [Album]? }

// MARK: discover

/// A month of My Deezer Month; its story opens once available.
struct MonthRecap: Codable, Hashable {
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
struct InboxItem: Codable, Hashable, Identifiable {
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

struct Concert: Codable, Hashable, Identifiable {
    let id: String
    let name: String
    let date: String
    let venue: String?
    let city: String?
    let country: String?
    var place: String { [venue, city, country].compactMap { $0 }.filter { !$0.isEmpty }.joined(separator: ", ") }
}

struct ArtistAbout: Codable {
    let bio: String?
    let concerts: [Concert]?
}

/// One of the account's Flows: a mood, or a genre (group).
struct FlowMood: Codable, Hashable, Identifiable {
    let id: String
    let title: String
    let group: String?
}

/// A genre a Flow draws from, on or off.
struct FlowGenre: Codable, Hashable, Identifiable {
    let id: String
    let title: String
    let artists: [String]?
    let on: Bool
}

/// A Music Together group: its mix plays once ready (a friend joined).
struct MusicGroup: Codable, Hashable, Identifiable {
    let id: String
    let name: String
    let ready: Bool
    let members: [String]?
    let playlist: String?
    let link: String
}

// A search's top result (DZBestResultJSON): type "Track", "Album", "Artist", "Playlist" or
// "Podcast".
struct SearchItem: Codable, Hashable {
    let type: String
    let id: String
    var title: String?
    var subtitle: String?
    var picture: String?
}
struct PlaylistsResponse: Codable { let playlists: [Playlist] }
struct SearchResponse: Codable {
    let tracks: [Track]
    let albums: [Album]
    let playlists: [Playlist]
    // Artist entities (jArtistInfo). Optional/tolerant: the current engine's
    // DZSearchJSON omits them, so the UI hides the Artists section when empty.
    let artists: [ArtistInfo]?
}

// Result of DZCreatePlaylist ({"id":"..."}).
struct CreatedPlaylist: Codable { let id: String }

// Podcast show (DZSearchPodcastsJSON).
struct Podcast: Codable, Hashable, Identifiable {
    let id: String
    let name: String
    let description: String
    let artworkUrl: String
    let episodeCount: Int
}
struct PodcastsResponse: Codable { let podcasts: [Podcast] }

// Podcast episode (DZPodcastEpisodesJSON). Played via the plain-stream path.
struct Episode: Codable, Hashable, Identifiable {
    let id: String
    let title: String
    let description: String
    let artworkUrl: String
    let durationMs: Int64
    let releaseDate: String

    var durationText: String { Track.timeText(durationMs) }
}
struct EpisodesResponse: Codable { let episodes: [Episode] }


// Purple Disc Connect device (DZDiscoverDevices). `addr` is the control host:port
// used to connect; `id` aliases it so the picker list is Identifiable. The
// engine emits a bare JSON array, so there's no wrapper response type.
struct Device: Codable, Hashable, Identifiable {
    let name: String     // account display name advertised by the device
    let addr: String     // control API host:port
    let client: String   // client/platform id (tui, darwin/macos, windows, …)
    let version: String  // PurpleDisc version

    var id: String { addr }

    // Human device type from the engine's client id.
    var typeLabel: String {
        switch client {
        case "tui": return L("Terminal")
        case "darwin", "macos": return "macOS"
        case "windows": return "Windows"
        case "linux", "gnome", "kde": return "Linux"
        case "android": return "Android"
        case "ios": return L("iPhone/iPad")
        default: return client.isEmpty ? L("Device") : client.capitalized
        }
    }

    // SF Symbol matching the device type.
    var symbol: String {
        switch client {
        case "tui": return "terminal"
        case "darwin", "macos": return "laptopcomputer"
        case "windows": return "pc"
        case "linux", "gnome", "kde": return "desktopcomputer"
        case "android", "ios": return "iphone"
        default: return "music.note.tv"
        }
    }
}

// Account tier + entitlements (DZAccountJSON).
/// A member of the Family plan (DZProfilesJSON). `picture` is "" when the member has none.
struct FamilyProfile: Codable, Identifiable {
    let userId: String
    let name: String
    let picture: String
    let current: Bool
    var id: String { userId }
}

struct Account: Codable {
    let userId: String
    let name: String
    let offer: String
    let canHq: Bool
    let canHifi: Bool
    let premium: Bool   // a paid plan that can stream on-demand; false = Deezer Free
    let loggedIn: Bool
}

// Artist summary (jArtistInfo) used by charts / artist profile.
struct ArtistInfo: Codable, Hashable, Identifiable {
    let id: String
    let name: String
    let artworkUrl: String
    let nbFans: Int
}

// Home aggregator (DZHomeJSON).
// Best-effort: any section may be empty if the engine has no data for it.
struct HomeResponse: Codable {
    let topTracks: [Track]
    let topAlbums: [Album]
    let playlists: [Playlist]
}

// Global charts (DZChartsJSON).
struct ChartsResponse: Codable {
    let tracks: [Track]
    let albums: [Album]
    let artists: [ArtistInfo]
    let playlists: [Playlist]
}

// A charts genre (DZGenresJSON); "0" is all genres.
struct Genre: Codable, Hashable, Identifiable { let id: String; let name: String }
struct GenresResponse: Codable { let genres: [Genre] }

// Artist profile page (DZArtistProfileJSON).
struct ArtistProfile: Codable {
    let artist: ArtistInfo
    let top: [Track]
    let albums: [Album]
    let related: [ArtistInfo]
}

// One timed lyric line (DZLyricsJSON.synced[]).
struct LyricLine: Codable, Hashable {
    let timeMs: Int64
    let text: String
    /// The line spelled in Latin letters when it is in another script.
    let latin: String?
}

// Track lyrics (DZLyricsJSON). A failure or a refusal comes as the error's kind
// (engine.ErrorKind) with no lines; source is "lrclib" for the engine's second source.
struct Lyrics: Codable {
    var plain = ""
    var synced: [LyricLine] = []
    var isSynced = false
    var source = ""
    var kind = ""
    /// Each line of plain in Latin letters ("" for one in them already); empty when none is.
    var plainLatin: [String] = []

    enum CodingKeys: String, CodingKey { case plain, synced, isSynced, source, kind, plainLatin }

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        plain = try c.decodeIfPresent(String.self, forKey: .plain) ?? ""
        synced = try c.decodeIfPresent([LyricLine].self, forKey: .synced) ?? []
        isSynced = try c.decodeIfPresent(Bool.self, forKey: .isSynced) ?? false
        source = try c.decodeIfPresent(String.self, forKey: .source) ?? ""
        kind = try c.decodeIfPresent(String.self, forKey: .kind) ?? ""
        plainLatin = try c.decodeIfPresent([String].self, forKey: .plainLatin) ?? []
    }
}

// PlayerState mirrors audio.State in the Go core.
enum PlayerState: Int {
    case stopped = 0, loading, playing, paused, errored
}

// Listening-history entry (DZHistoryRecentJSON) — one played track, newest
// first. `album` is omitted server-side for entries without one. `id` combines
// the track id and the play timestamp so ForEach stays stable even when the
// same track appears more than once in the history.
struct HistoryEntry: Codable, Hashable, Identifiable {
    let trackId: String
    let title: String
    let artist: String
    let album: String?
    let startedAt: Int64          // unix seconds
    let durationPlayedSec: Int64  // seconds actually listened
    // The engine's kind: "track", "episode" (a podcast), "live" (a station).
    let kind: String?

    var id: String { "\(trackId)#\(startedAt)" }

    // A podcast episode replays through the plain-stream episode path, not the
    // encrypted music-track resolver.
    var isEpisode: Bool { kind == "episode" }
}

// One top-track row of the stats (DZStatsJSON.tracks[]).
struct TrackStat: Codable, Hashable, Identifiable {
    let trackId: String
    let title: String
    let artist: String
    let plays: Int
    let totalSec: Int64
    var album: String?
    var artworkUrl: String?

    var id: String { trackId.isEmpty ? "\(artist)\u{0}\(title)" : trackId }
}

// One top-artist row of the stats (DZStatsJSON.artists[]).
struct ArtistStat: Codable, Hashable, Identifiable {
    let artist: String
    let plays: Int
    let totalSec: Int64
    var pictureUrl: String?

    var id: String { artist }
}

// One top-album row of the stats (DZStatsJSON.albums[]).
struct AlbumStat: Codable, Hashable, Identifiable {
    let album: String
    var albumId: String?
    let artist: String
    var artworkUrl: String?
    let plays: Int

    var id: String { album + "\u{0}" + artist }
}

// The listening stats over a period (DZStatsJSON): weekdays Monday first and hours count song plays.
struct ListeningStats: Codable {
    let seconds: Int64
    let tracks: [TrackStat]
    let artists: [ArtistStat]
    let albums: [AlbumStat]
    let weekdays: [Int]
    let hours: [Int]
}

// ListenBrainz's settings row (DZScrobbleJSON): name the connected account (none while not
// connected); error its last refusal; lastfm the Deezer page where the account connects Last.fm.
struct Scrobbling: Codable {
    var name: String?
    var error: String?
    var lastfm: String?
}

struct ErrorReply: Codable { var error: String? }

// Update-check result (DZCheckUpdateJSON) — GitHub's latest Purple Disc release
// vs. the running version. hasUpdate is only true when latest is strictly
// newer; a network failure comes back with hasUpdate == false.
struct UpdateInfo: Codable {
    let current: String
    let latest: String
    let hasUpdate: Bool
    let url: String
    let notes: String
}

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

// MARK: the account's library, downloads and offline music (Extras.swift)

/// A track's details (DZTrackInfoJSON); fields Deezer does not give are absent.
struct TrackInfo: Decodable {
    struct Credit: Decodable, Hashable { let id: String; let name: String; var role: String? = nil }
    struct AlbumInfo: Decodable { var id: String? = nil; var title: String? = nil; var releaseDate: String? = nil }
    struct Contributor: Decodable, Hashable { let roleKey: String; let names: [String] }
    let id: String
    let title: String
    var artists: [Credit]? = nil
    var album: AlbumInfo? = nil
    var trackNumber: Int? = nil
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
    var error: String? = nil
}

/// A download job (DZDownloadJobsJSON): state "queued", "running", "done", "failed" or "canceled".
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
    var dir: String? = nil
    var active: Bool { state == "queued" || state == "running" }
}

/// What another session of the account plays (DZElsewhereJSON); no track for an unnamed one.
struct Elsewhere: Decodable, Equatable {
    var track: Track? = nil
    var untilMs: Int64 = 0

    private enum K: String, CodingKey { case track, untilMs }
    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: K.self)
        track = try? c.decodeIfPresent(Track.self, forKey: .track) // a track it cannot read shows as none
        untilMs = (try? c.decodeIfPresent(Int64.self, forKey: .untilMs)) ?? 0
    }
}

/// The queue of the Purple Disc host that plays a track (DZTakeOverJSON).
struct TakeOver: Decodable {
    let tracks: [Track]
    var index: Int? = nil
    var positionMs: Int64? = nil
    var `repeat`: String? = nil
}

/// The account's explicit-content level and the levels it may choose.
struct ExplicitSetting: Decodable, Equatable {
    let level: String
    var available: [String]? = nil
    var canEdit: Bool? = nil
}

/// An own playlist's title, description and flags.
struct PlaylistInfo: Codable, Equatable { var title = ""; var description = ""; var isPrivate = false; var isCollaborative = false }

/// Favorite albums, artists or podcasts (DZLibraryJSON).
struct LibraryReply: Decodable { var albums: [Album]? = nil; var artists: [ArtistInfo]? = nil; var podcasts: [Podcast]? = nil; var error: String? = nil }
