import SwiftUI

// PlayerBar — the floating Apple-Music-style transport bar: controls left,
// now-playing center with a thin scrubber, utilities right.
struct PlayerBar: View {
    @EnvironmentObject var app: AppState
    // The playing cover's dominant color, tinting the bar's glass.
    @State private var wash: Color?
    @State private var volumeDragging = false

    private var isPlaying: Bool { app.state == .playing }

    var body: some View {
        if app.showElsewhere, let away = app.elsewhere {
            ElsewhereBar(away: away) // another player of the account plays: Play here
        } else {
            bar
        }
    }

    private var bar: some View {
        // The bar is one glass surface (a material before macOS 26); the play button
        // is its own tinted, interactive glass shape that morphs within the
        // container.
        GlassGroup(spacing: 18) {
            HStack(spacing: 16) {
                transport
                castingChip
                Spacer(minLength: 12)
                nowPlaying
                Spacer(minLength: 12)
                utilities
            }
            .padding(.horizontal, 18)
            .frame(height: 66)
            .glassSurface(in: RoundedRectangle(cornerRadius: 8), tint: wash)
            // Swallow clicks so they don't fall through to the track list behind.
            .contentShape(RoundedRectangle(cornerRadius: 8))
            .animation(.easeInOut(duration: Motion.cover), value: wash)
        }
        .task(id: app.current?.artworkUrl ?? "") {
            let w = await coverWash(app.current?.artworkUrl ?? "")
            guard !Task.isCancelled else { return } // another track's cover since
            wash = w
        }
    }

    private var transport: some View {
        HStack(spacing: 18) {
            iconButton(app.shuffle ? "shuffle.circle.fill" : "shuffle",
                       tint: app.shuffle ? DZ.accent : DZ.textSec) { app.setShuffle(!app.shuffle) }
                .symbolBounces(app.shuffle)
                .disabled(!allows("shuffle"))
                .accessibilityLabel(L("Shuffle"))
                .accessibilityValue(app.shuffle ? L("On") : L("Off"))
            iconButton("backward.fill", size: 16, tint: DZ.textPri) { app.prev() }
                .accessibilityLabel(L("Previous"))
            Button { app.togglePause() } label: {
                Image(systemName: isPlaying ? "pause.fill" : "play.fill")
                    .symbolReplaces()
                    .font(.inter(size: 18, weight: .bold))
                    .foregroundStyle(.white)
                    .frame(width: 40, height: 40)
                    .glassSurface(in: Circle(), tint: DZ.accent, interactive: true)
            }
            .buttonStyle(.plain)
            .accessibilityLabel(L("Play / Pause"))
            iconButton("forward.fill", size: 16, tint: DZ.textPri) { app.next() }
                .accessibilityLabel(L("Next"))
            iconButton(app.repeatMode == .one ? "repeat.1" : "repeat",
                       tint: app.repeatMode == .off ? DZ.textSec : DZ.accent) {
                app.cycleRepeat()
            }
            .accessibilityLabel(L("Repeat"))
            .accessibilityValue(repeatValueLabel)
            .disabled(!allows("repeat"))
        }
        .frame(width: 230, alignment: .leading)
    }

    // VoiceOver value for the repeat control's current mode.
    private var repeatValueLabel: String {
        switch app.repeatMode {
        case .off: return L("Off")
        case .all: return L("All")
        case .one: return L("One")
        }
    }

    // Casting chip: shown only while routed to a Connect device. Names the device
    // and offers a one-click "Play here" that returns playback to this computer
    // (the engine resumes locally). Kept truthful by the tick's connectedDevice
    // mirror, so it also appears/updates when another client changes the route.
    @ViewBuilder private var castingChip: some View {
        if app.isConnectedRemote {
            HStack(spacing: 8) {
                Image(systemName: "wave.3.right")
                    .font(.inter(size: 11)).foregroundStyle(DZ.accent)
                Text(Lf("Playing on %@", app.connectedDeviceName))
                    .font(.inter(size: 11, weight: .medium)).foregroundStyle(DZ.textPri)
                    .lineLimit(1)
                Button { app.disconnectDevice() } label: {
                    Text(L("Play here"))
                        .font(.inter(size: 11, weight: .semibold)).foregroundStyle(DZ.accent)
                }
                .buttonStyle(.plain)
                .help(L("Play here"))
                .accessibilityLabel(L("Play here"))
            }
            .padding(.horizontal, 10).padding(.vertical, 6)
            .glassSurface(in: Capsule())
        }
    }

