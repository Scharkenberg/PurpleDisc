import SwiftUI
import AppKit

// What Deezer's app offers beside the catalog: My Deezer Month, the notification center, the
// music quizzes and the playlist made with AI, new releases, an album's other versions, Flow's
// moods, genres and tuner, an artist's biography and concerts, track reports, the AI-music filter
// and Music Together.

// The formatters, made once.
private let monthSymbols = DateFormatter().standaloneMonthSymbols ?? []
private let rfc3339Fraction: ISO8601DateFormatter = {
    let f = ISO8601DateFormatter()
    f.formatOptions = [.withInternetDateTime, .withFractionalSeconds]
    return f
}()
private let rfc3339 = ISO8601DateFormatter()

/// A month's standalone name in the reader's language ("November").
func monthName(_ month: Int) -> String { monthSymbols.isEmpty ? "\(month)" : monthSymbols[(month + 11) % 12] }

/// A month and its year as the app's language writes them ("November 2026", "2026年11月").
func monthTitle(year: Int, month: Int) -> String {
    let f = DateFormatter()
    f.setLocalizedDateFormatFromTemplate("MMMMy")
    guard let d = Calendar(identifier: .gregorian).date(from: DateComponents(year: year, month: month, day: 1)) else { return String(year) }
    return f.string(from: d)
}

/// An RFC 3339 time as the reader's medium date ("Jun 9, 2027"); its date part when unreadable.
func shortDate(_ iso: String) -> String {
    let date = rfc3339Fraction.date(from: iso) ?? rfc3339.date(from: iso)
    return date?.formatted(date: .abbreviated, time: .omitted) ?? String(iso.prefix(10))
}

/// Deezer's biography as plain text: its few tags dropped, a break or a paragraph's end a new line.
func plainText(_ html: String) -> String {
    var s = html.replacingOccurrences(of: "<br\\s*/?>|</p>", with: "\n", options: [.regularExpression, .caseInsensitive])
    s = s.replacingOccurrences(of: "<[^>]+>", with: "", options: .regularExpression)
    for (entity, text) in [("&quot;", "\""), ("&#39;", "'"), ("&apos;", "'"), ("&lt;", "<"), ("&gt;", ">"), ("&nbsp;", " "), ("&amp;", "&")] {
        s = s.replacingOccurrences(of: entity, with: text)
    }
    return s.trimmingCharacters(in: .whitespacesAndNewlines)
}

extension InboxItem {
    /// The album, artist, playlist or podcast the entry opens; nil for one that opens nothing.
    var target: (kind: String, id: String)? {
        guard let kind, let itemId, !itemId.isEmpty, ["album", "artist", "playlist", "podcast"].contains(kind) else { return nil }
        return (kind, itemId)
    }
}

/// A page's title, as the Playlists page has it.
struct PageTitle: View {
    let title: String
    init(_ title: String) { self.title = title }
    var body: some View {
        Text(title).font(.pageTitle).foregroundStyle(DZ.textPri)
    }
}

/// What a page shows when its list did not load: a word, and Retry.
private struct LoadFailed: View {
    let retry: () -> Void
    var body: some View {
        VStack(spacing: 8) {
            Text(L("Couldn't load this page.")).foregroundStyle(DZ.textSec)
            Button(L("Retry"), action: retry)
        }
        .frame(maxWidth: .infinity).padding(.top, 40)
    }
}

/// A note in place of an empty list.
private struct EmptyNote: View {
    let text: String
    var body: some View {
        Text(text).foregroundStyle(DZ.textSec).frame(maxWidth: .infinity).padding(.top, 40)
    }
}

// MARK: - My Deezer Month

/// A month's picture, round, or a calendar while it has none.
private struct MonthPicture: View {
    let month: MonthRecap
    var body: some View {
        if let p = month.picture, !p.isEmpty {
            Artwork(url: p, size: 40, radius: 20)
        } else {
            Image(systemName: "calendar").font(.inter(size: 20)).foregroundStyle(DZ.accent).frame(width: 40, height: 40)
        }
    }
}

