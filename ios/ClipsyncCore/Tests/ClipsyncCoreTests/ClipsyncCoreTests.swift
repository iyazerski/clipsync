import Foundation
import Testing
@testable import ClipsyncCore

private func unhex(_ hex: String) -> Data {
    var data = Data()
    data.reserveCapacity(hex.count / 2)
    var index = hex.startIndex
    while index < hex.endIndex {
        let next = hex.index(index, offsetBy: 2)
        data.append(UInt8(hex[index..<next], radix: 16)!)
        index = next
    }
    return data
}

@Suite("ClipsyncCore")
struct ClipsyncCoreTests {
    // Matches internal/syncer/testdata/pairing.txt and android/SealTest.kt.
    let secret = "AAECAwQFBgcICQoLDA0ODxAREhMUFRYXGBkaGxwdHh8"
    let token = "eJMfuewcmawfRsgaj7Zutkow2oBVjbx8Thv_-3tJnYE"
    let sealedAt = Date(timeIntervalSince1970: 1_700_000_000.0)
    let vectorSealed = "AgcHBwcHBwcHBwcHB7vfjbeCOIF7IogOfIGZOG33yZnkFUm3yjqv3ibc0DouywRo"

    @Test("Seal matches Go and Android test vectors")
    func sealTestVectors() throws {
        let seal = try Seal(secret: secret)
        #expect(seal.token == token)

        let nonce = Data(repeating: 7, count: 12)
        let sealed = try seal.seal(text: "héllo 👋", now: sealedAt, nonce: nonce)
        #expect(sealed == vectorSealed)

        let opened = try seal.open(sealed: vectorSealed, opened: OpenedNonces(), now: sealedAt)
        #expect(opened.text == "héllo 👋")
        #expect(opened.sealedAt == sealedAt)
    }

