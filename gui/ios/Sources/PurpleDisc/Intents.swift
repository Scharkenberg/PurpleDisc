import AppIntents
import CoreSpotlight
import UniformTypeIdentifiers

// In-app intents (no extension): Play/Pause, Next and Play Flow, offered to Shortcuts, Siri
// and Spotlight as App Shortcuts. Their phrases are in AppShortcuts.xcstrings.

/// A shortcut that cannot do what it asks: Shortcuts shows its text.
struct IntentRefusal: Error, CustomLocalizedStringResourceConvertible {
    let localizedStringResource: LocalizedStringResource
}

/// Waits for the session a cold start signs in (a shortcut may run before the app's first page
/// did); throws when no account is signed in.
@MainActor private func signedIn() async throws {
    let session = SessionStore.shared
    if session.phase == .launching { await session.bootstrap() }
    guard session.phase == .ready else {
        throw IntentRefusal(localizedStringResource: "Sign in to Purple Disc first.")
    }
}

struct PlayPauseIntent: AppIntent {
    static let title: LocalizedStringResource = "Play or pause"

    @MainActor func perform() async throws -> some IntentResult {
        try await signedIn()
        guard PlayerController.shared.hasNowPlaying else { throw IntentRefusal(localizedStringResource: "Nothing is playing.") }
        PlayerController.shared.togglePlayPause()
        return .result()
    }
}

struct NextTrackIntent: AppIntent {
    static let title: LocalizedStringResource = "Next track"

    @MainActor func perform() async throws -> some IntentResult {
        try await signedIn()
        guard PlayerController.shared.canGoNext else { throw IntentRefusal(localizedStringResource: "Nothing is playing.") }
        PlayerController.shared.next()
        return .result()
    }
}

struct PlayFlowIntent: AppIntent {
    static let title: LocalizedStringResource = "Play Flow"
    static let openAppWhenRun = true

    @MainActor func perform() async throws -> some IntentResult {
        try await signedIn()
        PlayerController.shared.playFetched { (try? await Engine.flow()) ?? [] }
        return .result()
    }
}

struct PurpleDiscShortcuts: AppShortcutsProvider {
    static var appShortcuts: [AppShortcut] {
        AppShortcut(intent: PlayFlowIntent(), phrases: ["Play Flow in \(.applicationName)"],
                    shortTitle: "Play Flow", systemImageName: "infinity")
        AppShortcut(intent: PlayPauseIntent(), phrases: ["Play or pause \(.applicationName)"],
                    shortTitle: "Play or pause", systemImageName: "playpause.fill")
        AppShortcut(intent: NextTrackIntent(), phrases: ["Next song in \(.applicationName)"],
                    shortTitle: "Next track", systemImageName: "forward.fill")
    }
}

/// The account's playlists in Spotlight: what changed since the last index is indexed or removed
/// (the last index is kept across launches) and all goes at sign-out; a result tapped opens its
/// playlist (MainTabView).
enum Spotlight {
    private static let domain = "playlists"
    private static let key = "spotlightIndexed"

    /// Each indexed playlist's name and owner by uid ("playlist:<id>"), as the index holds them.
    @MainActor private static var indexed: [String: String] {
        get { UserDefaults.standard.dictionary(forKey: key) as? [String: String] ?? [:] }
        set { UserDefaults.standard.set(newValue, forKey: key) }
    }

    @MainActor static func index(_ playlists: [Playlist]) {
        var now: [String: String] = [:]
        for p in playlists { now["playlist:\(p.id)"] = p.name + "\u{1}" + p.owner }
        let was = indexed
        guard now != was else { return }
        let gone = was.keys.filter { now[$0] == nil }
        let items = playlists.filter { was["playlist:\($0.id)"] != now["playlist:\($0.id)"] }.map { p in
            let a = CSSearchableItemAttributeSet(contentType: .content)
            a.title = p.name
            a.contentDescription = p.owner
            return CSSearchableItem(uniqueIdentifier: "playlist:\(p.id)", domainIdentifier: domain, attributeSet: a)
        }
        indexed = now
        if !gone.isEmpty { CSSearchableIndex.default().deleteSearchableItems(withIdentifiers: gone) }
        if !items.isEmpty { CSSearchableIndex.default().indexSearchableItems(items) }
    }

    @MainActor static func clear() {
        indexed = [:]
        CSSearchableIndex.default().deleteAllSearchableItems()
    }

    /// The playlist a tapped result names ("playlist:<id>"), nil for none.
    static func playlist(_ activity: NSUserActivity) -> LinkedItem? {
        guard let uid = activity.userInfo?[CSSearchableItemActivityIdentifier] as? String, uid.hasPrefix("playlist:") else { return nil }
        return LinkedItem(kind: "playlist", id: String(uid.dropFirst("playlist:".count)))
    }
}
