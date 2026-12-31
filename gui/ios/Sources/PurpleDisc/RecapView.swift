import AVFoundation
import SwiftUI
import UIKit
import WebKit

/// An item the story linked to, opened by the page that showed the story.
struct LinkedItem: Hashable, Identifiable {
    let kind: String
    let id: String
    var title = ""   // what the card showed, so the page is named at once
    var picture = ""
}

extension LinkedItem {
    /// The kinds that open as a page; a track, a station or an episode plays instead (open).
    static let pages: Set<String> = ["album", "artist", "playlist", "podcast", "channel", "story"]

    @ViewBuilder var destination: some View {
        switch kind {
        case "album": AlbumDetailView(album: Album(id: id, name: title, artworkUrl: picture))
        case "artist": ArtistView(artistID: id, artistName: title)
        case "playlist": PlaylistDetailView(playlist: Playlist(id: id, name: title, owner: "", trackCount: 0, artworkUrl: picture))
        case "channel": LinkedChannel(page: id)
        case "story": LinkedStory()
        case "podcast": PodcastDetailView(podcast: Podcast(id: id, name: title, description: "", artworkUrl: picture, episodeCount: 0))
        default: ContentUnavailableView(Engine.text("errornone"), systemImage: "questionmark")
        }
    }

    /// Opens an item a page links to: a page by show, a track, station or episode by playing it.
    @MainActor static func open(_ item: LinkedItem, show: (LinkedItem) -> Void) {
        switch item.kind {
        case "track":
            PlayerController.shared.playQueue([Track(id: item.id, name: item.title, durationMs: 0, artworkUrl: item.picture)])
        case "live":
            let st = Station(id: item.id, name: item.title, picture: item.picture, playable: true)
            PlayerController.shared.playStation(st, in: [st])
        case "episode":
            Task { _ = await Engine.playItem("episode", item.id, durationMs: 0) }
        default:
            if pages.contains(item.kind) { show(item) }
        }
    }
}

/// A channel a page linked to: its cards open here, pushed on the same stack.
private struct LinkedChannel: View {
    let page: String
    @State private var next: LinkedItem?
    var body: some View {
        ChannelPage(page: page) { item in LinkedItem.open(item) { next = $0 } }
            .navigationDestination(item: $next) { $0.destination }
    }
}

/// The year's story a page linked to: Close goes back.
private struct LinkedStory: View {
    @Environment(\.dismiss) private var dismiss
    @State private var next: LinkedItem?
    var body: some View {
        RecapYearDeck(onClose: { dismiss() }) { item in LinkedItem.open(item) { next = $0 } }
            .navigationBarBackButtonHidden()
            .navigationDestination(item: $next) { $0.destination }
    }
}

/// A month and its year as the app's language writes them ("November 2026", "2026年11月").
func monthTitle(year: Int, month: Int) -> String {
    let f = DateFormatter()
    f.setLocalizedDateFormatFromTemplate("MMMMy")
    guard let d = Calendar(identifier: .gregorian).date(from: DateComponents(year: year, month: month, day: 1)) else { return String(year) }
    return f.string(from: d)
}

/// What opens full screen over the tabs: My Deezer Year ("recap") and a month of My Deezer Month
/// ("month", item "<year>-<month>"), drawn natively (RecapDeck.swift), or one of Deezer's own pages:
/// the music quizzes ("quiz", item a playlist or "") or the playlist made with AI ("aiplaylist").
struct WebPage: Identifiable, Hashable {
    let kind: String
    var item = ""
    var id: String { kind + ":" + item }
}

/// Shows a WebPage full screen over the tabs (MainTabView); what it links to opens in the tab.
struct OpenWebPage {
    var open: (WebPage) -> Void = { _ in }
    func callAsFunction(_ page: WebPage) { open(page) }
}

private struct OpenWebPageKey: EnvironmentKey { static let defaultValue = OpenWebPage() }

