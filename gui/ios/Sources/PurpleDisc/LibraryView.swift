import SwiftUI
import UniformTypeIdentifiers

struct LibraryView: View {
    @EnvironmentObject private var library: LibraryStore
    @EnvironmentObject private var session: SessionStore
    @State private var showCreatePlaylist = false
    @State private var newPlaylistTitle = ""
    @State private var showCreateError = false
    @State private var showSettings = false
    @State private var playlistPendingDeletion: Playlist?
    @State private var showDeleteConfirm = false
    @State private var showDeleteError = false
    @State private var importing = false
    @State private var importNote: String?

    var body: some View {
        List {
            RecapBanner()
            MonthBanner()
            // What the account keeps, then what Deezer offers; notifications live behind Home's bell.
            Section("Your music") {
                row("Liked Songs", "heart.fill", Palette.accent) { LikedSongsView() }
                row("Albums", "square.stack.fill", .red) { FavoriteAlbumsView() }
                row("Artists", "music.mic", .blue) { FavoriteArtistsView() }
                row("Podcasts", "mic.fill", .teal) { PodcastsView() }
                row("Offline", "arrow.down.circle.fill", .green) { OfflineView() }
                row("Recently played", "clock.arrow.circlepath", .indigo) { HistoryView() }
                row(verbatim: Engine.text("recapsTitle"), "sparkles", .purple) { MonthsView() }
            }
            Section("Discover") {
                row("Flow", "waveform", .pink) { FlowView() }
                row("Charts", "chart.line.uptrend.xyaxis", .orange) { ChartsView() }
                row("Live radio", "antenna.radiowaves.left.and.right", .orange) { RadioView() }
                row("Music Together", "person.3.fill", .green) { GroupsView() }
            }

            Section("Playlists") {
                if library.isLoading && library.playlists.isEmpty {
                    ProgressView()
                        .frame(maxWidth: .infinity)
                        .listRowSeparator(.hidden)
                }
                ForEach(library.playlists) { playlist in
                    NavigationLink { PlaylistDetailView(playlist: playlist) } label: {
                        HStack {
                            RemoteArtwork(url: playlist.artworkUrl, cornerRadius: 6)
                                .frame(width: 40, height: 40)
                            VStack(alignment: .leading) {
                                Text(playlist.name)
                                Text("\(playlist.trackCount) songs").font(.inter(.caption)).foregroundStyle(.secondary)
                            }
                        }
                    }
                    .itemMenu("playlist", playlist.id, playlist.name)
                    .swipeActions {
                        // Only the account's own: a followed playlist is not Deezer's to delete for it.
                        if library.isOwn(playlist.id) {
                            Button(role: .destructive) {
                                playlistPendingDeletion = playlist
                                showDeleteConfirm = true
                            } label: {
                                Label("Delete playlist", systemImage: "trash")
                            }
                        }
                    }
                }

                Button {
                    showCreatePlaylist = true
                } label: {
                    Label("New playlist", systemImage: "plus.circle.fill")
                }
                Button {
                    importing = true
                } label: {
                    Label(Engine.text("importPlaylist"), systemImage: "square.and.arrow.down")
                }
            }
        }
        // A playlist from a CSV file, named after it; the engine's line says how it went.
        .fileImporter(isPresented: $importing, allowedContentTypes: [.commaSeparatedText]) { result in
            guard case .success(let url) = result else { return }
            let scoped = url.startAccessingSecurityScopedResource()
            let text = try? String(contentsOf: url, encoding: .utf8)
            if scoped { url.stopAccessingSecurityScopedResource() }
            guard let text else { importNote = String(localized: "Try again later."); return }
            let title = url.deletingPathExtension().lastPathComponent
            Task {
                importNote = await Engine.importPlaylistCSV(text, title: title) ?? String(localized: "Try again later.")
                await library.refreshPlaylists()
            }
        }
        .alert(Text(verbatim: Engine.text("importPlaylist")), isPresented: Binding(get: { importNote != nil }, set: { if !$0 { importNote = nil } })) {
            Button("Done", role: .cancel) {}
        } message: {
            Text(verbatim: importNote ?? "")
        }
        .headerProminence(.increased) // section headers in bold, apart from the rows under them
        .navigationTitle("Library")
        .toolbar {
            ToolbarItem(placement: .topBarTrailing) {
                Button { showSettings = true } label: {
                    Image(systemName: "gearshape")
                }
                .accessibilityLabel("Settings")
            }
        }
        .sheet(isPresented: $showSettings) { SettingsView() }
        .alert("New playlist", isPresented: $showCreatePlaylist) {
            TextField("Playlist name", text: $newPlaylistTitle)
            Button("Cancel", role: .cancel) { newPlaylistTitle = "" }
            Button("Create") {
                let title = newPlaylistTitle
                newPlaylistTitle = ""
                let trimmed = title.trimmingCharacters(in: .whitespacesAndNewlines)
                guard !trimmed.isEmpty else { return }
                Task {
                    if await library.createPlaylist(title: trimmed) == nil { showCreateError = true }
                }
            }
            .disabled(newPlaylistTitle.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty)
        }
        .alert("New playlist", isPresented: $showCreateError) {
            Button("Done", role: .cancel) {}
        } message: {
            Text("Try again later.")
        }
        .confirmationDialog("Delete this playlist?", isPresented: $showDeleteConfirm, titleVisibility: .visible) {
            Button("Delete playlist", role: .destructive) {
                guard let playlist = playlistPendingDeletion else { return }
                playlistPendingDeletion = nil
                Task {
                    if !(await library.deletePlaylist(playlist.id)) { showDeleteError = true }
                }
            }
            Button("Cancel", role: .cancel) { playlistPendingDeletion = nil }
        }
        .alert("Delete playlist", isPresented: $showDeleteError) {
            Button("Done", role: .cancel) {}
        } message: {
            Text("Try again later.")
        }
        .task { if library.playlists.isEmpty && library.favorites.isEmpty { await library.refreshAll() } }
        .refreshable { await library.refreshAll() }
    }

