import SwiftUI
import UniformTypeIdentifiers
import AppKit
import CoreText

@main
struct PurpleDiscApp: App {
    @StateObject private var app = AppState()
    @NSApplicationDelegateAdaptor(DockMenu.self) private var dockMenu
    @AppStorage("theme") private var theme = AppTheme.system.rawValue

    init() {
        // Inter, the UI font, bundled with its license (SIL OFL 1.1) under Resources/Fonts.
        for name in ["InterVariable"] {
            // .process may flatten the folder, so the top level is looked at too.
            if let url = Bundle.module.url(forResource: name, withExtension: "ttf", subdirectory: "Fonts")
                ?? Bundle.module.url(forResource: name, withExtension: "ttf") {
                CTFontManagerRegisterFontsForURL(url as CFURL, .process, nil)
            }
        }
    }

    var body: some Scene {
        WindowGroup("Purple Disc") {
            RootView()
                .environmentObject(app)
                .font(.custom("Inter PD", size: NSFont.systemFontSize, relativeTo: .body))
                .frame(minWidth: 940, minHeight: 600)
                .tint(DZ.accent)
                .preferredColorScheme(AppTheme(rawValue: theme)?.scheme)
                .onAppear {
                    app.start()
                    DockMenu.app = app
                }
        }
        .windowStyle(.titleBar)
        .windowToolbarStyle(.unified)
        .commands {
            // Replace the default "About Purple Disc" panel with our credits.
            CommandGroup(replacing: .appInfo) {
                Button(L("About Purple Disc")) { app.showCredits = true }
            }
            // Standard ⌘, opens our Settings sheet.
            CommandGroup(replacing: .appSettings) {
                Button(L("Settings…")) { app.showSettings = true }
                    .keyboardShortcut(",", modifiers: .command)
            }
            // Re-open the existing Deezer login flow on demand so an already
            // signed-in user can re-authenticate or switch accounts. Reuses the
            // web-login + manual-ARL sheet (beginWebLogin → DeezerLoginSheet),
            // which runs DZInit and refreshes the session on success.
            CommandGroup(after: .appSettings) {
                Button(L("Log in / Switch account…")) { app.beginWebLogin() }
            }
            // Match the platform-standard Find command: reveal Search and move
            // keyboard focus into its field even when Search is already open.
            CommandGroup(after: .textEditing) {
                Button(L("Search")) {
                    // A track list or the history: its own filter; elsewhere Search.
                    if app.hasListFilter {
                        app.listFilterRequest &+= 1
                    } else {
                        app.section = .search
                        app.searchFocusRequest &+= 1
                    }
                }
                .keyboardShortcut("f", modifiers: .command)
                .disabled(!app.loggedIn)
            }
            // Open the Up-Next editor (the play-queue sheet). Also reachable from
            // the player bar's queue button.
            CommandGroup(after: .toolbar) {
                Button(L("Up next")) { app.showQueue = true }
                    .keyboardShortcut("u", modifiers: [.command, .option])
                    .disabled(!app.loggedIn)
                // Like or unlike the playing track, and its lyrics: the keys every app uses
                // (Ctrl+L and Ctrl+Shift+L elsewhere).
                Button(app.isCurrentLiked ? L("Unlike") : L("Like")) { app.toggleLikeCurrent() }
                    .keyboardShortcut("l", modifiers: .command)
                    .disabled(!app.loggedIn || app.current == nil || app.playingEpisode)
                Button(L("Lyrics")) { app.showLyrics = true }
                    .keyboardShortcut("l", modifiers: [.command, .shift])
                    .disabled(!app.loggedIn || app.current == nil || app.playingEpisode
                              || !Core.allows(app.current?.kind ?? "track", "lyrics"))
                Toggle(L("Private session"), isOn: Binding(get: { app.isPrivate }, set: { app.setPrivate($0) }))
                    .keyboardShortcut("p", modifiers: [.command, .shift])
                Button(L("Clear queue")) { app.confirmClearQueue = true }
                    .disabled(!app.loggedIn)
                Button(L("My Deezer Year")) { app.web = WebPage(kind: "recap") }
                    .disabled(!app.loggedIn)
            }
            // Playback from the keyboard, without media keys.
            CommandMenu(L("Controls")) {
                // Space plays and pauses too (RootView), unless a field, a button or a list takes it.
                Button(app.state == .playing ? L("Pause") : L("Play")) { app.togglePause() }
                    .disabled(!app.loggedIn || app.current == nil)
                Button(L("Next")) { app.next() }
                    .keyboardShortcut(.rightArrow, modifiers: .command)
                    .disabled(!app.loggedIn || !app.canGoNext)
                Button(L("Previous")) { app.prev() }
                    .keyboardShortcut(.leftArrow, modifiers: .command)
                    .disabled(!app.loggedIn || app.current == nil)
                Divider()
                Button(L("Volume up")) { app.setVolume(min(1, app.volume + 0.1)) }
                    .keyboardShortcut(.upArrow, modifiers: .command)
                    .disabled(!app.loggedIn)
                Button(L("Volume down")) { app.setVolume(max(0, app.volume - 0.1)) }
                    .keyboardShortcut(.downArrow, modifiers: .command)
                    .disabled(!app.loggedIn)
            }
        }
    }
}

struct RootView: View {
    @EnvironmentObject var app: AppState

    var body: some View {
        Group {
            if app.loggedIn {
                NavigationSplitView {
                    Sidebar()
                } detail: {
                    DetailView()
                }
            } else if app.noInternet {
                // Launch login failed because the network is down (not a bad ARL):
                // offer a retry instead of the login gate's "expired ARL" message.
                NoInternetView()
            } else {
                LoginGate()
            }
        }
        .background(DZ.windowBG)
        // Update-available notice: small, dismissible, never blocks the UI
        // underneath it. Shown only when checkForUpdates() found a newer release.
        .overlay(alignment: .top) {
            if app.showUpdateBanner, let info = app.updateInfo {
                UpdateBanner(info: info)
                    .transition(.move(edge: .top).combined(with: .opacity))
            } else if app.loggedIn && app.offline {
                OfflineBanner()
            }
        }
        .animation(.easeOut(duration: 0.2), value: app.showUpdateBanner)
        .onAppear { SpaceKey.install(app) }
        // Download status toast, above the floating player bar. Auto-dismisses;
        // tap to dismiss early.
        .overlay(alignment: .bottom) {
            if let msg = app.downloadStatus {
                DownloadToast(message: msg)
                    .padding(.bottom, 96)
                    .transition(.move(edge: .bottom).combined(with: .opacity))
            }
        }
        .animation(.easeOut(duration: 0.2), value: app.downloadStatus)
        .sheet(isPresented: $app.showLoginWeb) { DeezerLoginSheet() }
        .sheet(isPresented: $app.showCredits) { CreditsView() }
        .sheet(isPresented: $app.showSettings) { SettingsView() }
        .sheet(isPresented: $app.showLyrics) { LyricsView(clock: app.clock) }
        .sheet(isPresented: $app.showArtist) { ArtistView() }
        .sheet(isPresented: $app.showAddToPlaylist) { AddToPlaylistSheet() }
        .sheet(isPresented: $app.showDevicePicker) { DevicePickerView() }
        .sheet(isPresented: $app.showQueue) { UpNextView() }
        .sheet(item: $app.web) { WebSheet(page: $0) }
        .alert(Text(app.notice ?? ""), item: $app.notice) { _ in
            Button(L("Done"), role: .cancel) {}
        }
        .alert(L("Clear queue?"), isPresented: $app.confirmClearQueue) {
            Button(L("Clear"), role: .destructive) { app.clearQueue() }
            Button(L("Cancel"), role: .cancel) {}
        } message: {
            Text(L("This will clear all upcoming tracks from your queue."))
        }
    }
}

