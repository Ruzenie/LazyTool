import Foundation

@Observable
public final class APIClient {
    public let baseURL: String
    private let session: URLSession
    private let decoder: JSONDecoder

    public init(baseURL: String = "http://localhost:8080") {
        self.baseURL = baseURL
        self.session = URLSession.shared
        self.decoder = JSONDecoder()
        let formatter = ISO8601DateFormatter()
        formatter.formatOptions = [.withInternetDateTime, .withFractionalSeconds]
        self.decoder.dateDecodingStrategy = .custom { decoder in
            let container = try decoder.singleValueContainer()
            let str = try container.decode(String.self)
            if let date = formatter.date(from: str) { return date }
            let basic = ISO8601DateFormatter()
            basic.formatOptions = [.withInternetDateTime]
            if let date = basic.date(from: str) { return date }
            throw DecodingError.dataCorruptedError(in: container, debugDescription: "Invalid date: \(str)")
        }
    }

    public func fetchDevices() async throws -> [Device] {
        try await get("/api/devices")
    }

    public func fetchDevice(id: String) async throws -> Device {
        try await get("/api/devices/\(id)")
    }

    public func fetchTasks() async throws -> [TaskRecord] {
        try await get("/api/tasks")
    }

    public func createTask(prompt: String, deviceID: String?) async throws -> TaskRecord {
        let body: [String: Any] = [
            "prompt": prompt,
            "device_id": deviceID ?? ""
        ]
        return try await post("/api/tasks", body: body)
    }

    public func startDiscussion(topic: String, participants: [[String: String]]) async throws {
        let body: [String: Any] = [
            "topic": topic,
            "participants": participants
        ]
        let _: EmptyResponse = try await post("/api/discussions", body: body)
    }

    public func killProcess(pid: Int, force: Bool = false) async throws {
        let path = "/api/process/\(pid)/kill" + (force ? "?signal=kill" : "")
        let _: EmptyResponse = try await post(path, body: [:])
    }

    private func get<T: Decodable>(_ path: String) async throws -> T {
        let url = URL(string: baseURL + path)!
        let (data, _) = try await session.data(from: url)
        return try decoder.decode(T.self, from: data)
    }

    private func post<T: Decodable>(_ path: String, body: [String: Any]) async throws -> T {
        let url = URL(string: baseURL + path)!
        var request = URLRequest(url: url)
        request.httpMethod = "POST"
        request.setValue("application/json", forHTTPHeaderField: "Content-Type")
        request.httpBody = try JSONSerialization.data(withJSONObject: body)
        let (data, _) = try await session.data(for: request)
        return try decoder.decode(T.self, from: data)
    }
}

private struct EmptyResponse: Decodable {}
