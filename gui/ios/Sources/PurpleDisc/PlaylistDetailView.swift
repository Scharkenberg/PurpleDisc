import SwiftUI

struct PlaylistDetailView: View {
    let playlist: Playlist
    @EnvironmentObject private var player: PlayerController
    @EnvironmentObject private var library: LibraryStore
    @EnvironmentObject private var session: SessionStore
    @EnvironmentObject private var downloads: DownloadStore

    @State private var trackItems: [PlaylistTrackItem] = []
    @State private var shown: [Track]?
    @State private var isLoading = true
    @State private var errorText: String?
    @State private var displayName: String
    @State private var coverURL: String
    @State private var owner: String
    @State private var showDeleteConfirm = false
    @State private var showDeleteError = false
    @State private var cleanup: Engine.Cleanup?
    @State private var cleanupNote: String?
    @State private var showRemoveError = false
    @State private var addingWhole = false
    @State private var editing: Engine.PlaylistInfo?
    @State private var showEditError = false
    @State private var reordering = false
    @Environment(\.dismiss) private var dismiss

    init(playlist: Playlist) {
        self.playlist = playlist
        _displayName = State(initialValue: playlist.name)
        _coverURL = State(initialValue: playlist.artworkUrl)
        _owner = State(initialValue: playlist.owner)
    }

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
                    systemImage: "wifi.slash", title: "Couldn't load playlist", message: error,
                    retry: { Task { await load() } }
                )
            } else if trackItems.isEmpty {
                ContentUnavailableMessage(
                    systemImage: "music.note.list", title: "Playlists",
                    message: String(localized: "This playlist is empty.")
                )
            } else {
                let all = tracks // mapped once a render, not per row
                ForEach(Array(trackItems.enumerated()), id: \.element.id) { index, item in
                    if shown == nil { playlistTrackRow(item, at: index, in: all) }
                }
                .onMove(perform: canEdit && shown == nil ? move : nil)
                // Filtered or sorted: the engine's rows, played in the order shown.
                ForEach(Array((shown ?? []).enumerated()), id: \.offset) { index, track in
                    TrackRow(track: track, tracks: shown ?? [], showArtwork: false, indexLabel: index + 1)
                }
            }
        }
        .listStyle(.plain)
        .environment(\.editMode, .constant(reordering ? .active : .inactive))
        .arranged("playlist:" + playlist.id, rows: trackItems.map(\.track), shown: $shown)
        .navigationBarTitleDisplayMode(.inline)
        .sheet(isPresented: $addingWhole) {
            AddToPlaylistSheet(track: Track(id: playlist.id, name: displayName, durationMs: 0), collectionKind: "playlist")
        }
        .toolbar {
            if !canEdit {
                ToolbarItem(placement: .topBarTrailing) { FavoriteToolbarHeart(kind: "playlist", id: playlist.id) }
            }
            // The playlist's menu: play next, add to queue, add to a playlist, favorite, share.
            ToolbarItem(placement: .topBarTrailing) {
                Menu {
                    ItemMenu(kind: "playlist", id: playlist.id, name: displayName, addingToPlaylist: $addingWhole)
                } label: {
                    Label("More", systemImage: "ellipsis.circle")
                }
            }
            // The menu carries owner-only edit actions (rename/delete) and, for a
            // paid plan, a whole-playlist download — so it shows when either applies.
            if canEdit || isPremium {
                ToolbarItem(placement: .topBarTrailing) {
                    Menu {
                        if isPremium {
                            Button {
                                downloads.download("playlist", id: playlist.id, name: displayName, isPremium: true)
                            } label: {
                                Label("Download Playlist", systemImage: "arrow.down.circle")
                            }
                        }
                        if canEdit {
                            Button { Task { editing = await Engine.playlistDetails(playlist.id) ?? Engine.PlaylistInfo(title: displayName) } } label: {
                                Label("Edit details", systemImage: "pencil")
                            }
                            Button { reordering.toggle() } label: {
                                Label(reordering ? "Done" : "Reorder", systemImage: "arrow.up.arrow.down")
                            }
                            .disabled(shown != nil || trackItems.count < 2)
                            Button {
                                Task {
                                    let r = await Engine.playlistCleanup(playlist.id)
                                    if let r, r.question != nil { cleanup = r } else { cleanupNote = r?.line ?? String(localized: "Try again later.") }
                                }
                            } label: {
                                Label(Engine.text("cleanUp"), systemImage: "sparkles")
                            }
                            Button(role: .destructive) { showDeleteConfirm = true } label: {
                                Label("Delete playlist", systemImage: "trash")
                            }
                        }
                    } label: {
                        Image(systemName: "ellipsis.circle")
                    }
                    .accessibilityLabel("More")
                }
            }
        }
        .sheet(item: Binding(get: { editing.map { EditingInfo(info: $0) } }, set: { editing = $0?.info })) { e in
            PlaylistEditSheet(info: e.info) { info in
                Task {
                    if await Engine.updatePlaylist(playlist.id, info) {
                        displayName = info.title
                        await library.refreshPlaylists()
                    } else {
                        showEditError = true
                    }
                }
            }
        }
        .alert("Edit details", isPresented: $showEditError) {
            Button("Done", role: .cancel) {}
        } message: {
            Text("Try again later.")
        }
        .alert("Remove", isPresented: $showRemoveError) {
            Button("Done", role: .cancel) {}
        } message: {
            Text("Try again later.")
        }
        .confirmationDialog("Delete this playlist?", isPresented: $showDeleteConfirm, titleVisibility: .visible) {
            Button("Delete playlist", role: .destructive) {
                Task {
                    if await library.deletePlaylist(playlist.id) {
                        dismiss()
                    } else {
                        showDeleteError = true
                    }
                }
            }
        }
        .alert("Delete playlist", isPresented: $showDeleteError) {
            Button("Done", role: .cancel) {}
        } message: {
            Text("Try again later.")
        }
        // Clean up: the engine's question, then its line for what was removed.
        .confirmationDialog(Text(verbatim: cleanup?.question ?? ""), isPresented: Binding(get: { cleanup != nil }, set: { if !$0 { cleanup = nil } }), titleVisibility: .visible) {
            Button(role: .destructive) {
                guard let c = cleanup else { return }
                Task {
                    let ok = await Engine.removeFromPlaylistAll(playlist.id, c.ids)
                    cleanupNote = ok ? (c.removed ?? "") : String(localized: "Try again later.")
                    if ok { await load() }
                }
            } label: {
                Text(verbatim: Engine.text("cleanUp"))
            }
        }
        .alert(Text(verbatim: Engine.text("cleanUp")), isPresented: Binding(get: { cleanupNote != nil }, set: { if !$0 { cleanupNote = nil } })) {
            Button("Done", role: .cancel) {}
        } message: {
            Text(verbatim: cleanupNote ?? "")
        }
        .task { if trackItems.isEmpty { await load() } }
        .refreshable { await load() }
    }

    private var header: some View {
        VStack(spacing: 10) {
            RemoteArtwork(url: coverURL, cornerRadius: 12)
                .frame(width: 180, height: 180)
                .shadow(radius: 10, y: 6)
            Text(displayName).font(.inter(.title2).bold()).multilineTextAlignment(.center)
            (owner.isEmpty ? Text("\(displayTrackCount) songs") : Text(owner) + Text(verbatim: " · ") + Text("\(displayTrackCount) songs"))
                .font(.inter(.footnote))
                .foregroundStyle(.secondary)

            Button {
                guard !tracks.isEmpty else { return }
                player.playQueue(tracks, startAt: 0)
            } label: {
                Label("Play", systemImage: "play.fill")
                    .frame(maxWidth: .infinity)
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
        isLoading = trackItems.isEmpty
        do {
            let page = try await Engine.playlistPage(playlist.id)
            trackItems = PlaylistTrackItem.items(page.tracks)
            // Opened by its id alone (a channel card, a link): its own title and cover.
            if displayName.isEmpty, let t = page.title { displayName = t }
            if coverURL.isEmpty, let p = page.picture { coverURL = p }
            if owner.isEmpty, let o = page.owner { owner = o }
            errorText = nil
        } catch {
            if trackItems.isEmpty { errorText = error.localizedDescription }
        }
        isLoading = false
    }

    /// The account's own playlist: a followed one is not edited here.
    private var canEdit: Bool { library.isOwn(playlist.id) }

    /// Drag to reorder: the new order goes to Deezer, put back when it refuses.
    private func move(from source: IndexSet, to destination: Int) {
        let before = trackItems
        trackItems.move(fromOffsets: source, toOffset: destination)
        let ids = trackItems.map(\.track.id)
        Task {
            if !(await Engine.reorderPlaylist(playlist.id, ids)) {
                trackItems = before
                showEditError = true
            }
        }
    }

    private var isPremium: Bool { session.account?.premium ?? false }

    private var displayTrackCount: Int {
        isLoading || errorText != nil ? playlist.trackCount : trackItems.count
    }

    private var tracks: [Track] { trackItems.map(\.track) }

    @ViewBuilder
    private func playlistTrackRow(_ item: PlaylistTrackItem, at index: Int, in all: [Track]) -> some View {
        let row = TrackRow(track: item.track, tracks: all, showArtwork: false, indexLabel: index + 1)
        if canEdit {
            row.swipeActions(edge: .trailing, allowsFullSwipe: false) {
                Button(role: .destructive) {
                    Task {
                        let removed = await Engine.removeFromPlaylist(playlist.id, trackID: item.track.id)
                        guard removed else {
                            showRemoveError = true
                            return
                        }
                        if let currentIndex = trackItems.firstIndex(where: { $0.id == item.id }) {
                            trackItems.remove(at: currentIndex)
                        }
                    }
                } label: {
                    Label("Remove", systemImage: "minus.circle")
                }
            }
        } else {
            row
        }
    }
}

/// A row of the playlist: the track's id and its occurrence, the same across loads.
private struct PlaylistTrackItem: Identifiable {
    let id: String
    let track: Track

    static func items(_ tracks: [Track]) -> [PlaylistTrackItem] {
        var seen: [String: Int] = [:]
        return tracks.map { t in
            let n = seen[t.id, default: 0]
            seen[t.id] = n + 1
            return PlaylistTrackItem(id: "\(t.id)#\(n)", track: t)
        }
    }
}

private struct EditingInfo: Identifiable {
    let info: Engine.PlaylistInfo
    var id: String { "edit" }
}

/// An own playlist's title, description and flags.
struct PlaylistEditSheet: View {
    @State var info: Engine.PlaylistInfo
    let save: (Engine.PlaylistInfo) -> Void
    @Environment(\.dismiss) private var dismiss

    var body: some View {
        NavigationStack {
            Form {
                TextField("Name", text: $info.title)
                TextField("Description", text: $info.description, axis: .vertical)
                    .lineLimit(2...5)
                Toggle("Private", isOn: $info.isPrivate)
                Toggle("Collaborative", isOn: $info.isCollaborative)
            }
            .navigationTitle("Edit details")
            .navigationBarTitleDisplayMode(.inline)
            .toolbar {
                ToolbarItem(placement: .cancellationAction) { Button("Cancel") { dismiss() } }
                ToolbarItem(placement: .confirmationAction) {
                    Button("Save") { save(info); dismiss() }
                        .disabled(info.title.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty)
                }
            }
        }
        .presentationDetents([.medium, .large])
    }
}
