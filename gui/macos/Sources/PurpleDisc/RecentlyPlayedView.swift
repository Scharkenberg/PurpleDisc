import SwiftUI
import UniformTypeIdentifiers

// RecentlyPlayedView — the "Recently played" screen reachable from the sidebar: the
// machine-local play history (DZHistoryRecentJSON) with its filter and sort (the engine's
// DZFilterListIDs), and the Stats page (DZStatsJSON) a click away. Rows play on tap by
// track id through the shared AppState playback path.
struct RecentlyPlayedView: View {
    @EnvironmentObject var app: AppState
    @State private var showStats = false
    @State private var query = ""
    @State private var sort = ""
    @State private var shown: [HistoryEntry]?

    var body: some View {
        ScrollView {
            VStack(alignment: .leading, spacing: 0) {
                HStack {
                    Text(showStats ? L("Stats") : L("Recently played"))
                        .font(.pageTitle).foregroundStyle(DZ.textPri)
                    Spacer()
                    Button(Core.text("exportHistory")) {
                        let panel = NSSavePanel()
                        panel.allowedContentTypes = [.commaSeparatedText]
                        panel.nameFieldStringValue = "purpledisc-history.csv"
                        if panel.runModal() == .OK, let u = panel.url { app.exportHistory(to: u) }
                    }
                    Button(showStats ? L("Recently played") : L("Stats")) { showStats.toggle() }
                }
                .padding(.horizontal, 24).padding(.top, 32).padding(.bottom, 18)

                if showStats {
                    StatsPanel()
                } else if app.historyLoading {
                    HStack { Spacer()
                        ProgressView().controlSize(.large).tint(DZ.accent).padding(.top, 48)
                        Spacer() }
                } else if app.historyEntries.isEmpty {
                    emptyState
                } else if let shown, shown.isEmpty, !query.isEmpty {
                    NoMatch(text: query) { query = "" }
                } else {
                    LazyVStack(spacing: 0) {
                        ForEach(Array((shown ?? app.historyEntries).enumerated()), id: \.element.id) { idx, e in
                            HistoryRowView(index: idx, entry: e,
                                           isCurrent: app.current?.id == e.trackId) {
                                app.playHistory(e)
                            }
                            Divider().overlay(DZ.hairline).padding(.leading, 24)
                        }
                    }
                }

                Spacer().frame(height: 96) // clear the floating player bar
            }
        }
        .scrollContentBackground(.hidden)
        .background(DZ.windowBG)
        .modifier(ListArrange(enabled: !showStats, query: $query, sort: $sort, focusRequest: app.listFilterRequest))
        .onAppear { sort = Core.listSort("history") } // as it was left, on any host
        .onChanged(of: sort) { _, new in Core.setListSort("history", new) }
        .task(id: query + "\u{1}" + sort + "\u{1}\(app.historyEntries.count)\u{1}" + (app.historyEntries.first?.trackId ?? "")) { // a refresh filters again
            let (text, by) = (query.trimmingCharacters(in: .whitespaces), sort)
            guard !(text.isEmpty && by.isEmpty) else { shown = nil; return }
            let ids = await Task.detached { Core.filterIds("history", text, by) }.value
            guard !Task.isCancelled else { return } // typed on since: that read shows
            shown = Core.inOrder(app.historyEntries, ids) { $0.trackId }
        }
    }

    private var emptyState: some View {
        VStack(spacing: 8) {
            Image(systemName: "clock.arrow.circlepath")
                .font(.inter(size: 34)).foregroundStyle(DZ.textSec)
            Text(L("No listening history yet"))
                .font(.inter(size: 14)).foregroundStyle(DZ.textSec)
            Text(L("Play something and it'll show up here."))
                .font(.inter(.caption)).foregroundStyle(DZ.textSec)
        }
        .frame(maxWidth: .infinity).padding(.top, 60)
    }
}

// StatsPanel — the listening stats over a period: the time, the top tracks, artists and
// albums, and plays by weekday and hour, read when it opens or the period changes.
private struct StatsPanel: View {
    @EnvironmentObject var app: AppState
    @State private var period = "4w"
    @State private var stats: ListeningStats?
    private static let periods = [("4w", L("Last 4 weeks")), ("6m", L("Last 6 months")), ("year", L("This year")), ("all", L("All time"))]

