import ClipsyncCore
import Foundation

extension ClipsyncError: @retroactive LocalizedError {
    public var errorDescription: String? {
        switch self {
        case .invalidSecret:
            return String(localized: "error.invalid_secret", defaultValue: "The secret should be 43 characters, as in a pairing link.")
        case .invalidRelay:
            return String(localized: "error.invalid_relay", defaultValue: "The relay should be an https:// address.")
        case .invalidCode:
            return String(localized: "error.invalid_code", defaultValue: "Enter the code that your computer shows, such as 42 183 059.")
        case .wrongCode:
            return String(localized: "error.wrong_code", defaultValue: "That code didn't work. Check it, or get a new code on your computer.")
        case .codeGone:
            return String(localized: "error.code_gone", defaultValue: "That code has expired or was already used. Get a new code on your computer.")
        case .refused:
            return String(localized: "error.refused", defaultValue: "The relay refused the secret. Pair again.")
        case let .relayStatus(code):
            return String(localized: "error.relay_answered", defaultValue: "The relay answered \(code).")
        case .unexpectedResponse:
            return String(localized: "error.unexpected", defaultValue: "Unexpected response from the relay.")
        case .tooLong:
            return String(localized: "error.too_long", defaultValue: "Too long to send (limit is 256 KB).")
        case .emptyClipboard:
            return String(localized: "error.empty_clipboard", defaultValue: "Nothing to send: the clipboard has no text.")
        case let .invalidClipFormat(version):
            let v = Int(version ?? 0)
            return String(localized: "error.clip_format", defaultValue: "Clip format \(v) is unknown: update clipsync")
        case .invalidClipEncoding, .clipTooShort, .invalidClipText:
            return String(localized: "error.clip_invalid", defaultValue: "Received an invalid clip.")
        case .wrongSecret:
            return String(localized: "error.wrong_secret", defaultValue: "Can't open the clip: the devices use different secrets.")
        case let .clipOutsideWindow(seconds):
            return String(localized: "error.clip_clock", defaultValue: "A clip was sealed \(seconds)s away from now: check your clock.")
        case .clipReplayed:
            return String(localized: "error.clip_replayed", defaultValue: "A clip arrived twice and was skipped.")
        }
    }
}
