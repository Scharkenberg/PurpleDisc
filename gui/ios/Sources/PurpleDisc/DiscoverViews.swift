import SwiftUI

// What Deezer's app offers beside the catalog: My Deezer Month, the notification center, the
// music quizzes and the playlist made with AI, Flow's moods, genres and tuner, an artist's
// biography and concerts, track reports, the AI-music filter and Music Together.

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
    var linked: LinkedItem? {
        guard let kind, let itemId, !itemId.isEmpty, ["album", "artist", "playlist", "podcast"].contains(kind) else { return nil }
        return LinkedItem(kind: kind, id: itemId)
    }
}

// MARK: - My Deezer Month

/// A month's picture, round, or a calendar while it has none.
private struct MonthPicture: View {
    let month: MonthRecap
    var body: some View {
        if let p = month.picture, !p.isEmpty {
            RemoteArtwork(url: p, cornerRadius: 23).frame(width: 46, height: 46)
        } else {
            Image(systemName: "calendar").font(.inter(.title2)).foregroundStyle(Palette.accent).frame(width: 46, height: 46)
        }
    }
}

/// My Deezer recaps: the year's story while Deezer has one, Deezer's channel for the year, and the
/// months Deezer unlocked, each opening its story. Every recap page is reachable from here.
struct MonthsView: View {
    @Environment(\.openWebPage) private var openWebPage
    @State private var months: [MonthRecap]?
    @State private var year = false
    @State private var errorText: String?

    var body: some View {
        List {
            Section {
                if year {
                    hubRow(title: Engine.text("recapYear"), line: Engine.text("recapYearLine"), symbol: "sparkles") {
                        openWebPage(WebPage(kind: "recap"))
                    }
                }
                NavigationLink { ChannelRoute(page: "channels/mydeezeryear") } label: {
                    hubLabel(title: Engine.text("recapChannel"), line: Engine.text("recapChannelLine"), symbol: "square.grid.2x2.fill")
                }
            }
            Section("My Deezer Month") {
                if let errorText, months == nil {
                    VStack(alignment: .leading, spacing: 8) {
                        Text(verbatim: errorText).foregroundStyle(.secondary)
                        Button("Retry") { Task { await load() } }
                    }
                } else if let months, months.isEmpty {
                    Text("Not available right now.").foregroundStyle(.secondary)
                } else if let months {
                    ForEach(months, id: \.key) { m in
                        Button { openWebPage(WebPage(kind: "month", item: m.key)) } label: {
                            HStack(spacing: 12) {
                                MonthPicture(month: m)
                                    .overlay(alignment: .topTrailing) {
                                        if !m.seen { Circle().fill(Palette.accent).frame(width: 10, height: 10) }
                                    }
                                    .accessibilityHidden(true)
                                VStack(alignment: .leading, spacing: 2) {
                                    Text(verbatim: monthTitle(year: m.year, month: m.month)).font(.inter(.body))
                                    Text(verbatim: m.message ?? "") // the engine lists unlocked months only
                                        .font(.inter(.caption)).foregroundStyle(.secondary).lineLimit(3)
                                }
                            }
                            .frame(minHeight: 44)
                            .contentShape(Rectangle())
                        }
                        .buttonStyle(.plain)
                        .accessibilityElement(children: .combine)
                        .accessibilityAddTraits(.isButton)
                        .accessibilityValue(m.seen ? Text(verbatim: "") : Text("New"))
                    }
                } else {
                    ProgressView().frame(maxWidth: .infinity)
                }
            }
        }
        .listStyle(.insetGrouped)
        .headerProminence(.increased)
        .navigationTitle(Text(verbatim: Engine.text("recapsTitle")))
        .task { await load() } // again on return: a month opened is seen
        .refreshable { await load() }
    }

    private func hubRow(title: String, line: String, symbol: String, action: @escaping () -> Void) -> some View {
        Button(action: action) { hubLabel(title: title, line: line, symbol: symbol) }
            .buttonStyle(.plain)
            .accessibilityAddTraits(.isButton)
    }

