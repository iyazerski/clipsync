import CryptoKit
import Foundation

public struct Profile: Codable, Equatable, Sendable {
    public let name: String
    /// Device kind: "mac", "windows", "linux", "android", or "ios".
    public let kind: String

    public init(name: String, kind: String) {
        self.name = name
        self.kind = kind
    }
}

public struct OpenedClip: Equatable, Sendable {
    public let id: UInt64
    public let text: String
    public let sealedAt: Date

    public init(id: UInt64 = 0, text: String, sealedAt: Date) {
        self.id = id
        self.text = text
        self.sealedAt = sealedAt
    }
}

public enum ClipsyncError: Error, Equatable, Sendable {
    case invalidSecret
    case invalidRelay
    case invalidCode
    case wrongCode
    case codeGone
    case refused
    case relayStatus(Int)
    case unexpectedResponse
    case tooLong
    case emptyClipboard
    case invalidClipFormat(UInt8?)
    case invalidClipEncoding
    case clipTooShort
    case wrongSecret
    case clipOutsideWindow(seconds: Int)
    case clipReplayed
    case invalidClipText
}

/// Replay cache kept across syncs so the same clip cannot be opened twice.
public final class OpenedNonces: @unchecked Sendable {
    private let lock = NSLock()
    private var entries: [Data: UInt64] = [:]

    public init() {}

    func checkAndInsert(nonce: Data, stampMs: UInt64, nowMs: UInt64, maxAgeMs: UInt64) -> Bool {
        lock.lock()
        defer { lock.unlock() }
        entries = entries.filter { _, at in
            let diff = nowMs >= at ? nowMs - at : at - nowMs
            return diff <= maxAgeMs
        }
        if entries[nonce] != nil {
            return false
        }
        entries[nonce] = stampMs
        return true
    }

    public func reset() {
        lock.lock()
        defer { lock.unlock() }
        entries.removeAll()
    }
}

/// End-to-end encryption for clips and device profiles, matching `internal/client/seal.go`.
public struct Seal: Sendable {
    public static let clipVersion: UInt8 = 2
    public static let profileVersion: UInt8 = 1
    public static let nonceSize = 12
    public static let tagSize = 16
    public static let stampSize = 8
    public static let headerSize = 1 + nonceSize
    public static let maxAgeMs: UInt64 = 5 * 60 * 1000
    public static let maxTextBytes = 256 * 1024
    public static let maxSealedLength = (maxTextBytes + 64) * 4 / 3 + 4
    public static let maxProfileLength = 1024
    public static let maxProfileNameLength = 64
    public static let maxProfileKindLength = 16

    public let token: String
    private let clipKey: SymmetricKey
    private let profileKey: SymmetricKey

    public init(secret: String) throws {
        let trimmed = secret.trimmingCharacters(in: .whitespacesAndNewlines)
        guard let raw = Base64URL.decode(trimmed), raw.count == 32 else {
            throw ClipsyncError.invalidSecret
        }
        let master = SymmetricKey(data: raw)
        let derive: (String) -> Data = { label in
            Data(HMAC<SHA256>.authenticationCode(for: Data(label.utf8), using: master))
        }
        self.token = Base64URL.encode(derive("clipsync/token"))
        self.clipKey = SymmetricKey(data: derive("clipsync/key"))
        self.profileKey = SymmetricKey(data: derive("clipsync/profile"))
    }

    public static func randomBytes(_ count: Int) -> Data {
        var bytes = [UInt8](repeating: 0, count: count)
        for i in bytes.indices {
            bytes[i] = UInt8.random(in: 0...255)
        }
        return Data(bytes)
    }

    public static func randomDeviceID(prefix: String = "iphone-") -> String {
        prefix + Base64URL.encode(randomBytes(9))
    }

    public func seal(text: String, now: Date = Date(), nonce: Data? = nil) throws -> String {
        let textBytes = Data(text.utf8)
        if textBytes.count > Self.maxTextBytes {
            throw ClipsyncError.tooLong
        }
        let rawNonce = nonce ?? Self.randomBytes(Self.nonceSize)
        let gcmNonce = try AES.GCM.Nonce(data: rawNonce)
        var plaintext = Data(capacity: Self.stampSize + textBytes.count)
        let ms = UInt64(max(0, Int64((now.timeIntervalSince1970 * 1000.0).rounded(.towardZero))))
        var be = ms.bigEndian
        withUnsafeBytes(of: &be) { plaintext.append(contentsOf: $0) }
        plaintext.append(textBytes)

        let box = try AES.GCM.seal(plaintext, using: clipKey, nonce: gcmNonce)
        var wire = Data(capacity: Self.headerSize + box.ciphertext.count + Self.tagSize)
        wire.append(Self.clipVersion)
        wire.append(rawNonce)
        wire.append(box.ciphertext)
        wire.append(box.tag)
        return Base64URL.encode(wire)
    }