    /// A row of the Library's sections: its tinted tile and the page it opens.
    private func row<D: View>(_ title: LocalizedStringKey, _ symbol: String, _ tint: Color,
                              @ViewBuilder _ destination: @escaping () -> D) -> some View {
        tile(Text(title), symbol, tint, destination)
    }

    /// The same for a title the engine words (in the app's language already).
    private func row<D: View>(verbatim title: String, _ symbol: String, _ tint: Color,
                              @ViewBuilder _ destination: @escaping () -> D) -> some View {
        tile(Text(verbatim: title), symbol, tint, destination)
    }

    // The tile scales with Dynamic Type (ScaledMetric), so a large text size keeps it in proportion.
    @ScaledMetric(relativeTo: .body) private var tileSide: CGFloat = 32

    private func tile<D: View>(_ title: Text, _ symbol: String, _ tint: Color, _ destination: @escaping () -> D) -> some View {
        NavigationLink(destination: destination) {
            Label {
                title
            } icon: {
                ZStack {
                    RoundedRectangle(cornerRadius: tileSide * 0.22, style: .continuous).fill(tint.gradient)
                        .frame(width: tileSide, height: tileSide)
                    Image(systemName: symbol).foregroundStyle(.white).font(.inter(.subheadline).weight(.semibold))
                }
                .accessibilityHidden(true)
            }
        }
    }
}

struct LikedSongsView: View {
    @EnvironmentObject private var library: LibraryStore
    @EnvironmentObject private var player: PlayerController
    @State private var isLoading = true
    @State private var shown: [Track]?

    var body: some View {
        Group {
            if isLoading && library.favorites.isEmpty {
                ProgressView()
            } else if library.favorites.isEmpty {
                ContentUnavailableMessage(
                    systemImage: "heart", title: "No liked songs",
                    message: String(localized: "Tracks you like will show up here.")
                )
            } else {
                List {
                    ForEach(shown ?? library.favorites) { track in
                        TrackRow(track: track, tracks: shown ?? library.favorites, showLiked: true)
                    }
                }
                .listStyle(.plain)
            }
        }
        .arranged("liked", rows: library.favorites, shown: $shown)
        .navigationTitle("Liked Songs")
        .task {
            if library.favorites.isEmpty { await library.refreshFavorites() } // shown again: as it was
            isLoading = false
        }
        .refreshable { await library.refreshFavorites() }
    }
}