/// My Deezer recaps: the year's story while Deezer has one, Deezer's channel for the year, and the
/// months Deezer unlocked, each opening its story. Every recap page is reachable from here.
struct MonthsView: View {
    @EnvironmentObject var app: AppState
    @State private var months: [MonthRecap]?
    @State private var failed = false
    @State private var year = false

    var body: some View {
        ScrollView {
            LazyVStack(alignment: .leading, spacing: 0) {
                PageTitle(Core.text("recapsTitle")).padding(.horizontal, 24).padding(.top, 20).padding(.bottom, 8)
                HStack(spacing: 12) {
                    if year {
                        hubCard(Core.text("recapYear"), Core.text("recapYearLine"), "sparkles") { app.web = WebPage(kind: "recap") }
                    }
                    hubCard(Core.text("recapChannel"), Core.text("recapChannelLine"), "square.grid.2x2.fill") {
                        app.web = WebPage(kind: "channel", item: "channels/mydeezeryear")
                    }
                }
                .padding(.horizontal, 24).padding(.bottom, 12)
                Text(L("My Deezer Month")).font(.inter(size: 15, weight: .semibold)).foregroundStyle(DZ.textPri)
                    .accessibilityAddTraits(.isHeader)
                    .padding(.horizontal, 24).padding(.vertical, 6)
                if let months {
                    if months.isEmpty { EmptyNote(text: L("Not available right now.")) }
                    ForEach(months, id: \.key) { m in row(m) }
                } else if failed {
                    LoadFailed { Task { await load() } }
                } else {
                    ProgressView().frame(maxWidth: .infinity).padding(.top, 40)
                }
            }
            .padding(.bottom, 96)
        }
        .scrollContentBackground(.hidden)
        .background(DZ.windowBG)
        .task(id: app.web) { if app.web == nil { await load() } } // again once a month's story closes: it is seen
    }

    private func row(_ m: MonthRecap) -> some View {
        Button { app.web = WebPage(kind: "month", item: m.key) } label: {
            HStack(spacing: 12) {
                MonthPicture(month: m)
                VStack(alignment: .leading, spacing: 2) {
                    Text(verbatim: monthTitle(year: m.year, month: m.month)).font(.inter(size: 13, weight: .semibold)).foregroundStyle(DZ.textPri)
                    Text(m.message ?? "") // the engine lists unlocked months only
                        .font(.inter(.caption)).foregroundStyle(DZ.textSec).lineLimit(2)
                }
                Spacer()
                if !m.seen { Circle().fill(DZ.accent).frame(width: 8, height: 8) }
            }
            .padding(.horizontal, 24).padding(.vertical, 8)
            .contentShape(Rectangle())
        }
        .buttonStyle(.plain)
            }

    // A recap's card: an accent tile, its title and one line, on the glass the deck uses.
    private func hubCard(_ title: String, _ line: String, _ symbol: String, _ open: @escaping () -> Void) -> some View {
        Button(action: open) {
            HStack(spacing: 12) {
                Image(systemName: symbol).font(.inter(size: 18, weight: .semibold)).foregroundStyle(.white)
                    .frame(width: 40, height: 40)
                    .background(DZ.accent.gradient, in: RoundedRectangle(cornerRadius: 10, style: .continuous))
                    .accessibilityHidden(true)
                VStack(alignment: .leading, spacing: 2) {
                    Text(title).font(.inter(size: 14, weight: .semibold)).foregroundStyle(DZ.textPri)
                    Text(line).font(.inter(.caption)).foregroundStyle(DZ.textSec).lineLimit(2)
                }
                Spacer(minLength: 0)
            }
            .padding(12)
            .frame(maxWidth: .infinity, alignment: .leading)
            .glassSurface(in: RoundedRectangle(cornerRadius: 14), interactive: true)
            .contentShape(Rectangle())
        }
        .buttonStyle(.plain)
        .accessibilityElement(children: .combine)
        .accessibilityAddTraits(.isButton)
    }