/// Space plays and pauses, as in the other apps, when no text field, button or list has the
/// keyboard (they keep their own Space).
@MainActor enum SpaceKey {
    private static var installed = false
    static func install(_ app: AppState) {
        guard !installed else { return }
        installed = true
        NSEvent.addLocalMonitorForEvents(matching: .keyDown) { [weak app] e in
            guard let app, e.keyCode == 49, e.modifierFlags.intersection(.deviceIndependentFlagsMask).isEmpty,
                  app.loggedIn, app.current != nil else { return e }
            let r = NSApp.keyWindow?.firstResponder
            if r is NSText || r is NSButton || r is NSTableView || r is NSOutlineView { return e }
            app.togglePause()
            return nil
        }
    }
}

// UpdateBanner — the non-intrusive "new version available" notice surfaced by
// AppState.checkForUpdates() on launch. "Later" just dismisses it for this
// session; "Download" opens the GitHub release page (no auto-download/install).
struct UpdateBanner: View {
    @EnvironmentObject var app: AppState
    let info: UpdateInfo
    @State private var showNotes = false

    var body: some View {
        VStack(alignment: .leading, spacing: 8) {
            HStack(spacing: 10) {
                Image(systemName: "arrow.down.circle.fill")
                    .font(.inter(size: 15)).foregroundStyle(DZ.accent)
                Text(Lf("Purple Disc %@ is available", info.latest))
                    .font(.inter(size: 13, weight: .semibold)).foregroundStyle(DZ.textPri)
                Spacer()
                if !info.notes.isEmpty {
                    Button(showNotes ? L("Hide notes") : L("Release notes")) {
                        withAnimation { showNotes.toggle() }
                    }
                    .buttonStyle(.plain).font(.inter(.caption)).foregroundStyle(DZ.textSec)
                }
                Button(L("Download")) { app.openUpdateURL() }
                    .glassButton(prominent: true).tint(DZ.accent).controlSize(.small)
                Button(L("Later")) { app.dismissUpdateBanner() }
                    .buttonStyle(.plain).font(.inter(.caption)).foregroundStyle(DZ.textSec)
            }
            if showNotes {
                ScrollView {
                    Text(info.notes).font(.inter(.caption)).foregroundStyle(DZ.textSec)
                        .frame(maxWidth: .infinity, alignment: .leading)
                }
                .frame(maxHeight: 120)
            }
        }
        .padding(12)
        .frame(maxWidth: 520)
        .glassSurface(in: RoundedRectangle(cornerRadius: 8))
        .shadow(radius: 12, y: 4)
        .padding(.top, 8)
    }
}

// DownloadToast — the transient status shown while a track downloads and when
// it finishes (or fails), surfaced by AppState.download(). Tap to dismiss.
struct DownloadToast: View {
    @EnvironmentObject var app: AppState
    let message: String

    var body: some View {
        HStack(spacing: 10) {
            Image(systemName: "arrow.down.circle.fill")
                .font(.inter(size: 14)).foregroundStyle(DZ.accent)
            Text(message)
                .font(.inter(size: 12, weight: .medium)).foregroundStyle(DZ.textPri)
                .lineLimit(2)
        }
        .padding(.horizontal, 14).padding(.vertical, 10)
        .frame(maxWidth: 420)
        .glassSurface(in: Capsule())
        .shadow(radius: 10, y: 3)
        .contentShape(Capsule())
        .onTapGesture { app.dismissDownloadStatus() }
    }
}

struct LoginGate: View {
    @EnvironmentObject var app: AppState
    @State private var showManual = false

    var body: some View {
        VStack(spacing: 16) {
            Image(systemName: "heart.fill")
                .font(.inter(size: 56)).foregroundStyle(DZ.accent)
            Text("Purple Disc").font(.pageTitle).foregroundStyle(DZ.textPri)

            if app.busy {
                ProgressView(L("Logging in…")).tint(DZ.accent)
            } else {
                // Primary: open the embedded Deezer login webview. The arl cookie
                // is captured automatically once the user signs in.
                Button { app.beginWebLogin() } label: {
                    Label(L("Log in with Deezer"), systemImage: "person.crop.circle")
                        .frame(maxWidth: 260)
                }
                .glassButton(prominent: true).tint(DZ.accent).controlSize(.large)

                // Fallback: paste an ARL by hand.
                Button(showManual ? L("Hide manual ARL") : L("Enter ARL manually")) {
                    withAnimation { showManual.toggle() }
                }
                .buttonStyle(.plain).font(.inter(.callout)).foregroundStyle(DZ.textSec)

                if showManual {
                    VStack(spacing: 8) {
                        SecureField(L("Paste your ARL cookie"), text: $app.manualARL)
                            .textFieldStyle(.roundedBorder).frame(maxWidth: 320)
                            .onSubmit { app.loginWithManualARL() }
                        Button(L("Sign in")) { app.loginWithManualARL() }
                            .glassButton().tint(DZ.accent)
                            .disabled(app.manualARL.trimmingCharacters(in: .whitespaces).isEmpty)
                    }
                    .transition(.opacity)
                }

                if let e = app.loginError {
                    Text(e).foregroundStyle(.red)
                        .multilineTextAlignment(.center).frame(maxWidth: 400)
                }
            }
        }
        .frame(maxWidth: .infinity, maxHeight: .infinity)
        .background(DZ.windowBG)
    }
}

// NoInternetView — shown when the launch login fails because the network is
// unreachable (DZLoginErrorKind == 2), not because the ARL is bad. It offers a
// Retry that re-runs the launch login: a successful login opens the app, a
// repeat network failure keeps this screen, and a genuine auth failure drops to
// the login gate.
struct NoInternetView: View {
    @EnvironmentObject var app: AppState

    var body: some View {
        VStack(spacing: 18) {
            Image(systemName: "wifi.slash")
                .font(.inter(size: 52)).foregroundStyle(DZ.accent)
            Text("Purple Disc").font(.inter(size: 22, weight: .bold)).foregroundStyle(DZ.textPri)

            Text(L("No Internet Connection"))
                .font(.pageTitle).foregroundStyle(DZ.textPri)
                .multilineTextAlignment(.center)

            Text(L("Check your connection and try again."))
                .font(.inter(.title3)).foregroundStyle(DZ.textSec)
                .multilineTextAlignment(.center)
                .frame(maxWidth: 460)

            // Retry re-runs the launch login (app.busy reflects the in-flight
            // attempt, so the button shows a spinner and disables meanwhile).
            Button { app.retryLogin() } label: {
                if app.busy {
                    ProgressView().controlSize(.small).tint(.white)
                } else {
                    Label(L("Retry"), systemImage: "arrow.clockwise").frame(minWidth: 140)
                }
            }
            .glassButton(prominent: true).tint(DZ.accent).controlSize(.large)
            .disabled(app.busy)
            .padding(.top, 6)
        }
        .padding(40)
        .frame(maxWidth: .infinity, maxHeight: .infinity)
        .background(DZ.windowBG)
    }
}

// ExplicitBadge — a small boxed "E" tag drawn before a track title when the
// track carries explicit content (Track.explicit).
struct ExplicitBadge: View {
    var body: some View {
        Text("E")
            .font(.inter(size: 9, weight: .bold))
            .foregroundStyle(DZ.textSec)
            .frame(width: 14, height: 14)
            .background(DZ.textSec.opacity(0.22), in: RoundedRectangle(cornerRadius: 6))
            .accessibilityLabel(L("Explicit"))
    }
}

// MARK: - Sidebar

struct Sidebar: View {
    @EnvironmentObject var app: AppState

