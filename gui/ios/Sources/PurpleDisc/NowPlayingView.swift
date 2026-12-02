import SwiftUI

/// Full-screen Now Playing sheet: big artwork, Liquid-Glass transport,
/// scrubber, shuffle/repeat, like, lyrics and the Connect device picker.
struct NowPlayingView: View {
    @EnvironmentObject private var player: PlayerController
    @EnvironmentObject private var library: LibraryStore
    @EnvironmentObject private var session: SessionStore
    @EnvironmentObject private var downloads: DownloadStore
    @Environment(\.dismiss) private var dismiss

    @State private var showLyrics = false
    @State private var showDevices = false
    @State private var showQueue = false
    @State private var isScrubbing = false
    @State private var scrubValue: Double = 0
    @State private var endTicks = 0

    var body: some View {
        NavigationStack {
            GeometryReader { geo in
                ScrollView(showsIndicators: false) {
                    VStack(spacing: 0) {
                        artwork(size: artworkSize(in: geo.size))
                            .padding(.top, 12)

                        titleRow
                            .padding(.top, 28)
                            .padding(.horizontal, 28)

                        if !player.connectedDeviceAddr.isEmpty {
                            castingBanner
                                .padding(.top, 16)
                                .padding(.horizontal, 28)
                        }

                        scrubber
                            .sensoryFeedback(.selection, trigger: endTicks)
                            .padding(.top, 18)
                            .padding(.horizontal, 28)

                        transport
                            .padding(.top, 22)
                            .padding(.horizontal, 12)

                        volumeRow
                            .padding(.top, 26)
                            .padding(.horizontal, 28)

                        Spacer(minLength: 16)

                        bottomBar
                            .padding(.horizontal, 28)
                            .padding(.bottom, 8)
                    }
                    .frame(minHeight: geo.size.height)
                }
            }
            .background(nowPlayingBackground)
            .coverWash(player.current?.artworkUrl ?? "")
            .toolbar {
                ToolbarItem(placement: .topBarLeading) {
                    Button {
                        dismiss()
                    } label: {
                        Image(systemName: "chevron.down")
                            .font(.inter(.headline))
                    }
                    .accessibilityLabel("Done")
                }
                if !player.connectedDeviceAddr.isEmpty {
                    ToolbarItem(placement: .principal) {
                        Label("Connect", systemImage: "hifispeaker.fill")
                            .font(.inter(.caption).weight(.semibold))
                            .foregroundStyle(Palette.accent)
                    }
                }
                ToolbarItem(placement: .topBarTrailing) {
                    trackMenu
                }
            }
        }
        .sheet(isPresented: $showLyrics) {
            if let track = player.current {
                LyricsView(track: track)
            }
        }
        .sheet(isPresented: $showDevices) {
            DevicePickerView()
        }
        .sheet(isPresented: $showQueue) {
            UpNextView()
        }
        .onChange(of: player.hasNowPlaying) { _, hasNowPlaying in
            if !hasNowPlaying { dismiss() }
        }
        // Re-sync liked ids from server truth when the player opens so the heart
        // is accurate for the current (and every) track.
    }

    /// Explicit "Playing on <device>" indicator with a Play-here shortcut, shown
    /// while routed to a Connect device (beyond the small toolbar Connect label).
    private var castingBanner: some View {
        HStack(spacing: 12) {
            Image(systemName: "hifispeaker.2.fill")
                .font(.inter(.title3))
                .foregroundStyle(Palette.accent)
                .accessibilityHidden(true)
            VStack(alignment: .leading, spacing: 1) {
                Text("Playing on")
                    .font(.inter(.caption2))
                    .foregroundStyle(.secondary)
                Text(player.connectedDeviceLabel)
                    .font(.inter(.subheadline).weight(.semibold))
                    .lineLimit(1)
            }
            Spacer()
            Button {
                Task { await player.disconnect() }
            } label: {
                Text("Play here")
                    .font(.inter(.caption).weight(.semibold))
            }
            .buttonStyle(.borderedProminent)
            .tint(Palette.accent)
        }
        .padding(.horizontal, 16)
        .padding(.vertical, 12)
        .glassCard(cornerRadius: 8)
        .accessibilityElement(children: .combine)
        .accessibilityLabel(String(localized: "Playing on \(player.connectedDeviceLabel)"))
    }

