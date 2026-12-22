import AppIntents
import SwiftUI
import WidgetKit

@main
struct ClipsyncControlBundle: WidgetBundle {
    var body: some Widget {
        SyncClipboardControl()
    }
}

/// Single localized Control Center, Lock Screen, and Action Button control.
struct SyncClipboardControl: ControlWidget {
    static let kind = "dev.iyazerski.clipsync.control.sync"

    var body: some ControlWidgetConfiguration {
        StaticControlConfiguration(kind: Self.kind) {
            ControlWidgetButton(action: SyncClipboardIntent()) {
                Label("Sync Clipboard", systemImage: "doc.on.clipboard")
                    .controlWidgetActionHint("Sync Clipboard")
            }
        }
        .displayName("Sync Clipboard")
        .description("Sync your clipboard with your computers.")
    }
}
