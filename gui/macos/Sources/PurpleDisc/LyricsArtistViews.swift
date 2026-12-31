import SwiftUI

// MARK: - Lyrics

// LyricsView — a Liquid Glass sheet showing the now-playing track's lyrics.
// Synced lyrics highlight the active line and auto-scroll; only SyncedLines follows the
// position (AppState.clock), so the header and plain lyrics do not redraw each tick.
struct LyricsView: View {
    @EnvironmentObject var app: AppState
    let clock: PlaybackClock

    private var synced: [LyricLine] { app.currentLyrics?.synced ?? [] }
    private var isSynced: Bool { (app.currentLyrics?.isSynced ?? false) && !synced.isEmpty }
    private var plain: String { app.currentLyrics?.plain ?? "" }
    private var plainLatin: [String] { app.currentLyrics?.plainLatin ?? [] }

    var body: some View {
        VStack(spacing: 0) {
            header
            Divider().overlay(DZ.hairline)
            content
        }
        .frame(width: 460, height: 600)
        .background(DZ.windowBG)
        .onAppear { app.loadLyricsIfNeeded() }
        // Refetch when the track changes while the sheet is open.
        .onChanged(of: app.current?.id) { _, _ in app.loadLyricsIfNeeded() }
    }

    private var header: some View {
        HStack(spacing: 12) {
            Artwork(url: app.current?.artworkUrl ?? "", size: 44, radius: 6)
            VStack(alignment: .leading, spacing: 2) {
                HStack(spacing: 5) {
                    if app.current?.explicit == true { ExplicitBadge() }
                    Text(app.current?.name ?? L("Lyrics"))
                        .font(.sectionTitle).foregroundStyle(DZ.textPri)
                        .lineLimit(1)
                }
                Text(app.current?.artistLine ?? "")
                    .font(.inter(size: 12)).foregroundStyle(DZ.textSec).lineLimit(1)
            }
            Spacer()
            Button(L("Done")) { app.showLyrics = false }
                .glassButton().tint(DZ.accent)
        }
        .padding(16)
    }

    @ViewBuilder private var content: some View {
        if app.lyricsLoading {
            centered { ProgressView().controlSize(.large).tint(DZ.accent) }
        } else if isSynced {
            SyncedLines(clock: clock, lines: synced)
        } else if !plain.isEmpty {
            ScrollView {
                Group {
                    if plainLatin.isEmpty {
                        Text(plain)
                            .font(.inter(size: 15))
                    } else {
                        // Line by line, each one in another script followed by its Latin spelling, smaller.
                        VStack(alignment: .leading, spacing: 1) {
                            ForEach(Array(plain.components(separatedBy: "\n").enumerated()), id: \.offset) { i, text in
                                Text(text.isEmpty ? " " : text)
                                    .font(.inter(size: 15))
                                if i < plainLatin.count, !plainLatin[i].isEmpty {
                                    Text(plainLatin[i])
                                        .font(.inter(size: 13)).foregroundStyle(DZ.textSec)
                                }
                            }
                        }
                    }
                }
                    .foregroundStyle(DZ.textPri)
                    .frame(maxWidth: .infinity, alignment: .leading)
                    .textSelection(.enabled)
                    .padding(24)
            }
            .scrollContentBackground(.hidden)
        } else {
            // None for the track, none in the offer, or a failure: the engine's sentence.
            let kind = app.currentLyrics?.kind ?? ""
            centered {
                VStack(spacing: 8) {
                    Image(systemName: "quote.bubble")
                        .font(.inter(size: 32)).foregroundStyle(DZ.textSec)
                    Text(kind.isEmpty ? Core.text("lyricsNone") : Core.lyricsNote(kind))
                        .font(.inter(size: 14)).foregroundStyle(DZ.textSec)
                        .multilineTextAlignment(.center)
                }
            }
        }
        if app.currentLyrics?.source == "lrclib" {
            Text(Core.text("lyricsSource"))
                .font(.inter(size: 11)).foregroundStyle(DZ.textSec)
                .padding(8)
        }
    }

    @ViewBuilder private func centered<C: View>(@ViewBuilder _ c: () -> C) -> some View {
        VStack { Spacer(); c(); Spacer() }
            .frame(maxWidth: .infinity, maxHeight: .infinity)
    }
}

/// The synced lines: the one part of the lyrics sheet that follows the position.
private struct SyncedLines: View {
    @EnvironmentObject var app: AppState
    @ObservedObject var clock: PlaybackClock
    let lines: [LyricLine]

