import Foundation
import WebKit

/// Drives the app's top-level navigation: bootstrapping the saved session,
/// logging in, the Free-tier premium gate, and logout.
@MainActor
final class SessionStore: ObservableObject {
    static let shared = SessionStore()

    enum Phase: Equatable {
        case launching
        case loggedOut
        case noInternet
        case ready
    }

    @Published private(set) var phase: Phase = .launching
    @Published private(set) var account: Account?
    @Published var lastError: String?
    /// Signed in on the music kept offline alone, for want of a network.
    @Published private(set) var offline = false
    /// The no-internet page is for an audio output that did not open (the sign-in was fine).
    @Published private(set) var noAudio = false
    /// The sign-out still running in the engine: a sign-in waits for it.
    private var loggingOut: Task<Void, Never>?

    private let arlKey = "arl"

    private init() {}

    private var booting: Task<Void, Never>?

    /// Called at app launch (and by a shortcut run before it): try the saved ARL, otherwise show
    /// login. A second call waits for the first.
    func bootstrap() async {
        if let booting { await booting.value; return }
        let t = Task { await runBootstrap() }
        booting = t
        await t.value
    }

    private func runBootstrap() async {
        Engine.setClientInfo(client: "ios", device: "Purple Disc (iOS)")
        // The language the app shows (its own choice in iOS Settings, else the system's).
        Engine.setLanguage(Bundle.main.preferredLocalizations.first ?? "en")
        DownloadStore.shared.applyFolder()
        guard let arl = KeychainStore.load(key: arlKey), !arl.isEmpty else {
            phase = .loggedOut
            return
        }
        await login(arl: arl, persist: false)
    }

    @discardableResult
    func login(arl: String, persist: Bool = true) async -> Bool {
        let trimmed = arl.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !trimmed.isEmpty else { return false }
        lastError = nil
        await loggingOut?.value // a sign-out still on its way would end this session
        loggingOut = nil
        let ok = await Engine.initEngine(arl: trimmed)
        guard ok else {
            // Distinguish "no internet" (kind 2) from an expired/invalid ARL: on
            // a network failure keep the saved ARL and show the retry screen
            // instead of dropping the user back to login.
            switch Engine.loginErrorKind() {
            case 2:
                noAudio = false
                // Music kept offline plays without a network: the engine is in offline mode.
                if await Engine.offlineCollections()?.isEmpty == false {
                    offline = true
                    phase = .ready
                    PlayerController.shared.start()
                    return false
                }
                phase = .noInternet
            case 4:
                noAudio = true // no audio output: its own text and Retry
                phase = .noInternet
            case 1:
                phase = .loggedOut
                lastError = String(localized: "Login failed. Check your ARL and try again.")
            default: // Deezer did not answer: the ARL may be fine
                phase = .loggedOut
                lastError = Engine.text("errorserver")
            }
            return false
        }
        offline = false
        noAudio = false
        if persist && !KeychainStore.save(key: arlKey, value: trimmed) {
            lastError = String(localized: "Couldn't save your login securely. Check the device's security settings.")
        }

        // Free and paid accounts both reach the full UI: the engine streams
        // full-length tracks at standard quality (128 kbps) for Deezer Free,
        // gating only downloads/HiFi. Account parsing may fail while Init
        // succeeds — don't strand the user in that case either.
        account = try? await Engine.account()
        phase = .ready

        PlayerController.shared.start()
        RemoteHostStore.shared.applyOnLaunch()
        await LibraryStore.shared.refreshAll()
        return true
    }

    /// Retries the saved-ARL login after a network failure — driven by the
    /// No-Internet screen's Retry button. `login` re-derives the phase from the
    /// result: `.ready` once back online, `.noInternet` if still offline,
    /// `.loggedOut` on a genuine auth failure.
    func retrySavedLogin() async {
        guard let arl = KeychainStore.load(key: arlKey), !arl.isEmpty else {
            phase = .loggedOut
            return
        }
        await login(arl: arl, persist: false)
    }

    /// Signs another account in with its ARL. When Deezer refuses it, the account before signs in
    /// again and the app stays as it was; true when the switch happened.
    func switchAccount(arl: String) async -> Bool {
        let trimmed = arl.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !trimmed.isEmpty else { return false }
        let old = KeychainStore.load(key: arlKey)
        guard await Engine.initEngine(arl: trimmed), (try? await Engine.account())?.loggedIn == true else {
            if let old, !old.isEmpty { _ = await Engine.initEngine(arl: old) }
            return false
        }
        clearAccountState()
        KeychainStore.save(key: arlKey, value: trimmed)
        account = try? await Engine.account()
        PlayerController.shared.start()
        RemoteHostStore.shared.applyOnLaunch()
        await LibraryStore.shared.refreshAll()
        return true
    }

    /// Signs in again as another member of the Family plan. The app comes up as after a switch
    /// either way: on a failure the engine signed the member before in again. True when it switched.
    func switchProfile(_ userId: String) async -> Bool {
        let ok = await Engine.switchProfile(userId)
        clearAccountState()
        account = try? await Engine.account()
        PlayerController.shared.start()
        RemoteHostStore.shared.applyOnLaunch()
        await LibraryStore.shared.refreshAll()
        return ok
    }

    /// What the app holds of the account signed in: it goes at a sign-out or a switch.
    private func clearAccountState() {
        Spotlight.clear()
        WidgetPublisher.signedOut()
        DiscoverCache.clear()
        PlayerController.shared.stopPlayback()
        PlayerController.shared.stop()
        LibraryStore.shared.reset()
        DownloadStore.shared.reset()
    }

    func logout() {
        KeychainStore.delete(key: arlKey)
        let wasCasting = !PlayerController.shared.connectedDeviceAddr.isEmpty
        clearAccountState()
        offline = false
        // Stop advertising / serving the account over the network — otherwise
        // a paired web remote or Connect peer can keep driving the logged-out
        // account while the app shows the login screen.
        RemoteHostStore.shared.disableAll()
        // Disconnect the active Connect peer BEFORE wiping the session: halt the
        // remote device and clear app-side routing state (connectedDeviceAddr/
        // name) first, then tear down the engine session (control server,
        // Connect-host advertiser, Deezer client). Ordered in one Task so the
        // disconnect lands before logout; the next login re-inits services fresh.
        loggingOut = Task {
            if wasCasting { await PlayerController.shared.disconnect() }
            await Engine.logout()
        }
        // The web sign-in and the story view keep Deezer's cookies (arl, sid) in WebKit's
        // store on disk, outside the Keychain: they go with the session.
        let store = WKWebsiteDataStore.default()
        let kinds = WKWebsiteDataStore.allWebsiteDataTypes()
        store.fetchDataRecords(ofTypes: kinds) { records in
            store.removeData(ofTypes: kinds, for: records.filter { $0.displayName.contains("deezer") }) {}
        }
        account = nil
        phase = .loggedOut
    }
}
