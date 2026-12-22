import AppIntents
import ClipsyncCore
import Foundation

extension Notification.Name {
    static let clipsyncControlSyncRequested = Notification.Name("dev.iyazerski.clipsync.controlSyncRequested")
}

@available(iOS 18.0, *)
enum ClipsyncControlTarget: String, AppEnum {
    case sync

    static let typeDisplayRepresentation: TypeDisplayRepresentation = "Sync Clipboard"
    static let caseDisplayRepresentations: [ClipsyncControlTarget: DisplayRepresentation] = [
        .sync: "Sync Clipboard",
    ]
}

/// Single localized Control Center / Lock Screen / Action Button action.
/// Conforms to `OpenIntent` (and `supportedModes = .foreground(.immediate)` on iOS 26+)
/// so Control Center animates, dismisses, and brings clipsync to the foreground.
@available(iOS 18.0, *)
struct SyncClipboardIntent: OpenIntent {
    static let title: LocalizedStringResource = "Sync Clipboard"
    static let description = IntentDescription("Sync your clipboard with your computers.")
    static let isDiscoverable: Bool = true

    @Parameter(title: "Sync Clipboard", default: .sync)
    var target: ClipsyncControlTarget

    @available(iOS 26.0, *)
    static var supportedModes: IntentModes { .foreground(.immediate) }

    init() {
        self.target = .sync
    }

    init(target: ClipsyncControlTarget) {
        self.target = target
    }

    func perform() async throws -> some IntentResult {
        SharedStore.shared.markPendingControlSync()
        await MainActor.run {
            NotificationCenter.default.post(name: .clipsyncControlSyncRequested, object: nil)
        }
        return .result()
    }
}

/// Optional Shortcuts action: sends text in the background without opening the app.
@available(iOS 18.0, *)
struct SendTextToClipsyncIntent: AppIntent {
    static let title: LocalizedStringResource = "Send Text to Computers"
    static let description = IntentDescription("Encrypt and send text to your paired devices.")
    static let openAppWhenRun: Bool = false

    @Parameter(title: "Text")
    var text: String

    func perform() async throws -> some IntentResult {
        let store = SharedStore.shared
        guard let pairing = store.pairing else {
            throw ClipsyncError.refused
        }
        guard !text.isEmpty else {
            throw ClipsyncError.emptyClipboard
        }
        let id = try await RelayClient.publish(pairing: pairing, device: store.deviceID, text: text)
        if id > store.seen {
            store.seen = id
        }
        return .result()
    }
}

/// Optional Shortcuts action: fetches the latest unseen clip in the background and returns it.
@available(iOS 18.0, *)
struct GetLatestClipIntent: AppIntent {
    static let title: LocalizedStringResource = "Get Latest Clip"
    static let description = IntentDescription("Fetch the latest clip copied on your paired devices.")
    static let openAppWhenRun: Bool = false

    func perform() async throws -> some IntentResult & ReturnsValue<String?> {
        let store = SharedStore.shared
        guard let pairing = store.pairing else {
            throw ClipsyncError.refused
        }
        guard let remote = try await RelayClient.fetchLatest(
            pairing: pairing,
            device: store.deviceID,
            seen: store.seen
        ) else {
            return .result(value: nil)
        }
        let seal = try Seal(secret: pairing.secret)
        let opened = try seal.open(sealed: remote.sealed, opened: OpenedNonces(), id: remote.id)
        if remote.id > store.seen {
            store.seen = remote.id
        }
        return .result(value: opened.text)
    }
}

@available(iOS 18.0, *)
struct ClipsyncShortcuts: AppShortcutsProvider {
    static var appShortcuts: [AppShortcut] {
        AppShortcut(
            intent: SyncClipboardIntent(),
            phrases: [
                "Sync clipboard with \(.applicationName)",
                "\(.applicationName) sync clipboard",
            ],
            shortTitle: "Sync Clipboard",
            systemImageName: "arrow.trianglehead.2.clockwise.rotate.90"
        )
    }
}
