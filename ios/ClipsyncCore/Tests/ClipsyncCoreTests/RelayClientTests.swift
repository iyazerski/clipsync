import Foundation
import Testing
@testable import ClipsyncCore

private final class StubURLProtocol: URLProtocol, @unchecked Sendable {
    nonisolated(unsafe) static var handler: ((URLRequest) throws -> (HTTPURLResponse, Data))?
    nonisolated(unsafe) static var keepOpenPaths: Set<String> = []

    override class func canInit(with request: URLRequest) -> Bool { true }
    override class func canonicalRequest(for request: URLRequest) -> URLRequest { request }

    override func startLoading() {
        guard let handler = Self.handler else {
            client?.urlProtocol(self, didFailWithError: URLError(.unknown))
            return
        }
        do {
            let (response, data) = try handler(request)
            client?.urlProtocol(self, didReceive: response, cacheStoragePolicy: .notAllowed)
            if !data.isEmpty {
                client?.urlProtocol(self, didLoad: data)
            }
            if let path = request.url?.path, Self.keepOpenPaths.contains(path) {
                return
            }
            client?.urlProtocolDidFinishLoading(self)
        } catch {
            client?.urlProtocol(self, didFailWithError: error)
        }
    }

    override func stopLoading() {}
}

private func makeStubSession() -> URLSession {
    let config = URLSessionConfiguration.ephemeral
    config.protocolClasses = [StubURLProtocol.self]
    return URLSession(configuration: config)
}

@Suite("RelayClient", .serialized)
struct RelayClientTests {
    let secret = "AAECAwQFBgcICQoLDA0ODxAREhMUFRYXGBkaGxwdHh8"
    let relay = "https://relay.test"

    @Test("Publish and fetchLatest use GET /clip and honor Last-Event-ID")
    func publishAndFetchLatest() async throws {
        let pairing = Pairing(relay: relay, secret: secret)
        let seal = try Seal(secret: secret)
        let sealed = try seal.seal(text: "hello from pc")

        StubURLProtocol.handler = { req in
            let url = req.url!
            #expect(req.value(forHTTPHeaderField: "Authorization") == "Bearer \(seal.token)")
            #expect(req.value(forHTTPHeaderField: RelayClient.deviceHeader) == "iphone-1")

            if req.httpMethod == "POST", url.path == "/clip" {
                let resp = HTTPURLResponse(url: url, statusCode: 200, httpVersion: nil, headerFields: nil)!
                return (resp, Data("{\"id\":42}".utf8))
            }
            if req.httpMethod == "GET", url.path == "/clip" {
                if req.value(forHTTPHeaderField: "Last-Event-ID") == "42" {
                    let resp = HTTPURLResponse(url: url, statusCode: 204, httpVersion: nil, headerFields: nil)!
                    return (resp, Data())
                }
                let resp = HTTPURLResponse(url: url, statusCode: 200, httpVersion: nil, headerFields: nil)!
                return (resp, Data("{\"id\":99,\"sealed\":\"\(sealed)\"}".utf8))
            }
            Issue.record("Unexpected request: \(req.httpMethod ?? "") \(url)")
            let resp = HTTPURLResponse(url: url, statusCode: 500, httpVersion: nil, headerFields: nil)!
            return (resp, Data())
        }

        let session = makeStubSession()
        let publishedID = try await RelayClient.publish(pairing: pairing, device: "iphone-1", text: "from phone", session: session)
        #expect(publishedID == 42)

        let nothingNew = try await RelayClient.fetchLatest(pairing: pairing, device: "iphone-1", seen: 42, session: session)
        #expect(nothingNew == nil)

        let fetched = try await RelayClient.fetchLatest(pairing: pairing, device: "iphone-1", seen: 0, session: session)
        #expect(fetched?.id == 99)
        let opened = try seal.open(sealed: fetched!.sealed, opened: OpenedNonces(), id: fetched!.id)
        #expect(opened.text == "hello from pc")
    }

    @Test("fetchLatest falls back to GET /events when talking to an older relay")
    func fetchLatestFallbackToEvents() async throws {
        let pairing = Pairing(relay: relay, secret: secret)
        let seal = try Seal(secret: secret)
        let sealed = try seal.seal(text: "from older relay")

        StubURLProtocol.handler = { req in
            let url = req.url!
            if req.httpMethod == "GET", url.path == "/clip" {
                let resp = HTTPURLResponse(url: url, statusCode: 405, httpVersion: nil, headerFields: nil)!
                return (resp, Data())
            }
            if req.httpMethod == "GET", url.path == "/events" {
                let resp = HTTPURLResponse(
                    url: url,
                    statusCode: 200,
                    httpVersion: nil,
                    headerFields: ["Content-Type": "text/event-stream"]
                )!
                let sse = "id: 77\ndata: \(sealed)\n\n"
                return (resp, Data(sse.utf8))
            }
            let resp = HTTPURLResponse(url: url, statusCode: 500, httpVersion: nil, headerFields: nil)!
            return (resp, Data())
        }

        let fetched = try await RelayClient.fetchLatest(pairing: pairing, device: "iphone-1", seen: 0, session: makeStubSession())
        #expect(fetched?.id == 77)
        let opened = try seal.open(sealed: fetched!.sealed, opened: OpenedNonces(), id: fetched!.id)
        #expect(opened.text == "from older relay")
    }

    @Test("fetchLatest returns nil promptly when fallback GET /events stream stays idle")
    func fetchLatestFallbackIdleEventsReturnsPromptly() async throws {
        let pairing = Pairing(relay: relay, secret: secret)
        StubURLProtocol.keepOpenPaths = ["/events"]
        defer { StubURLProtocol.keepOpenPaths = [] }

        StubURLProtocol.handler = { req in
            let url = req.url!
            if req.httpMethod == "GET", url.path == "/clip" {
                let resp = HTTPURLResponse(url: url, statusCode: 405, httpVersion: nil, headerFields: nil)!
                return (resp, Data())
            }
            if req.httpMethod == "GET", url.path == "/events" {
                let resp = HTTPURLResponse(
                    url: url,
                    statusCode: 200,
                    httpVersion: nil,
                    headerFields: ["Content-Type": "text/event-stream"]
                )!
                return (resp, Data())
            }
            let resp = HTTPURLResponse(url: url, statusCode: 500, httpVersion: nil, headerFields: nil)!
            return (resp, Data())
        }

        let start = ContinuousClock.now
        let fetched = try await RelayClient.fetchLatest(pairing: pairing, device: "iphone-1", seen: 10, session: makeStubSession())
        let elapsed = ContinuousClock.now - start

        #expect(fetched == nil)
        #expect(elapsed < .seconds(2))
    }
}
