import SwiftUI
import UIKit

/// The app's look: the system's, always light or always dark (kept on this device).
enum AppTheme: String, CaseIterable, Identifiable {
    case system, light, dark
    var id: String { rawValue }
    var scheme: ColorScheme? { self == .light ? .light : self == .dark ? .dark : nil }
    var label: LocalizedStringKey {
        switch self {
        case .system: "System"
        case .light: "Light"
        case .dark: "Dark"
        }
    }
}

/// Theme and language. iOS keeps each app's language in its own Settings page: the row opens it.
struct LookSection: View {
    @AppStorage("theme") private var theme = AppTheme.system.rawValue

    var body: some View {
        Section {
            Picker("Theme", selection: $theme) {
                ForEach(AppTheme.allCases) { Text($0.label).tag($0.rawValue) }
            }
            Button {
                if let u = URL(string: UIApplication.openSettingsURLString) { UIApplication.shared.open(u) }
            } label: {
                LabeledContent("Language") {
                    Text(verbatim: languageName).foregroundStyle(.secondary)
                }
            }
            .foregroundStyle(.primary)
        }
    }

    private var languageName: String {
        let code = Bundle.main.preferredLocalizations.first ?? "en"
        let l = Locale(identifier: code)
        return l.localizedString(forIdentifier: code)?.capitalized(with: l) ?? code
    }
}

/// Switch account: another account's ARL; when Deezer refuses it the account before stays.
struct SwitchAccountRow: View {
    @EnvironmentObject private var session: SessionStore
    @State private var asking = false
    @State private var arl = ""
    @State private var refused = false
    @State private var busy = false

    var body: some View {
        Button { asking = true } label: {
            HStack {
                VStack(alignment: .leading, spacing: 2) {
                    Text("Switch account")
                    Text("Sign in with another account's ARL").font(.inter(.caption)).foregroundStyle(.secondary)
                }
                Spacer()
                if busy { ProgressView() }
            }
        }
        .foregroundStyle(.primary)
        .disabled(busy)
        .alert("Switch account", isPresented: $asking) {
            SecureField("ARL", text: $arl)
            Button("Cancel", role: .cancel) { arl = "" }
            Button("Switch") {
                let value = arl
                arl = ""
                busy = true
                Task {
                    refused = !(await session.switchAccount(arl: value))
                    busy = false
                }
            }
        }
        .alert("Switch account", isPresented: $refused) {
            Button("Done", role: .cancel) {}
        } message: {
            Text("Deezer refused this ARL. You are still signed in as before.")
        }
    }
}

/// "Who's listening?": the Family plan's members, shown with two or more. Choosing one signs in
/// again as that member.
struct ProfilePickerRow: View {
    @EnvironmentObject private var session: SessionStore
    @State private var profiles: [FamilyProfile] = []
    @State private var busy = false
    @State private var failed = false

    var body: some View {
        Group {
            if profiles.count > 1 {
                Menu {
                    ForEach(profiles) { p in
                        Button {
                            guard !p.current else { return }
                            busy = true
                            Task {
                                failed = !(await session.switchProfile(p.userId))
                                profiles = await Engine.profiles()
                                busy = false
                            }
                        } label: {
                            if p.current { Label(p.name, systemImage: "checkmark") } else { Text(p.name) }
                        }
                    }
                } label: {
                    HStack {
                        Text("Who's listening?")
                        Spacer()
                        if busy { ProgressView() } else {
                            Text(profiles.first(where: \.current)?.name ?? "").foregroundStyle(.secondary)
                        }
                    }
                }
                .foregroundStyle(.primary)
                .disabled(busy)
            }
        }
        .task(id: session.account?.userId) { profiles = await Engine.profiles() }
        .alert("Who's listening?", isPresented: $failed) {
            Button("Done", role: .cancel) {}
        } message: {
            Text("Could not switch to this profile. You are still in the previous one.")
        }
    }
}

/// What the account allows of explicit content, and one player at a time: the account's
/// settings at Deezer.
struct AccountSettingsSection: View {
    @State private var explicit: ExplicitSetting?
    @State private var single = Engine.singleDevice

    var body: some View {
        Section {
            if let e = explicit, let levels = e.available, !levels.isEmpty {
                Picker("Explicit content", selection: Binding(get: { e.level }, set: { set($0) })) {
                    ForEach(levels, id: \.self) { Text(Self.label($0)).tag($0) }
                }
                .disabled(e.canEdit == false)
            }
            Toggle("One player at a time", isOn: $single)
                .onChange(of: single) { _, on in Engine.singleDevice = on }
        }
        .task { explicit = await Engine.explicit() }
    }

    private func set(_ level: String) {
        guard let before = explicit, level != before.level else { return }
        explicit = ExplicitSetting(level: level, available: before.available, canEdit: before.canEdit)
        Task {
            if !(await Engine.setExplicitLevel(level)) {
                explicit = before
                DownloadStore.shared.setStatus(String(localized: "Try again later."))
            }
        }
    }

    private static func label(_ level: String) -> LocalizedStringKey {
        switch level {
        case "explicit_hide": "Hide explicit content"
        case "explicit_no_recommendation": "Don't recommend explicit content"
        default: "Show explicit content"
        }
    }
}

/// Offline mode (only what is kept offline plays, nothing is asked of the network) and the
/// offline fetches running.
struct OfflineSettingsSection: View {
    @EnvironmentObject private var session: SessionStore
    @EnvironmentObject private var downloads: DownloadStore
    @State private var on = Engine.offlineMode
    @State private var jobs: [OfflineJob] = []