/// A heart: filled in the accent while on; a like bounces it and taps the haptics.
struct HeartButton: View {
    let on: Bool
    let toggle: () -> Void
    var body: some View {
        Button(action: toggle) {
            Image(systemName: on ? "heart.fill" : "heart")
                .font(.inter(.callout))
                .foregroundStyle(on ? Palette.accent : .secondary)
                .contentTransition(.symbolEffect(.replace))
                .symbolEffect(.bounce, value: on)
                .frame(minWidth: 32, minHeight: 32)
                .contentShape(Rectangle())
        }
        .buttonStyle(.borderless)
        .sensoryFeedback(.selection, trigger: on)
        .accessibilityLabel(on ? "Unlike" : "Like")
    }
}

/// The heart of an album, artist, playlist or podcast page, for its toolbar.
struct FavoriteToolbarHeart: View {
    let kind: String
    let id: String
    @EnvironmentObject private var library: LibraryStore
    var body: some View {
        let on = library.isFavorite(kind, id)
        Button { library.toggleFavorite(kind, id) } label: {
            Image(systemName: on ? "heart.fill" : "heart")
                .foregroundStyle(on ? Palette.accent : .primary)
                .contentTransition(.symbolEffect(.replace))
                .symbolEffect(.bounce, value: on)
        }
        .sensoryFeedback(.selection, trigger: on)
        .accessibilityLabel(on ? "Remove from favorites" : "Add to favorites")
    }
}

/// Standard Apple-Music-style track row used across list-based screens.
struct TrackRow: View {
    let track: Track
    let tracks: [Track]
    var showArtwork: Bool = true
    var indexLabel: Int? = nil
    /// A search result row: playing it follows the after-search setting.
    var fromSearch = false
    /// A liked songs row: when it was liked shows under it.
    var showLiked = false

    @EnvironmentObject private var player: PlayerController
    @EnvironmentObject private var library: LibraryStore
    @EnvironmentObject private var session: SessionStore
    @EnvironmentObject private var downloads: DownloadStore
    @State private var showAddToPlaylist = false
    @State private var goTo: LinkedItem?
    @State private var reported = false
    @State private var details = false

