import ClipsyncCore
import SwiftUI
import UIKit

struct ContentView: View {
    @Bindable var model: SyncModel
    @State private var showUnpairConfirm = false
    @State private var showScanner = false

    var body: some View {
        NavigationStack {
            Group {
                if model.isPaired {
                    PairedView(model: model)
                } else {
                    UnpairedView(model: model, showScanner: $showScanner)
                }
            }
            .navigationTitle("clipsync")
            .toolbar {
                if model.isPaired {
                    ToolbarItem(placement: .topBarTrailing) {
                        Menu {
                            Button(role: .destructive) {
                                showUnpairConfirm = true
                            } label: {
                                Label("Unpair", systemImage: "link.badge.plus")
                            }
                        } label: {
                            Image(systemName: "ellipsis.circle")
                        }
                    }
                }
            }
            .alert("Unpair this iPhone?", isPresented: $showUnpairConfirm) {
                Button("Cancel", role: .cancel) {}
                Button("Unpair", role: .destructive) {
                    model.unpair()
                }
            } message: {
                Text("Sync stops here. To pair again, use Add device in clipsync on a computer.")
            }
            .sheet(isPresented: $showScanner) {
                QRScannerView { payload in
                    model.handleScannedQRCode(payload)
                }
            }
            .sheet(item: Binding(
                get: { model.conflictClip.map(ConflictItem.init) },
                set: { if $0 == nil { model.dismissConflict() } }
            )) { item in
                ConflictSheet(
                    clip: item.clip,
                    onCopyRemote: { model.acceptRemoteConflict(item.clip) },
                    onSendLocal: { text in
                        Task { await model.sendPastedText(text) }
                    },
                    onCancel: { model.dismissConflict() }
                )
                .presentationDetents([.medium])
            }
        }
    }
}

private struct ConflictItem: Identifiable {
    let clip: OpenedClip
    var id: UInt64 { clip.id }
}

// MARK: - Paired Screen

private struct PairedView: View {
    @Bindable var model: SyncModel

    var body: some View {
        List {
            if let banner = model.statusBanner {
                Section {
                    BannerRow(banner: banner)
                }
                .listRowInsets(EdgeInsets())
                .listRowBackground(Color.clear)
            }

            Section {
                StatusCard(model: model)
                    .listRowInsets(EdgeInsets(top: 8, leading: 16, bottom: 8, trailing: 16))
            }

            Section {
                Button {
                    Task { await model.syncClipboard() }
                } label: {
                    HStack {
                        Spacer()
                        if model.isSyncing {
                            ProgressView()
                                .tint(.white)
                        } else {
                            Label("Sync Clipboard", systemImage: "doc.on.clipboard")
                                .font(.headline)
                        }
                        Spacer()
                    }
                    .padding(.vertical, 6)
                }
                .buttonStyle(.borderedProminent)
                .disabled(model.isSyncing)
                .listRowInsets(EdgeInsets(top: 4, leading: 0, bottom: 4, trailing: 0))
                .listRowBackground(Color.clear)

                HStack {
                    VStack(alignment: .leading, spacing: 2) {
                        Text("Send clipboard directly")
                            .font(.subheadline.weight(.medium))
                        Text("Skips the iOS Allow Paste prompt")
                            .font(.caption)
                            .foregroundStyle(.secondary)
                    }
                    Spacer()
                    PasteButton(payloadType: String.self) { strings in
                        if let text = strings.first {
                            Task { await model.sendPastedText(text) }
                        }
                    }
                    .buttonBorderShape(.capsule)
                }
            } footer: {
                Text("Pulls automatically if a computer copied recently, sends if only this iPhone has text, and asks if both changed.")
            }

            if let preview = model.lastReceivedPreview, !preview.isEmpty {
                Section("Last received") {
                    Text(preview)
                        .font(.callout)
                        .lineLimit(4)
                        .textSelection(.enabled)
                }
            }

            Section("Your devices") {
                DeviceRow(
                    icon: "iphone",
                    name: model.deviceName,
                    subtitle: "iOS",
                    online: model.connectionState == .connected,
                    badge: String(localized: "devices.this_device", defaultValue: "This device")
                )

                if model.devices.isEmpty {
                    Text("Your other devices show up here once they connect.")
                        .font(.footnote)
                        .foregroundStyle(.secondary)
                } else {
                    ForEach(model.devices) { device in
                        DeviceRow(
                            icon: iconName(for: device.kind),
                            name: device.name,
                            subtitle: deviceSubtitle(device),
                            online: device.online && model.connectionState == .connected,
                            badge: nil
                        )
                    }
                }
            }

            Section("Ways to sync") {
                Label {
                    VStack(alignment: .leading, spacing: 2) {
                        Text("Control Center & Action Button")
                            .font(.subheadline.weight(.medium))
                        Text("Add the Sync Clipboard control for one-tap access from anywhere.")
                            .font(.caption)
                            .foregroundStyle(.secondary)
                    }
                } icon: {
                    Image(systemName: "switch.2")
                        .foregroundStyle(.tint)
                }

                Label {
                    VStack(alignment: .leading, spacing: 2) {
                        Text("Share menu")
                            .font(.subheadline.weight(.medium))
                        Text("Share text or links to clipsync from any app without opening it.")
                            .font(.caption)
                            .foregroundStyle(.secondary)
                    }
                } icon: {
                    Image(systemName: "square.and.arrow.up")
                        .foregroundStyle(.tint)
                }

                Button {
                    if let url = URL(string: UIApplication.openSettingsURLString) {
                        UIApplication.shared.open(url)
                    }
                } label: {
                    Label {
                        VStack(alignment: .leading, spacing: 2) {
                            Text("Allow Paste in Settings")
                                .font(.subheadline.weight(.medium))
                                .foregroundStyle(.primary)
                            Text("Set Paste from Other Apps to Allow to stop iOS asking when sending from Control Center.")
                                .font(.caption)
                                .foregroundStyle(.secondary)
                        }
                    } icon: {
                        Image(systemName: "gearshape")
                            .foregroundStyle(.tint)
                    }
                }
            }
        }
        .listStyle(.insetGrouped)
    }