    // A recap's row: an accent tile, its title and one line; text wraps rather than truncates.
    private func hubLabel(title: String, line: String, symbol: String) -> some View {
        HStack(spacing: 12) {
            Image(systemName: symbol)
                .font(.inter(.title3).weight(.semibold)).foregroundStyle(.white)
                .frame(width: 44, height: 44)
                .background(Palette.accent.gradient, in: RoundedRectangle(cornerRadius: 10, style: .continuous))
                .accessibilityHidden(true)
            VStack(alignment: .leading, spacing: 2) {
                Text(verbatim: title).font(.inter(.headline))
                Text(verbatim: line).font(.inter(.caption)).foregroundStyle(.secondary)
            }
            Spacer(minLength: 0)
        }
        .padding(.vertical, 4)
        .contentShape(Rectangle())
        .accessibilityElement(children: .combine)
    }

    private func load() async {
        year = await Engine.recapAvailable()
        do {
            months = try await Engine.monthRecaps()
            errorText = nil
        } catch {
            if months == nil { errorText = error.localizedDescription }
        }
    }
}

/// A channel pushed on the stack: an item it links opens next to it, the year's story full screen.
struct ChannelRoute: View {
    let page: String
    @Environment(\.openWebPage) private var openWebPage
    @State private var linked: LinkedItem?

    var body: some View {
        ChannelPage(page: page) { item in
            if item.kind == "story" { openWebPage(WebPage(kind: "recap")) } else { LinkedItem.open(item) { linked = $0 } }
        }
        .navigationDestination(item: $linked) { $0.destination }
    }
}

/// The Library's banner for the newest month while it is unlocked and not opened yet.
struct MonthBanner: View {
    @Environment(\.openWebPage) private var openWebPage
    @State private var month: MonthRecap?

    var body: some View {
        Group {
            if let m = month {
                LibraryBanner(title: Text("\(monthName(m.month)) recap unlocked!"), text: Text("Dive into your full recap"),
                              open: { month = nil; DiscoverCache.month = .some(nil); openWebPage(WebPage(kind: "month", item: m.key)) }, close: {
                    // Closed for good: not again on the next visit, nor the next run.
                    month = nil
                    DiscoverCache.month = .some(nil)
                    Engine.dismissMonthBanner(m)
                }) {
                    MonthPicture(month: m)
                }
            }
        }
        .task {
            if DiscoverCache.month == nil {
                DiscoverCache.month = (try? await Engine.monthRecaps(1))?.first.flatMap { $0.available && !$0.seen && !Engine.monthBannerClosed($0) ? $0 : nil }
            }
            month = DiscoverCache.month ?? nil
        }
    }
}

// MARK: - Notification center

/// Read once a session (and again after what changes them): the center's unseen count, the newest
/// month and each artist's about. Sign-out empties it (SessionStore).
@MainActor enum DiscoverCache {
    static var unseen: Int?
    static var month: MonthRecap??
    static var about: [String: ArtistAbout] = [:]

    static func clear() { unseen = nil; month = nil; about = [:] }
}

/// Home's bell: the notification center, with a badge for the entries since the last look.
struct InboxButton: View {
    @State private var unseen = 0

    var body: some View {
        NavigationLink { InboxView() } label: {
            Image(systemName: "bell")
                .font(.inter(size: 18, weight: .semibold))
                .foregroundStyle(.primary)
                .frame(width: 44, height: 44)
                .glassCircle(interactive: true)
                .overlay(alignment: .topTrailing) {
                    // A small count on the bell's shoulder, as on the other hosts; 9+ past nine.
                    if unseen > 0 {
                        Text(verbatim: unseen > 9 ? "9+" : "\(unseen)")
                            .font(.inter(size: 9, weight: .bold))
                            .foregroundStyle(.white)
                            .padding(.horizontal, 3)
                            .frame(minWidth: 14, minHeight: 14)
                            .background(Palette.accent, in: Capsule())
                            .offset(x: -4, y: 4)
                            .transition(.scale.combined(with: .opacity))
                    }
                }
                .animation(.snappy, value: unseen)
        }
        .buttonStyle(.plain)
        .accessibilityLabel(unseen > 0 ? Text("New notifications: \(unseen)") : Text("Notifications"))
        .task { // the kept count on return from the list, which clears it
            if DiscoverCache.unseen == nil { DiscoverCache.unseen = (try? await Engine.inbox())?.unseen }
            unseen = DiscoverCache.unseen ?? 0
        }
    }
}

