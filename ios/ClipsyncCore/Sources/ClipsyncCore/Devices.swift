import Foundation

/// Another device of the pairing, as this iPhone last heard of it.
public struct KnownDevice: Codable, Equatable, Identifiable, Sendable {
    public let id: String
    public let name: String
    public let kind: String
    /// Last seen time in Unix milliseconds.
    public let seenMs: Int64
    public let online: Bool

    public init(id: String, name: String, kind: String, seenMs: Int64, online: Bool = false) {
        self.id = id
        self.name = name
        self.kind = kind
        self.seenMs = seenMs
        self.online = online
    }

    public var seenDate: Date {
        Date(timeIntervalSince1970: Double(seenMs) / 1000.0)
    }
}

public struct DeviceNews: Equatable, Sendable {
    public let devices: [KnownDevice]
    public let left: [String]

    public init(devices: [KnownDevice], left: [String]) {
        self.devices = devices
        self.left = left
    }
}

public enum Devices {
    public static let eventName = "devices"
    private static let forgetAfterMs: Int64 = 30 * 24 * 60 * 60 * 1000

    private struct WireDevices: Decodable {
        struct WireDevice: Decodable {
            let id: String
            let profile: String
            let online: Bool?
            let seen: Int64?
        }
        let devices: [WireDevice]?
        let left: [String]?
    }

    public static func parse(seal: Seal, selfID: String, json: String, nowMs: Int64) throws -> DeviceNews {
        let wire = try JSONDecoder().decode(WireDevices.self, from: Data(json.utf8))
        let list: [KnownDevice] = (wire.devices ?? []).compactMap { d in
            guard d.id != selfID,
                  let profile = seal.openProfile(device: d.id, sealed: d.profile)
            else {
                return nil
            }
            let online = d.online ?? false
            return KnownDevice(
                id: d.id,
                name: profile.name,
                kind: profile.kind,
                seenMs: online ? nowMs : (d.seen ?? 0),
                online: online
            )
        }
        return DeviceNews(devices: list, left: wire.left ?? [])
    }

    public static func merge(known: [KnownDevice], news: DeviceNews, nowMs: Int64) -> [KnownDevice] {
        var byID: [String: KnownDevice] = [:]
        for d in known {
            byID[d.id] = KnownDevice(id: d.id, name: d.name, kind: d.kind, seenMs: d.seenMs, online: false)
        }
        for d in news.devices {
            byID[d.id] = d
        }
        let leftSet = Set(news.left)
        return byID.values
            .filter { !leftSet.contains($0.id) && nowMs - $0.seenMs <= forgetAfterMs }
            .sorted { a, b in
                if a.online != b.online { return a.online && !b.online }
                if a.seenMs != b.seenMs { return a.seenMs > b.seenMs }
                return a.name.localizedCaseInsensitiveCompare(b.name) == .orderedAscending
            }
    }

    public static func lostTouch(known: [KnownDevice], nowMs: Int64) -> [KnownDevice] {
        known.map { d in
            d.online ? KnownDevice(id: d.id, name: d.name, kind: d.kind, seenMs: nowMs, online: false) : d
        }
    }
}
