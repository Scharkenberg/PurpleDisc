import Foundation
import SwiftUI
import AppKit
import WebKit

// Section is the sidebar selection.
enum Section: Hashable {
    case home, liked, playlists, albums, artists, offline, search, charts, flow, podcasts, radio, history, months, inbox, together
}

enum RepeatMode: Int {
    case off, all, one

    // Maps the engine's DZGetRepeat string ("off"|"all"|"one") to the mode; any
    // unknown/empty value falls back to .off.
    init(fromEngine s: String) {
        switch s {
        case "all": self = .all
        case "one": self = .one
        default:    self = .off
        }
    }
}

// ListKind marks the shared track-list screen as a downloadable album or
// playlist so the hero can offer a "Download album/playlist" action. nil for
// Liked / Flow / Charts / radio (which aren't a single downloadable entity).
enum ListKind: Equatable { case album, playlist }

@MainActor
final class AppState: ObservableObject {
    @Published var loggedIn = false
    @Published var loginError: String?
    // No-Internet gate: the launch login failed because the network is
    // unreachable (DZLoginErrorKind == 2), NOT because the ARL is bad. When true
    // the whole app is replaced by NoInternetView, which offers a retry. Cleared
    // on a successful login (finishLogin) or when a retry reveals a real auth
    // failure (attemptLogin drops back to LoginGate).
    @Published var noInternet = false
    /// Signed in on the music kept offline alone, for want of a network (offline mode on).
    @Published var offline = false
    /// A list (playlist or album) is open over the Playlists grid.
    @Published var listOpen = false
    /// What another player of the account plays while nothing plays here; nil when none.
    @Published var elsewhere: Elsewhere?
    /// The engine's download jobs, newest first, read when their version moves.
    @Published var downloadJobs: [DownloadJob] = []
    /// What the account pinned to Home, in its order.
    @Published var pinned: [SearchItem] = []
    @Published var busy = false
    @Published var userID = ""
    @Published var account: Account?            // plan + entitlements (DZAccountJSON)
    @Published var replayGain = false           // loudness normalization (engine-owned)
    @Published var showCredits = false
    @Published var showSettings = false

    // Update check (GitHub releases) — silent + non-intrusive: checked once in
    // the background on launch (see start()); a small dismissible banner
    // appears only when a newer version exists. `updateCheckStatus` +
    // `checkingUpdate` back the manual "Check for updates" button in About.
    @Published var updateInfo: UpdateInfo?
    @Published var showUpdateBanner = false
    @Published var updateCheckStatus: String?
    @Published var checkingUpdate = false

    // Embedded Deezer login webview + manual-ARL fallback (LoginGate).
    @Published var showLoginWeb = false
    @Published var manualARL = ""
    private var webLoginAttempted = false  // de-dupes cookie-observer firings

    // Persisted preferences (audio quality, close-to-tray).
    @Published var settings = AppSettings.load()
    private var started = false // guards start() against repeated onAppear

    // OS Now Playing surface + menu-bar tray / background-playback controller.
    let nowPlaying = NowPlayingController()
    let tray = TrayController()

    @Published var section: Section = .home
    @Published var homeData: HomeResponse?       // loaded by loadHome() / DZHomeJSON
    @Published var homeLoading = false
    @Published var tracks: [Track] = []          // browsed track list (play queue is separate)
    @Published var listTitle = L("Liked Songs")
    @Published var listArtwork = ""              // hero artwork (empty => Liked gradient)
    @Published var listIsLiked = true            // hero style: gradient vs artwork
    @Published var listHeroSymbol = "heart.fill" // glyph drawn on the gradient hero
    @Published var listSubtitle = ""
    // When the track-list screen shows a downloadable album/playlist these carry
    // its kind + id so the hero's "Download album/playlist" action targets it.
    // Cleared (nil) for Liked / Flow / Charts / radio.
    @Published var listDownloadKind: ListKind?
    @Published var listIsOwn = false               // the account's own playlist: no heart
    @Published var listDownloadID = ""
    @Published var playlists: [Playlist] = []
    @Published var searchTracks: [Track] = []
    @Published var searchBest: SearchItem?
    @Published var searchAlbums: [Album] = []
    @Published var searchArtists: [ArtistInfo] = []
    @Published var searchPlaylists: [Playlist] = []
    // Stations a search found (live radio), listed last.
    @Published var searchStations: [Station] = []
    // The Radio page: favorite stations (kept on this device), then Deezer's rows.
    @Published var radioPage: RadioPage?
    @Published var radioLoading = false
    @Published var searchFocusRequest = 0
    @Published var query = ""

    // Liked-track ids: the engine's favorites set (followed by the tick on its version), shown at
    // once on a like and put back when Deezer refuses it.
    @Published var likedIDs: Set<String> = [] { didSet { nowPlaying.followModes() } }
    // Favorite albums, artists, others' playlists and podcasts, as "kind:id".
    @Published var favoriteKeys: Set<String> = []

    // Charts (DZChartsJSON): tracks drive the shared hero/track-list, the rest
    // render as rails below.
    @Published var chartAlbums: [Album] = []
    @Published var chartGenres: [Genre] = []   // All genres first, read once
    @Published var chartGenre = "0"
    @Published var chartArtists: [ArtistInfo] = []
    @Published var chartPlaylists: [Playlist] = []

    // Add-to-playlist picker (track action).
    @Published var showAddToPlaylist = false
    @Published var addTarget: Track?
    var addCollectionKind: String?   // "album" or "playlist" when addTarget is a whole list
    @Published var pickerPlaylists: [Playlist] = []
    @Published var pickerLoading = false

    // Playlist management (create / rename / delete on the Playlists view).
    @Published var showCreatePlaylist = false
    @Published var renameTarget: Playlist?
    @Published var deleteTarget: Playlist?

    // Recently played (DZHistoryRecentJSON); the stats are their own page (DZStatsJSON).
    @Published var historyEntries: [HistoryEntry] = []
    @Published var historyLoading = false
    // The track list shown as the engine keeps it for its filter and sort (DZFilterListIDs):
    // "liked", "playlist:<id>", "album:<id>"; "" for one it does not (Flow, charts, a mix).
    @Published var listKey = ""
    // Cmd+F on a list: its filter takes the keyboard (ListArrange).
    @Published var listFilterRequest = 0
    // The engine's private session as last read (each poll tick, and after a switch): its switch,
    // its menu item and the player's mark follow it, whoever switched it.
    @Published private(set) var isPrivate = false

    func setPrivate(_ on: Bool) {
        Core.setPrivate(on)
        assign(\.isPrivate, Core.isPrivate)
    }

    // Podcasts browse.
    @Published var podcastQuery = ""
    @Published var podcasts: [Podcast] = []
    @Published var podcastEpisodes: [Episode] = []
    @Published var openedPodcast: Podcast?
    @Published var podcastsLoading = false


    // Purple Disc Connect (device picker): discovered devices + connected target.
    @Published var showDevicePicker = false {
        didSet { if !showDevicePicker { connectError = nil } }
    }
    @Published var connectError: String?
    /// The device whose pairing code the picker asks for; pairWrong after a refused one.
    @Published var pairing: Device?
    @Published var pairWrong = false
    @Published var devices: [Device] = []
    @Published var devicesLoading = false
    @Published var connectedDeviceAddr = ""   // "" => playing on this computer

    // Lyrics sheet (current track's lyrics; synced highlight driven by `tick`).
    @Published var showLyrics = false
    @Published var currentLyrics: Lyrics?     // lyrics for `lyricsTrackID`; nil => none/loading
    @Published var lyricsLoading = false
    private var lyricsTrackID: String?                 // which track currentLyrics belongs to

    // Artist detail sheet (DZArtistProfileJSON).
    @Published var showArtist = false
    @Published var artistProfile: ArtistProfile?
    @Published var artistLoading = false

    // playback
    @Published var current: Track?
    @Published var state: PlayerState = .stopped
    @Published var outputFormat = "" // human label of the current stream format
    @Published var outputChip = ""   // its chip, the engine's text
    let clock = PlaybackClock()
    var positionMs: Int64 {
        get { clock.positionMs }
        set { clock.positionMs = newValue }
    }
    @Published var durationMs: Int64 = 0
    @Published var volume: Double = 1
    @Published var shuffle = false
    // The engine's playback settings (playback.json), read at sign-in, set through it.
    @Published var quality = 1
    @Published var gapless = true
    @Published var crossfadeMS = 0
    @Published var repeatMode: RepeatMode = .off
    var playingEpisode: Bool { current?.isEpisode == true } // current item is a podcast episode
    @Published var isPreview = false        // current track is a 30-second preview (engine truth, polled by tick)

    // Transient download status toast (RootView renders it): the file path on
    // success, an error message on failure, or the in-flight "Downloading…"
    // note. nil hides it. Auto-dismissed by setDownloadStatus.
    @Published var downloadStatus: String?

    // The play queue is the engine's (independent of `tracks`, the browsed list): it plays,
    // advances, preloads, skips what Deezer streams nowhere, shuffles and keeps the queue across
    // launches. Each edit goes to it; these are its rows in play order (the shuffled cycle from
    // the playing row while shuffle is on), read again when its version or cursor moves.
    @Published private var queue: [Track] = []
    @Published private var queueIndex = -1

    // Up-Next editor sheet + read-only views of the play queue for it.
    @Published var showQueue = false
    @Published var web: WebPage? // one of Deezer's pages, in its sheet
    @Published var unseen = 0 // notifications since the last look: the bell's and the sidebar's badge
    @Published var notice: String? // a short word back (a report sent, a change refused)
    @Published var profiles: [FamilyProfile] = [] // the Family plan's members; empty without one
    @Published var confirmClearQueue = false // Clear queue? before the queue empties
    var queueTracks: [Track] { queue }
    var currentQueueIndex: Int { queueIndex }

