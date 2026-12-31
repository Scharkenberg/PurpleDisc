import AVFoundation
import Foundation
import MediaPlayer
import UIKit

/// Repeat modes mirrored from the engine's `SetRepeat` (0 off, 1 all, 2 one).
enum RepeatMode: Int, CaseIterable {
    case off = 0, all = 1, one = 2

    var systemImage: String {
        switch self {
        case .off: return "repeat"
        case .all: return "repeat"
        case .one: return "repeat.1"
        }
    }

    var accessibilityValue: String {
        switch self {
        case .off: return String(localized: "Off")
        case .all: return String(localized: "Repeat all")
        case .one: return String(localized: "Repeat one")
        }
    }

    /// The lock-screen / Control-Center repeat type this mode maps to.
    var mpRepeatType: MPRepeatType {
        switch self {
        case .off: return .off
        case .all: return .all
        case .one: return .one
        }
    }

    /// Maps the engine's string mode ("off"|"all"|"one") back to a case.
    init(engine s: String) {
        switch s {
        case "all": self = .all
        case "one": self = .one
        default: self = .off
        }
    }

    /// Maps a lock-screen repeat command's type to a case.
    init(mp type: MPRepeatType) {
        switch type {
        case .all: self = .all
        case .one: self = .one
        default: self = .off
        }
    }
}

/// The Go engine's transport state and play queue for the UI. The queue is the engine's: it
/// plays, advances, preloads, skips what Deezer streams nowhere, shuffles and keeps the queue
/// across launches. Each edit goes to it, and the poll (on the schedule of `pollDelay`) reads its
/// rows again when the queue's version or cursor moves.
@MainActor
final class PlayerController: ObservableObject {
    static let shared = PlayerController()

    @Published private(set) var queue: [Track] = []
    /// The engine queue's length: under shuffle the shown rows run from the playing one only.
    @Published private(set) var engineQueueCount = 0
    /// What another player of the account plays while nothing plays here; nil when none.
    @Published private(set) var elsewhere: Elsewhere?
    @Published private(set) var currentIndex: Int?
    @Published private(set) var current: Track?
    /// The engine's private session as last read (each poll tick, and after a switch): its switch,
    /// its menu item and the player's mark follow it, whoever switched it.
    @Published private(set) var isPrivate = false

    func setPrivate(_ on: Bool) {
        Engine.setPrivate(on)
        assign(\.isPrivate, Engine.isPrivate)
    }
    @Published private(set) var state: PlayerState = .stopped
    let clock = PlaybackClock()
    private(set) var positionMs: Int64 {
        get { clock.positionMs }
        set { clock.positionMs = newValue }
    }
    @Published private(set) var durationMs: Int64 = 0
    @Published var isShuffle = false {
        didSet {
            // Reconciling from engine truth: don't echo the value straight
            // back to the engine or re-arm — just reflect it.
            guard !applyingEngineState else { return }
            // Hold off reconciling for a beat so the optimistic value isn't
            // reverted before the engine (or, while casting, the remote host)
            // confirms the change.
            suppressModeReconcileUntil = Date().addingTimeInterval(Self.modeReconcileGrace)
            let on = isShuffle
            // The engine keeps the shuffled cycle, and the natural order for when it ends: its
            // rows are read again in the new play order.
            Task { await Engine.setShuffle(on); lastQueueVersion = -2; pollSoon() }
        }
    }
    @Published private(set) var repeatMode: RepeatMode = .off
    @Published private(set) var formatLabel: String = ""
    @Published private(set) var formatChip: String = ""
    /// Set while `tick()` reconciles isShuffle/repeatMode from the engine so the
    /// isShuffle didSet doesn't loop the reconciled value back to the engine.
    private var applyingEngineState = false
    /// Reconciliation pauses until this instant after a local shuffle/repeat
    /// write, so the optimistic value survives until the engine confirms it.
    private var suppressModeReconcileUntil: Date?
    private static let modeReconcileGrace: TimeInterval = 1.5
    /// True when the engine fell back to Deezer's 30-second preview for the
    /// current track (rare — Free normally streams the full 128 kbps track).
    @Published private(set) var isPreview = false
    @Published private(set) var artwork: UIImage?
    @Published private(set) var connectedDeviceAddr: String = ""
    /// Friendly name of the routed Connect device, captured when we connect so
    /// the Now Playing "Playing on <device>" banner can name it (the engine only
    /// exposes the addr). Cleared when routing goes back to local.
    @Published private(set) var connectedDeviceName: String = ""
    @Published private(set) var volume: Double = Engine.volume()

    var isPlaying: Bool { state == .playing }
    var hasNowPlaying: Bool { current != nil }
    /// A human label for the routed device: its name if we captured one, else
    /// the raw host:port address.
    var connectedDeviceLabel: String {
        connectedDeviceName.isEmpty ? connectedDeviceAddr : connectedDeviceName
    }
    /// A manual Next has a row to go to (the rows show in play order; repeat all goes round the
    /// engine's whole queue).
    var canGoNext: Bool {
        guard let currentIndex else { return false }
        return currentIndex < queue.count - 1 || (repeatMode == .all && engineQueueCount > 1)
    }
    /// The playing-elsewhere bar: another player plays and nothing plays here or on a device.
    var showElsewhere: Bool {
        elsewhere != nil && connectedDeviceAddr.isEmpty && state != .playing && state != .loading
    }

