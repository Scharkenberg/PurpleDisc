import SwiftUI
import WebKit

/// What the sheet shows: My Deezer Year ("recap") and a month of My Deezer Month ("month", item
/// "<year>-<month>"), drawn natively (RecapDeck.swift), or one of Deezer's own pages: the music
/// quizzes ("quiz", item a playlist or "") or the playlist made with AI ("aiplaylist").
struct WebPage: Identifiable, Hashable {
    let kind: String
    var item = ""
    var id: String { kind + ":" + item }

    var title: String {
        switch kind {
        case "recap": return L("My Deezer Year")
        case "month": return L("My Deezer Month")
        case "quiz": return L("Music quizzes")
        default: return L("Playlist with AI")
        }
    }
}

// A WebPage in a WKWebView, in its web mode, as Deezer shows it on a computer, inside the engine's
// frame page (Core.webFrame), which gives the page the bridge its close button, links and likes
// need. The session reaches it as Deezer's arl cookie. A Deezer item it links to opens in the app;
// any other link in the browser. Playback pauses while a story or a quiz shows and resumes after.
struct WebSheet: View {
    let page: WebPage
    @EnvironmentObject var app: AppState
    @Environment(\.dismiss) private var dismiss
    @Environment(\.colorScheme) private var scheme
    @State private var frame: (page: String, at: URL)?
    @State private var none = false
    @State private var failed = false
    @State private var attempt = 0

    var body: some View {
        switch page.kind {
        case "recap":
            RecapYearDeck(onClose: { dismiss() }) { item in
                if item.kind == "channel" { app.web = WebPage(kind: "channel", item: item.id) } else { dismiss(); app.openLinked(item.kind, item.id, title: item.title, picture: item.picture) }
            }
                .frame(minWidth: 520, idealWidth: 640, minHeight: 720, idealHeight: 820)
        case "month":
            RecapMonthPage(item: page.item, onClose: { dismiss() }) { item in dismiss(); app.openLinked(item.kind, item.id, title: item.title, picture: item.picture) }
                .frame(minWidth: 520, idealWidth: 640, minHeight: 720, idealHeight: 820)
        case "channel":
            NavigationStack {
                ChannelPage(page: page.item) { item in
                    if item.kind == "story" { app.web = WebPage(kind: "recap") } else { dismiss(); app.openLinked(item.kind, item.id, title: item.title, picture: item.picture) }
                }
                .toolbar { ToolbarItem(placement: .cancellationAction) { Button(L("Close")) { dismiss() } } }
            }
            .frame(minWidth: 640, idealWidth: 860, minHeight: 600, idealHeight: 760)
        default:
            web
        }
    }

    private var web: some View {
        VStack(spacing: 0) {
            HStack {
                Text(page.title).font(.inter(.headline))
                Spacer()
                Button(L("Close")) { dismiss() }.keyboardShortcut(.cancelAction)
            }
            .padding(10)
            if failed {
                VStack(spacing: 12) {
                    Text(L("Couldn't load this page.")).foregroundStyle(.secondary)
                    Button(L("Retry")) { failed = false; attempt += 1 }
                }
                .frame(maxWidth: .infinity, maxHeight: .infinity)
            } else if let frame {
                RecapWebView(frame: frame.page, base: frame.at, arl: AppState.loadARL() ?? "", attempt: attempt, failed: $failed,
                             onClose: { dismiss() }) { kind, id in
                    dismiss()
                    app.openLinked(kind, id)
                }
            } else if none {
                Text(L("Not available right now."))
                    .foregroundStyle(.secondary).frame(maxWidth: .infinity, maxHeight: .infinity)
            } else {
                ProgressView().frame(maxWidth: .infinity, maxHeight: .infinity)
            }
        }
        .frame(minWidth: 480, idealWidth: 520, minHeight: 760, idealHeight: 860)
        .task {
            let lang = Locale.current.identifier(.bcp47), dark = scheme == .dark, p = page
            let f = await Task.detached { Core.webFrame(p.kind, p.item, lang: lang, dark: dark) }.value
            // Closed while the page was on its way: nothing pauses.
            guard !Task.isCancelled else { return }
            frame = f
            none = f == nil
            if f != nil && p.kind != "aiplaylist" { Core.recapOpened() }
        }
        .onDisappear { Core.recapClosed() }
    }
}

private struct RecapWebView: NSViewRepresentable {
    let frame: String
    let base: URL
    let arl: String
    let attempt: Int
    @Binding var failed: Bool
    let onClose: () -> Void
    let onItem: (String, String) -> Void

    func makeCoordinator() -> Coordinator { Coordinator(host: base.host, onItem: onItem, onClose: onClose, failed: $failed) }

    func makeNSView(context: Context) -> WKWebView {
        let cfg = WKWebViewConfiguration()
        cfg.websiteDataStore = .default()
        // The frame plays the story's sounds when the page asks, not on a click of its own.
        cfg.mediaTypesRequiringUserActionForPlayback = []
        let web = WKWebView(frame: .zero, configuration: cfg)
        web.navigationDelegate = context.coordinator
        web.uiDelegate = context.coordinator
        let load = { PageTrackers.attach(web) { web.loadHTMLString(frame, baseURL: base) } }
        if !arl.isEmpty, let cookie = HTTPCookie(properties: [
            .name: "arl", .value: arl, .domain: ".deezer.com", .path: "/", .secure: "TRUE",
            HTTPCookiePropertyKey("HttpOnly"): "TRUE",
        ]) {
            cfg.websiteDataStore.httpCookieStore.setCookie(cookie, completionHandler: load)
        } else {
            load()
        }
        return web
    }

