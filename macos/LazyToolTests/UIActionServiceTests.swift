import Testing
import Foundation
@testable import LazyToolCore

@Suite("RuleViewModel UI Action Tests")
struct RuleViewModelUIActionTests {
    @Test("startNewRule with description creates user message and rule card")
    func startNewRuleWithDescription() {
        let vm = RuleViewModel(apiClient: APIClient(baseURL: "http://localhost:9999"))
        vm.startNewRule(with: "每天晚上备份笔记")
        #expect(vm.isCreatingNew)
        #expect(vm.chatMessages.count == 2)
        #expect(vm.chatMessages[0].role == .user)
        #expect(vm.chatMessages[1].role == .assistant)
        #expect(vm.chatMessages[1].ruleCard != nil)
    }

    @Test("toggleRule flips isEnabled")
    func toggleRuleFlipsEnabled() {
        let vm = RuleViewModel(apiClient: APIClient(baseURL: "http://localhost:9999"))
        let rule = Rule(
            id: "r1",
            name: "测试规则",
            isEnabled: true,
            triggerSummary: "触发",
            actionSummary: "动作",
            lastTriggered: nil,
            createdAt: Date()
        )
        vm.confirmRule(rule)
        #expect(vm.rules[0].isEnabled)

        vm.toggleRule(id: "r1")
        #expect(!vm.rules[0].isEnabled)

        vm.toggleRule(id: "r1")
        #expect(vm.rules[0].isEnabled)
    }

    @Test("toggleRule ignores unknown id")
    func toggleRuleIgnoresUnknownId() {
        let vm = RuleViewModel(apiClient: APIClient(baseURL: "http://localhost:9999"))
        vm.toggleRule(id: "missing")
        #expect(vm.rules.isEmpty)
    }

    @Test("deleteRule removes rule and clears selection")
    func deleteRuleRemovesRule() {
        let vm = RuleViewModel(apiClient: APIClient(baseURL: "http://localhost:9999"))
        let rule = Rule(
            id: "r1",
            name: "测试规则",
            isEnabled: true,
            triggerSummary: "触发",
            actionSummary: "动作",
            lastTriggered: nil,
            createdAt: Date()
        )
        vm.confirmRule(rule)
        #expect(vm.rules.count == 1)
        #expect(vm.selectedRuleID == "r1")

        vm.deleteRule(id: "r1")
        #expect(vm.rules.isEmpty)
        #expect(vm.selectedRuleID == nil)
    }

    @Test("deleteRule ignores unknown id")
    func deleteRuleIgnoresUnknownId() {
        let vm = RuleViewModel(apiClient: APIClient(baseURL: "http://localhost:9999"))
        let rule = Rule(
            id: "r1",
            name: "测试规则",
            isEnabled: true,
            triggerSummary: "触发",
            actionSummary: "动作",
            lastTriggered: nil,
            createdAt: Date()
        )
        vm.confirmRule(rule)
        vm.deleteRule(id: "missing")
        #expect(vm.rules.count == 1)
    }

    @Test("updateWorkflowID links rule to workflow")
    func updateWorkflowID() {
        let vm = RuleViewModel(apiClient: APIClient(baseURL: "http://localhost:9999"))
        let rule = Rule(
            id: "r1",
            name: "测试规则",
            isEnabled: true,
            triggerSummary: "触发",
            actionSummary: "动作",
            lastTriggered: nil,
            createdAt: Date()
        )
        vm.confirmRule(rule)
        vm.updateWorkflowID(ruleID: "r1", workflowID: "wf-1")
        #expect(vm.rules[0].workflowID == "wf-1")
    }
}

@Suite("WebSocket UIActionEvent Tests")
struct UIActionEventTests {
    @Test("decodes backend ui.action payload")
    func decodesBackendPayload() throws {
        let json = """
        {"action":"ui.navigate_to","target":"settings","params":{"page":"settings"}}
        """
        let event = try JSONDecoder().decode(WebSocketClient.UIActionEvent.self, from: json.data(using: .utf8)!)
        #expect(event.action == "ui.navigate_to")
        #expect(event.target == "settings")
        #expect(event.params?["page"] == "settings")
    }
}