    private var timer: Timer?
    private var radioSeed: String?           // a search pick whose song radio the engine appends
    /// Each shown row's place in the engine queue (they differ while shuffle is on).
    private var rows: [Int] = []
    /// The engine queue's version and cursor the rows were read at; -2 reads them again.
    private var lastQueueVersion: Int64 = -1
    private var lastQueueIndex = -1
    /// Edits on their way to the engine: a read meanwhile would hold the queue from before them.
    private var queueEditsPending = 0
    /// Where a restored queue's row starts, shown until a play.
    private var resumeMs: Int64 = 0
    private var artworkToken = 0
    private var playbackToken = 0
    private var playbackRequestPending = false
    private var seekToken = 0
    private var seeking = false
    private var volumeTask: Task<Void, Never>?
    private var wasPlayingBeforeInterruption = false
    /// From an interruption's start to its end: the output stays suspended (no self-heal).
    private var interrupted = false
    private var queueReading = false
    private var lastElsewhereVersion: Int64 = -1
    private var outputSuspended = false
    private var idleSince: Date?

    /// Keep the OS audio output alive this long after pause/stop so brief
    /// track transitions don't tear it down, then suspend it (the oto queue
    /// otherwise renders silence forever, which keeps the app from ever being
    /// suspended in the background).
    private static let outputIdleGrace: TimeInterval = 5

    /// The SystemPlayer that shows this player outside the app, from iOS 27 on.
    private var systemPlayer: AnyObject?