    public func open(
        sealed: String,
        opened: OpenedNonces,
        now: Date = Date(),
        id: UInt64 = 0
    ) throws -> OpenedClip {
        guard sealed.utf8.count <= Self.maxSealedLength else {
            throw ClipsyncError.tooLong
        }
        guard let wire = Base64URL.decode(sealed) else {
            throw ClipsyncError.invalidClipEncoding
        }
        guard wire.count >= Self.headerSize + Self.stampSize + Self.tagSize else {
            throw ClipsyncError.clipTooShort
        }
        let version = wire[wire.startIndex]
        guard version == Self.clipVersion else {
            throw ClipsyncError.invalidClipFormat(version)
        }
        let nonceData = wire.subdata(in: 1..<Self.headerSize)
        let ciphertextEnd = wire.count - Self.tagSize
        let ciphertext = wire.subdata(in: Self.headerSize..<ciphertextEnd)
        let tag = wire.subdata(in: ciphertextEnd..<wire.count)

        let plaintext: Data
        do {
            let box = try AES.GCM.SealedBox(
                nonce: try AES.GCM.Nonce(data: nonceData),
                ciphertext: ciphertext,
                tag: tag
            )
            plaintext = try AES.GCM.open(box, using: clipKey)
        } catch {
            throw ClipsyncError.wrongSecret
        }

        let stampMs = plaintext.prefix(Self.stampSize).reduce(UInt64(0)) { ($0 << 8) | UInt64($1) }
        let nowMs = UInt64(max(0, Int64((now.timeIntervalSince1970 * 1000.0).rounded(.towardZero))))
        let diffMs = nowMs >= stampMs ? nowMs - stampMs : stampMs - nowMs
        if diffMs > Self.maxAgeMs {
            throw ClipsyncError.clipOutsideWindow(seconds: Int(diffMs / 1000))
        }
        guard opened.checkAndInsert(nonce: nonceData, stampMs: stampMs, nowMs: nowMs, maxAgeMs: Self.maxAgeMs) else {
            throw ClipsyncError.clipReplayed
        }

        let textData = plaintext.dropFirst(Self.stampSize)
        guard textData.count <= Self.maxTextBytes, let text = String(data: textData, encoding: .utf8) else {
            throw ClipsyncError.invalidClipText
        }
        return OpenedClip(id: id, text: text, sealedAt: Date(timeIntervalSince1970: Double(stampMs) / 1000.0))
    }

    /// Seals a device profile bound to `device` as AAD so the relay cannot forge or swap profiles.
    public func sealProfile(device: String, profile: Profile, nonce: Data? = nil) throws -> String {
        let printableScalars = profile.name.unicodeScalars.filter { scalar in
            !CharacterSet.controlCharacters.contains(scalar)
                && scalar.properties.generalCategory != .format
                && scalar.properties.generalCategory != .unassigned
                && scalar.properties.generalCategory != .privateUse
        }
        let capped = String(String.UnicodeScalarView(printableScalars.prefix(Self.maxProfileNameLength)))
            .trimmingCharacters(in: .whitespacesAndNewlines)
        let clean = Profile(name: capped, kind: profile.kind)
        let plain = try JSONEncoder().encode(clean)

        let rawNonce = nonce ?? Self.randomBytes(Self.nonceSize)
        let box = try AES.GCM.seal(
            plain,
            using: profileKey,
            nonce: try AES.GCM.Nonce(data: rawNonce),
            authenticating: Data(device.utf8)
        )
        var wire = Data(capacity: Self.headerSize + box.ciphertext.count + Self.tagSize)
        wire.append(Self.profileVersion)
        wire.append(rawNonce)
        wire.append(box.ciphertext)
        wire.append(box.tag)
        return Base64URL.encode(wire)
    }

    public func openProfile(device: String, sealed: String) -> Profile? {
        guard sealed.utf8.count <= Self.maxProfileLength,
              let wire = Base64URL.decode(sealed),
              wire.count >= Self.headerSize + Self.tagSize,
              wire[wire.startIndex] == Self.profileVersion
        else {
            return nil
        }
        let nonceData = wire.subdata(in: 1..<Self.headerSize)
        let ciphertextEnd = wire.count - Self.tagSize
        let ciphertext = wire.subdata(in: Self.headerSize..<ciphertextEnd)
        let tag = wire.subdata(in: ciphertextEnd..<wire.count)

        guard let nonce = try? AES.GCM.Nonce(data: nonceData),
              let box = try? AES.GCM.SealedBox(nonce: nonce, ciphertext: ciphertext, tag: tag),
              let plain = try? AES.GCM.open(box, using: profileKey, authenticating: Data(device.utf8)),
              let profile = try? JSONDecoder().decode(Profile.self, from: plain),
              profile.name.unicodeScalars.count <= Self.maxProfileNameLength,
              profile.kind.utf8.count <= Self.maxProfileKindLength
        else {
            return nil
        }
        return profile
    }
}
