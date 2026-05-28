import Foundation

public enum APIClientError: Error, LocalizedError {
    case invalidResponse
    case httpStatus(Int, String)

    public var errorDescription: String? {
        switch self {
        case .invalidResponse:
            return "Invalid server response"
        case let .httpStatus(status, message):
            if message.isEmpty {
                return "HTTP \(status)"
            }
            return message
        }
    }
}

public struct LLMProviderInfo: Identifiable, Decodable, Equatable {
    public let name: String
    public let apiKeyConfigured: Bool
    public let baseURL: String
    public let defaultModel: String
    public let `protocol`: String
    public let models: [String]
    public let available: Bool

    public var id: String { name }

    private enum CodingKeys: String, CodingKey {
        case name
        case apiKeyConfigured = "api_key_configured"
        case baseURL = "base_url"
        case defaultModel = "default_model"
        case `protocol`
        case models
        case available
    }
}

public struct ProviderProtocolInfo: Identifiable, Decodable, Equatable {
    public let id: String
    public let label: String
    public let description: String
}

public struct ProviderConfigPayload {
    public let name: String
    public let apiKey: String?
    public let clearAPIKey: Bool
    public let baseURL: String
    public let defaultModel: String
    public let `protocol`: String
    public let models: [String]

    public init(
        name: String,
        apiKey: String?,
        clearAPIKey: Bool = false,
        baseURL: String,
        defaultModel: String,
        protocol: String,
        models: [String]
    ) {
        self.name = name
        self.apiKey = apiKey
        self.clearAPIKey = clearAPIKey
        self.baseURL = baseURL
        self.defaultModel = defaultModel
        self.protocol = `protocol`
        self.models = models
    }

    var body: [String: Any] {
        var body: [String: Any] = [
            "name": name,
            "clear_api_key": clearAPIKey,
            "base_url": baseURL,
            "default_model": defaultModel,
            "protocol": `protocol`,
            "models": models
        ]
        if let apiKey {
            body["api_key"] = apiKey
        }
        return body
    }
}

private struct ProviderModelsResponse: Decodable {
    let provider: String
    let models: [String]
}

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

    public func fetchProviders() async throws -> [LLMProviderInfo] {
        try await get("/api/providers")
    }

    public func fetchProviderProtocols() async throws -> [ProviderProtocolInfo] {
        try await get("/api/provider-protocols")
    }

    public func fetchModels(provider name: String) async throws -> [String] {
        let encodedName = name.addingPercentEncoding(withAllowedCharacters: .urlPathAllowed) ?? name
        let response: ProviderModelsResponse = try await get("/api/providers/\(encodedName)/models")
        return response.models
    }

    public func createProvider(_ payload: ProviderConfigPayload) async throws -> LLMProviderInfo {
        try await post("/api/providers", body: payload.body)
    }

    public func updateProvider(_ payload: ProviderConfigPayload) async throws -> LLMProviderInfo {
        let encodedName = payload.name.addingPercentEncoding(withAllowedCharacters: .urlPathAllowed) ?? payload.name
        return try await put("/api/providers/\(encodedName)", body: payload.body)
    }

    public func deleteProvider(name: String) async throws {
        let encodedName = name.addingPercentEncoding(withAllowedCharacters: .urlPathAllowed) ?? name
        let _: EmptyResponse = try await delete("/api/providers/\(encodedName)")
    }

    public func killProcess(pid: Int, force: Bool = false) async throws {
        let path = "/api/process/\(pid)/kill" + (force ? "?signal=kill" : "")
        let _: EmptyResponse = try await post(path, body: [:])
    }

    private func get<T: Decodable>(_ path: String) async throws -> T {
        let url = URL(string: baseURL + path)!
        let (data, response) = try await session.data(from: url)
        try validate(response: response, data: data)
        return try decoder.decode(T.self, from: data)
    }

    private func post<T: Decodable>(_ path: String, body: [String: Any]) async throws -> T {
        try await send(path, method: "POST", body: body)
    }

    private func put<T: Decodable>(_ path: String, body: [String: Any]) async throws -> T {
        try await send(path, method: "PUT", body: body)
    }

    private func delete<T: Decodable>(_ path: String) async throws -> T {
        let url = URL(string: baseURL + path)!
        var request = URLRequest(url: url)
        request.httpMethod = "DELETE"
        let (data, response) = try await session.data(for: request)
        try validate(response: response, data: data)
        return try decoder.decode(T.self, from: data)
    }

    private func send<T: Decodable>(_ path: String, method: String, body: [String: Any]) async throws -> T {
        let url = URL(string: baseURL + path)!
        var request = URLRequest(url: url)
        request.httpMethod = method
        request.setValue("application/json", forHTTPHeaderField: "Content-Type")
        request.httpBody = try JSONSerialization.data(withJSONObject: body)
        let (data, response) = try await session.data(for: request)
        try validate(response: response, data: data)
        return try decoder.decode(T.self, from: data)
    }

    private func validate(response: URLResponse, data: Data) throws {
        guard let httpResponse = response as? HTTPURLResponse else {
            throw APIClientError.invalidResponse
        }
        guard (200..<300).contains(httpResponse.statusCode) else {
            let message = String(data: data, encoding: .utf8)?
                .trimmingCharacters(in: .whitespacesAndNewlines) ?? ""
            throw APIClientError.httpStatus(httpResponse.statusCode, message)
        }
    }
}

private struct EmptyResponse: Decodable {}
