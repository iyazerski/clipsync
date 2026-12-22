#if DEBUG
import ClipsyncCore
#endif
import SwiftUI

@main
struct ClipsyncApp: App {
    @Environment(\.scenePhase) private var scenePhase
    @State private var model = SyncModel()

    var body: some Scene {
        WindowGroup {
            ContentView(model: model)
                .onOpenURL { url in
                    model.handleIncomingURL(url)
                }
                #if DEBUG
                .task {
                    let env = ProcessInfo.processInfo.environment
                    if let raw = env["CLIPSYNC_DEMO_URL"], let url = URL(string: raw) {
                        model.handleIncomingURL(url)
                    }
                    if env["CLIPSYNC_DEMO_CONFLICT"] != nil {
                        try? await Task.sleep(for: .seconds(1.5))
                        model.conflictClip = OpenedClip(
                            id: 42,
                            text: "https://iyazerski.github.io/clipsync/\nSynced seamlessly from MacBook Air.",
                            sealedAt: Date()
                        )
                    }
                }
                #endif
                .onReceive(NotificationCenter.default.publisher(for: .clipsyncControlSyncRequested)) { _ in
                    Task { await model.handleControlCenterTrigger() }
                }
                .onChange(of: scenePhase) { _, phase in
                    switch phase {
                    case .active:
                        Task { await model.onBecameActive() }
                    case .background:
                        model.onResignedActive()
                    case .inactive:
                        // Keep the foreground stream alive across brief interruptions (Control Center, screenshots, alerts).
                        break
                    @unknown default:
                        break
                    }
                }
        }
    }
}