    private init() {
        if #available(iOS 27.0, *) {
            systemPlayer = SystemPlayer(player: self)
        } else {
            configureRemoteCommandCenter()
        }
        observeAudioSessionNotifications()
    }

    /// Starts the poll; call once the engine is logged in.
    func start() {
        guard !polling else { return }
        polling = true
        lastQueueVersion = -1 // the account's queue, restored by the engine, shows at the first poll
        lastElsewhereVersion = -1
        pollSoon()
    }

    /// Stops the poll (sign-out); start begins it again.
    func stop() {
        polling = false
        timer?.invalidate()
        timer = nil
        elsewhere = nil
    }
    private var polling = false

    /// The poll's schedule: 250 ms while playing in the foreground (a second on a Connect device)
    /// and while loading; 0 when no position moves on screen: the poll then waits for the
    /// engine's change (waitForChange).
    private var pollDelay: TimeInterval {
        let routed = !connectedDeviceAddr.isEmpty
        if state == .loading { return 0.25 } // the next song starting
        if state == .playing && UIApplication.shared.applicationState == .active { return routed ? 1 : 0.25 }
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
            let g = Engine.waitChange(gen, 60_000)
            await MainActor.run {
                self.waitingChange = false
                self.changeGen = g
                self.pollSoon()
            }
        }
    }

    /// Polls at once (a command was sent), then on the schedule.
    func pollSoon() { schedulePoll(after: 0.03) }

    private func schedulePoll(after delay: TimeInterval) {
        timer?.invalidate()
        guard polling else { return }
        let t = Timer(timeInterval: delay, repeats: false) { [weak self] _ in
            MainActor.assumeIsolated { // the main run loop's timer: no task per tick
                guard let self else { return }
                self.tick()
                let delay = self.pollDelay
                if delay > 0 { self.schedulePoll(after: delay) } else { self.waitForChange() }
            }
        }
        t.tolerance = delay / 10 // the system may group wake-ups
        RunLoop.main.add(t, forMode: .common)
        timer = t
    }

    /// Assigns a published value only when it changed, so an unchanged poll redraws nothing.
    private func assign<T: Equatable>(_ path: ReferenceWritableKeyPath<PlayerController, T>, _ value: T) {
        if self[keyPath: path] != value { self[keyPath: path] = value }
    }

    private var lastFormatVersion: Int64 = -1

    private func tick() {
        // The fast fields in one engine read, not one call each.
        let p = Engine.poll()
        LibraryStore.shared.followFavorites(version: p.favoritesVersion)
        DownloadStore.shared.follow(offlineVersion: p.offlineVersion, downloadsVersion: p.downloadsVersion)
        if p.elsewhereVersion != lastElsewhereVersion {
            lastElsewhereVersion = p.elsewhereVersion
            assign(\.elsewhere, Engine.elsewhere())
        }
        let npVersion = p.nowPlayingVersion
        // The engine's rows and cursor, read again when they moved (a play, an edit, an advance,
        // a remote); not while a play or an edit of this app is on its way. Only the cursor moved
        // in the natural order: no read.
        if !playbackRequestPending, queueEditsPending == 0, !queueReading,
           p.queueVersion != lastQueueVersion || p.queueIndex != lastQueueIndex {
            if p.queueVersion == lastQueueVersion, !isShuffle, rows == Array(queue.indices), queue.indices.contains(p.queueIndex) {
                lastQueueIndex = p.queueIndex
                currentIndex = p.queueIndex
                if queue[p.queueIndex].id != current?.id { show(queue[p.queueIndex]) }
            } else {
                queueReading = true
                Task {
                    let snap = await Engine.queueSnapshot()
                    queueReading = false
                    guard !playbackRequestPending, queueEditsPending == 0, let snap else { return }
                    adoptEngineQueue(snap)
                }
            }
        }
        if !playbackRequestPending {
            let engineState = PlayerState(rawValue: p.state) ?? .stopped
            assign(\.state, engineState)
            if engineState != .stopped { resumeMs = 0 }
            if !seeking { assign(\.positionMs, resumeMs > 0 ? resumeMs : p.positionMs) }
            // The engine reports 0 for podcast episodes; fall back to the
            // client-known duration so the scrubber / lock screen stay usable.
            let engineDuration = p.durationMs
            assign(\.durationMs, engineDuration > 0 ? engineDuration : (current?.durationMs ?? 0))
            // the format moves only with the now-playing version
            if npVersion != lastFormatVersion {
                lastFormatVersion = npVersion
                assign(\.formatLabel, Engine.format())
                assign(\.formatChip, Engine.formatChip())
            }
            assign(\.isPreview, current != nil && Engine.isPreview())
        }
        // The private session, the Connect device and the modes: read only when the engine's
        // version of its settings moved.
        let settingsVersion = p.settingsVersion
        if settingsVersion != lastSettingsVersion {
            lastSettingsVersion = settingsVersion
            assign(\.isPrivate, Engine.isPrivate)
            let addr = Engine.connectedDevice()
            assign(\.connectedDeviceAddr, addr)
            // Routing dropped back to local (e.g. the engine disconnected): forget
            // the captured device name so the casting banner disappears cleanly.
            if addr.isEmpty { assign(\.connectedDeviceName, "") }
            // The volume as the engine has it now (a remote, a device), unless a change is on its way.
            if volumeTask == nil { assign(\.volume, Engine.volume()) }
            // Reflect the engine's shuffle/repeat truth — its own queue locally,
            // or the routed remote host's snapshot while casting / driven externally.
            reconcileTransportModes()
        }
        // A station's title follows what it plays now, under the same id.
        if let cur = current, cur.isLive {
            if npVersion != lastNowPlayingVersion {
                lastNowPlayingVersion = npVersion
                Task {
                    if let np = await Engine.nowPlaying(), np.isLive, np.id == self.current?.id, np != self.current {
                        self.current = np
                        if !np.artworkUrl.isEmpty { self.loadArtwork(url: np.artworkUrl) }
                    }
                }
            }
        }
        updateOutputSuspension()
        updateNowPlayingInfo()
    }

    // MARK: - Queue control

    func play(_ track: Track, in tracks: [Track]? = nil) {
        let list = tracks ?? [track]
        playQueue(list, startAt: list.firstIndex(of: track) ?? 0)
    }

    /// Play a track picked in search results. What follows it is the after-search
    /// setting: the results after it, nothing, or the track's song radio, which plays the
    /// track at once under its mix's listen context: the engine appends the mix behind it
    /// and tick() follows the engine queue.
    func playFromSearch(_ track: Track, in results: [Track]) {
        switch Engine.afterSearch() {
        case "none": play(track)
        case "radio":
            radioSeed = track.id
            play(track)
        default: play(track, in: results)
        }
    }

    /// Plays `tracks` from `index` as the engine's queue. A new list: a search pick's song radio
    /// under its mix's context (the engine tops it up), a station under its own, any other list
    /// under none, so the engine appends nothing behind it. Each row keeps its list.
    func playQueue(_ tracks: [Track], startAt index: Int = 0) {
        guard !tracks.isEmpty else { return }
        let start = min(max(index, 0), tracks.count - 1)
        let seed = radioSeed
        radioSeed = nil
        let list: [Track] = tracks.map { t in
            var t = t
            if t.ctxType.isEmpty {
                if t.isLive { (t.ctxType, t.ctxId) = ("livestream", t.id) }
                else if let seed { (t.ctxType, t.ctxId) = ("track_mix_contextual", seed) }
            }
            return t
        }
        Engine.setListenContext(list[start].ctxType, list[start].ctxId) // a store, not a request
        // Shown at once; the engine's own order (shuffled) comes with the next read.
        queue = list
        rows = Array(list.indices)
        currentIndex = start
        startPlay(list[start]) { await Engine.queuePlay(list, start: start) }
    }

    /// Plays a station, the stations of `list` as the queue so Next and Previous step through them.
    func playStation(_ s: Station, in list: [Station]) {
        guard s.canPlay else { return }
        let playable = list.filter(\.canPlay) // Next and Previous never land on a station that cannot play
        let rows = playable.map(\.asTrack)
        playQueue(rows.isEmpty ? [s.asTrack] : rows, startAt: playable.firstIndex { $0.id == s.id } ?? 0)
    }

    private var lastNowPlayingVersion: Int64 = -1
    private var lastSettingsVersion: Int64 = -1 // Engine.settingsVersion as the tick last read it

    /// A whole album or playlist queued by the engine; the next read shows it.
    func queueCollection(_ kind: String, _ id: String, next: Bool) async -> Int {
        let n = await Engine.queueCollection(kind, id, next: next)
        lastQueueVersion = -2
        pollSoon()
        return n
    }

    /// The engine's rows in play order (the shuffled cycle from the playing row while shuffle is
    /// on). The row it plays shows when it is another than the one shown: an advance, a remote,
    /// a restored queue, which shows stopped where it was left.
    private func adoptEngineQueue(_ snap: Engine.QueueSnapshot) {
        lastQueueVersion = snap.version
        lastQueueIndex = snap.index
        assign(\.engineQueueCount, snap.tracks.count)
        let order = snap.order ?? []
        rows = order.isEmpty ? Array(snap.tracks.indices) : order.filter { snap.tracks.indices.contains($0) }
        assign(\.queue, rows.map { snap.tracks[$0] })
        if rows.isEmpty {
            currentIndex = nil
            if state == .stopped { current = nil } // the queue went (a sign-out, Clear with nothing playing)
        } else if !order.isEmpty {
            currentIndex = 0
        } else {
            currentIndex = snap.tracks.indices.contains(snap.index) ? snap.index : nil
        }
        guard let i = currentIndex, queue[i].id != current?.id else { return }
        let restored = current == nil && state == .stopped
        show(queue[i])
        if restored, !queue[i].isEpisode {
            resumeMs = Engine.queueResumeMS()
            positionMs = resumeMs
        }
    }

    /// An episode plays as a queue of its own.
    func playEpisode(_ episode: Episode) {
        playQueue([Track(episode: episode)])
    }

    /// The row a play starts, or the engine moved to, as the player shows it.
    private func show(_ track: Track) {
        current = track
        seekToken += 1
        seeking = false
        positionMs = 0
        resumeMs = 0
        durationMs = track.durationMs
        loadArtwork(url: track.artworkUrl)
    }

    /// A play through the engine: `row`, the row it starts, shows at once (nil for Next and
    /// Previous, whose row the poll reads); `play` is false when the start failed.
    private func startPlay(_ row: Track?, _ play: @escaping () async -> Bool) {
        if let row { show(row) }
        state = .loading
        formatLabel = ""
        formatChip = ""
        isPreview = false
        beginAudioPlayback()
        playbackToken += 1
        let token = playbackToken
        playbackRequestPending = true
        Task {
            let started = await play()
            guard token == playbackToken else { return }
            playbackRequestPending = false
            lastQueueVersion = -2 // the queue the play left is read at the next tick
            state = started ? (PlayerState(rawValue: Engine.state()) ?? .loading) : .errored
            pollSoon()
        }
    }

    func togglePlayPause() {
        guard hasNowPlaying else { return }
        if isPlaying { pause() } else { resume() }
    }
    func pause() { Task { await Engine.pause(); pollSoon() } }
    func resume() {
        // A stopped or failed row (a restored queue's) starts again from the queue.
        if state == .stopped || state == .errored, connectedDeviceAddr.isEmpty,
           let i = currentIndex, queue.indices.contains(i) {
            let row = rows[i]
            startPlay(queue[i]) { await Engine.queueJump(row) }
            return
        }
        beginAudioPlayback()
        Task { await Engine.resume(); pollSoon() }
    }

    func seek(to ms: Int64) {
        if let c = current, !Engine.allows(c.kind, "seek") { return }   // a station has no position
        seekToken += 1
        let token = seekToken
        seeking = true
        positionMs = ms
        Task {
            await Engine.seek(ms: ms)
            if token == seekToken { seeking = false }
            pollSoon()
        }
    }

    /// Moves the position by some seconds, at most to either end.
    func skip(by seconds: TimeInterval) {
        seek(to: min(max(0, positionMs + Int64(seconds * 1000)), durationMs))
    }

    // Next and Previous are the engine's: shuffle, repeat, rows Deezer streams nowhere, and
    // Previous's restart from 3 s in.
    func next() {
        guard canGoNext else { return }
        startPlay(nil) { await Engine.next(); return true }
    }

    func previous() {
        guard currentIndex != nil else { return }
        startPlay(nil) { await Engine.previous(); return true }
    }

    /// At sign-out: playback stops and the queue shown goes (the engine keeps the account's).
    func stopPlayback() {
        playbackToken += 1
        playbackRequestPending = false
        seekToken += 1
        seeking = false
        Task {
            await Engine.stop()
            pollSoon()
        }
        current = nil
        currentIndex = nil
        queue = []
        rows = []
        engineQueueCount = 0
        resumeMs = 0
        state = .stopped
        isPreview = false
        if #available(iOS 27.0, *) {
            (systemPlayer as? SystemPlayer)?.show(nil)
        } else {
            MPNowPlayingInfoCenter.default().nowPlayingInfo = nil
        }
    }

    // MARK: - Up-Next queue editing

    /// Whether the row at `index` is the one currently playing (never removable).
    func isCurrentQueueRow(_ index: Int) -> Bool { index == currentIndex }

    /// Start the queued row at `index` (Up-Next tap-to-jump).
    func jumpToQueueIndex(_ index: Int) {
        guard queue.indices.contains(index), index != currentIndex else { return }
        let row = rows[index]
        currentIndex = index
        startPlay(queue[index]) { await Engine.queueJump(row) }
    }

    /// Remove the Up-Next rows at `offsets` (not the playing row). Each removal goes to the
    /// engine by its place there, counted after the ones before it.
    func removeFromQueue(atOffsets offsets: IndexSet) {
        var sent: [Int] = []
        for i in offsets.sorted(by: >) where queue.indices.contains(i) && i != currentIndex {
            let row = rows[i]
            queue.remove(at: i)
            rows.remove(at: i)
            rows = rows.map { $0 > row ? $0 - 1 : $0 }
            if let ci = currentIndex, i < ci { currentIndex = ci - 1 }
            sent.append(row)
        }
        guard !sent.isEmpty else { return }
        edit { for row in sent { await Engine.queueRemove(row) } }
    }

    /// Under shuffle the rows show in play order: moving one would move it in the natural order
    /// the engine keeps, not where it shows, so Up next offers no reordering then.
    var canReorder: Bool { !isShuffle }

    /// Reorder the queue (drag-to-reorder in the Up-Next list): SwiftUI's insert-before
    /// `destination` as the engine's final index.
    func moveInQueue(fromOffsets source: IndexSet, toOffset destination: Int) {
        guard canReorder, let from = source.first else { return }
        let to = destination > from ? destination - 1 : destination
        guard from != to, queue.indices.contains(from), queue.indices.contains(to) else { return }
        let (ef, et) = (rows[from], rows[to])
        queue.insert(queue.remove(at: from), at: to)
        if let ci = currentIndex {
            if ci == from { currentIndex = to }
            else if from < ci && to >= ci { currentIndex = ci - 1 }
            else if from > ci && to <= ci { currentIndex = ci + 1 }
        }
        edit { await Engine.queueMove(from: ef, to: et) }
    }

    /// Insert `track` to play right after the current one ("Play next"). Starts
    /// it directly when nothing is queued yet.
    func playNext(_ track: Track) {
        guard currentIndex != nil else { play(track); return }
        edit { await Engine.queueInsertNext([track]) }
    }

    /// "Add to queue": after the playing row and the rows placed there before (Deezer's).
    /// Starts it directly when nothing is queued yet.
    func addToQueue(_ track: Track) {
        guard currentIndex != nil else { play(track); return }
        edit { await Engine.queueAppend([track]) }
    }

    /// Clear queue ("Clear" in Up Next): the playing row and those before it stay, what follows
    /// goes (the engine's); with nothing playing the queue empties.
    func clearQueue() {
        let keep = currentIndex.map { $0 + 1 } ?? 0
        queue = Array(queue.prefix(keep))
        rows = Array(rows.prefix(keep))
        edit { await Engine.clearQueue() }
    }

    /// An edit of the engine queue; the poll then reads the queue it left.
    private func edit(_ op: @escaping () async -> Void) {
        queueEditsPending += 1
        Task {
            await op()
            queueEditsPending -= 1
            lastQueueVersion = -2
            pollSoon()
        }
    }

    // MARK: - Radio (song / artist mixes)

    /// Start a "song radio" seeded from `track`. Mirrors the Flow load+play path;
    /// falls back to just the seed track if the mix can't be fetched.
    func startRadio(seededBy track: Track) {
        playFetched(fallback: track) { (try? await Engine.trackMix(track.id)) ?? [] }
    }

    /// Start an "artist radio" seeded from an artist id. No-op if the mix is empty.
    func startArtistRadio(artistID: String) {
        playFetched { (try? await Engine.artistMix(artistID)) ?? [] }
    }

    /// Plays a list read from the network first (a mix, Flow), unless another play started while
    /// it was read: a late reply never replaces what the user started meanwhile.
    func playFetched(fallback: Track? = nil, _ fetch: @escaping () async -> [Track]) {
        let token = playbackToken
        Task {
            let list = await fetch()
            guard token == playbackToken else { return }
            if !list.isEmpty { playQueue(list, startAt: 0) } else if let fallback { play(fallback) }
        }
    }

    /// Plays here what the account's other player plays: that host's queue from where it is, or
    /// the track alone when no host on the network answers.
    func takeOver(_ track: Track) {
        let token = playbackToken
        Task {
            let t = await Engine.takeOver(track.id)
            guard token == playbackToken else { return }
            guard let t else { play(track); return }
            setRepeatMode(RepeatMode(engine: t.repeat ?? "off"))
            if isShuffle { setShuffle(false) }
            playQueue(t.tracks, startAt: t.index ?? 0)
            if let ms = t.positionMs, ms > 0 {
                let started = playbackToken
                Task {
                    while playbackRequestPending && started == playbackToken { try? await Task.sleep(nanoseconds: 100_000_000) }
                    if started == playbackToken { seek(to: ms) }
                }
            }
        }
    }

    func toggleShuffle() { setShuffle(!isShuffle) }

    /// Set shuffle to an explicit state (transport button or lock-screen
    /// command). Writing `isShuffle` triggers its didSet, which forwards to the
    /// engine.
    func setShuffle(_ on: Bool) {
        guard on != isShuffle else { return }
        isShuffle = on
    }

    func cycleRepeat() {
        setRepeatMode(RepeatMode(rawValue: (repeatMode.rawValue + 1) % 3) ?? .off)
    }

    /// Set the repeat mode to an explicit value (transport button or lock-screen
    /// command), forwarded to the engine.
    func setRepeatMode(_ mode: RepeatMode) {
        guard mode != repeatMode else { return }
        repeatMode = mode
        suppressModeReconcileUntil = Date().addingTimeInterval(Self.modeReconcileGrace)
        let m = mode.rawValue
        Task { await Engine.setRepeat(m); pollSoon() }
    }

    /// Drive the published isShuffle/repeatMode from the engine's truth — the
    /// engine queue locally, or the routed remote host's snapshot while casting
    /// (so external/remote changes show here). Suppressed briefly after a local
    /// write so an optimistic value isn't reverted before the engine confirms.
    private func reconcileTransportModes() {
        if let until = suppressModeReconcileUntil {
            if Date() < until { return }
            suppressModeReconcileUntil = nil
        }
        let engineShuffle = Engine.getShuffle()
        if engineShuffle != isShuffle {
            applyingEngineState = true
            isShuffle = engineShuffle
            applyingEngineState = false
            lastQueueVersion = -2 // the rows in the engine's new play order
        }
        let engineRepeat = RepeatMode(engine: Engine.getRepeat())
        if engineRepeat != repeatMode { repeatMode = engineRepeat }
    }

    func setVolume(_ v: Double) {
        volume = v
        // Coalesce slider updates before they reach the serial engine queue;
        // a Connect-routed volume request can otherwise block for 15 seconds.
        volumeTask?.cancel()
        let delay: UInt64 = connectedDeviceAddr.isEmpty ? 30_000_000 : 200_000_000
        volumeTask = Task {
            do {
                try await Task.sleep(nanoseconds: delay)
            } catch {
                return
            }
            guard !Task.isCancelled else { return }
            await Engine.setVolume(v)
            if !Task.isCancelled { volumeTask = nil }
        }
    }

    // MARK: - Audio session / output lifecycle

    /// Activates the session and wakes the OS output right before local
    /// playback (re)starts. No-op while routed to a Connect device — remote
    /// playback must not interrupt other apps' audio on this phone.
    private func beginAudioPlayback() {
        guard connectedDeviceAddr.isEmpty else { return }
        idleSince = nil
        try? AVAudioSession.sharedInstance().setActive(true, options: [])
        if outputSuspended {
            outputSuspended = false
            Engine.setOutputSuspended(false)
        }
    }

    /// Suspends the OS output + deactivates the session once playback has
    /// been idle (paused/stopped/routed remotely) past the grace period, so
    /// iOS can suspend the app instead of receiving silence forever.
    private func updateOutputSuspension() {
        let locallyPlaying = state == .playing && connectedDeviceAddr.isEmpty
        if locallyPlaying {
            idleSince = nil
            // Self-heal: the grace timer (or an interruption) may have
            // suspended the output while a play request was still resolving
            // its stream URL; without this the AudioQueue stays paused and
            // the app shows "playing" in silence.
            if outputSuspended && !interrupted { beginAudioPlayback() }
            return
        }
        if idleSince == nil { idleSince = Date() }
        if !outputSuspended, let since = idleSince,
           Date().timeIntervalSince(since) >= Self.outputIdleGrace {
            suspendOutput()
        }
    }

    /// Order matters: stop the queue first, then deactivate (deactivating a
    /// session with a running AudioQueue fails).
    private func suspendOutput() {
        outputSuspended = true
        Engine.setOutputSuspended(true)
        try? AVAudioSession.sharedInstance().setActive(false, options: .notifyOthersOnDeactivation)
    }

    private func observeAudioSessionNotifications() {
        let center = NotificationCenter.default
        let session = AVAudioSession.sharedInstance()
        center.addObserver(forName: AVAudioSession.interruptionNotification, object: session, queue: nil) { [weak self] note in
            let userInfo = note.userInfo
            Task { @MainActor in self?.handleInterruption(userInfo) }
        }
        center.addObserver(forName: AVAudioSession.routeChangeNotification, object: session, queue: nil) { [weak self] note in
            let userInfo = note.userInfo
            Task { @MainActor in self?.handleRouteChange(userInfo) }
        }
        center.addObserver(forName: AVAudioSession.mediaServicesWereResetNotification, object: session, queue: nil) { [weak self] _ in
            Task { @MainActor in await self?.handleMediaServicesReset() }
        }
    }

    /// The system's media services restarted: the session's category and the engine's output are
    /// gone. Both are set up again, and playback goes on where it was.
    private func handleMediaServicesReset() async {
        try? AVAudioSession.sharedInstance().setCategory(.playback, mode: .default, options: [])
        _ = await Engine.reopenOutput()
        guard connectedDeviceAddr.isEmpty, isPlaying else { return }
        outputSuspended = false
        try? AVAudioSession.sharedInstance().setActive(true, options: [])
    }

    private func handleInterruption(_ userInfo: [AnyHashable: Any]?) {
        guard let raw = userInfo?[AVAudioSessionInterruptionTypeKey] as? UInt,
              let type = AVAudioSession.InterruptionType(rawValue: raw) else { return }
        switch type {
        case .began:
            // Suspend immediately (no grace): the system paused the queue
            // anyway, and only an explicit resume restarts it afterwards.
            // A track still loading counts as playing: it would start during the call.
            wasPlayingBeforeInterruption = state == .playing || state == .loading
            interrupted = true
            if wasPlayingBeforeInterruption { pause() }
            suspendOutput()
        case .ended:
            interrupted = false
            let optRaw = (userInfo?[AVAudioSessionInterruptionOptionKey] as? UInt) ?? 0
            let options = AVAudioSession.InterruptionOptions(rawValue: optRaw)
            if wasPlayingBeforeInterruption && options.contains(.shouldResume) {
                resume()
            }
            wasPlayingBeforeInterruption = false
        @unknown default:
            break
        }
    }

    private func handleRouteChange(_ userInfo: [AnyHashable: Any]?) {
        guard let raw = userInfo?[AVAudioSessionRouteChangeReasonKey] as? UInt,
              let reason = AVAudioSession.RouteChangeReason(rawValue: raw) else { return }
        // Headphones unplugged / Bluetooth device gone: don't blast the speaker.
        // Not while a Connect device plays: unplugging headphones here must not pause it.
        if reason == .oldDeviceUnavailable && isPlaying && connectedDeviceAddr.isEmpty { pause() }
    }

    // MARK: - Connect

    func connect(to device: Device) async -> Bool {
        let ok = await Engine.connectDevice(device.addr)
        if ok {
            connectedDeviceAddr = device.addr
            connectedDeviceName = device.name
        }
        return ok
    }
    func disconnect() async {
        await Engine.disconnectDevice()
        connectedDeviceAddr = ""
        connectedDeviceName = ""
    }

    // MARK: - Artwork

    private func loadArtwork(url: String) {
        artworkToken += 1
        let token = artworkToken
        artwork = nil
        guard !url.isEmpty else { return }
        Task {
            // The lock screen's and the player's cover: at 600 pixels, decoded off the main thread.
            guard let img = await ImageCache.cover(url, px: 600) else { return }
            if token == artworkToken { artwork = img }
        }
    }

    // MARK: - The player outside the app (lock screen, Control Center, widget)

    private struct CommandFlags: Equatable {
        var shuffle: Bool, repeatMode: RepeatMode, next: Bool, prev: Bool
    }
    private var lastCommandFlags: CommandFlags?

    private func updateNowPlayingInfo() {
        // The home-screen widget: drawn again only when the track, play/pause or the heart changed.
        WidgetPublisher.publish(track: current, playing: isPlaying, artwork: artwork, signedIn: SessionStore.shared.phase == .ready)

        if #available(iOS 27.0, *) {
            (systemPlayer as? SystemPlayer)?.show(current.map { track in
                SystemPlayer.Shown(
                    track: track, durationMs: durationMs, state: state, rate: track.isEpisode ? Engine.playbackSpeed : 1,
                    shuffle: isShuffle, repeatMode: repeatMode, canGoNext: canGoNext,
                    liked: LibraryStore.shared.heartKey(track) == nil ? nil : LibraryStore.shared.isLiked(track),
                    positionMs: positionMs)
            })
            return
        }

        // Reflect shuffle/repeat on the lock screen / Control Center, and keep
        // skip availability mode-aware (canGoNext already accounts for
        // shuffle/repeat/queue position).
        let cc = MPRemoteCommandCenter.shared()
        // The four command flags only when one changed, not every tick.
        let flags = CommandFlags(shuffle: isShuffle, repeatMode: repeatMode, next: canGoNext, prev: hasNowPlaying)
        if flags != lastCommandFlags {
            lastCommandFlags = flags
            cc.changeShuffleModeCommand.currentShuffleType = isShuffle ? .items : .off
            cc.changeRepeatModeCommand.currentRepeatType = repeatMode.mpRepeatType
            cc.nextTrackCommand.isEnabled = canGoNext
            cc.previousTrackCommand.isEnabled = hasNowPlaying
        }

        guard let track = current else {
            // The queue went: the lock screen shows nothing either (once).
            if lastShown != nil {
                lastShown = nil
                MPNowPlayingInfoCenter.default().nowPlayingInfo = nil
            }
            return
        }
        // Published only when what it shows changed: the system runs the elapsed time on from
        // the rate, so a tick that only moved the position as expected publishes nothing.
        let rate = track.isEpisode ? Engine.playbackSpeed : 1.0
        let shown = NowPlayingShown(track: track, durationMs: durationMs, playing: isPlaying, rate: rate,
                                    shuffle: isShuffle, repeatMode: repeatMode, artwork: artwork.map(ObjectIdentifier.init))
        let now = Date()
        let expected = lastPublishedPositionMs + (lastShown?.playing == true ? Int64(now.timeIntervalSince(lastPublishedAt) * 1000 * (lastShown?.rate ?? 1)) : 0)
        if shown == lastShown && abs(positionMs - expected) < 1500 { return }
        lastShown = shown
        lastPublishedPositionMs = positionMs
        lastPublishedAt = now
        // What the engine refuses for the item (a station: seek, shuffle, repeat) is not offered.
        cc.changePlaybackPositionCommand.isEnabled = Engine.allows(track.kind, "seek")
        cc.changeShuffleModeCommand.isEnabled = Engine.allows(track.kind, "shuffle")
        cc.changeRepeatModeCommand.isEnabled = Engine.allows(track.kind, "repeat")
        var info: [String: Any] = [
            MPMediaItemPropertyTitle: track.name,
            MPMediaItemPropertyArtist: track.artistLine,
            MPMediaItemPropertyAlbumTitle: track.isLive ? track.station : track.albumName,
            MPMediaItemPropertyPlaybackDuration: track.isLive ? 0 : Double(durationMs) / 1000,
            MPNowPlayingInfoPropertyElapsedPlaybackTime: Double(positionMs) / 1000,
            MPNowPlayingInfoPropertyPlaybackRate: isPlaying ? rate : 0.0,
            MPNowPlayingInfoPropertyIsLiveStream: track.isLive,
        ]
        if let artwork {
            // One artwork object a picture, made when the picture changes.
            if publishedArtwork?.image !== artwork {
                publishedArtwork = (artwork, MPMediaItemArtwork(boundsSize: artwork.size) { _ in artwork })
            }
            info[MPMediaItemPropertyArtwork] = publishedArtwork?.item
        }
        MPNowPlayingInfoCenter.default().nowPlayingInfo = info
    }

    /// What the lock screen last showed, to publish only a change.
    private struct NowPlayingShown: Equatable {
        let track: Track
        let durationMs: Int64
        let playing: Bool
        let rate: Double // an episode's speed
        let shuffle: Bool
        let repeatMode: RepeatMode
        let artwork: ObjectIdentifier?
    }
    private var lastShown: NowPlayingShown?
    private var lastPublishedPositionMs: Int64 = 0
    private var lastPublishedAt = Date.distantPast
    private var publishedArtwork: (image: UIImage, item: MPMediaItemArtwork)?

    private func configureRemoteCommandCenter() {
        let cc = MPRemoteCommandCenter.shared()
        cc.playCommand.addTarget { [weak self] _ in
            Task { @MainActor in self?.resume() }
            return .success
        }
        cc.pauseCommand.addTarget { [weak self] _ in
            Task { @MainActor in self?.pause() }
            return .success
        }
        cc.togglePlayPauseCommand.addTarget { [weak self] _ in
            Task { @MainActor in self?.togglePlayPause() }
            return .success
        }
        cc.nextTrackCommand.addTarget { [weak self] _ in
            Task { @MainActor in self?.next() }
            return .success
        }
        cc.previousTrackCommand.addTarget { [weak self] _ in
            Task { @MainActor in self?.previous() }
            return .success
        }
        cc.changePlaybackPositionCommand.addTarget { [weak self] event in
            guard let event = event as? MPChangePlaybackPositionCommandEvent else { return .commandFailed }
            let position = Int64(event.positionTime * 1000)
            Task { @MainActor in self?.seek(to: position) }
            return .success
        }
        // Shuffle / repeat from Control Center + the lock screen, mapped onto the
        // engine via setShuffle/setRepeat (their current state is published back
        // through updateNowPlayingInfo's currentShuffleType/currentRepeatType).
        cc.changeShuffleModeCommand.addTarget { [weak self] event in
            guard let event = event as? MPChangeShuffleModeCommandEvent else { return .commandFailed }
            let on = event.shuffleType != .off
            Task { @MainActor in self?.setShuffle(on) }
            return .success
        }
        cc.changeRepeatModeCommand.addTarget { [weak self] event in
            guard let event = event as? MPChangeRepeatModeCommandEvent else { return .commandFailed }
            let mode = RepeatMode(mp: event.repeatType)
            Task { @MainActor in self?.setRepeatMode(mode) }
            return .success
        }
    }
}

private extension Track {
    /// Adapts a podcast episode to a Track so the Now Playing UI can render it
    /// like any other queue item (mirrors the engine's `Episode.AsTrack`).
    init(episode: Episode) {
        self.init(
            id: episode.id, name: episode.title, durationMs: episode.durationMs,
            artistLine: episode.podcastName, albumName: episode.podcastName,
            artworkUrl: episode.artworkUrl
        )
        isEpisode = true
    }
}

/// The playing position, apart from the player's state: it changes four times a second, and only
/// the views that show it observe it (the mini player's bar, the scrubber, the synced lyrics).
final class PlaybackClock: ObservableObject {
    @Published var positionMs: Int64 = 0
}
