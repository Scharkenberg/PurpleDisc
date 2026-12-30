import SwiftUI

struct AddToPlaylistSheet: View {
    let track: Track
    /// "album" or "playlist" when track carries a whole list's id: added in one request.
    var collectionKind: String? = nil
    @EnvironmentObject private var library: LibraryStore
    @Environment(\.dismiss) private var dismiss

    @State private var showCreate = false
    @State private var newTitle = ""
    @State private var addedTo: Set<String> = []
    @State private var addingTo: Set<String> = []
    @State private var showAddError = false

    var body: some View {
        NavigationStack {
            List {
                Button {
                    showCreate = true
                } label: {
                    Label("New playlist", systemImage: "plus.circle.fill")
                }
                // The account's own playlists: Deezer refuses writes to the ones it follows.
                ForEach(library.ownPlaylists.filter { $0.id != track.id }) { playlist in
                    Button {
                        Task {
                            guard !addingTo.contains(playlist.id) else { return }
                            addingTo.insert(playlist.id)
                            let ok = await add(to: playlist.id)
                            if ok {
                                addedTo.insert(playlist.id)
                            } else {
                                showAddError = true
                            }
                            addingTo.remove(playlist.id)
                        }
                    } label: {
                        HStack {
                            Text(playlist.name).foregroundStyle(.primary)
                            Spacer()
                            if addingTo.contains(playlist.id) {
                                ProgressView()
                            } else if addedTo.contains(playlist.id) {
                                Image(systemName: "checkmark.circle.fill").foregroundStyle(Palette.accent)
                            }
                        }
                    }
                    .disabled(addingTo.contains(playlist.id) || addedTo.contains(playlist.id))
                }
            }
            .navigationTitle("Add to playlist")
            .navigationBarTitleDisplayMode(.inline)
            .toolbar {
                ToolbarItem(placement: .topBarTrailing) {
                    Button("Done") { dismiss() }
                }
            }
            .alert("New playlist", isPresented: $showCreate) {
                TextField("Playlist name", text: $newTitle)
                Button("Cancel", role: .cancel) { newTitle = "" }
                Button("Create") {
                    let title = newTitle
                    newTitle = ""
                    let trimmed = title.trimmingCharacters(in: .whitespacesAndNewlines)
                    guard !trimmed.isEmpty else { return }
                    Task {
                        if let id = await library.createPlaylist(title: trimmed) {
                            if await add(to: id) {
                                addedTo.insert(id)
                            } else {
                                showAddError = true
                            }
                        } else {
                            showAddError = true
                        }
                    }
                }
                .disabled(newTitle.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty)
            }
        }
        .presentationDetents([.medium, .large])
        .alert("Add to playlist", isPresented: $showAddError) {
            Button("Done", role: .cancel) {}
        } message: {
            Text("Try again later.")
        }
    }

    private func add(to playlistID: String) async -> Bool {
        if let kind = collectionKind { return await Engine.addCollectionToPlaylist(kind, track.id, playlistID) >= 0 }
        return await library.addToPlaylist(playlistID, track: track)
    }
}

/// The menu of an album, playlist or artist, in the shared order: queue, playlist and favorite,
/// share. An album or playlist is queued and added whole by the engine.
struct ItemMenu: View {
    let kind: String
    let id: String
    let name: String
    @Binding var addingToPlaylist: Bool
    @EnvironmentObject private var library: LibraryStore
    @EnvironmentObject private var player: PlayerController
    @EnvironmentObject private var session: SessionStore
    @EnvironmentObject private var downloads: DownloadStore
    @Environment(\.openWebPage) private var openWebPage

    private var pinType: String { kind.prefix(1).uppercased() + kind.dropFirst() }

    var body: some View {
        if kind == "album" || kind == "playlist" {
            Button { Task { _ = await player.queueCollection(kind, id, next: true) } } label: {
                Label("Play next", systemImage: "text.line.first.and.arrowtriangle.forward")
            }
            Button { Task { _ = await player.queueCollection(kind, id, next: false) } } label: {
                Label("Add to queue", systemImage: "text.append")
            }
            Button { addingToPlaylist = true } label: {
                Label("Add to playlist", systemImage: "text.badge.plus")
            }
        }
        if kind == "playlist" {
            Button { openWebPage(WebPage(kind: "quiz", item: id)) } label: {
                Label("Launch a music quiz", systemImage: "questionmark.bubble")
            }
        }
        if !library.isFavorite("own", id) {
            Button { library.toggleFavorite(kind, id) } label: {
                Label(library.isFavorite(kind, id) ? "Remove from favorites" : "Add to favorites",
                      systemImage: library.isFavorite(kind, id) ? "heart.slash" : "heart")
            }
        }
        Button { library.togglePin(pinType, id) } label: {
            Label(library.isPinned(pinType, id) ? "Unpin from Home" : "Pin to Home",
                  systemImage: library.isPinned(pinType, id) ? "pin.slash" : "pin")
        }
        if (kind == "album" || kind == "playlist"), session.account?.premium == true {
            Button { downloads.keepOffline(kind, id: id, name: name, isPremium: true) } label: {
                Label("Keep offline", systemImage: "arrow.down.circle")
            }
        }
        if kind == "artist" {
            Button {
                Task {
                    let ok = await Engine.setRecommendationBan("artist", id, true)
                    if !ok { downloads.setStatus(String(localized: "Try again later.")) }
                }
            } label: {
                Label("Don't recommend this artist", systemImage: "hand.thumbsdown")
            }
        }
        if let link = Palette.deezerLink(kind, id) {
            ShareLink(item: link, subject: Text(name)) {
                Label("Share", systemImage: "square.and.arrow.up")
            }
        }
    }
}

/// An album's, playlist's or artist's row label with its menu and, for a list, the sheet that adds
/// it whole to a playlist.
struct ItemMenuModifier: ViewModifier {
    let kind: String
    let id: String
    let name: String
    @State private var adding = false
    func body(content: Content) -> some View {
        content
            .contextMenu { ItemMenu(kind: kind, id: id, name: name, addingToPlaylist: $adding) }
            .sheet(isPresented: $adding) {
                AddToPlaylistSheet(track: Track(id: id, name: name, durationMs: 0, artists: [], artistLine: "",
                                                albumName: "", artworkUrl: "", explicit: false),
                                   collectionKind: kind)
            }
    }
}

extension View {
    func itemMenu(_ kind: String, _ id: String, _ name: String) -> some View {
        modifier(ItemMenuModifier(kind: kind, id: id, name: name))
    }
}
