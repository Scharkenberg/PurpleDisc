import AppIntents
import Foundation
import MediaIntents

// Siri and Apple Intelligence from iOS 27 on: the system's own schemas for songs, albums, artists
// and playlists, a search over Deezer's catalog, and what can be done with a result (play, queue,
// like, add to a playlist). The App Shortcuts in Intents.swift work on every version.

// MARK: - What Siri finds

@available(iOS 27.0, *)
@AppEntity(schema: .audio.artist)
struct ArtistEntity {
    static let defaultQuery = ArtistEntityQuery()

    let id: String
    var name: String

    init(id: String, name: String) {
        self.id = id
        self.name = name
    }

    var displayRepresentation: DisplayRepresentation { DisplayRepresentation(title: "\(name)") }

    struct ArtistEntityQuery: EntityStringQuery {
        func entities(matching string: String) async throws -> [ArtistEntity] {
            try await signedIn()
            return try await MediaFinder.search(string).compactMap { item in
                if case .artist(let e) = item { return e }
                return nil
            }
        }

        func entities(for identifiers: [ArtistEntity.ID]) async throws -> [ArtistEntity] {
            try await signedIn()
            var found: [ArtistEntity] = []
            for id in identifiers {
                if let p = try? await Engine.artistProfile(id) { found.append(ArtistEntity(id: id, name: p.artist.name)) }
            }
            return found
        }
    }
}

@available(iOS 27.0, *)
@AppEntity(schema: .audio.album)
struct AlbumEntity {
    static let defaultQuery = AlbumEntityQuery()

    let id: String
    var title: String
    var artistName: String
    var artists: [ArtistEntity]
    var universalProductCode: String?

    init(id: String, title: String, artistName: String, artists: [Artist] = []) {
        self.id = id
        self.title = title
        self.artistName = artistName
        self.artists = artists.map { ArtistEntity(id: $0.id, name: $0.name) }
        self.universalProductCode = nil
    }

    var displayRepresentation: DisplayRepresentation { DisplayRepresentation(title: "\(title)", subtitle: "\(artistName)") }

    struct AlbumEntityQuery: EntityStringQuery {
        func entities(matching string: String) async throws -> [AlbumEntity] {
            try await signedIn()
            return try await MediaFinder.search(string).compactMap { item in
                if case .album(let e) = item { return e }
                return nil
            }
        }

        func entities(for identifiers: [AlbumEntity.ID]) async throws -> [AlbumEntity] {
            try await signedIn()
            var found: [AlbumEntity] = []
            for id in identifiers {
                guard let page = try? await Engine.albumPage(id) else { continue }
                found.append(AlbumEntity(id: id, title: page.title ?? "", artistName: page.owner ?? page.tracks.first?.artistLine ?? ""))
            }
            return found
        }
    }
}

@available(iOS 27.0, *)
@AppEntity(schema: .audio.song)
struct SongEntity {
    static let defaultQuery = SongEntityQuery()

    let id: String
    let track: Track // what the player takes
    var title: String
    var artistName: String
    var composerName: String?
    var albumTitle: String?
    var artists: [ArtistEntity]
    var album: AlbumEntity?
    var composers: [ArtistEntity]
    var internationalStandardRecordingCode: String?

    init(_ track: Track, isrc: String? = nil) {
        self.id = track.id
        self.track = track
        self.title = track.name
        self.artistName = track.artistLine
        self.composerName = nil
        self.albumTitle = track.albumName
        self.artists = track.artists.map { ArtistEntity(id: $0.id, name: $0.name) }
        self.album = track.albumId.map { AlbumEntity(id: $0, title: track.albumName, artistName: track.artistLine, artists: track.artists) }
        self.composers = []
        self.internationalStandardRecordingCode = isrc
    }

    var displayRepresentation: DisplayRepresentation { DisplayRepresentation(title: "\(title)", subtitle: "\(artistName)") }

    struct SongEntityQuery: EntityStringQuery {
        func entities(matching string: String) async throws -> [SongEntity] {
            try await signedIn()
            return try await MediaFinder.search(string).compactMap { item in
                if case .song(let e) = item { return e }
                return nil
            }
        }

