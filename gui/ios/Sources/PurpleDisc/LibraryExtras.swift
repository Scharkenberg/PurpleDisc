import SwiftUI

/// A named list's search field and sort (its own order or by name), the sort kept by the engine
/// across runs under `list` ("albums", "artists"). `shown` is nil while the list shows as it came.
private struct NamedArrange<Row: Sendable>: ViewModifier {
    let list: String
    let rows: [Row]
    let name: (Row) -> String
    @Binding var shown: [Row]?
    @State private var query = ""
    @State private var byName = false

    func body(content: Content) -> some View {
        content
            .searchable(text: $query, prompt: Text("Search in this list"))
            .toolbar {
                ToolbarItem(placement: .topBarTrailing) {
                    Menu {
                        Picker("Sort", selection: $byName) {
                            Text("Default order").tag(false)
                            Text("Title A–Z").tag(true)
                        }
                    } label: {
                        Label("Sort", systemImage: "arrow.up.arrow.down")
                    }
                }
            }
            .onAppear { byName = Engine.listSort(list) == "title" }
            .onChange(of: byName) { _, on in Engine.setListSort(list, on ? "title" : "") }
            .task(id: "\(query)\u{1}\(byName)\u{1}\(rows.count)") {
                let text = query.trimmingCharacters(in: .whitespaces)
                var out: [Row]? = nil
                if !text.isEmpty {
                    let names = rows.map(name)
                    let keep = await Engine.filterTexts(text, names)
                    guard !Task.isCancelled else { return }
                    out = keep.filter { rows.indices.contains($0) }.map { rows[$0] }
                }
                if byName { out = (out ?? rows).sorted { name($0).localizedStandardCompare(name($1)) == .orderedAscending } }
                shown = out
            }
    }
}

extension View {
    fileprivate func arrangedByName<Row: Sendable>(_ list: String, rows: [Row], name: @escaping (Row) -> String, shown: Binding<[Row]?>) -> some View {
        modifier(NamedArrange(list: list, rows: rows, name: name, shown: shown))
    }
}

/// The account's favorite albums, newest first.
struct FavoriteAlbumsView: View {
    @State private var albums: [Album]?
    @State private var shown: [Album]?
    @State private var failed = false

    var body: some View {
        Group {
            if let albums, albums.isEmpty {
                ContentUnavailableMessage(systemImage: "square.stack", title: "Albums", message: String(localized: "Albums you add to your favorites show up here."))
            } else if let albums {
                List(shown ?? albums) { album in
                    NavigationLink { AlbumDetailView(album: album) } label: {
                        HStack {
                            RemoteArtwork(url: album.artworkUrl, cornerRadius: 6).frame(width: 44, height: 44)
                            VStack(alignment: .leading) {
                                Text(album.name)
                                Text(album.artistLine).font(.inter(.caption)).foregroundStyle(.secondary)
                            }
                        }
                    }
                    .itemMenu("album", album.id, album.name)
                }
                .listStyle(.plain)
            } else if failed {
                ContentUnavailableMessage(systemImage: "wifi.slash", title: "Albums", message: String(localized: "Try again later."), retry: { Task { await load() } })
            } else {
                ProgressView()
            }
        }
        .arrangedByName("albums", rows: albums ?? [], name: { $0.name }, shown: $shown)
        .navigationTitle("Albums")
        .task { if albums == nil { await load() } }
        .refreshable { await load() }
    }

    private func load() async {
        if let r = await Engine.library("album") { albums = r.albums ?? []; failed = false } else { failed = albums == nil }
    }
}

/// The account's favorite artists, newest first.
struct FavoriteArtistsView: View {
    @State private var artists: [ArtistInfo]?
    @State private var shown: [ArtistInfo]?
    @State private var failed = false