    // Track ids kept for zero-network playback: seeded from DZOfflineIDsJSON at
    // login, grown by each DZPinOffline; drives the "available offline" badge.
    @Published var offlineIDs: Set<String> = []
    private var lastOfflineVersion: Int64 = -1
    private var radioSeed: String?          // a search pick whose song radio the engine appends (play)
    private var rows: [Int] = []            // each shown row's place in the engine queue
    // The engine queue's version and cursor the rows were read at; -2 reads them again.
    private var lastQueueVersion: Int64 = -1
    private var lastQueueIndex = -1
    private var resumeMs: Int64 = 0         // where a restored queue's row starts, shown until a play
    private var lastState: PlayerState = .stopped
    private var timer: Timer?
    private var lastEngineTruthID = ""  // engine now-playing id seen last tick (adoption gate)
    private var lastNowPlayingVersion: Int64 = -1 // DZNowPlayingVersion as last read
    private var lastSettingsVersion: Int64 = -1   // DZSettingsVersion as last read (tick)
    // Coalesced volume sender — remote-routed DZSetVolume is a blocking HTTP
    // round-trip, so a slider drag must never queue one call per pixel.
    private var pendingVolume: Double?
    private var volumeSendInFlight = false

    // MARK: login

    // start() runs once on launch. If a saved ARL exists we auto-log-in;
    // otherwise we drop the user on LoginGate to log in with Deezer (or paste an
    // ARL manually). onAppear can fire more than once, hence the `started` guard.
    func start() {
        guard !started else { return }
        started = true
        checkForUpdates() // silent, backgrounded — never blocks startup
        guard let arl = Self.loadARL(), !arl.isEmpty else {
            return // no saved ARL — LoginGate offers the login options
        }
        attemptLogin(arl: arl, persist: false)
    }

    // User tapped "Log in with Deezer": open the embedded Deezer login webview.
    func beginWebLogin() {
        loginError = nil
        webLoginAttempted = false
        guard loggedIn else { showLoginWeb = true; return }
        // Switch account: the sign-in page must not find the session in use (its cookie) and sign
        // the same account in again.
        let store = WKWebsiteDataStore.default()
        let kinds = WKWebsiteDataStore.allWebsiteDataTypes()
        store.fetchDataRecords(ofTypes: kinds) { records in
            store.removeData(ofTypes: kinds, for: records.filter { $0.displayName.contains("deezer") }) {
                Task { @MainActor in self.showLoginWeb = true }
            }
        }
    }

    // Called by the embedded webview when a non-empty arl cookie is captured.
    // De-duped so the cookie observer can fire repeatedly without re-attempting.
    // On success the sheet dismisses into the app; on failure it stays open with
    // the error banner so the user can retry or cancel into manual entry.
    func webLoginCaptured(arl: String) {
        let v = arl.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !v.isEmpty, !webLoginAttempted, !busy else { return }
        if loggedIn && v == Core.savedArl { return } // the session in use: wait for the other account's
        webLoginAttempted = true
        attemptLogin(arl: v, persist: true) { ok in
            if ok { self.showLoginWeb = false }
            else { self.webLoginAttempted = false } // allow a fresh capture/retry
        }
    }

    // Manual ARL fallback (paste-the-cookie flow), kept alongside the webview.
    func loginWithManualARL() {
        let v = manualARL.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !v.isEmpty, !busy else { return }
        attemptLogin(arl: v, persist: true)
    }

    // "Retry" on the No-Internet screen: re-run the SAME launch login flow start()
    // used (the saved ARL). On success the app opens; a repeat no-internet keeps
    // the screen; any other failure drops back to LoginGate. If there's no saved
    // ARL to retry with, fall through to the login gate.
    func retryLogin() {
        guard !busy else { return }
        guard let arl = Self.loadARL(), !arl.isEmpty else {
            noInternet = false
            return
        }
        attemptLogin(arl: arl, persist: false)
    }

    // Shared login path: DZInit off the main thread, then wire up the session on
    // success or surface an error. `persist` writes the ARL to the config file the
    // frontend reads at startup so the next launch auto-logs-in.
    private func attemptLogin(arl: String, persist: Bool,
                              completion: ((Bool) -> Void)? = nil) {
        busy = true
        loginError = nil
        // A switch from a signed-in account: on a refusal that account signs in again.
        let previous = loggedIn ? Core.savedArl : ""
        Task.detached {
            let ok = Core.initialize(arl: arl)
            // On failure, ask the engine WHY it failed: kind 2 means the network
            // is down (offer a retry) rather than a bad ARL (push re-auth). Only
            // meaningful when ok == false.
            let kind = ok ? 0 : Core.loginErrorKind()
            // Music kept offline plays without a network: the engine is in offline mode then.
            let offline = kind == 2 && previous.isEmpty && !(Core.offlineCollections() ?? []).isEmpty
            let restored = !ok && !previous.isEmpty && previous != arl && Core.initialize(arl: previous)
            // Plan/entitlements are populated by login; fetch off the main thread.
            let acct = ok ? Core.account() : nil
            await MainActor.run {
                self.busy = false
                if ok {
                    if persist { Self.saveARL(arl) }
                    self.offline = false
                    self.finishLogin(account: acct)
                } else if restored {
                    self.notice = L("Deezer refused this ARL. You are still signed in as before.")
                } else if offline {
                    self.offline = true
                    self.finishLogin(account: nil)
                } else if kind == 2 {
                    // Network loss, not a bad ARL: show the retriable No-Internet
                    // screen instead of wrongly claiming the ARL expired.
                    self.noInternet = true
                } else {
                    // Auth failure (1), no audio output (4) or another failure: the login gate
                    // with the engine's reason, clearing any No-Internet state left from a retry.
                    self.noInternet = false
                    self.loginError = kind == 4 ? Core.text("errornoaudio")
                        : kind == 1 ? L("Login failed — invalid or expired ARL.") : Core.text("errorserver")
                }
                completion?(ok)
            }
        }
    }

    // Post-login wiring shared by auto / web / manual login. Runs on the main
    // actor after a successful DZInit.
    private func finishLogin(account acct: Account?) {
        noInternet = false   // a successful login always clears the No-Internet gate
        userID = Core.userID
        account = acct
        // Free (non-premium) accounts are supported: the engine streams
        // full-length audio at standard quality (128 kbps) for them, so browsing
        // + playback are wired up like for a premium account. Premium-only
        // features (Download, HiFi/HQ) stay gated on isPremium; the "Free
        // account · standard quality (128 kbps)" note explains the quality cap.
        loggedIn = true
        volume = Core.volume
        replayGain = Core.replayGain
        // Apply persisted audio quality + gapless/crossfade, claim the OS Now
        // Playing command handlers, and wire up the tray.
        quality = Core.quality // the engine applied its saved settings at sign-in (capped at the plan)
        gapless = Core.gapless
        crossfadeMS = Core.crossfadeMS
        connectedDeviceAddr = Core.connectedDevice
        nowPlaying.registerCommands(app: self)
        tray.closeToTray = settings.closeToTray
        tray.attach(app: self)
        startTimer()
        loadHome()
        refreshPinned()
        // The offline badges, from the tracks this account keeps offline (the hearts come
        // from the engine's favorites set, followed by the tick).
        Task.detached {
            let offline = Core.offlineIDs()
            await MainActor.run { self.offlineIDs = Set(offline) }
        }
        refreshProfiles()
    }

    /// The Family plan's members, for Settings' "Who's listening?" (a network read).
    func refreshProfiles() {
        profiles = []
        Task.detached {
            let ps = Core.profiles()
            await MainActor.run { self.profiles = ps }
        }
    }

    /// Signs in again as another member of the Family plan; the app comes up as after a sign-in.
    /// On a failure the engine signed the member before in again, which is said.
    func switchProfile(_ userId: String) {
        guard !busy, profiles.contains(where: { $0.userId == userId && !$0.current }) else { return }
        busy = true
        Task.detached {
            let ok = Core.switchProfile(userId)
            let acct = Core.account()
            await MainActor.run {
                self.busy = false
                self.finishLogin(account: acct)
                if !ok { self.notice = L("Could not switch to this profile. You are still in the previous one.") }
            }
        }
    }

    /// Sign out: the engine's session ends, the saved session and the sign-in page's cookies go,
    /// and the sign-in gate shows, busy until the session has ended (a sign-in before would be ended).
    func signOut() {
        loggedIn = false // first: a poll a command still schedules stops at once (schedulePoll)
        timer?.invalidate()
        timer = nil
        nowPlaying.unregister() // media keys no longer drive a signed-out engine
        busy = true
        Task.detached {
            Core.logout()
            await MainActor.run { self.busy = false }
        }
        Core.forgetArl()
        let home = FileManager.default.homeDirectoryForCurrentUser
        for dir in ["purpledisc", "deezertui"] { // the files of before the engine kept the session
            try? FileManager.default.removeItem(at: home.appendingPathComponent(".config/\(dir)/arl.txt"))
        }
        let store = WKWebsiteDataStore.default()
        let kinds = WKWebsiteDataStore.allWebsiteDataTypes()
        store.fetchDataRecords(ofTypes: kinds) { records in
            store.removeData(ofTypes: kinds, for: records.filter { $0.displayName.contains("deezer") }) {}
        }
        showSettings = false
        offline = false
        elsewhere = nil
        downloadJobs = []
        pinned = []
        likedIDs = []
        favoriteKeys = []
        favoritesVersion = -1
        account = nil
        userID = ""
        current = nil
        state = .stopped
        tracks = []
        queue = [] // the engine keeps the account's queue for its next sign-in
        rows = []
        queueIndex = -1
        resumeMs = 0
    }

    /// The saved session is the engine's, shared with the other apps. A session saved before, in
    /// ~/.config, moves there once.
    static func loadARL() -> String? {
        let saved = Core.savedArl
        if !saved.isEmpty { return saved }
        let home = FileManager.default.homeDirectoryForCurrentUser
        for dir in ["purpledisc", "deezertui"] {
            let path = home.appendingPathComponent(".config/\(dir)/arl.txt")
            if let s = (try? String(contentsOf: path, encoding: .utf8))?
                .trimmingCharacters(in: .whitespacesAndNewlines), !s.isEmpty {
                Core.saveArl(s)
                try? FileManager.default.removeItem(at: path)
                return s
            }
        }
        return nil
    }