        func entities(for identifiers: [SongEntity.ID]) async throws -> [SongEntity] {
            try await signedIn()
            var found: [SongEntity] = []
            for id in identifiers {
                if let track = await MediaFinder.recent[id] { found.append(SongEntity(track)); continue }
                guard let i = await Engine.trackInfo(id) else { continue }
                let artists = (i.artists ?? []).map { Artist(id: $0.id, name: $0.name) }
                found.append(SongEntity(Track(id: id, name: i.title, durationMs: i.durationMs ?? 0, artists: artists,
                                              albumName: i.album?.title ?? ""), isrc: i.isrc))
            }
            return found
        }
    }
}

@available(iOS 27.0, *)
@UnionValue
enum PlaylistOwner {
    case person(IntentPerson)
    case name(String)
}

@available(iOS 27.0, *)
@AppEntity(schema: .audio.playlist)
struct PlaylistEntity {
    static let defaultQuery = PlaylistEntityQuery()

    let id: String
    var title: String
    var owner: PlaylistOwner?
    var createdByMe: Bool?
    var curatedForMe: Bool?

    init(id: String, title: String, owner: String, own: Bool) {
        self.id = id
        self.title = title
        self.owner = owner.isEmpty ? nil : .name(owner)
        self.createdByMe = own
        self.curatedForMe = nil
    }

    var displayRepresentation: DisplayRepresentation { DisplayRepresentation(title: "\(title)") }

    struct PlaylistEntityQuery: EntityStringQuery {
        func entities(matching string: String) async throws -> [PlaylistEntity] {
            try await signedIn()
            return try await MediaFinder.search(string).compactMap { item in
                if case .playlist(let e) = item { return e }
                return nil
            }
        }

        func entities(for identifiers: [PlaylistEntity.ID]) async throws -> [PlaylistEntity] {
            try await signedIn()
            let own = Set((await Engine.ownPlaylists() ?? []).map(\.id))
            var found: [PlaylistEntity] = []
            for id in identifiers {
                guard let page = try? await Engine.playlistPage(id) else { continue }
                found.append(PlaylistEntity(id: id, title: page.title ?? "", owner: page.owner ?? "", own: own.contains(id)))
            }
            return found
        }
    }
}

@available(iOS 27.0, *)
@UnionValue
enum AudioItem {
    case song(SongEntity)
    case album(AlbumEntity)
    case artist(ArtistEntity)
    case playlist(PlaylistEntity)
}

@available(iOS 27.0, *)
extension AudioItem {
    /// The item's kind and id, as the engine takes them.
    var key: (kind: String, id: String) {
        switch self {
        case .song(let e): return ("track", e.id)
        case .album(let e): return ("album", e.id)
        case .artist(let e): return ("artist", e.id)
        case .playlist(let e): return ("playlist", e.id)
        }
    }

    /// What plays for it: the song, the album's or playlist's tracks, the artist's top tracks.
    func tracks() async throws -> [Track] {
        switch self {
        case .song(let e): return [e.track]
        case .album(let e): return try await Engine.albumPage(e.id).tracks
        case .artist(let e): return try await Engine.artistProfile(e.id).top
        case .playlist(let e): return try await Engine.playlistPage(e.id).tracks
        }
    }

    /// Likes it or takes the like back; throws when Deezer refuses.
    func setLiked(_ on: Bool) async throws {
        let (kind, id) = key
        let ok: Bool
        if kind == "track" {
            ok = on ? await Engine.addFavorite(id) : await Engine.removeFavorite(id)
        } else {
            ok = await Engine.setFavorite(kind, id, on)
        }
        guard ok else { throw IntentRefusal(localizedStringResource: "Try again later.") }
    }
}

// MARK: - The search