extension EnvironmentValues {
    var openWebPage: OpenWebPage {
        get { self[OpenWebPageKey.self] }
        set { self[OpenWebPageKey.self] = newValue }
    }
}

/// A WebPage, full screen, with the bridge Deezer's iOS app gives it (webkit.messageHandlers):
/// close, open a link in the app, like, share a link or a picture, its sounds, a tap's feel and
/// its loading state. The session reaches the page as Deezer's arl cookie; playback pauses while a
/// story or a quiz shows and resumes after.
struct WebPageView: View {
    let page: WebPage
    let onItem: (LinkedItem) -> Void
    @Environment(\.dismiss) private var dismiss
    @Environment(\.colorScheme) private var scheme
    @State private var url: URL?
    @State private var none = false
    @State private var loading = true
    @State private var failed = false
    @State private var attempt = 0

    var body: some View {
        switch page.kind {
        case "recap": RecapYearDeck(onClose: { dismiss() }) { item in dismiss(); onItem(item) }
        case "month": RecapMonthPage(item: page.item, onClose: { dismiss() }) { item in dismiss(); onItem(item) }
        default: web
        }
    }

    private var web: some View {
        ZStack {
            (scheme == .dark ? Color.black : Color.white).ignoresSafeArea()
            if failed || none {
                VStack(spacing: 12) {
                    Text(none ? noneText : failedText).foregroundStyle(.secondary)
                    if failed { Button("Retry") { failed = false; loading = true; attempt += 1 } }
                    Button("Close") { dismiss() }
                }
            } else if let url {
                RecapWebView(url: url, attempt: attempt, loading: $loading, failed: $failed, onClose: { dismiss() }) { item in
                    dismiss()
                    onItem(item)
                }
            }
            if loading && !failed && !none { ProgressView() }
        }
        .task {
            let lang = Locale.current.identifier(.bcp47), dark = scheme == .dark
            let address = await Engine.webPage(page.kind, page.item, lang: lang, dark: dark)
            // Closed while the address was on its way: nothing pauses.
            guard !Task.isCancelled else { return }
            url = URL(string: address)
            none = url == nil
            if url != nil && page.kind != "aiplaylist" { Engine.recapOpened() }
        }
        .onDisappear { Engine.recapClosed() }
    }

    private var noneText: LocalizedStringKey { "Not available right now." }
    private var failedText: LocalizedStringKey { "Couldn't load this page." }
}

private struct RecapWebView: UIViewRepresentable {
    let url: URL
    let attempt: Int
    @Binding var loading: Bool
    @Binding var failed: Bool
    let onClose: () -> Void
    let onItem: (LinkedItem) -> Void

    static let messages = ["closeScreen", "openDeepLink", "setContentAsFavorite", "share", "shareImage", "playAudio", "stopAudio",
                           "muteAudio", "launchHapticFeedback", "stopHapticFeedback", "updateViewState", "onMostVisibleSectionChanged",
                           "onPageChanged", "showCastIcon", "hideCastIcon", "openCastDialog", "sendCastMessage",
                           "onRevealCompleted", "shareStats"] // other stories' calls: answered, as a missing handler throws

    func makeCoordinator() -> Coordinator { Coordinator(self) }

    func makeUIView(context: Context) -> WKWebView {
        let cfg = WKWebViewConfiguration()
        cfg.allowsInlineMediaPlayback = true
        cfg.mediaTypesRequiringUserActionForPlayback = []
        for name in Self.messages { cfg.userContentController.add(context.coordinator, name: name) }
        let web = WKWebView(frame: .zero, configuration: cfg)
        web.isOpaque = false
        web.backgroundColor = .clear
        web.navigationDelegate = context.coordinator
        context.coordinator.web = web
        PageTrackers.attach(web) { context.coordinator.load() }
        return web
    }

    func updateUIView(_ web: WKWebView, context: Context) {
        context.coordinator.parent = self
        if context.coordinator.attempt != attempt { context.coordinator.load() }
    }

