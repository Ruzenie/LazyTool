import SwiftUI
import UniformTypeIdentifiers

public struct WorkflowInspectorView: View {
    public let workflow: Workflow?
    public let node: WorkflowNode?
    public let llmProviders: [LLMProviderInfo]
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
        llmProviders: [LLMProviderInfo] = [],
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
        self.llmProviders = llmProviders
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

                portSection("输入", ports: node.inputPorts)
                portSection("输出", ports: node.outputPorts)

                VStack(alignment: .leading, spacing: 8) {
                    Text("失败重试")
                        .font(.system(size: 11, weight: .semibold))
                        .foregroundStyle(Theme.textSecondary)
                    HStack(spacing: 8) {
                        numberConfigField("最多重试次数", key: "retry_max", node: node, prompt: "0")
                        numberConfigField("重试间隔(秒)", key: "retry_delay_seconds", node: node, prompt: "0")
                    }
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
    private func portSection(_ title: String, ports: [WorkflowPort]) -> some View {
        if !ports.isEmpty {
            VStack(alignment: .leading, spacing: 8) {
                Text(title)
                    .font(.system(size: 11, weight: .semibold))
                    .foregroundStyle(Theme.textSecondary)

                ForEach(ports) { port in
                    HStack(spacing: 7) {
                        Text(port.name.isEmpty ? port.id : port.name)
                            .font(.system(size: 11, weight: .semibold))
                            .foregroundStyle(Theme.textPrimary)
                            .lineLimit(1)
                        Spacer(minLength: 0)
                        StatusPill(port.type.rawValue, color: Theme.textTertiary)
                        if port.required {
                            StatusPill("必填", color: Theme.warning)
                        }
                    }
                    .padding(8)
                    .background(Theme.workspace.opacity(0.58))
                    .clipShape(RoundedRectangle(cornerRadius: 7, style: .continuous))
                }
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
        case .httpRequest:
            configTextField("method", node: node, prompt: "GET")
            configTextField("url", node: node, prompt: "https://api.example.com")
            configTextField("body", node: node, prompt: "请求体")
        case .switchMulti, .dataSet:
            EmptyView()
        case .delay:
            configTextField("seconds", node: node, prompt: "5")
        case .llmChat:
            configTextField("provider", node: node, prompt: "模型服务")
            configTextField("model", node: node, prompt: "模型")
            configTextField("prompt", node: node, prompt: "提示词")
        case .workflowCall:
            configTextField("workflow_id", node: node, prompt: "workflow-...")
        case .forEach:
            configTextField("items", node: node, prompt: "[\"a\",\"b\"]")
        }
    }

    private var isLLMConfigurableNode: (WorkflowNode) -> Bool {
        { node in
            if node.type == .llmChat { return true }
            if node.type == .searchStep {
                let capability = workflowJSONDisplayString(node.config["capability"])
                return capability == "search.web"
            }
            return false
        }
    }

    @ViewBuilder
    private func catalogConfigField(_ field: WorkflowConfigField, node: WorkflowNode) -> some View {
        if isLLMConfigurableNode(node), field.key == "provider" {
            llmProviderField(field, node: node)
        } else if isLLMConfigurableNode(node), field.key == "model" {
            llmModelField(field, node: node)
        } else if node.type == .forEach, field.key == "parallel" || field.key == "continue_on_error" {
            boolConfigField(field.label, key: field.key, node: node)
        } else {
            standardConfigField(field, node: node)
        }
    }

    @ViewBuilder
    private func standardConfigField(_ field: WorkflowConfigField, node: WorkflowNode) -> some View {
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
                LTDropdown(
                    field.label,
                    selection: binding,
                    options: field.options.map { LTDropdownOption($0.value, title: $0.label) },
                    width: 190
                )
            case .multiline:
                LTTextArea(field.prompt, text: binding, height: 74)
            case .number, .text:
                LTTextInput(field.prompt, text: binding)
            case .keyValue:
                KeyValueEditor(value: node.config[field.key]) { object in
                    onUpdateConfig(field.key, .object(object))
                }
                .id(node.id + "." + field.key)
            case .images:
                imageAttachmentsField(field, node: node)
            }
        }
    }

    // Dynamic provider picker for LLM nodes. Falls back to a free-text field when
    // no providers are configured yet so the node is still editable offline.
    @ViewBuilder
    private func llmProviderField(_ field: WorkflowConfigField, node: WorkflowNode) -> some View {
        let current = workflowJSONDisplayString(node.config[field.key])
        VStack(alignment: .leading, spacing: 5) {
            configFieldLabel(field)
            if llmProviders.isEmpty {
                LTTextInput(field.prompt, text: providerBinding(field, node: node))
            } else {
                LTDropdown(
                    field.label,
                    selection: providerBinding(field, node: node),
                    options: providerOptions(current: current),
                    width: 220
                )
            }
        }
    }

