import Foundation
import Testing
@testable import LazyToolCore

@Suite("AssetViewModel Tests")
struct AssetViewModelTests {
    @MainActor
    @Test("loadAssets selects the first returned asset and loadSources stores sources")
    func loadAssetsSelectsFirstAndLoadSourcesStoresSources() async throws {
        let recorder = AssetViewModelMockURLProtocol.Recorder()
        recorder.responses["/api/assets"] = assetListJSON()
        recorder.responses["/api/asset-sources"] = assetSourcesJSON()
        let vm = AssetViewModel(apiClient: APIClient(baseURL: "http://lazy-tool.test", session: assetViewModelMockSession(recorder: recorder)))

        await vm.loadAssets()
        await vm.loadSources()

        #expect(vm.assets.map(\.id) == ["asset-report", "asset-poster"])
        #expect(vm.selectedAssetID == "asset-report")
        #expect(vm.selectedAsset?.title == "Report.pdf")
        #expect(vm.sources.map(\.title) == ["Documents", "Design"])
        #expect(vm.errorMessage == nil)
    }

    @MainActor
    @Test("filteredAssets applies local query, kind, source, and status filters")
    func filteredAssetsAppliesLocalFilters() throws {
        let vm = AssetViewModel(apiClient: APIClient(baseURL: "http://localhost:9999"))
        vm.assets = try JSONDecoder.lazyTool.decode(AssetListResponse.self, from: assetListJSON()).assets

        vm.filters = AssetFilters(query: "report", kind: .document, sourceID: "source-docs", status: .available)

        #expect(vm.filteredAssets.map(\.id) == ["asset-report"])
    }

    @MainActor
    @Test("operation planning uses selected assets and pending plan can be confirmed and executed")
    func operationPlanningConfirmingAndExecutingUsesPendingPlan() async throws {
        let recorder = AssetViewModelMockURLProtocol.Recorder()
        recorder.responses["/api/assets/operation-plans"] = assetOperationPlanJSON(id: "plan-1", status: "draft")
        recorder.responses["/api/assets/operation-plans/plan-1/confirm"] = assetOperationPlanJSON(id: "plan-1", status: "confirmed")
        recorder.responses["/api/assets/operation-plans/plan-1/execute"] = assetOperationPlanJSON(id: "plan-1", status: "completed")
        let vm = AssetViewModel(apiClient: APIClient(baseURL: "http://lazy-tool.test", session: assetViewModelMockSession(recorder: recorder)))
        vm.assets = try JSONDecoder.lazyTool.decode(AssetListResponse.self, from: assetListJSON()).assets
        vm.selectedAssetID = "asset-report"

        await vm.createOperationPlan(type: .rename, targetPath: "/tmp/archive/Report-final.pdf")

        #expect(vm.pendingPlan?.id == "plan-1")
        #expect(vm.pendingPlan?.status == .draft)
        let request = try #require(recorder.requests["/api/assets/operation-plans"])
        let items = try #require(request["items"] as? [[String: Any]])
        #expect(items.first?["asset_id"] as? String == "asset-report")
        #expect(items.first?["operation_type"] as? String == "rename")
        #expect(items.first?["target_path"] as? String == "/tmp/archive/Report-final.pdf")

        await vm.confirmPendingPlan()

        #expect(vm.pendingPlan?.status == .confirmed)

        await vm.executePendingPlan()

        #expect(vm.pendingPlan?.status == .completed)
        #expect(vm.errorMessage == nil)
    }
}

private func assetViewModelMockSession(recorder: AssetViewModelMockURLProtocol.Recorder) -> URLSession {
    AssetViewModelMockURLProtocol.register(recorder)
    let configuration = URLSessionConfiguration.ephemeral
    configuration.protocolClasses = [AssetViewModelMockURLProtocol.self]
    configuration.httpAdditionalHeaders = ["X-Asset-ViewModel-Test-Recorder": recorder.id]
    return URLSession(configuration: configuration)
}

private final class AssetViewModelMockURLProtocol: URLProtocol {
    final class Recorder: @unchecked Sendable {
        let id = UUID().uuidString
        var responses: [String: Data] = [:]
        var requests: [String: [String: Any]] = [:]
        var requestedPaths: [String] = []
    }

    private static var recorders: [String: Recorder] = [:]
    private static let lock = NSLock()