/// The notification center: new releases of the artists the account follows, as Deezer words them.
/// What came since the last look stays marked while the page shows; the look is recorded at once.
struct InboxView: View {
    @State private var inbox: Inbox?
    @State private var errorText: String?

    var body: some View {
        Group {
            if let errorText {
                ContentUnavailableMessage(systemImage: "bell.slash", title: "Notifications", message: errorText,
                                          retry: { Task { await load() } })
            } else if let inbox, inbox.items.isEmpty {
                ContentUnavailableMessage(systemImage: "bell", title: "Notifications",
                                          message: String(localized: "You currently have no notifications."))
            } else if let inbox {
                List(inbox.items) { n in
                    if let item = n.linked {
                        NavigationLink { item.destination } label: { InboxRow(item: n) }
                    } else {
                        InboxRow(item: n)
                    }
                }
                .listStyle(.plain)
            } else {
                ProgressView()
            }
        }
        .navigationTitle("Notifications")
        .task { if inbox == nil { await load() } }
        .refreshable { await load() }
    }

    private func load() async {
        do {
            let i = try await Engine.inbox()
            inbox = i
            errorText = nil
            DiscoverCache.unseen = 0
            if i.unseen > 0 { await Engine.inboxSeen() }
        } catch {
            if inbox == nil { errorText = error.localizedDescription }
        }
    }
}

private struct InboxRow: View {
    let item: InboxItem
    var body: some View {
        HStack(spacing: 12) {
            RemoteArtwork(url: item.picture ?? "", cornerRadius: 6).frame(width: 46, height: 46)
            VStack(alignment: .leading, spacing: 2) {
                if let f = item.footer, !f.isEmpty { Text(verbatim: f).font(.inter(.caption)).foregroundStyle(.secondary).lineLimit(1) }
                Text(verbatim: item.title).font(.inter(.body)).lineLimit(2)
                if let s = item.subtitle, !s.isEmpty { Text(verbatim: s).font(.inter(.caption)).foregroundStyle(.secondary).lineLimit(1) }
            }
            Spacer()
            if !item.read { Circle().fill(Palette.accent).frame(width: 8, height: 8).accessibilityHidden(true) }
        }
        .accessibilityElement(children: .combine)
        .accessibilityValue(item.read ? Text(verbatim: "") : Text("New"))
    }
}

// MARK: - Deezer's web features

/// Home's tiles for the music quizzes and the playlist made with AI.
struct WebFeatureTiles: View {
    @Environment(\.openWebPage) private var openWebPage

    var body: some View {
        HStack(spacing: 12) {
            tile("questionmark.bubble", "Music quizzes", "Test your music knowledge!", WebPage(kind: "quiz"))
            tile("sparkles", "Playlist with AI", "Generate a playlist with words", WebPage(kind: "aiplaylist"))
        }
        .padding(.horizontal, 20)
    }

    private func tile(_ symbol: String, _ title: LocalizedStringKey, _ text: LocalizedStringKey, _ page: WebPage) -> some View {
        Button { openWebPage(page) } label: {
            VStack(alignment: .leading, spacing: 4) {
                Image(systemName: symbol).font(.inter(.title3)).foregroundStyle(Palette.accent)
                Text(title).font(.inter(.subheadline).weight(.semibold)).foregroundStyle(.primary)
                Text(text).font(.inter(.caption)).foregroundStyle(.secondary).lineLimit(2)
            }
            .frame(maxWidth: .infinity, alignment: .leading)
            .padding(12)
            .glassCard(cornerRadius: 12, interactive: true)
        }
        .buttonStyle(.plain)
    }
}

