import CryptoKit
import Foundation

public struct Pairing: Codable, Equatable, Sendable {
    public let relay: String
    public let secret: String

    public init(relay: String, secret: String) {
        self.relay = relay
        self.secret = secret
    }
}

/// Pairing by code or pairing link, matching `internal/client/pairing.go`.
public enum CodePairing {
    private static let pairingPath = "/pairing"
    private static let codeDigits = 6
    private static let sidSize = 16
    private static let shareSize = 32
    private static let tagSize = 64
    private static let nonceSize = 12
    private static let ci = Data("clipsync pairing".utf8)
    private static let adInviter = Data("inviter".utf8)
    private static let adJoiner = Data("joiner".utf8)

    /// Parses a code as people type it, ignoring spaces/dashes and accepting any script's decimal digits.
    public static func parseCode(_ input: String) -> String? {
        var digits = ""
        for scalar in input.trimmingCharacters(in: .whitespacesAndNewlines).unicodeScalars {
            if scalar == " " || scalar == "-" || scalar == "\u{00A0}" {
                continue
            }
            if scalar.properties.numericType == .decimal, let val = scalar.properties.numericValue {
                let d = Int(val)
                guard (0...9).contains(d) else { return nil }
                digits.append(String(d))
            } else {
                return nil
            }
        }
        guard (codeDigits + 2)...(codeDigits + 4) ~= digits.count else {
            return nil
        }
        return digits
    }

    /// Parses either `https://relay.example/pair#<secret>` or `clipsync://pair?relay=...&secret=...`.
    public static func parseLink(_ raw: String) -> Pairing? {
        let trimmed = raw.trimmingCharacters(in: .whitespacesAndNewlines)
        guard let components = URLComponents(string: trimmed) else { return nil }

        if components.scheme?.lowercased() == "clipsync",
           components.host?.lowercased() == "pair" {
            let items = components.queryItems ?? []
            guard let rawRelay = items.first(where: { $0.name == "relay" })?.value,
                  let secret = items.first(where: { $0.name == "secret" })?.value,
                  let relay = try? RelayClient.normalizeRelay(rawRelay),
                  (try? Seal(secret: secret)) != nil
            else {
                return nil
            }
            return Pairing(relay: relay, secret: secret.trimmingCharacters(in: .whitespacesAndNewlines))
        }

        if components.scheme?.lowercased() == "https",
           let secret = components.fragment,
           components.path.hasSuffix("/pair") {
            var base = components
            base.fragment = nil
            base.query = nil
            base.path = String(components.path.dropLast("/pair".count))
            guard let baseString = base.string,
                  let relay = try? RelayClient.normalizeRelay(baseString),
                  (try? Seal(secret: secret)) != nil
            else {
                return nil
            }
            return Pairing(relay: relay, secret: secret.trimmingCharacters(in: .whitespacesAndNewlines))
        }

        return nil
    }

    public static func join(
        relay rawRelay: String,
        code rawCode: String,
        session: URLSession = .clipsync
    ) async throws -> Pairing {
        let relay = try RelayClient.normalizeRelay(rawRelay)
        guard let code = parseCode(rawCode) else {
            throw ClipsyncError.invalidCode
        }
        let split = code.index(code.endIndex, offsetBy: -codeDigits)
        let nameplate = String(code[..<split])
        let password = String(code[split...])

        let slotA = try await readSlot(relay: relay, nameplate: nameplate, slot: "a", session: session)
        guard slotA.count == sidSize + shareSize else {
            throw ClipsyncError.wrongCode
        }
        let sid = Data(slotA.prefix(sidSize))
        let ya = Data(slotA.dropFirst(sidSize))

        let generator = CPace.generator(prs: Data(password.utf8), ci: ci, sid: sid)
        let share = try CPace.Share(generator: generator)
        let isk = try share.isk(sid: sid, peer: ya, ya: ya, ada: adInviter, yb: share.publicShare, adb: adJoiner)
        let key = macKey(sid: sid, isk: isk)

        var slotB = Data(capacity: shareSize + tagSize)
        slotB.append(share.publicShare)
        slotB.append(tag(key: key, share: share.publicShare, ad: adJoiner))
        try await writeSlot(relay: relay, nameplate: nameplate, slot: "b", message: slotB, session: session)

        let slotC = try await readSlot(relay: relay, nameplate: nameplate, slot: "c", session: session)
        guard slotC.count >= tagSize + nonceSize + Seal.tagSize else {
            throw ClipsyncError.wrongCode
        }
        let inviterTag = Data(slotC.prefix(tagSize))
        let expectedTag = tag(key: key, share: ya, ad: adInviter)
        guard constantTimeEqual(inviterTag, expectedTag) else {
            throw ClipsyncError.wrongCode
        }

        let sealed = Data(slotC.dropFirst(tagSize))
        let nonceData = sealed.prefix(nonceSize)
        let ciphertextEnd = sealed.count - Seal.tagSize
        let ciphertext = sealed.subdata(in: nonceSize..<ciphertextEnd)
        let gcmTag = sealed.subdata(in: ciphertextEnd..<sealed.count)

        let aeadKey = pairingKey(isk: isk)
        let plain: Data
        do {
            let box = try AES.GCM.SealedBox(
                nonce: try AES.GCM.Nonce(data: nonceData),
                ciphertext: ciphertext,
                tag: gcmTag
            )
            plain = try AES.GCM.open(box, using: aeadKey)
        } catch {
            throw ClipsyncError.wrongCode
        }

        let decoded = try JSONDecoder().decode(Pairing.self, from: plain)
        let normalizedRelay = try RelayClient.normalizeRelay(decoded.relay)
        _ = try Seal(secret: decoded.secret)
        return Pairing(relay: normalizedRelay, secret: decoded.secret.trimmingCharacters(in: .whitespacesAndNewlines))
    }

