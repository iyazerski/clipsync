import Foundation

public struct RemoteClip: Equatable, Sendable {
    public let id: UInt64
    public let sealed: String

    public init(id: UInt64, sealed: String) {
        self.id = id
        self.sealed = sealed
    }
}

private final class NoRedirectDelegate: NSObject, URLSessionTaskDelegate, Sendable {
    func urlSession(
        _ session: URLSession,
        task: URLSessionTask,
        willPerformHTTPRedirection response: HTTPURLResponse,
        newRequest request: URLRequest
    ) async -> URLRequest? {
        nil
    }
}

extension URLSession {
    /// Shared session that refuses HTTP redirects so bearer tokens never leak.
    public static let clipsync: URLSession = {
        let config = URLSessionConfiguration.ephemeral
        config.timeoutIntervalForRequest = 20
        config.timeoutIntervalForResource = 120
        config.waitsForConnectivity = false
        return URLSession(configuration: config, delegate: NoRedirectDelegate(), delegateQueue: nil)
    }()

    /// Session tuned for long-lived foreground SSE event streams.
    public static let clipsyncStream: URLSession = {
        let config = URLSessionConfiguration.ephemeral
        config.timeoutIntervalForRequest = 100
        config.timeoutIntervalForResource = 60 * 60 * 24
        config.waitsForConnectivity = false
        return URLSession(configuration: config, delegate: NoRedirectDelegate(), delegateQueue: nil)
    }()
}

/// Relay HTTP & SSE client matching `internal/client/client.go` and `relay/main.go`.
public enum RelayClient {
    public static let defaultRelay = "https://clip.iyazerski.dev"
    public static let clipPath = "/clip"
    public static let eventsPath = "/events"
    public static let devicePath = "/device"
    public static let deviceHeader = "X-Clipsync-Device"
    public static let profileHeader = "X-Clipsync-Profile"

    /// Normalizes a relay URL. Only `https://` is allowed in production; tests may allow `http://127.0.0.1`.
    public static func normalizeRelay(_ raw: String, allowLoopbackHTTP: Bool = false) throws -> String {
        var trimmed = raw.trimmingCharacters(in: .whitespacesAndNewlines)
        while trimmed.hasSuffix("/") {
            trimmed.removeLast()
        }
        guard !trimmed.isEmpty,
              !trimmed.contains("#"),
              !trimmed.contains("?"),
              let components = URLComponents(string: trimmed),
              let scheme = components.scheme?.lowercased(),
              let host = components.host,
              !host.isEmpty,
              components.user == nil,
              components.password == nil,
              components.query == nil,
              components.fragment == nil
        else {
            throw ClipsyncError.invalidRelay
        }
        let isLoopback = allowLoopbackHTTP && scheme == "http" && (host == "127.0.0.1" || host == "localhost")
        guard scheme == "https" || isLoopback else {
            throw ClipsyncError.invalidRelay
        }
        return trimmed
    }

    private static func authorizedRequest(
        relay: String,
        path: String,
        method: String,
        token: String,
        device: String
    ) throws -> URLRequest {
        guard let url = URL(string: relay + path) else {
            throw ClipsyncError.invalidRelay
        }
        var request = URLRequest(url: url)
        request.httpMethod = method
        request.setValue("Bearer \(token)", forHTTPHeaderField: "Authorization")
        request.setValue(device, forHTTPHeaderField: deviceHeader)
        return request
    }

    /// Encrypts and publishes `text`, returning the relay-assigned clip ID.
    @discardableResult
    public static func publish(
        pairing: Pairing,
        device: String,
        text: String,
        now: Date = Date(),
        session: URLSession = .clipsync
    ) async throws -> UInt64 {
        let seal = try Seal(secret: pairing.secret)
        let sealed = try seal.seal(text: text, now: now)
        var request = try authorizedRequest(
            relay: pairing.relay,
            path: clipPath,
            method: "POST",
            token: seal.token,
            device: device
        )
        request.setValue("text/plain", forHTTPHeaderField: "Content-Type")
        request.httpBody = Data(sealed.utf8)

        let (data, response) = try await session.data(for: request)
        guard let http = response as? HTTPURLResponse else {
            throw ClipsyncError.unexpectedResponse
        }
        switch http.statusCode {
        case 200..<300:
            struct PublishResponse: Decodable { let id: UInt64 }
            return (try? JSONDecoder().decode(PublishResponse.self, from: data).id) ?? 0
        case 401:
            throw ClipsyncError.refused
        case 413:
            throw ClipsyncError.tooLong
        default:
            throw ClipsyncError.relayStatus(http.statusCode)
        }
    }

