import SwiftUI
import AVFoundation

@main
struct PurpleDiscApp: App {
    @Environment(\.scenePhase) private var scenePhase

    init() {
        configureAudioSession()
        // The ListenBrainz session from the Keychain, before any sign-in; the network as the
        // platform reports it while Smart downloads is on.
        Engine.setScrobbleSession(KeychainStore.load(key: "scrobble") ?? "")
        NetworkWatch.shared.follow()
    }

    var body: some Scene {
        WindowGroup {
            // Inter, the UI font (assets/fonts/InterVariable.ttf, listed in UIAppFonts; SIL OFL 1.1).
            RootView()
                .font(.custom("Inter PD", size: 17, relativeTo: .body))
        }
        // In the background, where a phone mostly plays, the engine runs its goroutines on one
        // thread (Engine.setBackground); in front again, on all.
        .onChange(of: scenePhase) { _, phase in
            Engine.setBackground(phase == .background)
        }
    }

    /// `.playback` category so audio keeps going in the background / with the
    /// screen locked, and so the Control Center / lock screen transport (wired
    /// via SystemPlayer, or MPRemoteCommandCenter before iOS 27) works. Paired with
    /// `UIBackgroundModes: [audio]` in Info.plist. The session is only
    /// *activated* when playback actually starts (PlayerController) — a
    /// non-mixable session activated here would pause other apps' audio the
    /// moment the app launches.
    private func configureAudioSession() {
        let session = AVAudioSession.sharedInstance()
        do {
            try session.setCategory(.playback, mode: .default, options: [])
        } catch {
            print("AVAudioSession setup failed: \(error)")
        }
    }
}
