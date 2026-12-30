import SwiftUI

/// The listening stats over a period: the time, the top tracks, artists and albums, and plays
/// by weekday and hour (the engine's, read when the page opens or the period changes).
struct StatsView: View {
    @EnvironmentObject private var player: PlayerController
    @State private var period = "4w"
    @State private var stats = ListeningStats.empty
    private static let periods: [(String, LocalizedStringKey)] = [("4w", "Last 4 weeks"), ("6m", "Last 6 months"), ("year", "This year"), ("all", "All time")]

    var body: some View {
        List {
            RecapEntry()
            Picker("Period", selection: $period) {
                ForEach(Self.periods, id: \.0) { Text($0.1).tag($0.0) }
            }
            .pickerStyle(.segmented)
            if stats.seconds == 0 {
                Text("Play something and your stats show up here.").foregroundStyle(.secondary)
            } else {
                Section {
                    LabeledContent("Listening time", value: Duration.seconds(stats.seconds).formatted(.units(allowed: [.hours, .minutes], width: .abbreviated)))
                }
                if !stats.tracks.isEmpty {
                    Section("Top tracks") {
                        ForEach(stats.tracks) { s in
                            Button { player.play(s.asTrack) } label: {
                                LabeledContent(s.title, value: String(localized: "\(s.plays) plays"))
                            }
                            .buttonStyle(.plain)
                        }
                    }
                }
                if !stats.artists.isEmpty {
                    Section("Top artists") {
                        ForEach(stats.artists) { a in LabeledContent(a.artist, value: String(localized: "\(a.plays) plays")) }
                    }
                }
                if !stats.albums.isEmpty {
                    Section("Top albums") {
                        ForEach(stats.albums) { a in
                            if let id = a.albumId, !id.isEmpty {
                                NavigationLink { AlbumDetailView(album: Album(id: id, name: a.album, artworkUrl: a.artworkUrl ?? "")) } label: {
                                    LabeledContent(a.album, value: a.artist)
                                }
                            } else {
                                LabeledContent(a.album, value: a.artist)
                            }
                        }
                    }
                }
                Section("By day of the week") {
                    Bars(counts: stats.weekdays, label: { Calendar.current.shortWeekdaySymbols[($0 + 1) % 7] },
                         spoken: { Calendar.current.weekdaySymbols[($0 + 1) % 7] })
                }
                Section("By hour of the day") {
                    Bars(counts: stats.hours, label: { $0 % 6 == 0 ? "\($0)" : "" }, spoken: Self.hourName)
                }
            }
        }
        .navigationTitle("Stats")
        .task(id: period) {
            let p = period
            let s = await Engine.stats(p)
            guard !Task.isCancelled, p == period else { return } // another period chosen meanwhile
            stats = s
        }
    }

    /// An hour as the app's language says it ("3 PM", "15 h").
    private static func hourName(_ h: Int) -> String {
        guard let d = Calendar.current.date(from: DateComponents(hour: h)) else { return "\(h)" }
        return d.formatted(.dateTime.hour())
    }
}

/// One bar per count, as tall as its share of the largest, with its label under it.
private struct Bars: View {
    let counts: [Int]
    let label: (Int) -> String
    /// What VoiceOver says for a bar: its full day or hour (the label may be short or empty).
    let spoken: (Int) -> String

    var body: some View {
        let most = max(1, counts.max() ?? 0)
        HStack(alignment: .bottom, spacing: 2) {
            ForEach(Array(counts.enumerated()), id: \.offset) { i, n in
                VStack(spacing: 2) {
                    RoundedRectangle(cornerRadius: 2)
                        .fill(Palette.accent)
                        .frame(height: 96 * CGFloat(n) / CGFloat(most))
                    Text(label(i)).font(.inter(.caption2)).lineLimit(1)
                }
                .frame(maxWidth: .infinity, maxHeight: 112, alignment: .bottom)
                .accessibilityElement(children: .ignore)
                .accessibilityLabel(Text(verbatim: spoken(i)))
                .accessibilityValue(Text("\(n) plays"))
            }
        }
    }
}
