import AppKit
import SwiftUI

// What the app uses from macOS 14, 15, 26 and 27, each with an equivalent from macOS 13 on, so call
// sites don't branch. Newer systems get the newest form.

// MARK: - Liquid Glass (macOS 26)

extension View {
    /// A glass surface behind the view, tinted and answering the pointer when asked; before
    /// macOS 26 a material with a hairline rim.
    @ViewBuilder
    func glassSurface(in shape: some Shape, tint: Color? = nil, interactive: Bool = false) -> some View {
        if #available(macOS 26.0, *) {
            glassEffect(.regular.tint(tint).interactive(interactive), in: shape)
        } else {
            background(tint ?? .clear, in: shape)
                .background(.regularMaterial, in: shape)
                .overlay(shape.stroke(DZ.hairline, lineWidth: 1).allowsHitTesting(false))
        }
    }

    /// The glass button styles; before macOS 26 the bordered ones.
    @ViewBuilder
    func glassButton(prominent: Bool = false) -> some View {
        if #available(macOS 26.0, *) {
            if prominent { buttonStyle(.glassProminent) } else { buttonStyle(.glass) }
        } else {
            if prominent { buttonStyle(.borderedProminent) } else { buttonStyle(.bordered) }
        }
    }

    /// Lets artwork bleed up under the toolbar's glass; before macOS 26 it ends at the toolbar.
    @ViewBuilder
    func extendsUnderToolbar() -> some View {
        if #available(macOS 26.0, *) { backgroundExtensionEffect() } else { self }
    }
}

/// Glass shapes that merge when they come close (macOS 26); before it, only the content.
struct GlassGroup<Content: View>: View {
    let spacing: CGFloat
    @ViewBuilder let content: () -> Content

    var body: some View {
        if #available(macOS 26.0, *) {
            GlassEffectContainer(spacing: spacing, content: content)
        } else {
            content()
        }
    }
}

// MARK: - Symbols (macOS 14; the pause between repeats, macOS 15)

extension View {
    /// A symbol that changes draws over into the next one.
    @ViewBuilder
    func symbolReplaces() -> some View {
        if #available(macOS 14.0, *) { contentTransition(.symbolEffect(.replace)) } else { self }
    }

    /// The symbol bounces when the value changes.
    @ViewBuilder
    func symbolBounces(_ value: some Equatable) -> some View {
        if #available(macOS 14.0, *) { symbolEffect(.bounce, value: value) } else { self }
    }

    /// The playing row's bars move four times, then rest.
    @ViewBuilder
    func symbolPlays(_ playing: Bool) -> some View {
        if #available(macOS 15.0, *) {
            symbolEffect(.variableColor.iterative, options: .repeat(.periodic(4)), isActive: playing)
        } else if #available(macOS 14.0, *) {
            symbolEffect(.variableColor.iterative, options: .repeat(4), isActive: playing)
        } else {
            self
        }
    }
}

/// Symbols that came after macOS 13's set.
enum Symbols {
    static var keepOffline: String {
        if #available(macOS 14.0, *) { return "arrow.down.circle.dotted" }
        return "arrow.down.circle"
    }
}

// MARK: - Rows and pictures (macOS 27)

extension DynamicViewContent {
    /// Rows a person drags to another place inside a `reorders` container; before macOS 27 they
    /// stay, and their menu moves them.
    @ViewBuilder
    func rowsMove() -> some View {
        if #available(macOS 27.0, *) { reorderable() } else { self }
    }
}

extension View {
    /// The container of rows that `rowsMove`: ids are its rows' in order; move gets the rows' places
    /// and the place they go before, as onMove does.
    @ViewBuilder
    func reorders<Item: Identifiable>(_ item: Item.Type, ids: [Item.ID], enabled: Bool, move: @escaping (IndexSet, Int) -> Void) -> some View
    where Item.ID: Sendable {
        if #available(macOS 27.0, *) {
            reorderContainer(for: item, isEnabled: enabled) { change in
                let from = IndexSet(change.sources.compactMap { ids.firstIndex(of: $0) })
                guard !from.isEmpty else { return }
                switch change.destination.position {
                case .before(let id): if let to = ids.firstIndex(of: id) { move(from, to) }
                case .end: move(from, ids.count)
                }
            }
        } else {
            self
        }
    }

    /// Lets the rows of a scroll view swipe as a list's do, one open at a time; before macOS 27
    /// only a list's rows swipe.
    @ViewBuilder
    func rowsSwipe() -> some View {
        if #available(macOS 27.0, *) { swipeActionsContainer() } else { self }
    }
}

