import SwiftUI

struct HomeView: View {
    @EnvironmentObject private var player: PlayerController
    @EnvironmentObject private var library: LibraryStore
    @EnvironmentObject private var session: SessionStore

    @State private var home: HomeResponse?
    @State private var releases: [Album] = []
    @State private var recent: [HistoryEntry] = []
    @State private var isLoading = true
    @State private var errorText: String?

    var body: some View {
        ScrollView {
            VStack(alignment: .leading, spacing: 28) {
                HStack {
                    Text(greeting)
                        .font(.inter(.largeTitle).bold())
                    Spacer()
                    InboxButton()
                }
                .padding(.horizontal, 20)
                .padding(.top, 4)

                quickPicks
                if !library.pinned.isEmpty {
                    SectionHeader(title: "Pinned")
                    PinnedRail(items: library.pinned)
                }
                if !recent.isEmpty {
                    SectionHeader(title: "Recently played")
                    TrackRail(tracks: recent.map(\.asTrack))
                }
                FlowMoodRow()
                WebFeatureTiles()
                if !releases.isEmpty {
                    SectionHeader(title: "New releases")
                    AlbumRail(albums: releases)
                }

                if isLoading {
                    ProgressView().frame(maxWidth: .infinity).padding(.top, 40)
                } else if let error = errorText {
                    ContentUnavailableMessage(
                        systemImage: "wifi.slash", title: "Couldn't load Home", message: error,
                        retry: { Task { await load() } }
                    )
                        .padding(.top, 24)
                } else {
                    if let tracks = home?.topTracks, !tracks.isEmpty {
                        SectionHeader(title: "Top tracks")
                        TrackRail(tracks: tracks)
                    }
                    if let playlists = library.playlists.isEmpty ? home?.playlists : library.playlists, !playlists.isEmpty {
                        SectionHeader(title: "Your playlists")
                        PlaylistRail(playlists: playlists)
                    }
                    if let albums = home?.topAlbums, !albums.isEmpty {
                        SectionHeader(title: "Top albums")
                        AlbumRail(albums: albums)
                    }
                }
            }
            .padding(.bottom, 24)
        }
        .navigationTitle("")
        .navigationBarHidden(true)
        .task { if home == nil { await load() } } // shown again: as it was; pull to refresh
        .refreshable { await load() }
    }

    private var greeting: String {
        let hour = Calendar.current.component(.hour, from: Date())
        switch hour {
        case 5..<12: return String(localized: "Good morning")
        case 12..<18: return String(localized: "Good afternoon")
        default: return String(localized: "Good evening")
        }
    }

    private var quickPicks: some View {
        ScrollView(.horizontal, showsIndicators: false) {
            HStack(spacing: 12) {
                NavigationLink { LikedSongsView() } label: {
                    QuickPickCard(title: "Liked Songs", systemImage: "heart.fill", tint: Palette.accent)
                }
                NavigationLink { FlowView() } label: {
                    QuickPickCard(title: "Flow", systemImage: "waveform", tint: .pink)
                }
                NavigationLink { ChartsView() } label: {
                    QuickPickCard(title: "Charts", systemImage: "chart.line.uptrend.xyaxis", tint: .orange)
                }
                NavigationLink { PodcastsView() } label: {
                    QuickPickCard(title: "Podcasts", systemImage: "mic.fill", tint: .teal)
                }
                NavigationLink { RadioView() } label: {
                    QuickPickCard(title: "Live radio", systemImage: "antenna.radiowaves.left.and.right", tint: .orange)
                }
                NavigationLink { HistoryView() } label: {
                    QuickPickCard(title: "Recently played", systemImage: "clock.arrow.circlepath", tint: .indigo)
                }
            }
            .padding(.horizontal, 20)
        }
        .buttonStyle(.plain)
    }

    private func load() async {
        isLoading = home == nil
        do {
            home = try await Engine.home()
            errorText = nil
        } catch {
            if home == nil { errorText = error.localizedDescription }
        }
        isLoading = false
        recent = Self.distinct(await Engine.historyRecent(30)).prefix(12).map { $0 }
        releases = await Engine.newReleases()
        await library.refreshPlaylists()
        await library.refreshPinned()
    }

    /// Each song or station once, newest first; episodes play from their podcast.
    private static func distinct(_ entries: [HistoryEntry]) -> [HistoryEntry] {
        var seen = Set<String>()
        return entries.filter { !$0.isEpisode && seen.insert($0.trackId).inserted }
    }
}

// MARK: - Reusable pieces

struct SectionHeader: View {
    let title: LocalizedStringKey
    var body: some View {
        Text(title)
            .font(.inter(.title3).weight(.semibold))
            .padding(.horizontal, 20)
    }
}

struct QuickPickCard: View {
    let title: LocalizedStringKey
    let systemImage: String
    let tint: Color
    // Wider with larger text, so the title is not cut.
    @ScaledMetric(relativeTo: .subheadline) private var cardWidth: CGFloat = 200

