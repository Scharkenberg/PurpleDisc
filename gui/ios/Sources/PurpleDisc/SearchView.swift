import SwiftUI

struct SearchView: View {
    @State private var query = ""
    @State private var results: SearchResponse?
    @State private var best: SearchItem?
    @State private var isLoading = false
    @State private var errorText: String?
    @State private var segment: Segment = .tracks

    private enum Segment: String, CaseIterable, Identifiable {
        case tracks = "Songs", artists = "Artists", albums = "Albums", playlists = "Playlists", stations = "Stations"
        var id: String { rawValue }
        var titleKey: LocalizedStringKey {
            switch self {
            case .tracks: return "Songs"
            case .artists: return "Artists"
            case .albums: return "Albums"
            case .playlists: return "Playlists"
            case .stations: return "Stations"
            }
        }
    }
    // Stations a search found (live radio).
    @State private var stations: [Station] = []
    @EnvironmentObject private var stationPlayer: PlayerController

    var body: some View {
        VStack(spacing: 0) {
            if results != nil && !query.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty {
                Picker("Filter", selection: $segment) {
                    ForEach(Segment.allCases) { Text($0.titleKey).tag($0) }
                }
                .pickerStyle(.segmented)
                .padding(.horizontal, 16)
                .padding(.vertical, 8)
            }
            content
        }
        .navigationTitle("Search")
        .searchable(text: $query, placement: .navigationBarDrawer(displayMode: .always), prompt: "Songs, artists, albums")
        .task(id: query) { await search(query) }
    }

    @ViewBuilder private var content: some View {
        if query.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty {
            ContentUnavailableMessage(systemImage: "magnifyingglass", title: "Search Deezer", message: String(localized: "Find songs, artists, albums and playlists."))
        } else if isLoading {
            ProgressView().frame(maxWidth: .infinity, maxHeight: .infinity)
        } else if let error = errorText {
            ContentUnavailableMessage(
                systemImage: "wifi.slash", title: "Search failed", message: error,
                retry: { Task { await search(query) } }
            )
        } else if let results {
            if resultCount(in: results) == 0 {
                ContentUnavailableMessage(
                    systemImage: "magnifyingglass", title: "Search Deezer",
                    message: String(localized: "Try a different search.")
                )
            } else {
                List {
                    if let best, hasRow(best, in: results) {
                        Section("Top result") { topRow(best, in: results) }
                    }
                    switch segment {
                    case .tracks:
                        ForEach(results.tracks) { track in
                            TrackRow(track: track, tracks: results.tracks, fromSearch: true)
                        }
                    case .artists:
                        ForEach(results.artists ?? []) { artistRow($0) }
                    case .albums:
                        ForEach(results.albums) { albumRow($0) }
                    case .playlists:
                        ForEach(results.playlists) { playlistRow($0) }
                    case .stations:
                        ForEach(stations) { s in
                            StationRow(station: s) { stationPlayer.playStation(s, in: stations) }
                        }
                    }
                }
                .listStyle(.plain)
                .scrollDismissesKeyboard(.interactively)
            }
        }
    }

    /// Whether the results hold the top result (its row is drawn from their copy).
    private func hasRow(_ b: SearchItem, in r: SearchResponse) -> Bool {
        switch b.type {
        case "Track": return r.tracks.contains { $0.id == b.id }
        case "Album": return r.albums.contains { $0.id == b.id }
        case "Artist": return r.artists?.contains { $0.id == b.id } ?? false
        case "Playlist": return r.playlists.contains { $0.id == b.id }
        default: return false
        }
    }

    /// The top result as the row of its kind, with that row's actions.
    @ViewBuilder private func topRow(_ b: SearchItem, in r: SearchResponse) -> some View {
        if let t = r.tracks.first(where: { $0.id == b.id }), b.type == "Track" {
            TrackRow(track: t, tracks: r.tracks, fromSearch: true)
        } else if let a = r.albums.first(where: { $0.id == b.id }), b.type == "Album" {
            albumRow(a)
        } else if let a = r.artists?.first(where: { $0.id == b.id }), b.type == "Artist" {
            artistRow(a)
        } else if let p = r.playlists.first(where: { $0.id == b.id }), b.type == "Playlist" {
            playlistRow(p)
        }
    }

    private func artistRow(_ artist: ArtistInfo) -> some View {
        NavigationLink { ArtistView(artistID: artist.id, artistName: artist.name) } label: {
            HStack {
                RemoteArtwork(url: artist.artworkUrl, cornerRadius: 22)
                    .frame(width: 44, height: 44)
                    .clipShape(Circle())
                Text(artist.name)
            }
        }
        .itemMenu("artist", artist.id, artist.name)
    }

    private func albumRow(_ album: Album) -> some View {
        NavigationLink { AlbumDetailView(album: album) } label: {
            HStack {
                RemoteArtwork(url: album.artworkUrl, cornerRadius: 6)
                    .frame(width: 44, height: 44)
                VStack(alignment: .leading) {
                    Text(album.name)
                    Text(album.artistLine).font(.inter(.caption)).foregroundStyle(.secondary)
                }
            }
        }
        .itemMenu("album", album.id, album.name)
    }

    private func playlistRow(_ playlist: Playlist) -> some View {
        NavigationLink { PlaylistDetailView(playlist: playlist) } label: {
            HStack {
                RemoteArtwork(url: playlist.artworkUrl, cornerRadius: 6)
                    .frame(width: 44, height: 44)
                VStack(alignment: .leading) {
                    Text(playlist.name)
                    Text("\(playlist.trackCount) songs").font(.inter(.caption)).foregroundStyle(.secondary)
                }
            }
        }
        .itemMenu("playlist", playlist.id, playlist.name)
    }

    private func search(_ text: String) async {
        let trimmed = text.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !trimmed.isEmpty else {
            results = nil
            errorText = nil
            isLoading = false
            return
        }
        isLoading = true
        errorText = nil
        do {
            try await Task.sleep(nanoseconds: 250_000_000)
        } catch {
            return
        }
        guard !Task.isCancelled,
              trimmed == query.trimmingCharacters(in: .whitespacesAndNewlines) else { return }
        do {
            async let top = Engine.bestResult(trimmed)
            async let found = Engine.searchStations(trimmed)
            let response = try await Engine.search(trimmed)
            let topResult = await top
            stations = await found
            guard !Task.isCancelled,
                  trimmed == query.trimmingCharacters(in: .whitespacesAndNewlines) else { return }
            results = response
            best = topResult
            errorText = nil
        } catch {
            guard !Task.isCancelled,
                  trimmed == query.trimmingCharacters(in: .whitespacesAndNewlines) else { return }
            results = nil
            errorText = error.localizedDescription
        }
        isLoading = false
    }

    private func resultCount(in results: SearchResponse) -> Int {
        switch segment {
        case .tracks: return results.tracks.count
        case .artists: return results.artists?.count ?? 0
        case .albums: return results.albums.count
        case .playlists: return results.playlists.count
        case .stations: return stations.count
        }
    }
}