    static func dismantleUIView(_ web: WKWebView, coordinator: Coordinator) {
        coordinator.audio?.pause()
        for name in messages { web.configuration.userContentController.removeScriptMessageHandler(forName: name) }
    }

    final class Coordinator: NSObject, WKScriptMessageHandler, WKNavigationDelegate {
        var parent: RecapWebView
        weak var web: WKWebView?
        var audio: AVPlayer?
        var soundGen = 0 // the latest playAudio or stopAudio
        var attempt = -1
        init(_ parent: RecapWebView) { self.parent = parent }

        func load() {
            attempt = parent.attempt
            guard let web else { return }
            let go: @MainActor @Sendable () -> Void = { web.load(URLRequest(url: self.parent.url)) }
            if let arl = KeychainStore.load(key: "arl"), !arl.isEmpty, let cookie = HTTPCookie(properties: [
                .name: "arl", .value: arl, .domain: ".deezer.com", .path: "/", .secure: "TRUE",
                HTTPCookiePropertyKey("HttpOnly"): "TRUE",
            ]) {
                web.configuration.websiteDataStore.httpCookieStore.setCookie(cookie, completionHandler: go)
            } else {
                go()
            }
        }

        // The page sends its detail as a string or as an object.
        private func detail(_ body: Any) -> [String: Any] {
            if let d = body as? [String: Any] { return d }
            if let s = body as? String, let data = s.data(using: .utf8),
               let d = try? JSONSerialization.jsonObject(with: data) as? [String: Any] { return d }
            return [:]
        }

        func userContentController(_ controller: WKUserContentController, didReceive message: WKScriptMessage) {
            // The story's own page only, not a frame or page of another host.
            guard message.frameInfo.securityOrigin.host == parent.url.host else { return }
            let body = message.body
            switch message.name {
            case "closeScreen":
                parent.onClose()
            case "openDeepLink":
                guard let link = body as? String, let (kind, id) = Engine.parseLink(link) else { return }
                switch kind {
                case "album", "artist", "playlist", "podcast": parent.onItem(LinkedItem(kind: kind, id: id))
                default: Task { _ = await Engine.playItem(kind, id, durationMs: 0) }
                }
            case "setContentAsFavorite":
                if let link = body as? String { Task { _ = await Engine.favoriteLink(link) } }
            case "share":
                if let link = body as? String, !link.isEmpty { present([link]) }
            case "shareImage":
                let d = detail(body)
                var items: [Any] = []
                if let s = d["image"] as? String, let b64 = s.components(separatedBy: "base64,").last,
                   let data = Data(base64Encoded: b64), let image = UIImage(data: data) { items.append(image) }
                if let link = d["link"] as? String, !link.isEmpty { items.append(link) }
                if !items.isEmpty { present(items) }
            case "playAudio":
                // A URL, or a track id ("internal"), which plays as its preview (Engine.recapSound).
                guard let s = detail(body)["content"] as? String, !s.isEmpty else { return }
                soundGen += 1
                let gen = soundGen
                Task { @MainActor in
                    guard let u = await Engine.recapSound(s), gen == self.soundGen else { return }
                    try? AVAudioSession.sharedInstance().setCategory(.playback)
                    self.audio = AVPlayer(url: u)
                    self.audio?.play()
                }
            case "stopAudio":
                soundGen += 1
                audio?.pause()
                audio = nil
            case "muteAudio":
                audio?.isMuted = (detail(body)["isMuted"] as? Bool) ?? false
            case "launchHapticFeedback":
                UIImpactFeedbackGenerator(style: .light).impactOccurred()
            case "updateViewState":
                let state = (detail(body)["state"] as? String) ?? ""
                parent.loading = state.lowercased() == "loading" // the page says loading, success or error
                parent.failed = state.lowercased() == "error"
            default:
                break // the section shown, page changes, and casting to a TV (not offered)
            }
        }