    private func load() async {
        year = await Task.detached { Core.recapAvailable }.value
        let m = await Task.detached { Core.monthRecaps() }.value
        months = m ?? months
        failed = months == nil
    }
}

/// The Playlists page's banner for the newest month while it is unlocked and not opened yet.
struct MonthBanner: View {
    @EnvironmentObject var app: AppState
    @State private var month: MonthRecap?

    var body: some View {
        Group {
            if let m = month {
                HStack(spacing: 12) {
                    MonthPicture(month: m)
                    VStack(alignment: .leading, spacing: 2) {
                        Text(Lf("%@ recap unlocked!", monthName(m.month))).font(.inter(.headline))
                        Text(L("Dive into your full recap")).foregroundStyle(.secondary)
                    }
                    Spacer()
                    Button(L("Open")) {
                        month = nil
                        app.web = WebPage(kind: "month", item: m.key)
                    }
                    // Closed for good: not again on the next visit, nor the next run.
                    Button { month = nil; Core.dismissMonthBanner(m) } label: { Image(systemName: "xmark") }
                        .buttonStyle(.borderless)
                        .accessibilityLabel(L("Close"))
                }
                .padding(12)
                .glassSurface(in: RoundedRectangle(cornerRadius: 8))
            }
        }
        .task {
            let first = await Task.detached { Core.monthRecaps(1)?.first }.value
            month = first.flatMap { $0.available && !$0.seen && !Core.monthBannerClosed($0) ? $0 : nil }
        }
    }
}

// MARK: - Notification center

/// Home's bell: the notification center, with a badge for the entries since the last look.
struct InboxBell: View {
    @EnvironmentObject var app: AppState

    var body: some View {
        Button { app.section = .inbox } label: {
            Image(systemName: "bell")
                .font(.inter(size: 16, weight: .semibold))
                .foregroundStyle(DZ.textPri)
                .frame(width: 38, height: 38)
                .glassSurface(in: Circle(), interactive: true)
                .overlay(alignment: .topTrailing) {
                    if app.unseen > 0 {
                        Text(verbatim: app.unseen > 9 ? "9+" : "\(app.unseen)")
                            .font(.inter(size: 10, weight: .bold))
                            .foregroundStyle(.white)
                            .padding(.horizontal, 4)
                            .frame(minWidth: 16, minHeight: 16)
                            .background(DZ.accent, in: Capsule())
                    }
                }
        }
        .buttonStyle(.plain)
        .help(app.unseen > 0 ? Lf("New notifications: %d", app.unseen) : L("Notifications"))
    }
}

/// The notification center: new releases of the artists the account follows, as Deezer words them.
/// What came since the last look stays marked while the page shows; the look is recorded at once.
struct InboxView: View {
    @EnvironmentObject var app: AppState
    @State private var inbox: Inbox?
    @State private var failed = false

    var body: some View {
        ScrollView {
            LazyVStack(alignment: .leading, spacing: 0) {
                PageTitle(L("Notifications")).padding(.horizontal, 24).padding(.top, 20).padding(.bottom, 8)
                if let inbox {
                    if inbox.items.isEmpty { EmptyNote(text: L("You currently have no notifications.")) }
                    ForEach(inbox.items) { n in row(n) }
                } else if failed {
                    LoadFailed { Task { await load() } }
                } else {
                    ProgressView().frame(maxWidth: .infinity).padding(.top, 40)
                }
            }
            .padding(.bottom, 96)
        }
        .scrollContentBackground(.hidden)
        .background(DZ.windowBG)
        .task { await load() }
    }