    @ViewBuilder
    private func llmModelField(_ field: WorkflowConfigField, node: WorkflowNode) -> some View {
        let providerName = workflowJSONDisplayString(node.config["provider"])
        let models = llmProviders.first { $0.name == providerName }?.models ?? []
        let current = workflowJSONDisplayString(node.config[field.key])
        VStack(alignment: .leading, spacing: 5) {
            configFieldLabel(field)
            if models.isEmpty {
                LTTextInput(field.prompt, text: modelBinding(field, node: node))
            } else {
                LTDropdown(
                    field.label,
                    selection: modelBinding(field, node: node),
                    options: modelOptions(models: models, current: current),
                    width: 220
                )
            }
        }
    }

    private func providerOptions(current: String) -> [LTDropdownOption<String>] {
        var options = [LTDropdownOption("", title: "默认 Agent 服务")]
        options += llmProviders.map {
            LTDropdownOption($0.name, title: $0.available ? $0.name : "\($0.name)(未配置)")
        }
        if !current.isEmpty && !llmProviders.contains(where: { $0.name == current }) {
            options.append(LTDropdownOption(current, title: current))
        }
        return options
    }

    private func modelOptions(models: [String], current: String) -> [LTDropdownOption<String>] {
        var options = [LTDropdownOption("", title: "默认模型")]
        options += models.map { LTDropdownOption($0, title: $0) }
        if !current.isEmpty && !models.contains(current) {
            options.append(LTDropdownOption(current, title: current))
        }
        return options
    }

    private func providerBinding(_ field: WorkflowConfigField, node: WorkflowNode) -> Binding<String> {
        Binding(
            get: { workflowJSONDisplayString(node.config[field.key]) },
            set: { onUpdateConfig(field.key, .string($0)) }
        )
    }

    private func modelBinding(_ field: WorkflowConfigField, node: WorkflowNode) -> Binding<String> {
        Binding(
            get: { workflowJSONDisplayString(node.config[field.key]) },
            set: { onUpdateConfig(field.key, .string($0)) }
        )
    }

    @ViewBuilder
    private func imageAttachmentsField(_ field: WorkflowConfigField, node: WorkflowNode) -> some View {
        let items = imageAttachmentItems(node.config[field.key])
        VStack(alignment: .leading, spacing: 8) {
            HStack(spacing: 3) {
                Text(field.label)
                    .font(.system(size: 10, weight: .semibold))
                    .foregroundStyle(Theme.textTertiary)
                Spacer(minLength: 0)
                Button {
                    pickImages { newURLs in
                        let combined = items + newURLs
                        onUpdateConfig(field.key, .array(combined.map { .string($0) }))
                    }
                } label: {
                    Image(systemName: "plus")
                        .font(.system(size: 11, weight: .semibold))
                }
                .buttonStyle(.borderless)
                .controlSize(.small)
                .help("添加图片")
            }

            let providerName = workflowJSONDisplayString(node.config["provider"])
            let isMultimodal = llmProviders.first { $0.name == providerName }?.multimodal ?? false
            Text(isMultimodal ? "当前服务支持直接识图" : "非多模态服务将自动 OCR 后传入")
                .font(.system(size: 10))
                .foregroundStyle(Theme.textTertiary)

            if items.isEmpty {
                Text("未添加图片")
                    .font(.system(size: 11))
                    .foregroundStyle(Theme.textTertiary)
            } else {
                VStack(alignment: .leading, spacing: 6) {
                    ForEach(Array(items.enumerated()), id: \.offset) { index, dataURL in
                        HStack(spacing: 8) {
                            if let image = thumbnailImage(from: dataURL) {
                                Image(nsImage: image)
                                    .resizable()
                                    .aspectRatio(contentMode: .fill)
                                    .frame(width: 32, height: 32)
                                    .clipShape(RoundedRectangle(cornerRadius: 4, style: .continuous))
                            } else {
                                RoundedRectangle(cornerRadius: 4, style: .continuous)
                                    .fill(Theme.workspace)
                                    .frame(width: 32, height: 32)
                                    .overlay(
                                        Image(systemName: "photo")
                                            .font(.system(size: 12))
                                            .foregroundStyle(Theme.textTertiary)
                                    )
                            }
                            Text("图片 \(index + 1)")
                                .font(.system(size: 11))
                                .foregroundStyle(Theme.textPrimary)
                                .lineLimit(1)
                            Spacer(minLength: 0)
                            Button {
                                var updated = items
                                updated.remove(at: index)
                                onUpdateConfig(field.key, .array(updated.map { .string($0) }))
                            } label: {
                                Image(systemName: "xmark")
                                    .font(.system(size: 10, weight: .semibold))
                                    .foregroundStyle(Theme.textTertiary)
                            }
                            .buttonStyle(.borderless)
                            .controlSize(.small)
                        }
                        .padding(6)
                        .background(Theme.workspace.opacity(0.58))
                        .clipShape(RoundedRectangle(cornerRadius: 7, style: .continuous))
                    }
                }
            }
        }
    }

