import AppIntents
import ClipsyncCore
import Foundation
import UIKit
import WidgetKit

extension Notification.Name {
    static let clipsyncControlSyncRequested = Notification.Name("dev.iyazerski.clipsync.controlSyncRequested")
}

/// Shared background-first clipboard sync runner used by both the Control Center toggle
/// and the Shortcuts/Siri action.
@available(iOS 18.0, *)
enum ClipboardSyncRunner {
    static func perform<I: AppIntent>(from intent: I) async throws {
        let startedAt = ContinuousClock.now
        let store = SharedStore.shared
        guard let pairing = store.pairing else {
            try await escalateToForeground(from: intent)
            return
        }

        do {
            let remote = try await fetchAndOpenLatest(pairing: pairing, store: store)
            let localState = await MainActor.run {
                let pb = UIPasteboard.general
                return (changeCount: pb.changeCount, hasStrings: pb.hasStrings)
            }
            let decision = SyncDecision.decide(
                remote: remote,
                localChangeCount: localState.changeCount,
                lastSyncedChangeCount: store.lastSyncedChangeCount,
                localHasStrings: localState.hasStrings
            )

            switch decision {
            case let .pull(clip):
                let newChangeCount = await MainActor.run {
                    let pb = UIPasteboard.general
                    pb.string = clip.text
                    UINotificationFeedbackGenerator().notificationOccurred(.success)
                    return pb.changeCount
                }
                if clip.id > store.seen {
                    store.seen = clip.id
                }
                store.lastSyncedChangeCount = newChangeCount
                await finishWithFeedback(.copied, since: startedAt)

            case .pushLocal:
                let localText = await MainActor.run { UIPasteboard.general.string }
                if let localText, !localText.isEmpty {
                    let id = try await RelayClient.publish(pairing: pairing, device: store.deviceID, text: localText)
                    if id > store.seen {
                        store.seen = id
                    }
                    let changeCount = await MainActor.run {
                        UINotificationFeedbackGenerator().notificationOccurred(.success)
                        return UIPasteboard.general.changeCount
                    }
                    store.lastSyncedChangeCount = changeCount
                    await finishWithFeedback(.sent, since: startedAt)
                } else if localState.hasStrings {
                    // iOS blocked reading the clipboard in the background; open clipsync to finish sending.
                    try await escalateToForeground(from: intent)
                } else {
                    await finishWithFeedback(.upToDate, since: startedAt)
                }

            case .conflict:
                try await escalateToForeground(from: intent)

            case .nothingToSync:
                await finishWithFeedback(.upToDate, since: startedAt)
            }
        } catch {
            await finishWithFeedback(.failed, since: startedAt)
        }
    }

    private static func fetchAndOpenLatest(pairing: Pairing, store: SharedStore) async throws -> OpenedClip? {
        guard let raw = try await RelayClient.fetchLatest(
            pairing: pairing,
            device: store.deviceID,
            seen: store.seen
        ) else {
            return nil
        }
        let seal = try Seal(secret: pairing.secret)
        do {
            return try seal.open(sealed: raw.sealed, opened: OpenedNonces(), id: raw.id)
        } catch {
            if raw.id > store.seen {
                store.seen = raw.id
            }
            throw error
        }
    }

    private static func finishWithFeedback(_ kind: ControlFeedbackKind, since startedAt: ContinuousClock.Instant) async {
        SharedStore.shared.recordControlFeedback(kind)
        ControlCenter.shared.reloadControls(ofKind: SharedStore.syncControlKind)
        // Target a consistent ~850 ms total tap-to-reset duration regardless of network latency,
        // with a 250 ms floor so the settled checkmark/warning stays readable.
        let elapsed = ContinuousClock.now - startedAt
        let remaining = Duration.milliseconds(850) - elapsed
        let hold = remaining > .milliseconds(250) ? remaining : .milliseconds(250)
        try? await Task.sleep(for: hold)
        SharedStore.shared.recordControlFeedback(.idle)
        ControlCenter.shared.reloadControls(ofKind: SharedStore.syncControlKind)
    }

    private static func escalateToForeground<I: AppIntent>(from intent: I) async throws {
        SharedStore.shared.recordControlFeedback(.idle)
        SharedStore.shared.markPendingControlSync()
        if #available(iOS 26.0, *) {
            try await intent.continueInForeground(alwaysConfirm: false)
        }
        await MainActor.run {
            NotificationCenter.default.post(name: .clipsyncControlSyncRequested, object: nil)
        }
    }
}

/// Control Center toggle intent so Control Center immediately plays the native lit-up toggle
/// animation, displays the status pill, and refreshes via `ControlValueProvider`.
@available(iOS 18.0, *)
struct ControlSyncToggleIntent: SetValueIntent {
    static let title: LocalizedStringResource = "Sync Clipboard"
    static let description = IntentDescription("Sync your clipboard with your computers.")
    static let openAppWhenRun: Bool = false
    static let isDiscoverable: Bool = false

    @available(iOS 26.0, *)
    static var supportedModes: IntentModes { [.background, .foreground(.dynamic)] }

    @Parameter(title: "Sync Clipboard")
    var value: Bool

    init() {
        self.value = true
    }

    init(value: Bool) {
        self.value = value
    }

    func perform() async throws -> some IntentResult {
        try await ClipboardSyncRunner.perform(from: self)
        return .result()
    }
}

/// Siri / Shortcuts action for syncing the clipboard.
@available(iOS 18.0, *)
struct SyncClipboardIntent: AppIntent {
    static let title: LocalizedStringResource = "Sync Clipboard"
    static let description = IntentDescription("Sync your clipboard with your computers.")
    static let openAppWhenRun: Bool = false
    static let isDiscoverable: Bool = true

    @available(iOS 26.0, *)
    static var supportedModes: IntentModes { [.background, .foreground(.dynamic)] }

    func perform() async throws -> some IntentResult {
        try await ClipboardSyncRunner.perform(from: self)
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
