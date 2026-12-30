import SwiftUI

// PodcastsView — search for podcast shows (DZSearchPodcastsJSON), open a show to
// list its episodes (DZPodcastEpisodesJSON), and play an episode via the plain
// stream path (DZPlayItem). When a show is open, the episode list replaces
// the search grid; a Back button returns to results.
struct PodcastsView: View {
    @EnvironmentObject var app: AppState
    /// The account's favorite podcasts, shown before a search.
    @State private var favorites: [Podcast] = []

    var body: some View {
        Group {
            if let show = app.openedPodcast {
                PodcastEpisodesView(show: show)
            } else {
                browse
            }
        }
        .background(DZ.windowBG)
    }

    private var browse: some View {
        VStack(spacing: 0) {
            HStack {
                Image(systemName: "magnifyingglass").foregroundStyle(DZ.textSec)
                TextField(L("Search podcasts"), text: $app.podcastQuery)
                    .textFieldStyle(.plain).foregroundStyle(DZ.textPri)
                    .onSubmit { app.runPodcastSearch() }
            }
            .padding(12)
            .glassSurface(in: RoundedRectangle(cornerRadius: 12))
            .padding(.horizontal, 24).padding(.top, 18).padding(.bottom, 10)

            if app.podcastsLoading {
                Spacer()
                ProgressView().controlSize(.large).tint(DZ.accent)
                Spacer()
            } else if app.podcasts.isEmpty && favorites.isEmpty {
                Spacer()
                VStack(spacing: 8) {
                    Image(systemName: "mic").font(.inter(size: 32)).foregroundStyle(DZ.textSec)
                    Text(L("Search for podcasts")).font(.inter(size: 14)).foregroundStyle(DZ.textSec)
                }
                Spacer()
            } else {
                ScrollView {
                    if app.podcasts.isEmpty {
                        Text(L("Your podcasts")).font(.sectionTitle).foregroundStyle(DZ.textPri)
                            .frame(maxWidth: .infinity, alignment: .leading).padding(.horizontal, 24)
                    }
                    LazyVGrid(columns: [GridItem(.adaptive(minimum: 170, maximum: 200), spacing: 20)],
                              spacing: 24) {
                        ForEach(app.podcasts.isEmpty ? favorites : app.podcasts) { p in
                            PodcastCard(podcast: p) { app.openPodcast(p) }
                        }
                    }
                    .padding(.horizontal, 24).padding(.top, 8).padding(.bottom, 96)
                }
                .scrollContentBackground(.hidden)
            }
        }
        .task { favorites = await Task.detached { Core.library("podcast")?.podcasts ?? [] }.value }
    }
}

private struct PodcastCard: View {
    @EnvironmentObject var app: AppState
    let podcast: Podcast
    let onOpen: () -> Void
    @State private var hover = false

    var body: some View {
        Button(action: onOpen) {
            VStack(alignment: .leading, spacing: 8) {
                Artwork(url: podcast.artworkUrl, size: 170, radius: 8).shadow(radius: 6, y: 4)
                HStack(spacing: 6) {
                    VStack(alignment: .leading, spacing: 2) {
                        Text(podcast.name).font(.inter(size: 13, weight: .medium))
                            .foregroundStyle(DZ.textPri).lineLimit(1)
                        Text(podcast.episodeCount > 0 ? Lp("%d episodes", podcast.episodeCount) : L("Podcast"))
                            .font(.inter(.caption)).foregroundStyle(DZ.textSec)
                    }
                    Spacer(minLength: 0)
                    // The podcast's heart: its favorite, as on Windows and Android.
                    HeartButton(on: app.isFavorite("podcast", podcast.id)) { app.toggleFavorite("podcast", podcast.id) }
                }
            }
        }
        .buttonStyle(.plain)
        .scaleEffect(hover ? 1.03 : 1)
        .onHover { h in withAnimation(.easeOut(duration: 0.15)) { hover = h } }
        .contextMenu { ItemMenu(kind: "podcast", id: podcast.id, name: podcast.name, artworkUrl: podcast.artworkUrl) }
    }
}

// PodcastEpisodesView — the opened show's header + episode list.
private struct PodcastEpisodesView: View {
    @EnvironmentObject var app: AppState
    let show: Podcast
    /// Where each episode was left and whether it was heard (the account's bookmarks).
    @State private var marks: [String: Bookmark] = [:]

    var body: some View {
        ScrollView {
            VStack(alignment: .leading, spacing: 0) {
                header
                if app.podcastsLoading {
                    HStack { Spacer()
                        ProgressView().controlSize(.large).tint(DZ.accent).padding(40)
                        Spacer() }
                } else {
                    LazyVStack(spacing: 0) {
                        ForEach(app.podcastEpisodes) { e in
                            EpisodeRow(episode: e, isCurrent: app.current?.id == e.id, mark: marks[e.id],
                                       onMark: { played in mark(e, played) }) {
                                app.playEpisode(e)
                            }
                            Divider().overlay(DZ.hairline).padding(.leading, 24)
                        }
                    }
                    .padding(.bottom, 96)
                }
            }
        }
        .scrollContentBackground(.hidden)
        .background(DZ.windowBG)
        .task(id: app.current?.id) { marks = await Task.detached { Core.bookmarks() }.value } // a played episode's place moves
    }

