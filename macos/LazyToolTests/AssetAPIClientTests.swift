import Foundation
import Testing
@testable import LazyToolCore

@Suite("Asset API Client")
struct AssetAPIClientTests {
    @Test("APIClient lists assets with filters")
    func apiClientListsAssetsWithFilters() async throws {
        let recorder = AssetMockURLProtocol.Recorder()
        recorder.responses["/api/assets"] = """
        {"assets":[{"id":"asset-1","source_id":"source-1","kind":"image","title":"hero.png","original_path":"/tmp/hero.png","managed_path":"/tmp/hero.png","uri":"file:///tmp/hero.png","mime_type":"image/png","extension":"png","size":12,"content_hash":"hash","modified_at":"2026-06-11T08:00:00Z","created_at":"2026-06-11T08:00:00Z","origin_type":"folder","origin_ref_id":"source-1:hero.png","status":"available","updated_at":"2026-06-11T08:00:00Z","source_title":"Design","tags":[]}],"total":1,"limit":20,"offset":0}
        """.data(using: .utf8)!
        let client = APIClient(baseURL: "http://lazy-tool.test", session: assetMockSession(recorder: recorder))

        let response = try await client.fetchAssets(filters: AssetFilters(kind: .image, status: .available, limit: 20))

        #expect(response.total == 1)
        #expect(response.assets.first?.id == "asset-1")
        #expect(recorder.lastQueryItems?["kind"] == "image")
        #expect(recorder.lastQueryItems?["status"] == "available")
        #expect(recorder.lastQueryItems?["limit"] == "20")
    }

    @Test("APIClient tolerates empty asset arrays")
    func apiClientToleratesEmptyAssetArrays() async throws {
        let recorder = AssetMockURLProtocol.Recorder()
        recorder.responses["/api/assets"] = """
        {"assets":null,"total":0,"limit":50,"offset":0}
        """.data(using: .utf8)!
        let client = APIClient(baseURL: "http://lazy-tool.test", session: assetMockSession(recorder: recorder))

        let response = try await client.fetchAssets()

        #expect(response.assets.isEmpty)
        #expect(response.total == 0)
    }

    @Test("APIClient creates asset operation plan")
    func apiClientCreatesAssetOperationPlan() async throws {
        let recorder = AssetMockURLProtocol.Recorder()
        recorder.responses["/api/assets/operation-plans"] = """
        {"id":"plan-1","type":"delete","status":"draft","risk":"high","summary":"delete operation plan for 1 assets","items":[],"created_at":"2026-06-11T08:00:00Z","updated_at":"2026-06-11T08:00:00Z"}
        """.data(using: .utf8)!
        let client = APIClient(baseURL: "http://lazy-tool.test", session: assetMockSession(recorder: recorder))

        let plan = try await client.createAssetOperationPlan(AssetOperationPlanRequest(
            createdBy: "user",
            items: [AssetOperationPlanRequestItem(assetID: "asset-1", operationType: .delete)]
        ))

        #expect(plan.id == "plan-1")
        let body = try #require(recorder.requests["/api/assets/operation-plans"])
        #expect(body["created_by"] as? String == "user")
        let items = try #require(body["items"] as? [[String: Any]])
        #expect(items.first?["operation_type"] as? String == "delete")
    }
}

private func assetMockSession(recorder: AssetMockURLProtocol.Recorder) -> URLSession {
    AssetMockURLProtocol.register(recorder)
    let configuration = URLSessionConfiguration.ephemeral
    configuration.protocolClasses = [AssetMockURLProtocol.self]
    configuration.httpAdditionalHeaders = ["X-Test-Recorder": recorder.id]
    return URLSession(configuration: configuration)
}

private final class AssetMockURLProtocol: URLProtocol {
    final class Recorder: @unchecked Sendable {
        let id = UUID().uuidString
        var responses: [String: Data] = [:]
        var requests: [String: [String: Any]] = [:]
        var lastQueryItems: [String: String]?
    }

    private static var recorders: [String: Recorder] = [:]
    private static let lock = NSLock()

    override class func canInit(with request: URLRequest) -> Bool { true }
    override class func canonicalRequest(for request: URLRequest) -> URLRequest { request }

    override func startLoading() {
        guard let url = request.url,
              let recorderID = request.value(forHTTPHeaderField: "X-Test-Recorder"),
              let recorder = Self.recorder(id: recorderID) else {
            client?.urlProtocol(self, didFailWithError: APIClientError.invalidResponse)
            return
        }
        let path = url.path
        if let components = URLComponents(url: url, resolvingAgainstBaseURL: false) {
            recorder.lastQueryItems = Dictionary(uniqueKeysWithValues: (components.queryItems ?? []).map { ($0.name, $0.value ?? "") })
        }
        if let body = request.httpBody,
           let json = try? JSONSerialization.jsonObject(with: body) as? [String: Any] {
            recorder.requests[path] = json
        }
        let data = recorder.responses[path] ?? Data()
        let response = HTTPURLResponse(url: url, statusCode: 200, httpVersion: nil, headerFields: ["Content-Type": "application/json"])!
        client?.urlProtocol(self, didReceive: response, cacheStoragePolicy: .notAllowed)
        client?.urlProtocol(self, didLoad: data)
        client?.urlProtocolDidFinishLoading(self)
    }

    override func stopLoading() {}

    static func register(_ recorder: Recorder) {
        lock.lock()
        recorders[recorder.id] = recorder
        lock.unlock()
    }

    private static func recorder(id: String) -> Recorder? {
        lock.lock()
        defer { lock.unlock() }
        return recorders[id]
    }
}
