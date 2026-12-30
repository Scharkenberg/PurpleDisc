import CryptoKit
import Foundation
import CDeezerCore
import WebKit

/// Keeps Deezer's pages in the app (sign-in, the recap and the other embedded pages) from reaching
/// advertising, analytics, A/B testing and survey services: the engine's list (the same on every
/// app) as a content rule list, compiled once and kept under the rules' checksum (looked up at the
/// next start, compiled again only when the rules change). It stops what a page asks for, never a page the
/// user goes to.
@MainActor
enum PageTrackers {
    private static var list: WKContentRuleList?
    private static var waiting: [() -> Void] = []
    private static var compiling = false
    private static let attached = NSHashTable<WKWebView>.weakObjects()

    /// Adds the rules to [web], then runs [load]: the page's first request already has them. When
    /// the rules cannot be compiled the page loads without them.
    static func attach(_ web: WKWebView, then load: @escaping () -> Void) {
        let go = { [weak web] in
            if let list, let web, !attached.contains(web) {
                web.configuration.userContentController.add(list)
                attached.add(web)
            }
            load()
        }
        if list != nil { go(); return }
        waiting.append(go)
        if compiling { return }
        compiling = true
        let rules = Bridge.takeString(DZTrackerRulesJSON())
        let id = "purpledisc-trackers-" + SHA256.hash(data: Data(rules.utf8)).prefix(8).map { String(format: "%02x", $0) }.joined()
        WKContentRuleListStore.default().lookUpContentRuleList(forIdentifier: id) { found, _ in
            if let found {
                Task { @MainActor in ready(found) }
                return
            }
            WKContentRuleListStore.default().compileContentRuleList(forIdentifier: id, encodedContentRuleList: rules) { compiled, _ in
                Task { @MainActor in ready(compiled) }
            }
        }
    }

    private static func ready(_ compiled: WKContentRuleList?) {
        list = compiled
        compiling = false
        let run = waiting
        waiting = []
        run.forEach { $0() }
    }
}
