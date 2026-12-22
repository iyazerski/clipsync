import CryptoKit
import Foundation

/// Field element modulo p = 2^255 - 19 in radix 2^51 (5 limbs).
private struct Fe25519 {
    private static let mask51: UInt64 = (1 << 51) - 1
    var l0: UInt64
    var l1: UInt64
    var l2: UInt64
    var l3: UInt64
    var l4: UInt64

    static let zero = Fe25519(0)
    static let one = Fe25519(1)
    static let two = Fe25519(2)
    static let montgomeryA = Fe25519(486_662)

    init(_ v: UInt64) {
        self.l0 = v & Self.mask51
        self.l1 = v >> 51
        self.l2 = 0
        self.l3 = 0
        self.l4 = 0
    }

    init(l0: UInt64, l1: UInt64, l2: UInt64, l3: UInt64, l4: UInt64) {
        self.l0 = l0
        self.l1 = l1
        self.l2 = l2
        self.l3 = l3
        self.l4 = l4
    }

    /// Loads 32 little-endian bytes, clearing bit 255 (matching Curve25519 u-coordinate decoding).
    init(littleEndian32 bytes: [UInt8]) {
        precondition(bytes.count == 32)
        func load64(_ offset: Int) -> UInt64 {
            var v: UInt64 = 0
            for i in 0..<8 {
                v |= UInt64(bytes[offset + i]) << (i * 8)
            }
            return v
        }
        let w0 = load64(0)
        let w1 = load64(8)
        let w2 = load64(16)
        let w3 = load64(24) & 0x7FFF_FFFF_FFFF_FFFF

        self.l0 = w0 & Self.mask51
        self.l1 = ((w0 >> 51) | (w1 << 13)) & Self.mask51
        self.l2 = ((w1 >> 38) | (w2 << 26)) & Self.mask51
        self.l3 = ((w2 >> 25) | (w3 << 39)) & Self.mask51
        self.l4 = (w3 >> 12) & Self.mask51
    }

    private func carried() -> Fe25519 {
        var r0 = l0, r1 = l1, r2 = l2, r3 = l3, r4 = l4
        r1 += r0 >> 51; r0 &= Self.mask51
        r2 += r1 >> 51; r1 &= Self.mask51
        r3 += r2 >> 51; r2 &= Self.mask51
        r4 += r3 >> 51; r3 &= Self.mask51
        r0 += (r4 >> 51) * 19; r4 &= Self.mask51
        r1 += r0 >> 51; r0 &= Self.mask51
        return Fe25519(l0: r0, l1: r1, l2: r2, l3: r3, l4: r4)
    }

    static func + (a: Fe25519, b: Fe25519) -> Fe25519 {
        Fe25519(
            l0: a.l0 + b.l0,
            l1: a.l1 + b.l1,
            l2: a.l2 + b.l2,
            l3: a.l3 + b.l3,
            l4: a.l4 + b.l4
        ).carried()
    }

    static func - (a: Fe25519, b: Fe25519) -> Fe25519 {
        // Add 2p before subtracting so every limb remains non-negative.
        let ac = a.carried()
        let bc = b.carried()
        return Fe25519(
            l0: ac.l0 + 0xFFFF_FFFF_FFFD_A - bc.l0,
            l1: ac.l1 + 0xFFFF_FFFF_FFFF_E - bc.l1,
            l2: ac.l2 + 0xFFFF_FFFF_FFFF_E - bc.l2,
            l3: ac.l3 + 0xFFFF_FFFF_FFFF_E - bc.l3,
            l4: ac.l4 + 0xFFFF_FFFF_FFFF_E - bc.l4
        ).carried()
    }

    static prefix func - (a: Fe25519) -> Fe25519 {
        .zero - a
    }

    static func * (a: Fe25519, b: Fe25519) -> Fe25519 {
        let a0 = UInt128(a.l0), a1 = UInt128(a.l1), a2 = UInt128(a.l2), a3 = UInt128(a.l3), a4 = UInt128(a.l4)
        let b0 = UInt128(b.l0), b1 = UInt128(b.l1), b2 = UInt128(b.l2), b3 = UInt128(b.l3), b4 = UInt128(b.l4)
        let b1_19 = b1 * 19, b2_19 = b2 * 19, b3_19 = b3 * 19, b4_19 = b4 * 19

        var t0 = a0 * b0 + a1 * b4_19 + a2 * b3_19 + a3 * b2_19 + a4 * b1_19
        var t1 = a0 * b1 + a1 * b0    + a2 * b4_19 + a3 * b3_19 + a4 * b2_19
        var t2 = a0 * b2 + a1 * b1    + a2 * b0    + a3 * b4_19 + a4 * b3_19
        var t3 = a0 * b3 + a1 * b2    + a2 * b1    + a3 * b0    + a4 * b4_19
        var t4 = a0 * b4 + a1 * b3    + a2 * b2    + a3 * b1    + a4 * b0

        let mask = UInt128(Self.mask51)
        t1 += t0 >> 51; t0 &= mask
        t2 += t1 >> 51; t1 &= mask
        t3 += t2 >> 51; t2 &= mask
        t4 += t3 >> 51; t3 &= mask
        t0 += (t4 >> 51) * 19; t4 &= mask
        t1 += t0 >> 51; t0 &= mask

        return Fe25519(
            l0: UInt64(t0),
            l1: UInt64(t1),
            l2: UInt64(t2),
            l3: UInt64(t3),
            l4: UInt64(t4)
        )
    }

    /// Raises self to a 256-bit exponent given as 4 little-endian UInt64 words.
    func pow(_ expWords: (UInt64, UInt64, UInt64, UInt64)) -> Fe25519 {
        let words = [expWords.0, expWords.1, expWords.2, expWords.3]
        var result = Fe25519.one
        var base = self
        for word in words {
            for bit in 0..<64 {
                if ((word >> bit) & 1) == 1 {
                    result = result * base
                }
                base = base * base
            }
        }
        return result
    }