    var body: some View {
        VStack(spacing: 0) {
            List(selection: Binding(
                get: { app.section },
                set: { sel in
                    app.section = sel
                    switch sel {
                    case .home: app.loadHome()
                    case .liked: app.loadFavorites()
                    case .playlists: app.loadPlaylists()
                    case .charts: app.loadCharts()
                    case .flow: app.loadFlow()
                    case .history: app.loadHistory()
                    case .radio: app.loadRadio()
                    case .search, .podcasts, .months, .inbox, .together, .albums, .artists, .offline: break
                    }
                })) {
                // Home · Library (what the account keeps) · Discover (what Deezer offers), as on Windows.
                SidebarLabel(L("Home"), "house.fill", .home)
                SidebarLabel(L("Search"), "magnifyingglass", .search)
                SidebarLabel(L("Notifications"), "bell.fill", .inbox).badge(app.unseen)

                SwiftUI.Section {
                    SidebarLabel(L("Liked Songs"), "heart.fill", .liked)
                    SidebarLabel(L("Playlists"), "music.note.list", .playlists)
                    SidebarLabel(L("Albums"), "square.stack.fill", .albums)
                    SidebarLabel(L("Artists"), "music.mic", .artists)
                    SidebarLabel(L("Podcasts"), "mic.fill", .podcasts)
                    SidebarLabel(L("Offline"), "arrow.down.circle.fill", .offline)
                    SidebarLabel(L("Recently played"), "clock.arrow.circlepath", .history)
                    SidebarLabel(Core.text("recapsTitle"), "sparkles", .months)
                } header: { SidebarHeader(L("Library")) }

                SwiftUI.Section {
                    SidebarLabel("Flow", "infinity", .flow)
                    SidebarLabel(L("Charts"), "chart.bar.fill", .charts)
                    SidebarLabel(L("Live radio"), "antenna.radiowaves.left.and.right", .radio)
                    SidebarLabel(L("Music Together"), "person.3.fill", .together)
                } header: { SidebarHeader(L("Discover")) }
            }
            .listStyle(.sidebar)
            .scrollContentBackground(.hidden)
            .background(DZ.sidebarBG)

            AccountRow(userID: app.userID)
        }
        .background(DZ.sidebarBG)
        .navigationSplitViewColumnWidth(min: 210, ideal: 234, max: 280)
    }
}

struct SidebarHeader: View {
    let title: String
    init(_ t: String) { title = t }
    var body: some View {
        Text(title).font(.inter(size: 11, weight: .bold)).textCase(.uppercase).foregroundStyle(DZ.textSec)
            .accessibilityAddTraits(.isHeader)
    }
}

struct SidebarLabel: View {
    let title: String
    let symbol: String
    let tag: Section
    init(_ t: String, _ s: String, _ tag: Section) { title = t; symbol = s; self.tag = tag }

    var body: some View {
        Label {
            Text(title).font(.inter(size: 13)).foregroundStyle(DZ.textPri)
        } icon: {
            Image(systemName: symbol).foregroundStyle(DZ.accent)
        }
        .tag(tag)
    }
}

struct AccountRow: View {
    @EnvironmentObject var app: AppState
    let userID: String

    private var accountName: String {
        if let a = app.account, !a.name.isEmpty { return a.name }
        return "PurpleDisc"
    }
    private var accountSubtitle: String {
        if let a = app.account, !a.offer.isEmpty { return a.offer }
        return userID.isEmpty ? "—" : Lf("user %@", userID)
    }

    var body: some View {
        HStack(spacing: 10) {
            Image(systemName: "person.crop.circle.fill")
                .font(.inter(size: 26)).foregroundStyle(DZ.accent)
            VStack(alignment: .leading, spacing: 1) {
                Text(accountName).font(.inter(size: 13, weight: .medium))
                    .foregroundStyle(DZ.textPri).lineLimit(1)
                Text(accountSubtitle)
                    .font(.inter(size: 11)).foregroundStyle(DZ.textSec).lineLimit(1)
                // Free accounts stream full-length at standard quality (128 kbps);
                // a subtle note explains the quality cap (HiFi/HQ need Premium).
                if app.loggedIn && !app.isPremium {
                    Text(L("Free account · standard quality (128 kbps)"))
                        .font(.inter(size: 10)).foregroundStyle(DZ.accentMag).lineLimit(1)
                }
            }
            Spacer()
            // Re-open the existing Deezer login sheet to re-authenticate or
            // switch accounts (same path used at first launch).
            Button { app.beginWebLogin() } label: {
                Image(systemName: "person.crop.circle.badge.plus").foregroundStyle(DZ.textSec)
            }
            .buttonStyle(.plain).help(L("Log in / Switch account…"))
            .accessibilityLabel(L("Log in / Switch account…"))
            Button { app.showSettings = true } label: {
                Image(systemName: "gearshape").foregroundStyle(DZ.textSec)
            }
            .buttonStyle(.plain).help(L("Settings"))
            .accessibilityLabel(L("Settings"))
            Button { app.showCredits = true } label: {
                Image(systemName: "info.circle").foregroundStyle(DZ.textSec)
            }
            .buttonStyle(.plain).help(L("About Purple Disc"))
            .accessibilityLabel(L("About Purple Disc"))
        }
        .padding(.horizontal, 14).padding(.vertical, 10)
        .overlay(Divider().overlay(DZ.hairline), alignment: .top)
    }
}

// CreditsView — the About sheet, crediting the author like the TUI.
struct CreditsView: View {
    @EnvironmentObject var app: AppState

    private var version: String {
        (Bundle.main.infoDictionary?["CFBundleShortVersionString"] as? String) ?? "1.0.0"
    }

    var body: some View {
        VStack(spacing: 14) {
            Image(systemName: "heart.fill")
                .font(.inter(size: 52)).foregroundStyle(DZ.accent)
            Text("Purple Disc for Deezer").font(.pageTitle).foregroundStyle(DZ.textPri)
            Text(Lf("v%@ · Unofficial open-source client for Deezer", version))
                .font(.inter(.callout)).foregroundStyle(DZ.textSec)
            Text(L("by Scharkenberg, based on OpenDeezer by Cycl0o0")).font(.inter(.body)).foregroundStyle(DZ.accent)

            if app.loggedIn {
                Text(Lf("Signed in as %@", app.accountLabel))
                    .font(.inter(.caption)).foregroundStyle(DZ.textSec)
            }

            Divider().frame(width: 240)

            VStack(spacing: 4) {
                Text(L("Built with SwiftUI + a Go engine")).foregroundStyle(DZ.textPri)
                Text("minimp3 · dr_flac · FAAD2 · FAAC · oto · x/crypto/blowfish").foregroundStyle(DZ.textSec)
                Text(verbatim: "Code from FAAD2 is copyright (c) Nero AG, www.nero.com (GPL-2.0-or-later)").foregroundStyle(DZ.textSec)
                Text(L("Audio is decrypted and decoded on this device. Your ARL goes only to Deezer."))
                    .foregroundStyle(DZ.textSec).multilineTextAlignment(.center)
                Text(L("AGPL-3.0 · Not affiliated with Deezer.")).foregroundStyle(DZ.textSec)
            }
            .font(.inter(.caption)).frame(maxWidth: 320)

            // Manual update check — same engine call as the silent launch check,
            // but always reports a result here (including "up to date").
            VStack(spacing: 6) {
                Button {
                    app.checkForUpdates(manual: true)
                } label: {
                    Label(app.checkingUpdate ? L("Checking…") : L("Check for updates"),
                          systemImage: "arrow.triangle.2.circlepath")
                }
                .glassButton().tint(DZ.accent)
                .disabled(app.checkingUpdate)

                if let status = app.updateCheckStatus {
                    Text(status).font(.inter(.caption)).foregroundStyle(DZ.textSec)
                }
                if let info = app.updateInfo, info.hasUpdate {
                    Button(Lf("Download v%@", info.latest)) { app.openUpdateURL() }
                        .buttonStyle(.plain).font(.inter(.caption)).foregroundStyle(DZ.accent)
                }
            }
            .padding(.top, 2)

            Button(L("Done")) { app.showCredits = false }
                .glassButton(prominent: true).tint(DZ.accent).controlSize(.large)
                .padding(.top, 4)
        }
        .padding(28)
        .frame(width: 420)
        .background(DZ.windowBG)
    }
}