    // MARK: - Sections

    @ViewBuilder private func artwork(size: CGFloat) -> some View {
        // The cover crossfades into the next track's.
        ZStack {
            RemoteArtwork(url: player.current?.artworkUrl ?? "", cornerRadius: 6)
                .id(player.current?.artworkUrl ?? "")
                .transition(.opacity)
        }
        .animation(.easeInOut(duration: Motion.cover), value: player.current?.artworkUrl)
        .frame(width: size, height: size)
        .shadow(color: .black.opacity(0.35), radius: 24, y: 12)
    }

    private var titleRow: some View {
        HStack(alignment: .center) {
            VStack(alignment: .leading, spacing: 4) {
                HStack(spacing: 6) {
                    Text(player.current?.name ?? "")
                        .font(.inter(.title3).weight(.bold))
                        .lineLimit(1)
                    if player.current?.explicit == true {
                        ExplicitBadge()
                    }
                    if player.isPreview {
                        PreviewBadge()
                    }
                }
                Text(player.current?.secondLine ?? "")
                    .font(.inter(.subheadline))
                    .foregroundStyle(.secondary)
                    .lineLimit(1)
            }
            .stationMenu(player.current)
            Spacer()
            Button {
                if let track = player.current { library.toggleFavorite(track) }
            } label: {
                Image(systemName: isFavorite ? "heart.fill" : "heart")
                    .font(.inter(.title3))
                    .foregroundStyle(Palette.accent)
                    .contentTransition(.symbolEffect(.replace))
            }
            .disabled(player.current.map { library.heartKey($0) == nil } ?? true) // a station's song not on Deezer
            .symbolEffect(.bounce, value: isFavorite)
            .sensoryFeedback(.impact(weight: .medium), trigger: isFavorite)
            .accessibilityLabel(isFavorite ? String(localized: "Unlike") : String(localized: "Like"))
        }
    }

    @ViewBuilder private var scrubber: some View {
        if !allows("seek") {
            // An item with no position (a station): LIVE where the scrubber would be; what the
            // engine refuses it (seek, shuffle, repeat, lyrics) shows disabled.
            Text(player.current?.reconnecting == true ? String(localized: "Reconnecting…") : String(localized: "LIVE"))
                .font(.inter(.caption).weight(.bold))
                .foregroundStyle(Palette.accent)
                .padding(.horizontal, 10).padding(.vertical, 3)
                .background(Palette.accent.opacity(0.15), in: Capsule())
                .frame(maxWidth: .infinity)
        } else {
            timedScrubber
        }
    }

    private var timedScrubber: some View {
        VStack(spacing: 4) {
            Slider(
                value: Binding(
                    get: { isScrubbing ? scrubValue : Double(player.positionMs) },
                    set: { v in
                    // A tick as the thumb reaches either end.
                    let end = max(Double(player.durationMs), 1)
                    if (v <= 0 || v >= end) && v != scrubValue { endTicks &+= 1 }
                    scrubValue = v
                }
                ),
                in: 0...max(Double(player.durationMs), 1),
                onEditingChanged: { editing in
                    if editing {
                        isScrubbing = true
                        scrubValue = Double(player.positionMs)
                    } else {
                        player.seek(to: Int64(scrubValue))
                        isScrubbing = false
                    }
                }
            )
            .tint(Palette.accent)
            .accessibilityLabel("Playback position")

            HStack {
                Text(Track.timeText(isScrubbing ? Int64(scrubValue) : player.positionMs))
                Spacer()
                if player.state == .loading {
                    HStack(spacing: 5) {
                        ProgressView()
                            .controlSize(.mini)
                        Text("Buffering…")
                    }
                    .foregroundStyle(Palette.accent)
                } else if !player.formatLabel.isEmpty {
                    FormatChip(label: player.formatLabel, chip: player.formatChip)
                }
                Spacer()
                Text(Track.timeText(player.durationMs))
            }
            .font(.inter(.caption2))
            .foregroundStyle(.secondary)
        }
    }