    /// Pulls the room's latest unseen clip on demand via `GET /clip`.
    /// Falls back to a brief peek on `GET /events` if talking to an older relay that predates `GET /clip`.
    public static func fetchLatest(
        pairing: Pairing,
        device: String,
        seen: UInt64,
        session: URLSession = .clipsync
    ) async throws -> RemoteClip? {
        let seal = try Seal(secret: pairing.secret)
        var request = try authorizedRequest(
            relay: pairing.relay,
            path: clipPath,
            method: "GET",
            token: seal.token,
            device: device
        )
        request.setValue(String(seen), forHTTPHeaderField: "Last-Event-ID")

        let (data, response) = try await session.data(for: request)
        guard let http = response as? HTTPURLResponse else {
            throw ClipsyncError.unexpectedResponse
        }
        switch http.statusCode {
        case 200:
            struct LatestResponse: Decodable {
                let id: UInt64
                let sealed: String
            }
            let decoded = try JSONDecoder().decode(LatestResponse.self, from: data)
            return RemoteClip(id: decoded.id, sealed: decoded.sealed)
        case 204:
            return nil
        case 404, 405:
            // Backwards compatibility with relays deployed before GET /clip existed.
            return try await peekEvents(pairing: pairing, seal: seal, device: device, seen: seen, session: session)
        case 401:
            throw ClipsyncError.refused
        default:
            throw ClipsyncError.relayStatus(http.statusCode)
        }
    }

    /// Opens `GET /events` briefly to read any queued latest clip from an older relay.
    /// Uses a cancellable `URLSessionDataTask` instead of `URLSession.bytes(for:)` because
    /// `AsyncBytes` does not unblock on task cancellation while an idle SSE stream waits for data.
    private static func peekEvents(
        pairing: Pairing,
        seal: Seal,
        device: String,
        seen: UInt64,
        session: URLSession
    ) async throws -> RemoteClip? {
        var request = try authorizedRequest(
            relay: pairing.relay,
            path: eventsPath,
            method: "GET",
            token: seal.token,
            device: device
        )
        request.setValue("text/event-stream", forHTTPHeaderField: "Accept")
        request.setValue(String(seen), forHTTPHeaderField: "Last-Event-ID")

        let peeker = EventPeeker(configuration: session.configuration)
        return try await withTaskCancellationHandler {
            try await peeker.run(request: request, idleTimeoutMs: 250)
        } onCancel: {
            peeker.cancel()
        }
    }

    /// Tells the relay that this device unpaired so peer device lists remove it.
    public static func leave(
        pairing: Pairing,
        device: String,
        session: URLSession = .clipsync
    ) async throws {
        let seal = try Seal(secret: pairing.secret)
        let request = try authorizedRequest(
            relay: pairing.relay,
            path: devicePath,
            method: "DELETE",
            token: seal.token,
            device: device
        )
        let (_, response) = try await session.data(for: request)
        guard let http = response as? HTTPURLResponse else {
            throw ClipsyncError.unexpectedResponse
        }
        switch http.statusCode {
        case 200..<300:
            return
        case 401:
            throw ClipsyncError.refused
        default:
            throw ClipsyncError.relayStatus(http.statusCode)
        }
    }

