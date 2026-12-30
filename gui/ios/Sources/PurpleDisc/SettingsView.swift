import SwiftUI
import UIKit

struct SettingsView: View {
    @EnvironmentObject private var session: SessionStore
    @EnvironmentObject private var updates: UpdateStore
    @StateObject private var hosts = RemoteHostStore.shared
    @Environment(\.dismiss) private var dismiss

    // The engine's (playback.json, applied at each sign-in).
    @State private var quality = Engine.quality()
    @State private var gapless = Engine.gapless()
    @State private var lyricsOther = Engine.lyricsOther
    @State private var replayGain = Engine.replayGain()
    @State private var autoplay = Engine.autoplay
    @State private var crossfadeMs = Engine.crossfadeMS()
    // The sleep choice: 0 off, minutes, -1 the end of the track (the engine's choices).
    @State private var sleepOption = 0
    // The values as last read from or written to the engine: a change to one of them is the
    // read showing, not the user's (no write-back of what was just loaded).
    @State private var sleepSaved = 0
    @State private var cacheSaved = 0
    @State private var adsSaved = false
    // Engine-owned (playback.json): what follows a track played from search.
    @State private var afterSearch = "results"
    @State private var afterSearchSaved = "results"
    // Engine-owned (media.json); loaded on appear, applied at the next launch.
    @State private var mediaCacheMB = 0

    @State private var remoteInfo: WebRemoteInfo?
    @State private var requirePairing: Bool?
    @State private var pairingHost: (text: String, forget: String)?
    @State private var qrImage: UIImage?
    @State private var connectInfo: ConnectHostInfo?

    // Engine-owned, loaded on appear: the shared download folder and the
    // Free-tier ads / play-reporting opt-out (shown only for a Free account).
    @State private var downloadFolder = ""
    @State private var adsDisabled = false
    // Smart downloads (engine-owned, playback.json).
    @State private var smartCount = Engine.smartDownloads
    @State private var smartWifiOnly = Engine.smartWifiOnly
    @EnvironmentObject private var player: PlayerController

    private func applySmart() {
        let (count, wifi) = (smartCount, smartWifiOnly)
        Task {
            await Engine.setSmartDownloads(count, wifiOnly: wifi)
            NetworkWatch.shared.follow()
        }
    }

    private let qualities: [(Int, LocalizedStringKey, String)] = [
        (0, "Normal", "MP3 · 128 kbps"),
        (1, "High", "MP3 · 320 kbps"),
        (2, "HiFi", "HiFi · FLAC"),
    ]

    /// A paid plan (Premium / Family / HiFi). Downloads and the HiFi/HQ tiers
    /// need one; Free streams full-length at standard quality (128 kbps) and is
    /// the only tier that sees the ads opt-out.
    private var isPremium: Bool { session.account?.premium ?? false }