// MARK: - Detail routing

struct DetailView: View {
    @EnvironmentObject var app: AppState
    var body: some View {
        Group {
            switch app.section {
            case .home:
                HomeView()
            case .liked, .flow:
                TrackListScreen()
            case .charts:
                ChartsView()
            case .albums:
                FavoriteListView(kind: "album")
            case .artists:
                FavoriteListView(kind: "artist")
            case .offline:
                OfflineView()
            case .playlists:
                if !app.listOpen {
                    VStack(spacing: 0) {
                        RecapBanner().padding(.horizontal, 24).padding(.top, 12)
                        MonthBanner().padding(.horizontal, 24).padding(.top, 12)
                        PlaylistGrid(playlists: app.playlists) { app.openPlaylist($0) }
                    }
                } else {
                    TrackListScreen()
                }
            case .search:
                SearchView()
            case .podcasts:
                PodcastsView()
            case .radio:
                RadioView()
            case .history:
                RecentlyPlayedView()
            case .months:
                MonthsView()
            case .inbox:
                InboxView()
            case .together:
                GroupsView()
            }
        }
        .background(DZ.windowBG)
        .overlay { if app.busy { ProgressView().controlSize(.large).tint(DZ.accent) } }
        // Floating player bar, confined to the detail column (not the sidebar).
        .overlay(alignment: .bottom) {
            PlayerBar().padding(.horizontal, 12).padding(.bottom, 12)
        }
    }
}

// MARK: - Hero + track list

struct TrackListScreen: View {
    @EnvironmentObject var app: AppState
    // The list's filter and sort (the engine's, over the list as it last fetched it); nil shows
    // the list as it came. Cmd+F reaches the field.
    @State private var query = ""
    @State private var sort = ""
    @State private var shown: [Track]?

    var body: some View {
        ScrollView {
            VStack(spacing: 0) {
                HeroHeader()
                if let shown, shown.isEmpty, !query.isEmpty {
                    NoMatch(text: query) { query = "" }
                } else {
                    // Unfiltered, the account's own playlist can be put in another order.
                    TrackTable(tracks: shown ?? app.tracks,
                               onMove: shown == nil && app.listIsOwn && app.listKey.hasPrefix("playlist:")
                                   ? { app.moveInOpenPlaylist(from: $0, to: $1) } : nil)
                }
                // An album's other versions (deluxe, live, ...), under its tracks.
                if app.listDownloadKind == .album { AlbumVersions(albumID: app.listDownloadID).padding(.top, 12) }
            }
            .padding(.bottom, 96) // clear the floating player bar
        }
        .rowsSwipe()
        .scrollContentBackground(.hidden)
        .background(DZ.windowBG)
        .modifier(ListArrange(enabled: !app.listKey.isEmpty, query: $query, sort: $sort, focusRequest: app.listFilterRequest))
        // Each list starts unfiltered, in the sort it was left with (the engine keeps it for every host).
        .onAppear { sort = app.listKey.isEmpty ? "" : Core.listSort(app.listKey) }
        .onChanged(of: app.listKey) { _, _ in query = ""; sort = app.listKey.isEmpty ? "" : Core.listSort(app.listKey); shown = nil }
        .onChanged(of: sort) { _, new in if !app.listKey.isEmpty { Core.setListSort(app.listKey, new) } }
        // The rows' count and first id too: an unlike or a refresh filters again.
        .task(id: app.listKey + "\u{1}" + query + "\u{1}" + sort + "\u{1}\(app.tracks.count)\u{1}" + (app.tracks.first?.id ?? "")) {
            let (list, text, by) = (app.listKey, query.trimmingCharacters(in: .whitespaces), sort)
            guard !list.isEmpty, !(text.isEmpty && by.isEmpty) else { shown = nil; return }
            let ids = await Task.detached { Core.filterIds(list, text, by) }.value
            guard !Task.isCancelled else { return } // typed on since: that read shows
            shown = Core.inOrder(app.tracks, ids) { $0.id }
        }
    }
}

/// A filter that kept nothing: what was typed, and a way back to the whole list.
struct NoMatch: View {
    let text: String
    let clear: () -> Void

    var body: some View {
        VStack(spacing: 8) {
            Text(String(format: L("Nothing matches \"%@\"."), text)).foregroundStyle(DZ.textSec)
            Button(L("Clear"), action: clear)
        }
        .frame(maxWidth: .infinity).padding(.top, 40)
    }
}

/// A list's search field and sort menu (the engine's sort keys, in its order).
struct ListArrange: ViewModifier {
    let enabled: Bool
    @Binding var query: String
    @Binding var sort: String
    // Cmd+F on the list (AppState.listFilterRequest): the field takes the keyboard.
    let focusRequest: Int
    static let sorts: [(String, String)] = [("", L("Default order")), ("title", L("Title A–Z")), ("artist", L("Artist A–Z")),
                                            ("album", L("Album A–Z")), ("added", L("Recently added")), ("length", L("Length"))]

    func body(content: Content) -> some View {
        if enabled {
            content
                .searchable(text: $query, placement: .toolbar, prompt: L("Search in this list"))
                .searchFocus(on: focusRequest)
                .toolbar {
                    Picker(L("Sort"), selection: $sort) {
                        ForEach(Self.sorts, id: \.0) { Text(verbatim: $0.1).tag($0.0) }
                    }
                }
        } else {
            content
        }
    }
}

struct HeroHeader: View {
    @EnvironmentObject var app: AppState
    // The list cover's dominant color, laid over its blurred artwork.
    @State private var wash: Color?
    @State private var editing = false

    private var subtitle: String {
        app.listIsLiked ? Lp("%d songs", app.tracks.count) : app.listSubtitle
    }