    /// Keeps the session for the next launch (the engine's: 0600 in 0700, atomically).
    static func saveARL(_ arl: String) { Core.saveArl(arl) }

    // MARK: update check

    // Checks GitHub for a newer Purple Disc release off the main thread. Called
    // once, silently, on launch (start()) — a dismissible banner then appears
    // only when a newer version exists. `manual` additionally drives the
    // About "Check for updates" button, which reports "You're up to date."
    // when there's nothing new. Never downloads or installs anything itself.
    func checkForUpdates(manual: Bool = false) {
        if manual {
            checkingUpdate = true
            updateCheckStatus = nil
        }
        Task.detached {
            let info = Core.checkUpdate()
            await MainActor.run {
                self.checkingUpdate = false
                if let info, info.hasUpdate {
                    self.updateInfo = info
                    self.showUpdateBanner = true
                    if manual { self.updateCheckStatus = Lf("Purple Disc %@ is available.", info.latest) }
                } else if manual {
                    self.updateCheckStatus = info == nil ? Core.text("updateFailed") : L("You're up to date.")
                }
            }
        }
    }

    // Opens the release page in the user's default browser. Download/install
    // is intentionally out of scope — this just points the user at GitHub.
    func openUpdateURL() {
        guard let info = updateInfo, let url = URL(string: info.url) else { return }
        NSWorkspace.shared.open(url)
    }

    func dismissUpdateBanner() { showUpdateBanner = false }

    // A paid plan that can stream in HiFi/HQ (and download). False for Deezer
    // Free, which streams full-length at standard quality (128 kbps) — gates the
    // Download action and drives the "Free account · standard quality" note.
    var isPremium: Bool { account?.premium ?? false }

    // Sidebar/about label for the signed-in account, e.g. "Jane · Premium".
    var accountLabel: String {
        if let a = account, !a.name.isEmpty {
            return a.offer.isEmpty ? a.name : "\(a.name) · \(a.offer)"
        }
        return userID.isEmpty ? "—" : Lf("user %@", userID)
    }

    // Warns when the chosen quality exceeds the account's entitlement; nil otherwise.
    var qualityEntitlementNote: String? {
        guard let a = account else { return nil }
        let plan = a.offer.isEmpty ? L("plan") : Lf("%@ plan", a.offer)
        if quality >= 2 && !a.canHifi {
            return Lf("Your %@ doesn't include HiFi (FLAC).", plan)
        }
        if quality >= 1 && !a.canHq {
            return Lf("Your %@ doesn't include High (MP3 320).", plan)
        }
        return nil
    }

    /// Cmd+F reaches a list's own filter: a track list shown (Liked, Flow, Charts, an open playlist
    /// or album) or the history; elsewhere it goes to Search.
    var hasListFilter: Bool {
        switch section {
        case .liked, .flow, .charts, .history, .albums, .artists: return true
        case .playlists: return listOpen && !listKey.isEmpty
        default: return false
        }
    }

    // MARK: browse

    // loadHome fetches the Home aggregator (DZHomeJSON) off the main thread.
    // Best-effort: empty sections simply show nothing on the home screen.
    // A request counter per slot: a reply is shown only when no newer request for its slot was
    // made meanwhile (a slow playlist under the album opened after it).
    private var listGen = 0, searchGen = 0, playlistsGen = 0, homeGen = 0

    func loadHome() {
        homeLoading = true
        homeGen += 1
        let gen = homeGen
        Task.detached {
            let h = Core.home()
            await MainActor.run {
                guard gen == self.homeGen else { return }
                self.homeData = h
                self.homeLoading = false
            }
        }
        refreshUnseen()
    }

    /// The notifications since the last look, read again.
    func refreshUnseen() {
        Task.detached {
            let n = Core.inbox()?.unseen ?? 0
            await MainActor.run { self.unseen = n }
        }
    }

    /// Reports a problem with a track to Deezer's catalog team; a word of thanks once it went.
    func reportTrack(_ id: String, _ problem: String) {
        Task.detached {
            let sent = Core.reportTrack(id, problem)
            await MainActor.run { if sent { self.notice = L("Thanks for your feedback!") } }
        }
    }

    func loadFavorites() {
        listTitle = L("Liked Songs")
        listArtwork = ""
        listIsLiked = true
        listHeroSymbol = "heart.fill"
        listDownloadKind = nil          // Liked isn't a single downloadable entity
        listKey = "liked"
        busy = true
        listGen += 1
        let gen = listGen
        Task.detached {
            let ts = Core.favorites()
            await MainActor.run {
                guard gen == self.listGen else { return }
                self.tracks = ts
                self.busy = false
            }
        }
    }
    func loadPlaylists() {
        tracks = []                  // show the grid, not a stale track list
        listOpen = false
        busy = true
        listGen += 1
        playlistsGen += 1
        let gen = playlistsGen
        Task.detached {
            let ps = Core.playlists()
            await MainActor.run { guard gen == self.playlistsGen else { return }; self.playlists = ps; self.busy = false }
        }
    }
    /// The playlists read again without changing the page shown.
    func loadPlaylistsQuietly() {
        Task.detached {
            let ps = Core.playlists()
            await MainActor.run { self.playlists = ps }
        }
    }

    func openPlaylist(_ p: Playlist) {
        section = .playlists
        listOpen = true
        tracks = [] // the new header never shows the list before's rows
        listTitle = p.name
        listArtwork = p.artworkUrl
        listIsLiked = false
        listSubtitle = p.owner.isEmpty ? L("Playlist") : Lf("Playlist · %@", p.owner)
        listDownloadKind = .playlist    // enables the hero's "Download playlist"
        listDownloadID = p.id
        listIsOwn = favoriteKeys.contains("own:" + p.id)
        listKey = "playlist:" + p.id
        guard p.name.isEmpty || p.artworkUrl.isEmpty else { return runList { Core.playlistTracks(p.id) } }
        // Opened by its id alone (a channel card, a link): the title and cover come with the tracks.
        busy = true
        listGen += 1
        let gen = listGen
        Task.detached {
            let page = Core.playlistPage(p.id)
            await MainActor.run {
                guard gen == self.listGen else { return }
                if self.listTitle.isEmpty { self.listTitle = page?.title ?? "" }
                if self.listArtwork.isEmpty { self.listArtwork = page?.picture ?? "" }
                if p.owner.isEmpty, let o = page?.owner, !o.isEmpty { self.listSubtitle = Lf("Playlist · %@", o) }
                self.tracks = page?.tracks ?? []
                self.busy = false
            }
        }
    }
    // Global charts: tracks drive the shared hero/track-list; albums, artists and
    // playlists render as rails below (see ChartsView).
    /// The Radio page, read again on each visit (favorites may have changed).
    func loadRadio() {
        section = .radio
        radioLoading = radioPage == nil
        Task.detached {
            let page = Core.radio()
            await MainActor.run {
                if let page { self.radioPage = page }
                self.radioLoading = false
            }
        }
    }

    func loadCharts(genre: String = "0") {
        section = .charts
        chartGenre = genre
        let needGenres = chartGenres.isEmpty
        listTitle = L("Charts")
        listIsLiked = false
        listSubtitle = L("Top worldwide")
        listDownloadKind = nil
        listKey = ""
        busy = true
        listGen += 1
        let gen = listGen
        Task.detached {
            let c = Core.charts(genre: genre)
            let gs = needGenres ? Core.genres() : []
            await MainActor.run {
                if !gs.isEmpty { self.chartGenres = gs }
                guard gen == self.listGen else { return }
                self.tracks = c?.tracks ?? []
                self.chartAlbums = c?.albums ?? []
                self.chartArtists = c?.artists ?? []
                self.chartPlaylists = c?.playlists ?? []
                self.listArtwork = self.tracks.first?.artworkUrl ?? ""
                self.busy = false
            }
        }
    }

    // Flow, or one of its moods and genres: load the personalized stream and start playing immediately.
    func loadFlow(_ mood: FlowMood? = nil) {
        section = .flow
        listTitle = mood?.title ?? "Flow"
        let id = mood?.id ?? ""
        listArtwork = ""
        listIsLiked = true            // gradient hero
        listHeroSymbol = "infinity"
        listSubtitle = ""
        listDownloadKind = nil        // Flow is an endless stream, not downloadable
        listKey = ""
        busy = true
        listGen += 1
        let gen = listGen
        Task.detached {
            let ts = Core.flow(id)
            await MainActor.run {
                guard gen == self.listGen else { return }
                self.tracks = ts
                self.busy = false
                if let first = ts.first {
                    self.applyShuffle(false)
                    self.play(first, in: ts)
                }
            }
        }
    }
    /// Takes a track out of the open playlist (the account's own); its row goes when Deezer took it.
    func removeFromOpenPlaylist(_ t: Track) {
        guard listKey.hasPrefix("playlist:") else { return }
        let pid = String(listKey.dropFirst("playlist:".count)), key = listKey
        Task.detached {
            let ok = Core.removeFromPlaylist(pid, t.id)
            await MainActor.run {
                if ok, self.listKey == key { self.tracks.removeAll { $0.id == t.id } }
            }
        }
    }

    /// Moves a track of the open own playlist one place (by -1 up, 1 down) in its own order; the
    /// new order goes to Deezer, put back when it refuses.
    func moveInOpenPlaylist(_ t: Track, by d: Int) {
        guard let i = tracks.firstIndex(where: { $0.id == t.id }), tracks.indices.contains(i + d) else { return }
        moveInOpenPlaylist(from: [i], to: d > 0 ? i + d + 1 : i + d)
    }

    /// Moves rows of the open own playlist before another, as onMove gives them.
    func moveInOpenPlaylist(from source: IndexSet, to destination: Int) {
        guard listKey.hasPrefix("playlist:") else { return }
        let pid = String(listKey.dropFirst("playlist:".count)), key = listKey, before = tracks
        tracks.move(fromOffsets: source, toOffset: destination)
        let ids = tracks.map(\.id)
        Task.detached {
            let ok = Core.reorderPlaylist(pid, ids)
            await MainActor.run {
                if !ok, self.listKey == key { self.tracks = before; self.notice = L("Try again later.") }
            }
        }
    }

