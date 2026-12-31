import SwiftUI

// What the app uses from iOS 27, each with an equivalent from iOS 17 on, so call sites don't
// branch (Liquid Glass and the symbols are in LiquidGlass.swift).

// MARK: - Rows

extension DynamicViewContent {
    /// Rows a person drags to another place: from iOS 27 inside a `reorders` container, before it
    /// by the list's own move (nil: they stay).
    @ViewBuilder
    func rowsMove(_ move: ((IndexSet, Int) -> Void)?) -> some View {
        if #available(iOS 27.0, *) { reorderable() } else { onMove(perform: move) }
    }
}

extension View {
    /// The container of rows that `rowsMove`: ids are its rows' in order; move gets the rows' places
    /// and the place they go before, as onMove does.
    @ViewBuilder
    func reorders<Item: Identifiable>(_ item: Item.Type, ids: [Item.ID], enabled: Bool, move: @escaping (IndexSet, Int) -> Void) -> some View
    where Item.ID: Sendable {
        if #available(iOS 27.0, *) {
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

    /// Lets the rows of a scroll view swipe as a list's do, one open at a time; before iOS 27 only
    /// a list's rows swipe.
    @ViewBuilder
    func rowsSwipe() -> some View {
        if #available(iOS 27.0, *) { swipeActionsContainer() } else { self }
    }
}

// MARK: - Bars and sheets

extension View {
    /// An album's or playlist's bar: its heart, always in reach, and one menu. From iOS 27 the
    /// system's overflow menu, which the bar's other items join when it runs out of room.
    @ViewBuilder
    func pageBar(heart: FavoriteToolbarHeart?, @ViewBuilder menu: () -> some View) -> some View {
        let items = menu()
        if #available(iOS 27.0, *) {
            toolbar {
                if let heart { ToolbarItem(placement: .topBarPinnedTrailing) { heart } }
                ToolbarOverflowMenu { items }
            }
        } else {
            toolbar {
                if let heart { ToolbarItem(placement: .topBarTrailing) { heart } }
                ToolbarItem(placement: .topBarTrailing) {
                    Menu { items } label: { Label("More", systemImage: "ellipsis.circle") }
                }
            }
        }
    }

    /// A sheet that fades in over the page instead of sliding up (iOS 27).
    @ViewBuilder
    func fadesIn() -> some View {
        if #available(iOS 27.0, *) { navigationTransition(.crossFade) } else { self }
    }
}

/// The player and a panel beside it, for a wide screen. From iOS 27.1 the system arranges the two,
/// around an iPhone's fold too; before it each takes half.
struct SideBySide<Player: View, Panel: View>: View {
    @ViewBuilder let player: () -> Player
    @ViewBuilder let panel: () -> Panel

    var body: some View {
        if #available(iOS 27.1, *) {
            ArrangementView(primary: player, secondary: panel).arrangementViewStyle(.split)
        } else {
            HStack(spacing: 0) {
                player().frame(maxWidth: .infinity)
                panel().frame(maxWidth: .infinity)
            }
        }
    }
}

// MARK: - Pictures

extension AsyncImage {
    /// Keeps the recap's pictures across openings (iOS 27); before it they are fetched each time.
    @ViewBuilder
    func kept() -> some View {
        if #available(iOS 27.0, *) { asyncImageURLSession(WebPictures.session) } else { self }
    }
}

enum WebPictures {
    fileprivate static let session: URLSession = {
        let c = URLSessionConfiguration.default
        c.urlCache = URLCache(memoryCapacity: 16 << 20, diskCapacity: 128 << 20, directory:
            FileManager.default.urls(for: .cachesDirectory, in: .userDomainMask).first?.appendingPathComponent("recap-pictures"))
        c.requestCachePolicy = .returnCacheDataElseLoad
        return URLSession(configuration: c)
    }()

    /// With the app's other caches (Clear cache).
    static func clear() { session.configuration.urlCache?.removeAllCachedResponses() }
}