    var body: some View {
        ZStack(alignment: .bottomLeading) {
            // Ambient backdrop: blurred artwork (playlist/album) or the accent (liked), into the page.
            Group {
                if app.listIsLiked || app.listArtwork.isEmpty {
                    LinearGradient(colors: [DZ.accent.opacity(0.6), DZ.windowBG], startPoint: .top, endPoint: .bottom)
                } else {
                    CoverFill(url: app.listArtwork, px: 250) { DZ.accent } // blurred: a small one does
                    .blur(radius: 60)
                    .overlay(LinearGradient(
                        colors: [wash ?? DZ.accent.opacity(0.30), .clear, DZ.windowBG],
                        startPoint: .top, endPoint: .bottom))
                    .animation(.easeInOut(duration: Motion.cover), value: wash)
                }
            }
            .frame(height: 280).clipped()
            // Let the ambient artwork bleed up under the Liquid Glass toolbar.
            .extendsUnderToolbar()

            if app.section == .playlists && app.listOpen {
                Button { app.loadPlaylists() } label: { Label(L("Playlists"), systemImage: "chevron.left") }
                    .glassButton()
                    .padding(16)
                    .frame(maxHeight: .infinity, alignment: .topLeading)
            }
            HStack(alignment: .bottom, spacing: 22) {
                heroArt
                VStack(alignment: .leading, spacing: 8) {
                    Text(app.listTitle)
                        .font(.pageTitle).foregroundStyle(DZ.textPri)
                        .lineLimit(2)
                    Text(subtitle)
                        .font(.inter(.title3)).foregroundStyle(DZ.textPri.opacity(0.9))
                    HStack(spacing: 12) {
                        Button { app.playAll() } label: {
                            Label(L("Play"), systemImage: "play.fill")
                        }
                        .glassButton(prominent: true).tint(DZ.accent)
                        // The page's own menu, between Play and Shuffle: play next, add to queue,
                        // add to a playlist, a quiz on a playlist.
                        if let kind = app.listDownloadKind {
                            Menu {
                                ItemMenu(kind: kind == .album ? "album" : "playlist", id: app.listDownloadID,
                                         name: app.listTitle, artworkUrl: app.listArtwork)
                            } label: {
                                Image(systemName: "ellipsis")
                            }
                            .menuIndicator(.hidden)
                            .glassButton()
                            .help(L("More"))
                            .accessibilityLabel(L("More"))
                        }
                        Button { app.shuffleAll() } label: {
                            Label(L("Shuffle"), systemImage: "shuffle")
                        }
                        .glassButton()
                        if app.listIsOwn, app.listDownloadKind == .playlist {
                            Button { editing = true } label: { Label(L("Edit details"), systemImage: "pencil") }
                                .glassButton()
                        }
                        // Download the whole album / playlist (premium-only, gated
                        // like the single-track download). Shown only on a
                        // downloadable list (album / playlist), not Liked / Flow.
                        if let kind = app.listDownloadKind {
                            let fav = kind == .album ? "album" : "playlist"
                            if !app.listIsOwn {
                                Button { app.toggleFavorite(fav, app.listDownloadID) } label: {
                                    Image(systemName: app.isFavorite(fav, app.listDownloadID) ? "heart.fill" : "heart")
                                        .symbolReplaces()
                                        .symbolBounces(app.isFavorite(fav, app.listDownloadID))
                                }
                                .glassButton()
                                .tint(app.isFavorite(fav, app.listDownloadID) ? DZ.accent : nil)
                                .help(app.isFavorite(fav, app.listDownloadID) ? L("Remove from favorites") : L("Add to favorites"))
                            }
                            Button { app.downloadCurrentList() } label: {
                                Label(kind == .album ? L("Download album") : L("Download playlist"),
                                      systemImage: "arrow.down.circle")
                            }
                            .glassButton()
                            .disabled(!app.isPremium)
                            .help(app.isPremium ? L("Download")
                                                : L("Requires a paid Deezer plan"))
                            if let link = deezerLink(kind == .album ? "album" : "playlist", app.listDownloadID) {
                                ShareLink(item: link, subject: Text(app.listTitle)) {
                                    Label(L("Share…"), systemImage: "square.and.arrow.up")
                                }
                                .glassButton()
                            }
                        }
                    }
                    .controlSize(.large)
                    .padding(.top, 4)
                }
                Spacer()
            }
            .padding(24)
        }
        .task(id: app.listArtwork) {
            let w = await coverWash(app.listArtwork)
            guard !Task.isCancelled else { return } // another list's cover since
            wash = w
        }
        .sheet(isPresented: $editing) { PlaylistEditSheet(playlistID: app.listDownloadID) }
    }

    @ViewBuilder private var heroArt: some View {
        if app.listIsLiked || app.listArtwork.isEmpty {
            RoundedRectangle(cornerRadius: 6)
                .fill(DZ.accent)
                .frame(width: 168, height: 168)
                .overlay(Image(systemName: app.listHeroSymbol).font(.inter(size: 56)).foregroundStyle(.white))
                .shadow(radius: 18, y: 8)
        } else {
            Artwork(url: app.listArtwork, size: 168, radius: 6)
                .shadow(radius: 18, y: 8)
        }
    }
}

struct TrackTable: View {
    @EnvironmentObject var app: AppState
    let tracks: [Track]
    /// Takes rows dragged to another place (macOS 27); nil: they stay.
    var onMove: ((IndexSet, Int) -> Void)? = nil

    // A row by its place: a track twice is two rows.
    private struct Row: Identifiable {
        let index: Int
        let track: Track
        var id: Int { index }
    }

    var body: some View {
        let rows = tracks.enumerated().map { Row(index: $0.offset, track: $0.element) }
        LazyVStack(spacing: 0) {
            // column header
            HStack(spacing: 12) {
                Text("#").frame(width: 28, alignment: .center)
                Text(L("Title")).frame(maxWidth: .infinity, alignment: .leading)
                Text(L("Album")).frame(maxWidth: .infinity, alignment: .leading)
                Text(L("Time")).frame(width: 56, alignment: .trailing)
            }
            .font(.inter(size: 11, weight: .semibold)).textCase(.uppercase)
            .foregroundStyle(DZ.textSec)
            .padding(.horizontal, 24).padding(.vertical, 6)
            Divider().overlay(DZ.hairline)

            ForEach(rows) { row in
                VStack(spacing: 0) {
                    TrackRowView(index: row.index, track: row.track,
                                 isCurrent: app.current?.id == row.track.id) {
                        app.play(row.track, in: tracks, at: row.index)
                    }
                    Divider().overlay(DZ.hairline).padding(.leading, 24)
                }
            }
            .rowsMove()
        }
        .reorders(Row.self, ids: rows.map(\.id), enabled: onMove != nil) { onMove?($0, $1) }
    }
}

struct TrackRowView: View {
    @EnvironmentObject var app: AppState
    let index: Int
    let track: Track
    let isCurrent: Bool
    let onPlay: () -> Void
    @State private var hover = false
    @State private var details = false

