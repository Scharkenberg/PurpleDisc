import SwiftUI

/// "Up next" bottom sheet reached from Now Playing: the live play queue with the
/// current row highlighted, tap-to-jump, swipe-to-remove, drag-to-reorder and Clear. Every edit routes through
/// `PlayerController` to the engine, whose queue this is (in play order while
/// shuffle is on, when rows do not move).
struct UpNextView: View {
    @EnvironmentObject private var player: PlayerController
    @EnvironmentObject private var downloads: DownloadStore
    @EnvironmentObject private var library: LibraryStore
    @Environment(\.dismiss) private var dismiss

    @State private var showClearConfirm = false
    @State private var saving = false
    @State private var saveTitle = ""
    // Moves so far: each one a tap of the haptics as the row drops.
    @State private var moves = 0

    // A row by its place: a queue can hold a song twice.
    private struct Row: Identifiable {
        let index: Int
        let track: Track
        var id: Int { index }
    }

    var body: some View {
        NavigationStack {
            Group {

                if player.queue.isEmpty {
                    ContentUnavailableMessage(
                        systemImage: "music.note.list", title: "Queue is empty",
                        message: String(localized: "Songs you play will line up here.")
                    )
                } else {
                    queueList
                }
            }
            .navigationTitle("Up next")
            .navigationBarTitleDisplayMode(.inline)
            .toolbar {
                ToolbarItem(placement: .topBarLeading) {
                    Button { dismiss() } label: { Image(systemName: "chevron.down").font(.inter(.headline)) }
                        .accessibilityLabel("Done")
                }
                ToolbarItem(placement: .topBarTrailing) {
                    if !player.queue.isEmpty { EditButton() }
                }
                ToolbarItem(placement: .bottomBar) {
                    if !player.queue.isEmpty {
                        Button(role: .destructive) { showClearConfirm = true } label: {
                            Label("Clear", systemImage: "trash")
                        }
                        .tint(.red)
                    }
                }
                ToolbarItem(placement: .bottomBar) {
                    if !savable.isEmpty {
                        Button { saving = true } label: { Label("Save as playlist", systemImage: "text.badge.plus") }
                    }
                }
            }
            .confirmationDialog("Clear queue?", isPresented: $showClearConfirm, titleVisibility: .visible) {
                Button("Clear", role: .destructive) { player.clearQueue() }
                Button("Cancel", role: .cancel) {}
            } message: {
                Text("This will clear all upcoming tracks from your queue.")
            }
            .alert("Save as playlist", isPresented: $saving) {
                TextField("Playlist name", text: $saveTitle)
                Button("Cancel", role: .cancel) { saveTitle = "" }
                Button("Save") { save() }
                    .disabled(saveTitle.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty)
            }
        }
        .sensoryFeedback(.impact(weight: .light), trigger: moves)
        .presentationDetents([.medium, .large])
        .presentationDragIndicator(.visible)
    }

    /// The queue's songs (a station or an episode is not a playlist's), in the order shown.
    private var savable: [String] { player.queue.filter { !$0.isLive && !$0.isEpisode }.map(\.id) }

    private func save() {
        let title = saveTitle.trimmingCharacters(in: .whitespacesAndNewlines)
        saveTitle = ""
        guard !title.isEmpty else { return }
        let ids = savable
        Task {
            if (try? await Engine.createPlaylist(title, trackIDs: ids)) != nil {
                downloads.setStatus(String(localized: "Saved as \(title)"))
                await library.refreshPlaylists()
            } else {
                downloads.setStatus(String(localized: "Try again later."))
            }
        }
    }

    private var queueList: some View {
        let rows = player.queue.enumerated().map { Row(index: $0.offset, track: $0.element) }
        return List {
            ForEach(rows) { r in
                row(index: r.index, track: r.track)
                    .deleteDisabled(player.isCurrentQueueRow(r.index))
                    .moveDisabled(!player.canReorder)
            }
            .onDelete { offsets in
                player.removeFromQueue(atOffsets: offsets)
            }
            .rowsMove(move)
        }
        .reorders(Row.self, ids: rows.map(\.id), enabled: player.canReorder, move: move)
        .listStyle(.plain)
    }

    private func move(_ source: IndexSet, _ destination: Int) {
        player.moveInQueue(fromOffsets: source, toOffset: destination)
        moves &+= 1
    }

    @ViewBuilder private func row(index: Int, track: Track) -> some View {
        let isCurrent = player.isCurrentQueueRow(index)
        Button {
            guard !isCurrent else { return }
            player.jumpToQueueIndex(index)
        } label: {
            HStack(spacing: 12) {
                RemoteArtwork(url: track.artworkUrl, cornerRadius: 6)
                    .frame(width: 46, height: 46)
                    .overlay {
                        if isCurrent {
                            ZStack {
                                Color.black.opacity(0.35)
                                Image(systemName: player.isPlaying ? "speaker.wave.2.fill" : "pause.fill")
                                    .symbolPlays(player.isPlaying)
                                    .font(.inter(.caption))
                                    .foregroundStyle(.white)
                            }
                            .clipShape(RoundedRectangle(cornerRadius: 6))
                        }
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
                }
                Spacer()
                if downloads.isOffline(track.id) {
                    Image(systemName: "arrow.down.circle.fill")
                        .font(.inter(.caption))
                        .foregroundStyle(Palette.accent)
                        .accessibilityLabel("Downloaded")
                }
                HeartButton(on: library.isLiked(track)) { library.toggleFavorite(track) }
                Text(track.durationText)
                    .font(.inter(.caption))
                    .foregroundStyle(.secondary)
            }
            .contentShape(Rectangle())
        }
        .buttonStyle(.plain)
        .contextMenu {
            if !track.isLive && !track.isEpisode {
                Button { LibraryStore.ban(track.id) } label: {
                    Label("Don't recommend this track", systemImage: "hand.thumbsdown")
                }
            }
        }
        .accessibilityAddTraits(isCurrent ? .isSelected : [])
        .accessibilityElement(children: .contain)
        .accessibilityLabel(isCurrent
            ? String(localized: "Now playing, \(track.name), \(track.artistLine)")
            : String(localized: "\(track.name), \(track.artistLine)"))
        .accessibilityHint(isCurrent ? "" : String(localized: "Double tap to play"))
    }
}
