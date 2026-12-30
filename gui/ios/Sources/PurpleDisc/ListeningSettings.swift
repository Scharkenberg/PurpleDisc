import Foundation
import Network
import SwiftUI

/// Tells the engine whether the network is metered (Smart downloads' Only on Wi-Fi): an expensive
/// or constrained path, as NWPathMonitor reports it, while Smart downloads is on.
final class NetworkWatch: @unchecked Sendable {
    static let shared = NetworkWatch()
    private var monitor: NWPathMonitor?

    /// Starts or stops the monitor as the setting now stands.
    func follow() {
        let on = Engine.smartDownloads > 0
        if on == (monitor != nil) { return }
        monitor?.cancel()
        monitor = nil
        guard on else { return }
        let m = NWPathMonitor()
        m.pathUpdateHandler = { path in Engine.setNetworkMetered(path.isExpensive || path.isConstrained) }
        m.start(queue: DispatchQueue(label: "dev.scharkenberg.PurpleDisc.network"))
        monitor = m
    }
}

/// Scrobbling: ListenBrainz's row as the engine reports it, taking the user token; connected, it
/// names the account, with Disconnect; the service's refusal shows under it. The session is kept
/// in the Keychain, as the ARL is. Then Last.fm's line: Deezer's own connection scrobbles what
/// plays here, set up on the account page.
struct ScrobbleSection: View {
    @State private var s = Scrobbling()
    @State private var text = ""
    @State private var error: String?
    @Environment(\.openURL) private var openURL

    var body: some View {
        Section("Scrobbling") {
            let connected = !(s.name ?? "").isEmpty
            VStack(alignment: .leading) {
                HStack {
                    Text(verbatim: "ListenBrainz")
                    Spacer()
                    Button(connected ? "Disconnect" : "Connect") { Task { await act(connected) } }
                        .disabled(!connected && text.isEmpty)
                }
                if connected, let n = s.name { Text("Connected as \(n)").font(.inter(.caption)).foregroundStyle(.secondary) }
                if let e = s.error, !e.isEmpty { Text(verbatim: e).font(.inter(.caption)).foregroundStyle(.red) }
                if !connected {
                    SecureField("User token", text: $text) // a token: not shown as typed
                        .textInputAutocapitalization(.never)
                        .autocorrectionDisabled()
                }
            }
            VStack(alignment: .leading) {
                HStack {
                    Text(verbatim: "Last.fm")
                    Spacer()
                    Button("Open Deezer settings") { if let u = URL(string: s.lastfm ?? "") { openURL(u) } }
                        .disabled((s.lastfm ?? "").isEmpty)
                }
                Text(verbatim: Engine.text("setLastfmLine"))
                    .font(.inter(.caption)).foregroundStyle(.secondary)
            }
        }
        .task { s = await Engine.scrobble() }
        .alert("Couldn't connect", isPresented: Binding(get: { error != nil }, set: { if !$0 { error = nil } })) {} message: { Text(error ?? "") }
    }

    private func act(_ connected: Bool) async {
        let failed = connected ? (await Engine.scrobbleDisconnect()) : (await Engine.scrobbleConnect(token: text))
        KeychainStore.save(key: "scrobble", value: Engine.scrobbleSession)
        // "token": the engine's code for a user token the service refused.
        if !failed.isEmpty { error = failed == "token" ? String(localized: "That user token was not accepted.") : failed }
        text = ""
        s = await Engine.scrobble()
    }
}