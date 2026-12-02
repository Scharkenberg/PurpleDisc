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

/// Owns the play queue and mirrors the Go engine's transport state for the UI.
/// Polls `PdmobileFinishedCount()` on the schedule of `pollDelay` to notice track completion (the
/// engine has no completion callback across the gomobile boundary) and drives
/// auto-advance client-side, honoring shuffle/repeat — the same pattern the
/// desktop/Android GUIs use.
@MainActor
final class PlayerController: ObservableObject {
    static let shared = PlayerController()

    @Published private(set) var queue: [Track] = []
    @Published private(set) var currentIndex: Int?
    @Published private(set) var current: Track?
    @Published private(set) var state: PlayerState = .stopped
    @Published private(set) var positionMs: Int64 = 0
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
            Task { await Engine.setShuffle(on); pollSoon() }
            // Shuffle changes what "next" means: re-arm (or discard) the preload.
            armPreload()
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
    var canGoNext: Bool {
        guard let currentIndex, !queue.isEmpty else { return false }
        return (isShuffle && queue.count > 1) || repeatMode == .all || currentIndex < queue.count - 1
    }

    private var timer: Timer?
    private var lastFinished = 0
    private var radioSeed: String?           // a search pick whose song radio the engine appends
    private var lastQueueVersion: Int64 = -1 // the engine queue's version as last adopted (tick)
    // Gapless: id of the queue track armed engine-side via Engine.preload, or
    // nil when nothing is armed. When the armed track matches the deterministic
    // next entry at a track boundary, tick() advances the UI pointer without
    // re-issuing a play (the engine already swapped into the preloaded stream).
    private var preloadedId: String?
    private var artworkToken = 0
    private var playbackToken = 0
    private var playbackRequestPending = false
    private var seekToken = 0
    private var seeking = false
    private var volumeTask: Task<Void, Never>?
    private var wasPlayingBeforeInterruption = false
    private var outputSuspended = false
    private var idleSince: Date?

    /// Keep the OS audio output alive this long after pause/stop so brief
    /// track transitions don't tear it down, then suspend it (the oto queue
    /// otherwise renders silence forever, which keeps the app from ever being
    /// suspended in the background).
    private static let outputIdleGrace: TimeInterval = 5

    private init() {
        configureRemoteCommandCenter()
        observeAudioSessionNotifications()
    }

    /// Starts the poll; call once the engine is logged in.
    func start() {
        guard timer == nil else { return }
        lastFinished = Engine.finishedCount()
        pollSoon()
    }

    /// The poll's schedule: 250 ms while playing in the foreground, a second while loading,
    /// playing in the background or driving a Connect device, 5 s otherwise.
    private var pollDelay: TimeInterval {
        let routed = !connectedDeviceAddr.isEmpty
        if state == .playing && !routed {
            return UIApplication.shared.applicationState == .active ? 0.25 : 1
        }
        return state == .loading || state == .playing || routed ? 1 : 5
    }

    /// Polls at once (a command was sent), then on the schedule.
    func pollSoon() { schedulePoll(after: 0.03) }

    private func schedulePoll(after delay: TimeInterval) {
        timer?.invalidate()
        let t = Timer(timeInterval: delay, repeats: false) { [weak self] _ in
            Task { @MainActor in
                guard let self else { return }
                self.tick()
                self.schedulePoll(after: self.pollDelay)
            }
        }
        RunLoop.main.add(t, forMode: .common)
        timer = t
    }

    /// Assigns a published value only when it changed, so an unchanged poll redraws nothing.
    private func assign<T: Equatable>(_ path: ReferenceWritableKeyPath<PlayerController, T>, _ value: T) {
        if self[keyPath: path] != value { self[keyPath: path] = value }
    }

    private var lastFormatVersion: Int64 = -1

