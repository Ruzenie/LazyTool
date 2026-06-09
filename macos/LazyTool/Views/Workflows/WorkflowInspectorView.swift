import SwiftUI

public struct WorkflowInspectorView: View {
    public let workflow: Workflow?
    public let node: WorkflowNode?
    public let onUpdateWorkflowName: (String) -> Void
    public let onUpdateWorkflowDescription: (String) -> Void
    public let onUpdateNodeTitle: (String) -> Void
    public let onUpdateNodeSummary: (String) -> Void
    public let canDeleteNode: Bool
    public let onDeleteNode: () -> Void
    public let onUpdateConfig: (String, JSONValue) -> Void

    public init(
        workflow: Workflow? = nil,
        node: WorkflowNode?,
        onUpdateWorkflowName: @escaping (String) -> Void = { _ in },
        onUpdateWorkflowDescription: @escaping (String) -> Void = { _ in },
        onUpdateNodeTitle: @escaping (String) -> Void = { _ in },
        onUpdateNodeSummary: @escaping (String) -> Void = { _ in },
        canDeleteNode: Bool = false,
        onDeleteNode: @escaping () -> Void = {},
        onUpdateConfig: @escaping (String, JSONValue) -> Void
    ) {
        self.workflow = workflow
        self.node = node
        self.onUpdateWorkflowName = onUpdateWorkflowName
        self.onUpdateWorkflowDescription = onUpdateWorkflowDescription
        self.onUpdateNodeTitle = onUpdateNodeTitle
        self.onUpdateNodeSummary = onUpdateNodeSummary
        self.canDeleteNode = canDeleteNode
        self.onDeleteNode = onDeleteNode
        self.onUpdateConfig = onUpdateConfig
    }

    public var body: some View {
        VStack(alignment: .leading, spacing: 0) {
            ScrollView {
                VStack(alignment: .leading, spacing: 16) {
                    nodeSection
                }
                .padding(14)
            }
        }
        .frame(width: 280)
        .background(Theme.panelBackground)
        .clipShape(RoundedRectangle(cornerRadius: 14, style: .continuous))
        .overlay {
            RoundedRectangle(cornerRadius: 14, style: .continuous)
                .stroke(Theme.separator.opacity(0.9), lineWidth: Theme.hairline)
        }
    }

    private var workflowSection: some View {
        VStack(alignment: .leading, spacing: 10) {
            Text("工作流")
                .font(.system(size: 14, weight: .semibold))
                .foregroundStyle(Theme.textPrimary)

            if let workflow {
                editableField("名称", value: workflow.name, prompt: "工作流名称", onChange: onUpdateWorkflowName)
                editableField("摘要", value: workflow.description, prompt: "描述这个工作流", onChange: onUpdateWorkflowDescription)
                HStack(spacing: 6) {
                    StatusPill(workflowStatusLabel(workflow.status), color: workflowStatusColor(workflow.status))
                    StatusPill("\(workflow.nodes.count) 节点", color: Theme.textTertiary)
                }
            } else {
                Text("选择工作流后查看基础信息。")
                    .font(.system(size: 12))
                    .foregroundStyle(Theme.textTertiary)
                    .fixedSize(horizontal: false, vertical: true)
            }
        }
    }

    private var nodeSection: some View {
        VStack(alignment: .leading, spacing: 12) {
            Text("节点")
                .font(.system(size: 14, weight: .semibold))
                .foregroundStyle(Theme.textPrimary)

            if let node {
                editableField("标题", value: node.title, prompt: "节点标题", onChange: onUpdateNodeTitle)
                editableField("摘要", value: node.summary, prompt: "节点说明", onChange: onUpdateNodeSummary)

                HStack(spacing: 6) {
                    StatusPill(nodeTypeLabel(node.type), color: Theme.primary)
                    StatusPill(nodeStatusLabel(node.status), color: nodeStatusColor(node.status))
                }

                VStack(alignment: .leading, spacing: 10) {
                    Text("配置")
                        .font(.system(size: 11, weight: .semibold))
                        .foregroundStyle(Theme.textSecondary)
                    fields(for: node)
                }

                Divider()

                Button(role: .destructive) {
                    onDeleteNode()
                } label: {
                    Label("删除节点", systemImage: "trash")
                }
                .buttonStyle(.borderless)
                .controlSize(.small)
                .keyboardShortcut(.delete, modifiers: [])
                .disabled(!canDeleteNode)
                .help(canDeleteNode ? "删除当前节点并重连上下游" : "开始节点不可删除")
            } else {
                Text("选择一个节点后编辑配置。")
                    .font(.system(size: 12))
                    .foregroundStyle(Theme.textTertiary)
                    .fixedSize(horizontal: false, vertical: true)
            }
        }
    }

    @ViewBuilder
    private func fields(for node: WorkflowNode) -> some View {
        if let template = WorkflowNodeCatalog.template(for: node) {
            if template.fields.isEmpty {
                Text("无需配置")
                    .font(.system(size: 12))
                    .foregroundStyle(Theme.textTertiary)
                    .fixedSize(horizontal: false, vertical: true)
            } else {
                ForEach(template.fields) { field in
                    catalogConfigField(field, node: node)
                }
            }
        } else {
            fallbackFields(for: node)
        }
    }

