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
