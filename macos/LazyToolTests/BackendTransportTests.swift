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
}