/// Siri's search for something to play, over the account's playlists and Deezer's catalog.
@available(iOS 27.0, *)
struct AudioSearchQuery: IntentValueQuery {
    func values(for input: AudioSearch) async throws -> [AudioItem] {
        try await signedIn()
        switch input.criteria {
        case .searchQuery(let text): return try await MediaFinder.search(text)
        case .url(let urls): return try await MediaFinder.items(at: urls)
        case .unspecified: // "play some music"
            let flow = try await Engine.flow()
            return await MediaFinder.songs(Array(flow.prefix(20)))
        @unknown default: return []
        }
    }
}

@available(iOS 27.0, *)
@MainActor enum MediaFinder {
    /// The songs last found, by id: Siri names them by id when it plays one.
    private(set) static var recent: [String: Track] = [:]

    static func songs(_ tracks: [Track]) -> [AudioItem] {
        recent = Dictionary(tracks.map { ($0.id, $0) }, uniquingKeysWith: { a, _ in a })
        return tracks.map { .song(SongEntity($0)) }
    }

    /// The account's own playlist of that name, the search's top result, then the best of each kind.
    static func search(_ text: String) async throws -> [AudioItem] {
        async let own = Engine.ownPlaylists()
        async let top = Engine.bestResult(text)
        let r = try await Engine.search(text)
        let mine = await own ?? []
        let ownIDs = Set(mine.map(\.id))

        let tracks = songs(Array(r.tracks.prefix(10)))
        let artists = (r.artists ?? []).prefix(3).map { AudioItem.artist(ArtistEntity(id: $0.id, name: $0.name)) }
        let albums = r.albums.prefix(5).map { AudioItem.album(AlbumEntity(id: $0.id, title: $0.name, artistName: $0.artistLine, artists: $0.artists)) }
        let playlists = r.playlists.prefix(3).map { playlist($0, own: ownIDs.contains($0.id)) }

        var items = mine.filter { $0.name.localizedCaseInsensitiveCompare(text) == .orderedSame }.map { playlist($0, own: true) }
        var rest = tracks + artists + albums + playlists
        if let top = await top, let i = rest.firstIndex(where: { $0.key == (top.type.lowercased(), top.id) }) {
            items.append(rest.remove(at: i))
        }
        return items + rest
    }

    /// The items Deezer's links name (deezer.com/<language>/album/<id>).
    static func items(at urls: [URL]) async throws -> [AudioItem] {
        var items: [AudioItem] = []
        for url in urls {
            let path = url.pathComponents.suffix(2)
            guard url.host()?.hasSuffix("deezer.com") == true, path.count == 2, let kind = path.first, let id = path.last else { continue }
            switch kind {
            case "track": items += try await SongEntity.defaultQuery.entities(for: [id]).map { .song($0) }
            case "album": items += try await AlbumEntity.defaultQuery.entities(for: [id]).map { .album($0) }
            case "artist": items += try await ArtistEntity.defaultQuery.entities(for: [id]).map { .artist($0) }
            case "playlist": items += try await PlaylistEntity.defaultQuery.entities(for: [id]).map { .playlist($0) }
            default: break
            }
        }
        return items
    }

    private static func playlist(_ p: Playlist, own: Bool) -> AudioItem {
        .playlist(PlaylistEntity(id: p.id, title: p.name, owner: p.owner, own: own))
    }
}

// MARK: - Playing it

@available(iOS 27.0, *)
@AppEnum(schema: .audio.playbackAttributes)
enum PlaybackAttributes: String {
    case shuffle
    case `repeat`

    static let caseDisplayRepresentations: [Self: DisplayRepresentation] = [
        .shuffle: "Shuffle",
        .repeat: "Repeat",
    ]
}

@available(iOS 27.0, *)
@AppEnum(schema: .audio.queueInsertionLocation)
enum QueueInsertionLocation: String {
    case next
    case tail

    static let caseDisplayRepresentations: [Self: DisplayRepresentation] = [
        .next: "Play next",
        .tail: "Add to queue",
    ]
}

/// The schema's prepared queue. Nothing is prepared ahead here, so there is none to look up.
@available(iOS 27.0, *)
@AppEntity(schema: .audio.warmupAudioQueueResult)
struct WarmupAudioQueueResult {
    static let defaultQuery = WarmupAudioQueueResultQuery()

