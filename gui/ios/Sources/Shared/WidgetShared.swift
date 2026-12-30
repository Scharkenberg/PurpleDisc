import AppIntents
import Foundation
#if canImport(WidgetKit)
import WidgetKit
#endif

// Shared by the app and its widget extension: what the widget shows, kept in the app group's
// container (the app writes it on a change, the widget reads it), and the widget's buttons.

/// What the home-screen widget shows. The wash colors are the cover's color at the strength the
/// engine allows over the widget's dark and light surfaces, as 0xAARRGGBB (alpha = strength); 0
/// for none. `liked` is nil where the item has no heart; `repeatMode` is 0 off, 1 all, 2 one;
/// `canBan` and `canRadio` say whether the item is a track Don't recommend and the song's radio
/// take (as on Android: WidgetShown in WidgetViews.kt).
struct WidgetShown: Codable, Equatable {
    var signedIn: Bool
    var title = ""
    var artist = ""
    var coverKey = ""
    var washDark: UInt32 = 0
    var washLight: UInt32 = 0
    var playing = false
    var liked: Bool?
    var shuffle = false
    var repeatMode = 0
    var canBan = false
    var canRadio = false

    /// Something was played: its title shows and Play goes on with the saved queue.
    var hasTrack: Bool { signedIn && !title.isEmpty }

    init(signedIn: Bool, title: String = "", artist: String = "", coverKey: String = "", playing: Bool = false, liked: Bool? = nil) {
        self.signedIn = signedIn
        self.title = title
        self.artist = artist
        self.coverKey = coverKey
        self.playing = playing
        self.liked = liked
    }

    // A file written before a field existed reads with that field's default.
    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        signedIn = try c.decode(Bool.self, forKey: .signedIn)
        title = try c.decodeIfPresent(String.self, forKey: .title) ?? ""
        artist = try c.decodeIfPresent(String.self, forKey: .artist) ?? ""
        coverKey = try c.decodeIfPresent(String.self, forKey: .coverKey) ?? ""
        washDark = try c.decodeIfPresent(UInt32.self, forKey: .washDark) ?? 0
        washLight = try c.decodeIfPresent(UInt32.self, forKey: .washLight) ?? 0
        playing = try c.decodeIfPresent(Bool.self, forKey: .playing) ?? false
        liked = try c.decodeIfPresent(Bool.self, forKey: .liked)
        shuffle = try c.decodeIfPresent(Bool.self, forKey: .shuffle) ?? false
        repeatMode = try c.decodeIfPresent(Int.self, forKey: .repeatMode) ?? 0
        canBan = try c.decodeIfPresent(Bool.self, forKey: .canBan) ?? false
        canRadio = try c.decodeIfPresent(Bool.self, forKey: .canRadio) ?? false
    }
}

/// The widget's colors, the one place both targets read them (the app measures the cover's wash
/// against the surfaces and texts; the extension draws with them). The app's own theme values,
/// as Android's widget colors (values/colors.xml, values-night/colors.xml).
enum WidgetPalette {
    static let surfaceDark: UInt32 = 0x1A1321, surfaceLight: UInt32 = 0xF6EFFC
    static let textDark: UInt32 = 0xEBE1F2, textLight: UInt32 = 0x1C1623
    static let text2Dark: UInt32 = 0xD0C2DC, text2Light: UInt32 = 0x4B4058
    /// The mark's purple, the widget's one accent.
    static let purple: UInt32 = 0x9A45FF

    /// "#rrggbb", as the engine takes a color.
    static func hex(_ rgb: UInt32) -> String { String(format: "#%06x", rgb & 0xFFFFFF) }
}

enum WidgetStore {
    /// The app group both targets carry (docs/IOS_WIDGET.md: register it for the App ID).
    static let group = "group.dev.scharkenberg.PurpleDisc"
    /// The widget's kind, for reloading its timeline.
    static let kind = "PurpleDiscPlayer"

    private static var dir: URL? {
        FileManager.default.containerURL(forSecurityApplicationGroupIdentifier: group)?.appendingPathComponent("widget", isDirectory: true)
    }