    private var transport: some View {
        HStack(spacing: 0) {
            Button { player.toggleShuffle() } label: {
                Image(systemName: "shuffle")
                    .font(.inter(size: 18))
                    .foregroundStyle(player.isShuffle ? Palette.accent : .secondary)
                    .frame(maxWidth: .infinity, minHeight: 44)
            }
            .disabled(player.queue.count < 2 || !allows("shuffle"))
            .accessibilityLabel("Shuffle")
            .accessibilityAddTraits(player.isShuffle ? .isSelected : [])
            Button { player.previous() } label: {
                Image(systemName: "backward.fill")
                    .font(.inter(size: 26))
                    .frame(maxWidth: .infinity, minHeight: 44)
            }
            .accessibilityLabel("Previous")
            Button { player.togglePlayPause() } label: {
                Group {
                    if player.state == .loading {
                        ProgressView()
                    } else {
                        Image(systemName: player.isPlaying ? "pause.fill" : "play.fill")
                            .font(.inter(size: 34))
                    }
                }
                .frame(width: 72, height: 72)
            }
            .glassCircle(interactive: true)
            .disabled(player.state == .loading)
            .accessibilityLabel(playPauseAccessibilityLabel)
            Button { player.next() } label: {
                Image(systemName: "forward.fill")
                    .font(.inter(size: 26))
                    .frame(maxWidth: .infinity, minHeight: 44)
            }
            .disabled(!player.canGoNext)
            .accessibilityLabel("Next")
            Button { player.cycleRepeat() } label: {
                Image(systemName: player.repeatMode.systemImage)
                    .font(.inter(size: 18))
                    .foregroundStyle(player.repeatMode == .off ? .secondary : Palette.accent)
                    .frame(maxWidth: .infinity, minHeight: 44)
            }
            .disabled(player.queue.isEmpty || !allows("repeat"))
            .accessibilityLabel("Repeat")
            .accessibilityValue(player.repeatMode.accessibilityValue)
            .accessibilityAddTraits(player.repeatMode == .off ? [] : .isSelected)
        }
        .buttonStyle(.plain)
        .foregroundStyle(.primary)
    }

    private var volumeRow: some View {
        HStack(spacing: 10) {
            Image(systemName: "speaker.fill")
                .font(.inter(.caption))
                .foregroundStyle(.secondary)
                .accessibilityHidden(true)
            Slider(value: Binding(get: { player.volume }, set: { player.setVolume($0) }), in: 0...1)
                .tint(.secondary)
                .accessibilityLabel("Volume")
            Image(systemName: "speaker.wave.3.fill")
                .font(.inter(.caption))
                .foregroundStyle(.secondary)
                .accessibilityHidden(true)
        }
    }

    private var bottomBar: some View {
        HStack {
            Button { showLyrics = true } label: {
                Image(systemName: "quote.bubble")
                    .font(.inter(size: 18))
                    .frame(width: 44, height: 44)
            }
            .accessibilityLabel("Lyrics")
            .disabled(!allows("lyrics"))
            Spacer()
            Button { showQueue = true } label: {
                Image(systemName: "list.bullet")
                    .font(.inter(size: 18))
                    .frame(width: 44, height: 44)
            }
            .accessibilityLabel("Up next")
            Spacer()
            Button { showDevices = true } label: {
                Image(systemName: player.connectedDeviceAddr.isEmpty ? "hifispeaker" : "hifispeaker.fill")
                    .font(.inter(size: 18))
                    .foregroundStyle(player.connectedDeviceAddr.isEmpty ? .primary : Palette.accent)
                    .frame(width: 44, height: 44)
            }
            .accessibilityLabel("Devices")
        }
        .glassCard(cornerRadius: 8)
        .padding(.horizontal, 4)
    }

