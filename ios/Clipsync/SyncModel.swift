import ClipsyncCore
import Foundation
import Observation
import UIKit

@MainActor
@Observable
final class SyncModel {
    enum ConnectionState: Equatable {
        case idle
        case connecting
        case connected
        case offline
        case error(String)
    }

    struct StatusBanner: Equatable, Identifiable {
        enum Kind {
            case success
            case info
            case error
        }
        let id = UUID()
        let kind: Kind
        let text: String
    }

    private let store = SharedStore.shared
    private let openedNonces = OpenedNonces()
    private var streamTask: Task<Void, Never>?
    private var bannerTask: Task<Void, Never>?

    var isPaired: Bool = false
    var relayHost: String = ""
    var connectionState: ConnectionState = .idle
    var isSyncing: Bool = false
    var isJoining: Bool = false
    var joinError: String?
    var conflictClip: OpenedClip?
    var statusBanner: StatusBanner?
    var lastClipAt: Date?
    var lastReceivedPreview: String?
    var devices: [KnownDevice] = []

    init() {
        reloadFromStore()
    }

    var deviceName: String {
        UIDevice.current.name
    }

    private func reloadFromStore() {
        if let pairing = store.pairing {
            isPaired = true
            relayHost = URL(string: pairing.relay)?.host ?? pairing.relay
            devices = store.devices
        } else {
            isPaired = false
            relayHost = ""
            devices = []
            connectionState = .idle
            conflictClip = nil
        }
    }

    // MARK: - Lifecycle

    func onBecameActive() async {
        reloadFromStore()
        guard isPaired else { return }

        if store.consumePendingControlSync() {
            await syncClipboard()
        } else {
            // Check for an unseen clip via Option B before starting live auto-copy,
            // so opening the app never silently clobbers a fresh local iPhone copy.
            await checkRemoteSafelyOnOpen()
        }
        startForegroundStream()
    }

    func onResignedActive() {
        stopForegroundStream()
    }

    func handleControlCenterTrigger() async {
        reloadFromStore()
        guard isPaired else { return }
        _ = store.consumePendingControlSync()
        await syncClipboard()
    }

    // MARK: - Option B: Single "Sync Clipboard" action

    func syncClipboard() async {
        guard let pairing = store.pairing else {
            showBanner(.info, String(localized: "pair.first", defaultValue: "Pair with a computer first."))
            return
        }
        guard !isSyncing else { return }
        isSyncing = true
        defer { isSyncing = false }

        do {
            let remote = try await fetchAndOpenLatest(pairing: pairing)
            let pasteboard = UIPasteboard.general
            let decision = SyncDecision.decide(
                remote: remote,
                localChangeCount: pasteboard.changeCount,
                lastSyncedChangeCount: store.lastSyncedChangeCount,
                localHasStrings: pasteboard.hasStrings
            )

            switch decision {
            case let .pull(clip):
                applyPulledClip(clip)
            case .pushLocal:
                try await pushLocalClipboard(pairing: pairing)
            case let .conflict(clip):
                conflictClip = clip
            case .nothingToSync:
                showBanner(.info, String(localized: "sync.nothing", defaultValue: "Nothing to sync. Copy text on your iPhone or a computer first."))
            }
        } catch {
            showBanner(.error, error.localizedDescription)
        }
    }

    /// Used on normal app open: auto-pulls only if local clipboard hasn't changed,
    /// surfaces the Option B conflict sheet if both changed, and never auto-pushes unprompted.
    private func checkRemoteSafelyOnOpen() async {
        guard let pairing = store.pairing else { return }
        do {
            guard let remote = try await fetchAndOpenLatest(pairing: pairing) else { return }
            let pasteboard = UIPasteboard.general
            let decision = SyncDecision.decide(
                remote: remote,
                localChangeCount: pasteboard.changeCount,
                lastSyncedChangeCount: store.lastSyncedChangeCount,
                localHasStrings: pasteboard.hasStrings
            )
            switch decision {
            case let .pull(clip):
                applyPulledClip(clip)
            case let .conflict(clip):
                conflictClip = clip
            case .pushLocal, .nothingToSync:
                break
            }
        } catch {
            // Foreground SSE stream will reflect any relay connectivity errors.
        }
    }

