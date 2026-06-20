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

@Test func automationPreviewDefaultsMissingParameters() throws {
    let json = """
    {
      "id": "preview-2",
      "action": "browser.open_url",
      "target": "Google Chrome",
      "device_id": "local-mac",
      "risk": "low",
      "permissions": ["automation"],
      "summary": "open url",
      "requires_confirmation": true,
      "allow_whitelist": false,
      "whitelisted": false,
      "created_at": "2026-05-28T10:00:00Z",
      "expires_at": "2026-05-28T10:10:00Z"
    }
    """.data(using: .utf8)!
    let preview = try JSONDecoder.lazyTool.decode(AutomationPreview.self, from: json)
    #expect(preview.parameters.isEmpty)
}

@Test func automationPreviewBuildsFromV2ActionPayload() throws {
    let now = Date(timeIntervalSince1970: 1_801_288_800)
    let preview = try #require(AutomationPreview(actionPayload: [
        "preview_id": "preview-action-1",
        "capability": "macos.open_app",
        "target": "飞书",
        "device_id": "local-mac",
        "risk": "low",
        "summary": "将打开或切换到 飞书",
        "requires_confirmation": "true",
        "allow_whitelist": "true",
        "whitelisted": "false"
    ], now: now))

    #expect(preview.id == "preview-action-1")
    #expect(preview.action == "macos.open_app")
    #expect(preview.target == "飞书")
    #expect(preview.requiresConfirmation)
    #expect(preview.allowWhitelist)
    #expect(preview.createdAt == now)
    #expect(preview.expiresAt > now)
}

@Test func processKillActionConvertsToAutomationRequest() throws {
    let action = AppAgentAction(
        type: "confirm_kill_process",
        payload: [
            "pid": "123",
            "force": "true",
            "name": "PreviewApp",
            "device_id": "local-mac"
        ]
    )

    let automation = try #require(action.processKillAutomationRequest)

    #expect(automation.type == "automation_request")
    #expect(automation.target == "123")
    #expect(automation.payload["capability"] == "process.kill")
    #expect(automation.payload["target"] == "123")
    #expect(automation.payload["pid"] == "123")
    #expect(automation.payload["force"] == "true")
    #expect(automation.payload["name"] == "PreviewApp")
    #expect(automation.payload["device_id"] == "local-mac")
}

@Test func automationReceiptDecodesError() throws {
    let json = """
    {
      "id": "automation-2",
      "preview_id": "preview-2",
      "status": "failed",
      "action": "browser.open_url",
      "target": "Google Chrome",
      "device_id": "local-mac",
      "summary": "failed",
      "duration_ms": 12,
      "risk": "low",
      "error": "boom",
      "created_at": "2026-05-28T10:00:00Z"
    }
    """.data(using: .utf8)!
    let receipt = try JSONDecoder.lazyTool.decode(AutomationReceipt.self, from: json)
    #expect(receipt.error == "boom")
}

@Test func automationReceiptErrorResponseExposesReceipt() throws {
    let json = """
    {
      "receipt": {
        "id": "automation-3",
        "preview_id": "preview-3",
        "status": "failed",
        "action": "browser.open_url",
        "target": "Google Chrome",
        "device_id": "local-mac",
        "summary": "failed",
        "duration_ms": 7,
        "risk": "low",
        "error": "script failed",
        "created_at": "2026-05-28T10:00:00Z"
      },
      "error": "boom"
    }
    """.data(using: .utf8)!
    let error = try #require(APIClient.decodeAutomationReceiptError(from: json, statusCode: 500))
    guard case let .automationReceipt(receipt, message) = error else {
        Issue.record("Expected automation receipt error")
        return
    }
    #expect(receipt.id == "automation-3")
    #expect(receipt.error == "script failed")
    #expect(message == "boom")
}

@Test func automationPermissionDecodesReason() throws {
    let json = """
    {
      "name": "automation",
      "granted": false,
      "reason": "disabled"
    }
    """.data(using: .utf8)!
    let permission = try JSONDecoder.lazyTool.decode(AutomationPermissionStatus.self, from: json)
    #expect(permission.id == "automation")
    #expect(permission.reason == "disabled")
}

@Test func taskRecordDecodesBackendListShape() throws {
    let json = """
    {
      "id": "manual-1",
      "name": "manual-1",
      "source": "manual",
      "status": "success",
      "output": "ok",
      "createdAt": "2026-05-28T10:00:00Z",
      "completedAt": "2026-05-28T10:00:00Z"
    }
    """.data(using: .utf8)!
    let task = try JSONDecoder.lazyTool.decode(TaskRecord.self, from: json)
    #expect(task.id == "manual-1")
    #expect(task.source == .manual)
    #expect(task.status == .success)
    #expect(task.output == "ok")
}

@Test func taskRecordDecodesExecutorResultShape() throws {
    let json = """
    {
      "TaskID": "task-1",
      "Output": "done",
      "Status": "failed"
    }
    """.data(using: .utf8)!
    let task = try JSONDecoder.lazyTool.decode(TaskRecord.self, from: json)
    #expect(task.id == "task-1")
    #expect(task.name == "task-1")
    #expect(task.source == .rule)
    #expect(task.status == .failed)
    #expect(task.output == "done")
}

@Test func automationAuditDecodesParams() throws {
    let json = """
    {
      "id": "audit-1",
      "preview_id": "preview-1",
      "action": "browser.open_url",
      "target": "Google Chrome",
      "device_id": "local-mac",
      "risk": "low",
      "status": "success",
      "summary": "opened",
      "params": {"url": "https://example.com"},
      "created_at": "2026-05-28T10:00:00Z"
    }
    """.data(using: .utf8)!
    let entry = try JSONDecoder.lazyTool.decode(AutomationAuditEntry.self, from: json)
    #expect(entry.params["url"] == "https://example.com")
}

@Test func automationAuditDefaultsMissingParams() throws {
    let json = """
    {
      "id": "audit-2",
      "preview_id": "preview-2",
      "action": "browser.open_url",
      "target": "Google Chrome",
      "device_id": "local-mac",
      "risk": "low",
      "status": "success",
      "summary": "opened",
      "created_at": "2026-05-28T10:00:00Z"
    }
    """.data(using: .utf8)!
    let entry = try JSONDecoder.lazyTool.decode(AutomationAuditEntry.self, from: json)
    #expect(entry.params.isEmpty)
}