    private func row(_ n: InboxItem) -> some View {
        Button { if let t = n.target { app.openLinked(t.kind, t.id) } } label: {
            HStack(spacing: 12) {
                Artwork(url: n.picture ?? "", size: 44, radius: 6)
                VStack(alignment: .leading, spacing: 2) {
                    if let f = n.footer, !f.isEmpty { Text(f).font(.inter(.caption)).foregroundStyle(DZ.textSec).lineLimit(1) }
                    Text(n.title).font(.inter(size: 13, weight: .medium)).foregroundStyle(DZ.textPri).lineLimit(2)
                    if let s = n.subtitle, !s.isEmpty { Text(s).font(.inter(.caption)).foregroundStyle(DZ.textSec).lineLimit(1) }
                }
                Spacer()
                if !n.read { Circle().fill(DZ.accent).frame(width: 8, height: 8) }
            }
            .padding(.horizontal, 24).padding(.vertical, 8)
            .contentShape(Rectangle())
        }
        .buttonStyle(.plain)
        .disabled(n.target == nil)
    }

    private func load() async {
        let i = await Task.detached { Core.inbox() }.value
        inbox = i ?? inbox
        failed = inbox == nil
        guard let i, i.unseen > 0 else { return }
        app.unseen = 0 // the look clears the count: no read again
        await Task.detached { Core.inboxSeen() }.value
    }
}

// MARK: - Home: Deezer's web features, Flow's moods, album shelves

/// Home's tiles for the music quizzes and the playlist made with AI.
struct WebFeatureTiles: View {
    @EnvironmentObject var app: AppState

    var body: some View {
        HStack(spacing: 14) {
            tile("questionmark.bubble", L("Music quizzes"), L("Test your music knowledge!"), WebPage(kind: "quiz"))
            tile("sparkles", L("Playlist with AI"), L("Generate a playlist with words"), WebPage(kind: "aiplaylist"))
        }
    }

    private func tile(_ symbol: String, _ title: String, _ text: String, _ page: WebPage) -> some View {
        Button { app.web = page } label: {
            HStack(spacing: 12) {
                Image(systemName: symbol).font(.inter(size: 20)).foregroundStyle(DZ.accent)
                VStack(alignment: .leading, spacing: 2) {
                    Text(title).font(.inter(size: 13, weight: .semibold)).foregroundStyle(DZ.textPri)
                    Text(text).font(.inter(.caption)).foregroundStyle(DZ.textSec).lineLimit(2)
                }
                Spacer(minLength: 0)
            }
            .padding(14)
            .frame(maxWidth: .infinity)
            .glassSurface(in: RoundedRectangle(cornerRadius: 8), interactive: true)
        }
        .buttonStyle(.plain)
    }
}

/// Flow's moods and genres, each a click to play as Flow; the tuner at the end picks each one's genres.
struct FlowMoodRow: View {
    @EnvironmentObject var app: AppState
    @State private var moods: [FlowMood] = []
    @State private var tuning = false

    var body: some View {
        VStack(spacing: 0) {
            if !moods.isEmpty {
                ScrollView(.horizontal, showsIndicators: false) {
                    HStack(spacing: 8) {
                        ForEach(moods) { m in
                            Button(m.title) { app.loadFlow(m) }
                        }
                        Button { tuning = true } label: { Image(systemName: "slider.horizontal.3") }
                            .help(L("Tune this Flow"))
                    }
                    .glassButton()
                    .padding(.horizontal, 24)
                }
                .padding(.bottom, 16)
                .sheet(isPresented: $tuning) { FlowTuneSheet(moods: moods) }
            }
        }
        .task { if moods.isEmpty { moods = await Task.detached { Core.flowMoods() }.value } }
    }
}

/// The tuner of the account's Flows: each one's genres on or off, saved to the account.
struct FlowTuneSheet: View {
    let moods: [FlowMood]
    @Environment(\.dismiss) private var dismiss
    @State private var flow: String
    @State private var genres: [FlowGenre]?
    @State private var changed: [String: Bool] = [:]

    init(moods: [FlowMood]) {
        self.moods = moods
        _flow = State(initialValue: moods.first?.id ?? "")
    }

