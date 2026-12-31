import AppKit
import SwiftUI

// The account's favorite albums and artists, offline music, Home's pins and recently played,
// search history, track details, an own playlist's details, the playing-elsewhere bar, the offline
// banner and the settings that go with them.

/// The favorite albums or artists (kind "album", "artist"), newest first, with a filter (Cmd+F)
/// and a sort the engine keeps ("albums", "artists").
struct FavoriteListView: View {
    @EnvironmentObject var app: AppState
    let kind: String
    @State private var albums: [Album] = []
    @State private var artists: [ArtistInfo] = []
    @State private var loaded = false
    @State private var failed = false
    @State private var query = ""
    @State private var byName = false
    @State private var keep: [Int]?
    private let cols = [GridItem(.adaptive(minimum: 170, maximum: 200), spacing: 20)]

    private var list: String { kind == "album" ? "albums" : "artists" }
    private var names: [String] { kind == "album" ? albums.map(\.name) : artists.map(\.name) }

    /// The rows to show, as places in the list: filtered, then by name when chosen.
    private var shown: [Int] {
        var idx = keep ?? Array(names.indices)
        if byName { idx.sort { names[$0].localizedStandardCompare(names[$1]) == .orderedAscending } }
        return idx
    }

    var body: some View {
        ScrollView {
            Text(kind == "album" ? L("Albums") : L("Artists")).font(.pageTitle).foregroundStyle(DZ.textPri)
                .frame(maxWidth: .infinity, alignment: .leading)
                .padding(.horizontal, 24).padding(.top, 20)
            if loaded && names.isEmpty {
                Text(failed ? L("Try again later.") : kind == "album" ? L("Albums you add to your favorites show up here.")
                     : L("Artists you add to your favorites show up here."))
                    .foregroundStyle(DZ.textSec).padding(.top, 40)
            } else if !query.isEmpty && shown.isEmpty {
                NoMatch(text: query) { query = "" }
            }
            LazyVGrid(columns: cols, spacing: 24) {
                ForEach(shown, id: \.self) { i in
                    if kind == "album", albums.indices.contains(i) {
                        let a = albums[i]
                        tile(a.name, a.artistLine, a.artworkUrl, round: false) { app.openAlbum(a) }
                            .contextMenu { ItemMenu(kind: "album", id: a.id, name: a.name, artworkUrl: a.artworkUrl) }
                    } else if artists.indices.contains(i) {
                        let a = artists[i]
                        tile(a.name, "", a.artworkUrl, round: true) { app.openArtist(a.id) }
                            .contextMenu { ItemMenu(kind: "artist", id: a.id, name: a.name) }
                    }
                }
            }
            .padding(.horizontal, 24).padding(.top, 8).padding(.bottom, 96)
        }
        .scrollContentBackground(.hidden)
        .background(DZ.windowBG)
        .searchable(text: $query, placement: .toolbar, prompt: L("Search in this list"))
        .searchFocus(on: app.listFilterRequest)
        .toolbar {
            Picker(L("Sort"), selection: $byName) {
                Text(L("Default order")).tag(false)
                Text(L("Title A–Z")).tag(true)
            }
        }
        .onAppear { byName = Core.listSort(list) == "title" }
        .onChanged(of: byName) { _, new in Core.setListSort(list, new ? "title" : "") }
        .task(id: kind) { await load() }
        .task(id: query + "\u{1}\(names.count)") {
            let q = query.trimmingCharacters(in: .whitespaces), all = names
            guard !q.isEmpty else { keep = nil; return }
            let k = await Task.detached { Core.filterTexts(q, all) }.value
            guard !Task.isCancelled else { return }
            keep = k
        }
    }

    private func load() async {
        let k = kind
        let r = await Task.detached { Core.library(k) }.value
        if let r { albums = r.albums ?? []; artists = r.artists ?? []; failed = false } else { failed = names.isEmpty }
        loaded = true
    }

    private func tile(_ title: String, _ subtitle: String, _ url: String, round: Bool, open: @escaping () -> Void) -> some View {
        Button(action: open) {
            VStack(alignment: round ? .center : .leading, spacing: 8) {
                Artwork(url: url, size: 170, radius: round ? 85 : 8)
                Text(title).font(.inter(size: 13, weight: .medium)).foregroundStyle(DZ.textPri).lineLimit(1)
                if !subtitle.isEmpty { Text(subtitle).font(.inter(.caption)).foregroundStyle(DZ.textSec).lineLimit(1) }
            }
        }
        .buttonStyle(.plain)
    }
}

