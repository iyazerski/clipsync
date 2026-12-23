import Foundation

/// Option B decision engine for the single "Sync Clipboard" action on iOS.
///
/// Uses only `UIPasteboard.general.changeCount` and `hasStrings` so checking for
/// a pull or a conflict never triggers the iOS "Allow Paste" permission prompt.
public enum SyncAction: Equatable, Sendable {
    /// Only the remote side has new content — copy it directly to the iPhone clipboard.
    case pull(OpenedClip)
    /// No unseen remote clip — read and send the iPhone clipboard to the relay.
    case pushLocal
    /// Both the relay has an unseen clip and the iPhone clipboard changed since the last sync.
    case conflict(remote: OpenedClip)
    /// The iPhone clipboard still holds the last clip pulled from a computer, so there is nothing to send.
    case upToDate
    /// Neither side has text to sync.
    case nothingToSync
}

public enum SyncDecision {
    public static func decide(
        remote: OpenedClip?,
        localChangeCount: Int,
        lastSyncedChangeCount: Int?,
        lastPulledChangeCount: Int?,
        localHasStrings: Bool
    ) -> SyncAction {
        let localChanged = lastSyncedChangeCount != localChangeCount
        switch (remote, localHasStrings, localChanged) {
        case let (.some(clip), false, _):
            return .pull(clip)
        case let (.some(clip), true, false):
            return .pull(clip)
        case let (.some(clip), true, true):
            return .conflict(remote: clip)
        case (.none, true, _) where localChangeCount == lastPulledChangeCount:
            // Echoing a pulled clip back would replace the computer's copy with plain text.
            return .upToDate
        case (.none, true, _):
            return .pushLocal
        case (.none, false, _):
            return .nothingToSync
        }
    }
}
