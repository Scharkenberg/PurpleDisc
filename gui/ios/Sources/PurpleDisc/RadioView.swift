import SwiftUI

/// Live radio: the favorite stations (kept on this device) first, then Deezer's rows of stations
/// for the account's country. A row plays its station, the stations of its section becoming the
/// queue so Next and Previous step through them; the heart makes it a favorite.
struct RadioView: View {
    @EnvironmentObject private var player: PlayerController
    @EnvironmentObject private var library: LibraryStore
    @State private var page: RadioPage?
    @State private var failed = false

    var body: some View {
        Group {
            if let page, !(page.favorites.isEmpty && page.sections.isEmpty) {
                List {
                    section(String(localized: "Favorite stations"), page.favorites)
                    ForEach(Array(page.sections.enumerated()), id: \.offset) { _, s in
                        section(s.title, s.stations)
                    }
                }
                .listStyle(.plain)
            } else if page != nil {
                ContentUnavailableMessage(systemImage: "antenna.radiowaves.left.and.right", title: "Live radio",
                                          message: String(localized: "No stations here right now."))
            } else if failed {
                ContentUnavailableMessage(systemImage: "wifi.slash", title: "Live radio",
                                          message: String(localized: "No stations here right now."),
                                          retry: { Task { await load() } })
            } else {
                ProgressView().frame(maxWidth: .infinity, maxHeight: .infinity)
            }
        }
        .navigationTitle("Live radio")
        .task { await load() }
        // A favorite added or removed: the favorites row is read again.
        // (the keys are filtered when they change, not at every render)
        .onChange(of: library.favoriteKeys) { old, new in
            let stations = { (keys: Set<String>) in keys.filter { $0.hasPrefix("livestream:") } }
            if stations(old) != stations(new) { Task { await load() } }
        }
    }

    @ViewBuilder private func section(_ title: String, _ stations: [Station]) -> some View {
        if !stations.isEmpty {
            Section(title) {
                ForEach(stations) { s in
                    StationRow(station: s) { player.playStation(s, in: stations) }
                }
            }
        }
    }

    private func load() async {
        do {
            page = try await Engine.radio()
            failed = false
        } catch {
            failed = page == nil
        }
    }
}

/// A station: its logo, name and country (or why it does not play), its heart and menu.
struct StationRow: View {
    let station: Station
    let onPlay: () -> Void
    @EnvironmentObject private var library: LibraryStore

    var body: some View {
        HStack {
            Button(action: onPlay) {
                HStack {
                    RemoteArtwork(url: station.picture ?? "", cornerRadius: 6)
                        .frame(width: 44, height: 44)
                    VStack(alignment: .leading) {
                        Text(station.name).lineLimit(1)
                        Text(station.canPlay ? (station.country ?? "") : String(localized: "This station can't be played."))
                            .font(.inter(.caption)).foregroundStyle(.secondary).lineLimit(1)
                    }
                    Spacer(minLength: 0)
                }
                .contentShape(Rectangle())
            }
            .buttonStyle(.plain)
            .disabled(!station.canPlay)
            Button { library.toggleFavorite("livestream", station.id) } label: {
                Image(systemName: library.isFavorite("livestream", station.id) ? "heart.fill" : "heart")
                    .foregroundStyle(Palette.accent)
            }
            .buttonStyle(.plain)
            .accessibilityLabel(library.isFavorite("livestream", station.id)
                                ? String(localized: "Remove from favorites") : String(localized: "Add to favorites"))
        }
        .itemMenu("livestream", station.id, station.name)
    }
}
