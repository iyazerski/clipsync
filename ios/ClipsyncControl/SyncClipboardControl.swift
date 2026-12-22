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
struct SyncClipboardControl: ControlWidget {
    static let kind = SharedStore.syncControlKind

    var body: some ControlWidgetConfiguration {
        StaticControlConfiguration(kind: Self.kind, provider: SyncControlValueProvider()) { state in
            ControlWidgetButton(action: SyncClipboardIntent()) {
                Label("Sync Clipboard", systemImage: iconName(for: state))
                    .controlWidgetActionHint("Sync Clipboard")
            } actionLabel: { isRunning in
                if isRunning {
                    Label("control.syncing", systemImage: "arrow.triangle.2.circlepath")
                } else {
                    statusLabel(for: state)
                }
            }
            .tint(tintColor(for: state))
        }
        .displayName("Sync Clipboard")
        .description("Sync your clipboard with your computers.")
    }

    private func iconName(for state: ControlFeedbackKind) -> String {
        switch state {
        case .idle:
            "doc.on.clipboard"
        case .copied, .sent, .upToDate:
            "checkmark.circle.fill"
        case .failed:
            "exclamationmark.triangle.fill"
        }
    }

    @ViewBuilder
    private func statusLabel(for state: ControlFeedbackKind) -> some View {
        switch state {
        case .idle:
            EmptyView()
        case .copied:
            Label("control.copied", systemImage: "checkmark.circle.fill")
        case .sent:
            Label("control.sent", systemImage: "checkmark.circle.fill")
        case .upToDate:
            Label("control.up_to_date", systemImage: "checkmark.circle.fill")
        case .failed:
            Label("control.failed", systemImage: "exclamationmark.triangle.fill")
        }
    }

    private func tintColor(for state: ControlFeedbackKind) -> Color {
        switch state {
        case .idle:
            .accentColor
        case .copied, .sent, .upToDate:
            .green
        case .failed:
            .orange
        }
    }
}