    override class func canInit(with request: URLRequest) -> Bool { true }
    override class func canonicalRequest(for request: URLRequest) -> URLRequest { request }

    override func startLoading() {
        guard let url = request.url,
              let recorderID = request.value(forHTTPHeaderField: "X-Asset-ViewModel-Test-Recorder"),
              let recorder = Self.recorder(id: recorderID) else {
            client?.urlProtocol(self, didFailWithError: APIClientError.invalidResponse)
            return
        }
        let percentEncodedPath = URLComponents(url: url, resolvingAgainstBaseURL: false)?.percentEncodedPath ?? url.path
        recorder.requestedPaths.append(percentEncodedPath)
        if let body = request.httpBody,
           let json = try? JSONSerialization.jsonObject(with: body) as? [String: Any] {
            recorder.requests[url.path] = json
            recorder.requests[percentEncodedPath] = json
        }
        let data = recorder.responses[percentEncodedPath] ?? recorder.responses[url.path] ?? Data()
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

private func assetListJSON() -> Data {
    """
    {
      "assets": [
        {
          "id": "asset-report",
          "source_id": "source-docs",
          "kind": "document",
          "title": "Report.pdf",
          "original_path": "/Users/test/Documents/Report.pdf",
          "managed_path": "/Users/test/Documents/Report.pdf",
          "uri": "file:///Users/test/Documents/Report.pdf",
          "mime_type": "application/pdf",
          "extension": "pdf",
          "size": 2048,
          "content_hash": "hash-report",
          "modified_at": "2026-06-11T08:00:00Z",
          "created_at": "2026-06-11T08:00:00Z",
          "origin_type": "folder",
          "origin_ref_id": "source-docs:Report.pdf",
          "status": "available",
          "updated_at": "2026-06-11T08:00:00Z",
          "source_title": "Documents",
          "tags": [{"id":"tag-work","name":"work","color":"","created_at":"2026-06-11T08:00:00Z","updated_at":"2026-06-11T08:00:00Z"}]
        },
        {
          "id": "asset-poster",
          "source_id": "source-design",
          "kind": "image",
          "title": "Poster.png",
          "original_path": "/Users/test/Design/Poster.png",
          "managed_path": "/Users/test/Design/Poster.png",
          "uri": "file:///Users/test/Design/Poster.png",
          "mime_type": "image/png",
          "extension": "png",
          "size": 4096,
          "content_hash": "hash-poster",
          "modified_at": "2026-06-11T09:00:00Z",
          "created_at": "2026-06-11T09:00:00Z",
          "origin_type": "media",
          "origin_ref_id": "media-task-1",
          "status": "available",
          "updated_at": "2026-06-11T09:00:00Z",
          "source_title": "Design",
          "tags": []
        }
      ],
      "total": 2,
      "limit": 50,
      "offset": 0
    }
    """.data(using: .utf8)!
}

private func assetSourcesJSON() -> Data {
    """
    [
      {
        "id": "source-docs",
        "type": "watched_folder",
        "title": "Documents",
        "path": "/Users/test/Documents",
        "enabled": true,
        "status": "idle",
        "error": "",
        "created_at": "2026-06-11T08:00:00Z",
        "updated_at": "2026-06-11T08:00:00Z"
      },
      {
        "id": "source-design",
        "type": "lazytool_generated",
        "title": "Design",
        "path": "/Users/test/Design",
        "enabled": true,
        "status": "idle",
        "error": "",
        "created_at": "2026-06-11T08:00:00Z",
        "updated_at": "2026-06-11T08:00:00Z"
      }
    ]
    """.data(using: .utf8)!
}

private func assetOperationPlanJSON(id: String, status: String) -> Data {
    """
    {
      "id": "\(id)",
      "type": "rename",
      "status": "\(status)",
      "risk": "low",
      "summary": "rename operation plan for 1 asset",
      "items": [{
        "asset_id": "asset-report",
        "operation_type": "rename",
        "from": "/Users/test/Documents/Report.pdf",
        "to": "/tmp/archive/Report-final.pdf",
        "action": "rename",
        "reversible": true
      }],
      "created_by": "user",
      "created_at": "2026-06-11T08:00:00Z",
      "updated_at": "2026-06-11T08:00:00Z"
    }
    """.data(using: .utf8)!
}