    @Test("Clip opens once and only within the 5-minute freshness window")
    func replayAndFreshness() throws {
        let seal = try Seal(secret: secret)
        let nonces = OpenedNonces()

        #expect(throws: ClipsyncError.self) {
            try seal.open(sealed: vectorSealed, opened: nonces, now: sealedAt.addingTimeInterval(301))
        }
        #expect(throws: ClipsyncError.self) {
            try seal.open(sealed: vectorSealed, opened: nonces, now: sealedAt.addingTimeInterval(-301))
        }

        let clip = try seal.open(sealed: vectorSealed, opened: nonces, now: sealedAt.addingTimeInterval(1))
        #expect(clip.text == "héllo 👋")

        #expect(throws: ClipsyncError.clipReplayed) {
            try seal.open(sealed: vectorSealed, opened: nonces, now: sealedAt.addingTimeInterval(2))
        }
    }

    @Test("Profiles interoperate with Go and Android fixtures and bind to device ID")
    func profileInteroperability() throws {
        let seal = try Seal(secret: secret)

        let fromGo = "AcRzK4f7wpWuDdXLGj2N3E9wyXr8tpjsvDvtlbTJ0yt2akI7eS0pXIb8OWDhZleWjl9AtAIFOCjdt_HbylSePSwvqF2lUX352a0G"
        #expect(seal.openProfile(device: "mac-fixture", sealed: fromGo) == Profile(name: "Ivan’s MacBook 🔐", kind: "mac"))
        #expect(seal.openProfile(device: "phone-1", sealed: fromGo) == nil)

        let fromAndroid = "AQHmbbfZdJ5QU534SoSbbGtf3PYWzXw8uVMnLgNETm-bITrs5nyf5YDmcoKW014dvcHiAz5-e6_4d2xz6GI3yxEE37T248pMLo-JF_2pqg"
        #expect(seal.openProfile(device: "phone-fixture", sealed: fromAndroid) == Profile(name: "Ivan’s Pixel 🔐", kind: "android"))

        let longName = String(repeating: "🔐", count: 80)
        let sealedIOS = try seal.sealProfile(device: "iphone-1", profile: Profile(name: longName, kind: "ios"))
        #expect(sealedIOS.utf8.count <= Seal.maxProfileLength)
        let reopened = seal.openProfile(device: "iphone-1", sealed: sealedIOS)
        #expect(reopened?.kind == "ios")
        #expect(reopened?.name.unicodeScalars.count == Seal.maxProfileNameLength)
        // A profile must not open as a clip.
        #expect(throws: ClipsyncError.self) {
            try seal.open(sealed: sealedIOS, opened: OpenedNonces())
        }
    }

    @Test("CPace matches draft-irtf-cfrg-cpace-21 Appendix B.1 vectors")
    func cpaceVectors() throws {
        let prs = Data("Password".utf8)
        let ci = unhex("0b415f696e69746961746f720b425f726573706f6e646572")
        let sid = unhex("7e4b4791d6a8ef019b936c79fb7f2c57")
        let g = CPace.generator(prs: prs, ci: ci, sid: sid)
        #expect(g == unhex("d04bf6d41f6a289632a2e929fa29bebd51092512a7829fdde7d314b62f05a73f"))

        let a = try CPace.Share(
            generator: g,
            scalarBytes: unhex("21b4f4bd9e64ed355c3eb676a28ebedaf6d8f17bdc365995b319097153044080")
        )
        let b = try CPace.Share(
            generator: g,
            scalarBytes: unhex("848b0779ff415f0af4ea14df9dd1d3c29ac41d836c7808896c4eba19c51ac40a")
        )
        #expect(a.publicShare == unhex("1d13c89278cdadd826f6d8d7f887701430f8380ddc17611cdd6dc989ce0c9f32"))
        #expect(b.publicShare == unhex("248cccf6d5cdc3646f0ad593f9e6cef4e69d4945f8372e623512ecea32185623"))

        let wantISK = unhex(
            "6e19b875f7a561d6b3ca3dbb9ef42ac55de3e717881018204b8922b4d5e53bb2" +
            "aa82c300bea7b65d2b671da71922ddf6472301b79bc270adfa8bf413285f2263"
        )
        let ada = Data("ADa".utf8)
        let adb = Data("ADb".utf8)
        let iskA = try a.isk(sid: sid, peer: b.publicShare, ya: a.publicShare, ada: ada, yb: b.publicShare, adb: adb)
        let iskB = try b.isk(sid: sid, peer: a.publicShare, ya: a.publicShare, ada: ada, yb: b.publicShare, adb: adb)
        #expect(iskA == wantISK)
        #expect(iskB == wantISK)

        #expect(throws: Error.self) {
            try a.isk(sid: sid, peer: Data(repeating: 0, count: 32), ya: a.publicShare, ada: ada, yb: b.publicShare, adb: adb)
        }
    }

    @Test("Pairing codes and links parse cleanly")
    func codeAndLinkParsing() {
        #expect(CodePairing.parseCode(" 42-183 059 ") == "42183059")
        #expect(CodePairing.parseCode("٤٢١٨٣٠٥٩") == "42183059")
        #expect(CodePairing.parseCode("4218305") == nil)
        #expect(CodePairing.parseCode("42 183 05x") == nil)

        let httpsLink = CodePairing.parseLink("https://clip.example.com/sub/pair#\(secret)")
        #expect(httpsLink == Pairing(relay: "https://clip.example.com/sub", secret: secret))

        let deepLink = CodePairing.parseLink("clipsync://pair?relay=https%3A%2F%2Fclip.iyazerski.dev&secret=\(secret)")
        #expect(deepLink == Pairing(relay: "https://clip.iyazerski.dev", secret: secret))

        #expect(CodePairing.parseLink("https://clip.example.com/#\(secret)") == nil)
        #expect(CodePairing.parseLink("http://clip.example.com/pair#\(secret)") == nil)
    }

    @Test("Devices parse, merge, and mark offline cleanly")
    func devicesMergeAndLostTouch() throws {
        let seal = try Seal(secret: secret)
        let macProfile = try seal.sealProfile(device: "mac-1", profile: Profile(name: "MacBook", kind: "mac"))
        let winProfile = try seal.sealProfile(device: "win-1", profile: Profile(name: "Office PC", kind: "windows"))
        let selfProfile = try seal.sealProfile(device: "iphone-1", profile: Profile(name: "iPhone", kind: "ios"))
        let now: Int64 = 1_700_000_000_000

        let json = """
        {"devices":[
          {"id":"iphone-1","profile":"\(selfProfile)","online":true},
          {"id":"mac-1","profile":"\(macProfile)","online":true},
          {"id":"win-1","profile":"\(winProfile)","online":false,"seen":1699999900000}
        ],"left":[]}
        """
        let news = try Devices.parse(seal: seal, selfID: "iphone-1", json: json, nowMs: now)
        let merged = Devices.merge(known: [], news: news, nowMs: now)
        #expect(merged.count == 2)
        #expect(merged[0].id == "mac-1" && merged[0].online)
        #expect(merged[1].id == "win-1" && !merged[1].online)

        let offline = Devices.lostTouch(known: merged, nowMs: now + 5_000)
        #expect(offline.allSatisfy { !$0.online })
        #expect(offline.first(where: { $0.id == "mac-1" })?.seenMs == now + 5_000)

        let afterLeave = Devices.merge(
            known: offline,
            news: DeviceNews(devices: [], left: ["win-1"]),
            nowMs: now + 6_000
        )
        #expect(afterLeave.map(\.id) == ["mac-1"])
    }

    @Test("Option B SyncDecision chooses pull, push, conflict, up to date, or nothing")
    func optionBSyncDecisions() {
        let remote = OpenedClip(id: 100, text: "from pc", sealedAt: Date())

        // Only remote has a new clip (local unchanged since last sync) -> pull immediately.
        #expect(
            SyncDecision.decide(
                remote: remote,
                localChangeCount: 5,
                lastSyncedChangeCount: 5,
                lastPulledChangeCount: nil,
                localHasStrings: true
            ) == .pull(remote)
        )

        // Remote has a new clip and local clipboard has no text -> pull immediately.
        #expect(
            SyncDecision.decide(
                remote: remote,
                localChangeCount: 7,
                lastSyncedChangeCount: 5,
                lastPulledChangeCount: nil,
                localHasStrings: false
            ) == .pull(remote)
        )

        // Both remote has an unseen clip AND local clipboard changed with text -> conflict.
        #expect(
            SyncDecision.decide(
                remote: remote,
                localChangeCount: 7,
                lastSyncedChangeCount: 5,
                lastPulledChangeCount: nil,
                localHasStrings: true
            ) == .conflict(remote: remote)
        )

        // First ever sync with both sides having content -> conflict (never silently clobber).
        #expect(
            SyncDecision.decide(
                remote: remote,
                localChangeCount: 7,
                lastSyncedChangeCount: nil,
                lastPulledChangeCount: nil,
                localHasStrings: true
            ) == .conflict(remote: remote)
        )

        // No unseen remote clip, local has text -> push immediately.
        #expect(
            SyncDecision.decide(
                remote: nil,
                localChangeCount: 7,
                lastSyncedChangeCount: 5,
                lastPulledChangeCount: nil,
                localHasStrings: true
            ) == .pushLocal
        )

        // The local text is the last clip pulled from a computer -> don't echo it back.
        #expect(
            SyncDecision.decide(
                remote: nil,
                localChangeCount: 7,
                lastSyncedChangeCount: 7,
                lastPulledChangeCount: 7,
                localHasStrings: true
            ) == .upToDate
        )

        // The local text was sent from this iPhone -> push again, as a computer may have been offline.
        #expect(
            SyncDecision.decide(
                remote: nil,
                localChangeCount: 8,
                lastSyncedChangeCount: 8,
                lastPulledChangeCount: 7,
                localHasStrings: true
            ) == .pushLocal
        )

        // Neither side has text -> nothing to sync.
        #expect(
            SyncDecision.decide(
                remote: nil,
                localChangeCount: 7,
                lastSyncedChangeCount: 7,
                lastPulledChangeCount: nil,
                localHasStrings: false
            ) == .nothingToSync
        )
    }
}
