import ClipsyncCore
import SwiftUI
import UIKit
import UniformTypeIdentifiers

@objc(ShareViewController)
final class ShareViewController: UIViewController {
    override func viewDidLoad() {
        super.viewDidLoad()
        view.backgroundColor = .clear
        let host = UIHostingController(rootView: ShareStatusView(
            loadAndSend: { [weak self] in
                try await self?.extractAndSend() ?? false
            },
            dismiss: { [weak self] in
                self?.extensionContext?.completeRequest(returningItems: nil)
            }
        ))
        host.view.backgroundColor = .clear
        addChild(host)
        view.addSubview(host.view)
        host.view.translatesAutoresizingMaskIntoConstraints = false
        NSLayoutConstraint.activate([
            host.view.topAnchor.constraint(equalTo: view.topAnchor),
            host.view.bottomAnchor.constraint(equalTo: view.bottomAnchor),
            host.view.leadingAnchor.constraint(equalTo: view.leadingAnchor),
            host.view.trailingAnchor.constraint(equalTo: view.trailingAnchor),
        ])
        host.didMove(toParent: self)
    }

    private func extractAndSend() async throws -> Bool {
        let store = SharedStore.shared
        guard let pairing = store.pairing else {
            throw ShareError.notPaired
        }
        guard let text = await extractSharedText(), !text.isEmpty else {
            throw ClipsyncError.emptyClipboard
        }
        let id = try await RelayClient.publish(pairing: pairing, device: store.deviceID, text: text)
        if id > store.seen {
            store.seen = id
        }
        return true
    }

    private func extractSharedText() async -> String? {
        guard let items = extensionContext?.inputItems as? [NSExtensionItem] else { return nil }
        for item in items {
            for provider in item.attachments ?? [] {
                if provider.hasItemConformingToTypeIdentifier(UTType.plainText.identifier),
                   let text = await loadText(from: provider, typeIdentifier: UTType.plainText.identifier) {
                    return text
                }
                if provider.hasItemConformingToTypeIdentifier(UTType.url.identifier),
                   let text = await loadText(from: provider, typeIdentifier: UTType.url.identifier) {
                    return text
                }
            }
        }
        return nil
    }

    private func loadText(from provider: NSItemProvider, typeIdentifier: String) async -> String? {
        await withCheckedContinuation { continuation in
            provider.loadItem(forTypeIdentifier: typeIdentifier) { item, _ in
                if let str = item as? String {
                    continuation.resume(returning: str)
                } else if let url = item as? URL {
                    continuation.resume(returning: url.absoluteString)
                } else if let data = item as? Data, let str = String(data: data, encoding: .utf8) {
                    continuation.resume(returning: str)
                } else {
                    continuation.resume(returning: nil)
                }
            }
        }
    }
}

private enum ShareError: LocalizedError {
    case notPaired

    var errorDescription: String? {
        String(localized: "share.pair_first", defaultValue: "Open clipsync and pair with a computer first.")
    }
}

private struct ShareStatusView: View {
    enum Phase {
        case sending
        case sent
        case failed(String)
    }

    let loadAndSend: () async throws -> Bool
    let dismiss: () -> Void

    @State private var phase: Phase = .sending

    var body: some View {
        ZStack {
            Color.black.opacity(0.25).ignoresSafeArea()
            VStack(spacing: 14) {
                switch phase {
                case .sending:
                    ProgressView()
                        .controlSize(.large)
                    Text("Sending to your computers…")
                        .font(.headline)
                case .sent:
                    Image(systemName: "checkmark.circle.fill")
                        .font(.system(size: 38))
                        .foregroundStyle(.green)
                    Text("Sent to your computers")
                        .font(.headline)
                case let .failed(message):
                    Image(systemName: "exclamationmark.triangle.fill")
                        .font(.system(size: 34))
                        .foregroundStyle(.orange)
                    Text(message)
                        .font(.subheadline)
                        .multilineTextAlignment(.center)
                    Button(String(localized: "done", defaultValue: "Done"), action: dismiss)
                        .buttonStyle(.borderedProminent)
                }
            }
            .padding(24)
            .frame(maxWidth: 280)
            .background(.regularMaterial, in: RoundedRectangle(cornerRadius: 20, style: .continuous))
        }
        .task {
            do {
                _ = try await loadAndSend()
                phase = .sent
                try? await Task.sleep(for: .milliseconds(750))
                dismiss()
            } catch {
                phase = .failed(error.localizedDescription)
            }
        }
    }
}