    func openAlbum(_ a: Album) {
        // The shared track list shows it, from wherever it was opened (Search, Notifications, a
        // story, a quiz, Months, Music Together); an artist sheet over it closes.
        if ![.playlists, .liked, .charts].contains(section) { section = .playlists }
        listOpen = true
        tracks = []
        showArtist = false
        listTitle = a.name
        listArtwork = a.artworkUrl
        listIsLiked = false
        listSubtitle = a.artistLine.isEmpty ? L("Album") : Lf("Album · %@", a.artistLine)
        listDownloadKind = .album       // enables the hero's "Download album"
        listDownloadID = a.id
        listIsOwn = false
        listKey = "album:" + a.id
        guard a.name.isEmpty || a.artworkUrl.isEmpty else { return runList { Core.albumTracks(a.id) } }
        // Opened by its id alone (a channel card, a link): the title, cover and artist come with the tracks.
        busy = true
        listGen += 1
        let gen = listGen
        Task.detached {
            let page = Core.albumPage(a.id)
            await MainActor.run {
                guard gen == self.listGen else { return }
                if self.listTitle.isEmpty { self.listTitle = page?.title ?? "" }
                if self.listArtwork.isEmpty { self.listArtwork = page?.picture ?? "" }
                if a.artistLine.isEmpty, let o = page?.owner, !o.isEmpty { self.listSubtitle = Lf("Album · %@", o) }
                self.tracks = page?.tracks ?? []
                self.busy = false
            }
        }
    }

    // MARK: radio

    // Start radio: fetch a track/artist "mix" (same {tracks:[…]} wire shape as
    // Flow) then load + play it through the EXACT Flow code path (surface the
    // mix in the shared track-list screen and play the first track).
    func startTrackRadio(_ track: Track) {
        beginRadio(title: Lf("%@ Radio", track.name), symbol: "dot.radiowaves.left.and.right",
                   fetch: { [id = track.id] in Core.trackMix(id) })
    }

    // Play a track picked in search results. What follows it is the after-search
    // setting: the results after it, nothing, or the track's song radio, which plays the
    // track at once under its mix's listen context: the engine appends the mix behind it
    // and tick() follows the engine queue.
    // A Deezer item the story linked to (My Deezer Year), opened as the app opens it.
    // title and picture: what the card showed, so what opens is named at once.
    func openLinked(_ kind: String, _ id: String, title: String = "", picture: String = "") {
        switch kind {
        case "album": openAlbum(Album(id: id, name: title, artists: [], artworkUrl: picture))
        case "artist": openArtist(id)
        case "playlist": openPlaylist(Playlist(id: id, name: title, owner: "", trackCount: 0, artworkUrl: picture))
        case "podcast": openPodcast(Podcast(id: id, name: title, description: "", artworkUrl: picture, episodeCount: 0))
        case "track":
            let t = Track(id: id, name: title, durationMs: 0, artists: [], artistLine: "", albumName: "", artworkUrl: picture, explicit: false)
            playFromSearch(t, in: [t], at: 0)
        case "live":
            let st = Station(id: id, name: title, picture: picture, playable: true)
            playStation(st, in: [st])
        case "episode":
            let t = Track(id: id, name: title, durationMs: 0, artists: [], artistLine: "", albumName: "", artworkUrl: picture,
                          explicit: false, wireKind: "episode")
            play(t, in: [t], at: 0)
        case "story": web = WebPage(kind: "recap")
        default:
            // A kind the app has no page for: its page on deezer.com.
            if let u = deezerLink(kind, id) { NSWorkspace.shared.open(u) }
        }
    }

    func playFromSearch(_ track: Track, in results: [Track], at index: Int) {
        switch Core.afterSearch {
        case "none": play(track, in: [track], at: 0)
        case "radio":
            radioSeed = track.id
            play(track, in: [track], at: 0)
        default: play(track, in: results, at: index)
        }
    }

    func startArtistRadio(id: String, name: String) {
        guard !id.isEmpty else { return }
        beginRadio(title: Lf("%@ Radio", name), symbol: "dot.radiowaves.left.and.right",
                   fetch: { Core.artistMix(id) })
    }

    // Shared radio launcher — mirrors loadFlow(): gradient-hero track-list screen
    // that starts playing immediately once the mix loads.
    private func beginRadio(title: String, symbol: String,
                            fetch: @escaping @Sendable () -> [Track]) {
        showArtist = false            // dismiss the artist sheet if it launched this
        section = .flow               // routes to the shared TrackListScreen
        listTitle = title
        listArtwork = ""
        listIsLiked = true            // gradient hero
        listHeroSymbol = symbol
        listSubtitle = ""
        listDownloadKind = nil
        listKey = ""
        busy = true
        listGen += 1
        let gen = listGen
        Task.detached {
            let ts = fetch()
            await MainActor.run {
                guard gen == self.listGen else { return }
                self.tracks = ts
                self.busy = false
                if let first = ts.first {
                    self.applyShuffle(false)
                    self.play(first, in: ts)
                }
            }
        }
    }

    // MARK: recently played + stats

    // Load the machine-local listening history (newest first) plus the 30-day
    // stats summary off the main thread; both back the Recently-played screen.
    func loadHistory() {
        section = .history
        listDownloadKind = nil
        historyLoading = true
        Task.detached {
            let recent = Core.historyRecent(100)
            await MainActor.run {
                self.historyEntries = recent
                self.historyLoading = false
            }
        }
    }

    // Play a recently-played row. Podcast episodes (kind "episode") replay through
    // the episode path and stay standalone. Songs and stations walk a lightweight
    // queue built from the history's other rows (episodes excluded so next/prev never
    // land on one), each as its kind: a station stays a station, under its name. The
    // engine reports the real duration and format via tick() once playback starts.
    func playHistory(_ entry: HistoryEntry) {
        if entry.isEpisode {
            playHistoryEpisode(entry)
            return
        }
        let list = historyEntries
            .filter { !$0.isEpisode }
            .map { h in
                h.kind == "live"
                    ? Track(id: h.trackId, name: h.title, durationMs: 0, artists: [], artistLine: "",
                            albumName: "", artworkUrl: "", explicit: false, live: true, station: h.title)
                    : Track(id: h.trackId, name: h.title, durationMs: 0, artists: [],
                            artistLine: h.artist, albumName: h.album ?? "",
                            artworkUrl: "", explicit: false)
            }
        guard let t = list.first(where: { $0.id == entry.trackId }) else { return }
        play(t, in: list)
    }

    // Replay a podcast-episode history row as an episode (as playEpisode(_:), from a
    // HistoryEntry rather than an Episode).
    private func playHistoryEpisode(_ entry: HistoryEntry) {
        let t = Track(id: entry.trackId, name: entry.title, durationMs: 0, artists: [],
                      artistLine: entry.artist,
                      albumName: entry.album ?? "", artworkUrl: "", explicit: false, wireKind: "episode")
        play(t, in: [t], at: 0)
    }

    // Play a top-track stat row by track id (single-track queue).
    func playTrackStat(_ stat: TrackStat) {
        guard !stat.trackId.isEmpty else { return }
        let t = Track(id: stat.trackId, name: stat.title, durationMs: 0, artists: [],
                      artistLine: stat.artist, albumName: "", artworkUrl: "", explicit: false)
        play(t, in: [t])
    }

    // Play-all / shuffle-all from a hero header.
    func playAll() {
        guard let first = tracks.first else { return }
        applyShuffle(false)
        play(first, in: tracks)
    }
    func shuffleAll() {
        guard !tracks.isEmpty else { return }
        applyShuffle(true)
        play(tracks.randomElement()!, in: tracks)
    }
    func runSearch() {
        let q = query.trimmingCharacters(in: .whitespaces)
        guard !q.isEmpty else { return }
        busy = true
        searchGen += 1
        let gen = searchGen
        Core.addSearchQuery(q)
        Task.detached {
            // The three reads at once: their waits do not add up.
            async let found = Task.detached { Core.search(q) }.value
            async let top = Task.detached { Core.bestResult(q) }.value
            async let st = Task.detached { Core.searchStations(q) }.value
            let (r, best, stations) = await (found, top, st)
            await MainActor.run {
                guard gen == self.searchGen else { return } // typed on since: that search shows
                self.searchStations = stations
                self.searchBest = best
                self.searchTracks = r?.tracks ?? []
                self.searchAlbums = r?.albums ?? []
                self.searchArtists = r?.artists ?? []
                self.searchPlaylists = r?.playlists ?? []
                self.busy = false
            }
        }
    }

    private func runList(_ fetch: @escaping @Sendable () -> [Track]) {
        busy = true
        listGen += 1
        let gen = listGen
        Task.detached {
            let ts = fetch()
            await MainActor.run { guard gen == self.listGen else { return }; self.tracks = ts; self.busy = false }
        }
    }

    // MARK: lyrics

    // Fetch the current track's lyrics (cached per track id). Called from the
    // lyrics sheet on appear and whenever the playing track changes. A nil
    // result is cached as "no lyrics" so we don't refetch on every tick.
    func loadLyricsIfNeeded() {
        guard let id = current?.id, !id.isEmpty else {
            currentLyrics = nil; lyricsTrackID = nil; lyricsLoading = false
            return
        }
        if lyricsTrackID == id { return }   // already loaded / loading this track
        lyricsTrackID = id
        currentLyrics = nil
        lyricsLoading = true
        Task.detached {
            let ly = Core.lyrics(id)
            await MainActor.run {
                // Ignore a stale fetch if the track changed meanwhile (its own spinner stays).
                guard self.lyricsTrackID == id else { return }
                self.lyricsLoading = false
                self.currentLyrics = ly
            }
        }
    }

    // MARK: artist

    private var artistGen = 0 // the latest openArtist: an older reply is dropped

    func openArtist(_ id: String) {
        guard !id.isEmpty else { return }
        showArtist = true
        artistProfile = nil
        artistLoading = true
        artistGen += 1
        let gen = artistGen
        Task.detached {
            let p = Core.artistProfile(id)
            await MainActor.run {
                guard gen == self.artistGen else { return }
                self.artistLoading = false
                self.artistProfile = p
            }
        }
    }

