import SwiftUI

// UpNextView — the editable play-queue sheet ("Up next"). Renders the app-owned
// play queue with the currently-playing row highlighted; tap a row to jump, drag
// to reorder, remove upcoming rows, "Keep offline" from any row, and
// Clear the up-next. Backed by AppState's queue (queueTracks / currentQueueIndex)
// and mutated only through its queue-edit methods, which re-mirror into the
// engine so playback stays correct.
struct UpNextView: View {
    @EnvironmentObject var app: AppState
    @State private var saving = false
    @State private var saveTitle = ""

    // Stable, unique per-row identity — a queue can legitimately repeat a track
    // id (the same song twice), so key ForEach by position, not by track id.
    private struct Row: Identifiable { let index: Int; let track: Track; var id: Int { index } }
    private var rows: [Row] {
        Array(app.queueTracks.enumerated()).map { Row(index: $0.offset, track: $0.element) }
    }

    var body: some View {
        VStack(spacing: 0) {
            header
            Divider().overlay(DZ.hairline)
            if rows.isEmpty {
                emptyState
            } else {
                List {
                    ForEach(rows) { row in
                        QueueRow(index: row.index, track: row.track,
                                 isCurrent: row.index == app.currentQueueIndex)
                            .listRowInsets(EdgeInsets(top: 2, leading: 10, bottom: 2, trailing: 10))
                            .listRowBackground(Color.clear)
                            .listRowSeparator(.hidden)
                    }
                    .onMove { app.moveQueue(from: $0, to: $1) }
                }
                .listStyle(.plain)
                .scrollContentBackground(.hidden)
            }
        }
        .frame(width: 460, height: 560)
        .background(DZ.windowBG)
        // Here, over the sheet: under the window it would show only once the sheet closed.
        .alert(L("Clear queue?"), isPresented: $app.confirmClearQueue) {
            Button(L("Clear"), role: .destructive) { app.clearQueue() }
            Button(L("Cancel"), role: .cancel) {}
        } message: {
            Text(L("This will clear all upcoming tracks from your queue."))
        }
        .alert(L("Save as playlist"), isPresented: $saving) {
            TextField(L("Playlist name"), text: $saveTitle)
            Button(L("Save")) { save() }
                .disabled(saveTitle.trimmingCharacters(in: .whitespaces).isEmpty)
            Button(L("Cancel"), role: .cancel) { saveTitle = "" }
        }
    }

    /// The queue's songs (a station or an episode is not a playlist's) as a new playlist.
    private func save() {
        let title = saveTitle.trimmingCharacters(in: .whitespaces)
        saveTitle = ""
        let ids = app.queueTracks.filter { !$0.isLive && !$0.isEpisode }.map(\.id)
        guard !title.isEmpty, !ids.isEmpty else { return }
        Task {
            let made = await Task.detached { Core.createPlaylist(title, trackIDs: ids) }.value != nil
            app.setDownloadStatus(made ? Lf("Saved as %@", title) : L("Try again later."))
            if made { app.loadPlaylistsQuietly() }
        }
    }

    private var header: some View {
        HStack(spacing: 10) {
            Image(systemName: "list.bullet").font(.inter(size: 15)).foregroundStyle(DZ.accent)
            VStack(alignment: .leading, spacing: 1) {
                Text(L("Up next")).font(.sectionTitle).foregroundStyle(DZ.textPri)
                Text(Lf("%d in queue", app.queueTracks.count))
                    .font(.inter(size: 11)).foregroundStyle(DZ.textSec)
            }
            Spacer()
            Button(L("Save as playlist")) { saving = true }
                .buttonStyle(.plain).font(.inter(size: 12, weight: .medium)).foregroundStyle(DZ.accent)
                .disabled(!app.queueTracks.contains { !$0.isLive && !$0.isEpisode })
            // Clear the up-next (keeps the playing track). Only meaningful when
            // more than the current track is queued.
            Button(L("Clear")) { app.confirmClearQueue = true }
                .buttonStyle(.plain).font(.inter(size: 12, weight: .medium))
                .foregroundStyle(app.queueTracks.count > 1 ? DZ.accent : DZ.textSec)
                .disabled(app.queueTracks.count <= 1)
            Button(L("Done")) { app.showQueue = false }
                .glassButton().tint(DZ.accent).controlSize(.small)
        }
        .padding(.horizontal, 16).padding(.vertical, 12)
    }