    var body: some View {
        Section {
            Toggle(isOn: $on) {
                VStack(alignment: .leading, spacing: 2) {
                    Text("Offline mode")
                    Text(verbatim: Engine.text("setOfflineLine")).font(.inter(.caption)).foregroundStyle(.secondary)
                }
            }
            .onChange(of: on) { _, value in
                guard value != Engine.offlineMode else { return }
                Engine.offlineMode = value
                // Signed in offline for want of a network: off signs in again.
                if !value && session.offline { Task { await session.retrySavedLogin() } }
            }
            ForEach(jobs.filter { ($0.total ?? 0) > 0 || !($0.error ?? "").isEmpty }, id: \.self) { j in
                VStack(alignment: .leading, spacing: 4) {
                    if let e = j.error, !e.isEmpty {
                        Text(verbatim: e).font(.inter(.caption)).foregroundStyle(.red)
                    } else {
                        ProgressView(value: Double(j.done ?? 0), total: Double(max(1, j.total ?? 1))).tint(Palette.accent)
                        Text("\(String(j.done ?? 0)) of \(String(j.total ?? 0))").font(.inter(.caption2)).foregroundStyle(.secondary)
                    }
                }
                .accessibilityElement(children: .combine)
            }
        } header: {
            Text("Offline")
        }
        .task(id: downloads.offlineTrackIDs.count) {
            on = Engine.offlineMode
            jobs = await Engine.offlineProgress()
        }
    }
}

/// The download jobs: each with its progress and Cancel while it runs.
struct DownloadJobsSection: View {
    @EnvironmentObject private var downloads: DownloadStore

    var body: some View {
        if !downloads.jobs.isEmpty {
            Section("Downloads") {
                ForEach(downloads.jobs) { j in
                    HStack(spacing: 12) {
                        VStack(alignment: .leading, spacing: 4) {
                            Text(verbatim: j.title ?? "").lineLimit(1)
                            if j.active {
                                if let total = j.total, total > 0 {
                                    ProgressView(value: Double(j.done ?? 0), total: Double(total)).tint(Palette.accent)
                                    Text("\(String(j.done ?? 0)) of \(String(total))").font(.inter(.caption2)).foregroundStyle(.secondary)
                                } else {
                                    Text("Waiting…").font(.inter(.caption2)).foregroundStyle(.secondary)
                                }
                            } else {
                                Text(verbatim: Self.outcome(j)).font(.inter(.caption2)).foregroundStyle(.secondary)
                            }
                        }
                        Spacer()
                        if j.active {
                            Button("Cancel") { downloads.cancel(j) }
                                .buttonStyle(.borderless)
                        }
                    }
                    .accessibilityElement(children: .combine)
                }
            }
        }
    }

    private static func outcome(_ j: DownloadJob) -> String {
        switch j.state {
        case "done": return DownloadStore.outcome(j)
        case "canceled": return String(localized: "Canceled")
        default: return j.error?.isEmpty == false ? j.error! : String(localized: "Download failed.")
        }
    }
}

/// The stream cache's age limit and Clear cache (the offline copies stay).
struct CacheAgeRows: View {
    @State private var days = -1
    @State private var cleared = false

    var body: some View {
        if days >= 0 {
            Picker("Remove unplayed tracks after", selection: $days) {
                ForEach(Self.options(days), id: \.self) { d in
                    Text(d == 0 ? String(localized: "Any age") : Self.dayText(d)).tag(d)
                }
            }
            .onChange(of: days) { _, d in Task { await Engine.setMediaCacheMaxAgeDays(d) } }
        }
        Button("Clear cache") {
            WebPictures.clear()
            Task { cleared = await Engine.clearMediaCache() }
        }
        .task { days = await Engine.mediaCacheMaxAgeDays() }
        .alert("Clear cache", isPresented: $cleared) { Button("Done", role: .cancel) {} }
    }

    private static func options(_ current: Int) -> [Int] {
        var o = [0, 7, 30, 90, 180]
        if !o.contains(current) { o.append(current); o.sort() }
        return o
    }

    /// "30 days" in the app's language (the system's plural rules).
    private static func dayText(_ d: Int) -> String {
        let f = DateComponentsFormatter()
        f.allowedUnits = [.day]
        f.unitsStyle = .full
        return f.string(from: DateComponents(day: d)) ?? "\(d)"
    }
}

/// The local control API: on or off, the address it listens on and its token.
struct ControlAPISection: View {
    @State private var config: Engine.ControlConfig?

    var body: some View {
        Section {
            if let c = config {
                Toggle(isOn: Binding(get: { c.enabled }, set: { var n = c; n.enabled = $0; apply(n) })) {
                    VStack(alignment: .leading, spacing: 2) {
                        Text("Control API")
                        Text("Lets other apps on this device control playback").font(.inter(.caption)).foregroundStyle(.secondary)
                    }
                }
                if c.enabled {
                    TextField("Address", text: Binding(get: { c.addr }, set: { var n = c; n.addr = $0; config = n }))
                        .textInputAutocapitalization(.never).autocorrectionDisabled()
                        .onSubmit { apply(config ?? c) }
                    SecureField("Token", text: Binding(get: { c.token }, set: { var n = c; n.token = $0; config = n }))
                        .onSubmit { apply(config ?? c) }
                }
            }
        }
        .task { config = await Engine.controlConfig() }
    }

    private func apply(_ c: Engine.ControlConfig) {
        config = c
        Task { await Engine.setControlConfig(c) }
    }
}
