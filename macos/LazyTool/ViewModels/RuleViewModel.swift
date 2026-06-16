import Foundation

@Observable
public final class RuleViewModel {
    public var rules: [Rule] = []
    public var selectedRuleID: String?
    public var chatMessages: [ChatMessage] = []
    public var inputText = ""
    public var isCreatingNew = false
    private let apiClient: APIClient

    public init(apiClient: APIClient) {
        self.apiClient = apiClient
    }

    public var selectedRule: Rule? {
        rules.first { $0.id == selectedRuleID }
    }

    /// Called when a rule card is confirmed. The owner (e.g. MainWindowView) can
    /// wire this to create a workflow or execute the rule's action.
    public var onRuleConfirmed: ((Rule) -> Void)?

    public func startNewRule() {
        startNewRule(with: "")
    }

    public func cancelRuleCreation() {
        isCreatingNew = false
        inputText = ""
    }

    public func startNewRule(with description: String) {
        isCreatingNew = true
        selectedRuleID = nil
        let prompt = description.trimmingCharacters(in: .whitespacesAndNewlines)
        if prompt.isEmpty {
            chatMessages = [
                ChatMessage(role: .assistant, content: "你好！告诉我你想自动化什么任务，我来帮你创建规则。\n\n比如：\u{201C}Xcode 运行超过 30 分钟就帮我跑测试\u{201D}")
            ]
        } else {
            chatMessages = [
                ChatMessage(role: .user, content: prompt),
                ChatMessage(role: .assistant, content: "好的，我理解了。我为你生成了以下规则：", ruleCard: Rule(
                    id: UUID().uuidString,
                    name: "自动化规则",
                    isEnabled: true,
                    triggerSummary: prompt,
                    actionSummary: "执行相关任务",
                    lastTriggered: nil,
                    createdAt: Date()
                ))
            ]
        }
    }

    public func sendMessage() {
        guard !inputText.trimmingCharacters(in: .whitespaces).isEmpty else { return }
        let text = inputText
        inputText = ""
        chatMessages.append(ChatMessage(role: .user, content: text))

        Task {
            try await Task.sleep(for: .milliseconds(800))
            let response = ChatMessage(
                role: .assistant,
                content: "好的，我理解了。我为你生成了以下规则：",
                ruleCard: Rule(id: UUID().uuidString, name: "自动化规则", isEnabled: true, triggerSummary: text, actionSummary: "执行相关任务", lastTriggered: nil, createdAt: Date())
            )
            await MainActor.run { chatMessages.append(response) }
        }
    }

    public func confirmRule(_ rule: Rule) {
        rules.append(rule)
        isCreatingNew = false
        selectedRuleID = rule.id
        onRuleConfirmed?(rule)
    }

    public func toggleRule(id: String) {
        guard let index = rules.firstIndex(where: { $0.id == id }) else { return }
        rules[index].isEnabled.toggle()
    }

    public func deleteRule(id: String) {
        rules.removeAll { $0.id == id }
        if selectedRuleID == id {
            selectedRuleID = nil
        }
    }

    public func updateWorkflowID(ruleID: String, workflowID: String) {
        guard let index = rules.firstIndex(where: { $0.id == ruleID }) else { return }
        rules[index].workflowID = workflowID
    }
}