    var body: some View {
        HStack(spacing: 12) {
            ZStack {
                if isCurrent {
                    Image(systemName: "waveform").foregroundStyle(DZ.accent)
                        .symbolPlays(app.state == .playing)
                } else if hover {
                    Image(systemName: "play.fill").foregroundStyle(DZ.textPri)
                } else {
                    Text("\(index + 1)").foregroundStyle(DZ.textSec)
                }
            }
            .frame(width: 28)

            Artwork(url: track.artworkUrl, size: 36, radius: 6)
            VStack(alignment: .leading, spacing: 1) {
                HStack(spacing: 5) {
                    if track.explicit { ExplicitBadge() }
                    Text(track.name).lineLimit(1)
                        .foregroundStyle(isCurrent ? DZ.accent : DZ.textPri)
                        .fontWeight(isCurrent ? .semibold : .regular)
                    if app.isOffline(track) { OfflineBadge() }
                }
                Text(track.artistLine).font(.inter(.caption)).foregroundStyle(DZ.textSec).lineLimit(1)
                if app.listKey == "liked", let at = track.addedAt, at > 0 {
                    Text(Lf("Liked on %@", Date(timeIntervalSince1970: TimeInterval(at)).formatted(date: .abbreviated, time: .omitted)))
                        .font(.inter(.caption2)).foregroundStyle(DZ.textSec).lineLimit(1)
                }
            }
            .frame(maxWidth: .infinity, alignment: .leading)

            Text(track.albumName).foregroundStyle(DZ.textSec).lineLimit(1)
                .frame(maxWidth: .infinity, alignment: .leading)
            HeartButton(on: app.isLiked(track)) { app.toggleLike(track) }
                .opacity(app.isLiked(track) || hover ? 1 : 0)
            Text(track.durationText).foregroundStyle(DZ.textSec)
                .frame(width: 56, alignment: .trailing)
        }
        .font(.inter(size: 13))
        .padding(.horizontal, 24).padding(.vertical, 7)
        .background(isCurrent ? DZ.nowTint : (hover ? Color.white.opacity(0.05) : .clear))
        .contentShape(Rectangle())
        .onTapGesture(perform: onPlay)
        // VoiceOver and the keyboard start it too: a button, Return when focused.
        .accessibilityElement(children: .combine)
        .accessibilityAddTraits(.isButton)
        .accessibilityAction { onPlay() }
        .focusable()
        .onKey(.enter) { onPlay() }
        .onHover { h in withAnimation(.easeOut(duration: 0.12)) { hover = h } }
        // Two fingers on the trackpad: like one way, queue the other.
        .swipeActions(edge: .trailing) {
            if app.hasHeart(track) {
                Button { app.toggleLike(track) } label: {
                    Label(app.isLiked(track) ? L("Unlike") : L("Like"), systemImage: app.isLiked(track) ? "heart.slash" : "heart")
                }
                .tint(DZ.accent)
            }
        }
        .swipeActions(edge: .leading) {
            Button { app.addToQueue(track) } label: { Label(L("Add to queue"), systemImage: "text.append") }
                .tint(.blue)
        }
        .sheet(isPresented: $details) { TrackDetailsSheet(trackID: track.id) }
        .contextMenu {
            Button { onPlay() } label: { Label(L("Play"), systemImage: "play.fill") }
            // Up-Next edits: splice after the playing row, or append to the end.
            Button { app.playNext(track) } label: {
                Label(L("Play next"), systemImage: "text.line.first.and.arrowtriangle.forward")
            }
            Button { app.addToQueue(track) } label: {
                Label(L("Add to queue"), systemImage: "text.append")
            }
            Divider()
            Button { app.beginAddToPlaylist(track) } label: {
                Label(L("Add to playlist…"), systemImage: "text.badge.plus")
            }
            // On the account's own playlist, its rows can leave it (as iOS).
            if app.listIsOwn, app.listKey.hasPrefix("playlist:") {
                Button { app.removeFromOpenPlaylist(track) } label: {
                    Label(L("Remove from playlist"), systemImage: "minus.circle")
                }
                // Reorder: one place up or down, sent to Deezer as the playlist's new order.
                Button { app.moveInOpenPlaylist(track, by: -1) } label: { Label(L("Move up"), systemImage: "arrow.up") }
                    .disabled(app.tracks.first?.id == track.id)
                Button { app.moveInOpenPlaylist(track, by: 1) } label: { Label(L("Move down"), systemImage: "arrow.down") }
                    .disabled(app.tracks.last?.id == track.id)
            }
            Button { app.toggleLike(track) } label: {
                Label(app.isLiked(track) ? L("Unlike") : L("Like"),
                      systemImage: app.isLiked(track) ? "heart.fill" : "heart")
            }
            Divider()
            // Downloads are premium-only. Disabled (not hidden) so free-plan
            // users see why via the help tooltip.
            Button { app.download(track) } label: {
                Label(L("Download"), systemImage: "arrow.down.circle")
            }
            .disabled(!app.isPremium)
            .help(app.isPremium ? L("Download") : L("Requires a paid Deezer plan"))
            // Cache the track for zero-network playback (premium-only, same gate).
            Button { app.downloadForOffline(track) } label: {
                Label(L("Keep offline"), systemImage: Symbols.keepOffline)
            }
            .disabled(!app.isPremium)
            .help(app.isPremium ? L("Keep offline") : L("Requires a paid Deezer plan"))
            Divider()
            if let link = deezerLink("track", track.id) {
                ShareLink(item: link, subject: Text(track.name)) { Label(L("Share…"), systemImage: "square.and.arrow.up") }
                CopyLinkButton(link: link)
            }
            if !track.isLive && !track.isEpisode {
                Button { details = true } label: { Label(L("Track details"), systemImage: "info.circle") }
                Button { app.togglePin("Track", track.id) } label: {
                    Label(app.isPinned("Track", track.id) ? L("Unpin from Home") : L("Pin to Home"), systemImage: "pin")
                }
                Button { app.ban("track", track.id) } label: {
                    Label(L("Don't recommend this track"), systemImage: "hand.thumbsdown")
                }
            }
            // Start a "song radio" mix seeded from this track (loads + plays it
            // through the same code path Flow uses).
            Button { app.startTrackRadio(track) } label: {
                Label(L("Start radio"), systemImage: "dot.radiowaves.left.and.right")
            }
            if let aid = track.artists.first?.id {
                Button { app.openArtist(aid) } label: {
                    Label(L("Go to artist"), systemImage: "music.mic")
                }
            }
            if let alb = track.albumId, !alb.isEmpty, app.listKey != "album:" + alb {
                Button {
                    app.goToAlbum(Album(id: alb, name: track.albumName, artists: track.artists, artworkUrl: track.artworkUrl))
                } label: {
                    Label(L("Go to album"), systemImage: "square.stack")
                }
            }
            if !track.isLive { ReportMenu(trackID: track.id) }
        }
    }
}

// MARK: - Library grid

struct PlaylistGrid: View {
    @EnvironmentObject var app: AppState
    let playlists: [Playlist]
    let onOpen: (Playlist) -> Void
    private let cols = [GridItem(.adaptive(minimum: 170, maximum: 200), spacing: 20)]

    // Text buffers for the create / rename prompts.
    @State private var createText = ""
    @State private var renameText = ""

    var body: some View {
        ScrollView {
            HStack {
                Text(L("Playlists")).font(.pageTitle)
                    .foregroundStyle(DZ.textPri)
                Spacer()
                Button { createText = ""; app.showCreatePlaylist = true } label: {
                    Label(L("New playlist"), systemImage: "plus")
                }
                .glassButton().tint(DZ.accent)
                Button {
                    let panel = NSOpenPanel()
                    panel.allowedContentTypes = [.commaSeparatedText]
                    if panel.runModal() == .OK, let u = panel.url { app.importPlaylist(u) }
                } label: {
                    Label(Core.text("importPlaylist"), systemImage: "square.and.arrow.down")
                }
                .glassButton()
            }
            .frame(maxWidth: .infinity, alignment: .leading)
            .padding(.horizontal, 24).padding(.top, 20)

            LazyVGrid(columns: cols, spacing: 24) {
                ForEach(playlists) { p in
                    PlaylistCard(playlist: p) { onOpen(p) }
                }
            }
            .padding(.horizontal, 24).padding(.top, 8).padding(.bottom, 96)
        }
        .scrollContentBackground(.hidden)
        .background(DZ.windowBG)
        // Create
        .alert(L("New playlist"), isPresented: $app.showCreatePlaylist) {
            TextField(L("Playlist name"), text: $createText)
            Button(L("Create")) { app.createPlaylist(title: createText) }
                .disabled(createText.trimmingCharacters(in: .whitespaces).isEmpty)
            Button(L("Cancel"), role: .cancel) {}
        } message: { Text(L("Name your new playlist.")) }
        // Rename
        .alert(L("Rename playlist"), item: $app.renameTarget) { p in
            TextField(L("Playlist name"), text: $renameText)
            Button(L("Save")) { app.renamePlaylist(p, to: renameText) }
                .disabled(renameText.trimmingCharacters(in: .whitespaces).isEmpty)
            Button(L("Cancel"), role: .cancel) {}
        } message: { _ in Text(L("Enter a new name.")) }
        .onChanged(of: app.renameTarget) { _, p in renameText = p?.name ?? "" }
        // Delete (confirm)
        .confirmationDialog(
            Lf("Delete “%@”?", app.deleteTarget?.name ?? ""), item: $app.deleteTarget, titleVisibility: .visible) { p in
            Button(L("Delete"), role: .destructive) { app.deletePlaylist(p) }
            Button(L("Cancel"), role: .cancel) {}
        } message: { _ in Text(L("This can't be undone.")) }
        // Clean up (confirm): the engine's question.
        .confirmationDialog(
            app.cleanupAsk?.playlist.name ?? "", item: $app.cleanupAsk, titleVisibility: .visible) { a in
            Button(Core.text("cleanUp"), role: .destructive) { app.cleanUp(a) }
            Button(L("Cancel"), role: .cancel) {}
        } message: { a in Text(a.found.question ?? "") }
    }
}