    // Open the artist of the now-playing track (first credited artist).
    func openArtistForCurrent() {
        guard let id = current?.artists.first?.id else { return }
        openArtist(id)
    }

    // Navigate from the artist sheet into an album, surfacing it in the main
    // detail column (reuses the existing album-tracks path).
    func openAlbumFromArtist(_ a: Album) {
        showArtist = false
        if section == .search { section = .playlists }  // ensure the track list shows
        openAlbum(a)
    }

    // Open an album from the Charts rails. Route to the shared track-list screen
    // (the charts screen itself only renders chart data).
    func openAlbumFromChart(_ a: Album) {
        section = .playlists
        openAlbum(a)
    }

    // MARK: episode speed

    // The engine's speed, read again when its settings version moves (tick); the speeds offered
    // are the engine's.
    @Published var episodeSpeed = 1.0
    var speedText: String { episodeSpeed.formatted(.number.precision(.fractionLength(0...2))) + "×" }
    func nextSpeed() {
        let speeds = Core.choices("speed")
        guard !speeds.isEmpty else { return }
        setSpeed(speeds[((speeds.firstIndex(of: episodeSpeed) ?? -1) + 1) % speeds.count])
    }
    func setSpeed(_ speed: Double) {
        episodeSpeed = speed
        Core.playbackSpeed = speed
        nowPlaying.updatePlayback(state: state, positionMs: positionMs, durationMs: durationMs)
    }

    // A track's album, from its menu anywhere.
    func goToAlbum(_ a: Album) {
        showArtist = false
        openAlbumFromChart(a)
    }

    // MARK: likes

    var isCurrentLiked: Bool {
        guard let c = current, !playingEpisode else { return false }
        return isLiked(c)
    }

    // Like/unlike with optimistic local state, reconciled against the engine:
    // flip the heart immediately, then revert if the add/remove call fails so the
    // UI never claims a like the account doesn't actually have.
    // A playing station's heart likes the song it plays (Core.heartKey); none while that is not
    // known. A station's own favorite is in its menu.
    func toggleLike(_ track: Track) { toggleItem(track.kind, track.id) }
    func isLiked(_ track: Track) -> Bool { isItemLiked(track.kind, track.id) }
    func hasHeart(_ track: Track) -> Bool { !Core.heartKey(track.kind, track.id).isEmpty }
    /// The heart of a row of the engine's kind ("track", "live", ...).
    func isItemLiked(_ kind: String, _ id: String) -> Bool {
        let key = Core.heartKey(kind, id)
        return key.hasPrefix("track:") ? likedIDs.contains(String(key.dropFirst(6))) : favoriteKeys.contains(key)
    }
    func toggleItem(_ kind: String, _ id: String) {
        let key = Core.heartKey(kind, id)
        if key.hasPrefix("track:") { toggleLike(id: String(key.dropFirst(6))) }
        else if !key.isEmpty { toggleFavorite(String(key.prefix { $0 != ":" }), id) }
    }
    func toggleLike(id: String) {
        let wasLiked = likedIDs.contains(id)
        if wasLiked { likedIDs.remove(id) } else { likedIDs.insert(id) }
        Task.detached {
            let ok = wasLiked ? Core.removeFavorite(id) : Core.addFavorite(id)
            if !ok {
                await MainActor.run {
                    if wasLiked { self.likedIDs.insert(id) } else { self.likedIDs.remove(id) }
                    self.setDownloadStatus(L("Couldn't update Like — check your connection."))
                }
            }
        }
    }
    // MARK: favorites (albums, artists, playlists, podcasts)

    private var favoritesVersion: Int64 = -1

    // Takes the engine's set when its version moved: liked tracks into likedIDs, the rest into
    // favoriteKeys.
    func followFavorites(version v: Int64) {
        guard v != favoritesVersion else { return }
        favoritesVersion = v
        let keys = Core.favoriteKeys() ?? []
        likedIDs = Set(keys.filter { $0.hasPrefix("track:") }.map { String($0.dropFirst(6)) })
        favoriteKeys = Set(keys.filter { !$0.hasPrefix("track:") })
    }

    func isFavorite(_ kind: String, _ id: String) -> Bool { favoriteKeys.contains(kind + ":" + id) }

    // Shown at once; put back when Deezer refuses it.
    func toggleFavorite(_ kind: String, _ id: String) {
        let key = kind + ":" + id
        let on = !favoriteKeys.contains(key)
        if on { favoriteKeys.insert(key) } else { favoriteKeys.remove(key) }
        Task.detached {
            if !Core.setFavorite(kind, id, on) {
                await MainActor.run {
                    if on { self.favoriteKeys.remove(key) } else { self.favoriteKeys.insert(key) }
                    self.setDownloadStatus(L("Couldn't update Like — check your connection."))
                }
            }
        }
    }

    func toggleLikeCurrent() {
        guard let c = current, !playingEpisode else { return }
        toggleLike(c)
    }

    // MARK: downloads

    // A download is an engine job (DZDownloadStart) with progress and Cancel (Settings ›
    // Downloads); the toast says when one started here ends. Premium-only: free accounts can browse
    // and play (standard 128 kbps) but cannot download, so it is guarded here as well as in the menus.
    private var startedJobs: Set<Int64> = []
    private var lastDownloadsVersion: Int64 = -1

    func download(_ track: Track) { startDownload("track", track.id, track.name) }

    // Download every track of the album/playlist currently shown in the track-list screen.
    func downloadCurrentList() {
        guard let kind = listDownloadKind, !listDownloadID.isEmpty else { return }
        startDownload(kind == .album ? "album" : "playlist", listDownloadID, listTitle)
    }

    func startDownload(_ kind: String, _ id: String, _ title: String) {
        guard isPremium else {
            setDownloadStatus(L("Requires a paid Deezer plan"))
            return
        }
        Task.detached {
            let job = Core.downloadStart(kind, id, title: title)
            await MainActor.run {
                guard job > 0 else { self.setDownloadStatus(L("Download failed.")); return }
                self.startedJobs.insert(job)
                self.setDownloadStatus(Lf("Downloading “%@”…", title))
            }
        }
    }

    func cancelDownload(_ job: DownloadJob) { Task.detached { _ = Core.downloadCancel(job.id) } }

    /// The jobs read again when their version moved; a job started here that ended is told.
    private func followDownloads(_ v: Int64) {
        guard v != lastDownloadsVersion else { return }
        lastDownloadsVersion = v
        Task.detached {
            let jobs = Core.downloadJobs()
            await MainActor.run {
                if jobs != self.downloadJobs { self.downloadJobs = jobs }
                for j in jobs where self.startedJobs.contains(j.id) && !j.active {
                    self.startedJobs.remove(j.id)
                    if j.state != "canceled" { self.setDownloadStatus(Self.outcome(j)) }
                }
            }
        }
    }

    /// What a finished job did: its title downloaded, or the counts when some tracks failed.
    static func outcome(_ j: DownloadJob) -> String {
        let saved = j.saved ?? 0, failed = j.failed ?? 0
        if j.state == "canceled" { return L("Canceled") }
        if j.state == "failed" || saved == 0 && failed > 0 { return j.error?.isEmpty == false ? j.error! : L("Download failed.") }
        if failed == 0 { return Lf("Downloaded %@", j.title ?? "") }
        return Lf("Downloaded: %1$d, failed: %2$d", saved, failed)
    }

    // MARK: offline download (cache-for-offline)

    // True when `track` is kept for zero-network playback.
    func isOffline(_ track: Track) -> Bool { offlineIDs.contains(track.id) }

    // Keep a track for offline (zero-network) playback via DZPinOffline, off the
    // main thread, with a status toast. Premium-only + gated exactly like
    // download(_:). Once the pin is taken (the engine fetches in the background)
    // the id joins offlineIDs, lighting the "available offline" badge on its rows.
    func downloadForOffline(_ track: Track) {
        guard isPremium else {
            setDownloadStatus(L("Requires a paid Deezer plan"))
            return
        }
        let name = track.name
        if offlineIDs.contains(track.id) {
            setDownloadStatus(Lf("“%@” is available offline", name))
            return
        }
        let id = track.id
        setDownloadStatus(Lf("Saving “%@” for offline…", name))
        Task.detached {
            // The badge shows once the engine has the track (its offline set, followed by the tick).
            let err = Core.pinOffline("track", id)
            await MainActor.run { if !err.isEmpty { self.setDownloadStatus(err) } }
        }
    }

    /// Keeps a whole album or playlist offline; the engine fetches it (Offline in the sidebar).
    func keepOffline(_ kind: String, _ id: String, _ name: String) {
        guard isPremium else { setDownloadStatus(L("Requires a paid Deezer plan")); return }
        Task.detached {
            let err = Core.pinOffline(kind, id)
            await MainActor.run { self.setDownloadStatus(err.isEmpty ? Lf("Saving “%@” for offline…", name) : err) }
        }
    }

    // Guards against a stale auto-dismiss clearing a newer message.
    private var downloadStatusToken = 0

    // Show the download toast. autoDismiss (default) clears it after a few
    // seconds; the in-flight "Downloading…" note passes false so it stays up
    // until the result replaces it.
    func setDownloadStatus(_ msg: String?, autoDismiss: Bool = true) {
        downloadStatus = msg
        downloadStatusToken += 1
        guard autoDismiss, msg != nil else { return }
        let token = downloadStatusToken
        Task { @MainActor in
            try? await Task.sleep(nanoseconds: 4_000_000_000)
            if self.downloadStatusToken == token { self.downloadStatus = nil }
        }
    }

    func dismissDownloadStatus() { setDownloadStatus(nil) }

    // MARK: add-to-playlist

    // A whole album or playlist into a playlist: addTarget carries its id, name and cover.
    func beginAddToPlaylist(kind: String, id: String, name: String, artworkUrl: String) {
        beginAddToPlaylist(Track(id: id, name: name, durationMs: 0, artists: [], artistLine: "",
                                 albumName: "", artworkUrl: artworkUrl, explicit: false))
        addCollectionKind = kind
    }

