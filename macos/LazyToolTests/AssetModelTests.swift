import Foundation
import Testing
@testable import LazyToolCore

@Suite("Asset Models")
struct AssetModelTests {
    @Test("asset detail decodes backend shape")
    func assetDetailDecodesBackendShape() throws {
        let json = """
        {
          "asset": {
            "id": "asset-1",
            "source_id": "source-1",
            "kind": "image",
            "title": "hero.png",
            "original_path": "/tmp/assets/hero.png",
            "managed_path": "/tmp/assets/hero.png",
            "uri": "file:///tmp/assets/hero.png",
            "mime_type": "image/png",
            "extension": "png",
            "size": 1234,
            "content_hash": "hash",
            "modified_at": "2026-06-11T08:00:00Z",
            "created_at": "2026-06-11T08:00:00Z",
            "origin_type": "folder",
            "origin_ref_id": "source-1:hero.png",
            "status": "available",
            "updated_at": "2026-06-11T08:00:00Z"
          },
          "source": {
            "id": "source-1",
            "type": "watched_folder",
            "title": "Design",
            "path": "/tmp/assets",
            "enabled": true,
            "status": "idle",
            "error": "",
            "created_at": "2026-06-11T08:00:00Z",
            "updated_at": "2026-06-11T08:00:00Z"
          },
          "metadata": {"width":"1200"},
          "tags": [{"id":"tag-hero","name":"hero","color":"","created_at":"2026-06-11T08:00:00Z","updated_at":"2026-06-11T08:00:00Z"}],
          "collections": [],
          "versions": [],
          "audit": []
        }
        """.data(using: .utf8)!

        let detail = try JSONDecoder.lazyTool.decode(AssetDetail.self, from: json)

        #expect(detail.asset.id == "asset-1")
        #expect(detail.asset.kind == .image)
        #expect(detail.source.type == .watchedFolder)
        #expect(detail.tags.map(\.name) == ["hero"])
        #expect(detail.metadata["width"] == "1200")
    }

    @Test("asset audit decodes omitted empty fields")
    func assetAuditDecodesOmittedEmptyFields() throws {
        let json = """
        {
          "id": "audit-1",
          "asset_id": "asset-1",
          "plan_id": "plan-1",
          "type": "rename",
          "message": "rename completed",
          "actor": "user",
          "executed_at": "2026-06-11T08:00:00Z",
          "status": "completed",
          "created_at": "2026-06-11T08:00:00Z"
        }
        """.data(using: .utf8)!

        let entry = try JSONDecoder.lazyTool.decode(AssetAuditEntry.self, from: json)

        #expect(entry.id == "audit-1")
        #expect(entry.beforePath == "")
        #expect(entry.afterPath == "")
        #expect(entry.beforeHash == "")
        #expect(entry.error == "")
        #expect(entry.undo == "")
    }

    @Test("operation plan request builds delete body")
    func operationPlanRequestBuildsDeleteBody() {
        let request = AssetOperationPlanRequest(
            createdBy: "user",
            items: [AssetOperationPlanRequestItem(assetID: "asset-1", operationType: .delete)]
        )

        let body = request.body

        #expect(body["created_by"] as? String == "user")
        let items = body["items"] as? [[String: Any]]
        #expect(items?.first?["asset_id"] as? String == "asset-1")
        #expect(items?.first?["operation_type"] as? String == "delete")
        #expect(items?.first?["target_path"] == nil)
    }
}
