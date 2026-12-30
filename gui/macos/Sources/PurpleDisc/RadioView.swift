import SwiftUI

// RadioView — live radio: the favorite stations (kept on this device) first, then Deezer's rows
// of stations for the account's country. A card plays its station, the row becoming the queue
// so Next and Previous step through it; its heart makes it a favorite.
struct RadioView: View {
    @EnvironmentObject var app: AppState

    var body: some View {
        Group {
            if app.radioLoading {
                ProgressView().controlSize(.large).tint(DZ.accent)
                    .frame(maxWidth: .infinity, maxHeight: .infinity)
            } else if let page = app.radioPage, !(page.favorites.isEmpty && page.sections.isEmpty) {
                ScrollView {
                    VStack(alignment: .leading, spacing: 28) {
                        Text(L("Live radio")).font(.inter(size: 28, weight: .bold)).foregroundStyle(DZ.textPri)
                        row(L("Favorite stations"), page.favorites)
                        ForEach(Array(page.sections.enumerated()), id: \.offset) { _, s in
                            row(s.title, s.stations)
                        }
                    }
                    .padding(.horizontal, 24).padding(.top, 18).padding(.bottom, 96)
                }
                .scrollContentBackground(.hidden)
            } else {
                VStack(spacing: 8) {
                    Image(systemName: "antenna.radiowaves.left.and.right").font(.inter(size: 32)).foregroundStyle(DZ.textSec)
                    Text(L("No stations here right now.")).font(.inter(size: 14)).foregroundStyle(DZ.textSec)
                }
                .frame(maxWidth: .infinity, maxHeight: .infinity)
            }
        }
        .background(DZ.windowBG)
        // A favorite added or removed: the favorites row is read again.
        // (the keys are filtered when they change, not at every render)
        .onChanged(of: app.favoriteKeys) { old, new in
            let stations = { (keys: Set<String>) in keys.filter { $0.hasPrefix("livestream:") } }
            if stations(old) != stations(new) { app.loadRadio() }
        }
    }

    @ViewBuilder private func row(_ title: String, _ stations: [Station]) -> some View {
        if !stations.isEmpty {
            VStack(alignment: .leading, spacing: 10) {
                Text(title).font(.sectionTitle).foregroundStyle(DZ.textPri)
                ScrollView(.horizontal, showsIndicators: false) {
                    LazyHStack(alignment: .top, spacing: 18) {
                        ForEach(stations) { s in
                            StationCard(station: s) { app.playStation(s, in: stations) }
                        }
                    }
                }
            }
        }
    }
}

private struct StationCard: View {
    @EnvironmentObject var app: AppState
    let station: Station
    let onPlay: () -> Void

    var body: some View {
        Button(action: onPlay) {
            VStack(alignment: .leading, spacing: 8) {
                Artwork(url: station.picture ?? "", size: 150, radius: 8).shadow(radius: 6, y: 4)
                HStack(spacing: 6) {
                    VStack(alignment: .leading, spacing: 2) {
                        Text(station.name).font(.inter(size: 13, weight: .medium))
                            .foregroundStyle(DZ.textPri).lineLimit(1)
                        Text(station.canPlay ? (station.country ?? "") : L("This station can't be played."))
                            .font(.inter(.caption)).foregroundStyle(DZ.textSec).lineLimit(1)
                    }
                    Spacer(minLength: 0)
                    HeartButton(on: app.isFavorite("livestream", station.id)) { app.toggleFavorite("livestream", station.id) }
                }
            }
            .frame(width: 150)
        }
        .buttonStyle(.plain)
        .contextMenu {
            Button(action: onPlay) { Label(L("Play station"), systemImage: "play.fill") }
                .disabled(!station.canPlay)
            ItemMenu(kind: "livestream", id: station.id, name: station.name, artworkUrl: station.picture ?? "")
        }
    }
}
