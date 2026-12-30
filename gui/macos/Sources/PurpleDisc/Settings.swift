import SwiftUI
import AppKit

// AppSettings is the small, JSON-persisted preferences blob of this app, in
// ~/.config/purpledisc/settings.json (the session is the engine's).
// Quality, gapless and crossfade are the engine's (playback.json, shared with the terminal app).
struct AppSettings: Codable {
    // Keep playing in background: closing the window hides to the tray instead
    // of quitting.
    var closeToTray: Bool = true

    enum CodingKeys: String, CodingKey { case closeToTray }

    init() {}

    // Tolerant decode so older settings.json files (with keys now the engine's) load.
    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        closeToTray = try c.decodeIfPresent(Bool.self, forKey: .closeToTray) ?? true
    }

    static var configDir: URL {
        FileManager.default.homeDirectoryForCurrentUser
            .appendingPathComponent(".config/purpledisc", isDirectory: true)
    }
    static var fileURL: URL { configDir.appendingPathComponent("settings.json") }

    static func load() -> AppSettings {
        guard let data = try? Data(contentsOf: fileURL),
              let s = try? JSONDecoder().decode(AppSettings.self, from: data) else {
            return AppSettings()
        }
        return s
    }

    func save() {
        try? FileManager.default.createDirectory(
            at: Self.configDir, withIntermediateDirectories: true)
        let enc = JSONEncoder()
        enc.outputFormatting = [.prettyPrinted, .sortedKeys]
        try? enc.encode(self).write(to: Self.fileURL, options: .atomic) // the file may fail; the encode cannot
    }
}

// SettingsView — a compact Liquid Glass sheet for audio quality and background
// behavior. Reachable from the sidebar account row.
struct SettingsView: View {
    @EnvironmentObject var app: AppState

    // Phone Remote state (engine-owned, not persisted to settings.json).
    @State private var lyricsOther = Core.lyricsOther
    @State private var autoplay = Core.autoplay
    @State private var webRemoteEnabled = false
    @State private var webRemoteCode = ""
    @State private var webRemoteURL = ""
    @State private var webRemoteQRImage: NSImage? = nil
    @State private var requirePairing = false
    @State private var pairingHost: (text: String, forget: String)?

    // Remote control (control API) state — read from DZControlConfigJSON on
    // appear, applied via DZSetControlConfig only on explicit user changes
    // (applying restarts the server, so it must never fire programmatically).
    // controlAddr preserves a custom address configured elsewhere (TUI/config);
    // it is only recomputed when the user actually flips the LAN toggle.
    @State private var controlEnabled = false
    @State private var controlLAN = false
    @State private var controlAddr = ""
    @State private var controlToken = ""

    // Download folder — engine-owned (single source of truth in config, not in
    // settings.json). Loaded from Core.downloadDir() on appear; changed via the
    // Choose… panel below. Empty means the engine's default folder.
    @State private var downloadFolder = ""

    // Free-tier ads / play-reporting opt-out — engine-owned, shown only for a
    // Deezer Free account (premium plans have no ads). Loaded on appear.
    @State private var adsDisabled = false

    // On-disk raw-stream cache budget in MB (engine-owned, media.json; 0 = off).
    // Loaded on appear; a change applies at the next launch (the cache is
    // attached to the player once at startup).
    @State private var mediaCacheMB = 0
    private let mediaCachePresets = [128, 256, 512, 1024, 2048]

    // What follows a track played from search (engine-owned, playback.json):
    // 0 the next results, 1 nothing, 2 the track's song radio. Loaded on appear.
    @State private var afterSearch = "results"

    // Smart downloads: how many newest liked tracks are kept offline (engine-owned, playback.json).
    @State private var smartCount = Core.smartDownloads

    // The sleep timer as the engine runs it: the choice it shows as (its countdown is SleepNote's).
    @State private var sleepChoice = Core.sleepChoice
    // The values each setting offers (the engine's), read once when the sheet opens.
    @State private var crossfadeChoices: [Int] = []
    @State private var smartChoices: [Int] = []
    @State private var sleepChoices: [Int] = []

    // Equalizer state (engine-owned, persisted in ~/.config/purpledisc/eq.json).
    // Re-read on appear: another client (TUI, phone remote) may have changed it.
    // Band frequencies and preset names come from the engine so they're never
    // hardcoded twice; the defaults below only render until the first load.
    @State private var eqEnabled = false
    @State private var eqMono = false
    @State private var eqPreset = "flat"
    @State private var eqGains = [Double](repeating: 0, count: 10)
    @State private var eqPreamp = 0.0
    @State private var eqBands = [Double](repeating: 0, count: 10) // from the engine
    @State private var eqPresets = ["flat"]
    // Coalesces continuous Slider drags into at most one in-flight engine call
    // (same shape as AppState.flushVolume). No client-side saving: the engine
    // debounces disk persistence itself.
    @State private var pendingEQ: (@Sendable () -> Void)? = nil
    @State private var eqSendInFlight = false
    @State private var confirmSignOut = false