/// What is kept offline: the pinned albums and playlists and the single tracks, each with how much
/// is fetched; a pin opens its tracks, which play offline.
struct OfflineView: View {
    @EnvironmentObject var app: AppState
    @State private var pins: [OfflineCollection]?
    @State private var jobs: [OfflineJob] = []

    var body: some View {
        ScrollView {
            Text(L("Offline")).font(.pageTitle).foregroundStyle(DZ.textPri)
                .frame(maxWidth: .infinity, alignment: .leading)
                .padding(.horizontal, 24).padding(.top, 20)
            if let pins, pins.isEmpty {
                Text(L("Albums, playlists and tracks you make available offline appear here."))
                    .foregroundStyle(DZ.textSec).padding(.top, 40)
            }
            LazyVStack(spacing: 0) {
                ForEach(pins ?? []) { pin in
                    row(pin)
                    Divider().overlay(DZ.hairline).padding(.leading, 24)
                }
            }
            .padding(.bottom, 96)
        }
        .scrollContentBackground(.hidden)
        .background(DZ.windowBG)
        .task(id: app.offlineIDs.count) {
            let (p, j) = await Task.detached { (Core.offlineCollections(), Core.offlineProgress()) }.value
            pins = p ?? pins ?? []
            jobs = j
        }
    }

    private func row(_ pin: OfflineCollection) -> some View {
        let total = pin.trackCount ?? 0, fetched = pin.fetched ?? 0
        let job = jobs.first { $0.kind == pin.kind && $0.id == pin.id }
        let title = pin.kind == "track" ? L("Tracks") : (pin.title ?? "")
        return HStack(spacing: 12) {
            Artwork(url: pin.cover ?? "", size: 44, radius: 6)
            VStack(alignment: .leading, spacing: 3) {
                Text(title).foregroundStyle(DZ.textPri).lineLimit(1)
                if let e = job?.error, !e.isEmpty {
                    Text(e).font(.inter(.caption)).foregroundStyle(.red)
                } else if total > 0 && fetched < total {
                    ProgressView(value: Double(fetched), total: Double(total)).tint(DZ.accent).frame(maxWidth: 240)
                    Text(Lf("%@ of %@", String(fetched), String(total))).font(.inter(.caption2)).foregroundStyle(DZ.textSec)
                } else if total > 0 {
                    Text(Lp("%d tracks", total)).font(.inter(.caption)).foregroundStyle(DZ.textSec)
                }
                if let bytes = pin.bytes, bytes > 0 {
                    Text(ByteCountFormatter.string(fromByteCount: bytes, countStyle: .file))
                        .font(.inter(.caption2)).foregroundStyle(DZ.textSec)
                }
            }
            Spacer()
            Button(L("Play")) { play(pin, title) }.glassButton()
            Button(L("Remove from offline")) {
                Task.detached { _ = Core.unpinOffline(pin.kind, pin.id) }
                pins?.removeAll { $0.key == pin.key }
            }
            .buttonStyle(.plain).foregroundStyle(DZ.textSec)
        }
        .font(.inter(size: 13))
        .padding(.horizontal, 24).padding(.vertical, 8)
        .accessibilityElement(children: .contain)
    }

    private func play(_ pin: OfflineCollection, _ title: String) {
        Task {
            let ts = await Task.detached { Core.offlineTracks(pin.kind, pin.id) ?? [] }.value
            if let first = ts.first { app.play(first, in: ts, at: 0) }
        }
    }
}

/// Home's row of what the account pinned, and of what played last.
struct PinnedShelf: View {
    @EnvironmentObject var app: AppState
    @State private var recent: [HistoryEntry] = []