    /// Follows the relay's SSE stream while the app is in the foreground.
    public static func stream(
        pairing: Pairing,
        device: String,
        profile: Profile,
        seen: UInt64,
        opened: OpenedNonces,
        session: URLSession = .clipsyncStream,
        onConnected: @Sendable () async -> Void,
        onClip: @Sendable (UInt64, Result<OpenedClip, Error>) async -> Void,
        onDevices: @Sendable (DeviceNews) async -> Void
    ) async throws {
        let seal = try Seal(secret: pairing.secret)
        var request = try authorizedRequest(
            relay: pairing.relay,
            path: eventsPath,
            method: "GET",
            token: seal.token,
            device: device
        )
        request.setValue("text/event-stream", forHTTPHeaderField: "Accept")
        request.setValue(String(seen), forHTTPHeaderField: "Last-Event-ID")
        if let sealedProfile = try? seal.sealProfile(device: device, profile: profile) {
            request.setValue(sealedProfile, forHTTPHeaderField: profileHeader)
        }

        let (bytes, response) = try await session.bytes(for: request)
        guard let http = response as? HTTPURLResponse else {
            throw ClipsyncError.unexpectedResponse
        }
        if http.statusCode == 401 {
            throw ClipsyncError.refused
        }
        guard (200..<300).contains(http.statusCode) else {
            throw ClipsyncError.relayStatus(http.statusCode)
        }

        await onConnected()

        // Read raw bytes instead of bytes.lines, because Foundation's AsyncLineSequence skips empty lines.
        var parser = SSEParser()
        var lineBytes: [UInt8] = []
        for try await byte in bytes {
            try Task.checkCancellation()
            if byte == 0x0A {
                if lineBytes.last == 0x0D { lineBytes.removeLast() }
                let line = String(decoding: lineBytes, as: UTF8.self)
                lineBytes.removeAll(keepingCapacity: true)
                guard let message = try parser.feed(line: line) else { continue }
                if message.event == Devices.eventName {
                    let nowMs = Int64((Date().timeIntervalSince1970 * 1000.0).rounded(.towardZero))
                    if let news = try? Devices.parse(seal: seal, selfID: device, json: message.data, nowMs: nowMs) {
                        await onDevices(news)
                    }
                } else if message.event.isEmpty {
                    let result: Result<OpenedClip, Error>
                    do {
                        result = .success(try seal.open(sealed: message.data, opened: opened, id: message.id))
                    } catch {
                        result = .failure(error)
                    }
                    await onClip(message.id, result)
                }
            } else {
                lineBytes.append(byte)
            }
        }
    }
}

/// Minimal SSE parser that preserves empty-line event delimiters.
private struct SSEParser {
    struct Message {
        let id: UInt64
        let event: String
        let data: String
    }

    private var id: UInt64 = 0
    private var event = ""
    private var data = ""

    mutating func feed(line: String) throws -> Message? {
        if line.isEmpty {
            defer {
                id = 0
                event = ""
                data = ""
            }
            return data.isEmpty ? nil : Message(id: id, event: event, data: data)
        }
        if line.hasPrefix("event:") {
            event = line.dropFirst(6).trimmingCharacters(in: .whitespaces)
        } else if line.hasPrefix("id:") {
            id = UInt64(line.dropFirst(3).trimmingCharacters(in: .whitespaces)) ?? 0
        } else if line.hasPrefix("data:") {
            let part = line.dropFirst(5).trimmingCharacters(in: .whitespaces)
            if data.utf8.count + part.utf8.count > Seal.maxSealedLength {
                throw ClipsyncError.tooLong
            }
            data.append(part)
        }
        return nil
    }
}

/// Short-lived SSE peeker that cancels its underlying `URLSessionDataTask` immediately
/// once an initial clip arrives or the post-header idle window expires.
private final class EventPeeker: NSObject, URLSessionDataDelegate, @unchecked Sendable {
    private let lock = NSLock()
    private let configuration: URLSessionConfiguration
    private var session: URLSession?
    private var task: URLSessionDataTask?
    private var timer: DispatchWorkItem?
    private var continuation: CheckedContinuation<RemoteClip?, Error>?
    private var parser = SSEParser()
    private var lineBytes: [UInt8] = []
    private var idleTimeoutMs: Int = 250
    private var finished = false