    // The active line is the last one whose timestamp has been reached: a binary search over the
    // line times, once per tick (the rows read it from body, not each again).
    private var activeIndex: Int? {
        let pos = clock.positionMs
        var lo = 0, hi = lines.count
        while lo < hi {
            let mid = (lo + hi) / 2
            if lines[mid].timeMs <= pos { lo = mid + 1 } else { hi = mid }
        }
        return lo > 0 ? lo - 1 : nil
    }

    var body: some View {
        let active = activeIndex // once per tick
        return ScrollViewReader { proxy in
            ScrollView {
                LazyVStack(alignment: .leading, spacing: 14) {
                    ForEach(lines.indices, id: \.self) { i in
                        let line = lines[i]
                        // The line in Latin letters under it, smaller, when it is in another script.
                        VStack(alignment: .leading, spacing: 2) {
                            Text(line.text.isEmpty ? "♪" : line.text)
                                .font(.inter(size: i == active ? 19 : 16,
                                             weight: i == active ? .bold : .regular))
                            if let latin = line.latin, !latin.isEmpty {
                                Text(latin)
                                    .font(.inter(size: i == active ? 15 : 13,
                                                 weight: i == active ? .semibold : .regular))
                            }
                        }
                            .foregroundStyle(i == active ? DZ.textPri : DZ.textSec)
                            .frame(maxWidth: .infinity, alignment: .leading)
                            .contentShape(Rectangle())
                            .onTapGesture { app.seek(toMs: line.timeMs) } // click to seek
                            .accessibilityAddTraits(i == active ? [.isButton, .isSelected] : .isButton)
                            .accessibilityAction { app.seek(toMs: line.timeMs) }
                            .id(i)
                    }
                }
                .padding(.horizontal, 24).padding(.vertical, 28)
            }
            .scrollContentBackground(.hidden)
            .animation(.easeOut(duration: 0.2), value: active)
            .onChanged(of: active) { _, idx in
                guard let idx else { return }
                withAnimation(.easeOut(duration: 0.35)) {
                    proxy.scrollTo(idx, anchor: .center)
                }
            }
        }
    }
}

// MARK: - Artist

// ArtistView — a Liquid Glass sheet for an artist's profile (DZArtistProfileJSON):
// top tracks (playable), albums (open the album), related artists (open them).
struct ArtistView: View {
    @EnvironmentObject var app: AppState

    var body: some View {
        VStack(spacing: 0) {
            toolbar
            Divider().overlay(DZ.hairline)
            if app.artistLoading && app.artistProfile == nil {
                VStack { Spacer()
                    ProgressView().controlSize(.large).tint(DZ.accent)
                    Spacer() }
                .frame(maxWidth: .infinity, maxHeight: .infinity)
            } else if let p = app.artistProfile {
                profileBody(p)
            } else {
                VStack { Spacer()
                    Text(L("Couldn't load this artist."))
                        .font(.inter(size: 14)).foregroundStyle(DZ.textSec)
                    Spacer() }
                .frame(maxWidth: .infinity, maxHeight: .infinity)
            }
        }
        .frame(width: 720, height: 640)
        .background(DZ.windowBG)
    }

    private var toolbar: some View {
        HStack {
            Spacer()
            Button(L("Done")) { app.showArtist = false }
                .glassButton().tint(DZ.accent)
        }
        .padding(.horizontal, 16).padding(.vertical, 12)
    }

    private func profileBody(_ p: ArtistProfile) -> some View {
        profilePage(p).rowsSwipe()
    }

    private func profilePage(_ p: ArtistProfile) -> some View {
        ScrollView {
            VStack(alignment: .leading, spacing: 26) {
                artistHeader(p.artist)

                if !p.top.isEmpty {
                    sectionHeader(L("Top tracks"))
                    LazyVStack(spacing: 0) {
                        ForEach(Array(p.top.enumerated()), id: \.element.id) { i, t in
                            TrackRowView(index: i, track: t,
                                         isCurrent: app.current?.id == t.id) {
                                app.play(t, in: p.top)
                            }
                            Divider().overlay(DZ.hairline).padding(.leading, 24)
                        }
                    }
                }

                if !p.albums.isEmpty {
                    sectionHeader(L("Albums"))
                    ScrollView(.horizontal, showsIndicators: false) {
                        HStack(alignment: .top, spacing: 18) {
                            ForEach(p.albums) { a in
                                AlbumCard(album: a) { app.openAlbumFromArtist(a) }
                            }
                        }
                        .padding(.horizontal, 24)
                    }
                }

                if !p.related.isEmpty {
                    sectionHeader(L("Related artists"))
                    ScrollView(.horizontal, showsIndicators: false) {
                        HStack(alignment: .top, spacing: 18) {
                            ForEach(p.related) { ar in
                                ArtistAvatar(artist: ar) { app.openArtist(ar.id) }
                            }
                        }
                        .padding(.horizontal, 24)
                    }
                }

                ArtistAboutSection(artistID: p.artist.id)
            }
            .padding(.bottom, 28)
        }
        .scrollContentBackground(.hidden)
    }

