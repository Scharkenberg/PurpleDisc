import SwiftUI

/// Deezer brand accent + a couple of app-wide layout constants.
enum Palette {
    /// Verified Deezer brand purple.
    static let accent = Color(red: 0xA2 / 255, green: 0x38 / 255, blue: 0xFF / 255)

    static let miniPlayerHeight: CGFloat = 56

    /// An item's deezer.com link (track, station, album, playlist, artist, podcast, episode), as
    /// the engine builds it; nil for an item without one, which then offers no Share.
    static func deezerLink(_ kind: String, _ id: String) -> URL? {
        URL(string: Engine.shareURL(kind, id))
    }
}

/// Durations shared by every app: a press, a small change, a page or sheet, a cover's crossfade.
/// SwiftUI's own transitions follow the system's Reduce Motion.
enum Motion {
    static let press = 0.1
    static let small = 0.15
    static let page = 0.3
    static let cover = 0.2
}

extension Color {
    init(rgb: UInt32, opacity: Double = 1) {
        self.init(.sRGB, red: Double((rgb >> 16) & 0xFF) / 255, green: Double((rgb >> 8) & 0xFF) / 255,
                  blue: Double(rgb & 0xFF) / 255, opacity: opacity)
    }
}

/// The cover's color washed from the top of a surface, as far as its text stays readable,
/// following a new cover with a crossfade.
struct CoverWash: ViewModifier {
    let url: String
    @Environment(\.colorScheme) private var scheme
    @State private var wash: Color?

    func body(content: Content) -> some View {
        content
            .background {
                LinearGradient(colors: [wash ?? .clear, .clear], startPoint: .top, endPoint: .bottom)
                    .ignoresSafeArea()
                    .animation(.easeInOut(duration: Motion.cover), value: wash)
            }
            .task(id: "\(url)|\(scheme == .dark)") {
                let w = url.isEmpty ? nil : (await Engine.coverWash(url, dark: scheme == .dark))
                wash = w.map { Color(rgb: $0.rgb, opacity: $0.alpha) }
            }
    }
}

extension View {
    func coverWash(_ url: String) -> some View { modifier(CoverWash(url: url)) }
}

extension View {
    /// The mini player's cover as the source Now Playing zooms from (iOS 18 on; a plain sheet
    /// below: matchedGeometryEffect does not cross into a sheet's presentation).
    @ViewBuilder func zoomSource(_ ns: Namespace.ID?) -> some View {
        if #available(iOS 18, *), let ns { matchedTransitionSource(id: "nowPlaying", in: ns) } else { self }
    }

    @ViewBuilder func zoomTarget(_ ns: Namespace.ID) -> some View {
        if #available(iOS 18, *) { navigationTransition(.zoom(sourceID: "nowPlaying", in: ns)) } else { self }
    }
}