    var body: some View {
        VStack(alignment: .leading, spacing: 16) {
            RecapEntry()
            Picker("", selection: $period) {
                ForEach(Self.periods, id: \.0) { Text(verbatim: $0.1).tag($0.0) }
            }
            .pickerStyle(.segmented).labelsHidden()
            if let s = stats, s.seconds == 0 {
                Text(L("Play something and your stats show up here.")).foregroundStyle(DZ.textSec)
            } else if let s = stats {
                HStack(spacing: 10) {
                    Image(systemName: "clock.fill").font(.inter(size: 20)).foregroundStyle(DZ.accent)
                    VStack(alignment: .leading, spacing: 1) {
                        Text(totalTimeText(s.seconds)).font(.pageTitle).foregroundStyle(DZ.textPri)
                        Text(L("Listening time")).font(.inter(.caption)).foregroundStyle(DZ.textSec)
                    }
                }
                column(L("Top tracks")) {
                    ForEach(Array(s.tracks.enumerated()), id: \.element.id) { i, t in
                        StatRow(rank: i + 1, title: t.title, sub: t.artist, trailing: Lp("%d plays", t.plays), tappable: !t.trackId.isEmpty) { app.playTrackStat(t) }
                    }
                }
                column(L("Top artists")) {
                    ForEach(Array(s.artists.enumerated()), id: \.element.id) { i, a in
                        StatRow(rank: i + 1, title: a.artist, sub: nil, trailing: Lp("%d plays", a.plays), tappable: false, onTap: {})
                    }
                }
                column(L("Top albums")) {
                    ForEach(Array(s.albums.enumerated()), id: \.element.id) { i, a in
                        StatRow(rank: i + 1, title: a.album, sub: a.artist, trailing: Lp("%d plays", a.plays), tappable: false, onTap: {})
                    }
                }
                column(L("By day of the week")) {
                    bars(s.weekdays, label: { Calendar.current.shortWeekdaySymbols[($0 + 1) % 7] },
                         spoken: { Calendar.current.weekdaySymbols[($0 + 1) % 7] })
                }
                column(L("By hour of the day")) {
                    bars(s.hours, label: { $0 % 6 == 0 ? "\($0)" : "" }, spoken: Self.hourName)
                }
            }
        }
        .padding(.horizontal, 24)
        .task(id: period) {
            let p = period
            let s = await Task.detached { Core.stats(p) }.value
            guard !Task.isCancelled else { return } // a period chosen since: its own read shows
            stats = s
        }
    }

    @ViewBuilder private func column<C: View>(_ title: String, @ViewBuilder _ content: () -> C) -> some View {
        VStack(alignment: .leading, spacing: 6) {
            Text(title).font(.inter(size: 13, weight: .semibold)).foregroundStyle(DZ.textPri)
            content()
        }
        .frame(maxWidth: .infinity, alignment: .leading)
    }

    /// An hour as the app's language says it ("3 PM", "15 h").
    private static func hourName(_ h: Int) -> String {
        guard let d = Calendar.current.date(from: DateComponents(hour: h)) else { return "\(h)" }
        return d.formatted(.dateTime.hour())
    }

    // One bar per count, as tall as its share of the largest, with its label under it; VoiceOver
    // says its full day or hour and the count.
    private func bars(_ counts: [Int], label: @escaping (Int) -> String, spoken: @escaping (Int) -> String) -> some View {
        let most = max(1, counts.max() ?? 0)
        return HStack(alignment: .bottom, spacing: 2) {
            ForEach(Array(counts.enumerated()), id: \.offset) { i, n in
                VStack(spacing: 2) {
                    RoundedRectangle(cornerRadius: 2).fill(DZ.accent).frame(height: 96 * CGFloat(n) / CGFloat(most))
                    Text(label(i)).font(.inter(size: 10)).foregroundStyle(DZ.textSec).lineLimit(1)
                }
                .frame(maxWidth: .infinity, maxHeight: 112, alignment: .bottom)
                .help(Lp("%d plays", n))
                .accessibilityElement(children: .ignore)
                .accessibilityLabel(spoken(i))
                .accessibilityValue(Lp("%d plays", n))
            }
        }
    }

    // The total listening time in the user's locale, e.g. "12h 34m".
    private func totalTimeText(_ seconds: Int64) -> String {
        let f = DateComponentsFormatter()
        f.allowedUnits = [.hour, .minute]
        f.unitsStyle = .abbreviated
        f.zeroFormattingBehavior = .dropAll
        // Under a minute: "0m" in the user's language (the formatter's own unit), not an English "<1m".
        if seconds < 60 { f.zeroFormattingBehavior = .default; f.allowedUnits = [.minute] }
        return f.string(from: TimeInterval(seconds < 60 ? 0 : seconds)) ?? ""
    }
}
// StatRow — a compact top-track / top-artist row: rank, title (+ optional
// subtitle), and a trailing "N plays" count. Top-track rows are tappable to play.
private struct StatRow: View {
    let rank: Int
    let title: String
    let sub: String?
    let trailing: String
    let tappable: Bool
    let onTap: () -> Void
    @State private var hover = false

