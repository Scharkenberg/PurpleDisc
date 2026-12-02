import AppIntents
import CoreSpotlight
import UniformTypeIdentifiers

// In-app intents (no extension): Play/Pause, Next and Play Flow, offered to Shortcuts, Siri
// and Spotlight as App Shortcuts. Their phrases are in AppShortcuts.xcstrings.

struct PlayPauseIntent: AppIntent {
    static let title: LocalizedStringResource = "Play or pause"

    @MainActor func perform() async throws -> some IntentResult {
        PlayerController.shared.togglePlayPause()
        return .result()
    }
}

struct NextTrackIntent: AppIntent {
    static let title: LocalizedStringResource = "Next track"

    @MainActor func perform() async throws -> some IntentResult {
        PlayerController.shared.next()
        return .result()
    }
}

struct PlayFlowIntent: AppIntent {
    static let title: LocalizedStringResource = "Play Flow"
    static let openAppWhenRun = true

    @MainActor func perform() async throws -> some IntentResult {
        let tracks = try await Engine.flow()
        if !tracks.isEmpty { PlayerController.shared.playQueue(tracks, startAt: 0) }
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

/// The account's playlists in Spotlight, replaced on each refresh and removed at sign-out.
enum Spotlight {
    private static let domain = "playlists"

    static func index(_ playlists: [Playlist]) {
        let items = playlists.map { p in
            let a = CSSearchableItemAttributeSet(contentType: .content)
            a.title = p.name
            a.contentDescription = p.owner
            return CSSearchableItem(uniqueIdentifier: "playlist:\(p.id)", domainIdentifier: domain, attributeSet: a)
        }
        CSSearchableIndex.default().deleteSearchableItems(withDomainIdentifiers: [domain]) { _ in
            CSSearchableIndex.default().indexSearchableItems(items)
        }
    }

    static func clear() { CSSearchableIndex.default().deleteAllSearchableItems() }
}