    var body: some View {
        VStack(alignment: .leading, spacing: 12) {
            Text(L("Tune this Flow")).font(.sectionTitle).foregroundStyle(DZ.textPri)
            Picker("", selection: $flow) {
                ForEach(moods) { Text(verbatim: $0.title).tag($0.id) }
            }
            .labelsHidden()
            Text(Lf("Select genres for Flow %@", moods.first { $0.id == flow }?.title ?? "")).foregroundStyle(DZ.textSec)
            ScrollView {
                if let genres {
                    if genres.isEmpty { EmptyNote(text: L("Not available right now.")) }
                    LazyVGrid(columns: [GridItem(.adaptive(minimum: 150), spacing: 8)], alignment: .leading, spacing: 8) {
                        ForEach(genres) { g in
                            Toggle(g.title, isOn: Binding(get: { changed[g.id] ?? g.on }, set: { changed[g.id] = $0 }))
                                .toggleStyle(.button)
                                .help((g.artists ?? []).joined(separator: ", "))
                        }
                    }
                } else {
                    ProgressView().frame(maxWidth: .infinity).padding(.top, 40)
                }
            }
            HStack {
                Button(L("Reset")) {
                    let f = flow
                    Task {
                        guard await Task.detached(operation: { Core.setFlowTuning(f, [:], reset: true) }).value,
                              f == flow else { return } // another Flow chosen since: its own genres show
                        changed = [:]
                        let g = await Task.detached { Core.flowTuning(f) ?? [] }.value
                        guard f == flow else { return }
                        genres = g
                    }
                }
                Spacer()
                Button(L("Cancel")) { dismiss() }.keyboardShortcut(.cancelAction)
                Button(L("Save")) {
                    let f = flow, set = changed
                    Task { if await Task.detached(operation: { Core.setFlowTuning(f, set) }).value { dismiss() } }
                }
                .keyboardShortcut(.defaultAction)
                .disabled(changed.isEmpty)
            }
        }
        .tint(DZ.accent)
        .padding(20)
        .frame(width: 560, height: 480)
        .background(DZ.windowBG)
        .task(id: flow) {
            let f = flow
            changed = [:]
            genres = nil
            let g = await Task.detached { Core.flowTuning(f) ?? [] }.value
            guard f == flow else { return } // another Flow was picked meanwhile
            genres = g
        }
    }
}

/// A row of albums under a header ("New releases", "Other versions"); nothing while empty.
struct AlbumShelf: View {
    @EnvironmentObject var app: AppState
    let title: String
    let albums: [Album]

    var body: some View {
        // Always a stack, so a shelf that fills in later (its .task) is there to start it.
        VStack(alignment: .leading, spacing: 0) {
            if !albums.isEmpty {
                Text(title)
                    .font(.sectionTitle)
                    .foregroundStyle(DZ.textPri)
                    .frame(maxWidth: .infinity, alignment: .leading)
                    .padding(.horizontal, 24).padding(.top, 22).padding(.bottom, 8)
                ScrollView(.horizontal, showsIndicators: false) {
                    HStack(alignment: .top, spacing: 18) {
                        ForEach(albums) { a in
                            TileCard(url: a.artworkUrl, title: a.name, sub: a.artistLine) { app.openAlbumFromChart(a) }
                                .contextMenu { ItemMenu(kind: "album", id: a.id, name: a.name, artworkUrl: a.artworkUrl) }
                        }
                    }
                    .padding(.horizontal, 24)
                }
            }
        }
    }
}

/// An album page's other versions (deluxe, anniversary, live, ...).
struct AlbumVersions: View {
    let albumID: String
    @State private var versions: [Album] = []

    var body: some View {
        AlbumShelf(title: L("Other versions"), albums: versions)
            .task(id: albumID) {
                let id = albumID
                versions = []
                versions = await Task.detached { Core.albumVersions(id) }.value
            }
    }
}

// MARK: - Artist, track, settings

/// The artist sheet's next concerts (Deezer's page on a click) and biography (a few lines, all on a click).
struct ArtistAboutSection: View {
    let artistID: String
    @State private var concerts: [Concert] = []
    @State private var bio = ""
    @State private var open = false