    private func fetchAndOpenLatest(pairing: Pairing) async throws -> OpenedClip? {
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
            // Advance past an unopenable clip so it doesn't block future syncs.
            if raw.id > store.seen {
                store.seen = raw.id
            }
            throw error
        }
    }

    private func applyPulledClip(_ clip: OpenedClip) {
        UIPasteboard.general.string = clip.text
        if clip.id > store.seen {
            store.seen = clip.id
        }
        store.lastSyncedChangeCount = UIPasteboard.general.changeCount
        lastClipAt = Date()
        lastReceivedPreview = clip.text
        conflictClip = nil
        hapticSuccess()
        showBanner(.success, String(localized: "sync.copied", defaultValue: "Copied from computer"))
    }

    private func pushLocalClipboard(pairing: Pairing) async throws {
        guard let text = UIPasteboard.general.string, !text.isEmpty else {
            showBanner(.info, String(localized: "error.empty_clipboard", defaultValue: "Nothing to send: the clipboard has no text."))
            return
        }
        let id = try await RelayClient.publish(pairing: pairing, device: store.deviceID, text: text)
        if id > store.seen {
            store.seen = id
        }
        store.lastSyncedChangeCount = UIPasteboard.general.changeCount
        lastClipAt = Date()
        conflictClip = nil
        hapticSuccess()
        showBanner(.success, String(localized: "sync.sent", defaultValue: "Sent to your computers"))
    }

    // MARK: - Option B Conflict Resolution & PasteButton Send

    func acceptRemoteConflict(_ clip: OpenedClip) {
        applyPulledClip(clip)
    }

    func dismissConflict() {
        conflictClip = nil
    }

    /// Sends text obtained via SwiftUI's native `PasteButton` (zero iOS "Allow Paste" prompt).
    func sendPastedText(_ text: String) async {
        guard let pairing = store.pairing else { return }
        guard !text.isEmpty else {
            showBanner(.info, String(localized: "error.empty_clipboard", defaultValue: "Nothing to send: the clipboard has no text."))
            return
        }
        isSyncing = true
        defer { isSyncing = false }
        do {
            let id = try await RelayClient.publish(pairing: pairing, device: store.deviceID, text: text)
            if id > store.seen {
                store.seen = id
            }
            store.lastSyncedChangeCount = UIPasteboard.general.changeCount
            lastClipAt = Date()
            conflictClip = nil
            hapticSuccess()
            showBanner(.success, String(localized: "sync.sent", defaultValue: "Sent to your computers"))
        } catch {
            showBanner(.error, error.localizedDescription)
        }
    }

    // MARK: - Foreground SSE Stream

    private func startForegroundStream() {
        guard streamTask == nil, let pairing = store.pairing else { return }
        let deviceID = store.deviceID
        let profile = Profile(name: UIDevice.current.name, kind: "ios")
        let nonces = openedNonces

        streamTask = Task { [weak self] in
            var backoffSeconds: Double = 1
            while !Task.isCancelled {
                guard let self else { return }
                self.connectionState = .connecting
                let started = Date()
                do {
                    try await RelayClient.stream(
                        pairing: pairing,
                        device: deviceID,
                        profile: profile,
                        seen: self.store.seen,
                        opened: nonces,
                        onConnected: {
                            await MainActor.run {
                                self.connectionState = .connected
                            }
                        },
                        onClip: { id, result in
                            await MainActor.run {
                                self.handleStreamClip(id: id, result: result)
                            }
                        },
                        onDevices: { news in
                            await MainActor.run {
                                let nowMs = Int64((Date().timeIntervalSince1970 * 1000.0).rounded(.towardZero))
                                let merged = Devices.merge(known: self.store.devices, news: news, nowMs: nowMs)
                                self.store.devices = merged
                                self.devices = merged
                            }
                        }
                    )
                    if !Task.isCancelled {
                        self.connectionState = .offline
                    }
                } catch is CancellationError {
                    break
                } catch let err as ClipsyncError where err == .refused {
                    self.connectionState = .error(err.localizedDescription)
                    backoffSeconds = 30
                } catch {
                    if !Task.isCancelled {
                        self.connectionState = .offline
                    }
                }

                if Date().timeIntervalSince(started) > 60 {
                    backoffSeconds = 1
                }
                try? await Task.sleep(for: .seconds(backoffSeconds))
                backoffSeconds = min(backoffSeconds * 2, 30)
            }
        }
    }

    private func stopForegroundStream() {
        streamTask?.cancel()
        streamTask = nil
        let nowMs = Int64((Date().timeIntervalSince1970 * 1000.0).rounded(.towardZero))
        let offline = Devices.lostTouch(known: store.devices, nowMs: nowMs)
        store.devices = offline
        devices = offline
        connectionState = .idle
    }

    private func handleStreamClip(id: UInt64, result: Result<OpenedClip, Error>) {
        if id > store.seen {
            store.seen = id
        }
        switch result {
        case let .success(clip):
            // While the app is actively open on screen, new clips copy live.
            applyPulledClip(clip)
        case let .failure(err):
            showBanner(.error, err.localizedDescription)
        }
    }

    // MARK: - Pairing & Unpairing

    func handleIncomingURL(_ url: URL) {
        if url.scheme?.lowercased() == "clipsync", url.host?.lowercased() == "sync" {
            Task { await handleControlCenterTrigger() }
            return
        }
        if let pairing = CodePairing.parseLink(url.absoluteString) {
            completePairing(pairing)
        }
    }

    func handleScannedQRCode(_ payload: String) -> Bool {
        if let pairing = CodePairing.parseLink(payload) {
            completePairing(pairing)
            return true
        }
        return false
    }

    func join(relay: String, codeOrLink: String) async {
        let trimmed = codeOrLink.trimmingCharacters(in: .whitespacesAndNewlines)
        if let direct = CodePairing.parseLink(trimmed) {
            completePairing(direct)
            return
        }

        isJoining = true
        joinError = nil
        defer { isJoining = false }

        do {
            let pairing = try await CodePairing.join(relay: relay, code: trimmed)
            completePairing(pairing)
        } catch let err as ClipsyncError {
            joinError = err.localizedDescription
        } catch {
            let host = URL(string: relay)?.host ?? relay
            joinError = String(localized: "join.offline \(host)", defaultValue: "Can't reach \(host). Check your connection and try again.")
        }
    }

    private func completePairing(_ pairing: Pairing) {
        do {
            stopForegroundStream()
            openedNonces.reset()
            try store.savePairing(pairing)
            joinError = nil
            reloadFromStore()
            hapticSuccess()
            showBanner(.success, String(localized: "pair.done", defaultValue: "Paired"))
            startForegroundStream()
        } catch {
            joinError = error.localizedDescription
        }
    }

    func unpair() {
        let existing = store.pairing
        let deviceID = store.deviceID
        stopForegroundStream()
        openedNonces.reset()
        store.clearPairing()
        reloadFromStore()

        if let existing {
            Task.detached {
                try? await RelayClient.leave(pairing: existing, device: deviceID)
            }
        }
    }

    // MARK: - Feedback

    private func showBanner(_ kind: StatusBanner.Kind, _ text: String) {
        bannerTask?.cancel()
        statusBanner = StatusBanner(kind: kind, text: text)
        bannerTask = Task { [weak self] in
            try? await Task.sleep(for: .seconds(3.5))
            guard !Task.isCancelled else { return }
            self?.statusBanner = nil
        }
    }

    private func hapticSuccess() {
        let generator = UINotificationFeedbackGenerator()
        generator.notificationOccurred(.success)
    }
}
