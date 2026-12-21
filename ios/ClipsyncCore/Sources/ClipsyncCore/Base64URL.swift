import Foundation

/// Strict unpadded base64url encoding matching Go's `base64.RawURLEncoding.Strict()`.
public enum Base64URL {
    private static let alphabet: [UInt8] = Array("ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789-_".utf8)

    private static let decodeTable: [Int8] = {
        var table = [Int8](repeating: -1, count: 256)
        for (i, ch) in alphabet.enumerated() {
            table[Int(ch)] = Int8(i)
        }
        return table
    }()

    public static func encode(_ data: Data) -> String {
        encode(Array(data))
    }

    public static func encode(_ bytes: [UInt8]) -> String {
        guard !bytes.isEmpty else { return "" }
        var out = [UInt8]()
        out.reserveCapacity((bytes.count * 4 + 2) / 3)
        var i = 0
        while i + 3 <= bytes.count {
            let n = (UInt32(bytes[i]) << 16) | (UInt32(bytes[i + 1]) << 8) | UInt32(bytes[i + 2])
            out.append(alphabet[Int((n >> 18) & 0x3F)])
            out.append(alphabet[Int((n >> 12) & 0x3F)])
            out.append(alphabet[Int((n >> 6) & 0x3F)])
            out.append(alphabet[Int(n & 0x3F)])
            i += 3
        }
        let rem = bytes.count - i
        if rem == 1 {
            let n = UInt32(bytes[i]) << 16
            out.append(alphabet[Int((n >> 18) & 0x3F)])
            out.append(alphabet[Int((n >> 12) & 0x3F)])
        } else if rem == 2 {
            let n = (UInt32(bytes[i]) << 16) | (UInt32(bytes[i + 1]) << 8)
            out.append(alphabet[Int((n >> 18) & 0x3F)])
            out.append(alphabet[Int((n >> 12) & 0x3F)])
            out.append(alphabet[Int((n >> 6) & 0x3F)])
        }
        return String(decoding: out, as: UTF8.self)
    }

    public static func decode(_ string: String) -> Data? {
        let utf8 = Array(string.utf8)
        let rem = utf8.count % 4
        if rem == 1 { return nil }

        var out = [UInt8]()
        out.reserveCapacity((utf8.count * 3) / 4)

        var i = 0
        while i + 4 <= utf8.count {
            let v0 = decodeTable[Int(utf8[i])]
            let v1 = decodeTable[Int(utf8[i + 1])]
            let v2 = decodeTable[Int(utf8[i + 2])]
            let v3 = decodeTable[Int(utf8[i + 3])]
            if (v0 | v1 | v2 | v3) < 0 { return nil }
            let n = (UInt32(v0) << 18) | (UInt32(v1) << 12) | (UInt32(v2) << 6) | UInt32(v3)
            out.append(UInt8((n >> 16) & 0xFF))
            out.append(UInt8((n >> 8) & 0xFF))
            out.append(UInt8(n & 0xFF))
            i += 4
        }

        if rem == 2 {
            let v0 = decodeTable[Int(utf8[i])]
            let v1 = decodeTable[Int(utf8[i + 1])]
            if (v0 | v1) < 0 || (v1 & 0x0F) != 0 { return nil }
            out.append(UInt8((UInt32(v0) << 2) | (UInt32(v1) >> 4)))
        } else if rem == 3 {
            let v0 = decodeTable[Int(utf8[i])]
            let v1 = decodeTable[Int(utf8[i + 1])]
            let v2 = decodeTable[Int(utf8[i + 2])]
            if (v0 | v1 | v2) < 0 || (v2 & 0x03) != 0 { return nil }
            let n = (UInt32(v0) << 10) | (UInt32(v1) << 4) | (UInt32(v2) >> 2)
            out.append(UInt8((n >> 8) & 0xFF))
            out.append(UInt8(n & 0xFF))
        }

        return Data(out)
    }
}