    var body: some View {
        VStack(alignment: .leading, spacing: 12) {
            if !app.pinned.isEmpty {
                Text(L("Pinned")).font(.sectionTitle).foregroundStyle(DZ.textPri).padding(.horizontal, 24)
                ScrollView(.horizontal, showsIndicators: false) {
                    HStack(spacing: 16) {
                        ForEach(app.pinned, id: \.self) { item in
                            card(item.title ?? "", item.subtitle ?? "", item.picture ?? "", round: item.type == "Artist") { open(item) }
                                .contextMenu { if item.type != "Track" { ItemMenu(kind: item.type.lowercased(), id: item.id, name: item.title ?? "") } }
                        }
                    }
                    .padding(.horizontal, 24)
                }
            }
            if !recent.isEmpty {
                Text(L("Recently played")).font(.sectionTitle).foregroundStyle(DZ.textPri).padding(.horizontal, 24)
                ScrollView(.horizontal, showsIndicators: false) {
                    HStack(spacing: 16) {
                        ForEach(recent) { e in card(e.title, e.artist, "", round: false) { app.playHistory(e) } }
                    }
                    .padding(.horizontal, 24)
                }
            }
        }
        .padding(.bottom, 16)
        .task {
            let all = await Task.detached { Core.historyRecent(30) }.value
            var seen = Set<String>()
            recent = Array(all.filter { !$0.isEpisode && seen.insert($0.trackId).inserted }.prefix(12))
            app.historyEntries = app.historyEntries.isEmpty ? all : app.historyEntries
        }
    }

    private func open(_ item: SearchItem) {
        switch item.type {
        case "Track":
            let t = Track(id: item.id, name: item.title ?? "", durationMs: 0, artists: [], artistLine: item.subtitle ?? "",
                          albumName: "", artworkUrl: item.picture ?? "", explicit: false)
            app.play(t, in: [t], at: 0)
        default:
            app.openLinked(item.type.lowercased(), item.id, title: item.title ?? "", picture: item.picture ?? "")
        }
    }

    private func card(_ title: String, _ subtitle: String, _ url: String, round: Bool, open: @escaping () -> Void) -> some View {
        Button(action: open) {
            VStack(alignment: .leading, spacing: 6) {
                if url.isEmpty {
                    RoundedRectangle(cornerRadius: 8).fill(DZ.panelBG).frame(width: 140, height: 140)
                        .overlay(Image(systemName: "music.note").font(.inter(size: 32)).foregroundStyle(DZ.accent))
                } else {
                    Artwork(url: url, size: 140, radius: round ? 70 : 8)
                }
                Text(title).font(.inter(size: 13, weight: .medium)).foregroundStyle(DZ.textPri).lineLimit(1)
                if !subtitle.isEmpty { Text(subtitle).font(.inter(.caption)).foregroundStyle(DZ.textSec).lineLimit(1) }
            }
            .frame(width: 140)
        }
        .buttonStyle(.plain)
    }
}

/// The empty search: this Mac's queries (a click searches again; Remove in its menu) and the
/// account's last picks; Clear recent searches empties both.
struct SearchHistoryView: View {
    @EnvironmentObject var app: AppState
    @State private var queries: [String] = []
    @State private var picks: [SearchItem] = []

    var body: some View {
        VStack(alignment: .leading, spacing: 10) {
            if !queries.isEmpty {
                Text(L("Recent searches")).font(.inter(.headline)).foregroundStyle(DZ.textPri)
                ForEach(queries, id: \.self) { q in
                    Button { app.query = q; app.runSearch() } label: {
                        Label(q, systemImage: "clock.arrow.circlepath").frame(maxWidth: .infinity, alignment: .leading)
                    }
                    .buttonStyle(.plain).foregroundStyle(DZ.textPri)
                    .contextMenu { Button(L("Remove")) { remove(q) } }
                    .accessibilityAction(named: Text(L("Remove"))) { remove(q) }
                }
            }
            if !picks.isEmpty {
                Text(L("Recently picked")).font(.inter(.headline)).foregroundStyle(DZ.textPri).padding(.top, 8)
                ForEach(picks, id: \.self) { item in
                    Button {
                        if item.type == "Track" {
                            let t = Track(id: item.id, name: item.title ?? "", durationMs: 0, artists: [], artistLine: item.subtitle ?? "",
                                          albumName: "", artworkUrl: item.picture ?? "", explicit: false)
                            app.play(t, in: [t], at: 0)
                        } else {
                            app.openLinked(item.type.lowercased(), item.id, title: item.title ?? "", picture: item.picture ?? "")
                        }
                    } label: {
                        HStack(spacing: 10) {
                            Artwork(url: item.picture ?? "", size: 36, radius: item.type == "Artist" ? 18 : 6)
                            VStack(alignment: .leading, spacing: 1) {
                                Text(item.title ?? "").foregroundStyle(DZ.textPri)
                                if let s = item.subtitle, !s.isEmpty { Text(s).font(.inter(.caption)).foregroundStyle(DZ.textSec) }
                            }
                        }
                        .frame(maxWidth: .infinity, alignment: .leading)
                    }
                    .buttonStyle(.plain)
                }
            }
            if !queries.isEmpty || !picks.isEmpty {
                Button(L("Clear recent searches")) {
                    Task {
                        if await Task.detached(operation: { Core.clearSearchHistory() }).value { queries = []; picks = [] }
                        else { app.notice = L("Try again later.") }
                    }
                }
                .glassButton().padding(.top, 8)
            }
        }
        .font(.inter(size: 13))
        .padding(24)
        .frame(maxWidth: .infinity, alignment: .leading)
        .task {
            let (q, p) = await Task.detached { (Core.searchQueries(10), Core.searchHistory(10)) }.value
            queries = q
            picks = p
        }
    }