    var body: some View {
        VStack(alignment: .leading, spacing: 0) {
            HStack(spacing: 10) {
                Image(systemName: "gearshape.fill")
                    .font(.inter(size: 22)).foregroundStyle(DZ.accent)
                Text(L("Settings"))
                    .font(.inter(size: 22, weight: .bold)).foregroundStyle(DZ.textPri)
                Spacer()
            }
            .padding(.bottom, 18)

            ScrollView {
              VStack(alignment: .leading, spacing: 0) {
            // Audio quality
            settingsCard {
                VStack(alignment: .leading, spacing: 10) {
                    Label(L("Audio quality"), systemImage: "waveform")
                        .font(.inter(size: 13, weight: .semibold)).foregroundStyle(DZ.textPri)
                    Picker("", selection: Binding(
                        get: { app.quality },
                        set: { app.setQuality($0) })) {
                        Text(L("Normal · MP3 128")).tag(0)
                        Text(L("High · MP3 320")).tag(1)
                        Text(L("HiFi · FLAC lossless")).tag(2)
                    }
                    .pickerStyle(.segmented)
                    .labelsHidden()
                    Text(L("Applied immediately and on next launch."))
                        .font(.inter(.caption)).foregroundStyle(DZ.textSec)
                    if let note = app.qualityEntitlementNote {
                        Label(note, systemImage: "exclamationmark.triangle.fill")
                            .font(.inter(.caption)).foregroundStyle(DZ.accentMag)
                    }
                }
            }

            if app.profiles.count > 1 {
                settingsCard {
                    HStack {
                        Label(L("Who's listening?"), systemImage: "person.2")
                            .font(.inter(size: 13, weight: .semibold)).foregroundStyle(DZ.textPri)
                        Spacer()
                        Picker("", selection: Binding(
                            get: { app.profiles.first(where: { $0.current })?.userId ?? "" },
                            set: { app.switchProfile($0) })) {
                            ForEach(app.profiles) { Text($0.name).tag($0.userId) }
                        }
                        .labelsHidden().fixedSize().disabled(app.busy)
                    }
                }
            }

            // The look, the language, offline mode and the account's settings. (No output device:
            // macOS plays through the output chosen in Control Center or System Settings › Sound.)
            settingsCard {
                VStack(alignment: .leading, spacing: 10) { MoreSettingsSection() }
            }
            if !app.downloadJobs.isEmpty {
                settingsCard {
                    VStack(alignment: .leading, spacing: 10) {
                        Label(L("Downloads"), systemImage: "arrow.down.circle")
                            .font(.inter(size: 13, weight: .semibold)).foregroundStyle(DZ.textPri)
                        DownloadJobsSection()
                    }
                }
            }

            // Gapless playback
            settingsCard {
                Toggle(isOn: Binding(
                    get: { app.gapless },
                    set: { app.setGapless($0) })) {
                    VStack(alignment: .leading, spacing: 2) {
                        Label(L("Gapless playback"), systemImage: "forward.end.alt.fill")
                            .font(.inter(size: 13, weight: .semibold)).foregroundStyle(DZ.textPri)
                        Text(L("Preloads the next track so albums play with no silence between songs."))
                            .font(.inter(.caption)).foregroundStyle(DZ.textSec)
                    }
                }
                .toggleStyle(.switch)
                .tint(DZ.accent)
            }

            // Other lyrics source (LRCLIB): engine-side; its title and line are the engine's.
            settingsCard {
                Toggle(isOn: Binding(get: { lyricsOther }, set: { lyricsOther = $0; Core.lyricsOther = $0 })) {
                    VStack(alignment: .leading, spacing: 2) {
                        Label(Core.text("lyricsOther"), systemImage: "quote.bubble")
                            .font(.inter(size: 13, weight: .semibold)).foregroundStyle(DZ.textPri)
                        Text(Core.text("lyricsOtherLine"))
                            .font(.inter(.caption)).foregroundStyle(DZ.textSec)
                    }
                }
                .toggleStyle(.switch)
                .tint(DZ.accent)
            }

            // Crossfade
            settingsCard {
                VStack(alignment: .leading, spacing: 10) {
                    Label(L("Crossfade"), systemImage: "wave.3.forward")
                        .font(.inter(size: 13, weight: .semibold)).foregroundStyle(DZ.textPri)
                    Picker("", selection: Binding(
                        get: { app.crossfadeMS },
                        set: { app.setCrossfadeMS($0) })) {
                        ForEach(crossfadeChoices, id: \.self) { ms in
                            Text(ms == 0 ? L("Off") : "\(ms / 1000)s").tag(ms)
                        }
                    }
                    .pickerStyle(.segmented)
                    .labelsHidden()
                    Text(L("Fades the end of one track into the start of the next."))
                        .font(.inter(.caption)).foregroundStyle(DZ.textSec)
                }
            }

            // Private session, Smart downloads and Scrobbling, in that order.
            settingsCard {
                Toggle(isOn: Binding(get: { app.isPrivate }, set: { app.setPrivate($0) })) {
                    VStack(alignment: .leading, spacing: 2) {
                        Label(L("Private session"), systemImage: "eye.slash")
                            .font(.inter(size: 13, weight: .semibold)).foregroundStyle(DZ.textPri)
                        Text(Core.text("setPrivateLine"))
                            .font(.inter(.caption)).foregroundStyle(DZ.textSec)
                    }
                }
                .toggleStyle(.switch)
                .tint(DZ.accent)
            }
            settingsCard {
                VStack(alignment: .leading, spacing: 10) {
                    Label(L("Keep my newest liked tracks offline"), systemImage: "arrow.down.circle")
                        .font(.inter(size: 13, weight: .semibold)).foregroundStyle(DZ.textPri)
                    Picker("", selection: Binding(get: { smartCount }, set: { n in smartCount = n; Task.detached { Core.setSmartDownloads(n) } })) { // it may start fetches
                        ForEach(smartChoices, id: \.self) { n in
                            Text(n == 0 ? L("Off") : "\(n)").tag(n)
                        }
                    }
                    .pickerStyle(.segmented)
                    .labelsHidden()
                }
            }
            settingsCard { ScrobbleRows() }
            settingsCard { AIFilterRow() }

            // After a track from search
            settingsCard {
                VStack(alignment: .leading, spacing: 10) {
                    Label(L("After a track from search"), systemImage: "magnifyingglass")
                        .font(.inter(size: 13, weight: .semibold)).foregroundStyle(DZ.textPri)
                    Picker("", selection: Binding(
                        get: { afterSearch },
                        set: { v in
                            afterSearch = v
                            Task.detached { Core.setAfterSearch(v) }
                        })) {
                        Text(L("The next results")).tag("results")
                        Text(L("Nothing")).tag("none")
                        Text(L("Radio from that track")).tag("radio")
                    }
                    .pickerStyle(.segmented)
                    .labelsHidden()
                    Text(L("What plays once a track you picked in search results ends"))
                        .font(.inter(.caption)).foregroundStyle(DZ.textSec)
                }
            }

            // Sleep timer
            settingsCard {
                VStack(alignment: .leading, spacing: 10) {
                    Label(L("Sleep timer"), systemImage: "moon.zzz.fill")
                        .font(.inter(size: 13, weight: .semibold)).foregroundStyle(DZ.textPri)
                    Picker("", selection: Binding(
                        get: { sleepChoice },
                        set: { m in
                            // 0 off, -1 the end of the track, else minutes (fading out).
                            Core.setSleepTimer(minutes: max(m, 0), endOfTrack: m < 0)
                            sleepChoice = Core.sleepChoice
                        })) {
                        ForEach(sleepChoices, id: \.self) { m in
                            Text(m == 0 ? L("Off") : m < 0 ? L("End of track") : Lf("%d min", m)).tag(m)
                        }
                    }
                    .pickerStyle(.menu)
                    .labelsHidden()
                    SleepNote(choice: sleepChoice)
                }
            }

            // Volume normalization (ReplayGain)
            settingsCard {
                Toggle(isOn: Binding(
                    get: { app.replayGain },
                    set: { app.setReplayGain($0) })) {
                    VStack(alignment: .leading, spacing: 2) {
                        Label(L("Volume normalization"), systemImage: "speaker.wave.2.fill")
                            .font(.inter(size: 13, weight: .semibold)).foregroundStyle(DZ.textPri)
                        Text(Core.text("setReplayGainLine")) // what it does, as every app says it
                            .font(.inter(.caption)).foregroundStyle(DZ.textSec)
                    }
                }
                .toggleStyle(.switch)
                .tint(DZ.accent)
            }

            // Autoplay: the engine's, its name and line as every app says them.
            settingsCard {
                Toggle(isOn: $autoplay) {
                    VStack(alignment: .leading, spacing: 2) {
                        Label(Core.text("setAutoplay"), systemImage: "infinity")
                            .font(.inter(size: 13, weight: .semibold)).foregroundStyle(DZ.textPri)
                        Text(Core.text("setAutoplayLine"))
                            .font(.inter(.caption)).foregroundStyle(DZ.textSec)
                    }
                }
                .toggleStyle(.switch)
                .tint(DZ.accent)
                .onChanged(of: autoplay) { _, on in Core.autoplay = on }
            }

            // Equalizer — 10-band graphic EQ applied by the shared engine.
            // The engine owns the state; slider drags call set-band live and
            // any manual band edit flips the preset to Custom (engine-side).
            settingsCard {
                VStack(alignment: .leading, spacing: 10) {
                    Toggle(isOn: Binding(
                        get: { eqEnabled },
                        set: { on in
                            eqEnabled = on
                            Task.detached { Core.setEQEnabled(on) }
                        })) {
                        Label(L("Equalizer"), systemImage: "slider.vertical.3")
                            .font(.inter(size: 13, weight: .semibold)).foregroundStyle(DZ.textPri)
                    }
                    .toggleStyle(.switch)
                    .tint(DZ.accent)

                    Picker("", selection: Binding(
                        get: { eqPreset },
                        set: { selectEQPreset($0) })) {
                        ForEach(eqPresets, id: \.self) { p in
                            Text(eqPresetLabel(p)).tag(p)
                        }
                        // Display-only entry the selection lands on after a
                        // manual band edit; selecting it applies nothing.
                        Text(L("Custom")).tag("custom")
                    }
                    .pickerStyle(.menu)
                    .labelsHidden()
                    .disabled(!eqEnabled)

                    HStack(alignment: .bottom, spacing: 4) {
                        ForEach(0..<10, id: \.self) { i in
                            eqBandColumn(i)
                        }
                    }
                    .frame(maxWidth: .infinity)
                    .disabled(!eqEnabled)
                    .opacity(eqEnabled ? 1 : 0.45)

                    HStack(spacing: 8) {
                        Text(L("Preamp")).font(.inter(size: 13)).foregroundStyle(DZ.textPri)
                        Slider(value: Binding(
                            get: { eqPreamp },
                            set: { v in
                                eqPreamp = v
                                sendEQ { Core.setEQPreamp(v) }
                            }), in: -12...12)
                            .tint(DZ.accent)
                            .accessibilityLabel(L("Preamp"))
                            .accessibilityValue(dbLabel(eqPreamp) + " dB")
                        Text(dbLabel(eqPreamp) + " dB")
                            .font(.inter(size: 11).monospacedDigit())
                            .foregroundStyle(DZ.textSec)
                            .frame(width: 56, alignment: .trailing)
                    }
                    .disabled(!eqEnabled)
                    .opacity(eqEnabled ? 1 : 0.45)
                }
            }

            // Mono audio — engine-side downmix, independent of the EQ switch.
            settingsCard {
                Toggle(isOn: Binding(
                    get: { eqMono },
                    set: { on in
                        eqMono = on
                        Task.detached { Core.setEQMono(on) }
                    })) {
                    VStack(alignment: .leading, spacing: 2) {
                        Label(L("Mono audio"), systemImage: "speaker.wave.1.fill")
                            .font(.inter(size: 13, weight: .semibold)).foregroundStyle(DZ.textPri)
                        Text(L("Plays both channels as one — helpful with a single speaker or hearing in one ear."))
                            .font(.inter(.caption)).foregroundStyle(DZ.textSec)
                    }
                }
                .toggleStyle(.switch)
                .tint(DZ.accent)
            }

            // Downloads — the folder is owned by the engine (single source of
            // truth in ~/.config/purpledisc), so we read/write it via Core and
            // never persist a copy in settings.json. Downloads are premium-only.
            settingsCard {
                VStack(alignment: .leading, spacing: 10) {
                    Label(L("Downloads"), systemImage: "arrow.down.circle")
                        .font(.inter(size: 13, weight: .semibold)).foregroundStyle(DZ.textPri)
                    Text(L("Where downloaded tracks are saved."))
                        .font(.inter(.caption)).foregroundStyle(DZ.textSec)
                    HStack(spacing: 8) {
                        Text(downloadFolder.isEmpty ? L("Default folder") : downloadFolder)
                            .font(.inter(size: 12).monospacedDigit())
                            .foregroundStyle(DZ.textSec)
                            .lineLimit(1).truncationMode(.middle)
                            .textSelection(.enabled)
                            .frame(maxWidth: .infinity, alignment: .leading)
                        Button(L("Choose…")) { chooseDownloadFolder() }
                            .glassButton().tint(DZ.accent)
                    }
                    if !app.isPremium {
                        Label(L("Requires a paid Deezer plan"),
                              systemImage: "exclamationmark.triangle.fill")
                            .font(.inter(.caption)).foregroundStyle(DZ.accentMag)
                    }
                }
            }

            // Stream cache — engine-owned on-disk cache for streamed audio
            // (media.json; 0 = off). Changing it takes effect at the next launch
            // (the cache is attached to the player once, before playback).
            settingsCard {
                VStack(alignment: .leading, spacing: 10) {
                    Label(L("Stream cache"), systemImage: "internaldrive")
                        .font(.inter(size: 13, weight: .semibold)).foregroundStyle(DZ.textPri)
                    Picker("", selection: Binding(
                        get: { mediaCacheMB },
                        set: { v in
                            mediaCacheMB = v
                            Task.detached { _ = Core.setMediaCacheMB(v) }
                        })) {
                        Text(L("Off")).tag(0)
                        // Surface a custom value loaded from the engine (set via
                        // TUI/config) that isn't one of the presets.
                        if mediaCacheMB != 0 && !mediaCachePresets.contains(mediaCacheMB) {
                            Text(Lf("%d MB", mediaCacheMB)).tag(mediaCacheMB)
                        }
                        ForEach(mediaCachePresets, id: \.self) { mb in
                            Text(Lf("%d MB", mb)).tag(mb)
                        }
                    }
                    .pickerStyle(.menu)
                    .labelsHidden()
                    Text(L("On-disk cache for streamed audio (0 = off). Applies at next launch."))
                        .font(.inter(.caption)).foregroundStyle(DZ.textSec)
                    CacheMoreRows()
                }
            }

            // Play reporting — Deezer Free only. Purple Disc plays no ads. The
            // opt-out is engine-owned; loading on appear and applied immediately.
            if !app.isPremium {
                settingsCard {
                    VStack(alignment: .leading, spacing: 10) {
                        Toggle(isOn: Binding(
                            get: { adsDisabled },
                            set: { on in
                                adsDisabled = on
                                Task.detached { Core.setAdsDisabled(on) }
                            })) {
                            Label(L("Don't report my plays"), systemImage: "megaphone.slash")
                                .font(.inter(size: 13, weight: .semibold)).foregroundStyle(DZ.textPri)
                        }
                        .toggleStyle(.switch)
                        .tint(DZ.accent)
                        Text(Core.text("setReportOffLine"))
                            .font(.inter(.caption)).foregroundStyle(DZ.textSec)
                    }
                }
            }

            // Background playback
            settingsCard {
                Toggle(isOn: Binding(
                    get: { app.settings.closeToTray },
                    set: { app.setCloseToTray($0) })) {
                    VStack(alignment: .leading, spacing: 2) {
                        Label(L("Keep playing in background"), systemImage: "menubar.arrow.up.rectangle")
                            .font(.inter(size: 13, weight: .semibold)).foregroundStyle(DZ.textPri)
                        Text(L("Closing the window hides it to the menu bar instead of quitting."))
                            .font(.inter(.caption)).foregroundStyle(DZ.textSec)
                    }
                }
                .toggleStyle(.switch)
                .tint(DZ.accent)
            }

            // Remote control — the control API (used by the phone/web remote and
            // by other Purple Disc clients on the network) plus the Phone Remote
            // pairing flow, which runs on the same server.
            settingsCard {
                VStack(alignment: .leading, spacing: 10) {
                    Label(L("Remote control"), systemImage: "antenna.radiowaves.left.and.right")
                        .font(.inter(size: 13, weight: .semibold)).foregroundStyle(DZ.textPri)
                    Text(L("Lets other devices control playback over the network."))
                        .font(.inter(.caption)).foregroundStyle(DZ.textSec)

                    Toggle(isOn: Binding(
                        get: { controlEnabled },
                        set: { on in
                            controlEnabled = on
                            applyControlConfig()
                        })) {
                        Text(L("Enable")).font(.inter(size: 13)).foregroundStyle(DZ.textPri)
                    }
                    .toggleStyle(.switch)
                    .tint(DZ.accent)

                    Toggle(isOn: Binding(
                        get: { controlLAN },
                        set: { on in
                            controlLAN = on
                            controlAddr = on ? ":7654" : ""
                            applyControlConfig()
                        })) {
                        Text(L("Allow on local network (LAN)"))
                            .font(.inter(size: 13)).foregroundStyle(DZ.textPri)
                    }
                    .toggleStyle(.switch)
                    .tint(DZ.accent)
                    .disabled(!controlEnabled)

                    HStack(spacing: 8) {
                        Text(L("Access token")).font(.inter(size: 13)).foregroundStyle(DZ.textPri)
                        SecureField(L("None"), text: Binding( // the control API's token: not shown
                            get: { controlToken },
                            set: { controlToken = $0 }))
                            .textFieldStyle(.roundedBorder)
                            .onSubmit { applyControlConfig() }
                    }
                    .disabled(!controlEnabled)
                    // No .onChange here: it would fire when loadControlConfig()
                    // populates the field (silently restarting the server and
                    // clobbering the config) and on every keystroke. The token
                    // applies on submit (Enter) instead.

                    Divider().overlay(DZ.hairline).padding(.vertical, 2)

                    Toggle(isOn: Binding(
                        get: { webRemoteEnabled },
                        set: { on in
                            webRemoteEnabled = on
                            Core.setWebRemoteEnabled(on)
                            if on {
                                loadWebRemoteInfo()
                            } else {
                                webRemoteCode = ""
                                webRemoteURL = ""
                                webRemoteQRImage = nil
                            }
                        })) {
                        Label(L("Phone remote"), systemImage: "iphone.radiowaves.left.and.right")
                            .font(.inter(size: 13, weight: .semibold)).foregroundStyle(DZ.textPri)
                    }
                    .toggleStyle(.switch)
                    .tint(DZ.accent)

                    Text(L("Scan with your phone (same Wi-Fi), then enter the code."))
                        .font(.inter(.caption)).foregroundStyle(DZ.textSec)

                    if webRemoteEnabled, !webRemoteCode.isEmpty {
                        VStack(spacing: 8) {
                            if let img = webRemoteQRImage {
                                Image(nsImage: img)
                                    .resizable()
                                    .interpolation(.none)
                                    .frame(width: 160, height: 160)
                                    .clipShape(RoundedRectangle(cornerRadius: 6))
                            }
                            Text(webRemoteCode)
                                .font(.inter(size: 32, weight: .bold).monospacedDigit())
                                .foregroundStyle(DZ.textPri)
                            Text(webRemoteURL)
                                .font(.inter(.caption)).foregroundStyle(DZ.textSec)
                                .textSelection(.enabled)
                        }
                        .frame(maxWidth: .infinity, alignment: .center)
                        .padding(.top, 4)
                    }

                    Toggle(isOn: Binding(
                        get: { requirePairing },
                        set: { Core.setRequirePairing($0); requirePairing = Core.requirePairing })) {
                        Text(Core.text("setPairing")).font(.inter(size: 13)).foregroundStyle(DZ.textPri)
                    }
                    .toggleStyle(.switch)
                    .tint(DZ.accent)
                    Text(Core.text("setPairingLine"))
                        .font(.inter(.caption)).foregroundStyle(DZ.textSec)
                    Button(Core.text("pairDevice")) { pairingHost = Core.pairingHost() }
                        .alert(Core.text("pairDevice"),
                               isPresented: Binding(get: { pairingHost != nil }, set: { if !$0 { pairingHost = nil } }),
                               presenting: pairingHost) { host in
                            if !host.forget.isEmpty {
                                Button(host.forget, role: .destructive) { Core.forgetPairedDevices() }
                            }
                            Button(L("Done"), role: .cancel) {}
                        } message: { host in
                            Text(host.text)
                        }
                }
            }
              }
            }
            .scrollContentBackground(.hidden)

            HStack {
                Text(Lf("Stored in %@", "~/.config/purpledisc/settings.json"))
                    .font(.inter(.caption2)).foregroundStyle(DZ.textSec)
                Spacer()
                Button(L("Sign out")) { confirmSignOut = true }
                    .controlSize(.large)
                    .confirmationDialog(L("Sign out this device?"), isPresented: $confirmSignOut) {
                        Button(L("Sign out"), role: .destructive) { app.signOut() }
                    }
                Button(L("Done")) { app.showSettings = false }
                    .glassButton(prominent: true).tint(DZ.accent).controlSize(.large)
            }
            .padding(.top, 18)
        }
        .padding(24)
        .frame(width: 440, height: 620)
        .background(DZ.windowBG)
        .onAppear {
            crossfadeChoices = Core.choices("crossfade").map { Int($0) }
            smartChoices = Core.choices("smart").map { Int($0) }
            sleepChoices = Core.choices("sleep").map { Int($0) }
            loadWebRemoteInfo()
            requirePairing = Core.requirePairing
            loadControlConfig()
            loadEQState()
            loadDownloadFolder()
            loadAdsDisabled()
            loadMediaCache()
            afterSearch = Core.afterSearch
            sleepChoice = Core.sleepChoice
        }
    }