    private static func macKey(sid: Data, isk: Data) -> SymmetricKey {
        var input = Data("CPaceMac".utf8)
        input.append(sid)
        input.append(isk)
        return SymmetricKey(data: Data(SHA512.hash(data: input)))
    }

    private static func tag(key: SymmetricKey, share: Data, ad: Data) -> Data {
        Data(HMAC<SHA512>.authenticationCode(for: CPace.lvCat(share, ad), using: key))
    }

    private static func pairingKey(isk: Data) -> SymmetricKey {
        let mac = Data(HMAC<SHA512>.authenticationCode(for: Data("clipsync/pairing".utf8), using: SymmetricKey(data: isk)))
        return SymmetricKey(data: mac.prefix(32))
    }

    private static func constantTimeEqual(_ a: Data, _ b: Data) -> Bool {
        guard a.count == b.count else { return false }
        var diff: UInt8 = 0
        for (x, y) in zip(a, b) {
            diff |= x ^ y
        }
        return diff == 0
    }

    private static func slotURL(relay: String, nameplate: String, slot: String) throws -> URL {
        guard let url = URL(string: "\(relay)\(pairingPath)/\(nameplate)/\(slot)") else {
            throw ClipsyncError.invalidRelay
        }
        return url
    }

    private static func readSlot(relay: String, nameplate: String, slot: String, session: URLSession) async throws -> Data {
        let url = try slotURL(relay: relay, nameplate: nameplate, slot: slot)
        while true {
            try Task.checkCancellation()
            var request = URLRequest(url: url)
            request.httpMethod = "GET"
            request.timeoutInterval = 20
            let (data, response) = try await session.data(for: request)
            guard let http = response as? HTTPURLResponse else {
                throw ClipsyncError.unexpectedResponse
            }
            switch http.statusCode {
            case 200:
                guard let str = String(data: data, encoding: .utf8),
                      let decoded = Base64URL.decode(str.trimmingCharacters(in: .whitespacesAndNewlines))
                else {
                    throw ClipsyncError.unexpectedResponse
                }
                return decoded
            case 204:
                continue
            case 404:
                throw ClipsyncError.codeGone
            default:
                throw ClipsyncError.relayStatus(http.statusCode)
            }
        }
    }

    private static func writeSlot(
        relay: String,
        nameplate: String,
        slot: String,
        message: Data,
        session: URLSession
    ) async throws {
        let url = try slotURL(relay: relay, nameplate: nameplate, slot: slot)
        var request = URLRequest(url: url)
        request.httpMethod = "PUT"
        request.timeoutInterval = 20
        request.setValue("text/plain", forHTTPHeaderField: "Content-Type")
        request.httpBody = Data(Base64URL.encode(message).utf8)
        let (_, response) = try await session.data(for: request)
        guard let http = response as? HTTPURLResponse else {
            throw ClipsyncError.unexpectedResponse
        }
        switch http.statusCode {
        case 204:
            return
        case 404, 409:
            throw ClipsyncError.codeGone
        default:
            throw ClipsyncError.relayStatus(http.statusCode)
        }
    }
}