    var body: some View {
        Group {
            if let artists, artists.isEmpty {
                ContentUnavailableMessage(systemImage: "music.mic", title: "Artists", message: String(localized: "Artists you add to your favorites show up here."))
            } else if let artists {
                List(shown ?? artists) { artist in
                    NavigationLink { ArtistView(artistID: artist.id, artistName: artist.name) } label: {
                        HStack {
                            RemoteArtwork(url: artist.artworkUrl, cornerRadius: 22).frame(width: 44, height: 44).clipShape(Circle())
                            Text(artist.name)
                        }
                    }
                    .itemMenu("artist", artist.id, artist.name)
                }
                .listStyle(.plain)
            } else if failed {
                ContentUnavailableMessage(systemImage: "wifi.slash", title: "Artists", message: String(localized: "Try again later."), retry: { Task { await load() } })
            } else {
                ProgressView()
            }
        }
        .arrangedByName("artists", rows: artists ?? [], name: { $0.name }, shown: $shown)
        .navigationTitle("Artists")
        .task { if artists == nil { await load() } }
        .refreshable { await load() }
    }

    private func load() async {
        if let r = await Engine.library("artist") { artists = r.artists ?? []; failed = false } else { failed = artists == nil }
    }
}

/// What is kept offline: the pinned albums and playlists and the single tracks, each with how much
/// of it is fetched; a pin opens its tracks, which play offline. Offline mode's switch is in Settings.
struct OfflineView: View {
    @EnvironmentObject private var downloads: DownloadStore
    @State private var pins: [OfflineCollection]?
    @State private var jobs: [OfflineJob] = []

    var body: some View {
        Group {
            if let pins, pins.isEmpty {
                ContentUnavailableMessage(systemImage: "arrow.down.circle", title: "Offline",
                                          message: String(localized: "Albums, playlists and tracks you make available offline appear here."))
            } else if let pins {
                List {
                    ForEach(pins, id: \.key) { pin in
                        NavigationLink { OfflineTracksView(pin: pin) } label: { row(pin) }
                            .swipeActions {
                                Button(role: .destructive) {
                                    downloads.removeOffline(pin.kind, id: pin.id)
                                    self.pins?.removeAll { $0.key == pin.key }
                                } label: { Label("Remove from offline", systemImage: "trash") }
                            }
                    }
                }
                .listStyle(.plain)
            } else {
                ProgressView()
            }
        }
        .navigationTitle("Offline")
        .task(id: downloads.offlineTrackIDs.count) {
            async let p = Engine.offlineCollections()
            async let j = Engine.offlineProgress()
            let (np, nj) = await (p, j)
            pins = np ?? pins ?? []
            jobs = nj
        }
        .refreshable {
            pins = await Engine.offlineCollections() ?? pins
            jobs = await Engine.offlineProgress()
        }
    }

    private func row(_ pin: OfflineCollection) -> some View {
        let total = pin.trackCount ?? 0, fetched = pin.fetched ?? 0
        let job = jobs.first { $0.kind == pin.kind && $0.id == pin.id }
        return HStack(spacing: 12) {
            if pin.kind == "track" {
                Image(systemName: "music.note").frame(width: 44, height: 44)
                    .background(Palette.accent.opacity(0.15), in: RoundedRectangle(cornerRadius: 6))
            } else {
                RemoteArtwork(url: pin.cover ?? "", cornerRadius: 6).frame(width: 44, height: 44)
            }
            VStack(alignment: .leading, spacing: 2) {
                Text(verbatim: pin.kind == "track" ? String(localized: "Tracks") : (pin.title ?? ""))
                if let e = job?.error, !e.isEmpty {
                    Text(verbatim: e).font(.inter(.caption)).foregroundStyle(.red)
                } else if total > 0 && fetched < total {
                    ProgressView(value: Double(fetched), total: Double(total)).tint(Palette.accent)
                    Text("\(String(fetched)) of \(String(total))").font(.inter(.caption2)).foregroundStyle(.secondary)
                } else if total > 0 {
                    Text("\(total) songs").font(.inter(.caption)).foregroundStyle(.secondary)
                }
                if let bytes = pin.bytes, bytes > 0, job?.error?.isEmpty != false {
                    Text(verbatim: ByteCountFormatter.string(fromByteCount: bytes, countStyle: .file))
                        .font(.inter(.caption2)).foregroundStyle(.secondary)
                }
            }
        }
        .accessibilityElement(children: .combine)
    }
}