    // MARK: equalizer

    // One EQ band: dB readout on top, a rotated vertical slider, Hz label
    // below. The inner frame's width becomes the vertical run; the outer frame
    // reserves the rotated footprint so the HStack lays the columns out evenly.
    @ViewBuilder
    private func eqBandColumn(_ i: Int) -> some View {
        VStack(spacing: 4) {
            Text(dbLabel(eqGains[i]))
                .font(.inter(size: 9).monospacedDigit()).foregroundStyle(DZ.textSec)
                .accessibilityHidden(true)
            Slider(value: eqGainBinding(i), in: -12...12)
                .tint(DZ.accent)
                .accessibilityLabel(eqBands[i] > 0 ? hzLabel(eqBands[i]) + " Hz" : L("Equalizer"))
                .accessibilityValue(dbLabel(eqGains[i]) + " dB")
                .frame(width: 96)
                .environment(\.layoutDirection, .leftToRight) // up is louder in every language
                .rotationEffect(.degrees(-90))
                .frame(width: 24, height: 96)
            Text(eqBands[i] > 0 ? hzLabel(eqBands[i]) : "")
                .font(.inter(size: 9)).foregroundStyle(DZ.textSec)
        }
        .frame(maxWidth: .infinity)
    }

    // Gain binding for band i with a soft 0 dB detent (values inside ±0.5 dB
    // snap to flat, like a hardware EQ's center notch). A manual edit shows the
    // preset as Custom immediately; the engine flips its own state to match.
    private func eqGainBinding(_ i: Int) -> Binding<Double> {
        Binding(
            get: { eqGains[i] },
            set: { v in
                let db = abs(v) < 0.5 ? 0 : v
                guard eqGains[i] != db else { return }
                eqGains[i] = db
                eqPreset = "custom"
                sendEQ { Core.setEQBand(i, gainDb: db) }
            })
    }

