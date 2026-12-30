import SwiftUI

struct ChartsView: View {
    @State private var charts: ChartsResponse?
    @State private var isLoading = true
    @State private var errorText: String?
    @State private var genres: [Genre] = []
    @State private var genre = "0"

    var body: some View {
        ScrollView {
            if genres.count > 1 {
                ScrollView(.horizontal, showsIndicators: false) {
                    HStack(spacing: 8) {
                        ForEach(genres) { g in
                            Button {
                                genre = g.id
                            } label: {
                                Text(g.id == "0" ? String(localized: "All genres") : g.name)
                                    .font(.inter(.subheadline))
                                    .padding(.horizontal, 14)
                                    .padding(.vertical, 7)
                                    .background(g.id == genre ? Color.accentColor.opacity(0.25) : Color.secondary.opacity(0.12),
                                                in: Capsule())
                            }
                            .buttonStyle(.plain)
                            .accessibilityAddTraits(g.id == genre ? .isSelected : [])
                        }
                    }
                    .padding(.horizontal)
                }
                .padding(.top, 8)
            }
            if isLoading {
                ProgressView().padding(.top, 60)
            } else if let error = errorText {
                ContentUnavailableMessage(
                    systemImage: "chart.line.uptrend.xyaxis", title: "Charts unavailable", message: error,
                    retry: { Task { await load() } }
                )
                    .padding(.top, 40)
            } else if let charts {
                if charts.tracks.isEmpty && charts.albums.isEmpty && charts.artists.isEmpty && charts.playlists.isEmpty {
                    ContentUnavailableMessage(
                        systemImage: "chart.line.uptrend.xyaxis", title: "Charts unavailable",
                        message: String(localized: "Try again later."), retry: { Task { await load() } }
                    )
                    .frame(minHeight: 320)
                } else {
                    VStack(alignment: .leading, spacing: 28) {
                        if !charts.tracks.isEmpty {
                            SectionHeader(title: "Top tracks")
                            TrackRail(tracks: charts.tracks)
                        }
                        if !charts.albums.isEmpty {
                            SectionHeader(title: "Top albums")
                            AlbumRail(albums: charts.albums)
                        }
                        if !charts.artists.isEmpty {
                            SectionHeader(title: "Top artists")
                            ArtistRail(artists: charts.artists)
                        }
                        if !charts.playlists.isEmpty {
                            SectionHeader(title: "Top playlists")
                            PlaylistRail(playlists: charts.playlists)
                        }
                    }
                    .padding(.vertical, 12)
                }
            }
        }
        .navigationTitle("Charts")
        // A chip read replaces the last one's: a slow earlier genre never shows under the chip chosen.
        .task(id: genre) { await load() }
        .refreshable { await load() }
    }

    private func load() async {
        let g = genre
        isLoading = charts == nil
        do {
            let c = try await Engine.charts(genre: g)
            guard !Task.isCancelled, g == genre else { return }
            charts = c
            if genres.isEmpty { genres = await Engine.genres() }
            errorText = nil
        } catch {
            guard !Task.isCancelled, g == genre else { return }
            if charts == nil { errorText = error.localizedDescription }
        }
        isLoading = false
    }
}

struct ArtistRail: View {
    let artists: [ArtistInfo]
    var body: some View {
        ScrollView(.horizontal, showsIndicators: false) {
            HStack(alignment: .top, spacing: 16) {
                ForEach(artists) { artist in
                    NavigationLink { ArtistView(artistID: artist.id, artistName: artist.name) } label: {
                        VStack(spacing: 6) {
                            RemoteArtwork(url: artist.artworkUrl, cornerRadius: 55)
                                .frame(width: 110, height: 110)
                                .clipShape(Circle())
                            Text(artist.name)
                                .font(.inter(.caption).weight(.semibold))
                                .foregroundStyle(.primary)
                                .lineLimit(1)
                        }
                        .frame(width: 110)
                    }
                    .buttonStyle(.plain)
                }
            }
            .padding(.horizontal, 20)
        }
    }
}
