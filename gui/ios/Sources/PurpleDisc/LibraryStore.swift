import Foundation

/// Caches the user's favorites + playlists so the "liked" heart and library
/// lists stay in sync across every screen without refetching constantly.
@MainActor
final class LibraryStore: ObservableObject {
    static let shared = LibraryStore()

    @Published private(set) var favorites: [Track] = []
    @Published private(set) var favoriteIDs: Set<String> = [] {
        didSet { if favoriteIDs != oldValue { WidgetPublisher.refresh() } } // the widget's heart
    }
    @Published private(set) var playlists: [Playlist] = []
    /// The account's own playlists (the ones it may edit and add to).
    @Published private(set) var ownPlaylists: [Playlist] = []
    /// Favorite albums, artists, others' playlists and podcasts, as "kind:id".
    @Published private(set) var favoriteKeys: Set<String> = []
    @Published private(set) var isLoading = false
    /// What the account pinned to Home, in its order.
    @Published private(set) var pinned: [SearchItem] = []

    private init() {}

    func refreshAll() async {
        isLoading = true
        async let f: Void = refreshFavorites()
        async let p: Void = refreshPlaylists()
        async let h: Void = refreshPinned()
        _ = await (f, p, h)
        isLoading = false
    }

    func refreshPinned() async {
        if let p = await Engine.pinned() { pinned = p }
    }

    /// Pinned to Home (type "Album", "Artist", "Playlist", "Podcast", "Track").
    func isPinned(_ type: String, _ id: String) -> Bool { pinned.contains { $0.type == type && $0.id == id } }

    func togglePin(_ type: String, _ id: String) {
        let on = !isPinned(type, id)
        Task {
            switch await Engine.setPinned(type, id, on) {
            case 1: await refreshPinned()
            case 2: DownloadStore.shared.setStatus(String(localized: "Home holds no more pins"))
            default: DownloadStore.shared.setStatus(String(localized: "Try again later."))
            }
        }
    }

    /// Keeps a track out of the recommendations, and says so.
    static func ban(_ trackID: String) {
        Task {
            let ok = await Engine.setRecommendationBan("track", trackID, true)
            DownloadStore.shared.setStatus(ok ? String(localized: "Got it. We won't recommend this track again") : String(localized: "Try again later."))
        }
    }

    /// At sign-out: nothing of this account shows for the next one.
    func reset() {
        favorites = []
        favoriteIDs = []
        playlists = []
        ownPlaylists = []
        pinned = []
        favoriteKeys = []
        favoritesVersion = -1
    }

    /// Whether a playlist is the account's own (not one it follows).
    func isOwn(_ playlistID: String) -> Bool { favoriteKeys.contains("own:" + playlistID) }

    func refreshFavorites() async {
        if let tracks = try? await Engine.favorites() {
            favorites = tracks
        }
    }

    private var favoritesVersion: Int64 = -1

    /// Takes the engine's set when its version moved (the player's tick): liked tracks into
    /// favoriteIDs, the rest ("album:<id>", ..., "own:<id>") into favoriteKeys.
    func followFavorites(version v: Int64) {
        guard v != favoritesVersion else { return }
        favoritesVersion = v
        let keys = Engine.favoriteKeys() ?? []
        favoriteIDs = Set(keys.filter { $0.hasPrefix("track:") }.map { String($0.dropFirst(6)) })
        favoriteKeys = Set(keys.filter { !$0.hasPrefix("track:") })
    }

    func refreshPlaylists() async {
        if let lists = try? await Engine.playlists() {
            playlists = lists
            Spotlight.index(lists)
        }
        if let own = await Engine.ownPlaylists() { ownPlaylists = own }
    }

    func isFavorite(_ id: String) -> Bool { favoriteIDs.contains(id) }

    func isFavorite(_ kind: String, _ id: String) -> Bool { favoriteKeys.contains(kind + ":" + id) }

    /// Shown at once; put back when Deezer refuses it.
    func toggleFavorite(_ kind: String, _ id: String) {
        let key = kind + ":" + id
        let on = !favoriteKeys.contains(key)
        if on { favoriteKeys.insert(key) } else { favoriteKeys.remove(key) }
        Task {
            if !(await Engine.setFavorite(kind, id, on)) {
                if on { favoriteKeys.remove(key) } else { favoriteKeys.insert(key) }
                DownloadStore.shared.setStatus(String(localized: "Couldn't update Like — check your connection."))
            }
        }
    }

    /// What a heart likes: a track itself; a playing station's song as a Deezer track (nil while
    /// the engine knows none). A station's own favorite is in its menu.
    func heartKey(_ track: Track) -> String? {
        let key = Engine.heartKey(track.kind, track.id)
        return key.isEmpty ? nil : key
    }

    func isLiked(_ track: Track) -> Bool {
        guard let key = heartKey(track) else { return false }
        return key.hasPrefix("track:") ? isFavorite(String(key.dropFirst(6))) : favoriteKeys.contains(key)
    }

    func toggleFavorite(_ track: Track) {
        guard let key = heartKey(track) else { return }
        if !key.hasPrefix("track:") { toggleFavorite(String(key.prefix { $0 != ":" }), track.id); return }
        let id = String(key.dropFirst(6))
        if favoriteIDs.contains(id) {
            favoriteIDs.remove(id)
            favorites.removeAll { $0.id == id }
            Task {
                if !(await Engine.removeFavorite(id)) {
                    favoriteIDs.insert(id)
                    DownloadStore.shared.setStatus(String(localized: "Couldn't update Like — check your connection."))
                    await refreshFavorites()
                }
            }
        } else {
            favoriteIDs.insert(id)
            favorites.insert(track, at: 0)
            Task {
                if !(await Engine.addFavorite(id)) {
                    favoriteIDs.remove(id)
                    DownloadStore.shared.setStatus(String(localized: "Couldn't update Like — check your connection."))
                    await refreshFavorites()
                }
            }
        }
    }

    @discardableResult
    func createPlaylist(title: String) async -> String? {
        let id = try? await Engine.createPlaylist(title)
        await refreshPlaylists()
        return id
    }

    @discardableResult
    func deletePlaylist(_ id: String) async -> Bool {
        let deleted = await Engine.deletePlaylist(id)
        if deleted { await refreshPlaylists() }
        return deleted
    }

    func addToPlaylist(_ playlistID: String, track: Track) async -> Bool {
        await Engine.addToPlaylist(playlistID, trackID: track.id)
    }
}
