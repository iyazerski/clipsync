import ClipsyncCore
import Foundation
import Security

/// Shared persistence across the main app, Control Center widget, and Share Extension.
///
/// The 256-bit pairing secret lives in the Keychain with
/// `kSecAttrAccessibleAfterFirstUnlockThisDeviceOnly` (never backed up to iCloud).
/// Non-secret state (relay URL, device ID, cursors, known devices) lives in the App Group defaults.
enum ControlFeedbackKind: String, Sendable {
    case idle
    case copied
    case sent
    case upToDate
    case failed
}

final class SharedStore: @unchecked Sendable {
    static let shared = SharedStore()

    static let appGroupID = "group.dev.iyazerski.clipsync"
    static let syncControlKind = "dev.iyazerski.clipsync.control.sync"
    private static let keychainService = "dev.iyazerski.clipsync"
    private static let keychainSecretAccount = "pairing_secret"
    private static let keychainGroupSuffix = "dev.iyazerski.clipsync"

    private let defaults: UserDefaults
    private let lock = NSLock()

    private enum Keys {
        static let relay = "relay"
        static let deviceID = "device_id"
        static let seen = "seen"
        static let lastSyncedChangeCount = "last_synced_change_count"
        static let lastPulledChangeCount = "last_pulled_change_count"
        static let devices = "devices"
        static let pendingControlSync = "pending_control_sync"
        static let controlFeedbackKind = "control_feedback_kind"
        static let controlFeedbackAt = "control_feedback_at"
    }

    private init() {
        self.defaults = UserDefaults(suiteName: Self.appGroupID) ?? .standard
    }

    private var keychainAccessGroup: String? {
        guard let prefix = Bundle.main.object(forInfoDictionaryKey: "AppIdentifierPrefix") as? String,
              !prefix.isEmpty,
              !prefix.contains("$(")
        else {
            return nil
        }
        return prefix + Self.keychainGroupSuffix
    }

    var pairing: Pairing? {
        lock.lock()
        defer { lock.unlock() }
        guard let relay = defaults.string(forKey: Keys.relay),
              let secret = readSecret()
        else {
            return nil
        }
        return Pairing(relay: relay, secret: secret)
    }

    var isPaired: Bool {
        pairing != nil
    }

    var deviceID: String {
        lock.lock()
        defer { lock.unlock() }
        if let existing = defaults.string(forKey: Keys.deviceID), !existing.isEmpty {
            return existing
        }
        let generated = Seal.randomDeviceID(prefix: "iphone-")
        defaults.set(generated, forKey: Keys.deviceID)
        return generated
    }

    var seen: UInt64 {
        get {
            lock.lock()
            defer { lock.unlock() }
            return UInt64(max(0, defaults.integer(forKey: Keys.seen)))
        }
        set {
            lock.lock()
            defer { lock.unlock() }
            defaults.set(Int(min(newValue, UInt64(Int.max))), forKey: Keys.seen)
        }
    }

    /// The clipboard's change count after the last sync in either direction.
    var lastSyncedChangeCount: Int? {
        lock.lock()
        defer { lock.unlock() }
        return defaults.object(forKey: Keys.lastSyncedChangeCount) as? Int
    }

    /// The clipboard's change count after the last clip copied from a computer.
    var lastPulledChangeCount: Int? {
        lock.lock()
        defer { lock.unlock() }
        return defaults.object(forKey: Keys.lastPulledChangeCount) as? Int
    }

    /// Remembers a clip that was just copied from a computer (`pulled`) or sent to them.
    func recordSync(clipID: UInt64, changeCount: Int, pulled: Bool) {
        if clipID > seen {
            seen = clipID
        }
        lock.lock()
        defer { lock.unlock() }
        defaults.set(changeCount, forKey: Keys.lastSyncedChangeCount)
        if pulled {
            defaults.set(changeCount, forKey: Keys.lastPulledChangeCount)
        }
    }

    var devices: [KnownDevice] {
        get {
            lock.lock()
            defer { lock.unlock() }
            guard let data = defaults.data(forKey: Keys.devices),
                  let decoded = try? JSONDecoder().decode([KnownDevice].self, from: data)
            else {
                return []
            }
            return decoded
        }
        set {
            lock.lock()
            defer { lock.unlock() }
            if let data = try? JSONEncoder().encode(newValue) {
                defaults.set(data, forKey: Keys.devices)
            }
        }
    }

    func markPendingControlSync() {
        lock.lock()
        defer { lock.unlock() }
        defaults.set(true, forKey: Keys.pendingControlSync)
    }