    // Retry: the page again.
    func updateNSView(_ nsView: WKWebView, context: Context) {
        if context.coordinator.attempt != attempt {
            context.coordinator.attempt = attempt
            nsView.loadHTMLString(frame, baseURL: base)
        }
    }

    final class Coordinator: NSObject, WKNavigationDelegate, WKUIDelegate {
        let host: String? // the page's own host, where the frame loads
        let onItem: (String, String) -> Void
        let onClose: () -> Void
        @Binding var failed: Bool
        var attempt = 0
        init(host: String?, onItem: @escaping (String, String) -> Void, onClose: @escaping () -> Void, failed: Binding<Bool>) {
            self.host = host
            self.onItem = onItem
            self.onClose = onClose
            _failed = failed
        }

        // A page that does not load: its message and Retry.
        func webView(_ webView: WKWebView, didFail navigation: WKNavigation!, withError error: Error) {
            // A link handed over (cancelled here, policy code 102) is no failure, here as below.
            let e = error as NSError
            if e.code != NSURLErrorCancelled && !(e.domain == "WebKitErrorDomain" && e.code == 102) { failed = true }
        }
        func webView(_ webView: WKWebView, didFailProvisionalNavigation navigation: WKNavigation!, withError error: Error) {
            // Not a link the story handed over (cancelled here, policy code 102).
            let e = error as NSError
            if e.code != NSURLErrorCancelled && !(e.domain == "WebKitErrorDomain" && e.code == 102) { failed = true }
        }

        // The page stays on its own host; what it links to opens in the app or the browser.
        func webView(_ webView: WKWebView, decidePolicyFor action: WKNavigationAction,
                     decisionHandler: @escaping (WKNavigationActionPolicy) -> Void) {
            guard let u = action.request.url, action.targetFrame?.isMainFrame ?? true,
                  u.host != host, u.scheme != "about" else { return decisionHandler(.allow) }
            decisionHandler(.cancel)
            open(u)
        }

        // window.open: the story's links in web mode.
        func webView(_ webView: WKWebView, createWebViewWith configuration: WKWebViewConfiguration,
                     for action: WKNavigationAction, windowFeatures: WKWindowFeatures) -> WKWebView? {
            if let u = action.request.url { open(u) }
            return nil
        }

        // What the frame asks (close, open, like), or a link the story opens.
        private func open(_ u: URL) {
            var u = u
            if let (action, link) = Core.recapAction(u.absoluteString) {
                switch action {
                case "close":
                    return onClose()
                case "like":
                    Task.detached { Core.favoriteLink(link) }
                    return
                default:
                    guard let l = URL(string: link) else { return }
                    u = l
                }
            }
            if let (kind, id) = Core.parseLink(u.absoluteString) { onItem(kind, id) }
            else if u.scheme == "https" { NSWorkspace.shared.open(u) }
        }
    }
}

// The Favorites banner and the Stats entry, while Deezer has a story.
struct RecapBanner: View {
    @EnvironmentObject var app: AppState
    @State private var shown = false

    var body: some View {
        Group {
            if shown {
                HStack(spacing: 12) {
                    Image(systemName: "sparkles").font(.inter(.title2)).foregroundStyle(DZ.accent)
                    VStack(alignment: .leading, spacing: 2) {
                        Text(L("My Deezer Year")).font(.inter(.headline))
                        Text(L("Curious to know which favorites made it into your recap?")).foregroundStyle(.secondary)
                    }
                    Spacer()
                    Button(L("Open")) { app.web = WebPage(kind: "recap") }
                    Button {
                        Core.dismissRecapBanner()
                        shown = false
                    } label: { Image(systemName: "xmark") }
                        .buttonStyle(.borderless)
                        .accessibilityLabel(L("Close"))
                }
                .padding(12)
                .glassSurface(in: RoundedRectangle(cornerRadius: 8))
            }
        }
        .task { shown = await Task.detached { Core.recapBanner }.value }
    }
}

/// The Stats page's row, always there: it opens the story while Deezer has one, else says it is
/// not available.
struct RecapEntry: View {
    @EnvironmentObject var app: AppState
    @State private var available = false

    var body: some View {
        Group {
            Button { app.web = WebPage(kind: "recap") } label: {
                HStack(spacing: 10) {
                    Image(systemName: "sparkles").foregroundStyle(DZ.accent)
                    VStack(alignment: .leading, spacing: 1) {
                        Text(String(format: L("My Deezer Year %@"), String(Core.recapYear))).font(.inter(.headline))
                        Text(available ? L("Dive into your highlight reel") : L("Not available right now.")).foregroundStyle(.secondary)
                    }
                    Spacer()
                }
            }
            .buttonStyle(.plain)
            .disabled(!available)
        }
        .task { available = await Task.detached { Core.recapAvailable }.value }
    }
}