    var body: some View {
        HStack(spacing: 10) {
            ZStack {
                RoundedRectangle(cornerRadius: 8, style: .continuous)
                    .fill(tint.opacity(0.18))
                    .frame(width: 44, height: 44)
                Image(systemName: systemImage)
                    .foregroundStyle(tint)
                    .font(.inter(size: 18, weight: .semibold))
            }
            Text(title)
                .font(.inter(.subheadline).weight(.semibold))
                .foregroundStyle(.primary)
                .lineLimit(1)
        }
        .padding(.trailing, 16)
        .frame(width: cardWidth)
        .frame(minHeight: 44)
        .glassCard(cornerRadius: 8)
    }
}

/// What the account pinned to Home: each opens as it is (a track plays).
struct PinnedRail: View {
    let items: [SearchItem]
    @EnvironmentObject private var player: PlayerController
    var body: some View {
        ScrollView(.horizontal, showsIndicators: false) {
            HStack(alignment: .top, spacing: 16) {
                ForEach(items, id: \.self) { item in
                    if item.type == "Track" {
                        Button {
                            player.play(Track(id: item.id, name: item.title ?? "", durationMs: 0, artistLine: item.subtitle, artworkUrl: item.picture ?? ""))
                        } label: { tile(item) }
                        .buttonStyle(.plain)
                    } else {
                        NavigationLink {
                            LinkedItem(kind: item.type.lowercased(), id: item.id, title: item.title ?? "", picture: item.picture ?? "").destination
                        } label: { tile(item) }
                        .buttonStyle(.plain)
                        .itemMenu(item.type.lowercased(), item.id, item.title ?? "")
                    }
                }
            }
            .padding(.horizontal, 20)
        }
    }

    private func tile(_ item: SearchItem) -> some View {
        VStack(alignment: .leading, spacing: 6) {
            RemoteArtwork(url: item.picture ?? "", cornerRadius: item.type == "Artist" ? 65 : 6)
                .frame(width: 130, height: 130)
            Text(verbatim: item.title ?? "").font(.inter(.subheadline).weight(.semibold)).lineLimit(1).foregroundStyle(.primary)
            if let s = item.subtitle, !s.isEmpty { Text(verbatim: s).font(.inter(.caption)).foregroundStyle(.secondary).lineLimit(1) }
        }
        .frame(width: 130)
    }
}

struct TrackRail: View {
    let tracks: [Track]
    var body: some View {
        ScrollView(.horizontal, showsIndicators: false) {
            HStack(alignment: .top, spacing: 16) {
                ForEach(tracks) { track in
                    TrackTile(track: track, tracks: tracks)
                }
            }
            .padding(.horizontal, 20)
        }
    }
}

struct TrackTile: View {
    let track: Track
    let tracks: [Track]
    @EnvironmentObject private var player: PlayerController

    var body: some View {
        Button {
            player.play(track, in: tracks)
        } label: {
            VStack(alignment: .leading, spacing: 6) {
                RemoteArtwork(url: track.artworkUrl, cornerRadius: 6)
                    .frame(width: 130, height: 130)
                Text(track.name)
                    .font(.inter(.subheadline).weight(.semibold))
                    .lineLimit(1)
                    .foregroundStyle(.primary)
                Text(track.artistLine)
                    .font(.inter(.caption))
                    .foregroundStyle(.secondary)
                    .lineLimit(1)
            }
            .frame(width: 130)
        }
        .buttonStyle(.plain)
    }
}

struct AlbumRail: View {
    let albums: [Album]
    var body: some View {
        ScrollView(.horizontal, showsIndicators: false) {
            HStack(alignment: .top, spacing: 16) {
                ForEach(albums) { album in
                    NavigationLink { AlbumDetailView(album: album) } label: {
                        VStack(alignment: .leading, spacing: 6) {
                            RemoteArtwork(url: album.artworkUrl, cornerRadius: 6)
                                .frame(width: 130, height: 130)
                            Text(album.name).font(.inter(.subheadline).weight(.semibold)).lineLimit(1).foregroundStyle(.primary)
                            Text(album.artistLine).font(.inter(.caption)).foregroundStyle(.secondary).lineLimit(1)
                        }
                        .frame(width: 130)
                    }
                    .buttonStyle(.plain)
                    .itemMenu("album", album.id, album.name)
                }
            }
            .padding(.horizontal, 20)
        }
    }
}

struct PlaylistRail: View {
    let playlists: [Playlist]
    var body: some View {
        ScrollView(.horizontal, showsIndicators: false) {
            HStack(alignment: .top, spacing: 16) {
                ForEach(playlists) { playlist in
                    NavigationLink { PlaylistDetailView(playlist: playlist) } label: {
                        VStack(alignment: .leading, spacing: 6) {
                            RemoteArtwork(url: playlist.artworkUrl, cornerRadius: 6)
                                .frame(width: 130, height: 130)
                            Text(playlist.name).font(.inter(.subheadline).weight(.semibold)).lineLimit(1).foregroundStyle(.primary)
                            Text("\(playlist.trackCount) songs").font(.inter(.caption)).foregroundStyle(.secondary)
                        }
                        .frame(width: 130)
                    }
                    .buttonStyle(.plain)
                    .itemMenu("playlist", playlist.id, playlist.name)
                }
            }
            .padding(.horizontal, 20)
        }
    }
}
