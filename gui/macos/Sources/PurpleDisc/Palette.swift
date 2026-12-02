import SwiftUI

extension Color {
    /// 0xRRGGBB with optional opacity.
    init(hex: UInt32, _ a: Double = 1) {
        self.init(.sRGB,
                  red: Double((hex >> 16) & 0xFF) / 255,
                  green: Double((hex >> 8) & 0xFF) / 255,
                  blue: Double(hex & 0xFF) / 255,
                  opacity: a)
    }
}

// DZ — Deezer 2023 "Electric Violet" brand palette (#A238FF) on a deep
// purple-black, with the magenta "beat" accent for ambient gradients.
enum DZ {
    static let accent    = Color(hex: 0xA238FF) // Deezer purple
    static let accentMag  = Color(hex: 0xC01FC3) // magenta beat pair
    static let windowBG  = Color(hex: 0x14041E) // deep purple-black
    static let sidebarBG = Color(hex: 0x130D1C) // lifted panel
    static let panelBG   = Color(hex: 0x1B1226) // cards / player bar
    static let selTint   = Color(hex: 0xA238FF, 0.30)
    static let nowTint   = Color(hex: 0xA238FF, 0.16)
    static let textPri   = Color(hex: 0xFFFFF3)
    static let textSec   = Color(hex: 0xA2A2AD)
    static let hairline  = Color.white.opacity(0.08)
}

/// Durations shared by every app: a press, a small change, a page or sheet, a cover's crossfade.
/// SwiftUI honors the system's Reduce Motion for the default transitions.
enum Motion {
    static let press = 0.1
    static let small = 0.15
    static let page = 0.3
    static let cover = 0.2
}

/// A cover's color with as much opacity as may lie over the window's purple-black while its
/// text keeps 4.5:1 (the engine's wash); nil when unread.
func coverWash(_ url: String) async -> Color? {
    guard !url.isEmpty else { return nil }
    return await Task.detached { Core.coverWash(url, surface: "#14041e", text: "#fffff3") }.value
        .map { Color(hex: $0.rgb, $0.alpha) }
}
/// An item's deezer.com link by its kind (track, live, album, playlist, artist, podcast, episode),
/// as the engine builds it; nil for an item without one.
func deezerLink(_ kind: String, _ id: String) -> URL? {
    let link = Core.shareURL(kind, id)
    return link.isEmpty ? nil : URL(string: link)
}