    var body: some View {
        VStack(alignment: .leading, spacing: 10) {
            if !concerts.isEmpty {
                header(L("Concerts"))
                ForEach(concerts) { c in
                    Button {
                        if let u = URL(string: "https://www.deezer.com/concert/\(c.id)") { NSWorkspace.shared.open(u) }
                    } label: {
                        HStack(spacing: 12) {
                            Image(systemName: "calendar").foregroundStyle(DZ.accent).frame(width: 28)
                            VStack(alignment: .leading, spacing: 1) {
                                Text(shortDate(c.date)).font(.inter(.caption)).foregroundStyle(DZ.textSec)
                                Text(c.name).font(.inter(size: 13, weight: .medium)).foregroundStyle(DZ.textPri).lineLimit(2)
                                if !c.place.isEmpty { Text(c.place).font(.inter(.caption)).foregroundStyle(DZ.textSec).lineLimit(1) }
                            }
                            Spacer()
                        }
                        .padding(.horizontal, 24)
                        .contentShape(Rectangle())
                    }
                    .buttonStyle(.plain)
                }
            }
            if !bio.isEmpty {
                header(L("Biography")).padding(.top, concerts.isEmpty ? 0 : 16)
                Text(bio)
                    .font(.inter(size: 13)).foregroundStyle(DZ.textPri)
                    .lineLimit(open ? nil : 4)
                    .textSelection(.enabled)
                    .padding(.horizontal, 24)
                    .contentShape(Rectangle())
                    .onTapGesture { withAnimation(.easeInOut(duration: Motion.small)) { open.toggle() } }
            }
        }
        .task(id: artistID) {
            let id = artistID
            let about = await Task.detached { Core.artistAbout(id) }.value
            concerts = about?.concerts ?? []
            bio = plainText(about?.bio ?? "")
        }
    }

    private func header(_ t: String) -> some View {
        Text(t).font(.sectionTitle).foregroundStyle(DZ.textPri)
            .frame(maxWidth: .infinity, alignment: .leading)
            .padding(.horizontal, 24)
    }
}

/// The problems a track report names, as Deezer's app offers them (its key, its label).
var trackProblems: [(String, String)] {
    [
        ("WRONG_ARTIST", L("This track wasn't recorded by the artist shown.")),
        ("AUDIO", L("There's an audio problem.")),
        ("EXPLICIT_CONTENT", L("Undesirable content.")),
        ("MISSING_LYRICS", L("The lyrics are missing.")),
        ("OTHER", L("Other")),
    ]
}

/// A track menu's Report a problem: the problems, each sent to Deezer's catalog team on a click.
struct ReportMenu: View {
    @EnvironmentObject var app: AppState
    let trackID: String

    var body: some View {
        Menu {
            ForEach(trackProblems, id: \.0) { problem, label in
                Button(label) { app.reportTrack(trackID, problem) }
            }
        } label: {
            Label(L("Report a problem"), systemImage: "exclamationmark.bubble")
        }
    }
}

/// Settings' AI-music filter, as the account has it; off while unknown.
struct AIFilterRow: View {
    @State private var state = -1 // 1 on, 0 off, -1 unknown

    var body: some View {
        Toggle(isOn: Binding(get: { state == 1 }, set: { on in
            state = on ? 1 : 0
            Task.detached {
                guard !Core.setAIFilter(on) else { return }
                let now = Core.aiFilter
                await MainActor.run { state = now }
            }
        })) {
            VStack(alignment: .leading, spacing: 2) {
                Label(L("Manage AI content"), systemImage: "sparkles")
                    .font(.inter(size: 13, weight: .semibold)).foregroundStyle(DZ.textPri)
                Text(L("Hide AI-generated music from search results")).foregroundStyle(DZ.textPri)
                Text(L("AI-generated music is excluded from Flow, mixes, and Deezer playlists."))
                    .font(.inter(.caption)).foregroundStyle(DZ.textSec)
            }
        }
        .toggleStyle(.switch)
        .tint(DZ.accent)
        .disabled(state < 0)
        .task { state = await Task.detached { Core.aiFilter }.value }
    }
}

// MARK: - Music Together