        // The story stays on its own host; a link elsewhere opens outside the app.
        func webView(_ webView: WKWebView, decidePolicyFor action: WKNavigationAction,
                     decisionHandler: @escaping (WKNavigationActionPolicy) -> Void) {
            guard let u = action.request.url, action.targetFrame?.isMainFrame ?? true,
                  u.host != parent.url.host, u.scheme != "about" else { return decisionHandler(.allow) }
            decisionHandler(.cancel)
            if u.scheme == "http" || u.scheme == "https" { UIApplication.shared.open(u) }
        }

        func webView(_ webView: WKWebView, didFinish navigation: WKNavigation!) { parent.loading = false }
        func webView(_ webView: WKWebView, didFailProvisionalNavigation navigation: WKNavigation!, withError error: Error) {
            // Not a link handed outside (cancelled here, policy code 102).
            let e = error as NSError
            if e.code != NSURLErrorCancelled && !(e.domain == "WebKitErrorDomain" && e.code == 102) { parent.failed = true }
        }

        private func present(_ items: [Any]) {
            guard let root = web?.window?.rootViewController else { return }
            var top = root
            while let next = top.presentedViewController { top = next }
            let sheet = UIActivityViewController(activityItems: items, applicationActivities: nil)
            sheet.popoverPresentationController?.sourceView = web
            top.present(sheet, animated: true)
        }
    }
}

/// The Library's banner and the Stats page's entry, while Deezer has a story.
struct RecapBanner: View {
    @Environment(\.openWebPage) private var openWebPage
    @State private var shown = false

    var body: some View {
        Group {
            if shown {
                LibraryBanner(title: Text("My Deezer Year"), text: Text("Curious to know which favorites made it into your recap?"),
                              open: { openWebPage(WebPage(kind: "recap")) }, close: {
                    Engine.dismissRecapBanner()
                    shown = false
                }) {
                    Image(systemName: "sparkles").font(.inter(.title2)).foregroundStyle(Palette.accent)
                }
            }
        }
        .task { shown = await Engine.recapBanner() }
    }
}

/// A banner atop the Library on a glass card: what it opens on a tap, and its close button.
struct LibraryBanner<Icon: View>: View {
    let title: Text
    let text: Text
    let open: () -> Void
    let close: () -> Void
    @ViewBuilder let icon: () -> Icon

    var body: some View {
        HStack(spacing: 12) {
            icon()
            VStack(alignment: .leading, spacing: 2) {
                title.font(.inter(.headline))
                text.font(.inter(.subheadline)).foregroundStyle(.secondary)
            }
            Spacer()
            Button(action: close) { Image(systemName: "xmark") }
                .buttonStyle(.borderless)
                .accessibilityLabel(Text("Close"))
        }
        .padding(12)
        .glassCard(cornerRadius: 12)
        .contentShape(Rectangle())
        .onTapGesture(perform: open)
        // VoiceOver: one button that opens it, its close still reachable.
        .accessibilityElement(children: .combine)
        .accessibilityAddTraits(.isButton)
        .accessibilityAction { open() }
        .accessibilityAction(named: Text("Close"), close)
        .listRowBackground(Color.clear)
        .listRowSeparator(.hidden)
    }
}

/// The Stats page's row, always there: it opens the story while Deezer has one, else says it is
/// not available.
struct RecapEntry: View {
    @Environment(\.openWebPage) private var openWebPage
    @State private var available = false

    var body: some View {
        Group {
            Button { openWebPage(WebPage(kind: "recap")) } label: {
                Label {
                    VStack(alignment: .leading) {
                        Text("My Deezer Year \(String(Engine.recapYear()))")
                        Text(available ? "Dive into your highlight reel" : "Not available right now.")
                            .font(.inter(.subheadline)).foregroundStyle(.secondary)
                    }
                } icon: { Image(systemName: "sparkles").foregroundStyle(Palette.accent) }
            }
            .disabled(!available)
        }
        .task { available = await Engine.recapAvailable() }
    }
}
