import Foundation
import Network

public final class UnixSocketBackendTransport: BackendTransport, @unchecked Sendable {
    private let socketPath: String

    public init(socketPath: String) {
        self.socketPath = socketPath
    }

    public func send(_ request: BackendRequest) async throws -> BackendResponse {
        let connection = try makeConnection()
        try await connection.start()
        defer { connection.cancel() }

        try await connection.send(data: try UnixSocketHTTPFraming.requestData(for: request))
        let (statusCode, headers, body) = try await readResponse(connection: connection)
        return BackendResponse(statusCode: statusCode, headers: headers, body: body)
    }

    public func stream(_ request: BackendRequest) async throws -> AsyncThrowingStream<Data, Error> {
        let connection = try makeConnection()
        try await connection.start()
        try await connection.send(data: try UnixSocketHTTPFraming.requestData(for: request))
        let (_, _, remaining) = try await readResponseHead(connection: connection)

        return AsyncThrowingStream { continuation in
            let task = Task {
                do {
                    var buffer = UnixSocketLineBuffer(initial: remaining)
                    for line in buffer.takeAvailableLines() {
                        continuation.yield(line)
                    }
                    while let chunk = try await connection.receive() {
                        buffer.append(chunk)
                        for line in buffer.takeAvailableLines() {
                            continuation.yield(line)
                        }
                    }
                    if let tail = buffer.finish() {
                        continuation.yield(tail)
                    }
                    connection.cancel()
                    continuation.finish()
                } catch {
                    connection.cancel()
                    continuation.finish(throwing: error)
                }
            }
            continuation.onTermination = { _ in
                task.cancel()
                connection.cancel()
            }
        }
    }

    private func makeConnection() throws -> NWConnection {
        guard FileManager.default.fileExists(atPath: socketPath) else {
            throw BackendTransportError.invalidBaseURL
        }
        return NWConnection(to: .unix(path: socketPath), using: .tcp)
    }
}

enum UnixSocketHTTPFraming {
    static func requestData(for request: BackendRequest) throws -> Data {
        var head = "\(request.method) \(request.path) HTTP/1.0\r\n"
        head += "Host: lazytool.internal\r\n"
        head += "Connection: close\r\n"
        for (key, value) in request.headers {
            head += "\(key): \(value)\r\n"
        }
        if !request.authToken.isEmpty {
            head += "Authorization: Bearer \(request.authToken)\r\n"
        }
        head += "Content-Length: \(request.body?.count ?? 0)\r\n"
        head += "\r\n"
        var data = Data(head.utf8)
        if let body = request.body {
            data.append(body)
        }
        return data
    }

    static func contentLength(from headers: [String: String]) -> Int? {
        for (key, value) in headers where key.lowercased() == "content-length" {
            return Int(value.trimmingCharacters(in: .whitespacesAndNewlines))
        }
        return nil
    }
}

struct UnixSocketLineBuffer {
    private var buffer: Data

    init(initial: Data = Data()) {
        self.buffer = initial
    }

    mutating func append(_ data: Data) {
        buffer.append(data)
    }

    mutating func takeAvailableLines() -> [Data] {
        var lines: [Data] = []
        while let newlineIndex = buffer.firstIndex(of: UInt8(ascii: "\n")) {
            let line = buffer.prefix(upTo: newlineIndex).trimmingTrailingCR()
            let indexAfter = buffer.index(after: newlineIndex)
            buffer.removeSubrange(..<indexAfter)
            if !line.isEmpty {
                lines.append(line)
            }
        }
        return lines
    }

    mutating func finish() -> Data? {
        let line = buffer.trimmingTrailingCR()
        buffer.removeAll(keepingCapacity: false)
        return line.isEmpty ? nil : line
    }
}