    private func remove(_ q: String) {
        queries.removeAll { $0 == q }
        Task.detached { _ = Core.removeSearchQuery(q) }
    }
}

/// A track's details, as the other apps' Track page lists them.
struct TrackDetailsSheet: View {
    let trackID: String
    @Environment(\.dismiss) private var dismiss
    @State private var info: TrackInfo?
    @State private var loaded = false

    var body: some View {
        VStack(alignment: .leading, spacing: 10) {
            Text(info?.title ?? L("Track details")).font(.sectionTitle)
            if let i = info {
                Form {
                    line(L("Artists"), (i.artists ?? []).map(\.name).joined(separator: ", "))
                    line(L("Album"), i.album?.title ?? "")
                    line(L("Released"), i.releaseDate ?? i.album?.releaseDate ?? "")
                    line(L("Track"), (i.trackNumber ?? 0) > 0 ? String(i.trackNumber!) : "")
                    line(L("Length"), (i.durationMs ?? 0) > 0 ? Track.timeText(i.durationMs!) : "")
                    if let bpm = i.bpm, bpm > 0 { line("BPM", String(format: "%.0f", bpm)) }
                    line("ISRC", i.isrc ?? "")
                    line(L("Copyright"), i.copyright ?? "")
                    // The engine's lines: the loudness and what ReplayGain does to it, the player's volume.
                    ForEach([i.loudnessLine, i.volumeLine].compactMap { $0 }.filter { !$0.isEmpty }, id: \.self) { l in
                        Text(verbatim: l).textSelection(.enabled)
                    }
                    ForEach(i.contributors ?? [], id: \.self) { c in
                        line(c.roleKey == "author" ? L("Author") : c.roleKey == "composer" ? L("Composer") : L("Other contributors"),
                             c.names.joined(separator: ", "))
                    }
                }
            } else if loaded {
                Text(L("Try again later.")).foregroundStyle(DZ.textSec)
            } else {
                ProgressView()
            }
            HStack { Spacer(); Button(L("Done")) { dismiss() }.keyboardShortcut(.defaultAction) }
        }
        .font(.inter(size: 13))
        .padding(24)
        .frame(width: 460)
        .task {
            let id = trackID
            info = await Task.detached { Core.trackInfo(id) }.value
            loaded = true
        }
    }

    @ViewBuilder private func line(_ label: String, _ value: String) -> some View {
        if !value.isEmpty { LabeledContent(label) { Text(value).textSelection(.enabled).multilineTextAlignment(.trailing) } }
    }
}

/// An own playlist's title, description and flags.
struct PlaylistEditSheet: View {
    @EnvironmentObject var app: AppState
    let playlistID: String
    @Environment(\.dismiss) private var dismiss
    @State private var info = PlaylistInfo()
    @State private var loaded = false

    var body: some View {
        VStack(alignment: .leading, spacing: 12) {
            Text(L("Edit details")).font(.sectionTitle)
            Form {
                TextField(L("Name"), text: $info.title)
                TextField(L("Description"), text: $info.description, axis: .vertical).lineLimit(2...5)
                Toggle(L("Private"), isOn: $info.isPrivate)
                Toggle(L("Collaborative"), isOn: $info.isCollaborative)
            }
            .disabled(!loaded)
            HStack {
                Spacer()
                Button(L("Cancel"), role: .cancel) { dismiss() }
                Button(L("Save")) { save() }
                    .keyboardShortcut(.defaultAction)
                    .disabled(info.title.trimmingCharacters(in: .whitespaces).isEmpty)
            }
        }
        .font(.inter(size: 13))
        .padding(24)
        .frame(width: 420)
        .task {
            let id = playlistID
            if let i = await Task.detached(operation: { Core.playlistDetails(id) }).value { info = i }
            else { info.title = app.listTitle }
            loaded = true
        }
    }

