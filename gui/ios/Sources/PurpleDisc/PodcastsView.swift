import SwiftUI

struct PodcastsView: View {
    @State private var query = ""
    @State private var podcasts: [Podcast] = []
    @State private var isLoading = false
    @State private var errorText: String?
    @State private var hasSearched = false
    @State private var searchTask: Task<Void, Never>?
    /// The account's favorite podcasts, shown before a search.
    @State private var favorites: [Podcast] = []

    var body: some View {
        Group {
            if !hasSearched && !favorites.isEmpty {
                List {
                    Section("Your podcasts") { ForEach(favorites) { podcastRow($0) } }
                }
                .listStyle(.plain)
            } else if !hasSearched {
                ContentUnavailableMessage(
                    systemImage: "mic.fill", title: "Search podcasts",
                    message: String(localized: "Find shows by name to browse their episodes.")
                )
            } else if isLoading {
                ProgressView()
            } else if let error = errorText {
                ContentUnavailableMessage(
                    systemImage: "mic.slash", title: "Search failed", message: error,
                    retry: startSearch
                )
            } else if podcasts.isEmpty {
                ContentUnavailableMessage(systemImage: "mic.slash", title: "No podcasts found", message: String(localized: "Try a different search."))
            } else {
                List(podcasts) { podcastRow($0) }
                .listStyle(.plain)
                .scrollDismissesKeyboard(.interactively)
            }
        }
        .navigationTitle("Podcasts")
        .task { favorites = await Engine.library("podcast")?.podcasts ?? favorites }
        .searchable(text: $query, prompt: "Search podcasts")
        .onSubmit(of: .search) { startSearch() }
        .onChange(of: query) { _, _ in
            searchTask?.cancel()
            searchTask = nil
            podcasts = []
            errorText = nil
            hasSearched = false
            isLoading = false
        }
        .onDisappear {
            let wasSearching = searchTask != nil
            searchTask?.cancel()
            searchTask = nil
            isLoading = false
            if wasSearching { hasSearched = false }
        }
    }

    private func podcastRow(_ podcast: Podcast) -> some View {
        NavigationLink { PodcastDetailView(podcast: podcast) } label: {
            HStack {
                RemoteArtwork(url: podcast.artworkUrl, cornerRadius: 8)
                    .frame(width: 52, height: 52)
                VStack(alignment: .leading, spacing: 2) {
                    Text(podcast.name).font(.inter(.body))
                    if podcast.episodeCount > 0 {
                        Text("\(podcast.episodeCount) episodes").font(.inter(.caption)).foregroundStyle(.secondary)
                    }
                }
            }
        }
        .itemMenu("podcast", podcast.id, podcast.name)
    }

    private func startSearch() {
        let term = query.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !term.isEmpty else { return }
        searchTask?.cancel()
        isLoading = true
        hasSearched = true
        errorText = nil
        searchTask = Task { await search(term) }
    }

    private func search(_ term: String) async {
        do {
            let response = try await Engine.searchPodcasts(term)
            guard !Task.isCancelled,
                  term == query.trimmingCharacters(in: .whitespacesAndNewlines) else { return }
            podcasts = response
            errorText = nil
        } catch {
            guard !Task.isCancelled,
                  term == query.trimmingCharacters(in: .whitespacesAndNewlines) else { return }
            podcasts = []
            errorText = error.localizedDescription
        }
        isLoading = false
        searchTask = nil
    }
}

struct PodcastDetailView: View {
    let podcast: Podcast
    @EnvironmentObject private var player: PlayerController
    @State private var episodes: [Episode] = []
    @State private var isLoading = true
    @State private var errorText: String?
    /// Where each episode was left and whether it was heard.
    @State private var marks: [String: Bookmark] = [:]