    var body: some View {
        NavigationStack {
            List {
                if let account = session.account {
                    Section {
                        HStack {
                            VStack(alignment: .leading, spacing: 2) {
                                Text(account.name).font(.inter(.headline))
                                Text(account.offer).font(.inter(.caption)).foregroundStyle(.secondary)
                                // Free accounts stream full-length at standard
                                // quality (128 kbps); HiFi/HQ need a paid plan.
                                if !isPremium {
                                    Text("Free account · standard quality (128 kbps)")
                                        .font(.inter(.caption2))
                                        .foregroundStyle(Palette.accent)
                                }
                            }
                            Spacer()
                        }
                        SwitchAccountRow()
                        ProfilePickerRow()
                    }
                }
                LookSection()

                Section("Audio quality") {
                    ForEach(qualities, id: \.0) { level, name, detail in
                        Button {
                            guard canUseQuality(level) else { return }
                            Engine.setQuality(level)
                            quality = Engine.quality() // capped at the account's plan
                        } label: {
                            HStack {
                                VStack(alignment: .leading) {
                                    Text(name).foregroundStyle(.primary)
                                    Text(detail).font(.inter(.caption)).foregroundStyle(.secondary)
                                    if !canUseQuality(level) {
                                        Text(isPremium
                                             ? String(localized: "Not available with your plan")
                                             : String(localized: "Requires a paid Deezer plan"))
                                            .font(.inter(.caption2))
                                            .foregroundStyle(.secondary)
                                    }
                                }
                                Spacer()
                                if !canUseQuality(level) {
                                    Image(systemName: "lock.fill").foregroundStyle(.secondary)
                                } else if quality == level {
                                    Image(systemName: "checkmark").foregroundStyle(Palette.accent)
                                }
                            }
                        }
                        .disabled(!canUseQuality(level))
                    }
                }

                Section("Playback") {
                    Toggle("Gapless playback", isOn: $gapless)
                        .onChange(of: gapless) { _, value in Engine.setGapless(value) }
                    // Other lyrics source (LRCLIB): its title and line are the engine's.
                    Toggle(isOn: $lyricsOther) {
                        VStack(alignment: .leading, spacing: 2) {
                            Text(Engine.text("lyricsOther"))
                            Text(Engine.text("lyricsOtherLine")).font(.inter(.caption)).foregroundStyle(.secondary)
                        }
                    }
                    .onChange(of: lyricsOther) { _, value in Engine.lyricsOther = value }
                    Toggle(isOn: $replayGain) {
                        VStack(alignment: .leading) {
                            Text(verbatim: "ReplayGain")
                            Text(verbatim: Engine.text("setReplayGainLine")).font(.inter(.caption)).foregroundStyle(.secondary)
                        }
                    }
                    .onChange(of: replayGain) { _, value in Engine.setReplayGain(value) }
                    Toggle(isOn: $autoplay) {
                        VStack(alignment: .leading) {
                            Text(verbatim: Engine.text("setAutoplay"))
                            Text(verbatim: Engine.text("setAutoplayLine")).font(.inter(.caption)).foregroundStyle(.secondary)
                        }
                    }
                    .onChange(of: autoplay) { _, value in Engine.autoplay = value }
                    Picker("Crossfade", selection: $crossfadeMs) {
                        ForEach(Engine.choices("crossfade").map { Int($0) }, id: \.self) { ms in
                            Text(ms == 0 ? String(localized: "Off") : String(localized: "\(ms / 1000)s")).tag(ms)
                        }
                    }
                    .onChange(of: crossfadeMs) { _, value in Engine.setCrossfadeMS(value) }
                    NavigationLink("Equalizer") { EqualizerView() }
                }

                Section("Listening") {
                    Toggle("Private session", isOn: Binding(get: { player.isPrivate }, set: { player.setPrivate($0) }))
                    Text(verbatim: Engine.text("setPrivateLine"))
                        .font(.inter(.caption)).foregroundStyle(.secondary)
                    Picker("Keep my newest liked tracks offline", selection: $smartCount) {
                        ForEach(Engine.choices("smart").map { Int($0) }, id: \.self) { n in
                            Text(n == 0 ? String(localized: "Off") : "\(n)").tag(n)
                        }
                    }
                    Toggle("Only on Wi-Fi", isOn: $smartWifiOnly)
                }
                .onChange(of: smartCount) { _, _ in applySmart() }
                .onChange(of: smartWifiOnly) { _, _ in applySmart() }
                ScrobbleSection()
                AIFilterSection()
                AccountSettingsSection()
                OfflineSettingsSection()
                DownloadJobsSection()

                Section {
                    Picker("After a track from search", selection: $afterSearch) {
                        Text("The next results").tag("results")
                        Text("Nothing").tag("none")
                        Text("Radio from that track").tag("radio")
                    }
                    .onChange(of: afterSearch) { _, value in
                        guard value != afterSearchSaved else { return } // the value just loaded
                        afterSearchSaved = value
                        Engine.setAfterSearch(value)
                    }
                } footer: {
                    Text("What plays once a track you picked in search results ends")
                }

                Section {
                    Picker("Stream cache", selection: $mediaCacheMB) {
                        ForEach(cacheOptions, id: \.self) { mb in
                            Text(mb == 0 ? String(localized: "Off") : String(localized: "\(mb) MB")).tag(mb)
                        }
                    }
                    .onChange(of: mediaCacheMB) { _, value in
                        guard value != cacheSaved else { return }
                        cacheSaved = value
                        Task { await Engine.setMediaCacheMB(value) }
                    }
                    CacheAgeRows()
                } header: {
                    Text("Streaming")
                } footer: {
                    Text("Cache raw stream data on disk to cut re-buffering and data use when replaying tracks. 0 turns it off. Takes effect at the next launch.")
                }

                // Downloads — premium-only, so shown only for a paid plan. The
                // folder is engine-owned; iOS sandboxing keeps it inside the app,
                // so it's read-only here (no picker) with the caveat spelled out.
                if isPremium {
                    Section {
                        Text(downloadFolder.isEmpty ? String(localized: "Default folder") : downloadFolder)
                            .font(.inter(.footnote).monospacedDigit())
                            .foregroundStyle(.secondary)
                            .lineLimit(2)
                            .truncationMode(.middle)
                            .textSelection(.enabled)
                    } header: {
                        Text("Downloads")
                    } footer: {
                        Text("Downloads are in the Files app, under On My iPhone › Purple Disc.")
                    }
                }

                // Play reporting — Deezer Free only. Purple Disc plays no ads. The
                // opt-out is engine-owned; loaded on appear, applied immediately.
                if !isPremium {
                    Section {
                        Toggle(isOn: $adsDisabled) {
                            Label("Don't report my plays", systemImage: "megaphone.slash")
                        }
                        .onChange(of: adsDisabled) { _, value in
                            guard value != adsSaved else { return }
                            adsSaved = value
                            Task { await Engine.setAdsDisabled(value) }
                        }
                    } footer: {
                        Text(verbatim: Engine.text("setReportOffLine"))
                    }
                }

                Section {
                    Picker("Sleep timer", selection: $sleepOption) {
                        ForEach(Engine.choices("sleep").map { Int($0) }, id: \.self) { m in
                            Text(m == 0 ? String(localized: "Off") : m < 0 ? String(localized: "End of track") : String(localized: "\(m) min")).tag(m)
                        }
                    }
                    .onChange(of: sleepOption) { _, value in
                        guard value != sleepSaved else { return }
                        sleepSaved = value
                        applySleep(value)
                    }
                } header: {
                    Text("Sleep timer")
                } footer: {
                    Text("Pause playback after a set time (with a gentle fade-out) or when the current track ends.")
                }

                Section {
                    Toggle("Purple Disc Connect", isOn: $hosts.connectHostEnabled)
                        .onChange(of: hosts.connectHostEnabled) { _, _ in
                            Task { await refreshConnect() }
                        }
                    if hosts.connectHostEnabled, let info = connectInfo, info.enabled {
                        HStack {
                            Label("Discoverable as", systemImage: "dot.radiowaves.left.and.right")
                                .foregroundStyle(.secondary)
                            Spacer()
                            Text(info.name.isEmpty ? info.addr : info.name)
                                .font(.inter(.footnote))
                                .foregroundStyle(.secondary)
                                .textSelection(.enabled)
                        }
                        Text(info.addr)
                            .font(.inter(.caption).monospacedDigit())
                            .foregroundStyle(.secondary)
                            .textSelection(.enabled)
                    }
                } header: {
                    Text("Purple Disc Connect")
                } footer: {
                    Text("Let your other Purple Disc devices (same Deezer account) find this iPhone and control its playback over the local network.")
                }

                Section {
                    Toggle("Phone remote", isOn: $hosts.phoneRemoteEnabled)
                        .onChange(of: hosts.phoneRemoteEnabled) { _, _ in
                            Task { await refreshRemote() }
                        }
                    if hosts.phoneRemoteEnabled, let info = remoteInfo, info.enabled {
                        VStack(spacing: 10) {
                            if let qrImage {
                                Image(uiImage: qrImage)
                                    .interpolation(.none)
                                    .resizable()
                                    .frame(width: 160, height: 160)
                                    .accessibilityHidden(true)
                            }
                            Text(info.code)
                                .font(.inter(.title3).monospacedDigit().weight(.bold))
                            Text(info.url)
                                .font(.inter(.caption))
                                .foregroundStyle(.secondary)
                                .textSelection(.enabled)
                        }
                        .frame(maxWidth: .infinity)
                        .padding(.vertical, 8)
                    }
                    if let required = requirePairing {
                        Toggle(isOn: Binding(get: { required }, set: { on in Task { requirePairing = await Engine.setRequirePairing(on) } })) {
                            VStack(alignment: .leading, spacing: 2) {
                                Text(verbatim: Engine.text("setPairing"))
                                Text(verbatim: Engine.text("setPairingLine")).font(.inter(.caption)).foregroundStyle(.secondary)
                            }
                        }
                    }
                    Button { Task { pairingHost = await Engine.pairingHost() } } label: { Text(verbatim: Engine.text("pairDevice")) }
                        .alert(Text(verbatim: Engine.text("pairDevice")),
                               isPresented: Binding(get: { pairingHost != nil }, set: { if !$0 { pairingHost = nil } }),
                               presenting: pairingHost) { host in
                            if !host.forget.isEmpty {
                                Button(role: .destructive) { Task { await Engine.forgetPairedDevices() } } label: { Text(verbatim: host.forget) }
                            }
                            Button("Close", role: .cancel) {}
                        } message: { host in
                            Text(verbatim: host.text)
                        }
                } header: {
                    Text("Phone remote")
                } footer: {
                    Text("Control playback from a browser on the same network — scan the QR or open the URL.")
                }
                ControlAPISection()

                Section {
                    Button {
                        Task { await updates.checkNow() }
                    } label: {
                        HStack {
                            Text("Check for updates")
                            Spacer()
                            if updates.isChecking {
                                ProgressView()
                            } else if let info = updates.info {
                                Text(info.hasUpdate ? String(localized: "\(info.latest) available") : String(localized: "Up to date"))
                                    .foregroundStyle(.secondary)
                            } else if updates.failed {
                                Text(Engine.text("updateFailed"))
                                    .foregroundStyle(.secondary)
                            }
                        }
                    }
                    if let info = updates.info, info.hasUpdate {
                        Button("Download \(info.latest)") {
                            if let url = URL(string: info.url) { UIApplication.shared.open(url) }
                        }
                    }
                }

                Section {
                    Button("Log out", role: .destructive) {
                        session.logout()
                        dismiss()
                    }
                }

                Section("About") {
                    VStack(alignment: .leading, spacing: 4) {
                        Text(verbatim: "Purple Disc for Deezer \(Bundle.main.object(forInfoDictionaryKey: "CFBundleShortVersionString") as? String ?? "")")
                        Text("By Scharkenberg, based on OpenDeezer by Cycl0o0. Licensed under AGPL-3.0.")
                            .font(.inter(.footnote)).foregroundStyle(.secondary)
                        Text(verbatim: "Code from FAAD2 is copyright (c) Nero AG, www.nero.com (GPL-2.0-or-later)")
                            .font(.inter(.footnote)).foregroundStyle(.secondary)
                    }
                    Link(destination: URL(string: "https://github.com/Scharkenberg/PurpleDisc")!) {
                        Text(verbatim: "github.com/Scharkenberg/PurpleDisc")
                    }
                }
            }
            .headerProminence(.increased) // section headers in bold, apart from the rows under them
            .navigationTitle("Settings")
            .navigationBarTitleDisplayMode(.inline)
            .toolbar {
                ToolbarItem(placement: .topBarTrailing) {
                    Button("Done") { dismiss() }
                }
            }
            .task {
                syncSleep()
                afterSearchSaved = Engine.afterSearch()
                afterSearch = afterSearchSaved
                cacheSaved = await Engine.mediaCacheMB()
                mediaCacheMB = cacheSaved
                if isPremium {
                    downloadFolder = await Engine.downloadDir()
                } else {
                    adsSaved = await Engine.adsDisabled()
                    adsDisabled = adsSaved
                }
                await refreshRemote()
                requirePairing = await Engine.requirePairing()
                await refreshConnect()
            }
        }
    }