    private func artistHeader(_ a: ArtistInfo) -> some View {
        HStack(alignment: .center, spacing: 20) {
            Artwork(url: a.artworkUrl, size: 132, radius: 66)   // circular
                .shadow(radius: 14, y: 6)
            VStack(alignment: .leading, spacing: 8) {
                Text(L("Artist")).font(.inter(size: 11, weight: .bold)).textCase(.uppercase)
                    .foregroundStyle(DZ.textSec)
                Text(a.name).font(.pageTitle)
                    .foregroundStyle(DZ.textPri).lineLimit(2)
                if a.nbFans > 0 {
                    Text(Lp("%d fans", a.nbFans))
                        .font(.inter(.title3)).foregroundStyle(DZ.textPri.opacity(0.9))
                }
                // Start an "artist radio" mix seeded from this artist — loads +
                // plays it through the same code path Flow uses (dismisses the
                // sheet into the shared track-list screen).
                Button { app.startArtistRadio(id: a.id, name: a.name) } label: {
                    Label(L("Start radio"), systemImage: "dot.radiowaves.left.and.right")
                }
                .glassButton(prominent: true).tint(DZ.accent).controlSize(.large)
                .padding(.top, 4)
            }
            Spacer()
        }
        .padding(.horizontal, 24).padding(.top, 8)
    }

    private func sectionHeader(_ t: String) -> some View {
        Text(t).font(.sectionTitle).foregroundStyle(DZ.textPri)
            .frame(maxWidth: .infinity, alignment: .leading)
            .padding(.horizontal, 24)
    }
}

// AlbumCard — a tappable artwork tile used in the artist sheet's Albums rail.
private struct AlbumCard: View {
    let album: Album
    let onOpen: () -> Void
    @State private var hover = false

    var body: some View {
        Button(action: onOpen) {
            VStack(alignment: .leading, spacing: 8) {
                ZStack(alignment: .bottomTrailing) {
                    Artwork(url: album.artworkUrl, size: 150, radius: 8)
                        .shadow(radius: 6, y: 4)
                    if hover {
                        Circle().fill(DZ.accent).frame(width: 36, height: 36)
                            .overlay(Image(systemName: "play.fill").foregroundStyle(.white))
                            .shadow(radius: 4).padding(8)
                            .transition(.scale.combined(with: .opacity))
                    }
                }
                Text(album.name).font(.inter(size: 13, weight: .medium))
                    .foregroundStyle(DZ.textPri).lineLimit(1)
                Text(album.artistLine).font(.inter(.caption)).foregroundStyle(DZ.textSec).lineLimit(1)
            }
            .frame(width: 150, alignment: .leading)
        }
        .buttonStyle(.plain)
        .scaleEffect(hover ? 1.03 : 1)
        .onHover { h in withAnimation(.easeOut(duration: 0.15)) { hover = h } }
    }
}

// ArtistAvatar — a circular, tappable related-artist tile.
private struct ArtistAvatar: View {
    let artist: ArtistInfo
    let onOpen: () -> Void
    @State private var hover = false

    var body: some View {
        Button(action: onOpen) {
            VStack(spacing: 8) {
                Artwork(url: artist.artworkUrl, size: 110, radius: 55)
                    .shadow(radius: 5, y: 3)
                Text(artist.name).font(.inter(size: 12, weight: .medium))
                    .foregroundStyle(DZ.textPri).lineLimit(1)
                    .frame(width: 110)
            }
        }
        .buttonStyle(.plain)
        .scaleEffect(hover ? 1.04 : 1)
        .onHover { h in withAnimation(.easeOut(duration: 0.15)) { hover = h } }
    }
}
