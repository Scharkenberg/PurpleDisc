import AppKit

// The Dock icon's menu: Play/Pause, Next, Previous and Flow (applicationDockMenu).
@MainActor
final class DockMenu: NSObject, NSApplicationDelegate {
    static weak var app: AppState?

    func applicationDockMenu(_ sender: NSApplication) -> NSMenu? {
        guard let app = Self.app, app.loggedIn else { return nil }
        let menu = NSMenu()
        for (title, action) in [
            (L("Play / Pause"), #selector(togglePause)),
            (L("Next"), #selector(next)),
            (L("Previous"), #selector(previous)),
            (L("Flow"), #selector(flow)),
        ] {
            let item = NSMenuItem(title: title, action: action, keyEquivalent: "")
            item.target = self
            menu.addItem(item)
        }
        return menu
    }

    // No window of the app in sight (hidden, minimized, covered, on another Space): the engine
    // runs its goroutines on one thread; in sight again, on all (Core.setBackground). The audio
    // output (oto, AudioQueue) still calls into Go at each buffer: macOS has no ring in C.
    private var background = false
    func applicationDidChangeOcclusionState(_ notification: Notification) {
        let bg = !NSApp.occlusionState.contains(.visible)
        guard bg != background else { return }
        background = bg
        Core.setBackground(bg)
        if !bg { Self.app?.pollSoon() }
    }

    @objc private func togglePause() { Self.app?.togglePause() }
    @objc private func next() { Self.app?.next() }
    @objc private func previous() { Self.app?.prev() }
    @objc private func flow() { Self.app?.loadFlow() }
}
