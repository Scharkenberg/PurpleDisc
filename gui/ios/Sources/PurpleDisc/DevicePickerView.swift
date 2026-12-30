import SwiftUI

/// Purple Disc Connect device picker — discovers LAN peers and routes
/// playback to them (AirPlay-style, but talking to the app's own control API).
struct DevicePickerView: View {
    @EnvironmentObject private var player: PlayerController
    @Environment(\.dismiss) private var dismiss

    @State private var devices: [Device] = []
    @State private var isScanning = false
    @State private var connectingAddr: String?
    @State private var showConnectionError = false
    @State private var address = ""
    @State private var pairing: Device? // asks for the code this device shows
    @State private var pairWrong = false
    @State private var code = ""

    var body: some View {
        NavigationStack {
            List {
                Section {
                    Button {
                        Task {
                            await player.disconnect()
                            dismiss()
                        }
                    } label: {
                        HStack {
                            Image(systemName: UIDevice.current.userInterfaceIdiom == .pad ? "ipad" : "iphone")
                                .foregroundStyle(Palette.accent)
                            Text(UIDevice.current.userInterfaceIdiom == .pad ? "This iPad" : "This iPhone")
                            Spacer()
                            if player.connectedDeviceAddr.isEmpty {
                                Image(systemName: "checkmark").foregroundStyle(Palette.accent)
                            }
                        }
                    }
                    .disabled(connectingAddr != nil)
                    .accessibilityAddTraits(player.connectedDeviceAddr.isEmpty ? .isSelected : [])
                }

                Section("Nearby devices") {
                    if devices.isEmpty {
                        HStack {
                            Text(isScanning ? String(localized: "Searching…") : String(localized: "No devices found"))
                                .foregroundStyle(.secondary)
                            Spacer()
                            if isScanning {
                                ProgressView()
                            } else {
                                Button {
                                    Task { await scan() }
                                } label: {
                                    Image(systemName: "arrow.clockwise")
                                }
                                .accessibilityLabel("Retry")
                            }
                        }
                    }
                    ForEach(devices) { device in
                        Button { connect(device) } label: {
                            HStack {
                                Image(systemName: device.symbol).foregroundStyle(Palette.accent)
                                VStack(alignment: .leading) {
                                    Text(device.name)
                                    Text(device.typeLabel).font(.inter(.caption)).foregroundStyle(.secondary)
                                }
                                Spacer()
                                if connectingAddr == device.addr {
                                    ProgressView()
                                } else if player.connectedDeviceAddr == device.addr {
                                    Image(systemName: "checkmark").foregroundStyle(Palette.accent)
                                }
                            }
                        }
                        .foregroundStyle(.primary)
                        .disabled(connectingAddr != nil)
                        .accessibilityAddTraits(player.connectedDeviceAddr == device.addr ? .isSelected : [])
                    }
                }

                // Where multicast does not reach (another network, a guest Wi-Fi): a device by its address.
                Section {
                    HStack {
                        TextField("Address (host:port)", text: $address)
                            .textInputAutocapitalization(.never)
                            .autocorrectionDisabled()
                            .keyboardType(.URL)
                            .submitLabel(.go)
                            .onSubmit(connectByAddress)
                        if connectingAddr == address.trimmingCharacters(in: .whitespaces), !address.isEmpty {
                            ProgressView()
                        } else {
                            Button("Connect", action: connectByAddress)
                                .disabled(address.trimmingCharacters(in: .whitespaces).isEmpty || connectingAddr != nil)
                        }
                    }
                } header: {
                    Text("Add by address")
                }
            }
            .navigationTitle("Devices")
            .navigationBarTitleDisplayMode(.inline)
            .toolbar {
                ToolbarItem(placement: .topBarTrailing) {
                    Button("Done") { dismiss() }
                }
            }
            .task { await scan() }
            .refreshable { await scan() }
            .alert("Devices", isPresented: $showConnectionError) {
                Button("Done", role: .cancel) {}
            } message: {
                Text("Try again later.")
            }
            .alert(Text(verbatim: pairing.map { $0.name.isEmpty ? $0.addr : $0.name } ?? ""),
                   isPresented: Binding(get: { pairing != nil }, set: { if !$0 { pairing = nil } }),
                   presenting: pairing) { device in
                TextField("", text: $code).keyboardType(.numberPad)
                Button(Engine.text("pair")) {
                    let typed = code
                    code = ""
                    if !typed.isEmpty { connect(device, code: typed) }
                }
                Button("Cancel", role: .cancel) { code = "" }
            } message: { _ in
                Text(verbatim: (pairWrong ? Engine.text("pairWrong") + "\n" : "") + Engine.text("pairAsk"))
            }
        }
    }

    private func connectByAddress() {
        let addr = address.trimmingCharacters(in: .whitespaces)
        guard !addr.isEmpty, connectingAddr == nil else { return }
        connect(Device(name: addr, addr: addr, client: "", version: ""))
    }

    /// With a code it pairs first; a device that takes paired devices only asks for one.
    private func connect(_ device: Device, code: String = "") {
        Task {
            connectingAddr = device.addr
            defer { connectingAddr = nil }
            if !code.isEmpty, await !Engine.pairDevice(device.addr, code: code) {
                (pairWrong, pairing) = (true, device)
            } else if await player.connect(to: device) {
                dismiss()
            } else if Engine.connectNeedsPairing {
                (pairWrong, pairing) = (false, device)
            } else {
                showConnectionError = true
            }
        }
    }

    private func scan() async {
        isScanning = true
        devices = await Engine.discoverDevices(timeoutMs: 1200)
        isScanning = false
    }
}
