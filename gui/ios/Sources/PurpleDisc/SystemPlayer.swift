import AppIntents
import Foundation
import NowPlaying
import Observation

/// The player on the lock screen, in Control Center and on connected accessories from iOS 27 on:
/// the system observes it and shows what changed. Before iOS 27 PlayerController fills
/// MPNowPlayingInfoCenter; the system takes only one of the two.
@available(iOS 27.0, *)
@Observable @MainActor
final class SystemPlayer: MediaSessionRepresentable {
    struct Shown: Equatable {
        let track: Track
        let durationMs: Int64
        let state: PlayerState
        let rate: Double // an episode's speed
        let shuffle: Bool
        let repeatMode: RepeatMode
        let canGoNext: Bool
        let liked: Bool? // nil: the item has no heart
        var positionMs: Int64
        var at = Date()

        /// The position the system shows at a later time, run on from this one.
        func positionMs(at time: Date) -> Int64 {
            state == .playing ? positionMs + Int64(time.timeIntervalSince(at) * 1000 * rate) : positionMs
        }
    }

    let id = "player"
    private var shown: Shown?
    @ObservationIgnored private var session: MediaSession<SystemPlayer>?
    @ObservationIgnored private var asking = false
    @ObservationIgnored private unowned let player: PlayerController

    init(player: PlayerController) { self.player = player }

    /// Shows an item, nil for none. A tick that only moved the position as expected changes nothing.
    func show(_ new: Shown?) {
        guard let new else {
            if shown != nil { shown = nil }
            session = nil
            return
        }
        if let old = shown, abs(new.positionMs - old.positionMs(at: new.at)) < 1500 {
            var same = new
            (same.positionMs, same.at) = (old.positionMs, old.at)
            if same == old { return }
        }
        shown = new
        let own = session ?? MediaSession(self)
        session = own
        // Refused while the audio session is inactive (a queue restored at launch): asked again at
        // the next change, which the play is.
        guard !own.isApplicationPrimary, !asking else { return }
        asking = true
        Task {
            try? await own.requestToBecomeApplicationPrimary()
            asking = false
        }
    }

    // MARK: - MediaSessionRepresentable

    var content: (any MediaContentRepresentable)? {
        guard let shown else { return nil }
        let t = shown.track
        let duration: MediaDuration? = shown.durationMs > 0 ? .finite(Double(shown.durationMs) / 1000) : nil
        if t.isLive {
            // What the station plays now, when it says so.
            let station = t.station.isEmpty ? t.name : t.station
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
        song.appEntityIdentifiers = [EntityIdentifier(for: SongEntity.self, identifier: t.id)] // "like this song"
        return song
    }

    var playbackSnapshot: MediaPlaybackSnapshot? {
        guard let shown else { return nil }
        let state: MediaPlaybackSnapshot.PlaybackState
        switch shown.state {
        case .playing: state = .playing(rate: Float(shown.rate))
        case .loading: state = .buffering
        case .paused, .stopped: state = .paused // a stopped queue goes on with Play
        case .errored: state = .stopped
        }
        return MediaPlaybackSnapshot(state: state, elapsedTime: Double(shown.positionMs) / 1000, timestamp: shown.at)
    }

    /// What the engine refuses for the item (a station: seek, shuffle, repeat) is not offered.
    var commands: [MediaCommand] {
        guard let shown else { return [] }
        let t = shown.track
        var list: [MediaCommand] = [
            .play { [player] in player.resume() },
            .pause { [player] in player.pause() },
            .togglePlayPause { [player] in player.togglePlayPause() },
            .next { [player] in player.next() }.enabled(shown.canGoNext),
            .previous { [player] in player.previous() },
        ]
        if Engine.allows(t.kind, "seek") {
            list.append(.seekToPosition { [player] time in player.seek(to: Int64(time * 1000)) })
        }
        if t.isEpisode {
            list.append(.skipBackward(preferredIntervals: [15]) { [player] by in player.skip(by: -by) })
            list.append(.skipForward(preferredIntervals: [30]) { [player] by in player.skip(by: by) })
            list.append(.changePlaybackRate(supported: Engine.choices("speed").map { Float($0) }) { rate in
                Engine.playbackSpeed = Double(rate)
            })
        }
        if Engine.allows(t.kind, "shuffle") {
            list.append(.changeShuffleMode(current: shown.shuffle ? .items : .off, supported: [.off, .items]) { [player] mode in
                player.setShuffle(mode != .off)
            })
        }
        if Engine.allows(t.kind, "repeat") {
            list.append(.changeRepeatMode(current: shown.repeatMode.system) { [player] mode in
                player.setRepeatMode(RepeatMode(system: mode))
            })
        }
        if let liked = shown.liked {
            list.append(.feedback(title: String(localized: "Like"), status: liked ? .positive : .neutral) { status in
                if status == .negative { LibraryStore.ban(t.id); return }
                if (status == .positive) != LibraryStore.shared.isLiked(t) { LibraryStore.shared.toggleFavorite(t) }
            })
        }
        return list
    }

    /// The cover at the size the system asks for, through the engine (its pictures cache, its offline rule).
    private static func cover(_ url: String) -> Artwork? {
        guard !url.isEmpty else { return nil }
        return Artwork(id: url) { size in
            guard let data = await Engine.fetch(CoverSize.sized(url, px: max(size.width, size.height, 250))) else {
                throw URLError(.cannotLoadFromNetwork)
            }
            return try ArtworkRepresentation(data: data)
        }
    }
}

@available(iOS 27.0, *)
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
