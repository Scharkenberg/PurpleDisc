import CoreSpotlight
import SwiftUI

/// Apple-Music-style shell: Home / Search / Library tabs with the now-playing
/// mini player docked above the tab bar. On iOS 26 it's the system
/// `tabViewBottomAccessory` (native Liquid-Glass dock that sits *above* the tab
/// bar and morphs with it); on 17-25 it's a floating glass pill via
/// `safeAreaInset`. Either way, tapping it opens the full Now Playing sheet.
struct MainTabView: View {
    @EnvironmentObject private var player: PlayerController
    @EnvironmentObject private var updates: UpdateStore
    @EnvironmentObject private var downloads: DownloadStore

    private enum Page { case home, search, library }
    @State private var selectedTab: Page = .home
    @State private var showNowPlaying = false
    @State private var web: WebPage? // one of Deezer's pages, over the tabs
    @State private var linked: [Page: LinkedItem] = [:] // what such a page or a Spotlight result opens, per tab
    @Namespace private var nowPlayingZoom

    var body: some View {
        content
            .animation(.spring(response: 0.4, dampingFraction: 0.85), value: player.hasNowPlaying)
            .animation(.spring(response: 0.4, dampingFraction: 0.85), value: updates.hasUpdate)
            .overlay(alignment: .bottom) { downloadToast }
            .animation(.spring(response: 0.4, dampingFraction: 0.85), value: downloads.status)
            .sheet(isPresented: $showNowPlaying) {
                NowPlayingView()
                    .zoomTarget(nowPlayingZoom)
                    .presentationDragIndicator(.visible)
            }
            .fullScreenCover(item: $web) { page in WebPageView(page: page) { item in LinkedItem.open(item) { linked[selectedTab] = $0 } } }
            .environment(\.openWebPage, OpenWebPage { web = $0 })
            .task { updates.checkOnce() }
            // The home-screen widget's cover or text: Now Playing (purpledisc://now-playing).
            .onOpenURL { url in
                if url.scheme == "purpledisc", url.host == "now-playing", player.hasNowPlaying { showNowPlaying = true }
            }
            .onContinueUserActivity(CSSearchableItemActionType) { activity in
                guard let item = Spotlight.playlist(activity) else { return }
                selectedTab = .library
                linked[.library] = item
            }
    }

    /// Transient download-status note (saved path / error / in-flight), docked
    /// low so it clears the tab bar and mini player. Tap to dismiss.
    @ViewBuilder private var downloadToast: some View {
        if let status = downloads.status {
            Text(status)
                .font(.inter(.footnote))
                .lineLimit(2)
                .multilineTextAlignment(.center)
                .padding(.horizontal, 16)
                .padding(.vertical, 10)
                .frame(maxWidth: 360)
                .glassPill()
                .padding(.horizontal, 24)
                .padding(.bottom, player.hasNowPlaying ? Palette.miniPlayerHeight + 90 : 90)
                .onTapGesture { downloads.dismiss() }
                .transition(.move(edge: .bottom).combined(with: .opacity))
        }
    }

    @ViewBuilder private var content: some View {
        if #available(iOS 26.0, *) {
            tabs
                .tabViewBottomAccessory {
                    if player.hasNowPlaying || player.showElsewhere {
                        MiniPlayerView(accessory: true, zoom: nowPlayingZoom) { showNowPlaying = true }
                    }
                }
        } else {
            tabs
                .safeAreaInset(edge: .bottom, spacing: 0) {
                    if player.hasNowPlaying || player.showElsewhere {
                        MiniPlayerView(zoom: nowPlayingZoom) { showNowPlaying = true }
                            .padding(.horizontal, 8)
                            .padding(.bottom, 6)
                            .transition(.move(edge: .bottom).combined(with: .opacity))
                    }
                }
        }
    }

    private var tabs: some View {
        tabBar
            .safeAreaInset(edge: .top, spacing: 0) {
                UpdateBanner()
            }
    }

    /// From iOS 27 Search stands apart at the bar's end, under the thumb.
    @ViewBuilder private var tabBar: some View {
        if #available(iOS 27.0, *) {
            TabView(selection: $selectedTab) {
                Tab("Home", systemImage: "house.fill", value: Page.home) { page(.home) { HomeView() } }
                Tab("Library", systemImage: "music.note.list", value: Page.library) { page(.library) { LibraryView() } }
                Tab("Search", systemImage: "magnifyingglass", value: Page.search, role: .prominent) { page(.search) { SearchView() } }
            }
        } else {
            TabView(selection: $selectedTab) {
                page(.home) { HomeView() }
                    .tabItem { Label("Home", systemImage: "house.fill") }
                    .tag(Page.home)
                page(.search) { SearchView() }
                    .tabItem { Label("Search", systemImage: "magnifyingglass") }
                    .tag(Page.search)
                page(.library) { LibraryView() }
                    .tabItem { Label("Library", systemImage: "music.note.list") }
                    .tag(Page.library)
            }
        }
    }

    private func page(_ tab: Page, @ViewBuilder _ root: () -> some View) -> some View {
        NavigationStack { root().navigationDestination(item: linkedItem(in: tab)) { $0.destination } }
    }

    private func linkedItem(in tab: Page) -> Binding<LinkedItem?> {
        Binding(get: { linked[tab] }, set: { linked[tab] = $0 })
    }
}