    private var nowPlaying: some View {
        HStack(spacing: 10) {
            // The cover crossfades into the next track's.
            ZStack {
                Artwork(url: app.current?.artworkUrl ?? "", size: 40, radius: 5)
                    .id(app.current?.artworkUrl ?? "")
                    .transition(.opacity)
            }
            .animation(.easeInOut(duration: Motion.cover), value: app.current?.artworkUrl)
            VStack(spacing: 3) {
                HStack(spacing: 5) {
                    if app.current?.explicit == true { ExplicitBadge() }
                    Text(app.current?.name ?? L("Nothing playing"))
                        .font(.inter(size: 12, weight: .semibold)).foregroundStyle(DZ.textPri)
                        .lineLimit(1)
                    if let c = app.current, app.isOffline(c) { OfflineBadge() }
                    // The private session's mark.
                    if app.isPrivate {
                        Image(systemName: "eye.slash").font(.inter(size: 11)).foregroundStyle(DZ.textSec)
                            .help(L("Private session: nothing is recorded"))
                            .accessibilityLabel(L("Private session: nothing is recorded"))
                    }
                }
                // A playing station's own menu: play, favorite, share.
                .contextMenu {
                    if let c = app.current, c.isLive {
                        ItemMenu(kind: "livestream", id: c.id, name: c.station ?? c.name, artworkUrl: c.artworkUrl)
                    }
                }
                HStack(spacing: 6) {
                    Text(subtitleText)
                        .font(.inter(size: 11)).foregroundStyle(DZ.textSec).lineLimit(1)
                    if app.current != nil && !app.outputFormat.isEmpty {
                        FormatChip(label: app.outputFormat, chip: app.outputChip)
                    }
                    // 30-second preview fallback (see Core.isPreview / AppState).
                    if app.current != nil && app.isPreview {
                        Text(L("Preview"))
                            .font(.inter(size: 9, weight: .semibold))
                            .foregroundStyle(DZ.accentMag)
                            .padding(.horizontal, 5).padding(.vertical, 1)
                            .background(DZ.accentMag.opacity(0.15), in: Capsule())
                    }
                }
                scrubber
            }
        }
        .frame(maxWidth: 420)
        // Now-Playing quick actions: cache the current track for offline (premium-
        // gated like the download action) and jump to the Up-Next editor.
        .contextMenu {
            if let c = app.current, !app.playingEpisode {
                // What the item allows is the engine's: a station keeps nothing offline.
                if allows("offline") {
                    Button { app.downloadForOffline(c) } label: {
                        Label(L("Keep offline"), systemImage: Symbols.keepOffline)
                    }
                    .disabled(!app.isPremium)
                    .help(app.isPremium ? L("Keep offline") : L("Requires a paid Deezer plan"))
                }
                if let link = deezerLink(c.kind, c.id) {
                    ShareLink(item: link, subject: Text(c.isLive ? (c.station ?? c.name) : c.name)) {
                        Label(L("Share…"), systemImage: "square.and.arrow.up")
                    }
                }
            }
            Button { app.showQueue = true } label: {
                Label(L("Up next"), systemImage: "list.bullet")
            }
        }
    }

    /// The playing item's kind, and whether the engine allows it action.
    private var kind: String { app.current?.kind ?? "track" }
    private func allows(_ action: String) -> Bool { Core.allows(kind, action) }

    private var subtitleText: String {
        guard let c = app.current else { return "" }
        if c.isLive {
            // A station: its song's artist and the station's name.
            let station = c.station ?? ""
            if c.name == station { return "" }
            return c.artistLine.isEmpty ? station : "\(c.artistLine) — \(station)"
        }
        return c.albumName.isEmpty ? c.artistLine : "\(c.artistLine) — \(c.albumName)"
    }

    @ViewBuilder private var scrubber: some View {
        if !allows("seek") {
            // An item with no position (a station): LIVE where the scrubber would be; what the
            // engine refuses it (seek, shuffle, repeat, lyrics) shows disabled.
            Text(app.current?.reconnecting == true ? L("Reconnecting…") : L("LIVE"))
                .font(.inter(size: 9, weight: .bold))
                .foregroundStyle(DZ.accent)
                .padding(.horizontal, 6).padding(.vertical, 1)
                .background(DZ.accent.opacity(0.15), in: Capsule())
        } else {
            TimedScrubber(clock: app.clock)
        }
    }


