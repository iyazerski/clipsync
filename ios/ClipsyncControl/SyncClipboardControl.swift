import AppIntents
import SwiftUI
import WidgetKit

@main
struct ClipsyncControlBundle: WidgetBundle {
    var body: some Widget {
        SyncClipboardControl()
    }
}

struct SyncControlValueProvider: ControlValueProvider {
    var previewValue: ControlFeedbackKind { .idle }

    func currentValue() async throws -> ControlFeedbackKind {
        SharedStore.shared.activeControlFeedback()
    }
}

/// Single localized Control Center, Lock Screen, and Action Button control.
/// Uses `ControlWidgetToggle` so Control Center plays the native active-fill animation
/// immediately on tap and shows a brief status banner via `controlWidgetStatus`.
struct SyncClipboardControl: ControlWidget {
    static let kind = SharedStore.syncControlKind

    var body: some ControlWidgetConfiguration {
        StaticControlConfiguration(kind: Self.kind, provider: SyncControlValueProvider()) { state in
            ControlWidgetToggle(
                "Sync Clipboard",
                isOn: state != .idle,
                action: ControlSyncToggleIntent()
            ) { isOn in
                Label(
                    subtitleKey(for: state, isOn: isOn),
                    systemImage: iconName(for: state, isOn: isOn)
                )
                .controlWidgetActionHint("Sync Clipboard")
                .controlWidgetStatus(statusKey(for: state, isOn: isOn))
            }
            .tint(tintColor(for: state))
        }
        .displayName("Sync Clipboard")
        .description("Sync your clipboard with your computers.")
    }

    private func iconName(for state: ControlFeedbackKind, isOn: Bool) -> String {
        switch state {
        case .idle:
            isOn ? "arrow.triangle.2.circlepath" : "doc.on.clipboard"
        case .copied, .sent, .upToDate:
            "checkmark.circle.fill"
        case .failed:
            "exclamationmark.triangle.fill"
        }
    }

    private func subtitleKey(for state: ControlFeedbackKind, isOn: Bool) -> LocalizedStringKey {
        switch state {
        case .idle:
            isOn ? "control.syncing" : ""
        case .copied:
            "control.copied"
        case .sent:
            "control.sent"
        case .upToDate:
            "control.up_to_date"
        case .failed:
            "control.failed"
        }
    }

    private func statusKey(for state: ControlFeedbackKind, isOn: Bool) -> LocalizedStringKey {
        switch state {
        case .idle:
            isOn ? "control.syncing" : "Sync Clipboard"
        case .copied:
            "control.copied"
        case .sent:
            "control.sent"
        case .upToDate:
            "control.up_to_date"
        case .failed:
            "control.failed"
        }
    }

    private func tintColor(for state: ControlFeedbackKind) -> Color {
        switch state {
        case .idle, .copied, .sent, .upToDate:
            .green
        case .failed:
            .orange
        }
    }
}