    private func iconName(for kind: String) -> String {
        switch kind {
        case "mac": return "laptopcomputer"
        case "windows", "linux": return "desktopcomputer"
        case "android": return "smartphone"
        case "ios": return "iphone"
        default: return "laptopcomputer"
        }
    }

    private func kindLabel(for kind: String) -> String {
        switch kind {
        case "mac": return "macOS"
        case "windows": return "Windows"
        case "linux": return "Linux"
        case "android": return "Android"
        case "ios": return "iOS"
        default: return kind
        }
    }

    private func deviceSubtitle(_ device: KnownDevice) -> String {
        let kind = kindLabel(for: device.kind)
        if device.online && model.connectionState == .connected {
            return "\(kind) · " + String(localized: "device.online", defaultValue: "Online")
        }
        let relative = RelativeDateTimeFormatter().localizedString(for: device.seenDate, relativeTo: Date())
        return "\(kind) · " + String(localized: "device.seen \(relative)", defaultValue: "Last seen \(relative)")
    }
}

private struct StatusCard: View {
    let model: SyncModel

    var body: some View {
        HStack(spacing: 14) {
            ZStack {
                Circle()
                    .fill(tint.opacity(0.16))
                    .frame(width: 44, height: 44)
                if model.connectionState == .connecting {
                    ProgressView()
                } else {
                    Image(systemName: symbol)
                        .font(.title3.weight(.semibold))
                        .foregroundStyle(tint)
                }
            }
            VStack(alignment: .leading, spacing: 2) {
                Text(title)
                    .font(.headline)
                Text(detail)
                    .font(.caption)
                    .foregroundStyle(.secondary)
            }
            Spacer()
        }
        .padding(.vertical, 4)
    }

    private var tint: Color {
        switch model.connectionState {
        case .connected: return .green
        case .connecting, .idle: return .accentColor
        case .offline: return .orange
        case .error: return .red
        }
    }

    private var symbol: String {
        switch model.connectionState {
        case .connected: return "checkmark.circle.fill"
        case .connecting, .idle: return "arrow.triangle.2.circlepath"
        case .offline: return "wifi.slash"
        case .error: return "exclamationmark.triangle.fill"
        }
    }

    private var title: String {
        switch model.connectionState {
        case .connected: return String(localized: "status.connected", defaultValue: "Connected")
        case .connecting, .idle: return String(localized: "status.connecting", defaultValue: "Connecting…")
        case .offline: return String(localized: "status.offline", defaultValue: "Offline")
        case .error: return String(localized: "status.error", defaultValue: "Not syncing")
        }
    }

