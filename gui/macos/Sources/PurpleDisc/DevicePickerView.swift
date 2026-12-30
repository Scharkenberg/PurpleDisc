import SwiftUI

// DevicePickerView — Purple Disc Connect: lists Purple Disc instances found on the
// LAN (DZDiscoverDevices) so playback can be routed to one (DZConnectDevice),
// Spotify-Connect style. "This computer" returns playback here
// (DZDisconnectDevice). Once connected, the existing transport drives the chosen
// device, so no other player UI changes are needed.
struct DevicePickerView: View {
    @EnvironmentObject var app: AppState
    @State private var code = ""

    var body: some View {
        VStack(spacing: 0) {
            header
            Divider().overlay(DZ.hairline)
            content
        }
        .frame(width: 420, height: 480)
        .background(DZ.windowBG)
        .alert(app.pairing.map { $0.name.isEmpty ? $0.addr : $0.name } ?? "",
               isPresented: Binding(get: { app.pairing != nil }, set: { if !$0 { app.pairing = nil } }),
               presenting: app.pairing) { d in
            TextField("", text: $code)
            Button(Core.text("pair")) {
                let typed = code.trimmingCharacters(in: .whitespaces)
                code = ""
                if !typed.isEmpty { app.connectDevice(d, code: typed) }
            }
            Button(L("Cancel"), role: .cancel) { code = "" }
        } message: { _ in
            Text((app.pairWrong ? Core.text("pairWrong") + "\n" : "") + Core.text("pairAsk"))
        }
    }

    private var header: some View {
        HStack(spacing: 12) {
            Image(systemName: "rectangle.connected.to.line.below")
                .font(.inter(size: 22)).foregroundStyle(DZ.accent)
            VStack(alignment: .leading, spacing: 2) {
                Text(L("Connect to a Device"))
                    .font(.sectionTitle).foregroundStyle(DZ.textPri)
                Text(L("Play on another device on your network"))
                    .font(.inter(size: 12)).foregroundStyle(DZ.textSec).lineLimit(1)
                // A device that refused: said here, over the list (the window's alerts wait under the sheet).
                if let e = app.connectError {
                    Text(e).font(.inter(size: 12)).foregroundStyle(.red).lineLimit(2)
                }
            }
            Spacer()
            // Re-run discovery.
            Button { app.discoverDevices() } label: {
                Image(systemName: "arrow.clockwise").foregroundStyle(DZ.accent)
            }
            .buttonStyle(.plain).help(L("Refresh")).disabled(app.devicesLoading)
            Button(L("Done")) { app.showDevicePicker = false }
                .glassButton().tint(DZ.accent)
        }
        .padding(16)
    }

    private var content: some View {
        List {
            // This computer — local playback / disconnect from a remote device.
            SwiftUI.Section {
                deviceRow(symbol: "laptopcomputer", title: L("This computer"),
                          subtitle: L("Play here"), connected: !app.isConnectedRemote) {
                    app.disconnectDevice()
                }
            }

            SwiftUI.Section {
                if app.devicesLoading {
                    HStack(spacing: 10) {
                        ProgressView().controlSize(.small).tint(DZ.accent)
                        Text(L("Looking for devices…"))
                            .font(.inter(size: 13)).foregroundStyle(DZ.textSec)
                    }
                    .listRowBackground(Color.clear)
                } else if app.devices.isEmpty {
                    Text(L("No devices found on your network."))
                        .font(.inter(size: 13)).foregroundStyle(DZ.textSec)
                        .listRowBackground(Color.clear)
                } else {
                    ForEach(app.devices) { d in
                        deviceRow(symbol: d.symbol,
                                  title: d.name.isEmpty ? d.addr : d.name,
                                  subtitle: "\(d.typeLabel) · Purple Disc \(d.version)",
                                  connected: d.addr == app.connectedDeviceAddr) {
                            app.connectDevice(d)
                        }
                    }
                }
            } header: {
                Text(L("Devices"))
                    .font(.inter(size: 12, weight: .bold)).foregroundStyle(DZ.textSec)
            }
        }
        .listStyle(.inset)
        .scrollContentBackground(.hidden)
    }

    private func deviceRow(symbol: String, title: String, subtitle: String,
                           connected: Bool, _ action: @escaping () -> Void) -> some View {
        Button(action: action) {
            HStack(spacing: 12) {
                Image(systemName: symbol)
                    .font(.inter(size: 18))
                    .foregroundStyle(connected ? DZ.accent : DZ.textPri)
                    .frame(width: 28)
                VStack(alignment: .leading, spacing: 1) {
                    Text(title).foregroundStyle(connected ? DZ.accent : DZ.textPri).lineLimit(1)
                    Text(subtitle).font(.inter(.caption)).foregroundStyle(DZ.textSec).lineLimit(1)
                }
                Spacer()
                if connected {
                    Image(systemName: "checkmark.circle.fill").foregroundStyle(DZ.accent)
                }
            }
            .contentShape(Rectangle())
        }
        .buttonStyle(.plain)
        .listRowBackground(Color.clear)
    }
}