    /// Overflow menu for the current track: offline caching + full download,
    /// premium-gated like the list rows (Free streams but can't download).
    @ViewBuilder private var trackMenu: some View {
        Menu {
            // The link and what the item may keep are the engine's (a station's link is the
            // station's; it keeps nothing offline and downloads nothing).
            if let track = player.current, let link = Palette.deezerLink(track.kind, track.id) {
                ShareLink(item: link, subject: Text(track.isLive ? track.station : track.name)) {
                    Label("Share", systemImage: "square.and.arrow.up")
                }
            }
            if session.account?.premium == true, let track = player.current {
                if allows("offline") {
                    if downloads.isOffline(track.id) {
                        Label("Available offline", systemImage: "checkmark.circle.fill")
                    } else {
                        Button {
                            downloads.downloadForOffline(track, isPremium: true)
                        } label: {
                            Label("Keep offline", systemImage: "arrow.down.circle")
                        }
                    }
                }
                if allows("download") {
                    Button {
                        downloads.download(track, isPremium: true)
                    } label: {
                        Label("Download", systemImage: "square.and.arrow.down")
                    }
                }
            }
        } label: {
            Image(systemName: "ellipsis.circle").font(.inter(.headline))
        }
        .accessibilityLabel("More")
        .disabled(player.current == nil)
    }

    @ViewBuilder private var nowPlayingBackground: some View {
        if let artwork = player.artwork {
            Image(uiImage: artwork)
                .resizable()
                .scaledToFill()
                .blur(radius: 60)
                .overlay(.ultraThinMaterial)
                .ignoresSafeArea()
        } else {
            Color(.systemBackground).ignoresSafeArea()
        }
    }

    private var isFavorite: Bool {
        player.current.map { library.isLiked($0) } ?? false
    }

    /// The playing item's kind, and whether the engine allows it action.
    private var kind: String { player.current?.kind ?? "track" }
    private func allows(_ action: String) -> Bool { Engine.allows(kind, action) }

    private var playPauseAccessibilityLabel: String {
        if player.state == .loading { return String(localized: "Loading") }
        return player.isPlaying ? String(localized: "Pause") : String(localized: "Play")
    }

    private func artworkSize(in size: CGSize) -> CGFloat {
        let width = max(size.width - 64, 160)
        let height = min(max(size.height * 0.42, 180), 360)
        return min(width, height)
    }
}

/// Small red "E" badge for explicit tracks, reused across list rows.
struct ExplicitBadge: View {
    var body: some View {
        Text("E")
            .font(.inter(.caption2).bold())
            .foregroundStyle(.secondary)
            .padding(.horizontal, 4)
            .padding(.vertical, 1)
            .background(RoundedRectangle(cornerRadius: 6).stroke(Color.secondary, lineWidth: 1))
            .accessibilityLabel("Explicit")
    }
}

/// Accent "Preview" pill shown when the engine served Deezer's 30-second
/// preview for the current track (the rare Free-account fallback).
struct PreviewBadge: View {
    var body: some View {
        Text("Preview")
            .font(.inter(.caption2).weight(.semibold))
            .foregroundStyle(Palette.accent)
            .padding(.horizontal, 6)
            .padding(.vertical, 1)
            .background(Palette.accent.opacity(0.15), in: Capsule())
    }
}

/// The stream's codec as a chip ("MP3", "FLAC"); a tap opens a menu with the rest, read from the
/// engine as it opens: the format as it plays, what its decoder found, LIVE or a preview, and the
/// quality setting.
struct FormatChip: View {
    let label: String
    let chip: String // the engine's chip text
    @State private var details: FormatDetails?

    var body: some View {
        Menu {
            Text(details?.label.isEmpty == false ? details!.label : label)
            if let d = details {
                let facts = d.facts(preview: String(localized: "Preview"))
                if !facts.isEmpty { Text(facts) }
                if !d.setting.isEmpty { Text("\(String(localized: "Audio quality")): \(d.setting)") }
            }
        } label: {
            Text(chip)
                .padding(.horizontal, 5)
                .padding(.vertical, 1)
                .background(.quaternary, in: RoundedRectangle(cornerRadius: 6))
        }
        .accessibilityLabel(Text("\(String(localized: "Audio quality")): \(label)"))
        .task(id: label) { details = await Engine.formatDetails() }
    }
}

private extension View {
    /// A playing station's title holds its page's actions (play, its favorite, share) on a long press.
    @ViewBuilder func stationMenu(_ track: Track?) -> some View {
        if let track, track.isLive { itemMenu("livestream", track.id, track.station.isEmpty ? track.name : track.station) } else { self }
    }
}