import SwiftUI

/// Apple-Music-style lyrics: large left-aligned lines over the blurred album
/// art, the active synced line highlighted and auto-scrolled to the upper
/// third, tap-to-seek. Failures/empties fall back to a clean "not available"
/// state — never the raw engine error (Deezer's gw returns a debug string for
/// tracks with no lyrics, which must not leak into the UI).
struct LyricsView: View {
    let track: Track
    /// Read by a small child only (ActiveLine): the page redraws when the line changes, not each tick.
    let clock: PlaybackClock
    /// Beside the player, without a bar of its own.
    var embedded = false
    @EnvironmentObject private var player: PlayerController
    @Environment(\.dismiss) private var dismiss

    @State private var isLoading = true
    /// Synced lines with blank separator/noise entries removed, and the plain text: made once
    /// when the lyrics load, not per row per tick.
    @State private var syncedLines: [LyricLine] = []
    @State private var plainText = ""
    /// The plain lines with their Latin spelling, when one of them is in another script.
    @State private var plainRows: [PlainRow] = []
    @State private var note = ""    // why there are none (the engine's sentence), "" for none
    @State private var source = ""
    /// The synced line playing, set by ActiveLine when it changes.
    @State private var activeIndex: Int?

    var body: some View {
        Group {
            if embedded {
                page.clipShape(RoundedRectangle(cornerRadius: 12, style: .continuous))
            } else {
                sheet
            }
        }
        // The page is always dark (the blurred cover under it): its text is drawn for dark.
        .environment(\.colorScheme, .dark)
    }

    private var page: some View {
        VStack(spacing: 0) { content }
            .frame(maxWidth: .infinity, maxHeight: .infinity)
            .background { background }
            .background { ActiveLine(clock: clock, times: syncedLines.map(\.timeMs), active: $activeIndex) }
            .task(id: track.id) { await load() }
    }

    private var sheet: some View {
        NavigationStack {
            // background as a .background (not a ZStack sibling) so the blurred,
            // scaledToFill artwork can't inflate the content's width past the
            // screen — that oversize was making the lyric GeometryReader wrap at
            // a too-wide size, clipping lines off the left in portrait.
            page
                .navigationTitle(track.name)
                .navigationBarTitleDisplayMode(.inline)
                .toolbar {
                    ToolbarItem(placement: .principal) {
                        VStack(spacing: 1) {
                            Text(track.name).font(.inter(.subheadline).weight(.semibold)).lineLimit(1)
                            Text(track.artistLine).font(.inter(.caption2)).foregroundStyle(.secondary).lineLimit(1)
                        }
                    }
                    ToolbarItem(placement: .topBarTrailing) {
                        Button { dismiss() } label: { Image(systemName: "chevron.down").font(.inter(.headline)) }
                    }
                }
        }
    }

    @ViewBuilder private var content: some View {
        if isLoading {
            ProgressView().tint(.white)
        } else if !syncedLines.isEmpty {
            syncedView
        } else if !plainText.isEmpty {
            plainView
        } else {
            ContentUnavailableMessage(
                systemImage: "quote.bubble",
                title: "Lyrics not available",
                message: note.isEmpty ? Engine.text("lyricsNone") : note
            )
        }
        if source == "lrclib" && !(syncedLines.isEmpty && plainText.isEmpty) {
            Text(Engine.text("lyricsSource"))
                .font(.inter(.caption)).foregroundStyle(.secondary)
                .padding(.bottom, 8)
        }
    }

    // MARK: - Synced (Apple Music style, tap-to-seek + auto-scroll)

    private var syncedView: some View {
        // Explicit line width from the actual viewport so long lines wrap in
        // portrait instead of running past the left edge.
        GeometryReader { geo in
            ScrollViewReader { proxy in
                ScrollView(showsIndicators: false) {
                    LazyVStack(alignment: .leading, spacing: 22) {
                        Color.clear.frame(height: 8)
                        let active = activeIndex
                        ForEach(Array(syncedLines.enumerated()), id: \.offset) { index, line in
                            // The line in Latin letters under it, smaller, when it is in another script.
                            VStack(alignment: .leading, spacing: 4) {
                                Text(line.text)
                                    .font(.inter(.title2).weight(.bold))
                                if let latin = line.latin, !latin.isEmpty {
                                    Text(latin)
                                        .font(.inter(.body).weight(.semibold))
                                }
                            }
                                .multilineTextAlignment(.leading)
                                .foregroundStyle(color(for: index, active))
                                .opacity(opacity(for: index, active))
                                .frame(width: max(0, geo.size.width - 52), alignment: .leading)
                                .scaleEffect(index == active ? 1.0 : 0.96, anchor: .leading)
                                .animation(.easeOut(duration: 0.25), value: active)
                                .contentShape(Rectangle())
                                .accessibilityAddTraits(.isButton)
                                .accessibilityAddTraits(index == active ? .isSelected : [])
                                .id(index)
                                .onTapGesture { player.seek(to: line.timeMs) }
                        }
                        Color.clear.frame(height: 240)
                    }
                    .padding(.horizontal, 26)
                    .padding(.top, 12)
                }
                .onChange(of: activeIndex) { _, idx in
                    guard let idx else { return }
                    withAnimation(.easeInOut(duration: 0.35)) {
                        proxy.scrollTo(idx, anchor: UnitPoint(x: 0, y: 0.32))
                    }
                }
            }
        }
    }