    func beginAddToPlaylist(_ track: Track) {
        addCollectionKind = nil
        addTarget = track
        pickerPlaylists = []
        pickerLoading = true
        showAddToPlaylist = true
        Task.detached {
            let ps = Core.ownPlaylists() // Deezer refuses adding to another's playlist
            await MainActor.run {
                self.pickerPlaylists = ps
                self.pickerLoading = false
            }
        }
    }
    func addTargetTrack(toPlaylist playlistID: String) {
        guard let t = addTarget else { return }
        let tid = t.id
        let kind = addCollectionKind
        showAddToPlaylist = false
        addTarget = nil
        Task.detached {
            let ok = kind.map { Core.addCollectionToPlaylist($0, tid, playlistID) >= 0 } ?? Core.addToPlaylist(playlistID, tid)
            await MainActor.run { self.setDownloadStatus(ok ? L("Added to playlist") : L("Try again later.")) }
        }
    }
    func createPlaylistAndAddTarget(title: String) {
        let name = title.trimmingCharacters(in: .whitespaces)
        guard !name.isEmpty, let t = addTarget else { return }
        let tid = t.id
        let kind = addCollectionKind
        showAddToPlaylist = false
        addTarget = nil
        Task.detached {
            let pid = Core.createPlaylist(name)
            let ok = pid.map { p in kind.map { Core.addCollectionToPlaylist($0, tid, p) >= 0 } ?? Core.addToPlaylist(p, tid) } ?? false
            await MainActor.run { self.setDownloadStatus(ok ? L("Added to playlist") : L("Try again later.")) }
        }
    }

    // MARK: playlist management

    func beginRename(_ p: Playlist) { renameTarget = p }

    func createPlaylist(title: String) {
        let name = title.trimmingCharacters(in: .whitespaces)
        guard !name.isEmpty else { return }
        busy = true
        Task.detached {
            let made = Core.createPlaylist(name) != nil
            let ps = Core.playlists()
            await MainActor.run {
                self.playlists = ps
                self.busy = false
                if !made { self.notice = L("Try again later.") }
            }
        }
    }
    func renamePlaylist(_ p: Playlist, to title: String) {
        let name = title.trimmingCharacters(in: .whitespaces)
        guard !name.isEmpty else { return }
        let id = p.id
        Task.detached {
            let ok = Core.renamePlaylist(id, name)
            let ps = Core.playlists()
            await MainActor.run {
                self.playlists = ps
                if !ok { self.notice = L("Try again later.") }
            }
        }
    }
    /// A playlist's clean-up waiting for yes: what the engine found and its question.
    struct CleanupAsk { let playlist: Playlist; let found: Core.Cleanup }
    @Published var cleanupAsk: CleanupAsk?

    func beginCleanup(_ p: Playlist) {
        let id = p.id
        Task.detached {
            let r = Core.playlistCleanup(id)
            await MainActor.run {
                if let r, r.question != nil { self.cleanupAsk = CleanupAsk(playlist: p, found: r) }
                else { self.notice = r?.line ?? L("Try again later.") }
            }
        }
    }
    func cleanUp(_ ask: CleanupAsk) {
        let id = ask.playlist.id, ids = ask.found.ids, removed = ask.found.removed ?? ""
        Task.detached {
            let ok = Core.removeFromPlaylistAll(id, ids)
            let ps = Core.playlists()
            await MainActor.run {
                self.playlists = ps
                self.notice = ok ? removed : L("Try again later.")
            }
        }
    }
    /// A playlist from a CSV file, named after it.
    func importPlaylist(_ url: URL) {
        guard let text = try? String(contentsOf: url, encoding: .utf8) else { notice = L("Try again later."); return }
        let title = url.deletingPathExtension().lastPathComponent
        Task.detached {
            let line = Core.importPlaylistCSV(text, title: title)
            let ps = Core.playlists()
            await MainActor.run {
                self.playlists = ps
                self.notice = line ?? L("Try again later.")
            }
        }
    }
    /// The listening history written to url as CSV.
    func exportHistory(to url: URL) {
        Task.detached {
            let ok = (try? Core.historyCSV().write(to: url, atomically: true, encoding: .utf8)) != nil
            await MainActor.run { self.notice = ok ? Core.text("saved") : L("Try again later.") }
        }
    }

    func deletePlaylist(_ p: Playlist) {
        let id = p.id
        Task.detached {
            let ok = Core.deletePlaylist(id)
            let ps = Core.playlists()
            await MainActor.run {
                self.playlists = ps
                if !ok { self.notice = L("Try again later.") }
            }
        }
    }

    // MARK: podcasts

    func runPodcastSearch() {
        let q = podcastQuery.trimmingCharacters(in: .whitespaces)
        guard !q.isEmpty else { return }
        openedPodcast = nil
        podcastEpisodes = []
        podcastsLoading = true
        Task.detached {
            let ps = Core.searchPodcasts(q)
            await MainActor.run {
                self.podcasts = ps
                self.podcastsLoading = false
            }
        }
    }
    func openPodcast(_ p: Podcast) {
        section = .podcasts // shown on the Podcasts page, from wherever it was opened
        showArtist = false
        openedPodcast = p
        podcastEpisodes = []
        podcastsLoading = true
        Task.detached {
            let eps = Core.podcastEpisodes(p.id)
            await MainActor.run {
                self.podcastEpisodes = eps
                self.podcastsLoading = false
            }
        }
    }
    func closePodcast() { openedPodcast = nil; podcastEpisodes = [] }

    // Play a podcast episode: a queue of its own, played by the engine as an episode.
    func playEpisode(_ e: Episode) {
        let t = Track(id: e.id, name: e.title, durationMs: e.durationMs,
                      artists: [], artistLine: openedPodcast?.name ?? L("Podcast"),
                      albumName: openedPodcast?.name ?? "", artworkUrl: e.artworkUrl,
                      explicit: false, wireKind: "episode")
        play(t, in: [t], at: 0)
    }

    // MARK: Purple Disc Connect (device picker)

    var isConnectedRemote: Bool { !connectedDeviceAddr.isEmpty }
    var connectedDeviceName: String {
        devices.first(where: { $0.addr == connectedDeviceAddr })?.name ?? connectedDeviceAddr
    }

    // Run a LAN discovery probe and refresh the connected-device state.
    func discoverDevices() {
        devices = []
        devicesLoading = true
        Task.detached {
            let ds = Core.discoverDevices()
            let cur = Core.connectedDevice
            await MainActor.run {
                self.devices = ds
                self.connectedDeviceAddr = cur
                self.devicesLoading = false
            }
        }
    }
    // Route playback to a device; the existing transport then drives it remotely.
    // With a code it pairs first; a device that takes paired devices only asks for one.
    func connectDevice(_ d: Device, code: String = "") {
        let addr = d.addr
        connectError = nil
        Task.detached {
            let wrong = !code.isEmpty && !Core.pairDevice(addr, code: code)
            let ok = !wrong && Core.connectDevice(addr)
            let ask = wrong || (!ok && Core.connectNeedsPairing)
            let cur = Core.connectedDevice
            await MainActor.run {
                // A refusal keeps the picker open, with a word why.
                if ok { self.connectedDeviceAddr = cur; self.showDevicePicker = false; self.connectError = nil }
                else if ask { self.pairWrong = wrong; self.pairing = d }
                else { self.connectError = Lf("Couldn't connect to %@.", d.name) }
            }
        }
    }
    // Return playback to this computer.
    func disconnectDevice() {
        connectedDeviceAddr = ""
        showDevicePicker = false
        Task.detached { Core.disconnectDevice() }
    }

    // MARK: gapless / crossfade (persisted + applied to the engine)

    func setGapless(_ on: Bool) {
        gapless = on
        Core.setGapless(on) // the engine saves it
    }
    func setCrossfadeMS(_ ms: Int) {
        crossfadeMS = ms
        Core.setCrossfadeMS(ms)
    }

    // MARK: playback

    // `index`, when given, is the tapped row's position — used verbatim so a
    // duplicate track (the same id appearing more than once in `list`) starts
    // from the row the user actually clicked, not firstIndex's first match.
    // A new list: a search pick's song radio under its mix's context (the engine tops it up),
    // a station under its own, any other list under none, so the engine appends nothing behind
    // it. Each row keeps its list.
    func play(_ track: Track, in list: [Track], at index: Int? = nil) {
        guard !list.isEmpty else { return }
        let start = index.flatMap { list.indices.contains($0) ? $0 : nil } ?? list.firstIndex(of: track) ?? 0
        let seed = radioSeed
        radioSeed = nil
        let rowsSent: [Track] = list.map { t in
            var t = t
            if t.ctxType == nil {
                if t.isLive { (t.ctxType, t.ctxId) = ("livestream", t.id) }
                else if let seed { (t.ctxType, t.ctxId) = ("track_mix_contextual", seed) }
            }
            return t
        }
        Core.setListenContext(rowsSent[start].ctxType ?? "", rowsSent[start].ctxId ?? "") // a store, not a request
        // Shown at once; the engine's own order (shuffled) comes with the next read.
        queue = rowsSent
        rows = Array(rowsSent.indices)
        queueIndex = start
        startPlay(rowsSent[start]) { _ = Core.queuePlay(rowsSent, start: start) }
    }

    // A whole album or playlist queued by the engine (DZQueueCollection); the next read shows it.
    func queueCollection(_ kind: String, _ id: String, next: Bool) {
        edit {
            let n = Core.queueCollection(kind, id, next: next)
            await MainActor.run {
                if n < 0 { self.setDownloadStatus(L("Couldn't load results")); return }
                if n == 0 { self.setDownloadStatus(L("No playable tracks")); return }
                self.setDownloadStatus(next ? L("Playing next") : L("Added to queue"))
            }
        }
    }

