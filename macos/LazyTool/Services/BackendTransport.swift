import Foundation

public struct BackendRequest: Sendable {
    public let method: String
    public let path: String
    public let headers: [String: String]
    public let body: Data?
    public let timeout: TimeInterval
    public let authToken: String

    public init(
        method: String,
        path: String,
        headers: [String: String] = [:],
        body: Data? = nil,
        timeout: TimeInterval = 600,
        authToken: String = ""
    ) {
        self.method = method
        self.path = path
        self.headers = headers
        self.body = body
        self.timeout = timeout
        self.authToken = authToken
    }
}

public struct BackendResponse: Sendable {
    public let statusCode: Int
    public let headers: [String: String]
    public let body: Data
}

public protocol BackendTransport: Sendable {
    func send(_ request: BackendRequest) async throws -> BackendResponse
    func stream(_ request: BackendRequest) async throws -> AsyncThrowingStream<Data, Error>
}

public enum BackendTransportError: Error, LocalizedError {
    case invalidBaseURL
    case invalidResponse
    case unsupportedStreaming
    case malformedHTTPResponse

    public var errorDescription: String? {
        switch self {
        case .invalidBaseURL: return "Invalid backend base URL"
        case .invalidResponse: return "Invalid backend response"
        case .unsupportedStreaming: return "Backend transport does not support streaming"
        case .malformedHTTPResponse: return "Malformed backend HTTP response"
        }
    }
}
