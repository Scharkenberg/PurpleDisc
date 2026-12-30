import AppKit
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

    /// One color for the light look and one for the dark, following the window's appearance.
    init(light: UInt32, dark: UInt32, _ a: Double = 1) {
        self.init(nsColor: NSColor(name: nil) { appearance in
            let hex = appearance.bestMatch(from: [.darkAqua, .aqua]) == .darkAqua ? dark : light
            return NSColor(srgbRed: CGFloat((hex >> 16) & 0xFF) / 255, green: CGFloat((hex >> 8) & 0xFF) / 255,
                           blue: CGFloat(hex & 0xFF) / 255, alpha: a)
        })
    }
}

/// The app's look: the system's, always light or always dark (Settings; kept on this Mac).
enum AppTheme: String, CaseIterable, Identifiable {
    case system, light, dark
    var id: String { rawValue }
    var scheme: ColorScheme? { self == .light ? .light : self == .dark ? .dark : nil }
    var label: String { self == .light ? L("Light") : self == .dark ? L("Dark") : L("System") }
}

// DZ — Deezer 2023 "Electric Violet" brand palette (#A238FF) on a deep
// purple-black (a pale violet in the light look), with the magenta "beat" accent for ambient
// gradients.
enum DZ {
    static let accent    = Color(hex: 0xA238FF) // Deezer purple
    static let accentMag  = Color(hex: 0xC01FC3) // magenta beat pair
    static let windowBG  = Color(light: 0xFAF7FD, dark: 0x14041E) // deep purple-black
    static let sidebarBG = Color(light: 0xF1ECF6, dark: 0x130D1C) // lifted panel
    static let panelBG   = Color(light: 0xFFFFFF, dark: 0x1B1226) // cards / player bar
    static let nowTint   = Color(hex: 0xA238FF, 0.16)
    static let textPri   = Color(light: 0x1A1024, dark: 0xFFFFF3)
    static let textSec   = Color(light: 0x5E5A66, dark: 0xA2A2AD)
    static let hairline  = Color(light: 0x000000, dark: 0xFFFFFF, 0.08)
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
    let dark = await MainActor.run { NSApp.effectiveAppearance.bestMatch(from: [.darkAqua, .aqua]) == .darkAqua }
    let (surface, text) = dark ? ("#14041e", "#fffff3") : ("#faf7fd", "#1a1024")
    return await Task.detached { Core.coverWash(url, surface: surface, text: text) }.value
        .map { Color(hex: $0.rgb, $0.alpha) }
}
/// An item's deezer.com link by its kind (track, live, album, playlist, artist, podcast, episode),
/// as the engine builds it; nil for an item without one.
func deezerLink(_ kind: String, _ id: String) -> URL? {
    let link = Core.shareURL(kind, id)
    return link.isEmpty ? nil : URL(string: link)
}