    private func save() {
        let (id, i) = (playlistID, info)
        dismiss()
        Task {
            let ok = await Task.detached { Core.updatePlaylist(id, i) }.value
            if ok {
                if app.listKey == "playlist:" + id { app.listTitle = i.title }
                app.loadPlaylistsQuietly()
            } else {
                app.notice = L("Try again later.")
            }
        }
    }
}

/// The player bar's line while another player of the account plays and nothing plays here:
/// what it plays, and Play here.
struct ElsewhereBar: View {
    @EnvironmentObject var app: AppState
    let away: Elsewhere

    var body: some View {
        HStack(spacing: 12) {
            Artwork(url: away.track?.artworkUrl ?? "", size: 44, radius: 6)
            VStack(alignment: .leading, spacing: 2) {
                if let t = away.track { Text(t.name).font(.inter(size: 13, weight: .semibold)).foregroundStyle(DZ.textPri).lineLimit(1) }
                Label(away.track.map { $0.artistLine.isEmpty ? L("Playing in another player") : $0.artistLine } ?? L("Playing in another player"),
                      systemImage: "hifispeaker.fill")
                    .font(.inter(.caption)).foregroundStyle(DZ.textSec).lineLimit(1)
            }
            .accessibilityElement(children: .combine)
            Spacer()
            if let t = away.track {
                Button { app.takeOver(t) } label: { Label(L("Play here"), systemImage: "play.fill") }
                    .glassButton(prominent: true).tint(DZ.accent)
            }
        }
        .padding(.horizontal, 16).padding(.vertical, 10)
        .glassSurface(in: RoundedRectangle(cornerRadius: 12))
    }
}

/// Signed in on the music kept offline alone: a line saying so, and Retry.
struct OfflineBanner: View {
    @EnvironmentObject var app: AppState
    var body: some View {
        HStack(spacing: 10) {
            Image(systemName: "wifi.slash").foregroundStyle(DZ.accent)
            Text(L("No Internet Connection")).font(.inter(size: 13, weight: .semibold)).foregroundStyle(DZ.textPri)
            Text(Core.text("erroroffline")).font(.inter(.caption)).foregroundStyle(DZ.textSec)
            Button(L("Retry")) { app.retryLogin() }.glassButton().controlSize(.small).disabled(app.busy)
        }
        .padding(10)
        .glassSurface(in: Capsule())
        .padding(.top, 8)
    }
}

// MARK: - Settings

/// Theme, language, offline mode and the account's settings, under Playback.
struct MoreSettingsSection: View {
    @EnvironmentObject var app: AppState
    @AppStorage("theme") private var theme = AppTheme.system.rawValue
    @State private var offlineMode = Core.offlineMode
    @State private var single = Core.singleDevice
    @State private var explicit: ExplicitSetting?

    var body: some View {
        Picker(L("Theme"), selection: $theme) {
            ForEach(AppTheme.allCases) { Text($0.label).tag($0.rawValue) }
        }
        .task { explicit = await Task.detached { Core.explicit() }.value }
        // macOS keeps each app's language in System Settings › General › Language & Region.
        LabeledContent(L("Language")) {
            Button(Bundle.module.preferredLocalizations.first.flatMap { Locale.current.localizedString(forIdentifier: $0) } ?? "English") {
                if let u = URL(string: "x-apple.systempreferences:com.apple.Localization-Settings.extension") { NSWorkspace.shared.open(u) }
            }
        }
        Toggle(L("Offline mode"), isOn: $offlineMode)
            .onChanged(of: offlineMode) { _, new in
                guard new != Core.offlineMode else { return }
                Core.offlineMode = new
                if !new && app.offline { app.retryLogin() }
            }
        Text(Core.text("setOfflineLine")).font(.inter(.caption)).foregroundStyle(DZ.textSec)
        Toggle(L("One player at a time"), isOn: $single)
            .onChanged(of: single) { _, new in Core.singleDevice = new }
        if let e = explicit, let levels = e.available, !levels.isEmpty {
            Picker(L("Explicit content"), selection: Binding(get: { e.level }, set: { setExplicit($0) })) {
                ForEach(levels, id: \.self) { Text(Self.label($0)).tag($0) }
            }
            .disabled(e.canEdit == false)
        }
    }