    // Applies a preset, then re-reads the engine state so all sliders jump to
    // the preset's curve. "Custom" is the display-only entry — nothing to apply.
    private func selectEQPreset(_ name: String) {
        eqPreset = name
        guard name != "custom" else { return }
        Task.detached {
            Core.setEQPreset(name)
            let st = Core.eqState()
            await MainActor.run {
                guard let st else { return }
                eqGains = st.gainsDb
                eqPreset = st.preset
            }
        }
    }

    // Sends at most one EQ engine call at a time, always ending on the latest
    // value — Slider fires continuously during a drag (same shape as
    // AppState.flushVolume). Persistence is debounced engine-side.
    private func sendEQ(_ call: @escaping @Sendable () -> Void) {
        pendingEQ = call
        flushEQ()
    }

    private func flushEQ() {
        guard !eqSendInFlight, let call = pendingEQ else { return }
        pendingEQ = nil
        eqSendInFlight = true
        Task.detached {
            call()
            await MainActor.run {
                eqSendInFlight = false
                flushEQ()
            }
        }
    }

    // Populate the Equalizer card from the engine's current state (another
    // client may have changed it since the sheet was last open).
    private func loadEQState() {
        Task.detached {
            let st = Core.eqState()
            await MainActor.run {
                guard let st else { return }
                eqEnabled = st.enabled
                eqMono = st.mono
                eqPreamp = st.preampDb
                eqPreset = st.preset
                if st.gainsDb.count == eqGains.count { eqGains = st.gainsDb }
                if st.bands.count == eqBands.count { eqBands = st.bands }
                if !st.presets.isEmpty { eqPresets = st.presets }
            }
        }
    }