/// A pin's tracks as kept offline; they play from the device.
private struct OfflineTracksView: View {
    let pin: OfflineCollection
    @State private var tracks: [Track]?

    var body: some View {
        Group {
            if let tracks, !tracks.isEmpty {
                List(Array(tracks.enumerated()), id: \.offset) { _, t in TrackRow(track: t, tracks: tracks) }
                    .listStyle(.plain)
            } else if tracks != nil {
                ContentUnavailableMessage(systemImage: "arrow.down.circle", title: "Offline", message: String(localized: "Try again later."))
            } else {
                ProgressView()
            }
        }
        .navigationTitle(pin.kind == "track" ? String(localized: "Tracks") : (pin.title ?? ""))
        .task { tracks = await Engine.offlineTracks(pin.kind, pin.id) ?? [] }
    }
}

/// A track's details, as the other apps' Track page lists them.
struct TrackDetailsView: View {
    let trackID: String
    @State private var info: TrackInfo?
    @State private var loaded = false
    @Environment(\.dismiss) private var dismiss

    var body: some View {
        NavigationStack {
            Group {
                if let i = info {
                    List {
                        line("Artists", (i.artists ?? []).map(\.name).joined(separator: ", "))
                        line("Album", i.album?.title ?? "")
                        line("Released", i.releaseDate ?? i.album?.releaseDate ?? "")
                        line("Track", (i.trackNumber ?? 0) > 0 ? String(i.trackNumber!) : "")
                        line("Length", (i.durationMs ?? 0) > 0 ? Track.timeText(i.durationMs!) : "")
                        if let bpm = i.bpm, bpm > 0 { LabeledContent { Text(verbatim: String(format: "%.0f", bpm)) } label: { Text(verbatim: "BPM") } }
                        if let isrc = i.isrc, !isrc.isEmpty { LabeledContent { Text(verbatim: isrc).textSelection(.enabled) } label: { Text(verbatim: "ISRC") } }
                        line("Copyright", i.copyright ?? "")
                        // The engine's lines: the loudness and what ReplayGain does to it, the player's volume.
                        ForEach([i.loudnessLine, i.volumeLine].compactMap { $0 }.filter { !$0.isEmpty }, id: \.self) { l in
                            Text(verbatim: l)
                        }
                        if let credits = i.contributors, !credits.isEmpty {
                            Section("Credits") {
                                ForEach(credits, id: \.self) { c in
                                    LabeledContent {
                                        Text(verbatim: c.names.joined(separator: ", ")).multilineTextAlignment(.trailing)
                                    } label: {
                                        Text(c.roleKey == "author" ? "Author" : c.roleKey == "composer" ? "Composer" : "Other contributors")
                                    }
                                }
                            }
                        }
                    }
                } else if loaded {
                    ContentUnavailableMessage(systemImage: "info.circle", title: "Track details", message: String(localized: "Try again later."))
                } else {
                    ProgressView()
                }
            }
            .navigationTitle(info?.title ?? String(localized: "Track details"))
            .navigationBarTitleDisplayMode(.inline)
            .toolbar { ToolbarItem(placement: .confirmationAction) { Button("Done") { dismiss() } } }
        }
        .presentationDetents([.medium, .large])
        .task {
            info = await Engine.trackInfo(trackID)
            loaded = true
        }
    }

    @ViewBuilder private func line(_ label: LocalizedStringKey, _ value: String) -> some View {
        if !value.isEmpty {
            LabeledContent { Text(verbatim: value).multilineTextAlignment(.trailing) } label: { Text(label) }
        }
    }
}