// MARK: - Flow's moods, genres and tuner

/// Flow's moods and genres, each a tap to play as Flow; the tuner at the end picks each one's genres.
struct FlowMoodRow: View {
    @EnvironmentObject private var player: PlayerController
    @State private var moods: [FlowMood] = []
    @State private var tuning = false

    var body: some View {
        VStack(spacing: 0) {
            if !moods.isEmpty {
                ScrollView(.horizontal, showsIndicators: false) {
                    HStack(spacing: 8) {
                        ForEach(moods) { m in
                            Button(m.title) {
                                player.playFetched { (try? await Engine.flow(m.id)) ?? [] }
                            }
                        }
                        Button { tuning = true } label: { Image(systemName: "slider.horizontal.3") }
                            .accessibilityLabel(Text("Tune this Flow"))
                    }
                    .glassButton()
                    .padding(.horizontal, 20)
                }
                .sheet(isPresented: $tuning) { FlowTuneSheet(moods: moods) }
            }
        }
        .task { if moods.isEmpty { moods = await Engine.flowMoods() } }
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
        NavigationStack {
            List {
                Section {
                    Picker("Flow", selection: $flow) {
                        ForEach(moods) { Text(verbatim: $0.title).tag($0.id) }
                    }
                } footer: {
                    Text("Select genres for Flow \(moods.first { $0.id == flow }?.title ?? "")")
                }
                if let genres {
                    if genres.isEmpty { Text("Not available right now.").foregroundStyle(.secondary) }
                    ForEach(genres) { g in
                        Toggle(isOn: Binding(get: { changed[g.id] ?? g.on }, set: { changed[g.id] = $0 })) {
                            VStack(alignment: .leading, spacing: 2) {
                                Text(verbatim: g.title)
                                if let a = g.artists, !a.isEmpty {
                                    Text(verbatim: a.joined(separator: ", ")).font(.inter(.caption)).foregroundStyle(.secondary).lineLimit(1)
                                }
                            }
                        }
                        .tint(Palette.accent)
                    }
                } else {
                    ProgressView().frame(maxWidth: .infinity)
                }
            }
            .navigationTitle("Tune this Flow")
            .navigationBarTitleDisplayMode(.inline)
            .toolbar {
                ToolbarItem(placement: .topBarLeading) {
                    Button("Reset") {
                        Task {
                            if await Engine.setFlowTuning(flow, [:], reset: true) {
                                changed = [:]
                                genres = await Engine.flowTuning(flow)
                            }
                        }
                    }
                }
                ToolbarItem(placement: .confirmationAction) {
                    Button("Save") {
                        let set = changed
                        Task { if await Engine.setFlowTuning(flow, set) { dismiss() } }
                    }
                    .disabled(changed.isEmpty)
                }
            }
            .task(id: flow) {
                let f = flow
                changed = [:]
                genres = nil
                let g = await Engine.flowTuning(f)
                guard f == flow else { return } // another Flow was picked meanwhile
                genres = g
            }
        }
        .presentationDetents([.medium, .large])
    }
}

// MARK: - Artist, track, settings

/// An artist page's next concerts (Deezer's page on a tap) and biography (a few lines, all on a tap).
struct ArtistAboutSection: View {
    let artistID: String
    @Environment(\.openURL) private var openURL
    @State private var concerts: [Concert] = []
    @State private var bio = ""
    @State private var open = false