    /// Arm or cancel the engine's sleep timer for the chosen minutes (0 off, -1 end of track).
    private func applySleep(_ minutes: Int) {
        if minutes == 0 { Engine.cancelSleepTimer() } else { Engine.setSleepTimer(minutes: max(minutes, 0), endOfTrack: minutes < 0) }
    }

    /// Reflect the engine's current sleep state in the picker when Settings opens: a running
    /// timer shows as the engine's choice for it, so Off cancels it.
    private func syncSleep() {
        sleepSaved = Engine.sleepChoice
        sleepOption = sleepSaved
    }

    private func refreshRemote() async {
        let info = await Engine.webRemoteInfo()
        remoteInfo = info
        if let data = await Engine.webRemoteQRPNG(), let image = UIImage(data: data) {
            qrImage = image
        } else {
            qrImage = nil
        }
    }

    private func refreshConnect() async {
        connectInfo = await Engine.connectHostInfo()
    }

    /// Stream-cache presets, plus the persisted value if it isn't one of them
    /// (e.g. set from another Purple Disc client) so the Picker can show it.
    private var cacheOptions: [Int] {
        var opts = [0, 128, 256, 512, 1024, 2048]
        if !opts.contains(mediaCacheMB) {
            opts.append(mediaCacheMB)
            opts.sort()
        }
        return opts
    }

    private func canUseQuality(_ level: Int) -> Bool {
        guard let account = session.account else { return true }
        switch level {
        case 0: return true
        case 1: return account.canHq
        case 2: return account.canHifi
        default: return false
        }
    }
}