    // The engine's rows in play order (the shuffled cycle from the playing row while shuffle is
    // on). The row it plays shows when it is another than the one shown: an advance, a remote, a
    // restored queue, which shows stopped where it was left.
    private func adoptEngineQueue(_ snap: Core.QueueSnapshot) {
        lastQueueVersion = snap.version
        lastQueueIndex = snap.index
        let order = snap.order ?? []
        rows = order.isEmpty ? Array(snap.tracks.indices) : order.filter { snap.tracks.indices.contains($0) }
        assign(\.queue, rows.map { snap.tracks[$0] })
        if rows.isEmpty {
            assign(\.queueIndex, -1)
            if state == .stopped { current = nil } // the queue went (a sign-out, Clear with nothing playing)
            return
        }
        assign(\.queueIndex, !order.isEmpty ? 0 : snap.tracks.indices.contains(snap.index) ? snap.index : -1)
        guard queueIndex >= 0, queue[queueIndex].id != current?.id else { return }
        let restored = current == nil && state == .stopped
        show(queue[queueIndex])
        if restored, !queue[queueIndex].isEpisode {
            resumeMs = Core.queueResumeMS
            positionMs = resumeMs
        }
    }

    // The row a play starts, or the engine moved to, as the player and the OS show it.
    private func show(_ t: Track) {
        current = t
        durationMs = t.durationMs
        positionMs = 0
        resumeMs = 0
        lastState = state
        nowPlaying.update(track: t, state: state, positionMs: 0, durationMs: t.durationMs)
    }

    // A play through the engine: `row`, the row it starts, shows at once (nil for Next and
    // Previous, whose row the poll reads); the poll then reads the queue the play left.
    private func startPlay(_ row: Track?, _ play: @escaping @Sendable () -> Void) {
        state = .loading
        if let row { show(row) }
        command {
            play()
            await MainActor.run { self.lastQueueVersion = -2 }
            await self.pollSoon()
        }
    }

    // An edit of the engine queue; the poll then reads the queue it left.
    private func edit(_ work: @escaping @Sendable () async -> Void) {
        command {
            await work()
            await MainActor.run { self.lastQueueVersion = -2 }
            await self.pollSoon()
        }
    }

    // MARK: engine commands

    /// Engine commands (transport, plays, queue edits) run one at a time in the order sent: each
    /// waits for the one before, where a Task each could reach the engine out of order (two quick
    /// plays setting the queues the wrong way round).
    private var lastCommand: Task<Void, Never>?
    /// Commands not done yet: a queue snapshot read meanwhile would hold the queue or the cursor
    /// from before them, so none is adopted (tick) until they are done.
    private var commandsPending = 0
    func command(_ work: @escaping @Sendable () async -> Void) {
        let before = lastCommand
        commandsPending += 1
        lastCommand = Task.detached {
            await before?.value
            await work()
            await MainActor.run { self.commandsPending -= 1 }
        }
    }

    /// Plays a station, the stations of `list` as the queue so Next and Previous step through them.
    func playStation(_ s: Station, in list: [Station]) {
        guard s.canPlay else { setDownloadStatus(L("This station can't be played.")); return }
        let rows = list.map(\.asTrack)
        let i = list.firstIndex(where: { $0.id == s.id })
        if let i { play(rows[i], in: rows, at: i) } else { play(s.asTrack, in: [s.asTrack], at: 0) }
    }

    // Transport calls are a blocking HTTP round-trip (up to the control client's
    // timeout) when routed to a remote device — keep them off the main thread
    // and update the UI optimistically; tick() reconciles against engine truth.
    // A stopped or failed row (a restored queue's) starts again from the queue.
    func togglePause() {
        if state == .stopped || state == .errored, !isConnectedRemote, queueIndex >= 0, queueIndex < queue.count {
            let row = rows[queueIndex]
            startPlay(queue[queueIndex]) { _ = Core.queueJump(row) }
            return
        }
        if state == .playing { state = .paused }
        else if state == .paused { state = .playing }
        command { Core.togglePause(); await self.pollSoon() }
    }

    // A manual Next has a row to go to (the rows show in play order).
    var canGoNext: Bool {
        queueIndex >= 0 && (queueIndex < queue.count - 1 || (repeatMode == .all && queue.count > 1))
    }

    // Next and Previous are the engine's: shuffle, repeat, rows Deezer streams nowhere, and
    // Previous's restart from 3 s in.
    func next() {
        guard canGoNext else { return }
        startPlay(nil) { Core.next() }
    }

    func prev() {
        guard queueIndex >= 0 else { return }
        startPlay(nil) { Core.previous() }
    }

    // MARK: queue editing (Up-Next editor)

    // Each edit goes to the engine, by the row's place there; the poll then shows its queue.

    // Tap-to-jump: start the queue row at `i`.
    func jumpToQueueIndex(_ i: Int) {
        guard i >= 0, i < queue.count, i != queueIndex else { return }
        let row = rows[i]
        queueIndex = i
        startPlay(queue[i]) { _ = Core.queueJump(row) }
    }

    // Remove the queue row at `i`. The currently-playing row is never removed (the
    // audio would outlive the queue) — the editor hides remove on it, and this
    // guards it too.
    func removeFromQueue(at i: Int) {
        guard i >= 0, i < queue.count, i != queueIndex else { return }
        let row = rows[i]
        queue.remove(at: i)
        rows.remove(at: i)
        rows = rows.map { $0 > row ? $0 - 1 : $0 }
        if i < queueIndex { queueIndex -= 1 }
        edit { Core.queueRemove(row) } // the engine's own edit, which a Connect device follows
    }

    // Under shuffle the rows show in play order: moving one would move it in the natural order
    // the engine keeps, not where it shows, so the editor offers no reordering then.
    var canReorder: Bool { !shuffle }

    // Drag-to-reorder: one row, as the engine's move (its index after the move).
    func moveQueue(from source: IndexSet, to destination: Int) {
        guard canReorder, source.count == 1, let from = source.first else { return }
        let to = destination > from ? destination - 1 : destination
        guard from != to, queue.indices.contains(from), queue.indices.contains(to) else { return }
        let (ef, et) = (rows[from], rows[to])
        queue.insert(queue.remove(at: from), at: to)
        if queueIndex == from { queueIndex = to }
        else if from < queueIndex && to >= queueIndex { queueIndex -= 1 }
        else if from > queueIndex && to <= queueIndex { queueIndex += 1 }
        edit { Core.queueMove(from: ef, to: et) }
    }

    // "Play next": right after the playing row. With nothing queued yet, just start it.
    func playNext(_ track: Track) {
        guard queueIndex >= 0 else { play(track, in: [track]); return }
        edit { Core.queueInsertNext(track) }
    }

    // "Add to queue": after the playing row and the rows placed there before (Deezer's), or
    // start it if nothing is queued.
    func addToQueue(_ track: Track) {
        guard queueIndex >= 0 else { play(track, in: [track]); return }
        edit { Core.queueAppend(track) }
    }

    // Clear queue: the playing row and those before it stay, what follows goes (DZClearQueue,
    // off the main thread: it waits for a Connect device when routed). With nothing playing the
    // queue empties.
    func clearQueue() {
        let keep = queueIndex >= 0 ? queueIndex + 1 : 0
        queue = Array(queue.prefix(keep))
        rows = Array(rows.prefix(keep))
        edit { Core.clearQueue() }
    }

    func setVolume(_ v: Double) {
        volume = v
        pendingVolume = v
        flushVolume()
    }

    // Sends at most one volume call at a time, always ending on the latest value.
    private func flushVolume() {
        guard !volumeSendInFlight, let v = pendingVolume else { return }
        pendingVolume = nil
        volumeSendInFlight = true
        command {
            Core.setVolume(v)
            await MainActor.run {
                self.volumeSendInFlight = false
                self.flushVolume()
            }
        }
    }

    func seek(toFraction f: Double) {
        seek(toMs: Int64(max(0, min(1, f)) * Double(durationMs)))
    }

    // seek(toMs:) is the absolute-position seek used by the scrubber and by the
    // OS "change playback position" remote command.
    func seek(toMs ms: Int64) {
        if let c = current, !Core.allows(c.kind, "seek") { return }
        let clamped = max(0, min(ms, durationMs))
        positionMs = clamped          // optimistic; the timer reconciles
        command { Core.seek(clamped); await self.pollSoon() }
        nowPlaying.updatePlayback(state: state, positionMs: clamped, durationMs: durationMs)
    }

    /// Moves the position by some seconds, at most to either end.
    func skip(by seconds: TimeInterval) { seek(toMs: positionMs + Int64(seconds * 1000)) }

    // MARK: settings

    func setQuality(_ level: Int) {
        Core.setQuality(level)
        quality = Core.quality // capped at the account's plan; the engine saves it
    }

    func setCloseToTray(_ on: Bool) {
        settings.closeToTray = on
        tray.closeToTray = on
        settings.save()
    }

    // ReplayGain is owned by the engine (no persisted setting); mirror its state.
    func setReplayGain(_ on: Bool) {
        replayGain = on
        Core.setReplayGain(on)
    }

    // Transport shuffle toggle: send the command and let tick() reconcile
    // `shuffle` from Core.getShuffle. Intentionally does NOT set `shuffle` here —
    // the engine is the source of truth, so a mode changed locally (another
    // client) or on the connected remote always shows correctly, even while
    // casting. The engine keeps the shuffled cycle, and the natural order for when it ends: its
    // rows are read again in the new play order.
    func setShuffle(_ on: Bool) {
        edit { Core.setShuffle(on) }
    }

    // Advance the repeat cycle (off → all → one → off). Like setShuffle this only
    // sends the command; tick() reconciles `repeatMode` from Core.getRepeat so
    // local and remote changes both show the truth.
    func cycleRepeat() { setRepeat(RepeatMode(rawValue: (repeatMode.rawValue + 1) % 3) ?? .off) }

    func setRepeat(_ mode: RepeatMode) {
        command { Core.setRepeat(mode.rawValue); await self.pollSoon() }
    }

    // Set shuffle locally AND forward it to the engine (the truth tick()
    // reconciles from), for compound actions like Shuffle-all / Play-all / Flow
    // where the mode is intrinsic to the action — so the next poll can't revert
    // it. The transport toggle above stays command-only by contrast.
    private func applyShuffle(_ on: Bool) {
        shuffle = on
        edit { Core.setShuffle(on) }
    }