    private var emptyState: some View {
        VStack(spacing: 10) {
            Image(systemName: "music.note.list").font(.inter(size: 40)).foregroundStyle(DZ.textSec)
            Text(L("Nothing in the queue"))
                .font(.inter(size: 15, weight: .semibold)).foregroundStyle(DZ.textPri)
            Text(L("Play a track and it'll show up here."))
                .font(.inter(size: 12)).foregroundStyle(DZ.textSec)
        }
        .frame(maxWidth: .infinity, maxHeight: .infinity)
    }
}

// QueueRow — one row of the Up-Next editor. The playing row is accented and
// can't be removed; upcoming rows show a remove control on hover and a context
// menu (play, remove, download for offline).
private struct QueueRow: View {
    @EnvironmentObject var app: AppState
    let index: Int
    let track: Track
    let isCurrent: Bool
    @State private var hover = false

    var body: some View {
        HStack(spacing: 10) {
            ZStack {
                if isCurrent {
                    Image(systemName: "waveform").foregroundStyle(DZ.accent)
                        .symbolPlays(app.state == .playing)
                } else if hover {
                    Image(systemName: "play.fill").foregroundStyle(DZ.textPri).font(.inter(size: 11))
                } else {
                    Text("\(index + 1)").foregroundStyle(DZ.textSec)
                        .font(.inter(size: 12))
                }
            }
            .frame(width: 22)
            Artwork(url: track.artworkUrl, size: 34, radius: 4)
            VStack(alignment: .leading, spacing: 1) {
                HStack(spacing: 5) {
                    if track.explicit { ExplicitBadge() }
                    Text(track.name).lineLimit(1)
                        .foregroundStyle(isCurrent ? DZ.accent : DZ.textPri)
                        .fontWeight(isCurrent ? .semibold : .regular)
                    if app.isOffline(track) { OfflineBadge() }
                }
                Text(track.artistLine).font(.inter(.caption)).foregroundStyle(DZ.textSec).lineLimit(1)
            }
            .frame(maxWidth: .infinity, alignment: .leading)
            HeartButton(on: app.isLiked(track)) { app.toggleLike(track) }
                .opacity(app.isLiked(track) || hover ? 1 : 0.35)
            Text(track.durationText).font(.inter(size: 11))
                .foregroundStyle(DZ.textSec)
            // Remove upcoming rows (never the playing one).
            if !isCurrent {
                Button { app.removeFromQueue(at: index) } label: {
                    Image(systemName: "xmark.circle.fill").font(.inter(size: 13))
                        .foregroundStyle(hover ? DZ.textPri : DZ.textSec)
                }
                .buttonStyle(.plain)
                .opacity(hover ? 1 : 0.35)
                .help(L("Remove from queue"))
                .accessibilityLabel(L("Remove from queue"))
            }
        }
        .font(.inter(size: 13))
        .padding(.vertical, 5).padding(.horizontal, 8)
        .background(isCurrent ? DZ.nowTint : (hover ? Color.white.opacity(0.05) : .clear),
                    in: RoundedRectangle(cornerRadius: 8))
        .contentShape(Rectangle())
        .onTapGesture { app.jumpToQueueIndex(index) }
        .accessibilityElement(children: .combine)
        .accessibilityAddTraits(isCurrent ? [.isButton, .isSelected] : .isButton)
        .accessibilityAction { app.jumpToQueueIndex(index) }
        .accessibilityAction(named: Text(L("Remove from queue"))) { if !isCurrent { app.removeFromQueue(at: index) } }
        .onHover { h in withAnimation(.easeOut(duration: 0.12)) { hover = h } }
        .contextMenu {
            Button { app.jumpToQueueIndex(index) } label: { Label(L("Play"), systemImage: "play.fill") }
            if !isCurrent {
                Button(role: .destructive) { app.removeFromQueue(at: index) } label: {
                    Label(L("Remove from queue"), systemImage: "minus.circle")
                }
            }
            Button { app.downloadForOffline(track) } label: {
                Label(L("Keep offline"), systemImage: Symbols.keepOffline)
            }
            .disabled(!app.isPremium)
            .help(app.isPremium ? L("Keep offline") : L("Requires a paid Deezer plan"))
            if !track.isLive && !track.isEpisode {
                Button { app.ban("track", track.id) } label: {
                    Label(L("Don't recommend this track"), systemImage: "hand.thumbsdown")
                }
            }
        }
    }
}

// OfflineBadge — a small glyph marking a track cached for zero-network playback
// (AppState.offlineIDs). Reused by the track list, queue editor and player bar.
struct OfflineBadge: View {
    var body: some View {
        Image(systemName: "arrow.down.circle.fill")
            .font(.inter(size: 10)).foregroundStyle(DZ.accent)
            .help(L("Available offline"))
            .accessibilityLabel(L("Available offline"))
    }
}