struct PlaylistCard: View {
    @EnvironmentObject var app: AppState
    let playlist: Playlist
    let onOpen: () -> Void
    @State private var hover = false

    var body: some View {
        Button(action: onOpen) {
            VStack(alignment: .leading, spacing: 8) {
                ZStack(alignment: .bottomTrailing) {
                    Artwork(url: playlist.artworkUrl, size: 170, radius: 8)
                        .shadow(radius: 6, y: 4)
                    if hover {
                        Circle().fill(DZ.accent).frame(width: 40, height: 40)
                            .overlay(Image(systemName: "play.fill").foregroundStyle(.white))
                            .shadow(radius: 4).padding(10)
                            .transition(.scale.combined(with: .opacity))
                    }
                }
                Text(playlist.name).font(.inter(size: 13, weight: .medium))
                    .foregroundStyle(DZ.textPri).lineLimit(1)
                Text(Lp("%d tracks", playlist.trackCount)).font(.inter(.caption)).foregroundStyle(DZ.textSec)
            }
        }
        .buttonStyle(.plain)
        .scaleEffect(hover ? 1.03 : 1)
        .onHover { h in withAnimation(.easeOut(duration: 0.15)) { hover = h } }
        .contextMenu {
            Button { onOpen() } label: { Label(L("Open"), systemImage: "play.fill") }
            ItemMenu(kind: "playlist", id: playlist.id, name: playlist.name, artworkUrl: playlist.artworkUrl)
            // Only the account's own: Deezer refuses to change a followed playlist.
            if app.favoriteKeys.contains("own:" + playlist.id) {
                Button { app.beginRename(playlist) } label: { Label(L("Rename…"), systemImage: "pencil") }
                Button { app.beginCleanup(playlist) } label: { Label(Core.text("cleanUp"), systemImage: "sparkles") }
                Button(role: .destructive) { app.deleteTarget = playlist } label: {
                    Label(L("Delete…"), systemImage: "trash")
                }
            }
        }
    }
}

// MARK: - Search

struct SearchView: View {
    @EnvironmentObject var app: AppState
    @FocusState private var searchFocused: Bool
    /// The kind of results shown: all, or one ("track", "artist", "album", "station", "playlist").
    @State private var only = ""

    private func shows(_ kind: String) -> Bool { only.isEmpty || only == kind }
    /// A result opened: the account's search history keeps it.
    private func picked(_ type: String, _ id: String) { Core.addSearchHistory(type, id) }

    var body: some View {
        VStack(spacing: 0) {
            HStack {
                Image(systemName: "magnifyingglass").foregroundStyle(DZ.textSec)
                TextField(L("Search tracks, albums, playlists"), text: $app.query)
                    .textFieldStyle(.plain).foregroundStyle(DZ.textPri)
                    .focused($searchFocused)
                    .onSubmit { app.runSearch() }
            }
            .padding(12)
            .glassSurface(in: RoundedRectangle(cornerRadius: 12))
            .padding(.horizontal, 24).padding(.top, 18).padding(.bottom, 10)

            if app.query.trimmingCharacters(in: .whitespaces).isEmpty {
                ScrollView { SearchHistoryView() }
            } else {
            Picker(L("Filter"), selection: $only) {
                Text(L("All")).tag("")
                Text(L("Tracks")).tag("track")
                Text(L("Artists")).tag("artist")
                Text(L("Albums")).tag("album")
                Text(L("Stations")).tag("station")
                Text(L("Playlists")).tag("playlist")
            }
            .pickerStyle(.segmented)
            .labelsHidden()
            .padding(.horizontal, 24).padding(.bottom, 6)
            List {
                if let best = app.searchBest, only.isEmpty {
                    searchSection(L("Top result")) { topResult(best) }
                }
                if !app.searchTracks.isEmpty && shows("track") {
                    searchSection(L("Tracks")) {
                        ForEach(Array(app.searchTracks.enumerated()), id: \.element.id) { i, t in
                            TrackRowView(index: i, track: t,
                                         isCurrent: app.current?.id == t.id) {
                                picked("Track", t.id)
                                app.playFromSearch(t, in: app.searchTracks, at: i)
                            }
                            .listRowInsets(EdgeInsets())
                            .listRowBackground(Color.clear)
                        }
                    }
                }
                if !app.searchArtists.isEmpty && shows("artist") {
                    searchSection(L("Artists")) {
                        ForEach(app.searchArtists) { ar in
                            CompactRow(url: ar.artworkUrl, title: ar.name,
                                       sub: ar.nbFans > 0 ? Lp("%d fans", ar.nbFans) : L("Artist"),
                                       favorite: ("artist", ar.id), menu: ("artist", ar.id)) {
                                picked("Artist", ar.id)
                                app.openArtist(ar.id)
                            }
                        }
                    }
                }
                if !app.searchAlbums.isEmpty && shows("album") {
                    searchSection(L("Albums")) {
                        ForEach(app.searchAlbums) { a in
                            CompactRow(url: a.artworkUrl, title: a.name, sub: a.artistLine, favorite: ("album", a.id), menu: ("album", a.id)) {
                                picked("Album", a.id)
                                app.openAlbum(a)
                            }
                        }
                    }
                }
                if !app.searchStations.isEmpty && shows("station") {
                    searchSection(L("Stations")) {
                        ForEach(app.searchStations) { s in
                            CompactRow(url: s.picture ?? "", title: s.name,
                                       sub: s.canPlay ? (s.country ?? "") : L("This station can't be played."),
                                       favorite: ("livestream", s.id), menu: ("livestream", s.id)) {
                                app.playStation(s, in: app.searchStations)
                            }
                        }
                    }
                }
                if !app.searchPlaylists.isEmpty && shows("playlist") {
                    searchSection(L("Playlists")) {
                        ForEach(app.searchPlaylists) { p in
                            CompactRow(url: p.artworkUrl, title: p.name, sub: Lp("%d tracks", p.trackCount),
                                       favorite: app.favoriteKeys.contains("own:" + p.id) ? nil : ("playlist", p.id),
                                       menu: ("playlist", p.id)) {
                                picked("Playlist", p.id)
                                app.openPlaylist(p)
                            }
                        }
                    }
                }
            }
            .listStyle(.inset)
            .scrollContentBackground(.hidden)
            }
        }
        .background(DZ.windowBG)
        .onAppear { searchFocused = true }
        .onChanged(of: app.searchFocusRequest) { _, _ in searchFocused = true }
    }

    private func searchSection<C: View>(_ title: String, @ViewBuilder _ content: () -> C) -> some View {
        SwiftUI.Section {
            content()
        } header: {
            Text(title).font(.inter(size: 12, weight: .bold)).foregroundStyle(DZ.textSec)
        }
    }
}

