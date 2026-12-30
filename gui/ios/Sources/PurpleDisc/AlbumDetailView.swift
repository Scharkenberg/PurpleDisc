import SwiftUI

struct AlbumDetailView: View {
    let album: Album
    @EnvironmentObject private var player: PlayerController
    @EnvironmentObject private var session: SessionStore
    @EnvironmentObject private var downloads: DownloadStore

    @State private var tracks: [Track] = []
    @State private var versions: [Album] = []
    @State private var shown: [Track]?
    @State private var isLoading = true
    @State private var errorText: String?
    @State private var addingWhole = false
    // Opened by its id alone (a channel card, a link): filled from the reply.
    @State private var displayName = ""
    @State private var coverURL = ""
    @State private var artistLine = ""

    private var isPremium: Bool { session.account?.premium ?? false }

    var body: some View {
        List {
            Section {
                header
            }
            .listRowInsets(EdgeInsets())
            .listRowBackground(Color.clear)
            .listRowSeparator(.hidden)

            if isLoading {
                ProgressView().frame(maxWidth: .infinity)
            } else if let error = errorText {
                ContentUnavailableMessage(
                    systemImage: "wifi.slash", title: "Couldn't load album", message: error,
                    retry: { Task { await load() } }
                )
            } else if tracks.isEmpty {
                ContentUnavailableMessage(
                    systemImage: "square.stack", title: "Albums",
                    message: String(localized: "This album is empty.")
                )
            } else {
                ForEach(Array((shown ?? tracks).enumerated()), id: \.offset) { index, track in
                    TrackRow(track: track, tracks: shown ?? tracks, showArtwork: false, indexLabel: index + 1)
                }
            }

            // The album's other versions (deluxe, live, ...), under its tracks.
            if !versions.isEmpty {
                VStack(alignment: .leading, spacing: 12) {
                    SectionHeader(title: "Other versions")
                    AlbumRail(albums: versions)
                }
                .padding(.vertical, 16)
                .listRowInsets(EdgeInsets())
                .listRowSeparator(.hidden)
            }
        }
        .listStyle(.plain)
        .arranged("album:" + album.id, rows: tracks, shown: $shown)
        .navigationBarTitleDisplayMode(.inline)
        .sheet(isPresented: $addingWhole) {
            AddToPlaylistSheet(track: Track(id: album.id, name: album.name, durationMs: 0), collectionKind: "album")
        }
        .toolbar {
            ToolbarItem(placement: .topBarTrailing) { FavoriteToolbarHeart(kind: "album", id: album.id) }
            // The album's one menu: play next, add to queue, add to a playlist, favorite, share, and
            // on a paid plan (Free streams but can't download) Download Album.
            ToolbarItem(placement: .topBarTrailing) {
                Menu {
                    ItemMenu(kind: "album", id: album.id, name: album.name, addingToPlaylist: $addingWhole)
                    if isPremium {
                        Button {
                            downloads.download("album", id: album.id, name: album.name, isPremium: true)
                        } label: {
                            Label("Download Album", systemImage: "arrow.down.circle")
                        }
                    }
                } label: {
                    Label("More", systemImage: "ellipsis.circle")
                }
            }
        }
        .task { if tracks.isEmpty { await load() } }
        .refreshable { await load() }
    }

    private var header: some View {
        VStack(spacing: 10) {
            RemoteArtwork(url: album.artworkUrl.isEmpty ? coverURL : album.artworkUrl, cornerRadius: 12)
                .frame(width: 180, height: 180)
                .shadow(radius: 10, y: 6)
            Text(album.name.isEmpty ? displayName : album.name).font(.inter(.title2).bold()).multilineTextAlignment(.center)
            Text(album.artistLine.isEmpty ? artistLine : album.artistLine).font(.inter(.footnote)).foregroundStyle(.secondary)

            Button {
                guard !tracks.isEmpty else { return }
                player.playQueue(tracks, startAt: 0)
            } label: {
                Label("Play", systemImage: "play.fill").frame(maxWidth: .infinity)
            }
            .glassButton(prominent: true)
            .tint(Palette.accent)
            .padding(.horizontal, 40)
            .padding(.top, 4)
            .disabled(tracks.isEmpty)
        }
        .frame(maxWidth: .infinity)
        .padding(.vertical, 20)
    }

    private func load() async {
        isLoading = tracks.isEmpty
        do {
            let page = try await Engine.albumPage(album.id)
            tracks = page.tracks
            displayName = page.title ?? ""
            coverURL = page.picture ?? ""
            artistLine = page.owner ?? tracks.first?.artistLine ?? ""
            errorText = nil
        } catch {
            if tracks.isEmpty { errorText = error.localizedDescription }
        }
        isLoading = false
        versions = await Engine.albumVersions(album.id)
    }
}