    private func setExplicit(_ level: String) {
        guard let before = explicit, level != before.level else { return }
        explicit = ExplicitSetting(level: level, available: before.available, canEdit: before.canEdit)
        Task {
            if !(await Task.detached { Core.setExplicitLevel(level) }.value) {
                explicit = before
                app.notice = L("Try again later.")
            }
        }
    }

    private static func label(_ level: String) -> String {
        switch level {
        case "explicit_hide": L("Hide explicit content")
        case "explicit_no_recommendation": L("Don't recommend explicit content")
        default: L("Show explicit content")
        }
    }
}

/// The stream cache's age limit, its folder and Clear cache (the offline copies stay).
struct CacheMoreRows: View {
    @EnvironmentObject var app: AppState
    @State private var days = -1
    @State private var dir = ""

    var body: some View {
        if days >= 0 {
            Picker(L("Remove unplayed tracks after"), selection: $days) {
                ForEach(Self.options(days), id: \.self) { d in Text(d == 0 ? L("Any age") : Self.dayText(d)).tag(d) }
            }
            .onChanged(of: days) { _, new in Task.detached { Core.setMediaCacheMaxAgeDays(new) } }
        }
        LabeledContent(L("Cache folder")) {
            HStack {
                Text(dir.isEmpty ? L("Default folder") : dir).foregroundStyle(DZ.textSec).lineLimit(1).truncationMode(.middle)
                Button(L("Choose…")) { choose() }
                if !dir.isEmpty { Button(L("Default folder")) { move("") } }
            }
        }
        Button(L("Clear cache")) {
            WebPictures.clear()
            Task {
                let ok = await Task.detached { Core.clearMediaCache() }.value
                if !ok { app.notice = L("Try again later.") }
            }
        }
        .task {
            let (d, f) = await Task.detached { (Core.mediaCacheMaxAgeDays(), Core.mediaCacheDir) }.value
            days = d
            dir = f
        }
    }

    private func choose() {
        let panel = NSOpenPanel()
        panel.canChooseDirectories = true
        panel.canChooseFiles = false
        panel.canCreateDirectories = true
        if panel.runModal() == .OK, let u = panel.url { move(u.path) }
    }

    private func move(_ path: String) {
        Task {
            let err = await Task.detached { Core.setMediaCacheDir(path) }.value
            if err.isEmpty { dir = path } else { app.notice = err }
        }
    }

    private static func options(_ current: Int) -> [Int] {
        var o = [0, 7, 30, 90, 180]
        if !o.contains(current) { o.append(current); o.sort() }
        return o
    }

    private static func dayText(_ d: Int) -> String {
        let f = DateComponentsFormatter()
        f.allowedUnits = [.day]
        f.unitsStyle = .full
        return f.string(from: DateComponents(day: d)) ?? "\(d)"
    }
}

/// The download jobs: each with its progress and Cancel while it runs.
struct DownloadJobsSection: View {
    @EnvironmentObject var app: AppState

    var body: some View {
        ForEach(app.downloadJobs) { j in
            HStack(spacing: 12) {
                VStack(alignment: .leading, spacing: 4) {
                    Text(j.title ?? "").lineLimit(1)
                    if j.active {
                        if let total = j.total, total > 0 {
                            ProgressView(value: Double(j.done ?? 0), total: Double(total)).tint(DZ.accent)
                            Text(Lf("%@ of %@", String(j.done ?? 0), String(total))).font(.inter(.caption2)).foregroundStyle(DZ.textSec)
                        } else {
                            Text(L("Waiting…")).font(.inter(.caption2)).foregroundStyle(DZ.textSec)
                        }
                    } else {
                        Text(AppState.outcome(j)).font(.inter(.caption2)).foregroundStyle(DZ.textSec)
                    }
                }
                Spacer()
                if j.active { Button(L("Cancel")) { app.cancelDownload(j) } }
            }
            .accessibilityElement(children: .combine)
        }
    }
}