    let id: String

    var displayRepresentation: DisplayRepresentation { DisplayRepresentation(title: "\(id)") }

    struct WarmupAudioQueueResultQuery: EntityStringQuery {
        func entities(matching string: String) async throws -> [WarmupAudioQueueResult] { [] }
        func entities(for identifiers: [WarmupAudioQueueResult.ID]) async throws -> [WarmupAudioQueueResult] { [] }
    }
}

@available(iOS 27.0, *)
@AppIntent(schema: .audio.playAudio)
struct PlayAudioIntent: AudioPlaybackIntent {
    var audioEntity: AudioItem
    var playbackAttributes: Set<PlaybackAttributes>
    var warmupAudioQueueResult: WarmupAudioQueueResult?
    var queueLocation: QueueInsertionLocation?

    @MainActor func perform() async throws -> some IntentResult {
        try await signedIn()
        let player = PlayerController.shared
        // With nothing playing there is no queue to add to: it plays.
        if let queueLocation, player.hasNowPlaying {
            let next = queueLocation == .next
            if case .song(let song) = audioEntity {
                if next { player.playNext(song.track) } else { player.addToQueue(song.track) }
            } else if case .artist = audioEntity {
                let tracks = try await audioEntity.tracks()
                if next { tracks.reversed().forEach { player.playNext($0) } } else { tracks.forEach { player.addToQueue($0) } }
            } else {
                let (kind, id) = audioEntity.key
                guard await player.queueCollection(kind, id, next: next) >= 0 else { throw IntentRefusal(localizedStringResource: "Try again later.") }
            }
            return .result()
        }
        let tracks = try await audioEntity.tracks()
        guard !tracks.isEmpty else { throw IntentRefusal(localizedStringResource: "Try again later.") }
        if playbackAttributes.contains(.shuffle) { player.setShuffle(true) }
        if playbackAttributes.contains(.repeat) { player.setRepeatMode(.all) }
        player.playQueue(tracks)
        return .result()
    }
}

// MARK: - Liking and collecting it

@available(iOS 27.0, *)
@AppEnum(schema: .audio.affinityState)
enum AffinityState: String {
    case like
    case dislike
    case unset

    static let caseDisplayRepresentations: [Self: DisplayRepresentation] = [
        .like: "Like",
        .dislike: "Don't recommend this track",
        .unset: "Unlike",
    ]
}

@available(iOS 27.0, *)
@AppIntent(schema: .audio.updateAudioAffinity)
struct UpdateAudioAffinityIntent {
    var affinityState: AffinityState
    var target: AudioItem

    @MainActor func perform() async throws -> some IntentResult {
        try await signedIn()
        if affinityState == .dislike, case .song(let song) = target {
            guard await Engine.setRecommendationBan("track", song.id, true) else { throw IntentRefusal(localizedStringResource: "Try again later.") }
        } else {
            try await target.setLiked(affinityState == .like)
        }
        return .result()
    }
}

@available(iOS 27.0, *)
@AppIntent(schema: .audio.addToLibrary)
struct AddAudioToLibraryIntent {
    var audioEntity: AudioItem

    @MainActor func perform() async throws -> some IntentResult {
        try await signedIn()
        try await audioEntity.setLiked(true)
        return .result()
    }
}

@available(iOS 27.0, *)
@AppIntent(schema: .audio.addToPlaylist)
struct AddAudioToPlaylistIntent {
    var audioEntity: AudioItem
    var playlist: PlaylistEntity

    @MainActor func perform() async throws -> some IntentResult {
        try await signedIn()
        let (kind, id) = audioEntity.key
        let ok = kind == "track" ? await Engine.addToPlaylist(playlist.id, trackID: id)
                                 : await Engine.addCollectionToPlaylist(kind, id, playlist.id) >= 0
        guard ok else { throw IntentRefusal(localizedStringResource: "Try again later.") }
        return .result()
    }
}