    func consumePendingControlSync() -> Bool {
        lock.lock()
        defer { lock.unlock() }
        let pending = defaults.bool(forKey: Keys.pendingControlSync)
        if pending {
            defaults.set(false, forKey: Keys.pendingControlSync)
        }
        return pending
    }

    func recordControlFeedback(_ kind: ControlFeedbackKind, now: Date = Date()) {
        lock.lock()
        defer { lock.unlock() }
        defaults.set(kind.rawValue, forKey: Keys.controlFeedbackKind)
        defaults.set(now.timeIntervalSince1970, forKey: Keys.controlFeedbackAt)
    }

    /// Returns recent Control Center feedback briefly after a tap, then resets to idle.
    func activeControlFeedback(maxAge: TimeInterval = 1.5, now: Date = Date()) -> ControlFeedbackKind {
        lock.lock()
        defer { lock.unlock() }
        guard let raw = defaults.string(forKey: Keys.controlFeedbackKind),
              let kind = ControlFeedbackKind(rawValue: raw),
              kind != .idle
        else {
            return .idle
        }
        let recordedAt = defaults.double(forKey: Keys.controlFeedbackAt)
        guard recordedAt > 0, now.timeIntervalSince1970 - recordedAt < maxAge else {
            return .idle
        }
        return kind
    }

    func savePairing(_ pairing: Pairing) throws {
        let normalized = try RelayClient.normalizeRelay(pairing.relay)
        _ = try Seal(secret: pairing.secret)
        lock.lock()
        defer { lock.unlock() }
        try writeSecret(pairing.secret.trimmingCharacters(in: .whitespacesAndNewlines))
        defaults.set(normalized, forKey: Keys.relay)
        let nowMs = UInt64(max(0, Int64((Date().timeIntervalSince1970 * 1000.0).rounded(.towardZero))))
        defaults.set(Int(min(nowMs, UInt64(Int.max))), forKey: Keys.seen)
        defaults.removeObject(forKey: Keys.devices)
        defaults.removeObject(forKey: Keys.lastSyncedChangeCount)
        defaults.removeObject(forKey: Keys.lastPulledChangeCount)
    }

    func clearPairing() {
        lock.lock()
        defer { lock.unlock() }
        deleteSecret()
        defaults.removeObject(forKey: Keys.relay)
        defaults.removeObject(forKey: Keys.devices)
        defaults.removeObject(forKey: Keys.lastSyncedChangeCount)
        defaults.removeObject(forKey: Keys.lastPulledChangeCount)
    }

    // MARK: - Keychain

    private func baseQuery(includeAccessGroup: Bool) -> [String: Any] {
        var query: [String: Any] = [
            kSecClass as String: kSecClassGenericPassword,
            kSecAttrService as String: Self.keychainService,
            kSecAttrAccount as String: Self.keychainSecretAccount,
        ]
        if includeAccessGroup, let group = keychainAccessGroup {
            query[kSecAttrAccessGroup as String] = group
        }
        return query
    }

    private func readSecret() -> String? {
        for useGroup in [true, false] {
            var query = baseQuery(includeAccessGroup: useGroup)
            query[kSecReturnData as String] = true
            query[kSecMatchLimit as String] = kSecMatchLimitOne
            var item: CFTypeRef?
            let status = SecItemCopyMatching(query as CFDictionary, &item)
            if status == errSecSuccess, let data = item as? Data, let str = String(data: data, encoding: .utf8) {
                return str
            }
            if keychainAccessGroup == nil { break }
        }
        return nil
    }

    private func writeSecret(_ secret: String) throws {
        deleteSecret()
        let data = Data(secret.utf8)
        for useGroup in [true, false] {
            var query = baseQuery(includeAccessGroup: useGroup)
            query[kSecValueData as String] = data
            query[kSecAttrAccessible as String] = kSecAttrAccessibleAfterFirstUnlockThisDeviceOnly
            let status = SecItemAdd(query as CFDictionary, nil)
            if status == errSecSuccess {
                return
            }
            // If Keychain Sharing isn't enabled for a local unsigned build, fall back to the default group.
            if status != errSecMissingEntitlement || !useGroup {
                throw NSError(domain: NSOSStatusErrorDomain, code: Int(status))
            }
        }
    }

    private func deleteSecret() {
        SecItemDelete(baseQuery(includeAccessGroup: true) as CFDictionary)
        if keychainAccessGroup != nil {
            SecItemDelete(baseQuery(includeAccessGroup: false) as CFDictionary)
        }
    }
}