    private func pickImages(completion: @escaping ([String]) -> Void) {
        let panel = NSOpenPanel()
        panel.allowsMultipleSelection = true
        panel.canChooseFiles = true
        panel.canChooseDirectories = false
        panel.allowedContentTypes = [UTType.image, UTType.png, UTType.jpeg]
        panel.begin { result in
            guard result == .OK else { return }
            var dataURLs: [String] = []
            for url in panel.urls {
                guard let data = try? Data(contentsOf: url) else { continue }
                let ext = url.pathExtension.lowercased()
                let mime: String
                switch ext {
                case "jpg", "jpeg": mime = "image/jpeg"
                case "gif": mime = "image/gif"
                case "webp": mime = "image/webp"
                default: mime = "image/png"
                }
                let base64 = data.base64EncodedString()
                dataURLs.append("data:\(mime);base64,\(base64)")
            }
            completion(dataURLs)
        }
    }

    private func configFieldLabel(_ field: WorkflowConfigField) -> some View {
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
    }

    private func boolConfigField(_ label: String, key: String, node: WorkflowNode) -> some View {
        let binding = Binding(
            get: { workflowBoolValue(node.config[key]) },
            set: { onUpdateConfig(key, .bool($0)) }
        )
        return LTToggle(label, isOn: binding)
            .frame(maxWidth: .infinity, alignment: .leading)
    }

    private func numberConfigField(_ label: String, key: String, node: WorkflowNode, prompt: String) -> some View {
        let binding = Binding(
            get: { workflowJSONDisplayString(node.config[key]) },
            set: { onUpdateConfig(key, .string($0)) }
        )
        return VStack(alignment: .leading, spacing: 5) {
            Text(label)
                .font(.system(size: 10, weight: .semibold))
                .foregroundStyle(Theme.textTertiary)
            LTTextInput(prompt, text: binding)
        }
        .frame(maxWidth: .infinity, alignment: .leading)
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
            LTTextInput(prompt, text: binding)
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
            LTTextInput(prompt, text: binding)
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
        case .httpRequest: return "HTTP"
        case .switchMulti: return "多分支"
        case .dataSet: return "变量"
        case .delay: return "延时"
        case .llmChat: return "LLM"
        case .workflowCall: return "工作流"
        case .forEach: return "循环"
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

func workflowBoolValue(_ value: JSONValue?) -> Bool {
    switch value {
    case let .bool(flag):
        return flag
    case let .string(text):
        switch text.trimmingCharacters(in: .whitespacesAndNewlines).lowercased() {
        case "true", "1", "yes", "y":
            return true
        default:
            return false
        }
    case let .number(number):
        return number != 0
    default:
        return false
    }
}

func workflowJSONDisplayString(_ value: JSONValue?) -> String {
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

func imageAttachmentItems(_ value: JSONValue?) -> [String] {
    guard case let .array(items) = value else { return [] }
    return items.compactMap {
        if case let .string(text) = $0 { return text }
        return nil
    }
}

func thumbnailImage(from dataURL: String) -> NSImage? {
    guard dataURL.hasPrefix("data:") else { return nil }
    let comma = dataURL.firstIndex(of: ",") ?? dataURL.endIndex
    let base64 = String(dataURL[dataURL.index(after: comma)...])
    guard let data = Data(base64Encoded: base64) else { return nil }
    return NSImage(data: data)
}

/// Editable key/value list backing config fields like HTTP headers. Local rows
/// are seeded once from the incoming object; callers force a reset on node
/// switch via `.id(...)`.
private struct KeyValueEditor: View {
    struct Row: Identifiable {
        let id = UUID()
        var key: String
        var value: String
    }

    @State private var rows: [Row]
    private let onChange: ([String: JSONValue]) -> Void

    init(value: JSONValue?, onChange: @escaping ([String: JSONValue]) -> Void) {
        self.onChange = onChange
        if case let .object(object) = value {
            _rows = State(initialValue: object
                .sorted { $0.key < $1.key }
                .map { Row(key: $0.key, value: workflowJSONDisplayString($0.value)) })
        } else {
            _rows = State(initialValue: [])
        }
    }

    var body: some View {
        VStack(alignment: .leading, spacing: 6) {
            ForEach($rows) { $row in
                HStack(spacing: 6) {
                    LTTextInput("Key", text: $row.key)
                        .onChange(of: row.key) { emit() }
                    LTTextInput("Value", text: $row.value)
                        .onChange(of: row.value) { emit() }
                    Button {
                        rows.removeAll { $0.id == row.id }
                        emit()
                    } label: {
                        Image(systemName: "minus.circle")
                            .foregroundStyle(Theme.textTertiary)
                    }
                    .buttonStyle(.borderless)
                }
                .font(.system(size: 12))
            }
            Button {
                rows.append(Row(key: "", value: ""))
            } label: {
                Label("添加", systemImage: "plus")
                    .font(.system(size: 11))
            }
            .buttonStyle(.borderless)
            .controlSize(.small)
        }
    }

    private func emit() {
        var object: [String: JSONValue] = [:]
        for row in rows {
            let key = row.key.trimmingCharacters(in: .whitespacesAndNewlines)
            if key.isEmpty { continue }
            object[key] = .string(row.value)
        }
        onChange(object)
    }
}