    // A preset's name in the app's language (the engine's eq.<id> text), its id when it has none.
    private func eqPresetLabel(_ name: String) -> String {
        let t = Core.text("eq." + name)
        return t.isEmpty ? name : t
    }

    // 31.5 -> "31", 250 -> "250", 16000 -> "16k".
    private func hzLabel(_ hz: Double) -> String {
        hz >= 1000 ? "\(Int(hz / 1000))k" : "\(Int(hz))"
    }

    // Signed one-decimal gain, with flat shown as a plain "0".
    private func dbLabel(_ db: Double) -> String {
        db == 0 ? "0" : String(format: "%+.1f", db)
    }


    // MARK: downloads

    // Read the engine's current download folder off the main thread.
    private func loadDownloadFolder() {
        Task.detached {
            let dir = Core.downloadDir()
            await MainActor.run { downloadFolder = dir }
        }
    }

    // Read the engine's on-disk stream-cache budget (media.json) off the main
    // thread so the picker shows the persisted value.
    private func loadMediaCache() {
        Task.detached {
            let mb = Core.mediaCacheMB()
            await MainActor.run { mediaCacheMB = mb }
        }
    }

    // Read the engine's free-tier ads opt-out (Deezer Free only) off the main
    // thread. Skipped for premium accounts, which never show the toggle.
    private func loadAdsDisabled() {
        guard !app.isPremium else { return }
        Task.detached {
            let on = Core.adsDisabled()
            await MainActor.run { adsDisabled = on }
        }
    }

