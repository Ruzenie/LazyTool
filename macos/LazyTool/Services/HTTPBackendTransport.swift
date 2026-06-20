import Foundation

public final class HTTPBackendTransport: BackendTransport, @unchecked Sendable {
    private let baseURL: URL
    private let session: URLSession

    public init(baseURL: URL = URL(string: "http://localhost:8080")!, session: URLSession = .shared) {
        self.baseURL = baseURL
        self.session = session
    }

    public static func urlRequest(baseURL: URL, request: BackendRequest) throws -> URLRequest {
        guard let url = URL(string: request.path, relativeTo: baseURL)?.absoluteURL else {
            throw BackendTransportError.invalidBaseURL
        }
        var urlRequest = URLRequest(url: url, timeoutInterval: request.timeout)
        urlRequest.httpMethod = request.method
        for (key, value) in request.headers {
            urlRequest.setValue(value, forHTTPHeaderField: key)
        }
        if !request.authToken.isEmpty {
            urlRequest.setValue("Bearer \(request.authToken)", forHTTPHeaderField: "Authorization")
        }
        urlRequest.httpBody = request.body
        return urlRequest
    }

    public func send(_ request: BackendRequest) async throws -> BackendResponse {
        let urlRequest = try Self.urlRequest(baseURL: baseURL, request: request)
        let (data, response) = try await session.data(for: urlRequest)
        guard let http = response as? HTTPURLResponse else {
            throw BackendTransportError.invalidResponse
        }
        return BackendResponse(
            statusCode: http.statusCode,
            headers: Dictionary(uniqueKeysWithValues: http.allHeaderFields.compactMap { key, value in
                guard let key = key as? String, let value = value as? String else { return nil }
                return (key, value)
            }),
            body: data
        )
    }

    public func stream(_ request: BackendRequest) async throws -> AsyncThrowingStream<Data, Error> {
        let urlRequest = try Self.urlRequest(baseURL: baseURL, request: request)
        let (bytes, response) = try await session.bytes(for: urlRequest)
        guard let http = response as? HTTPURLResponse else {
            throw BackendTransportError.invalidResponse
        }
        guard (200..<300).contains(http.statusCode) else {
            throw APIClientError.httpStatus(http.statusCode, "")
        }
        return AsyncThrowingStream { continuation in
            Task {
                do {
                    for try await line in bytes.lines {
                        continuation.yield(Data(line.utf8))
                    }
                    continuation.finish()
                } catch {
                    continuation.finish(throwing: error)
                }
            }
        }
    }
}