    init(configuration: URLSessionConfiguration) {
        let copy = (configuration.copy() as? URLSessionConfiguration) ?? .ephemeral
        copy.timeoutIntervalForRequest = 10
        copy.timeoutIntervalForResource = 15
        self.configuration = copy
    }

    func run(request: URLRequest, idleTimeoutMs: Int) async throws -> RemoteClip? {
        try await withCheckedThrowingContinuation { continuation in
            lock.lock()
            if finished {
                lock.unlock()
                continuation.resume(throwing: CancellationError())
                return
            }
            self.idleTimeoutMs = idleTimeoutMs
            self.continuation = continuation
            let session = URLSession(configuration: configuration, delegate: self, delegateQueue: nil)
            let task = session.dataTask(with: request)
            self.session = session
            self.task = task
            lock.unlock()
            task.resume()
        }
    }

    func cancel() {
        finish(.failure(CancellationError()))
    }

    private func finish(_ result: Result<RemoteClip?, Error>) {
        lock.lock()
        guard !finished else {
            lock.unlock()
            return
        }
        finished = true
        let cont = continuation
        continuation = nil
        let timer = self.timer
        self.timer = nil
        let task = self.task
        self.task = nil
        let session = self.session
        self.session = nil
        lock.unlock()

        timer?.cancel()
        task?.cancel()
        session?.invalidateAndCancel()
        cont?.resume(with: result)
    }

    func urlSession(
        _ session: URLSession,
        task: URLSessionTask,
        willPerformHTTPRedirection response: HTTPURLResponse,
        newRequest request: URLRequest,
        completionHandler: @escaping (URLRequest?) -> Void
    ) {
        completionHandler(nil)
    }

    func urlSession(
        _ session: URLSession,
        dataTask: URLSessionDataTask,
        didReceive response: URLResponse,
        completionHandler: @escaping (URLSession.ResponseDisposition) -> Void
    ) {
        guard let http = response as? HTTPURLResponse else {
            completionHandler(.cancel)
            finish(.failure(ClipsyncError.unexpectedResponse))
            return
        }
        if http.statusCode == 401 {
            completionHandler(.cancel)
            finish(.failure(ClipsyncError.refused))
            return
        }
        guard (200..<300).contains(http.statusCode) else {
            completionHandler(.cancel)
            finish(.failure(ClipsyncError.relayStatus(http.statusCode)))
            return
        }

        // The relay flushes any queued latest clip right after the 200 OK headers;
        // if nothing arrives within idleTimeoutMs, the room has no unseen clip.
        let work = DispatchWorkItem { [weak self] in
            self?.finish(.success(nil))
        }
        lock.lock()
        let timeoutMs = idleTimeoutMs
        if !finished {
            timer = work
        }
        lock.unlock()
        DispatchQueue.global(qos: .userInitiated).asyncAfter(deadline: .now() + .milliseconds(timeoutMs), execute: work)
        completionHandler(.allow)
    }

    func urlSession(_ session: URLSession, dataTask: URLSessionDataTask, didReceive data: Data) {
        var found: RemoteClip?
        var parseError: Error?

        lock.lock()
        if !finished {
            for byte in data {
                if byte == 0x0A {
                    if lineBytes.last == 0x0D { lineBytes.removeLast() }
                    let line = String(decoding: lineBytes, as: UTF8.self)
                    lineBytes.removeAll(keepingCapacity: true)
                    do {
                        if let message = try parser.feed(line: line), message.event.isEmpty {
                            found = RemoteClip(id: message.id, sealed: message.data)
                            break
                        }
                    } catch {
                        parseError = error
                        break
                    }
                } else {
                    lineBytes.append(byte)
                }
            }
        }
        lock.unlock()

        if let found {
            finish(.success(found))
        } else if let parseError {
            finish(.failure(parseError))
        }
    }

    func urlSession(_ session: URLSession, task: URLSessionTask, didCompleteWithError error: Error?) {
        if let error {
            finish(.failure(error))
        } else {
            finish(.success(nil))
        }
    }
}