    private func mark(_ e: Episode, _ played: Bool) {
        Task {
            if await Task.detached(operation: { Core.markEpisodePlayed(e.id, played) }).value {
                marks = await Task.detached { Core.bookmarks() }.value
            } else {
                app.notice = L("Try again later.")
            }
        }
    }

    private var header: some View {
        VStack(alignment: .leading, spacing: 14) {
            Button { app.closePodcast() } label: {
                // chevron.backward auto-mirrors under RTL (unlike chevron.left).
                Label(L("Podcasts"), systemImage: "chevron.backward")
            }
            .glassButton().tint(DZ.accent)

            HStack(alignment: .bottom, spacing: 20) {
                Artwork(url: show.artworkUrl, size: 140, radius: 6).shadow(radius: 14, y: 6)
                VStack(alignment: .leading, spacing: 8) {
                    Text(L("Podcast")).font(.inter(size: 11, weight: .bold)).textCase(.uppercase)
                        .foregroundStyle(DZ.textSec)
                    Text(show.name).font(.inter(size: 30, weight: .bold))
                        .foregroundStyle(DZ.textPri).lineLimit(2)
                    if !show.description.isEmpty {
                        Text(show.description)
                            .font(.inter(size: 12)).foregroundStyle(DZ.textSec).lineLimit(3)
                    }
                }
                Spacer()
            }
        }
        .padding(24)
    }
}

private struct EpisodeRow: View {
    @EnvironmentObject var app: AppState
    let episode: Episode
    let isCurrent: Bool
    let mark: Bookmark?
    let onMark: (Bool) -> Void
    let onPlay: () -> Void
    @State private var hover = false

    /// The date, and the length or what is left of an episode begun, or that it was heard.
    private var meta: String {
        var parts: [String] = []
        if let d = Self.date(episode.releaseDate) { parts.append(d) }
        if mark?.heard == true {
            parts.append(L("Played"))
        } else if let m = mark, m.offsetSec > 0, episode.durationMs > 0 {
            parts.append(Lf("%@ left", Track.timeText(max(0, episode.durationMs - m.offsetSec * 1000))))
        } else if episode.durationMs > 0 {
            parts.append(episode.durationText)
        }
        return parts.joined(separator: " · ")
    }

    /// Deezer's "yyyy-MM-dd HH:mm:ss" (or a day alone) as a date in the app's language.
    private static func date(_ raw: String) -> String? {
        let f = DateFormatter()
        f.locale = Locale(identifier: "en_US_POSIX")
        f.timeZone = TimeZone(identifier: "UTC")
        for format in ["yyyy-MM-dd HH:mm:ss", "yyyy-MM-dd"] {
            f.dateFormat = format
            if let d = f.date(from: raw) { return d.formatted(date: .abbreviated, time: .omitted) }
        }
        return raw.isEmpty ? nil : raw
    }

    var body: some View {
        HStack(spacing: 12) {
            ZStack {
                if isCurrent {
                    Image(systemName: "waveform").foregroundStyle(DZ.accent)
                        .symbolPlays(app.state == .playing)
                } else {
                    Image(systemName: hover ? "play.fill" : "play")
                        .foregroundStyle(hover ? DZ.textPri : DZ.textSec)
                }
            }
            .frame(width: 28)

            Artwork(url: episode.artworkUrl, size: 44, radius: 5)
            VStack(alignment: .leading, spacing: 2) {
                Text(episode.title).lineLimit(1)
                    .foregroundStyle(isCurrent ? DZ.accent : DZ.textPri)
                    .fontWeight(isCurrent ? .semibold : .regular)
                if !meta.isEmpty {
                    Text(meta).font(.inter(.caption)).foregroundStyle(DZ.textSec).lineLimit(1)
                }
                if !episode.description.isEmpty {
                    Text(episode.description)
                        .font(.inter(.caption2)).foregroundStyle(DZ.textSec).lineLimit(2)
                }
            }
            .frame(maxWidth: .infinity, alignment: .leading)
        }
        .font(.inter(size: 13))
        .padding(.horizontal, 24).padding(.vertical, 8)
        .background(isCurrent ? DZ.nowTint : (hover ? Color.white.opacity(0.05) : .clear))
        .contentShape(Rectangle())
        .onTapGesture(perform: onPlay)
        .accessibilityElement(children: .combine)
        .accessibilityAddTraits(.isButton)
        .accessibilityAction { onPlay() }
        .focusable()
        .onKey(.enter) { onPlay() }
        .onHover { h in withAnimation(.easeOut(duration: 0.12)) { hover = h } }
        .contextMenu {
            Button { onPlay() } label: { Label(L("Play"), systemImage: "play.fill") }
            Button { onMark(mark?.heard != true) } label: {
                Label(mark?.heard == true ? L("Mark as unplayed") : L("Mark as played"), systemImage: "checkmark.circle")
            }
        }
    }
}
