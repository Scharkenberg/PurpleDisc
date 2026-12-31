// swift-tools-version: 6.4
import PackageDescription

// Purple Disc — native SwiftUI front-end. It links the Go engine compiled to a C
// static archive (Clib/libdeezercore.a); run `make corelib` in gui/macos to
// (re)build that archive before `swift build`.
let package = Package(
    name: "PurpleDisc",
    // Base development language; the localized .lproj bundles live under
    // Sources/PurpleDisc/Resources and are picked up by the .process rule below.
    defaultLocalization: "en",
    // Built with the macOS 27 SDK; Fallbacks.swift holds what macOS 13 to 26 do instead.
    platforms: [.macOS(.v13)],
    targets: [
        .systemLibrary(name: "CDeezerCore", path: "Clib"),
        .executableTarget(
            name: "PurpleDisc",
            dependencies: ["CDeezerCore"],
            // Localized strings/plurals (en, zh-Hans, hi, es, fr, ar, ru, he, sq, de). Emitted
            // as PurpleDisc_PurpleDisc.bundle beside the executable and
            // reached at runtime via Bundle.module (see Sources/PurpleDisc/L.swift).
            resources: [
                .process("Resources"),
            ],
            linkerSettings: [
                .unsafeFlags([
                    "-L", "Clib", "-ldeezercore",
                    "-framework", "CoreFoundation",
                    "-framework", "Security",
                    "-framework", "CoreAudio",
                    "-framework", "AudioToolbox",
                    "-framework", "AudioUnit",
                    "-framework", "Foundation",
                    // OS Now Playing / media keys (NowPlaying from macOS 27 on, weak or
                    // the app would not start before it; MediaPlayer until then) +
                    // AppKit tray (NSStatusItem).
                    "-Xlinker", "-weak_framework", "-Xlinker", "NowPlaying",
                    "-framework", "MediaPlayer",
                    "-framework", "AppKit",
                    // Embedded Deezer login webview + arl-cookie capture
                    // (WKWebView / WKHTTPCookieStore). System framework, no
                    // external dependency — ships with the macOS SDK.
                    "-framework", "WebKit",
                ])
            ]
        ),
    ],
    // The tools version is Xcode 27's, the oldest that builds this. The sources keep the Swift 5
    // language mode they are written in.
    swiftLanguageModes: [.v5]
)