extension AsyncImage {
    /// Keeps the recap's pictures across openings; before macOS 27 they are fetched each time.
    @ViewBuilder
    func kept() -> some View {
        if #available(macOS 27.0, *) { asyncImageURLSession(WebPictures.session) } else { self }
    }
}

enum WebPictures {
    fileprivate static let session: URLSession = {
        let c = URLSessionConfiguration.default
        c.urlCache = URLCache(memoryCapacity: 16 << 20, diskCapacity: 128 << 20, directory:
            FileManager.default.urls(for: .cachesDirectory, in: .userDomainMask).first?
                .appendingPathComponent("dev.scharkenberg.PurpleDisc/recap-pictures"))
        c.requestCachePolicy = .returnCacheDataElseLoad
        return URLSession(configuration: c)
    }()

    /// With the app's other caches (Clear cache).
    static func clear() { session.configuration.urlCache?.removeAllCachedResponses() }
}

// MARK: - Changes, keys and search

extension View {
    /// Runs an action with a value's old and new state when it changes (macOS 14's form).
    @ViewBuilder
    func onChanged<V: Equatable>(of value: V, _ action: @escaping (V, V) -> Void) -> some View {
        if #available(macOS 14.0, *) {
            onChange(of: value) { old, new in action(old, new) }
        } else {
            onChange(of: value, perform: { [value] new in action(value, new) })
        }
    }

    /// Runs an action for a key while the view has the keyboard.
    @ViewBuilder
    func onKey(_ key: FocusKey, _ action: @escaping () -> Void) -> some View {
        if #available(macOS 14.0, *) {
            onKeyPress(key.equivalent) { action(); return .handled }
        } else {
            modifier(FocusKeyMonitor(key: key, action: action))
        }
    }

    /// Moves the keyboard to the window's search field each time the request changes.
    @ViewBuilder
    func searchFocus(on request: Int) -> some View {
        if #available(macOS 15.0, *) {
            modifier(SearchFocus(request: request))
        } else {
            onChange(of: request, perform: { _ in
                for case let item as NSSearchToolbarItem in NSApp.keyWindow?.toolbar?.items ?? [] {
                    item.beginSearchInteraction()
                }
            })
        }
    }
}

/// The keys onKey takes, by their key code.
enum FocusKey: UInt16 {
    case enter = 36, space = 49, leftArrow = 123, rightArrow = 124

    var equivalent: KeyEquivalent {
        switch self {
        case .enter: .return
        case .space: .space
        case .leftArrow: .leftArrow
        case .rightArrow: .rightArrow
        }
    }
}

/// onKey before macOS 14: the window's key presses, watched while the view has the keyboard.
private struct FocusKeyMonitor: ViewModifier {
    let key: FocusKey
    let action: () -> Void
    @FocusState private var focused: Bool
    @State private var monitor: Any?

    func body(content: Content) -> some View {
        content
            .focused($focused)
            .onChange(of: focused, perform: { watch($0) })
            .onDisappear { watch(false) }
    }

    private func watch(_ on: Bool) {
        if let monitor { NSEvent.removeMonitor(monitor) }
        monitor = nil
        guard on else { return }
        monitor = NSEvent.addLocalMonitorForEvents(matching: .keyDown) { e in
            guard e.keyCode == key.rawValue,
                  e.modifierFlags.intersection([.command, .option, .control]).isEmpty else { return e }
            action()
            return nil
        }
    }
}

@available(macOS 15.0, *)
private struct SearchFocus: ViewModifier {
    let request: Int
    @FocusState private var focused: Bool

    func body(content: Content) -> some View {
        content
            .searchFocused($focused)
            .onChange(of: request) { focused = true }
    }
}