    // Pick a new download folder; persist it in the engine and refresh the row.
    private func chooseDownloadFolder() {
        let panel = NSOpenPanel()
        panel.canChooseDirectories = true
        panel.canChooseFiles = false
        panel.allowsMultipleSelection = false
        panel.prompt = L("Choose")
        if !downloadFolder.isEmpty {
            panel.directoryURL = URL(fileURLWithPath: downloadFolder)
        }
        guard panel.runModal() == .OK, let url = panel.url else { return }
        if Core.setDownloadDir(url.path) {
            downloadFolder = Core.downloadDir()
        }
    }

    private func loadWebRemoteInfo() {
        Task.detached {
            let info = Core.webRemoteInfo()
            let qrData = (info?.enabled == true) ? Core.webRemoteQRPNG() : nil
            let img: NSImage? = qrData.flatMap { NSImage(data: $0) }
            await MainActor.run {
                webRemoteEnabled = info?.enabled ?? false
                webRemoteCode = info?.code ?? ""
                webRemoteURL = info?.url ?? ""
                webRemoteQRImage = img
            }
        }
    }

    // Populate the Remote control toggles from the engine's current config.
    // Only sets @State directly — must never call applyControlConfig(), which
    // would restart the running server (and drop web-remote pairing) just for
    // opening the sheet.
    private func loadControlConfig() {
        Task.detached {
            let cfg = Core.controlConfig()
            await MainActor.run {
                controlEnabled = cfg?.enabled ?? false
                controlLAN = cfg?.lan ?? false
                controlAddr = cfg?.addr ?? ""
                controlToken = cfg?.token ?? ""
            }
        }
    }