    private func color(for index: Int, _ active: Int?) -> Color {
        index == active ? .white : .white.opacity(0.55)
    }
    private func opacity(for index: Int, _ active: Int?) -> Double {
        guard let active else { return 0.55 }
        return index == active ? 1.0 : (index < active ? 0.4 : 0.55)
    }

    // MARK: - Plain fallback

    private var plainView: some View {
        ScrollView(showsIndicators: false) {
            Group {
                if plainRows.isEmpty {
                    Text(plainText)
                        .font(.inter(.title3).weight(.semibold))
                } else {
                    // Line by line, each one in another script followed by its Latin spelling, smaller.
                    VStack(alignment: .leading, spacing: 2) {
                        ForEach(Array(plainRows.enumerated()), id: \.offset) { _, row in
                            Text(row.text.isEmpty ? " " : row.text)
                                .font(.inter(.title3).weight(.semibold))
                            if !row.latin.isEmpty {
                                Text(row.latin)
                                    .font(.inter(.subheadline).weight(.medium))
                                    .foregroundStyle(.white.opacity(0.7))
                            }
                        }
                    }
                }
            }
                .foregroundStyle(.white.opacity(0.85))
                .frame(maxWidth: .infinity, alignment: .leading)
                .padding(.horizontal, 26)
                .padding(.vertical, 24)
        }
    }

    // MARK: - Background (blurred artwork)

    @ViewBuilder private var background: some View {
        if let art = player.artwork {
            Image(uiImage: art)
                .resizable()
                .scaledToFill()
                .blur(radius: 70)
                .overlay(Color.black.opacity(0.55))
                .overlay(.ultraThinMaterial)
                .ignoresSafeArea()
        } else {
            LinearGradient(colors: [.black, Color(red: 0.1, green: 0.02, blue: 0.18)],
                           startPoint: .top, endPoint: .bottom)
                .ignoresSafeArea()
        }
    }

    private func load() async {
        isLoading = true
        syncedLines = []
        plainText = ""
        plainRows = []
        // A failure or a refusal shows the engine's sentence for its kind, never its error text.
        let response = try? await Engine.lyrics(track.id)
        guard !Task.isCancelled else { return }
        note = response.map { $0.kind.isEmpty ? "" : Engine.lyricsNote($0.kind) } ?? Engine.lyricsNote("server")
        source = response?.source ?? ""
        syncedLines = (response?.synced ?? []).filter { !$0.text.trimmingCharacters(in: .whitespaces).isEmpty }
        plainText = (response?.plain ?? "").trimmingCharacters(in: .whitespacesAndNewlines)
        plainRows = Self.rows(response?.plain ?? "", response?.plainLatin ?? [])
        isLoading = false
    }

    /// Each line of plain with its Latin spelling, the blank lines at either end dropped; none when
    /// no line has a spelling.
    static func rows(_ plain: String, _ latin: [String]) -> [PlainRow] {
        guard latin.contains(where: { !$0.isEmpty }) else { return [] }
        var rows = plain.components(separatedBy: "\n").enumerated().map { i, text in
            PlainRow(text: text, latin: i < latin.count ? latin[i] : "")
        }
        while let first = rows.first, first.text.trimmingCharacters(in: .whitespaces).isEmpty { rows.removeFirst() }
        while let last = rows.last, last.text.trimmingCharacters(in: .whitespaces).isEmpty { rows.removeLast() }
        return rows
    }
}

/// One line of plain lyrics and its Latin spelling ("" for a line in Latin letters already).
struct PlainRow {
    let text: String
    let latin: String
}

/// Tiny stand-in for `ContentUnavailableView`, styled for the dark lyrics/player
/// surfaces and reused across the app.
struct ContentUnavailableMessage: View {
    let systemImage: String
    let title: LocalizedStringKey
    let message: String
    var retry: (() -> Void)? = nil

    var body: some View {
        VStack(spacing: 12) {
            Image(systemName: systemImage)
                .font(.inter(size: 40))
                .foregroundStyle(.secondary)
                .accessibilityHidden(true)
            Text(title).font(.inter(.headline))
            Text(message)
                .font(.inter(.subheadline))
                .foregroundStyle(.secondary)
                .multilineTextAlignment(.center)
                .padding(.horizontal, 32)
            if let retry {
                Button("Retry", action: retry)
                    .buttonStyle(.borderedProminent)
                    .tint(Palette.accent)
            }
        }
        .frame(maxWidth: .infinity, maxHeight: .infinity)
    }
}

/// Follows the position and sets the line playing when it changes: the one view of the lyrics page
/// that redraws each tick, and it draws nothing.
private struct ActiveLine: View {
    @ObservedObject var clock: PlaybackClock
    let times: [Int64]
    @Binding var active: Int?

    var body: some View {
        Color.clear.frame(width: 0, height: 0)
            .onChange(of: Self.index(times, clock.positionMs), initial: true) { _, i in active = i }
    }

    /// The last line started, by binary search over the line times.
    static func index(_ times: [Int64], _ pos: Int64) -> Int? {
        var lo = 0, hi = times.count
        while lo < hi {
            let mid = (lo + hi) / 2
            if times[mid] <= pos { lo = mid + 1 } else { hi = mid }
        }
        return lo > 0 ? lo - 1 : nil
    }
}