private extension NWConnection {
    func start() async throws {
        try await withCheckedThrowingContinuation { (continuation: CheckedContinuation<Void, Error>) in
            stateUpdateHandler = { state in
                switch state {
                case .ready:
                    self.stateUpdateHandler = nil
                    continuation.resume()
                case .failed(let error):
                    self.stateUpdateHandler = nil
                    continuation.resume(throwing: error)
                case .cancelled:
                    self.stateUpdateHandler = nil
                    continuation.resume(throwing: BackendTransportError.invalidResponse)
                default:
                    break
                }
            }
            start(queue: .global())
        }
    }

    func send(data: Data) async throws {
        try await withCheckedThrowingContinuation { (continuation: CheckedContinuation<Void, Error>) in
            send(content: data, completion: .contentProcessed { error in
                if let error {
                    continuation.resume(throwing: error)
                } else {
                    continuation.resume()
                }
            })
        }
    }

    func receive() async throws -> Data? {
        try await withCheckedThrowingContinuation { continuation in
            receive(minimumIncompleteLength: 1, maximumLength: 65536) { data, _, isComplete, error in
                if let error {
                    continuation.resume(throwing: error)
                } else if let data {
                    continuation.resume(returning: data)
                } else if isComplete {
                    continuation.resume(returning: nil)
                } else {
                    continuation.resume(returning: nil)
                }
            }
        }
    }
}

private func readResponse(connection: NWConnection) async throws -> (statusCode: Int, headers: [String: String], body: Data) {
    let (statusCode, headers, remaining) = try await readResponseHead(connection: connection)
    let contentLength = UnixSocketHTTPFraming.contentLength(from: headers)
    var body = remaining
    if let contentLength {
        while body.count < contentLength {
            guard let chunk = try await connection.receive() else { break }
            body.append(chunk)
        }
        if body.count > contentLength {
            body = body.prefix(contentLength)
        }
    } else {
        while let chunk = try await connection.receive() {
            body.append(chunk)
        }
    }
    return (statusCode, headers, body)
}

private func readResponseHead(connection: NWConnection) async throws -> (statusCode: Int, headers: [String: String], remaining: Data) {
    var buffer = Data()
    while true {
        guard let chunk = try await connection.receive() else {
            throw BackendTransportError.malformedHTTPResponse
        }
        buffer.append(chunk)
        if let range = buffer.range(of: Data("\r\n\r\n".utf8)) {
            let headData = buffer.prefix(upTo: range.lowerBound)
            let remainingIndex = range.upperBound
            let remaining = buffer.suffix(from: remainingIndex)
            let (statusCode, headers) = try parseResponseHead(headData)
            return (statusCode, headers, Data(remaining))
        }
        if buffer.count > 1024 * 1024 {
            throw BackendTransportError.malformedHTTPResponse
        }
    }
}

private func parseResponseHead(_ data: Data) throws -> (statusCode: Int, headers: [String: String]) {
    guard let text = String(data: data, encoding: .utf8) else {
        throw BackendTransportError.malformedHTTPResponse
    }
    var lines = text.components(separatedBy: "\r\n")
    guard let statusLine = lines.first, !statusLine.isEmpty else {
        throw BackendTransportError.malformedHTTPResponse
    }
    lines.removeFirst()
    let parts = statusLine.split(separator: " ", maxSplits: 2, omittingEmptySubsequences: true)
    guard parts.count >= 2, let statusCode = Int(parts[1]) else {
        throw BackendTransportError.malformedHTTPResponse
    }
    var headers: [String: String] = [:]
    for line in lines {
        guard !line.isEmpty else { continue }
        let pair = line.split(separator: ":", maxSplits: 1, omittingEmptySubsequences: true)
        guard pair.count == 2 else { continue }
        let key = pair[0].trimmingCharacters(in: .whitespaces).lowercased()
        let value = pair[1].trimmingCharacters(in: .whitespaces)
        headers[key] = value
    }
    return (statusCode, headers)
}

private extension Data {
    func trimmingTrailingCR() -> Data {
        guard let last, last == UInt8(ascii: "\r") else { return self }
        return prefix(count - 1)
    }
}