    var body: some View {
        VStack(alignment: .leading, spacing: 12) {
            if !concerts.isEmpty {
                SectionHeader(title: "Concerts")
                ForEach(concerts) { c in
                    Button {
                        if let u = URL(string: "https://www.deezer.com/concert/\(c.id)") { openURL(u) }
                    } label: {
                        HStack(spacing: 12) {
                            Image(systemName: "calendar").foregroundStyle(Palette.accent).frame(width: 32)
                            VStack(alignment: .leading, spacing: 2) {
                                Text(verbatim: shortDate(c.date)).font(.inter(.caption)).foregroundStyle(.secondary)
                                Text(verbatim: c.name).font(.inter(.body)).lineLimit(2)
                                if !c.place.isEmpty { Text(verbatim: c.place).font(.inter(.caption)).foregroundStyle(.secondary).lineLimit(1) }
                            }
                            Spacer()
                        }
                        .padding(.horizontal, 20)
                        .contentShape(Rectangle())
                    }
                    .buttonStyle(.plain)
                }
            }
            if !bio.isEmpty {
                SectionHeader(title: "Biography").padding(.top, concerts.isEmpty ? 0 : 12)
                Button { withAnimation(.easeInOut(duration: Motion.small)) { open.toggle() } } label: {
                    Text(verbatim: bio)
                        .font(.inter(.body))
                        .lineLimit(open ? nil : 4)
                        .multilineTextAlignment(.leading)
                        .frame(maxWidth: .infinity, alignment: .leading)
                        .padding(.horizontal, 20)
                        .contentShape(Rectangle())
                }
                .buttonStyle(.plain)
                .accessibilityHint(open ? Text("Show less") : Text("Show more"))
            }
        }
        .task(id: artistID) { // kept: coming back does not read it again
            let about: ArtistAbout?
            if let kept = DiscoverCache.about[artistID] { about = kept } else {
                about = await Engine.artistAbout(artistID)
                if let about { DiscoverCache.about[artistID] = about }
            }
            concerts = about?.concerts ?? []
            bio = plainText(about?.bio ?? "")
        }
    }
}

/// The problems a track report names, as Deezer's app offers them.
let trackProblems: [(String, LocalizedStringKey)] = [
    ("WRONG_ARTIST", "This track wasn't recorded by the artist shown."),
    ("AUDIO", "There's an audio problem."),
    ("EXPLICIT_CONTENT", "Undesirable content."),
    ("MISSING_LYRICS", "The lyrics are missing."),
    ("OTHER", "Other"),
]

/// A track menu's Report a problem: the problems, each sent to Deezer's catalog team on a tap.
struct ReportMenu: View {
    let trackID: String
    let onSent: () -> Void

    var body: some View {
        Menu {
            ForEach(trackProblems, id: \.0) { problem, label in
                Button(label) {
                    Task {
                        if await Engine.reportTrack(trackID, problem) { onSent() } else { DownloadStore.shared.setStatus(String(localized: "Try again later.")) }
                    }
                }
            }
        } label: {
            Label("Report a problem", systemImage: "exclamationmark.bubble")
        }
    }
}

/// Settings' AI-music filter, as the account has it; off while unknown.
struct AIFilterSection: View {
    @State private var state = -1 // 1 on, 0 off, -1 unknown

    var body: some View {
        Section {
            Toggle("Hide AI-generated music from search results", isOn: Binding(get: { state == 1 }, set: { on in
                state = on ? 1 : 0
                Task { if !(await Engine.setAIFilter(on)) { state = await Engine.aiFilter() } }
            }))
            .disabled(state < 0)
        } header: {
            Text("Manage AI content")
        } footer: {
            Text("AI-generated music is excluded from Flow, mixes, and Deezer playlists.")
        }
        .task { state = await Engine.aiFilter() }
    }
}

// MARK: - Music Together

/// Music Together, Deezer's Shaker: the account's groups, each with its mix (once a friend joined),
/// its group playlist, an invite link and a way out; a new group, or one joined by its link.
struct GroupsView: View {
    @State private var groups: [MusicGroup]?
    @State private var errorText: String?
    @State private var link = ""
    @State private var leaving: MusicGroup?
    @State private var failed = false

