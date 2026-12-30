import SwiftUI

/// Compact now-playing bar. In `accessory` mode it renders inside the iOS 26
/// `tabViewBottomAccessory` (the system supplies the Liquid-Glass container that
/// docks above the tab bar); otherwise it draws its own glass pill for the
/// pre-iOS-26 `safeAreaInset` fallback. Tapping it (handled by the parent) opens
/// the full Now Playing sheet.
struct MiniPlayerView: View {
    @EnvironmentObject private var player: PlayerController
    var accessory = false
    // Where Now Playing zooms from (iOS 18 on).
    var zoom: Namespace.ID?
    let onOpen: () -> Void

    var body: some View {
        if accessory {
            row
                .padding(.horizontal, 12)
                .frame(maxWidth: .infinity)
                .contentShape(Rectangle())
        } else {
            row
                .padding(.leading, 8)
                .padding(.trailing, 10)
                .padding(.vertical, 6)
                .frame(minHeight: Palette.miniPlayerHeight) // taller with large text
                .glassPill()
                .overlay(alignment: .bottom) { progressBar }
        }
    }

    @ViewBuilder private var row: some View {
        if player.showElsewhere, let away = player.elsewhere {
            elsewhereRow(away).coverWash(away.track?.artworkUrl ?? "")
        } else {
            rowContent.coverWash(player.current?.artworkUrl ?? "")
        }
    }

    /// Another player of the account plays: what it plays, and Play here to take it over.
    private func elsewhereRow(_ away: Elsewhere) -> some View {
        HStack(spacing: 12) {
            RemoteArtwork(url: away.track?.artworkUrl ?? "", cornerRadius: 8)
                .frame(width: 40, height: 40)
            VStack(alignment: .leading, spacing: 1) {
                if let t = away.track {
                    Text(t.name).font(.inter(.subheadline).weight(.semibold)).lineLimit(1)
                }
                Label {
                    Text(away.track.map { $0.artistLine.isEmpty ? String(localized: "Playing in another player") : $0.artistLine }
                         ?? String(localized: "Playing in another player"))
                } icon: { Image(systemName: "hifispeaker.fill").foregroundStyle(Palette.accent) }
                    .font(.inter(.caption))
                    .foregroundStyle(.secondary)
                    .lineLimit(1)
            }
            .frame(maxWidth: .infinity, alignment: .leading)
            .accessibilityElement(children: .combine)
            if let t = away.track {
                Button { player.takeOver(t) } label: {
                    Image(systemName: "play.fill").font(.inter(size: 18))
                        .frame(width: 44, height: 44)
                        .contentShape(Rectangle())
                }
                .buttonStyle(.plain)
                .accessibilityLabel("Play here")
            }
        }
    }

    private var rowContent: some View {
        HStack(spacing: 12) {
            Button(action: onOpen) {
                HStack(spacing: 12) {
                    RemoteArtwork(url: player.current?.artworkUrl ?? "", cornerRadius: 8)
                        .frame(width: 40, height: 40)
                        .zoomSource(zoom)

                    VStack(alignment: .leading, spacing: 1) {
                        Text(player.current?.name ?? "")
                            .font(.inter(.subheadline).weight(.semibold))
                            .lineLimit(1)
                        Text(player.current?.secondLine ?? "")
                            .font(.inter(.caption))
                            .foregroundStyle(.secondary)
                            .lineLimit(1)
                    }
                }
                .frame(maxWidth: .infinity, alignment: .leading)
                .contentShape(Rectangle())
            }
            .buttonStyle(.plain)
            .accessibilityLabel("Now playing")
            .accessibilityValue(nowPlayingAccessibilityValue)

            // The private session's mark.
            if player.isPrivate {
                Image(systemName: "eye.slash")
                    .foregroundStyle(.secondary)
                    .accessibilityLabel("Private session: nothing is recorded")
                    .help("Private session: nothing is recorded")
            }

            Button {
                player.togglePlayPause()
            } label: {
                Group {
                    if player.state == .loading {
                        ProgressView()
                    } else {
                        Image(systemName: player.isPlaying ? "pause.fill" : "play.fill")
                            .font(.inter(size: 18))
                    }
                }
                .frame(width: 44, height: 44)
                .contentShape(Rectangle())
            }
            .buttonStyle(.plain)
            .disabled(player.state == .loading)
            .accessibilityLabel(playPauseAccessibilityLabel)

            Button {
                player.next()
            } label: {
                Image(systemName: "forward.fill")
                    .font(.inter(size: 16))
                    .frame(width: 44, height: 44)
                    .contentShape(Rectangle())
            }
            .buttonStyle(.plain)
            .disabled(!player.canGoNext)
            .accessibilityLabel("Next")
        }
    }

    private var progressBar: some View {
        MiniProgress(clock: player.clock, durationMs: player.durationMs)
            .frame(height: 2)
            .padding(.horizontal, 14)
            .padding(.bottom, 3)
    }

    private var nowPlayingAccessibilityValue: String {
        [player.current?.name, player.current?.artistLine]
            .compactMap { $0 }
            .filter { !$0.isEmpty }
            .joined(separator: ", ")
    }

    private var playPauseAccessibilityLabel: String {
        if player.state == .loading { return String(localized: "Loading") }
        return player.isPlaying ? String(localized: "Pause") : String(localized: "Play")
    }
}

/// The mini player's progress line: the one part of it that follows the position.
private struct MiniProgress: View {
    @ObservedObject var clock: PlaybackClock
    let durationMs: Int64

    var body: some View {
        GeometryReader { geo in
            Capsule()
                .fill(Palette.accent)
                .frame(width: geo.size.width * fraction, height: 2)
        }
    }

    private var fraction: CGFloat {
        guard durationMs > 0 else { return 0 }
        return CGFloat(min(max(Double(clock.positionMs) / Double(durationMs), 0), 1))
    }
}