    private var detail: String {
        switch model.connectionState {
        case let .error(message):
            return message
        case .connected:
            if let last = model.lastClipAt {
                let time = last.formatted(date: .omitted, time: .shortened)
                return String(localized: "status.last_clip \(time)", defaultValue: "Last synced at \(time)")
            }
            return model.relayHost
        case .connecting, .idle:
            return model.relayHost
        case .offline:
            return String(localized: "status.retrying", defaultValue: "Retrying soon")
        }
    }
}

private struct DeviceRow: View {
    let icon: String
    let name: String
    let subtitle: String
    let online: Bool
    let badge: String?

    var body: some View {
        HStack(spacing: 12) {
            Image(systemName: icon)
                .font(.title3)
                .foregroundStyle(online ? Color.accentColor : Color.secondary)
                .frame(width: 28)

            VStack(alignment: .leading, spacing: 2) {
                Text(name)
                    .font(.body.weight(.medium))
                    .lineLimit(1)
                HStack(spacing: 5) {
                    if online {
                        Circle()
                            .fill(.green)
                            .frame(width: 7, height: 7)
                    }
                    Text(subtitle)
                        .font(.caption)
                        .foregroundStyle(.secondary)
                }
            }

            Spacer()

            if let badge {
                Text(badge)
                    .font(.caption2.weight(.medium))
                    .padding(.horizontal, 8)
                    .padding(.vertical, 4)
                    .background(Color.secondary.opacity(0.14), in: Capsule())
            }
        }
    }
}

private struct BannerRow: View {
    let banner: SyncModel.StatusBanner

    var body: some View {
        HStack(spacing: 10) {
            Image(systemName: icon)
                .foregroundStyle(color)
            Text(banner.text)
                .font(.subheadline.weight(.medium))
            Spacer()
        }
        .padding(.horizontal, 14)
        .padding(.vertical, 10)
        .background(color.opacity(0.12), in: RoundedRectangle(cornerRadius: 12, style: .continuous))
    }

    private var color: Color {
        switch banner.kind {
        case .success: return .green
        case .info: return .accentColor
        case .error: return .red
        }
    }

    private var icon: String {
        switch banner.kind {
        case .success: return "checkmark.circle.fill"
        case .info: return "info.circle.fill"
        case .error: return "exclamationmark.triangle.fill"
        }
    }
}

// MARK: - Option B Conflict Sheet

private struct ConflictSheet: View {
    let clip: OpenedClip
    let onCopyRemote: () -> Void
    let onSendLocal: (String) -> Void
    let onCancel: () -> Void

    var body: some View {
        NavigationStack {
            VStack(spacing: 18) {
                VStack(alignment: .leading, spacing: 8) {
                    HStack {
                        Label("From your computer", systemImage: "desktopcomputer")
                            .font(.subheadline.weight(.semibold))
                            .foregroundStyle(.secondary)
                        Spacer()
                        Text(RelativeDateTimeFormatter().localizedString(for: clip.sealedAt, relativeTo: Date()))
                            .font(.caption)
                            .foregroundStyle(.secondary)
                    }

                    Text(clip.text)
                        .font(.body)
                        .lineLimit(4)
                        .frame(maxWidth: .infinity, alignment: .leading)
                }
                .padding(14)
                .background(Color(uiColor: .secondarySystemBackground), in: RoundedRectangle(cornerRadius: 14, style: .continuous))

                VStack(spacing: 12) {
                    Button {
                        onCopyRemote()
                    } label: {
                        Label("Copy from computer", systemImage: "doc.on.clipboard")
                            .font(.headline)
                            .frame(maxWidth: .infinity)
                            .padding(.vertical, 8)
                    }
                    .buttonStyle(.borderedProminent)

                    HStack {
                        Text("Or send what's on this iPhone:")
                            .font(.subheadline)
                            .foregroundStyle(.secondary)
                        Spacer()
                        PasteButton(payloadType: String.self) { strings in
                            if let text = strings.first {
                                onSendLocal(text)
                            }
                        }
                        .buttonBorderShape(.capsule)
                    }
                    .padding(.top, 4)
                }

                Spacer()
            }
            .padding(20)
            .navigationTitle("Both clipboards changed")
            .navigationBarTitleDisplayMode(.inline)
            .toolbar {
                ToolbarItem(placement: .cancellationAction) {
                    Button("Cancel", action: onCancel)
                }
            }
        }
    }
}