    // Persists + applies the Remote control settings on a user change. The addr
    // is the loaded one unless the LAN toggle was flipped (":7654" = all
    // interfaces, "" = localhost only), so a custom address survives edits.
    private func applyControlConfig() {
        Core.setControlConfig(enabled: controlEnabled,
                              addr: controlAddr,
                              token: controlToken)
    }

    @ViewBuilder
    private func settingsCard<C: View>(@ViewBuilder _ content: () -> C) -> some View {
        content()
            .frame(maxWidth: .infinity, alignment: .leading)
            .padding(16)
            .glassSurface(in: RoundedRectangle(cornerRadius: 8))
            .padding(.bottom, 14)
    }
}

// ScrobbleRows — Scrobbling: ListenBrainz's row as the engine reports it, taking the user token;
// connected, it names the account, with Disconnect; the service's refusal shows under it. The
// engine keeps the session beside arl.txt. Then Last.fm's line: Deezer's own connection scrobbles
// what plays here, set up on the account page.
private struct ScrobbleRows: View {
    @State private var s = Scrobbling()
    @State private var text = ""
    @State private var error = ""

    var body: some View {
        let connected = !(s.name ?? "").isEmpty
        VStack(alignment: .leading, spacing: 10) {
            Label(L("Scrobbling"), systemImage: "dot.radiowaves.left.and.right")
                .font(.inter(size: 13, weight: .semibold)).foregroundStyle(DZ.textPri)
            VStack(alignment: .leading, spacing: 2) {
                HStack {
                    Text(verbatim: "ListenBrainz").frame(width: 100, alignment: .leading)
                    if connected, let n = s.name {
                        Text(Lf("Connected as %@", n)).foregroundStyle(DZ.textSec)
                    } else {
                        SecureField(L("User token"), text: $text) // a token: not shown as typed
                    }
                    Spacer()
                    Button(connected ? L("Disconnect") : L("Connect")) { act(connected) }
                        .disabled(!connected && text.isEmpty)
                }
                if let e = s.error, !e.isEmpty { Text(verbatim: e).font(.inter(.caption)).foregroundStyle(DZ.accentMag) }
            }
            HStack {
                Text(verbatim: "Last.fm").frame(width: 100, alignment: .leading)
                Text(Core.text("setLastfmLine"))
                    .foregroundStyle(DZ.textSec)
                Spacer()
                Button(L("Open Deezer settings")) { if let u = URL(string: s.lastfm ?? "") { NSWorkspace.shared.open(u) } }
                    .disabled((s.lastfm ?? "").isEmpty)
            }
            if !error.isEmpty { Text(error).font(.inter(.caption)).foregroundStyle(DZ.accentMag) }
        }
        .onAppear { s = Core.scrobble() }
    }