    static var coverURL: URL? { dir?.appendingPathComponent("cover.jpg") }

    static func read() -> WidgetShown? {
        guard let url = dir?.appendingPathComponent("shown.json"), let data = try? Data(contentsOf: url) else { return nil }
        return try? JSONDecoder().decode(WidgetShown.self, from: data)
    }

    static func write(_ shown: WidgetShown) {
        guard let dir, let data = try? JSONEncoder().encode(shown) else { return }
        try? FileManager.default.createDirectory(at: dir, withIntermediateDirectories: true)
        try? data.write(to: dir.appendingPathComponent("shown.json"), options: .atomic)
    }

    /// A new track's cover at widget size; nil (a track without one) removes the old one.
    static func writeCover(_ jpeg: Data?) {
        guard let dir, let url = coverURL else { return }
        try? FileManager.default.createDirectory(at: dir, withIntermediateDirectories: true)
        if let jpeg { try? jpeg.write(to: url, options: .atomic) } else { try? FileManager.default.removeItem(at: url) }
    }

    static func clear() {
        if let dir { try? FileManager.default.removeItem(at: dir) }
    }

    /// The widget draws again; called by the app only when what it shows changed.
    static func reload() {
        #if canImport(WidgetKit)
        WidgetCenter.shared.reloadTimelines(ofKind: kind)
        #endif
    }
}

// The widget's buttons. As AudioPlaybackIntent they run in the app's process (started if it
// is not running), where the player is; the extension only names them.

struct WidgetPlayPauseIntent: AudioPlaybackIntent {
    static let title: LocalizedStringResource = "Play or pause"
    static let isDiscoverable = false

    func perform() async throws -> some IntentResult {
        #if !WIDGET_EXTENSION
        await WidgetActions.playPause()
        #endif
        return .result()
    }
}

struct WidgetNextIntent: AudioPlaybackIntent {
    static let title: LocalizedStringResource = "Next track"
    static let isDiscoverable = false

    func perform() async throws -> some IntentResult {
        #if !WIDGET_EXTENSION
        await WidgetActions.step(next: true)
        #endif
        return .result()
    }
}

struct WidgetPreviousIntent: AudioPlaybackIntent {
    static let title: LocalizedStringResource = "Previous"
    static let isDiscoverable = false

    func perform() async throws -> some IntentResult {
        #if !WIDGET_EXTENSION
        await WidgetActions.step(next: false)
        #endif
        return .result()
    }
}

struct WidgetLikeIntent: AudioPlaybackIntent {
    static let title: LocalizedStringResource = "Like"
    static let isDiscoverable = false

    func perform() async throws -> some IntentResult {
        #if !WIDGET_EXTENSION
        await WidgetActions.like()
        #endif
        return .result()
    }
}

struct WidgetShuffleIntent: AudioPlaybackIntent {
    static let title: LocalizedStringResource = "Shuffle"
    static let isDiscoverable = false

    func perform() async throws -> some IntentResult {
        #if !WIDGET_EXTENSION
        await WidgetActions.shuffle()
        #endif
        return .result()
    }
}

struct WidgetRepeatIntent: AudioPlaybackIntent {
    static let title: LocalizedStringResource = "Repeat"
    static let isDiscoverable = false

    func perform() async throws -> some IntentResult {
        #if !WIDGET_EXTENSION
        await WidgetActions.cycleRepeat()
        #endif
        return .result()
    }
}

struct WidgetBanIntent: AudioPlaybackIntent {
    static let title: LocalizedStringResource = "Don't recommend"
    static let isDiscoverable = false

    func perform() async throws -> some IntentResult {
        #if !WIDGET_EXTENSION
        await WidgetActions.ban()
        #endif
        return .result()
    }
}

struct WidgetRadioIntent: AudioPlaybackIntent {
    static let title: LocalizedStringResource = "Song radio"
    static let isDiscoverable = false

    func perform() async throws -> some IntentResult {
        #if !WIDGET_EXTENSION
        await WidgetActions.radio()
        #endif
        return .result()
    }
}