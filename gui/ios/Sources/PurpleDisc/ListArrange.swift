import SwiftUI

/// How a track list can be ordered, in the engine's order (its sort keys).
enum TrackSort: String, CaseIterable, Identifiable {
    case list = "", title, artist, album, added, length
    var id: String { rawValue }
    var label: LocalizedStringKey {
        switch self {
        case .list: "Default order"
        case .title: "Title A–Z"
        case .artist: "Artist A–Z"
        case .album: "Album A–Z"
        case .added: "Recently added"
        case .length: "Length"
        }
    }
}

/// A list's search field and sort menu. The engine filters and sorts the list as it last fetched
/// it (title, artist or album, ignoring case and accents); `shown` is nil while the list shows as
/// it came. Rows play in the order shown.
struct ListArrange<Row: Sendable>: ViewModifier {
    /// The engine's key of the list: its sort is kept across runs under it.
    let list: String
    let filter: @Sendable (String, String) async -> [Row]
    @Binding var shown: [Row]?
    /// The rows as the view holds them, in short (their count and first id): an unlike or a
    /// refresh filters again.
    var rowsKey = ""
    @State private var query = ""
    @State private var sort = TrackSort.list

    func body(content: Content) -> some View {
        content
            .searchable(text: $query, prompt: Text("Search in this list"))
            .toolbar {
                ToolbarItem(placement: .topBarTrailing) {
                    Menu {
                        Picker("Sort", selection: $sort) {
                            ForEach(TrackSort.allCases) { Text($0.label).tag($0) }
                        }
                    } label: {
                        Label("Sort", systemImage: "arrow.up.arrow.down")
                    }
                }
            }
            .onAppear { sort = TrackSort(rawValue: Engine.listSort(list)) ?? .list }
            .onChange(of: sort) { _, s in Engine.setListSort(list, s.rawValue) }
            .task(id: query + "\u{1}" + sort.rawValue + "\u{1}" + rowsKey) {
                let text = query.trimmingCharacters(in: .whitespaces)
                let rows = text.isEmpty && sort == .list ? nil : (await filter(text, sort.rawValue))
                guard !Task.isCancelled else { return } // typed on since: that read shows
                shown = rows
            }
            // A filter that kept nothing: what was typed, and a way back to the whole list.
            .overlay {
                if let shown, shown.isEmpty, !query.isEmpty {
                    ContentUnavailableView {
                        Text("Nothing matches \"\(query)\".")
                    } actions: {
                        Button("Clear") { query = "" }
                    }
                }
            }
    }
}

extension View {
    /// A track list's filter and sort; `list` is the engine's key ("liked", "playlist:<id>", ...),
    /// `rows` the list as the view holds it.
    func arranged(_ list: String, rows: [Track], shown: Binding<[Track]?>) -> some View {
        modifier(ListArrange(list: list, filter: { text, sort in await Engine.filterRows(list, text, sort, rows) { t in t.id } }, shown: shown,
                             rowsKey: "\(rows.count)\u{1}\(rows.first?.id ?? "")"))
    }
}