    private var utilities: some View {
        HStack(spacing: 14) {
            // An episode's speed: a click steps 0.5× to 2×.
            if app.playingEpisode {
                Button { app.nextSpeed() } label: {
                    Text(app.speedText).font(.inter(.callout).monospacedDigit())
                }
                .buttonStyle(.plain)
                .foregroundStyle(DZ.textSec)
                .help("\(L("Episode speed")): \(app.speedText)")
            }
            // Like / unlike the now-playing track (one-shot; local toggle state).
            iconButton(app.isCurrentLiked ? "heart.fill" : "heart",
                       tint: app.isCurrentLiked ? DZ.accent : DZ.textSec) {
                app.toggleLikeCurrent()
            }
            .symbolBounces(app.isCurrentLiked)
            .disabled(app.current.map { !app.hasHeart($0) } ?? true || app.playingEpisode)
            .help(app.isCurrentLiked ? L("Unlike") : L("Like"))
            .accessibilityLabel(L("Like"))
            .accessibilityValue(app.isCurrentLiked ? L("On") : L("Off"))
            // Lyrics for the now-playing track.
            iconButton("quote.bubble", tint: app.showLyrics ? DZ.accent : DZ.textSec) {
                app.showLyrics = true
            }
            .disabled(app.current == nil || !allows("lyrics"))
            .help(L("Lyrics"))
            .accessibilityLabel(L("Lyrics"))
            // Jump to the now-playing track's artist.
            iconButton("music.mic", tint: DZ.textSec) {
                app.openArtistForCurrent()
            }
            .disabled(app.current?.artists.first == nil)
            .help(L("Go to artist"))
            .accessibilityLabel(L("Go to artist"))
            // Purple Disc Connect: pick a device to play on (Spotify-Connect style).
            iconButton("rectangle.connected.to.line.below",
                       tint: app.isConnectedRemote ? DZ.accent : DZ.textSec) {
                app.showDevicePicker = true
                app.discoverDevices()
            }
            .help(app.isConnectedRemote ? L("Connected — choose a device") : L("Connect to a device"))
            .accessibilityLabel(app.isConnectedRemote ? L("Connected — choose a device") : L("Connect to a device"))
            // Open the Up-Next editor (editable play queue).
            iconButton("list.bullet", tint: app.showQueue ? DZ.accent : DZ.textSec) {
                app.showQueue = true
            }
            .help(L("Up next"))
            .accessibilityLabel(L("Up next"))
            HStack(spacing: 6) {
                // A double click on the speaker goes back to 100% (the curve is cubic: 80% is already -6 dB).
                Image(systemName: "speaker.fill").font(.inter(size: 11)).foregroundStyle(DZ.textSec)
                    .onTapGesture(count: 2) { app.setVolume(1) }
                Slider(value: Binding(get: { app.volume }, set: { app.setVolume($0) }), in: 0...1) { editing in
                    volumeDragging = editing
                }
                    .frame(width: 84).tint(DZ.accent)
                    .accessibilityLabel(L("Volume"))
                    // The percent while dragged.
                    .overlay(alignment: .top) {
                        if volumeDragging {
                            Text(app.volume, format: .percent.precision(.fractionLength(0)))
                                .font(.inter(size: 10)).monospacedDigit().foregroundStyle(DZ.textSec)
                                .offset(y: -14)
                        }
                    }
            }
        }
        .frame(width: 316, alignment: .trailing)
    }

    private func iconButton(_ symbol: String, size: CGFloat = 15,
                            tint: Color, _ action: @escaping () -> Void) -> some View {
        Button(action: action) {
            Image(systemName: symbol).font(.inter(size: size)).foregroundStyle(tint)
                .symbolReplaces()
        }
        .buttonStyle(.plain)
    }
}

/// The stream's codec as a chip ("MP3", "FLAC"), so it never takes the subtitle's room; a click
/// opens a menu with the rest, read from the engine as it opens: the format as it plays, what its
/// decoder found, LIVE or a preview, and the quality setting.
struct FormatChip: View {
    let label: String
    let chip: String // the engine's chip text
    @State private var details: FormatDetails?

    var body: some View {
        Menu {
            Text(details?.label.isEmpty == false ? details!.label : label)
            if let d = details {
                let facts = d.facts(preview: L("Preview"))
                if !facts.isEmpty { Text(facts) }
                if !d.setting.isEmpty { Text("\(L("Audio quality")): \(d.setting)") }
            }
        } label: {
            Text(chip)
                .help("\(L("Audio quality")): \(label)")
                .font(.inter(size: 9, weight: .semibold))
                .foregroundStyle(DZ.accent)
                .padding(.horizontal, 5).padding(.vertical, 1)
                .background(DZ.accent.opacity(0.15), in: Capsule())
        }
        .menuStyle(.borderlessButton)
        .menuIndicator(.hidden)
        .fixedSize()
        .help("\(L("Audio quality")): \(label)")
        .onAppear { details = Core.formatDetails }
        .onChanged(of: label) { _, _ in details = Core.formatDetails }
    }
}

/// The bar's times and scrubber: the one part of it that follows the position.
private struct TimedScrubber: View {
    @EnvironmentObject var app: AppState
    @ObservedObject var clock: PlaybackClock
    @State private var scrubbing = false
    @State private var scrub = 0.0

    private var progress: Double {
        app.durationMs > 0 ? min(1, Double(clock.positionMs) / Double(app.durationMs)) : 0
    }

    var body: some View {
        HStack(spacing: 6) {
            Text(Track.timeText(scrubbing ? Int64(scrub * Double(app.durationMs)) : clock.positionMs))
                .font(.inter(size: 9)).foregroundStyle(DZ.textSec)
            Slider(value: Binding(
                get: { scrubbing ? scrub : progress },
                set: { scrub = $0 }),
                in: 0...1,
                onEditingChanged: { editing in
                    // A press without a move seeks where the knob was, not to a drag before.
                    if editing { scrub = progress }
                    scrubbing = editing
                    if !editing { app.seek(toFraction: scrub) }
                })
            .controlSize(.mini)
            .accessibilityLabel(L("Position"))
            .tint(DZ.accent)
            .disabled(app.current == nil)
            Text(Track.timeText(app.durationMs))
                .font(.inter(size: 9)).foregroundStyle(DZ.textSec)
        }
    }
}