    private func act(_ connected: Bool) {
        let input = text
        Task.detached {
            let failed = connected ? Core.scrobbleDisconnect() : Core.scrobbleConnect(input)
            let now = Core.scrobble()
            await MainActor.run {
                error = failed == "token" ? L("That user token was not accepted.") : failed // "token": the engine's code
                text = ""
                s = now
            }
        }
    }
}

/// The caption under the sleep timer: the live countdown while a minutes timer runs (a timeline
/// of its own, so only this line redraws each second), else what the choice does.
private struct SleepNote: View {
    let choice: Int

    var body: some View {
        if choice > 0 {
            TimelineView(.periodic(from: .now, by: 1)) { _ in Text(note).font(.inter(.caption)).foregroundStyle(DZ.textSec) }
        } else {
            Text(note).font(.inter(.caption)).foregroundStyle(DZ.textSec)
        }
    }

    private var note: String {
        if choice == -1 { return L("Playback pauses when the current track ends.") }
        guard choice > 0 else { return L("Automatically pause playback after a set time.") }
        let ms = Core.sleepActive() ? Core.sleepRemainingMS() : 0
        guard ms > 0 else { return Lp("Fades out and pauses after %d minutes.", choice) }
        let secs = Int(ms / 1000)
        return Lf("Fades out and pauses in %@.", String(format: "%d:%02d", secs / 60, secs % 60))
    }
}
