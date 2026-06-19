import Foundation
import Testing
@testable import LazyToolCore

@Suite("Backend Transport Tests")
struct BackendTransportTests {
    @Test func backendRequestAddsBearerToken() throws {
        let request = BackendRequest(method: "GET", path: "/api/devices", authToken: "secret")
        let urlRequest = try HTTPBackendTransport.urlRequest(
            baseURL: URL(string: "http://127.0.0.1:8080")!,
            request: request
        )
        #expect(urlRequest.value(forHTTPHeaderField: "Authorization") == "Bearer secret")
        #expect(urlRequest.url?.absoluteString == "http://127.0.0.1:8080/api/devices")
    }

    @Test func backendRequestPreservesHeaders() throws {
        let request = BackendRequest(
            method: "POST",
            path: "/api/agent/turns/stream",
            headers: ["Accept": "application/x-ndjson"],
            body: Data("{}".utf8),
            authToken: "secret"
        )
        let urlRequest = try HTTPBackendTransport.urlRequest(
            baseURL: URL(string: "http://127.0.0.1:8080")!,
            request: request
        )
        #expect(urlRequest.httpMethod == "POST")
        #expect(urlRequest.value(forHTTPHeaderField: "Accept") == "application/x-ndjson")
        #expect(urlRequest.httpBody == Data("{}".utf8))
    }

    @Test func unixSocketRequestUsesHTTP10ToAvoidChunkedFraming() throws {
        let request = BackendRequest(method: "GET", path: "/api/devices", authToken: "secret")
        let data = try UnixSocketHTTPFraming.requestData(for: request)
        let text = String(data: data, encoding: .utf8) ?? ""
        #expect(text.hasPrefix("GET /api/devices HTTP/1.0\r\n"))
        #expect(text.contains("Authorization: Bearer secret\r\n"))
        #expect(text.contains("Connection: close\r\n"))
    }

    @Test func unixSocketContentLengthLookupIsCaseInsensitive() {
        #expect(UnixSocketHTTPFraming.contentLength(from: ["content-length": "41"]) == 41)
        #expect(UnixSocketHTTPFraming.contentLength(from: ["Content-Length": "42"]) == 42)
    }

    @Test func unixSocketLineBufferPreservesInitialResponseBytes() {
        var buffer = UnixSocketLineBuffer(initial: Data("first\r\npartial".utf8))
        #expect(buffer.takeAvailableLines() == [Data("first".utf8)])

        buffer.append(Data(" second\n".utf8))
        #expect(buffer.takeAvailableLines() == [Data("partial second".utf8)])
        #expect(buffer.finish() == nil)
    }
}