    // MARK: polling

    private func startTimer() {
        // finishLogin() runs on every successful login, including a "Switch account"
        // re-login; pollSoon replaces any poll already scheduled.
        lastQueueVersion = -1 // the account's queue, restored by the engine, shows at the first tick
        lastSettingsVersion = -1 // a new session: its settings are read at the first tick
        lastElsewhereVersion = -1
        lastDownloadsVersion = -1
        pollSoon()
    }
    private var lastElsewhereVersion: Int64 = -1

    /// The playing-elsewhere bar: another player plays and nothing plays here or on a device.
    var showElsewhere: Bool {
        elsewhere != nil && connectedDeviceAddr.isEmpty && state != .playing && state != .loading
    }

    /// Plays here what the account's other player plays: that host's queue from where it is, or
    /// the track alone when no host on the network answers.
    func takeOver(_ track: Track) {
        Task.detached {
            let t = Core.takeOver(track.id)
            await MainActor.run {
                guard let t, !t.tracks.isEmpty else { self.play(track, in: [track], at: 0); return }
                let i = min(max(t.index ?? 0, 0), t.tracks.count - 1)
                let mode = RepeatMode(fromEngine: t.repeat ?? "off").rawValue
                self.command { Core.setRepeat(mode) }
                self.applyShuffle(false)
                self.play(t.tracks[i], in: t.tracks, at: i)
                if let ms = t.positionMs, ms > 0 { self.command { Core.seek(ms) } }
            }
        }
    }

    /// What the account pinned to Home, read again.
    func refreshPinned() {
        Task.detached {
            let p = Core.pinned()
            await MainActor.run { if let p { self.pinned = p } }
        }
    }
    func isPinned(_ type: String, _ id: String) -> Bool { pinned.contains { $0.type == type && $0.id == id } }
    /// Pins an item to Home or unpins it (type "Album", "Artist", "Playlist", "Podcast", "Track").
    func togglePin(_ type: String, _ id: String) {
        let on = !isPinned(type, id)
        Task.detached {
            let r = Core.setPinned(type, id, on)
            await MainActor.run {
                switch r {
                case 1: self.refreshPinned()
                case 2: self.notice = L("Home holds no more pins")
                default: self.notice = L("Try again later.")
                }
            }
        }
    }
    /// Keeps a track or an artist out of the recommendations.
    func ban(_ kind: String, _ id: String) {
        Task.detached {
            let ok = Core.setRecommendationBan(kind, id, true)
            await MainActor.run {
                self.setDownloadStatus(ok ? (kind == "track" ? L("Got it. We won't recommend this track again") : L("Done")) : L("Try again later."))
            }
        }
    }

    /// The poll's schedule: 250 ms while loading (the next song starting) and while playing with a
    /// window shown (a second on a Connect device); 0 when no position moves on screen: the poll
    /// then waits for the engine's change (waitForChange).
    private var pollDelay: TimeInterval {
        let routed = !connectedDeviceAddr.isEmpty
        if state == .loading { return 0.25 }
        let shown = NSApp.isActive || NSApp.windows.contains { $0.isVisible && !$0.isMiniaturized && $0.occlusionState.contains(.visible) }
        if state == .playing && shown { return routed ? 1 : 0.25 }
        return 0
    }

    private var waitingChange = false
    private var changeGen: Int64 = 0

    /// Polls again when the engine reports a change (its state, the favorites, offline music,
    /// downloads, a Connect device), at most a minute later, instead of on a timer.
    private func waitForChange() {
        guard !waitingChange else { return }
        waitingChange = true
        let gen = changeGen
        Task.detached {
            let g = Core.waitChange(gen, 60_000)
            await MainActor.run {
                self.waitingChange = false
                self.changeGen = g
                self.pollSoon()
            }
        }
    }

    /// Polls at once (a command was sent), then on the schedule.
    func pollSoon() { schedulePoll(after: 0.03) }

    // In the common run-loop modes, so the position, the advance and the lock screen go on while a
    // menu is open, a list scrolls or the window resizes; a tolerance of a tenth lets the system
    // group wake-ups. The timer fires on the main run loop: no task per tick.
    private func schedulePoll(after delay: TimeInterval) {
        timer?.invalidate()
        guard loggedIn else { return } // signed out: a command still on its way schedules nothing
        let t = Timer(timeInterval: delay, repeats: false) { [weak self] _ in
            MainActor.assumeIsolated {
                guard let self else { return }
                self.tick()
                let delay = self.pollDelay
                if delay > 0 { self.schedulePoll(after: delay) } else { self.waitForChange() }
            }
        }
        t.tolerance = delay / 10
        RunLoop.main.add(t, forMode: .common)
        timer = t
    }

    /// Assigns a published value only when it changed, so an unchanged poll redraws nothing.
    private func assign<T: Equatable>(_ path: ReferenceWritableKeyPath<AppState, T>, _ value: T) {
        if self[keyPath: path] != value { self[keyPath: path] = value }
    }

    private func tick() {
        // The fast fields in one engine read, not one call each.
        let p = Core.poll()
        followFavorites(version: p.favoritesVersion)
        followDownloads(p.downloadsVersion)
        if p.elsewhereVersion != lastElsewhereVersion {
            lastElsewhereVersion = p.elsewhereVersion
            assign(\.elsewhere, Core.elsewhere())
        }
        // The engine's rows and cursor, read again when they moved (a play, an edit, an advance,
        // a remote); not while a command of this app is on its way.
        if commandsPending == 0, p.queueVersion != lastQueueVersion || p.queueIndex != lastQueueIndex,
           let snap = Core.queueJSON() {
            adoptEngineQueue(snap)
        }
        // The offline set follows the engine (pins, Smart downloads, unpins) when its version moves.
        if p.offlineVersion != lastOfflineVersion {
            lastOfflineVersion = p.offlineVersion
            Task.detached {
                let ids = Set(Core.offlineIDs())
                await MainActor.run { if ids != self.offlineIDs { self.offlineIDs = ids } }
            }
        }
        let s = p.state
        if s != .stopped { resumeMs = 0 }
        assign(\.positionMs, resumeMs > 0 ? resumeMs : p.positionMs)
        assign(\.durationMs, p.durationMs > 0 || current == nil ? p.durationMs : current?.durationMs ?? 0)
        // Only re-publish to the OS when the playback state actually changes —
        // the system extrapolates elapsed time from the rate between pushes.
        if s != lastState {
            lastState = s
            nowPlaying.updatePlayback(state: s, positionMs: positionMs, durationMs: durationMs)
        }
        assign(\.state, s)
        // The settings beside the player, read only when the engine's version of them moved.
        let settingsVersion = p.settingsVersion
        if settingsVersion != lastSettingsVersion {
            lastSettingsVersion = settingsVersion
            assign(\.isPreview, Core.isPreview())
            assign(\.isPrivate, Core.isPrivate)
            // Quality, gapless and crossfade are the engine's (changed by a remote or another
            // client too): shown as it has them.
            assign(\.quality, Core.quality)
            assign(\.gapless, Core.gapless)
            assign(\.crossfadeMS, Core.crossfadeMS)
            if episodeSpeed != Core.playbackSpeed {
                episodeSpeed = Core.playbackSpeed
                nowPlaying.updatePlayback(state: s, positionMs: positionMs, durationMs: durationMs)
            }
            // Mirror volume changed externally (phone remote / control API / remote
            // device) while no local send is pending, so the slider tracks reality
            // and the next local nudge can't snap audio to a stale value.
            if pendingVolume == nil && !volumeSendInFlight {
                let v = Core.volume
                if abs(v - volume) > 0.001 { volume = v }
            }
            // Repeat / shuffle truth: the engine owns the real mode — changed
            // here, by another local client (phone remote / control API), or on the
            // connected remote device — so drive the displayed controls from
            // Core.getShuffle / Core.getRepeat. A shuffle change reads the rows again in the
            // engine's new play order.
            let engShuffle = Core.getShuffle()
            if engShuffle != shuffle {
                shuffle = engShuffle
                lastQueueVersion = -2
            }
            let engRepeat = RepeatMode(fromEngine: Core.getRepeat())
            if engRepeat != repeatMode { repeatMode = engRepeat }
            nowPlaying.followModes()
            // Casting truth: another client (or a dropped remote) can change the
            // routed device out from under us, so mirror the engine's connected
            // device when it moves — this drives the "Playing on <device>" chip and keeps
            // the Connect button's active state honest.
            let dev = Core.connectedDevice
            if dev != connectedDeviceAddr { connectedDeviceAddr = dev }
        }
        // Engine-truth now-playing sync. DZNowPlayingJSON reports the track the
        // engine is ACTUALLY playing — started here via the control API, or, when
        // routed through Purple Disc Connect, the REMOTE device's current track.
        // Adopt it only when the engine's truth itself CHANGED to a track other
        // than what's shown: a just-clicked row's play may not have landed yet, when
        // the unchanged engine id is stale. Keep the last display when it reports
        // nothing (nil).
        // Read (and its JSON made) only when the engine's version of it moved.
        let npVersion = p.nowPlayingVersion
        if npVersion != lastNowPlayingVersion {
            lastNowPlayingVersion = npVersion
            // the format moves only with the now-playing version
            assign(\.outputFormat, Core.format)
            assign(\.outputChip, Core.formatChip)
            let np = Core.nowPlaying()
            let npID = np?.id ?? ""
            // A station's title follows what it plays now, under the same id.
            if let np, np.isLive, npID == current?.id, np != current {
                current = np
                nowPlaying.update(track: np, state: s, positionMs: 0, durationMs: 0)
            }
            if let np, npID != lastEngineTruthID, npID != current?.id {
                current = np
                durationMs = np.durationMs
                lastState = s
                nowPlaying.update(track: np, state: s, positionMs: positionMs, durationMs: np.durationMs)
            }
            lastEngineTruthID = npID
        }
    }
}

/// The playing position, apart from the app's state: it changes four times a second, and only the
/// views that show it observe it (the scrubber, the time, the synced lyrics).
final class PlaybackClock: ObservableObject {
    @Published var positionMs: Int64 = 0
}
