import AppIntents
import ClipsyncCore
import Foundation
import UIKit
import WidgetKit

extension Notification.Name {
    static let clipsyncControlSyncRequested = Notification.Name("dev.iyazerski.clipsync.controlSyncRequested")
}

/// Single localized Control Center / Lock Screen / Action Button action.
/// Runs in the background first so Control Center shows live visual feedback without leaving
/// the current app, and escalates to foreground only when UI or foreground pasteboard access is needed.
@available(iOS 18.0, *)
struct SyncClipboardIntent: AppIntent {
    static let title: LocalizedStringResource = "Sync Clipboard"
    static let description = IntentDescription("Sync your clipboard with your computers.")
    static let openAppWhenRun: Bool = false
    static let isDiscoverable: Bool = true

    @available(iOS 26.0, *)
    static var supportedModes: IntentModes { [.background, .foreground(.dynamic)] }

    func perform() async throws -> some IntentResult {
        let store = SharedStore.shared
        guard let pairing = store.pairing else {
            try await escalateToForeground()
            return .result()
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
                finishWithFeedback(.copied)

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
                    finishWithFeedback(.sent)
                } else if localState.hasStrings {
                    // iOS blocked reading the clipboard in the background; open clipsync to finish sending.
                    try await escalateToForeground()
                } else {
                    finishWithFeedback(.upToDate)
                }

            case .conflict:
                try await escalateToForeground()

            case .nothingToSync:
                finishWithFeedback(.upToDate)
            }
        } catch {
            finishWithFeedback(.failed)
        }

        return .result()
    }

    private func fetchAndOpenLatest(pairing: Pairing, store: SharedStore) async throws -> OpenedClip? {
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

    private func finishWithFeedback(_ kind: ControlFeedbackKind) {
        SharedStore.shared.recordControlFeedback(kind)
        ControlCenter.shared.reloadControls(ofKind: SharedStore.syncControlKind)
    }

    private func escalateToForeground() async throws {
        SharedStore.shared.recordControlFeedback(.idle)
        SharedStore.shared.markPendingControlSync()
        if #available(iOS 26.0, *) {
            try await continueInForeground(alwaysConfirm: false)
        }
        await MainActor.run {
            NotificationCenter.default.post(name: .clipsyncControlSyncRequested, object: nil)
        }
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