    private func tick() {
        LibraryStore.shared.followFavorites()
        // One read of the now-playing version a tick: the format and a station's title follow it.
        let npVersion = Engine.nowPlayingVersion()
        // The play queue follows what the engine added to its queue (a song radio's mix, a
        // remote's edit) when the queue's version moves.
        if !queue.isEmpty, Engine.queueVersion() != lastQueueVersion, let snap = Engine.queueSnapshot() {
            adoptEngineQueue(snap)
        }
        if !playbackRequestPending {
            assign(\.state, PlayerState(rawValue: Engine.state()) ?? .stopped)
            if !seeking { assign(\.positionMs, Engine.positionMS()) }
            // The engine reports 0 for podcast episodes; fall back to the
            // client-known duration so the scrubber / lock screen stay usable.
            let engineDuration = Engine.durationMS()
            assign(\.durationMs, engineDuration > 0 ? engineDuration : (current?.durationMs ?? 0))
            // the format moves only with the now-playing version
            if npVersion != lastFormatVersion {
                lastFormatVersion = npVersion
                assign(\.formatLabel, Engine.format())
                assign(\.formatChip, Engine.formatChip())
            }
            assign(\.isPreview, current != nil && Engine.isPreview())
        }
        let addr = Engine.connectedDevice()
        assign(\.connectedDeviceAddr, addr)
        // Routing dropped back to local (e.g. the engine disconnected): forget
        // the captured device name so the casting banner disappears cleanly.
        if addr.isEmpty { assign(\.connectedDeviceName, "") }
        // Reflect the engine's shuffle/repeat truth — its own queue locally,
        // or the routed remote host's snapshot while casting / driven externally.
        reconcileTransportModes()

        let finished = Engine.finishedCount()
        if playbackRequestPending {
            lastFinished = finished
        } else if finished != lastFinished {
            lastFinished = finished
            // Gapless: if the deterministic next track was preloaded and the
            // engine kept playing across the boundary, it already swapped into
            // it — advance the UI pointer without re-issuing a play (which
            // would cut the audio for a full network re-resolve). Any other
            // outcome (preload failed/cleared, engine stopped, mode changed)
            // falls back to the plain advance.
            if let n = deterministicNextIndex(), let armed = preloadedId,
               queue.indices.contains(n), queue[n].id == armed,
               PlayerState(rawValue: Engine.state()) == .playing {
                seamlessAdvance(to: n)
            } else {
                advance(auto: true)
            }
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
        let idx = list.firstIndex(of: track) ?? 0
        queue = list
        currentIndex = idx
        newList()
        playCurrent()
        syncEngineQueue()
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

    func playQueue(_ tracks: [Track], startAt index: Int = 0) {
        guard !tracks.isEmpty else { return }
        queue = tracks
        currentIndex = min(max(index, 0), tracks.count - 1)
        newList()
        playCurrent()
        syncEngineQueue()
    }

    /// A new list: a search pick's song radio under its mix's context (the engine tops it up),
    /// any other list under none, so the engine appends nothing behind it. A store, not a request.
    private func newList() {
        if let first = currentIndex.flatMap({ queue.indices.contains($0) ? queue[$0] : nil }), first.isLive {
            Engine.setListenContext("livestream", first.id)   // a station's own context
        } else {
            Engine.setListenContext(radioSeed == nil ? "" : "track_mix_contextual", radioSeed ?? "")
        }
        radioSeed = nil
    }

    /// Plays a station, the stations of `list` as the queue so Next and Previous step through them.
    func playStation(_ s: Station, in list: [Station]) {
        guard s.canPlay else { return }
        let rows = list.map(\.asTrack)
        playQueue(rows.isEmpty ? [s.asTrack] : rows, startAt: list.firstIndex { $0.id == s.id } ?? 0)
    }

    private var lastNowPlayingVersion: Int64 = -1

    /// A whole album or playlist queued by the engine; the play queue then takes the engine's.
    func queueCollection(_ kind: String, _ id: String, next: Bool) async -> Int {
        let n = await Engine.queueCollection(kind, id, next: next)
        if n > 0, let snap = Engine.queueSnapshot() { adoptEngineQueue(snap) }
        return n
    }

    /// The engine queue as the play queue (a queued album, a song radio's top-up, a remote's
    /// edit), keeping the playing row.
    private func adoptEngineQueue(_ snap: Engine.QueueSnapshot) {
        lastQueueVersion = snap.version
        guard !snap.tracks.isEmpty else { return }
        queue = snap.tracks
        if snap.index >= 0, snap.index < snap.tracks.count { currentIndex = snap.index }
        preloadedId = nil
        armPreload()
    }

    func playEpisode(_ episode: Episode) {
        queue = []
        currentIndex = nil
        // Episodes empty the queue, so any armed next-track preload is stale.
        preloadedId = nil
        Task { await Engine.clearPreload() }
        // Mirror the now-empty queue to the engine (podcasts aren't queue items).
        syncEngineQueue()
        current = Track(episode: episode)
        seekToken += 1
        seeking = false
        positionMs = 0
        durationMs = episode.durationMs
        state = .loading
        formatLabel = ""
        formatChip = ""
        isPreview = false
        loadArtwork(url: episode.artworkUrl)
        // Re-baseline so a finish from the previous track landing in the same
        // poll window doesn't trigger a spurious advance.
        lastFinished = Engine.finishedCount()
        beginAudioPlayback()
        playbackToken += 1
        let token = playbackToken
        playbackRequestPending = true
        Task {
            let started = await Engine.playItem("episode", episode.id, durationMs: episode.durationMs)
            guard token == playbackToken else { return }
            lastFinished = Engine.finishedCount()
            playbackRequestPending = false
            state = started ? (PlayerState(rawValue: Engine.state()) ?? .loading) : .errored
            pollSoon()
        }
    }

    private func playCurrent() {
        guard let idx = currentIndex, queue.indices.contains(idx) else { return }
        let track = queue[idx]
        current = track
        seekToken += 1
        seeking = false
        loadArtwork(url: track.artworkUrl)
        positionMs = 0
        durationMs = track.durationMs
        state = .loading
        formatLabel = ""
        formatChip = ""
        isPreview = false
        // A full play discards any armed preload engine-side; forget ours too
        // so armPreload() re-arms (or clears) from scratch once the start lands.
        preloadedId = nil
        // Re-baseline so a finish from the previous track landing in the same
        // poll window doesn't trigger a spurious advance past this one.
        lastFinished = Engine.finishedCount()
        beginAudioPlayback()
        playbackToken += 1
        let token = playbackToken
        playbackRequestPending = true
        Task {
            // Played as its kind (a station from the live edge), from the queue the app holds.
            let started = await Engine.playItem(track.kind, track.id, durationMs: track.durationMs)
            guard token == playbackToken else { return }
            lastFinished = Engine.finishedCount()
            playbackRequestPending = false
            state = started ? (PlayerState(rawValue: Engine.state()) ?? .loading) : .errored
            pollSoon()
            // Gapless: arm the deterministic next track once this one is live.
            if started { armPreload() }
        }
    }

    // MARK: - Gapless preload

    /// True when the engine performs a seamless boundary swap (gapless or
    /// crossfade) — the only modes where preloading the next track pays off.
    private var seamless: Bool { Engine.gapless() || Engine.crossfadeMS() > 0 }

    /// The queue position tick() will advance to when the current track ends
    /// naturally, or nil when it isn't knowable up front (shuffle, repeat-one,
    /// end of queue without repeat-all).
    private func deterministicNextIndex() -> Int? {
        guard let idx = currentIndex, !queue.isEmpty, !isShuffle, repeatMode != .one else { return nil }
        if idx + 1 < queue.count { return idx + 1 }
        if repeatMode == .all { return 0 }
        return nil
    }

    /// The track worth preloading, or nil. Never preload while routed to a
    /// Connect remote: the remote streams its own audio, so a local preload
    /// would download a duplicate stream for nothing.
    private func nextTrackForPreload() -> Track? {
        // Nothing follows a station seamlessly, nor does one follow: the engine refuses to queue one.
        guard seamless, connectedDeviceAddr.isEmpty, current.map({ Engine.allows($0.kind, "queue") }) ?? true,
              let n = deterministicNextIndex(), Engine.allows(queue[n].kind, "queue") else { return nil }
        return queue[n]
    }

    /// Arms the deterministic next track engine-side (or discards a stale
    /// preload when the upcoming track is no longer knowable).
    private func armPreload() {
        let next = nextTrackForPreload()
        if let next {
            guard next.id != preloadedId else { return }
            preloadedId = next.id
            Task { await Engine.preload(id: next.id) }
        } else if preloadedId != nil {
            preloadedId = nil
            Task { await Engine.clearPreload() }
        }
    }

    /// Advances the UI to `queue[n]` after the engine performed a seamless
    /// swap — the preloaded track is already audible, so no `Engine.play`
    /// re-resolve, no `.loading` flash, then the new next is armed.
    private func seamlessAdvance(to n: Int) {
        currentIndex = n
        let track = queue[n]
        current = track
        seekToken += 1
        seeking = false
        positionMs = 0
        let engineDuration = Engine.durationMS()
        durationMs = engineDuration > 0 ? engineDuration : track.durationMs
        state = .playing
        formatLabel = Engine.format()
        formatChip = Engine.formatChip()
        isPreview = Engine.isPreview()
        loadArtwork(url: track.artworkUrl)
        preloadedId = nil
        armPreload()
        // Keep the engine cursor aligned after a gapless promote.
        syncEngineQueueIndex()
        updateNowPlayingInfo()
    }

    func togglePlayPause() {
        guard hasNowPlaying else { return }
        if !isPlaying { beginAudioPlayback() }
        Task { await Engine.togglePause(); pollSoon() }
    }
    func pause() { Task { await Engine.pause(); pollSoon() } }
    func resume() {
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

    func next() { advance(auto: false) }

    func previous() {
        if (positionMs >= 3000 && current.map({ Engine.allows($0.kind, "seek") }) ?? true) || currentIndex == nil { // from 3 s in, restart the track
            seek(to: 0)
            return
        }
        guard let idx = currentIndex, !queue.isEmpty else { return }
        var newIndex = idx - 1
        if newIndex < 0 {
            newIndex = repeatMode == .all ? queue.count - 1 : 0
        }
        currentIndex = newIndex
        playCurrent()
        syncEngineQueueIndex()
    }

    private func advance(auto: Bool) {
        guard !queue.isEmpty, let idx = currentIndex else {
            if auto { stopPlayback() }
            return
        }
        if auto && repeatMode == .one {
            // The engine is Stopped once a track finishes (its decode loop has
            // exited), so seek+resume are no-ops — restart the track instead.
            playCurrent()
            return
        }
        var newIndex: Int
        if isShuffle && queue.count > 1 && Engine.allows(queue[idx].kind, "shuffle") {
            repeat { newIndex = Int.random(in: 0..<queue.count) } while newIndex == idx
        } else {
            newIndex = idx + 1
        }
        if newIndex >= queue.count {
            guard repeatMode == .all else {
                if auto { stopPlayback() }
                return
            }
            newIndex = 0
        }
        currentIndex = newIndex
        playCurrent()
        syncEngineQueueIndex()
    }

    func stopPlayback() {
        playbackToken += 1
        playbackRequestPending = false
        seekToken += 1
        seeking = false
        preloadedId = nil
        Task {
            await Engine.stop()
            await Engine.clearPreload()
            pollSoon()
        }
        current = nil
        currentIndex = nil
        queue = []
        state = .stopped
        isPreview = false
        // Clear the engine-mirrored queue too so remotes don't show a stale one.
        syncEngineQueue()
        MPNowPlayingInfoCenter.default().nowPlayingInfo = nil
    }

    // MARK: - Up-Next queue editing

    /// Whether the row at `index` is the one currently playing (never removable).
    func isCurrentQueueRow(_ index: Int) -> Bool { index == currentIndex }

    /// Start the queued row at `index` (Up-Next tap-to-jump). Mirrors the
    /// advance/previous path: repoint the cursor, (re)start it, align the engine.
    func jumpToQueueIndex(_ index: Int) {
        guard queue.indices.contains(index) else { return }
        currentIndex = index
        playCurrent()
        syncEngineQueueIndex()
    }

    /// Remove the Up-Next rows at `offsets` (the currently playing row can't be
    /// removed — the engine guards this too, so playback never cuts out). Removes
    /// high-to-low so the surviving indices stay valid for both queues.
    func removeFromQueue(atOffsets offsets: IndexSet) {
        let indices = offsets.sorted(by: >).filter { queue.indices.contains($0) && $0 != currentIndex }
        guard !indices.isEmpty else { return }
        for i in indices {
            queue.remove(at: i)
            if let ci = currentIndex, i < ci { currentIndex = ci - 1 }
        }
        let idx = currentIndex ?? -1
        Task {
            for i in indices { await Engine.queueRemove(i) }
            await Engine.setQueueIndex(idx)
        }
        // What plays next may have changed: drop and re-arm the gapless preload.
        preloadedId = nil
        armPreload()
    }

    /// Reorder the queue (drag-to-reorder in the Up-Next list). Translates
    /// SwiftUI's insert-before `destination` to the engine's final-index `to`,
    /// then remaps the cursor with the exact arithmetic the engine's Move uses so
    /// the local index and the engine cursor stay identical.
    func moveInQueue(fromOffsets source: IndexSet, toOffset destination: Int) {
        guard let from = source.first else { return }
        let to = destination > from ? destination - 1 : destination
        guard from != to, queue.indices.contains(from), queue.indices.contains(to) else { return }
        let track = queue.remove(at: from)
        queue.insert(track, at: to)
        // Same remap as internal/queue Move: remove-at-from then insert-at-to.
        func remap(_ x: Int) -> Int {
            var x = x
            if x == from { return to }
            if x > from { x -= 1 }
            if x >= to { x += 1 }
            return x
        }
        if let ci = currentIndex { currentIndex = remap(ci) }
        let idx = currentIndex ?? -1
        Task {
            await Engine.queueMove(from: from, to: to)
            await Engine.setQueueIndex(idx)
        }
        preloadedId = nil
        armPreload()
    }

    /// Insert `track` to play right after the current one ("Play next"). Starts
    /// it directly when nothing is queued yet.
    func playNext(_ track: Track) {
        guard current != nil, let ci = currentIndex, queue.indices.contains(ci) else {
            play(track)
            return
        }
        queue.insert(track, at: ci + 1) // after current; cursor unchanged
        Task { await Engine.queueInsertNext(track) }
        preloadedId = nil
        armPreload()
    }

    /// Append `track` to the end of the queue ("Add to queue"), the engine's row with it.
    /// Starts it directly when nothing is queued yet.
    func addToQueue(_ track: Track) {
        guard current != nil, !queue.isEmpty else {
            play(track)
            return
        }
        queue.append(track)
        Task { await Engine.queueAppend(track) }
        preloadedId = nil
        armPreload()
    }

    /// Clear every queued row except the one playing ("Clear" in Up Next); stops
    /// playback outright when nothing is playing.
    func clearQueue() {
        guard let ci = currentIndex, queue.indices.contains(ci) else {
            stopPlayback()
            return
        }
        queue = [queue[ci]]
        currentIndex = 0
        preloadedId = nil
        syncEngineQueue()
        armPreload()
    }

    // MARK: - Engine queue sync (app queue -> engine)

    /// Push the whole app queue + current index into the engine so web/Connect
    /// remotes see the real queue and `/next`+`/prev` walk it. Called whenever the
    /// queue CONTENT changes; index-only moves use `syncEngineQueueIndex()`.
    /// Best-effort — the JSON is built on the main actor, the sync runs off it.
    private func syncEngineQueue() {
        let json = Engine.queueJSON(queue)
        let idx = currentIndex ?? -1
        Task {
            await Engine.setQueueJSON(json)
            await Engine.setQueueIndex(idx)
        }
    }

    /// Align the engine queue's cursor to the current index after an index-only
    /// change (advance / previous / seamless gapless promote).
    private func syncEngineQueueIndex() {
        let idx = currentIndex ?? -1
        Task { await Engine.setQueueIndex(idx) }
    }

    // MARK: - Radio (song / artist mixes)

    /// Start a "song radio" seeded from `track`. Mirrors the Flow load+play path;
    /// falls back to just the seed track if the mix can't be fetched.
    func startRadio(seededBy track: Track) {
        Task {
            let mix = (try? await Engine.trackMix(track.id)) ?? []
            if mix.isEmpty { play(track) } else { playQueue(mix, startAt: 0) }
        }
    }

    /// Start an "artist radio" seeded from an artist id. No-op if the mix is empty.
    func startArtistRadio(artistID: String) {
        Task {
            let mix = (try? await Engine.artistMix(artistID)) ?? []
            if !mix.isEmpty { playQueue(mix, startAt: 0) }
        }
    }

    func toggleShuffle() { setShuffle(!isShuffle) }

    /// Set shuffle to an explicit state (transport button or lock-screen
    /// command). Writing `isShuffle` triggers its didSet, which forwards to the
    /// engine and re-arms the preload.
    func setShuffle(_ on: Bool) {
        guard on != isShuffle else { return }
        isShuffle = on
    }

    func cycleRepeat() {
        setRepeatMode(RepeatMode(rawValue: (repeatMode.rawValue + 1) % 3) ?? .off)
    }

    /// Set the repeat mode to an explicit value (transport button or lock-screen
    /// command). Forwards to the engine and re-arms the preload since "next" may
    /// have changed.
    func setRepeatMode(_ mode: RepeatMode) {
        guard mode != repeatMode else { return }
        repeatMode = mode
        suppressModeReconcileUntil = Date().addingTimeInterval(Self.modeReconcileGrace)
        let m = mode.rawValue
        Task { await Engine.setRepeat(m); pollSoon() }
        armPreload()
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
            armPreload()
        }
        let engineRepeat = RepeatMode(engine: Engine.getRepeat())
        if engineRepeat != repeatMode {
            repeatMode = engineRepeat
            armPreload()
        }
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
            if outputSuspended { beginAudioPlayback() }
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
    }

    private func handleInterruption(_ userInfo: [AnyHashable: Any]?) {
        guard let raw = userInfo?[AVAudioSessionInterruptionTypeKey] as? UInt,
              let type = AVAudioSession.InterruptionType(rawValue: raw) else { return }
        switch type {
        case .began:
            // Suspend immediately (no grace): the system paused the queue
            // anyway, and only an explicit resume restarts it afterwards.
            wasPlayingBeforeInterruption = isPlaying
            if isPlaying { pause() }
            suspendOutput()
        case .ended:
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
        if reason == .oldDeviceUnavailable && isPlaying { pause() }
    }

    // MARK: - Connect

    func connect(to device: Device) async -> Bool {
        let ok = await Engine.connectDevice(device.addr)
        if ok {
            connectedDeviceAddr = device.addr
            connectedDeviceName = device.name
            // Remote playback streams on the remote: discard the local preload.
            armPreload()
        }
        return ok
    }
    func disconnect() async {
        await Engine.disconnectDevice()
        connectedDeviceAddr = ""
        connectedDeviceName = ""
        // Back to local playback: re-arm the next queue entry if one is knowable.
        armPreload()
    }

    // MARK: - Artwork

    private func loadArtwork(url: String) {
        artworkToken += 1
        let token = artworkToken
        artwork = nil
        guard !url.isEmpty else { return }
        Task {
            if let cached = await ImageCache.shared.image(for: url) {
                if token == artworkToken { artwork = cached }
                return
            }
            guard let data = await Engine.fetch(url), let img = UIImage(data: data) else { return }
            await ImageCache.shared.set(img, for: url)
            if token == artworkToken { artwork = img }
        }
    }

    // MARK: - Now Playing Info Center + Remote Command Center

    private func updateNowPlayingInfo() {
        // Reflect shuffle/repeat on the lock screen / Control Center, and keep
        // skip availability mode-aware (canGoNext already accounts for
        // shuffle/repeat/queue position).
        let cc = MPRemoteCommandCenter.shared()
        cc.changeShuffleModeCommand.currentShuffleType = isShuffle ? .items : .off
        cc.changeRepeatModeCommand.currentRepeatType = repeatMode.mpRepeatType
        cc.nextTrackCommand.isEnabled = canGoNext
        cc.previousTrackCommand.isEnabled = hasNowPlaying

        guard let track = current else { return }
        // Published only when what it shows changed: the system runs the elapsed time on from
        // the rate, so a tick that only moved the position as expected publishes nothing.
        let shown = NowPlayingShown(track: track, durationMs: durationMs, playing: isPlaying,
                                    shuffle: isShuffle, repeatMode: repeatMode, artwork: artwork.map(ObjectIdentifier.init))
        let now = Date()
        let expected = lastPublishedPositionMs + (lastShown?.playing == true ? Int64(now.timeIntervalSince(lastPublishedAt) * 1000) : 0)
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
            MPNowPlayingInfoPropertyPlaybackRate: isPlaying ? 1.0 : 0.0,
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
    }
}