    var body: some View {
        List {
            Section {
                VStack(spacing: 10) {
                    RemoteArtwork(url: podcast.artworkUrl, cornerRadius: 12)
                        .frame(width: 160, height: 160)
                    Text(podcast.name).font(.inter(.title3).bold()).multilineTextAlignment(.center)
                    if !podcast.description.isEmpty {
                        Text(podcast.description)
                            .font(.inter(.footnote))
                            .foregroundStyle(.secondary)
                            .multilineTextAlignment(.center)
                            .lineLimit(4)
                    }
                }
                .frame(maxWidth: .infinity)
                .padding(.vertical, 12)
            }
            .listRowInsets(EdgeInsets())
            .listRowBackground(Color.clear)
            .listRowSeparator(.hidden)

            if isLoading {
                ProgressView().frame(maxWidth: .infinity)
            } else if let error = errorText {
                ContentUnavailableMessage(
                    systemImage: "mic.slash", title: "Couldn't load episodes", message: error,
                    retry: { Task { await load() } }
                )
            } else if episodes.isEmpty {
                ContentUnavailableMessage(
                    systemImage: "mic.slash", title: "No episodes found",
                    message: String(localized: "Try again later.")
                )
            } else {
                ForEach(episodes) { episode in
                    Button {
                        player.playEpisode(episode)
                    } label: {
                        HStack(spacing: 12) {
                            VStack(alignment: .leading, spacing: 4) {
                                Text(episode.title).font(.inter(.body)).foregroundStyle(.primary)
                                if let date = episodeDate(episode.releaseDate) {
                                    Text(date).font(.inter(.caption2)).foregroundStyle(.secondary)
                                }
                                if !episode.description.isEmpty {
                                    Text(episode.description)
                                        .font(.inter(.caption))
                                        .foregroundStyle(.secondary)
                                        .lineLimit(2)
                                }
                                progress(episode)
                            }
                            Spacer(minLength: 8)
                            Image(systemName: player.current?.id == episode.id && player.isPlaying
                                  ? "speaker.wave.2.fill" : "play.circle.fill")
                                .font(.inter(.title2))
                                .foregroundStyle(player.current?.id == episode.id ? Palette.accent : .secondary)
                                .accessibilityHidden(true)
                        }
                        .contentShape(Rectangle())
                    }
                    .buttonStyle(.plain)
                    .accessibilityHint("Play")
                    .contextMenu {
                        let heard = marks[episode.id]?.heard == true
                        Button { mark(episode, played: !heard) } label: {
                            Label(heard ? "Mark as unplayed" : "Mark as played", systemImage: heard ? "circle" : "checkmark.circle")
                        }
                    }
                }
            }
        }
        .listStyle(.plain)
        .navigationBarTitleDisplayMode(.inline)
        .toolbar { ToolbarItem(placement: .topBarTrailing) { FavoriteToolbarHeart(kind: "podcast", id: podcast.id) } }
        .task { await load() }
        .task(id: player.current?.id) { marks = await Engine.bookmarks() } // a played episode's place moves
        .refreshable { await load() }
    }

    /// The length, or what is left of an episode begun, with its progress; a check once heard.
    @ViewBuilder private func progress(_ e: Episode) -> some View {
        let mark = marks[e.id]
        if mark?.heard == true {
            Label("Played", systemImage: "checkmark.circle.fill").font(.inter(.caption2)).foregroundStyle(.secondary)
        } else if let m = mark, m.offsetSec > 0, e.durationMs > 0 {
            let left = max(0, e.durationMs - m.offsetSec * 1000)
            HStack(spacing: 6) {
                ProgressView(value: Double(m.offsetSec * 1000), total: Double(e.durationMs))
                    .frame(maxWidth: 80)
                    .tint(Palette.accent)
                Text("\(Track.timeText(left)) left").font(.inter(.caption2)).foregroundStyle(.secondary)
            }
        } else if e.durationMs > 0 {
            Text(e.durationText).font(.inter(.caption2)).foregroundStyle(.secondary)
        }
    }

    private func mark(_ e: Episode, played: Bool) {
        Task {
            if await Engine.markEpisodePlayed(e.id, played) { marks = await Engine.bookmarks() }
            else { DownloadStore.shared.setStatus(String(localized: "Try again later.")) }
        }
    }

    private func load() async {
        isLoading = episodes.isEmpty
        do {
            episodes = try await Engine.podcastEpisodes(podcast.id)
            errorText = nil
        } catch {
            if episodes.isEmpty { errorText = error.localizedDescription }
        }
        isLoading = false
    }
}

/// Deezer's episode date ("2026-11-03 06:00:00", or a day alone) in the app's language; nil when
/// it has none or cannot be read.
func episodeDate(_ raw: String) -> String? {
    let f = DateFormatter()
    f.locale = Locale(identifier: "en_US_POSIX")
    f.timeZone = TimeZone(identifier: "UTC")
    for format in ["yyyy-MM-dd HH:mm:ss", "yyyy-MM-dd"] {
        f.dateFormat = format
        if let d = f.date(from: raw) { return d.formatted(date: .abbreviated, time: .omitted) }
    }
    return nil
}