    var body: some View {
        HStack(spacing: 8) {
            Text("\(rank)").font(.inter(size: 11))
                .foregroundStyle(DZ.textSec).frame(width: 16, alignment: .trailing)
            VStack(alignment: .leading, spacing: 0) {
                Text(title).font(.inter(size: 12, weight: .medium))
                    .foregroundStyle(DZ.textPri).lineLimit(1)
                if let sub, !sub.isEmpty {
                    Text(sub).font(.inter(size: 10)).foregroundStyle(DZ.textSec).lineLimit(1)
                }
            }
            Spacer(minLength: 6)
            Text(trailing).font(.inter(size: 10)).foregroundStyle(DZ.textSec)
                .lineLimit(1).fixedSize()
        }
        .padding(.vertical, 3).padding(.horizontal, 6)
        .background(hover && tappable ? Color.white.opacity(0.05) : .clear,
                    in: RoundedRectangle(cornerRadius: 6))
        .contentShape(Rectangle())
        .onTapGesture { if tappable { onTap() } }
        .accessibilityElement(children: .combine)
        .accessibilityAddTraits(tappable ? .isButton : [])
        .accessibilityAction { if tappable { onTap() } }
        .onHover { h in if tappable { hover = h } }
    }
}

// HistoryRowView — one recently-played entry. Plays on tap; shows a relative
// timestamp ("2h ago") on the right and a waveform when it's the current track.
private struct HistoryRowView: View {
    @EnvironmentObject var app: AppState
    let index: Int
    let entry: HistoryEntry
    let isCurrent: Bool
    let onPlay: () -> Void
    @State private var hover = false

    var body: some View {
        HStack(spacing: 12) {
            ZStack {
                if isCurrent {
                    Image(systemName: "waveform").foregroundStyle(DZ.accent)
                        .symbolPlays(app.state == .playing)
                } else if hover {
                    Image(systemName: "play.fill").foregroundStyle(DZ.textPri)
                } else {
                    Image(systemName: "clock").foregroundStyle(DZ.textSec)
                }
            }
            .frame(width: 28)

            VStack(alignment: .leading, spacing: 1) {
                Text(entry.title).lineLimit(1)
                    .foregroundStyle(isCurrent ? DZ.accent : DZ.textPri)
                    .fontWeight(isCurrent ? .semibold : .regular)
                Text(entry.artist).font(.inter(.caption)).foregroundStyle(DZ.textSec).lineLimit(1)
            }
            .frame(maxWidth: .infinity, alignment: .leading)

            if !entry.isEpisode && !entry.trackId.isEmpty {
                // A station's heart is its favorite: the engine's key for the row's kind says which.
                let on = app.isItemLiked(entry.kind ?? "track", entry.trackId)
                HeartButton(on: on) { app.toggleItem(entry.kind ?? "track", entry.trackId) }
                    .opacity(on || hover ? 1 : 0)
            }
            Text(relativeTime(entry.startedAt))
                .font(.inter(size: 11)).foregroundStyle(DZ.textSec)
                .lineLimit(1).fixedSize()
        }
        .font(.inter(size: 13))
        .padding(.horizontal, 24).padding(.vertical, 8)
        .background(isCurrent ? DZ.nowTint : (hover ? Color.white.opacity(0.05) : .clear))
        .contentShape(Rectangle())
        .onTapGesture(perform: onPlay)
        .accessibilityElement(children: .combine)
        .accessibilityAddTraits(.isButton)
        .accessibilityAction { onPlay() }
        .focusable()
        .onKey(.enter) { onPlay() }
        .onHover { h in withAnimation(.easeOut(duration: 0.12)) { hover = h } }
    }

    // The time since, in the user's locale ("2h ago"); one formatter for every row.
    private static let since: RelativeDateTimeFormatter = {
        let f = RelativeDateTimeFormatter()
        f.unitsStyle = .abbreviated
        return f
    }()
    private func relativeTime(_ unix: Int64) -> String {
        Self.since.localizedString(for: Date(timeIntervalSince1970: TimeInterval(unix)), relativeTo: Date())
    }
}
