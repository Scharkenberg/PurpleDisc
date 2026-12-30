import SwiftUI
import UniformTypeIdentifiers

/// Recently played tracks, with a filter and a sort (the engine's), and the way to the stats.
/// The history log is machine-local (it never leaves the device); rows play by track id.
struct HistoryView: View {
    @EnvironmentObject private var player: PlayerController

    @State private var recent: [HistoryEntry] = []
    @State private var shown: [HistoryEntry]?
    @State private var isLoading = true
    @State private var exportCSV: CSVFile?

    private static let relative: RelativeDateTimeFormatter = {
        let f = RelativeDateTimeFormatter()
        f.unitsStyle = .abbreviated
        return f
    }()

    var body: some View {
        Group {
            if isLoading && recent.isEmpty {
                ProgressView()
            } else if recent.isEmpty {
                ContentUnavailableMessage(
                    systemImage: "clock.arrow.circlepath", title: "Nothing here yet",
                    message: String(localized: "Tracks you play will show up here.")
                )
            } else {
                List {
                    ForEach(shown ?? recent) { entry in
                        Button {
                            replay(entry, in: shown ?? recent)
                        } label: {
                            recentRow(entry)
                        }
                        .buttonStyle(.plain)
                    }
                }
                .listStyle(.plain)
            }
        }
        .modifier(ListArrange(list: "history", filter: { [recent] text, sort in await Engine.filterRows("history", text, sort, recent) { e in e.trackId } }, shown: $shown,
                                  rowsKey: "\(recent.count)\u{1}\(recent.first?.trackId ?? "")"))
        .toolbar {
            ToolbarItem(placement: .topBarTrailing) {
                NavigationLink { StatsView() } label: { Label("Stats", systemImage: "chart.bar") }
            }
            ToolbarItem(placement: .topBarTrailing) {
                Button {
                    Task { exportCSV = CSVFile(text: await Engine.historyCSV()) }
                } label: {
                    Label(Engine.text("exportHistory"), systemImage: "square.and.arrow.up")
                }
            }
        }
        // The whole history as a CSV file, saved where the user picks.
        .fileExporter(isPresented: Binding(get: { exportCSV != nil }, set: { if !$0 { exportCSV = nil } }),
                      document: exportCSV, contentType: .commaSeparatedText, defaultFilename: "purpledisc-history") { _ in }
        .navigationTitle("Recently played")
        .navigationBarTitleDisplayMode(.inline)
        .task { await load() }
        .refreshable { await load() }
    }

    /// Replay a history row: an episode routes to the podcast player; a song or a station
    /// starts a queue of the shown ones (episodes left out) at the tapped one, each as its kind.
    private func replay(_ entry: HistoryEntry, in rows: [HistoryEntry]) {
        if entry.isEpisode {
            player.playEpisode(entry.asEpisode)
        } else {
            let entries = rows.filter { !$0.isEpisode }
            let start = entries.firstIndex(of: entry) ?? 0
            player.playQueue(entries.map(\.asTrack), startAt: start)
        }
    }

    private func recentRow(_ entry: HistoryEntry) -> some View {
        HStack(spacing: 12) {
            VStack(alignment: .leading, spacing: 2) {
                Text(entry.title)
                    .font(.inter(.body))
                    .lineLimit(1)
                    .foregroundStyle(player.current?.id == entry.trackId ? Palette.accent : .primary)
                Text(entry.artist)
                    .font(.inter(.caption))
                    .foregroundStyle(.secondary)
                    .lineLimit(1)
            }
            Spacer()
            Text(Self.relative.localizedString(for: Date(timeIntervalSince1970: TimeInterval(entry.startedAt)), relativeTo: Date()))
                .font(.inter(.caption))
                .foregroundStyle(.secondary)
        }
        .contentShape(Rectangle())
    }

    private func load() async {
        isLoading = recent.isEmpty
        recent = await Engine.historyRecent(50)
        isLoading = false
    }
}

/// A CSV file's text, for the save sheet (fileExporter).
struct CSVFile: FileDocument {
    static var readableContentTypes: [UTType] { [.commaSeparatedText] }
    var text: String
    init(text: String) { self.text = text }
    init(configuration: ReadConfiguration) throws {
        text = String(decoding: configuration.file.regularFileContents ?? Data(), as: UTF8.self)
    }
    func fileWrapper(configuration: WriteConfiguration) throws -> FileWrapper {
        FileWrapper(regularFileWithContents: Data(text.utf8))
    }
}
