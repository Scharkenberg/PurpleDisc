import Foundation

/// Caches the user's favorites + playlists so the "liked" heart and library
/// lists stay in sync across every screen without refetching constantly.
@MainActor
final class LibraryStore: ObservableObject {
    static let shared = LibraryStore()

    @Published private(set) var favorites: [Track] = []
    @Published private(set) var favoriteIDs: Set<String> = []
    @Published private(set) var playlists: [Playlist] = []
    /// Favorite albums, artists, others' playlists and podcasts, as "kind:id".
    @Published private(set) var favoriteKeys: Set<String> = []
    @Published private(set) var isLoading = false

    private init() {}

    func refreshAll() async {
        isLoading = true
        async let f: Void = refreshFavorites()
        async let p: Void = refreshPlaylists()
        _ = await (f, p)
        isLoading = false
    }

    func refreshFavorites() async {
        if let tracks = try? await Engine.favorites() {
            favorites = tracks
        }
    }

    private var favoritesVersion: Int64 = -1

    /// Takes the engine's set when its version moved (the player's tick): liked tracks into
    /// favoriteIDs, the rest ("album:<id>", ..., "own:<id>") into favoriteKeys.
    func followFavorites() {
        let v = Engine.favoritesVersion()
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
        let key = PdmobileHeartKey(track.kind, track.id)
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
    func renamePlaylist(_ id: String, title: String) async -> Bool {
        let renamed = await Engine.renamePlaylist(id, title: title)
        if renamed { await refreshPlaylists() }
        return renamed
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