/// Music Together, Deezer's Shaker: the account's groups, each with its mix (once a friend joined),
/// its group playlist, an invite link and a way out; a new group, or one joined by its link.
struct GroupsView: View {
    @EnvironmentObject var app: AppState
    @State private var groups: [MusicGroup]?
    @State private var failed = false
    @State private var link = ""
    @State private var leaving: MusicGroup?

    var body: some View {
        ScrollView {
            VStack(alignment: .leading, spacing: 14) {
                HStack {
                    PageTitle(L("Music Together"))
                    Spacer()
                    Button { act { Core.createGroup() } } label: {
                        Label(L("Create a group"), systemImage: "person.badge.plus")
                    }
                    .glassButton().tint(DZ.accent)
                }
                .padding(.top, 20)
                HStack {
                    TextField(L("A group's link"), text: $link).textFieldStyle(.roundedBorder).onSubmit(join)
                    Button(L("Join group"), action: join).disabled(link.trimmingCharacters(in: .whitespaces).isEmpty)
                }
                if let groups {
                    if groups.isEmpty { EmptyNote(text: L("Create your first group")) }
                    ForEach(groups) { g in card(g) }
                } else if failed {
                    LoadFailed { Task { await load() } }
                } else {
                    ProgressView().frame(maxWidth: .infinity).padding(.top, 40)
                }
            }
            .padding(.horizontal, 24)
            .padding(.bottom, 96)
        }
        .scrollContentBackground(.hidden)
        .background(DZ.windowBG)
        .confirmationDialog(leaving?.name ?? "", isPresented: Binding(get: { leaving != nil }, set: { if !$0 { leaving = nil } }),
                            titleVisibility: .visible, presenting: leaving) { g in
            Button(L("Leave the group"), role: .destructive) { act { Core.groupChange("leave", g.id) } }
            Button(L("Cancel"), role: .cancel) {}
        }
        .task { await load() }
    }

    private func card(_ g: MusicGroup) -> some View {
        VStack(alignment: .leading, spacing: 6) {
            Text(g.name).font(.inter(size: 15, weight: .semibold)).foregroundStyle(DZ.textPri)
            Text((g.members ?? []).joined(separator: ", ")).font(.inter(.caption)).foregroundStyle(DZ.textSec).lineLimit(2)
            if !g.ready {
                Text(L("The group mix comes once a friend joins.")).font(.inter(.caption)).foregroundStyle(DZ.textSec)
            }
            HStack(spacing: 8) {
                if g.ready {
                    Button(L("Group mix")) {
                        Task {
                            let tracks = await Task.detached { Core.groupMix(g.id) }.value
                            if let first = tracks.first { app.play(first, in: tracks) }
                        }
                    }
                }
                if let p = g.playlist, !p.isEmpty {
                    Button(L("Group playlist")) {
                        app.openPlaylist(Playlist(id: p, name: g.name, owner: "", trackCount: 0, artworkUrl: ""))
                    }
                }
                if let u = URL(string: g.link) {
                    ShareLink(item: u) { Text(L("Invite friends")) }
                }
                if g.ready {
                    Button(L("New mix")) { act { Core.groupChange("refresh", g.id) } }
                }
                Button(L("Leave the group")) { leaving = g }
            }
            .glassButton()
            .controlSize(.small)
            .padding(.top, 4)
        }
        .padding(14)
        .frame(maxWidth: .infinity, alignment: .leading)
        .glassSurface(in: RoundedRectangle(cornerRadius: 8))
    }

    private func join() {
        let l = link.trimmingCharacters(in: .whitespaces)
        guard !l.isEmpty else { return }
        link = ""
        act { Core.groupChange("join", l) }
    }

    /// A change to the groups (a new one, join, leave, a new mix), then the list again; a refusal says so.
    private func act(_ change: @escaping @Sendable () -> Bool) {
        Task {
            if await Task.detached(operation: change).value { await load() } else { app.notice = L("Try again later.") }
        }
    }

    private func load() async {
        let g = await Task.detached { Core.groups() }.value
        groups = g ?? groups
        failed = groups == nil
    }
}
