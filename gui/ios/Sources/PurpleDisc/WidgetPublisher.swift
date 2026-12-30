import UIKit

/// Keeps the home-screen widget's file (WidgetStore) and asks WidgetKit to draw it again, only
/// when the track, playing or paused, the heart, shuffle or repeat changed. The widget has no timeline of its
/// own (policy .never) and shows nothing that moves, so between changes nothing runs.
@MainActor
enum WidgetPublisher {
    private static var last: WidgetShown?
    // The largest edge a widget shows the cover at (systemMedium's height at 3x).
    private static let coverEdge: CGFloat = 480

    /// Called with what the lock screen shows; cheap when nothing the widget shows changed.
    static func publish(track: Track?, playing: Bool, artwork: UIImage?, signedIn: Bool) {
        let liked: Bool? = track.flatMap { t in
            LibraryStore.shared.heartKey(t) == nil || t.isEpisode ? nil : LibraryStore.shared.isLiked(t)
        }
        let player = PlayerController.shared
        let before = last ?? WidgetStore.read()
        guard let track else {
            // Stopped with nothing loaded: the last track stays, paused.
            var kept = before ?? WidgetShown(signedIn: signedIn)
            kept.signedIn = signedIn
            kept.playing = false
            send(kept, before: before)
            return
        }
        // A cover still loading is its own key, so its arrival draws once more and a cover that
        // never comes draws nothing again.
        let key = track.artworkUrl.isEmpty ? "track:\(track.id)" : (artwork == nil ? "pending:" : "") + track.artworkUrl
        if var same = before, same.coverKey == key, same.title == track.name, same.artist == track.artistLine {
            same.signedIn = signedIn
            same.playing = playing
            same.liked = liked
            same.shuffle = player.isShuffle
            same.repeatMode = player.repeatMode.rawValue
            send(same, before: before)
            return
        }
        // A new track: its cover once, at widget size, and its wash for both surfaces. The
        // artwork may come a moment after the track; the next call then carries it.
        var shown = WidgetShown(signedIn: signedIn, title: track.name, artist: track.artistLine, coverKey: key,
                                playing: playing, liked: liked)
        shown.shuffle = player.isShuffle
        shown.repeatMode = player.repeatMode.rawValue
        shown.canBan = !track.isEpisode && !track.isLive
        shown.canRadio = shown.canBan
        last = shown
        let url = track.artworkUrl
        let jpeg = artwork.flatMap { scaled($0)?.jpegData(compressionQuality: 0.9) }
        Task {
            var s = shown
            if !url.isEmpty, artwork != nil {
                s.washDark = await wash(url, WidgetPalette.surfaceDark, WidgetPalette.textDark)
                s.washLight = await wash(url, WidgetPalette.surfaceLight, WidgetPalette.textLight)
            }
            WidgetStore.writeCover(jpeg)
            guard last?.coverKey == s.coverKey, last?.title == s.title else { return } // a newer track came
            last = s
            WidgetStore.write(s)
            WidgetStore.reload()
        }
    }

    /// The same from the player's present state (a heart changed).
    static func refresh() {
        let p = PlayerController.shared
        publish(track: p.current, playing: p.isPlaying, artwork: p.artwork, signedIn: SessionStore.shared.phase == .ready)
    }

    /// Signed out: the kept track goes with the account.
    static func signedOut() {
        last = nil
        WidgetStore.clear()
        WidgetStore.write(WidgetShown(signedIn: false))
        WidgetStore.reload()
    }

    private static func send(_ now: WidgetShown, before: WidgetShown?) {
        guard now != before else { return }
        last = now
        WidgetStore.write(now)
        WidgetStore.reload()
    }

    private static func scaled(_ image: UIImage) -> UIImage? {
        let side = min(image.size.width * image.scale, image.size.height * image.scale)
        guard side > coverEdge else { return image }
        let format = UIGraphicsImageRendererFormat.default()
        format.scale = 1
        let size = CGSize(width: coverEdge, height: coverEdge)
        return UIGraphicsImageRenderer(size: size, format: format).image { _ in image.draw(in: CGRect(origin: .zero, size: size)) }
    }

    private static func wash(_ url: String, _ surface: UInt32, _ text: UInt32) async -> UInt32 {
        guard let w = await Engine.coverWash(url, surface: WidgetPalette.hex(surface), text: WidgetPalette.hex(text)) else { return 0 }
        return (UInt32(max(0, min(1, w.alpha)) * 255) << 24) | (w.rgb & 0xFFFFFF)
    }
}

/// What the widget's buttons do, in the app's process (WidgetShared's intents). A cold start
/// signs in with the saved session and picks up the saved queue before the button acts.
@MainActor
enum WidgetActions {
    private static func ready() async -> Bool {
        let session = SessionStore.shared
        if session.phase == .launching { await session.bootstrap() }
        return session.phase == .ready
    }

    static func playPause() async {
        guard await ready() else { return }
        let player = PlayerController.shared
        if player.hasNowPlaying {
            player.togglePlayPause()
        } else {
            // Nothing saved to go on with: Flow, as the widget says.
            player.playFetched { (try? await Engine.flow()) ?? [] }
        }
    }

    static func step(next: Bool) async {
        guard await ready(), PlayerController.shared.hasNowPlaying else { return }
        if next { PlayerController.shared.next() } else { PlayerController.shared.previous() }
    }

    static func like() async {
        guard await ready(), let t = PlayerController.shared.current else { return }
        LibraryStore.shared.toggleFavorite(t)
    }

    static func shuffle() async {
        guard await ready(), PlayerController.shared.hasNowPlaying else { return }
        PlayerController.shared.toggleShuffle()
    }

    static func cycleRepeat() async {
        guard await ready(), PlayerController.shared.hasNowPlaying else { return }
        PlayerController.shared.cycleRepeat()
    }

    static func ban() async {
        guard await ready(), let t = PlayerController.shared.current, !t.isEpisode, !t.isLive else { return }
        LibraryStore.ban(t.id)
    }

    static func radio() async {
        guard await ready(), let t = PlayerController.shared.current, !t.isEpisode, !t.isLive else { return }
        PlayerController.shared.startRadio(seededBy: t)
    }
}