    /// Multiplicative inverse via Fermat's Little Theorem: a^(p-2) mod p.
    func inverted() -> Fe25519 {
        // p - 2 = 2^255 - 21
        pow((0xFFFF_FFFF_FFFF_FFEB, 0xFFFF_FFFF_FFFF_FFFF, 0xFFFF_FFFF_FFFF_FFFF, 0x7FFF_FFFF_FFFF_FFFF))
    }

    /// Legendre symbol: a^((p-1)/2) mod p (returns 1, p-1, or 0).
    func legendre() -> Fe25519 {
        // (p - 1) / 2 = 2^254 - 10
        pow((0xFFFF_FFFF_FFFF_FFF6, 0xFFFF_FFFF_FFFF_FFFF, 0xFFFF_FFFF_FFFF_FFFF, 0x3FFF_FFFF_FFFF_FFFF))
    }

    /// Canonical 32-byte little-endian encoding in [0, p-1].
    func toLittleEndian32() -> [UInt8] {
        var r = carried()
        // Reduce once more if r >= p by testing whether r + 19 overflows 2^255.
        var t0 = r.l0 + 19
        var t1 = r.l1 + (t0 >> 51); t0 &= Self.mask51
        var t2 = r.l2 + (t1 >> 51); t1 &= Self.mask51
        var t3 = r.l3 + (t2 >> 51); t2 &= Self.mask51
        let t4 = r.l4 + (t3 >> 51); t3 &= Self.mask51
        if (t4 >> 51) != 0 {
            r = Fe25519(l0: t0, l1: t1, l2: t2, l3: t3, l4: t4 & Self.mask51)
        }

        let w0 = r.l0 | (r.l1 << 51)
        let w1 = (r.l1 >> 13) | (r.l2 << 38)
        let w2 = (r.l2 >> 26) | (r.l3 << 25)
        let w3 = (r.l3 >> 39) | (r.l4 << 12)

        var out = [UInt8](repeating: 0, count: 32)
        for (idx, word) in [w0, w1, w2, w3].enumerated() {
            for b in 0..<8 {
                out[idx * 8 + b] = UInt8((word >> (b * 8)) & 0xFF)
            }
        }
        return out
    }
}

/// CPace-X25519-SHA512 from draft-irtf-cfrg-cpace-21, matching `internal/client/cpace.go`.
public enum CPace {
    private static let dsi = Data("CPace255".utf8)
    private static let iskDSI = Data("CPace255_ISK".utf8)
    private static let sha512BlockSize = 128

    public static func lvCat(_ parts: Data...) -> Data {
        lvCat(parts)
    }

    public static func lvCat(_ parts: [Data]) -> Data {
        var out = Data()
        for part in parts {
            var n = part.count
            while true {
                if n < 128 {
                    out.append(UInt8(n))
                    break
                } else {
                    out.append(UInt8((n & 0x7F) | 0x80))
                    n >>= 7
                }
            }
            out.append(part)
        }
        return out
    }

    public static func generator(prs: Data, ci: Data, sid: Data) -> Data {
        let prefix = lvCat(dsi, prs)
        let zpadCount = max(0, sha512BlockSize - 1 - prefix.count)
        let input = prefix + lvCat(Data(repeating: 0, count: zpadCount), ci, sid)
        let digest = Data(SHA512.hash(data: input))
        return elligator2(Array(digest.prefix(32)))
    }

    /// Maps a 32-byte little-endian field element to a Curve25519 u-coordinate (RFC 9380).
    static func elligator2(_ r: [UInt8]) -> Data {
        let u = Fe25519(littleEndian32: r)
        let den = Fe25519.one + (Fe25519.two * u * u)
        let v = -Fe25519.montgomeryA * den.inverted()
        let v2 = v * v
        let rhs = (v2 * v) + (Fe25519.montgomeryA * v2) + v
        let eps = rhs.legendre()
        let halfA = Fe25519.montgomeryA * Fe25519.two.inverted()
        let x = (eps * v) - ((Fe25519.one - eps) * halfA)
        return Data(x.toLittleEndian32())
    }

    public struct Share: Sendable {
        public let publicShare: Data
        private let scalar: Curve25519.KeyAgreement.PrivateKey

        public init(generator: Data, scalarBytes: Data? = nil) throws {
            let raw = scalarBytes ?? Seal.randomBytes(32)
            self.scalar = try Curve25519.KeyAgreement.PrivateKey(rawRepresentation: raw)
            self.publicShare = try CPace.x25519(scalar: self.scalar, point: generator)
        }

        public func isk(
            sid: Data,
            peer: Data,
            ya: Data,
            ada: Data,
            yb: Data,
            adb: Data
        ) throws -> Data {
            let shared = try CPace.x25519(scalar: scalar, point: peer)
            let transcript = CPace.lvCat(CPace.iskDSI, sid, shared, ya, ada, yb, adb)
            return Data(SHA512.hash(data: transcript))
        }
    }

    private static func x25519(scalar: Curve25519.KeyAgreement.PrivateKey, point: Data) throws -> Data {
        guard point.count == 32 else {
            throw ClipsyncError.wrongCode
        }
        let pub = try Curve25519.KeyAgreement.PublicKey(rawRepresentation: point)
        let secret = try scalar.sharedSecretFromKeyAgreement(with: pub)
        let bytes = secret.withUnsafeBytes { Data($0) }
        // Guard against low-order points producing an all-zero shared secret.
        if bytes.allSatisfy({ $0 == 0 }) {
            throw ClipsyncError.wrongCode
        }
        return bytes
    }
}