extension SearchView {
    /// Deezer's top result as the row of its kind: a track row (its heart, menu, play from the
    /// results), or the album's, artist's, playlist's or podcast's row with its heart.
    @ViewBuilder func topResult(_ b: SearchItem) -> some View {
        let title = b.title ?? "", sub = b.subtitle ?? "", art = b.picture ?? ""
        switch b.type {
        case "Track":
            let i = app.searchTracks.firstIndex { $0.id == b.id }
            let t = i.map { app.searchTracks[$0] }
                ?? Track(id: b.id, name: title, durationMs: 0, artists: [Artist(id: "", name: sub)], artistLine: sub, albumName: "", artworkUrl: art, explicit: false)
            TrackRowView(index: 0, track: t, isCurrent: app.current?.id == t.id) {
                if let i { app.playFromSearch(t, in: app.searchTracks, at: i) } else { app.playFromSearch(t, in: [t], at: 0) }
            }
            .listRowInsets(EdgeInsets())
            .listRowBackground(Color.clear)
        case "Album":
            CompactRow(url: art, title: title, sub: sub, favorite: ("album", b.id), menu: ("album", b.id)) {
                app.openAlbum(app.searchAlbums.first { $0.id == b.id }
                    ?? Album(id: b.id, name: title, artists: [Artist(id: "", name: sub)], artworkUrl: art))
            }
        case "Artist":
            CompactRow(url: art, title: title, sub: L("Artist"), favorite: ("artist", b.id), menu: ("artist", b.id)) { app.openArtist(b.id) }
        case "Playlist":
            CompactRow(url: art, title: title, sub: sub,
                       favorite: app.favoriteKeys.contains("own:" + b.id) ? nil : ("playlist", b.id),
                       menu: ("playlist", b.id)) {
                app.openPlaylist(app.searchPlaylists.first { $0.id == b.id }
                    ?? Playlist(id: b.id, name: title, owner: sub, trackCount: 0, artworkUrl: art))
            }
        default:
            EmptyView()
        }
    }
}

struct CompactRow: View {
    @EnvironmentObject var app: AppState
    let url: String
    let title: String
    let sub: String
    // The heart's kind ("album", "artist", "playlist") and id; none when nil.
    var favorite: (kind: String, id: String)? = nil
    // The item's menu (ItemMenu): its kind and id; none when nil.
    var menu: (kind: String, id: String)? = nil
    let onTap: () -> Void
    var body: some View {
        Button(action: onTap) {
            HStack(spacing: 10) {
                Artwork(url: url, size: 36, radius: 6)
                VStack(alignment: .leading, spacing: 1) {
                    Text(title).foregroundStyle(DZ.textPri).lineLimit(1)
                    Text(sub).font(.inter(.caption)).foregroundStyle(DZ.textSec).lineLimit(1)
                }
                Spacer()
                if let f = favorite {
                    HeartButton(on: app.isFavorite(f.kind, f.id)) { app.toggleFavorite(f.kind, f.id) }
                }
            }
            .contentShape(Rectangle())
        }
        .buttonStyle(.plain)
        .listRowBackground(Color.clear)
        .contextMenu {
            if let m = menu { ItemMenu(kind: m.kind, id: m.id, name: title, artworkUrl: url) }
        }
    }
}

/// The menu of an album, playlist, artist or podcast, in the shared order: queue, playlist and
/// favorite, share. An album or playlist is queued and added whole by the engine.
struct ItemMenu: View {
    @EnvironmentObject var app: AppState
    let kind: String
    let id: String
    let name: String
    var artworkUrl = ""
    var artistID = ""
    var body: some View {
        if kind == "album" || kind == "playlist" {
            Button { app.queueCollection(kind, id, next: true) } label: {
                Label(L("Play next"), systemImage: "text.line.first.and.arrowtriangle.forward")
            }
            Button { app.queueCollection(kind, id, next: false) } label: {
                Label(L("Add to queue"), systemImage: "text.append")
            }
            Divider()
            Button { app.beginAddToPlaylist(kind: kind, id: id, name: name, artworkUrl: artworkUrl) } label: {
                Label(L("Add to playlist…"), systemImage: "text.badge.plus")
            }
        }
        if kind == "playlist" {
            Button { app.web = WebPage(kind: "quiz", item: id) } label: {
                Label(L("Launch a music quiz"), systemImage: "questionmark.bubble")
            }
        }
        if !(kind == "playlist" && app.favoriteKeys.contains("own:" + id)) {
            Button { app.toggleFavorite(kind, id) } label: {
                Label(app.isFavorite(kind, id) ? L("Remove from favorites") : L("Add to favorites"),
                      systemImage: app.isFavorite(kind, id) ? "heart.fill" : "heart")
            }
        }
        let pinType = kind.prefix(1).uppercased() + kind.dropFirst()
        Button { app.togglePin(pinType, id) } label: {
            Label(app.isPinned(pinType, id) ? L("Unpin from Home") : L("Pin to Home"),
                  systemImage: app.isPinned(pinType, id) ? "pin.slash" : "pin")
        }
        if kind == "album" || kind == "playlist" {
            Button { app.keepOffline(kind, id, name) } label: {
                Label(L("Keep offline"), systemImage: Symbols.keepOffline)
            }
            .disabled(!app.isPremium)
        }
        if kind == "artist" {
            Button { app.ban("artist", id) } label: { Label(L("Don't recommend this artist"), systemImage: "hand.thumbsdown") }
        }
        Divider()
        if let link = deezerLink(kind, id) {
            ShareLink(item: link, subject: Text(name)) { Label(L("Share…"), systemImage: "square.and.arrow.up") }
            CopyLinkButton(link: link)
        }
        if !artistID.isEmpty {
            Button { app.openArtist(artistID) } label: { Label(L("Go to artist"), systemImage: "music.mic") }
        }
    }
}

/// Copy link: an item's deezer.com address on the pasteboard.
struct CopyLinkButton: View {
    let link: URL
    var body: some View {
        Button {
            NSPasteboard.general.clearContents()
            NSPasteboard.general.setString(link.absoluteString, forType: .string)
        } label: { Label(L("Copy link"), systemImage: "link") }
    }
}

// A heart: filled in the accent while on; a like bounces it.
struct HeartButton: View {
    let on: Bool
    let toggle: () -> Void
    var body: some View {
        Button(action: toggle) {
            Image(systemName: on ? "heart.fill" : "heart")
                .foregroundStyle(on ? DZ.accent : DZ.textSec)
                .symbolReplaces()
                .symbolBounces(on)
        }
        .buttonStyle(.plain)
        .help(on ? L("Unlike") : L("Like"))
        .accessibilityLabel(L("Like"))
        .accessibilityValue(on ? L("On") : L("Off"))
    }
}

// MARK: - Artwork

/// A cover at size points, through the engine (Covers): its cache, its offline rule, the CDN size.
struct Artwork: View {
    let url: String
    let size: CGFloat
    var radius: CGFloat = 4
    @State private var image: NSImage?
    @Environment(\.displayScale) private var scale
    var body: some View {
        Group {
            if let image {
                Image(nsImage: image).resizable().scaledToFill()
            } else {
                Rectangle().fill(DZ.panelBG)
                    .overlay(Image(systemName: "music.note").foregroundStyle(DZ.textSec))
            }
        }
        .frame(width: size, height: size)
        .clipShape(RoundedRectangle(cornerRadius: radius))
        .task(id: url) {
            // A cached cover shows at once; only one still to fetch shows the placeholder meanwhile.
            if let hit = Covers.cached(url, px: size * scale) { image = hit; return }
            image = nil
            let img = await Covers.image(url, px: size * scale)
            guard !Task.isCancelled else { return } // the row shows another cover since
            image = img
        }
    }
}

/// A cover filling its frame (the list's blurred hero), through the engine; placeholder until it loads.
struct CoverFill<Placeholder: View>: View {
    let url: String
    let px: CGFloat
    @ViewBuilder let placeholder: () -> Placeholder
    @State private var image: NSImage?
    var body: some View {
        Group {
            if let image { Image(nsImage: image).resizable().scaledToFill() } else { placeholder() }
        }
        .task(id: url) {
            if let hit = Covers.cached(url, px: px) { image = hit; return }
            image = nil
            let img = await Covers.image(url, px: px)
            guard !Task.isCancelled else { return }
            image = img
        }
    }
}
