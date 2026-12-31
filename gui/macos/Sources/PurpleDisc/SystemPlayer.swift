import Foundation
import NowPlaying
import Observation

/// The player in Control Center, on the media keys and on connected accessories from macOS 27 on:
/// the system observes it and shows what changed. Before macOS 27 NowPlayingController fills
/// MPNowPlayingInfoCenter; the system takes only one of the two.
@available(macOS 27.0, *)
@Observable @MainActor
final class SystemPlayer: MediaSessionRepresentable {
    private struct Shown: Equatable {
        var track: Track
        var durationMs: Int64
        var state: PlayerState
        var positionMs: Int64
        var at = Date()
        var modes: Modes
    }

    /// What the commands show beside the item.
    private struct Modes: Equatable {
        var shuffle: Bool
        var repeatMode: RepeatMode
        var speed: Double // an episode's
        var liked: Bool?  // nil: the item has no heart
    }

    let id = "player"
    private var shown: Shown?
    @ObservationIgnored private var session: MediaSession<SystemPlayer>?
    @ObservationIgnored private var asking = false
    @ObservationIgnored private weak var app: AppState?

    init(app: AppState) { self.app = app }

    /// Shows an item, nil for none.
    func show(_ track: Track?, state: PlayerState, positionMs: Int64, durationMs: Int64) {
        guard let track else {
            if shown != nil { shown = nil }
            session = nil
            return
        }
        shown = Shown(track: track, durationMs: max(0, durationMs), state: state, positionMs: max(0, positionMs), modes: modes(track))
        let own = session ?? MediaSession(self)
        session = own
        guard !own.isApplicationPrimary, !asking else { return }
        asking = true
        Task {
            try? await own.requestToBecomeApplicationPrimary()
            asking = false
        }
    }

    /// The state or the position jumped; between two calls the system runs the time on itself.
    func update(state: PlayerState, positionMs: Int64, durationMs: Int64) {
        guard let s = shown else { return }
        show(s.track, state: state, positionMs: positionMs, durationMs: durationMs > 0 ? durationMs : s.durationMs)
    }

    /// Shuffle, repeat or the heart may have changed.
    func followModes() {
        guard let s = shown else { return }
        let now = modes(s.track)
        if now != s.modes { shown?.modes = now }
    }

    private func modes(_ track: Track) -> Modes {
        Modes(shuffle: app?.shuffle ?? false, repeatMode: app?.repeatMode ?? .off,
              speed: track.isEpisode ? Core.playbackSpeed : 1,
              liked: app.flatMap { $0.hasHeart(track) ? $0.isLiked(track) : nil })
    }

    // MARK: MediaSessionRepresentable

    var content: (any MediaContentRepresentable)? {
        guard let shown else { return nil }
        let t = shown.track
        let duration: MediaDuration? = shown.durationMs > 0 ? .finite(Double(shown.durationMs) / 1000) : nil
        if t.isLive {
            // What the station plays now, when it says so.
            let station = t.station ?? t.name
            let program = t.name == station ? "" : [t.artistLine, t.name].filter { !$0.isEmpty }.joined(separator: " – ")
            return RadioContent(id: t.id, stationName: station, programName: program.isEmpty ? nil : program,
                                artwork: Self.cover(t.artworkUrl))
        }
        if t.isEpisode {
            return PodcastContent(id: t.id, episodeTitle: t.name, showName: t.albumName, releaseDate: nil,
                                  type: .audio, duration: duration, artwork: Self.cover(t.artworkUrl))
        }
        var song = MusicContent(id: t.id, songTitle: t.name, artistName: t.artistLine, albumName: t.albumName,
                                type: .audio, duration: duration, artwork: Self.cover(t.artworkUrl))
        song.isExplicit = t.explicit
        return song
    }

    var playbackSnapshot: MediaPlaybackSnapshot? {
        guard let shown else { return nil }
        let state: MediaPlaybackSnapshot.PlaybackState
        switch shown.state {
        case .playing: state = .playing(rate: Float(shown.modes.speed))
        case .loading: state = .buffering
        case .paused, .stopped: state = .paused // a stopped queue goes on with Play
        case .errored: state = .stopped
        }
        return MediaPlaybackSnapshot(state: state, elapsedTime: Double(shown.positionMs) / 1000, timestamp: shown.at)
    }

    /// What the engine refuses for the item (a station: seek, shuffle, repeat) is not offered.
    var commands: [MediaCommand] {
        guard let shown, let app else { return [] }
        let t = shown.track
        var list: [MediaCommand] = [
            .play { [weak app] in if let app, app.state != .playing { app.togglePause() } },
            .pause { [weak app] in if let app, app.state == .playing { app.togglePause() } },
            .togglePlayPause { [weak app] in app?.togglePause() },
            .next { [weak app] in app?.next() },
            .previous { [weak app] in app?.prev() },
        ]
        if Core.allows(t.kind, "seek") {
            list.append(.seekToPosition { [weak app] time in app?.seek(toMs: Int64(time * 1000)) })
        }
        if t.isEpisode {
            list.append(.skipBackward(preferredIntervals: [15]) { [weak app] by in app?.skip(by: -by) })
            list.append(.skipForward(preferredIntervals: [30]) { [weak app] by in app?.skip(by: by) })
            list.append(.changePlaybackRate(supported: Core.choices("speed").map { Float($0) }) { [weak app] rate in
                app?.setSpeed(Double(rate))
            })
        }
        if Core.allows(t.kind, "shuffle") {
            list.append(.changeShuffleMode(current: shown.modes.shuffle ? .items : .off, supported: [.off, .items]) { [weak app] mode in
                app?.setShuffle(mode != .off)
            })
        }
        if Core.allows(t.kind, "repeat") {
            list.append(.changeRepeatMode(current: shown.modes.repeatMode.system) { [weak app] mode in
                app?.setRepeat(RepeatMode(system: mode))
            })
        }
        if let liked = shown.modes.liked {
            list.append(.feedback(title: L("Like"), status: liked ? .positive : .neutral) { [weak app] status in
                guard let app else { return }
                if status == .negative { app.ban("track", t.id); return }
                if (status == .positive) != app.isLiked(t) { app.toggleLike(t) }
            })
        }
        return list
    }

    /// The cover at the size the system asks for, through the engine (its pictures cache, its offline rule).
    private static func cover(_ url: String) -> NowPlaying.Artwork? {
        guard !url.isEmpty else { return nil }
        return NowPlaying.Artwork(id: url) { size in
            let sized = CoverSize.sized(url, px: max(size.width, size.height, 250))
            guard let data = await Task.detached(operation: { Core.fetch(sized) }).value else {
                throw URLError(.cannotLoadFromNetwork)
            }
            return try ArtworkRepresentation(data: data)
        }
    }
}

@available(macOS 27.0, *)
private extension RepeatMode {
    var system: MediaCommand.RepeatMode {
        switch self {
        case .off: return .off
        case .all: return .all
        case .one: return .one
        }
    }

    init(system mode: MediaCommand.RepeatMode) {
        switch mode {
        case .all: self = .all
        case .one: self = .one
        default: self = .off
        }
    }
}