// MARK: - Unpaired Onboarding Screen

private struct UnpairedView: View {
    @Bindable var model: SyncModel
    @Binding var showScanner: Bool

    @State private var showManual = false
    @State private var code = ""
    @State private var relay = RelayClient.defaultRelay

    var body: some View {
        ScrollView {
            VStack(spacing: 24) {
                VStack(spacing: 10) {
                    Image(systemName: "qrcode.viewfinder")
                        .font(.system(size: 56))
                        .foregroundStyle(.tint)
                        .padding(.top, 16)

                    Text("Pair with your computers")
                        .font(.title2.bold())
                        .multilineTextAlignment(.center)

                    Text("Encrypted end-to-end. Sync your clipboard across Mac, Windows, Linux, Android, and iPhone.")
                        .font(.subheadline)
                        .foregroundStyle(.secondary)
                        .multilineTextAlignment(.center)
                }

                VStack(alignment: .leading, spacing: 12) {
                    StepRow(number: 1, title: "Open clipsync on a computer and click Add device", detail: "It shows a QR code and a pairing code.")
                    StepRow(number: 2, title: "Scan the QR code below", detail: "Or enter the code manually if you prefer.")
                }
                .padding(16)
                .background(Color(uiColor: .secondarySystemBackground), in: RoundedRectangle(cornerRadius: 16, style: .continuous))

                Button {
                    showScanner = true
                } label: {
                    Label("Scan QR Code", systemImage: "qrcode.viewfinder")
                        .font(.headline)
                        .frame(maxWidth: .infinity)
                        .padding(.vertical, 8)
                }
                .buttonStyle(.borderedProminent)

                if !showManual {
                    Button("Enter a code") {
                        withAnimation { showManual = true }
                    }
                    .buttonStyle(.bordered)
                } else {
                    VStack(spacing: 12) {
                        TextField("Code (e.g. 42 183 059)", text: $code)
                            .textFieldStyle(.roundedBorder)
                            .textInputAutocapitalization(.never)
                            .autocorrectionDisabled()
                            .keyboardType(.asciiCapable)
                            .onChange(of: code) { _, _ in model.joinError = nil }

                        TextField("Relay URL", text: $relay)
                            .textFieldStyle(.roundedBorder)
                            .textInputAutocapitalization(.never)
                            .autocorrectionDisabled()
                            .keyboardType(.URL)
                            .onChange(of: relay) { _, _ in model.joinError = nil }

                        if let error = model.joinError {
                            Text(error)
                                .font(.footnote)
                                .foregroundStyle(.red)
                                .frame(maxWidth: .infinity, alignment: .leading)
                        }

                        Button {
                            Task { await model.join(relay: relay, codeOrLink: code) }
                        } label: {
                            HStack {
                                if model.isJoining {
                                    ProgressView()
                                        .tint(.white)
                                }
                                Text(model.isJoining ? "Pairing…" : "Pair")
                                    .font(.headline)
                            }
                            .frame(maxWidth: .infinity)
                            .padding(.vertical, 6)
                        }
                        .buttonStyle(.borderedProminent)
                        .disabled(model.isJoining || code.trimmingCharacters(in: .whitespaces).isEmpty || relay.trimmingCharacters(in: .whitespaces).isEmpty)
                    }
                    .padding(16)
                    .background(Color(uiColor: .secondarySystemBackground), in: RoundedRectangle(cornerRadius: 16, style: .continuous))
                }
            }
            .padding(20)
        }
    }
}

private struct StepRow: View {
    let number: Int
    let title: String
    let detail: String

    var body: some View {
        HStack(alignment: .top, spacing: 12) {
            Text("\(number)")
                .font(.subheadline.bold())
                .foregroundStyle(.white)
                .frame(width: 26, height: 26)
                .background(Color.accentColor, in: Circle())

            VStack(alignment: .leading, spacing: 2) {
                Text(title)
                    .font(.subheadline.weight(.semibold))
                Text(detail)
                    .font(.caption)
                    .foregroundStyle(.secondary)
            }
        }
    }
}