    var body: some View {
        Button {
            playRow()
        } label: {
            HStack(spacing: 12) {
                if let indexLabel {
                    Text(verbatim: String(indexLabel))
                        .font(.inter(.subheadline))
                        .foregroundStyle(.secondary)
                        .frame(width: 20, alignment: .trailing)
                }
                if showArtwork {
                    RemoteArtwork(url: track.artworkUrl, cornerRadius: 6)
                        .frame(width: 46, height: 46)
                }
                VStack(alignment: .leading, spacing: 2) {
                    HStack(spacing: 6) {
                        Text(track.name)
                            .font(.inter(.body))
                            .lineLimit(1)
                            .foregroundStyle(isCurrent ? Palette.accent : .primary)
                        if track.explicit { ExplicitBadge() }
                    }
                    Text(track.artistLine)
                        .font(.inter(.caption))
                        .foregroundStyle(.secondary)
                        .lineLimit(1)
                    if showLiked && track.addedAt > 0 {
                        Text("Liked on \(Date(timeIntervalSince1970: TimeInterval(track.addedAt)).formatted(date: .abbreviated, time: .omitted))")
                            .font(.inter(.caption2))
                            .foregroundStyle(.secondary)
                            .lineLimit(1)
                    }
                }
                Spacer()
                if downloads.isOffline(track.id) {
                    Image(systemName: "arrow.down.circle.fill")
                        .foregroundStyle(Palette.accent)
                        .font(.inter(.caption))
                        .accessibilityLabel("Downloaded")
                }
                HeartButton(on: library.isLiked(track)) { library.toggleFavorite(track) }
                if isCurrent && player.isPlaying {
                    Image(systemName: "speaker.wave.2.fill")
                        .foregroundStyle(Palette.accent)
                        .font(.inter(.caption))
                        .symbolEffect(.variableColor.iterative, options: .repeat(.periodic(4)), isActive: player.isPlaying)
                        .accessibilityLabel("Playing")
                } else {
                    Text(track.durationText)
                        .font(.inter(.caption))
                        .foregroundStyle(.secondary)
                }
            }
            .contentShape(Rectangle())
        }
        .buttonStyle(.plain)
        // The menu and swipe actions are what the engine allows this row's kind, as on every host.
        .swipeActions(edge: .trailing) {
            Button {
                library.toggleFavorite(track)
            } label: {
                heartLabel
            }
            .tint(Palette.accent)
        }
        .swipeActions(edge: .leading) {
            if allows("playlist") {
                Button {
                    showAddToPlaylist = true
                } label: {
                    Label("Add", systemImage: "plus")
                }
                .tint(.blue)
            }
        }
        .sheet(isPresented: $showAddToPlaylist) {
            AddToPlaylistSheet(track: track)
        }
        .sheet(isPresented: $details) { TrackDetailsView(trackID: track.id) }
        .sheet(item: $goTo) { item in
            NavigationStack {
                if item.kind == "album" {
                    AlbumDetailView(album: Album(id: item.id, name: track.albumName, artworkUrl: track.artworkUrl))
                } else {
                    ArtistView(artistID: item.id, artistName: track.artists.first?.name ?? "")
                }
            }
        }
        .contextMenu {
            Button {
                playRow()
            } label: {
                Label("Play", systemImage: "play.fill")
            }
            if allows("queue") {
                Button {
                    player.playNext(track)
                } label: {
                    Label("Play next", systemImage: "text.line.first.and.arrowtriangle.forward")
                }
                Button {
                    player.addToQueue(track)
                } label: {
                    Label("Add to queue", systemImage: "text.append")
                }
            }
            if allows("playlist") {
                Button {
                    showAddToPlaylist = true
                } label: {
                    Label("Add to playlist", systemImage: "text.badge.plus")
                }
            }
            Button {
                library.toggleFavorite(track)
            } label: {
                heartLabel
            }
            // Downloads save the full track to disk: premium-only, so they're
            // shown only for paid accounts (Free streams but can't download).
            if session.account?.premium == true {
                if allows("offline") {
                    if downloads.isOffline(track.id) {
                        Label("Available offline", systemImage: "checkmark.circle.fill")
                    } else {
                        Button {
                            downloads.downloadForOffline(track, isPremium: true)
                        } label: {
                            Label("Keep offline", systemImage: "arrow.down.circle")
                        }
                    }
                }
                if allows("download") {
                    Button {
                        downloads.download(track, isPremium: true)
                    } label: {
                        Label("Download", systemImage: "square.and.arrow.down")
                    }
                }
            }
            if let link = Palette.deezerLink(track.kind, track.id) {
                ShareLink(item: link, subject: Text(track.name)) {
                    Label("Share", systemImage: "square.and.arrow.up")
                }
            }
            if allows("radio") {
                Button {
                    player.startRadio(seededBy: track)
                } label: {
                    Label("Start radio", systemImage: "dot.radiowaves.left.and.right")
                }
            }
            if let id = track.artistId, !id.isEmpty, !track.isLive {
                Button { goTo = LinkedItem(kind: "artist", id: id) } label: {
                    Label("Go to artist", systemImage: "music.mic")
                }
            }
            if let id = track.albumId, !id.isEmpty {
                Button { goTo = LinkedItem(kind: "album", id: id) } label: {
                    Label("Go to album", systemImage: "square.stack")
                }
            }
            if !track.isLive && !track.isEpisode {
                Button { details = true } label: {
                    Label("Track details", systemImage: "info.circle")
                }
                Button { LibraryStore.ban(track.id) } label: {
                    Label("Don't recommend this track", systemImage: "hand.thumbsdown")
                }
                Button { library.togglePin("Track", track.id) } label: {
                    Label(library.isPinned("Track", track.id) ? "Unpin from Home" : "Pin to Home",
                          systemImage: library.isPinned("Track", track.id) ? "pin.slash" : "pin")
                }
                ReportMenu(trackID: track.id) { reported = true }
            }
        }
        .alert("Thanks for your feedback!", isPresented: $reported) { Button("Done", role: .cancel) {} }
    }

    private func allows(_ action: String) -> Bool { Engine.allows(track.kind, action) }

    /// A track's like, or the favorite of an item the engine refuses a like (a station).
    @ViewBuilder private var heartLabel: some View {
        let on = library.isLiked(track)
        if allows("like") {
            Label(on ? "Unlike" : "Like", systemImage: on ? "heart.slash" : "heart")
        } else {
            Label(on ? "Remove from favorites" : "Add to favorites", systemImage: on ? "heart.slash" : "heart")
        }
    }

    private var isCurrent: Bool { player.current?.id == track.id }

    private func playRow() {
        if fromSearch { player.playFromSearch(track, in: tracks) } else { player.play(track, in: tracks) }
    }
}
