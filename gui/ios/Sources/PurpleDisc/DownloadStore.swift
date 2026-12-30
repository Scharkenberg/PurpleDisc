import Foundation

/// Drives the premium-only downloads, offline pins and the transient status toast (rendered by
/// `MainTabView`). A download is an engine job with progress and Cancel; files go to
/// Documents/PurpleDisc, which the Files app shows.
@MainActor
final class DownloadStore: ObservableObject {
    static let shared = DownloadStore()

    /// Transient status: the saved folder on success, or an error on failure. `nil` hides the toast.
    @Published var status: String?

    /// Track ids available offline, the engine's set (pins, Smart downloads), so rows can show
    /// a "downloaded" checkmark; read again when the engine's offline version moves.
    @Published private(set) var offlineTrackIDs: Set<String> = []
    /// The engine's download jobs, newest first: read again when their version moves.
    @Published private(set) var jobs: [DownloadJob] = []
    private var offlineVersion: Int64 = -1
    private var downloadsVersion: Int64 = -1
    /// Tracks pinned here whose fetch was not seen finished yet: their note waits for the engine.
    private var pending: [String: String] = [:]
    /// Jobs started here whose end was not told yet.
    private var started: Set<Int64> = []

    /// The player's tick: the engine's offline set and the jobs read when their versions moved.
    func follow(offlineVersion v: Int64, downloadsVersion d: Int64) {
        if v != offlineVersion {
            offlineVersion = v
            Task {
                let ids = await Engine.offlineIDs()
                if ids != offlineTrackIDs { offlineTrackIDs = ids }
                for (id, name) in pending where ids.contains(id) {
                    pending[id] = nil
                    setStatus(String(localized: "“\(name)” is available offline"))
                }
            }
        }
        if d != downloadsVersion {
            downloadsVersion = d
            Task {
                let all = await Engine.downloadJobs()
                if all != jobs { jobs = all }
                for j in all where started.contains(j.id) && !j.active {
                    started.remove(j.id)
                    report(j)
                }
            }
        }
    }

    private var token = 0

    private init() {}

    /// The download folder: Documents/PurpleDisc, shown in the Files app. Set before any download.
    func applyFolder() {
        guard let docs = FileManager.default.urls(for: .documentDirectory, in: .userDomainMask).first else { return }
        Engine.setDownloadDir(docs.appendingPathComponent("PurpleDisc", isDirectory: true).path)
    }

    /// At sign-out: nothing of this account shows for the next one.
    func reset() {
        offlineTrackIDs = []
        jobs = []
        pending = [:]
        started = []
        offlineVersion = -1
        downloadsVersion = -1
        setStatus(nil)
    }

    /// Whether `id` is available offline.
    func isOffline(_ id: String) -> Bool { offlineTrackIDs.contains(id) }

    /// Pin `track` for offline playback (premium-only; the engine fetches it in the background).
    /// It shows as available offline once the engine has it.
    func downloadForOffline(_ track: Track, isPremium: Bool) {
        guard isPremium else {
            setStatus(String(localized: "Requires a paid Deezer plan"))
            return
        }
        if isOffline(track.id) {
            setStatus(String(localized: "“\(track.name)” is already available offline"))
            return
        }
        let name = track.name
        let id = track.id
        setStatus(String(localized: "Saving “\(name)” for offline…"), autoDismiss: false)
        Task {
            let error = await Engine.pinOffline("track", id)
            if !error.isEmpty {
                setStatus(error)
                return
            }
            pending[id] = name
        }
    }

    /// Keeps a whole album or playlist offline (kind "album", "playlist"); the engine fetches it.
    func keepOffline(_ kind: String, id: String, name: String, isPremium: Bool) {
        guard isPremium else {
            setStatus(String(localized: "Requires a paid Deezer plan"))
            return
        }
        Task {
            let error = await Engine.pinOffline(kind, id)
            setStatus(error.isEmpty ? String(localized: "Saving “\(name)” for offline…") : error)
        }
    }

    /// Removes a pin (kind "album", "playlist", or "track").
    func removeOffline(_ kind: String, id: String) {
        Task {
            let error = await Engine.unpinOffline(kind, id)
            if !error.isEmpty { setStatus(error) }
        }
    }

    /// Downloads a track, album or playlist (kind "track", "album", "playlist") as an engine job
    /// that shows its progress and can be canceled. Premium-only.
    func download(_ kind: String, id: String, name: String, isPremium: Bool) {
        guard isPremium else {
            setStatus(String(localized: "Requires a paid Deezer plan"))
            return
        }
        applyFolder()
        Task {
            let job = await Engine.downloadStart(kind, id, title: name)
            guard job > 0 else {
                setStatus(String(localized: "Download failed."))
                return
            }
            started.insert(job)
            setStatus(String(localized: "Downloading “\(name)”…"))
        }
    }

    func download(_ track: Track, isPremium: Bool) { download("track", id: track.id, name: track.name, isPremium: isPremium) }

    func cancel(_ job: DownloadJob) {
        Task { _ = await Engine.downloadCancel(job.id) }
    }

    /// A job started here ended: where its files went, or why not.
    private func report(_ j: DownloadJob) {
        switch j.state {
        case "done":
            setStatus(Self.outcome(j))
        case "failed":
            setStatus(j.error?.isEmpty == false ? j.error : String(localized: "Download failed."))
        default:
            break // canceled: the user knows
        }
    }

    /// What a finished job did: its title downloaded (to the Files app), or the counts when some
    /// tracks failed.
    static func outcome(_ j: DownloadJob) -> String {
        let saved = j.saved ?? 0, failed = j.failed ?? 0
        if failed == 0 { return String(localized: "Downloaded \(j.title ?? "")") }
        if saved == 0 { return j.error?.isEmpty == false ? j.error! : String(localized: "Download failed.") }
        return String(localized: "Downloaded: \(saved), failed: \(failed)")
    }

    /// Show a status note. `autoDismiss` (default) clears it after a few seconds; the in-flight
    /// note passes `false` so it stays until the result replaces it. A token guards against a
    /// stale timer clearing a newer message.
    func setStatus(_ message: String?, autoDismiss: Bool = true) {
        status = message
        token += 1
        guard autoDismiss, message != nil else { return }
        let current = token
        Task {
            try? await Task.sleep(nanoseconds: 4_000_000_000)
            if token == current { status = nil }
        }
    }

    func dismiss() { setStatus(nil) }
}