    @ViewBuilder
    private func fallbackFields(for node: WorkflowNode) -> some View {
        switch node.type {
        case .automationAction:
            configTextField("capability", node: node, prompt: "macos.open_app")
            configTextField("target", node: node, prompt: "目标应用或快捷指令")
            configTextField("url", node: node, prompt: "https://example.com")
            configTextField("prompt", node: node, prompt: "开发任务说明")
        case .agentStep:
            configTextField("role", node: node, prompt: "Agent 角色")
            configTextField("goal", node: node, prompt: "目标")
            configTextField("output", node: node, prompt: "期望输出")
        case .searchStep:
            configTextField("query", node: node, prompt: "搜索词")
            configTextField("scope", node: node, prompt: "local 或 network")
        case .humanConfirm:
            configTextField("message", node: node, prompt: "确认文案")
        case .conditionIf:
            configTextField("expression", node: node, prompt: "判断条件")
        case .triggerManual, .outputNotify:
            configTextField("note", node: node, prompt: "说明")
        }
    }

    @ViewBuilder
    private func catalogConfigField(_ field: WorkflowConfigField, node: WorkflowNode) -> some View {
        let binding = Binding(
            get: { workflowJSONDisplayString(node.config[field.key]) },
            set: { onUpdateConfig(field.key, .string($0)) }
        )
        VStack(alignment: .leading, spacing: 5) {
            HStack(spacing: 3) {
                Text(field.label)
                    .font(.system(size: 10, weight: .semibold))
                    .foregroundStyle(Theme.textTertiary)
                if field.required {
                    Text("*")
                        .font(.system(size: 10, weight: .semibold))
                        .foregroundStyle(Theme.warning)
                }
            }

            switch field.kind {
            case .picker:
                Picker(field.label, selection: binding) {
                    ForEach(field.options) { option in
                        Text(option.label).tag(option.value)
                    }
                }
                .labelsHidden()
                .pickerStyle(.menu)
                .controlSize(.small)
                .frame(maxWidth: .infinity, alignment: .leading)
            case .multiline:
                TextEditor(text: binding)
                    .font(.system(size: 12))
                    .scrollContentBackground(.hidden)
                    .frame(minHeight: 74)
                    .padding(5)
                    .background(Theme.workspace.opacity(0.7))
                    .clipShape(RoundedRectangle(cornerRadius: 6, style: .continuous))
                    .overlay {
                        RoundedRectangle(cornerRadius: 6, style: .continuous)
                            .stroke(Theme.separator.opacity(0.8), lineWidth: Theme.hairline)
                    }
            case .number, .text:
                TextField(field.prompt, text: binding)
                    .textFieldStyle(.roundedBorder)
                    .font(.system(size: 12))
            }
        }
    }

    private func configTextField(_ key: String, node: WorkflowNode, prompt: String) -> some View {
        let binding = Binding(
            get: { workflowJSONDisplayString(node.config[key]) },
            set: { onUpdateConfig(key, .string($0)) }
        )
        return VStack(alignment: .leading, spacing: 5) {
            Text(key)
                .font(.system(size: 10, weight: .semibold))
                .foregroundStyle(Theme.textTertiary)
            TextField(prompt, text: binding)
                .textFieldStyle(.roundedBorder)
                .font(.system(size: 12))
        }
    }

    private func editableField(_ label: String, value: String, prompt: String, onChange: @escaping (String) -> Void) -> some View {
        let binding = Binding(
            get: { value },
            set: onChange
        )
        return VStack(alignment: .leading, spacing: 5) {
            Text(label)
                .font(.system(size: 10, weight: .semibold))
                .foregroundStyle(Theme.textTertiary)
            TextField(prompt, text: binding)
                .textFieldStyle(.roundedBorder)
                .font(.system(size: 12))
        }
    }

    private func readOnlyField(_ label: String, value: String) -> some View {
        VStack(alignment: .leading, spacing: 5) {
            Text(label)
                .font(.system(size: 10, weight: .semibold))
                .foregroundStyle(Theme.textTertiary)
            Text(value)
                .font(.system(size: 12))
                .foregroundStyle(Theme.textPrimary)
                .fixedSize(horizontal: false, vertical: true)
        }
        .frame(maxWidth: .infinity, alignment: .leading)
    }

    private func workflowStatusLabel(_ status: WorkflowStatus) -> String {
        switch status {
        case .draft: return "草案"
        case .enabled: return "启用"
        case .disabled: return "停用"
        }
    }

    private func workflowStatusColor(_ status: WorkflowStatus) -> Color {
        switch status {
        case .draft: return Theme.warning
        case .enabled: return Theme.success
        case .disabled: return Theme.textTertiary
        }
    }

    private func nodeTypeLabel(_ type: WorkflowNodeType) -> String {
        switch type {
        case .triggerManual: return "手动触发"
        case .conditionIf: return "条件"
        case .automationAction: return "自动化"
        case .agentStep: return "Agent"
        case .searchStep: return "搜索"
        case .humanConfirm: return "确认"
        case .outputNotify: return "通知"
        }
    }

    private func nodeStatusLabel(_ status: WorkflowNodeStatus) -> String {
        switch status {
        case .ready: return "可运行"
        case .needsConfig: return "待配置"
        case .unsupported: return "暂不执行"
        }
    }

    private func nodeStatusColor(_ status: WorkflowNodeStatus) -> Color {
        switch status {
        case .ready: return Theme.success
        case .needsConfig: return Theme.warning
        case .unsupported: return Theme.textTertiary
        }
    }
}

private func workflowJSONDisplayString(_ value: JSONValue?) -> String {
    switch value {
    case let .string(text):
        return text
    case let .number(number):
        if number.rounded() == number {
            return String(Int(number))
        }
        return String(number)
    case let .bool(flag):
        return flag ? "true" : "false"
    case .object, .array, .null, .none:
        return ""
    }
}
