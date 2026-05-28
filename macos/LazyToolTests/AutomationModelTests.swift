import Foundation
import Testing
@testable import LazyToolCore

@Test func automationPreviewDecodesSnakeCase() throws {
    let json = """
    {
      "id": "preview-1",
      "action": "browser.open_url",
      "target": "Google Chrome",
      "device_id": "local-mac",
      "risk": "low",
      "permissions": ["automation", "network"],
      "summary": "open url",
      "parameters": {"url": "https://example.com"},
      "requires_confirmation": true,
      "allow_whitelist": true,
      "whitelisted": false,
      "created_at": "2026-05-28T10:00:00Z",
      "expires_at": "2026-05-28T10:10:00Z"
    }
    """.data(using: .utf8)!
    let preview = try JSONDecoder.lazyTool.decode(AutomationPreview.self, from: json)
    #expect(preview.id == "preview-1")
    #expect(preview.deviceID == "local-mac")
    #expect(preview.requiresConfirmation == true)
    #expect(preview.parameters["url"] == "https://example.com")
}

@Test func automationReceiptDecodes() throws {
    let json = """
    {
      "id": "automation-1",
      "preview_id": "preview-1",
      "status": "success",
      "action": "browser.open_url",
      "target": "Google Chrome",
      "device_id": "local-mac",
      "summary": "opened",
      "duration_ms": 42,
      "risk": "low",
      "created_at": "2026-05-28T10:00:00Z"
    }
    """.data(using: .utf8)!
    let receipt = try JSONDecoder.lazyTool.decode(AutomationReceipt.self, from: json)
    #expect(receipt.previewID == "preview-1")
    #expect(receipt.status == "success")
}
