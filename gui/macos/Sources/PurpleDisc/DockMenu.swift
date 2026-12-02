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

    @objc private func togglePause() { Self.app?.togglePause() }
    @objc private func next() { Self.app?.next() }
    @objc private func previous() { Self.app?.prev() }
    @objc private func flow() { Self.app?.loadFlow() }
}