    var body: some View {
        ScrollView {
            VStack(alignment: .leading, spacing: 16) {
                HStack {
                    TextField("A group's link", text: $link)
                        .textInputAutocapitalization(.never)
                        .autocorrectionDisabled()
                        .onSubmit(join)
                    Button("Join group", action: join)
                        .disabled(link.trimmingCharacters(in: .whitespaces).isEmpty)
                }
                .padding(12)
                .glassCard(cornerRadius: 12)

                if let errorText {
                    ContentUnavailableMessage(systemImage: "person.3", title: "Music Together", message: errorText,
                                              retry: { Task { await load() } })
                } else if let groups, groups.isEmpty {
                    ContentUnavailableMessage(systemImage: "person.3", title: "Music Together",
                                              message: String(localized: "Create your first group"))
                } else if let groups {
                    ForEach(groups) { g in GroupCard(group: g, change: change) { leaving = g } }
                } else {
                    ProgressView().frame(maxWidth: .infinity)
                }
            }
            .padding(20)
        }
        .navigationTitle("Music Together")
        .toolbar {
            ToolbarItem(placement: .topBarTrailing) {
                Button {
                    Task { if await Engine.createGroup() { await load() } else { failed = true } }
                } label: { Image(systemName: "person.badge.plus") }
                    .accessibilityLabel(Text("Create a group"))
            }
        }
        .confirmationDialog(Text(verbatim: leaving?.name ?? ""), isPresented: Binding(get: { leaving != nil }, set: { if !$0 { leaving = nil } }),
                            titleVisibility: .visible, presenting: leaving) { g in
            Button("Leave the group", role: .destructive) { change("leave", g.id) }
        }
        .alert("Music Together", isPresented: $failed) {
            Button("Done", role: .cancel) {}
        } message: {
            Text("Try again later.")
        }
        .task { await load() }
        .refreshable { await load() }
    }

    private func join() {
        let l = link.trimmingCharacters(in: .whitespaces)
        guard !l.isEmpty else { return }
        link = ""
        change("join", l)
    }

    /// A change to a group (join, leave, a new mix), then the list again; a refusal says so.
    private func change(_ action: String, _ group: String) {
        Task { if await Engine.groupChange(action, group) { await load() } else { failed = true } }
    }

    private func load() async {
        do {
            groups = try await Engine.groups()
            errorText = nil
        } catch {
            if groups == nil { errorText = error.localizedDescription }
        }
    }
}

private struct GroupCard: View {
    let group: MusicGroup
    let change: (String, String) -> Void
    let leave: () -> Void
    @EnvironmentObject private var player: PlayerController

    var body: some View {
        VStack(alignment: .leading, spacing: 6) {
            Text(verbatim: group.name).font(.inter(.headline))
            Text(verbatim: (group.members ?? []).joined(separator: ", "))
                .font(.inter(.caption)).foregroundStyle(.secondary).lineLimit(2)
            if !group.ready {
                Text("The group mix comes once a friend joins.").font(.inter(.caption))
            }
            ScrollView(.horizontal, showsIndicators: false) {
                HStack(spacing: 8) {
                    if group.ready {
                        Button("Group mix") {
                            player.playFetched { await Engine.groupMix(group.id) }
                        }
                    }
                    if let p = group.playlist, !p.isEmpty {
                        NavigationLink("Group playlist") {
                            PlaylistDetailView(playlist: Playlist(id: p, name: group.name, owner: "", trackCount: 0, artworkUrl: ""))
                        }
                    }
                    if let u = URL(string: group.link) {
                        ShareLink("Invite friends", item: u)
                    }
                    if group.ready {
                        Button("New mix") { change("refresh", group.id) }
                    }
                    Button("Leave the group", role: .destructive, action: leave)
                }
                .glassButton()
                .controlSize(.small)
            }
            .padding(.top, 4)
        }
        .frame(maxWidth: .infinity, alignment: .leading)
        .padding(12)
        .glassCard(cornerRadius: 12)
    }
}
