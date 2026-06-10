import Foundation

public enum WorkflowNodePreviewState: Equatable {
    case queued
    case blocked(String)
}

@Observable
public final class WorkflowViewModel {
    public var workflows: [Workflow] = []
    public var selectedWorkflowID: String?
    public var selectedNodeID: String?
    public var previewPlan: WorkflowPreviewPlan?
    public var isLoading = false
    public var isSaving = false
    public var errorMessage: String?

    private let apiClient: APIClient

    public init(apiClient: APIClient) {
        self.apiClient = apiClient
    }

    public var selectedWorkflow: Workflow? {
        guard let selectedWorkflowID else { return nil }
        return workflows.first { $0.id == selectedWorkflowID }
    }

    public var selectedNode: WorkflowNode? {
        guard let selectedNodeID, let selectedWorkflow else { return nil }
        return selectedWorkflow.nodes.first { $0.id == selectedNodeID }
    }

    @MainActor
    public func loadWorkflows() async {
        guard !isLoading else { return }
        isLoading = true
        defer { isLoading = false }
        do {
            workflows = try await apiClient.fetchWorkflows()
            if selectedWorkflowID == nil || !workflows.contains(where: { $0.id == selectedWorkflowID }) {
                selectedWorkflowID = workflows.first?.id
            }
            errorMessage = nil
        } catch {
            errorMessage = error.localizedDescription
        }
    }

    @MainActor
    public func saveSelectedWorkflow() async {
        guard let workflow = selectedWorkflow, !isSaving else { return }
        isSaving = true
        defer { isSaving = false }
        do {
            let updated = try await apiClient.updateWorkflow(workflow)
            replaceWorkflow(updated)
            errorMessage = nil
        } catch {
            errorMessage = error.localizedDescription
        }
    }

    @MainActor
    public func createWorkflow(from draft: Workflow) async {
        guard !isSaving else { return }
        isSaving = true
        defer { isSaving = false }
        do {
            let created = try await apiClient.createWorkflow(draft)
            workflows.removeAll { $0.id == created.id }
            workflows.insert(created, at: 0)
            selectedWorkflowID = created.id
            selectedNodeID = created.nodes.first?.id
            previewPlan = nil
            errorMessage = nil
        } catch {
            errorMessage = error.localizedDescription
        }
    }

    @MainActor
    public func createManualWorkflow() async {
        let now = Date()
        await createWorkflow(from: Workflow(
            id: "workflow-draft-\(UUID().uuidString)",
            name: "手动工作流",
            description: "",
            status: .draft,
            source: .manual,
            nodes: [
                WorkflowNode(
                    id: "node-trigger",
                    type: .triggerManual,
                    title: "手动开始",
                    summary: "手动触发或预览这个工作流",
                    position: WorkflowPosition(x: 120, y: 180),
                    status: .ready
                )
            ],
            edges: [],
            createdAt: now,
            updatedAt: now
        ))
    }

    @MainActor
    public func deleteWorkflow(id: String) async {
        guard !isSaving else { return }
        guard let deletingIndex = workflows.firstIndex(where: { $0.id == id }) else { return }
        isSaving = true
        defer { isSaving = false }
        do {
            try await apiClient.deleteWorkflow(id: id)
            workflows.remove(at: deletingIndex)
            if selectedWorkflowID == id {
                if workflows.isEmpty {
                    selectedWorkflowID = nil
                    selectedNodeID = nil
                } else {
                    let nextIndex = min(deletingIndex, workflows.count - 1)
                    selectedWorkflowID = workflows[nextIndex].id
                    selectedNodeID = workflows[nextIndex].nodes.first?.id
                }
            }
            previewPlan = nil
            errorMessage = nil
        } catch {
            errorMessage = error.localizedDescription
        }
    }

    public func selectWorkflow(_ id: String) {
        selectedWorkflowID = id
        selectedNodeID = selectedWorkflow?.nodes.first?.id
        previewPlan = nil
    }

    public func selectNode(_ id: String?) {
        selectedNodeID = id
    }

    public var canDeleteSelectedNode: Bool {
        guard let node = selectedNode, let selectedWorkflow else { return false }
        return node.type != .triggerManual && selectedWorkflow.nodes.count > 1
    }

    public func deleteSelectedNode() {
        guard let selectedNodeID else { return }
        deleteNode(id: selectedNodeID)
    }

    public func deleteNode(id nodeID: String) {
        guard let workflowIndex = workflows.firstIndex(where: { $0.id == selectedWorkflowID }),
              let nodeIndex = workflows[workflowIndex].nodes.firstIndex(where: { $0.id == nodeID }) else { return }

        let node = workflows[workflowIndex].nodes[nodeIndex]
        guard node.type != .triggerManual, workflows[workflowIndex].nodes.count > 1 else { return }

        let incomingEdges = workflows[workflowIndex].edges.filter { $0.targetNodeID == nodeID }
        let outgoingEdges = workflows[workflowIndex].edges.filter { $0.sourceNodeID == nodeID }
        let replacementSelection = outgoingEdges.first?.targetNodeID
            ?? incomingEdges.last?.sourceNodeID
            ?? workflows[workflowIndex].nodes.first { $0.id != nodeID }?.id

        workflows[workflowIndex].nodes.remove(at: nodeIndex)
        let remainingNodeIDs = Set(workflows[workflowIndex].nodes.map(\.id))
        workflows[workflowIndex].edges.removeAll { edge in
            edge.sourceNodeID == nodeID || edge.targetNodeID == nodeID
        }

        for incoming in incomingEdges where remainingNodeIDs.contains(incoming.sourceNodeID) {
            for outgoing in outgoingEdges where remainingNodeIDs.contains(outgoing.targetNodeID) && incoming.sourceNodeID != outgoing.targetNodeID {
                let edgeExists = workflows[workflowIndex].edges.contains {
                    $0.sourceNodeID == incoming.sourceNodeID && $0.targetNodeID == outgoing.targetNodeID
                }
                if !edgeExists {
                    workflows[workflowIndex].edges.append(WorkflowEdge(
                        id: "edge-\(incoming.sourceNodeID)-\(outgoing.targetNodeID)",
                        sourceNodeID: incoming.sourceNodeID,
                        targetNodeID: outgoing.targetNodeID
                    ))
                }
            }
        }

        selectedNodeID = replacementSelection.flatMap { remainingNodeIDs.contains($0) ? $0 : nil }
        workflows[workflowIndex].updatedAt = Date()
        previewPlan = nil
    }

    public func previewState(for nodeID: String) -> WorkflowNodePreviewState? {
        guard let previewPlan else { return nil }
        if let blocked = previewPlan.blocked.first(where: { $0.nodeID == nodeID }) {
            return .blocked(blocked.reason)
        }
        if previewPlan.nodes.contains(where: { $0.nodeID == nodeID }) {
            return .queued
        }
        return nil
    }

    public func isPreviewActive(edge: WorkflowEdge) -> Bool {
        guard let previewPlan else { return false }
        let queuedNodeIDs = Set(previewPlan.nodes.map(\.nodeID))
        if queuedNodeIDs.contains(edge.sourceNodeID) && queuedNodeIDs.contains(edge.targetNodeID) {
            return true
        }
        guard queuedNodeIDs.contains(edge.targetNodeID),
              let sourceNode = selectedWorkflow?.nodes.first(where: { $0.id == edge.sourceNodeID }) else {
            return false
        }
        return sourceNode.type == .triggerManual
    }

    public func updateNodePosition(nodeID: String, position: WorkflowPosition) {
        updateNode(nodeID: nodeID) { node in
            node.position = position
        }
    }

    public func updateNodeTitle(nodeID: String, title: String) {
        updateNode(nodeID: nodeID) { node in
            node.title = title
        }
    }

    public func updateNodeSummary(nodeID: String, summary: String) {
        updateNode(nodeID: nodeID) { node in
            node.summary = summary
        }
    }

    public func updateSelectedWorkflowName(_ name: String) {
        guard let workflowIndex = workflows.firstIndex(where: { $0.id == selectedWorkflowID }) else { return }
        workflows[workflowIndex].name = name
        workflows[workflowIndex].updatedAt = Date()
    }

    public func updateSelectedWorkflowDescription(_ description: String) {
        guard let workflowIndex = workflows.firstIndex(where: { $0.id == selectedWorkflowID }) else { return }
        workflows[workflowIndex].description = description
        workflows[workflowIndex].updatedAt = Date()
    }

    public func updateNodeConfig(nodeID: String, key: String, value: JSONValue) {
        updateNode(nodeID: nodeID) { node in
            node.config[key] = value
            node.status = Self.status(for: node)
        }
    }

    public func addNode(type: WorkflowNodeType) {
        if let template = WorkflowNodeCatalog.defaultTemplate(for: type) {
            addNode(template: template)
            return
        }
        addNode(Self.nodeTemplate(type: type, position: nextNodePosition(after: selectedNode ?? selectedWorkflow?.nodes.last)))
    }

    public func addNode(template: WorkflowNodeTemplate) {
        addNode(template.makeNode(position: nextNodePosition(after: selectedNode ?? selectedWorkflow?.nodes.last)))
    }

    private func addNode(_ node: WorkflowNode) {
        guard let workflowIndex = workflows.firstIndex(where: { $0.id == selectedWorkflowID }) else { return }
        let previousNode = selectedNode ?? workflows[workflowIndex].nodes.last
        workflows[workflowIndex].nodes.append(node)
        if let previousNode {
            workflows[workflowIndex].edges.append(WorkflowEdge(
                id: "edge-\(previousNode.id)-\(node.id)",
                sourceNodeID: previousNode.id,
                targetNodeID: node.id
            ))
        }
        workflows[workflowIndex].updatedAt = Date()
        selectedNodeID = node.id
        previewPlan = nil
    }

    public func duplicateSelectedWorkflow() {
        guard var workflow = selectedWorkflow else { return }
        workflow.id = "workflow-copy-\(UUID().uuidString)"
        workflow.name += " Copy"
        workflow.status = .draft
        workflow.source = .manual
        workflow.createdAt = Date()
        workflow.updatedAt = workflow.createdAt
        workflows.insert(workflow, at: 0)
        selectedWorkflowID = workflow.id
        selectedNodeID = workflow.nodes.first?.id
        previewPlan = nil
    }

    @MainActor
    public func previewSelectedWorkflow() async {
        guard selectedWorkflow != nil, !isSaving else { return }
        await saveSelectedWorkflow()
        guard errorMessage == nil, let selectedWorkflowID else { return }
        do {
            previewPlan = try await apiClient.previewWorkflow(id: selectedWorkflowID)
            errorMessage = nil
        } catch {
            errorMessage = error.localizedDescription
        }
    }

    @MainActor
    public func runSelectedWorkflowPreview() async -> [AppAgentAction] {
        guard selectedWorkflow != nil, !isSaving else { return [] }
        await saveSelectedWorkflow()
        guard errorMessage == nil, let selectedWorkflowID else { return [] }
        do {
            let plan = try await apiClient.previewWorkflow(id: selectedWorkflowID)
            previewPlan = plan
            errorMessage = nil
            return plan.nodes.map(\.action)
        } catch {
            errorMessage = error.localizedDescription
            return []
        }
    }

    private func replaceWorkflow(_ workflow: Workflow) {
        if let index = workflows.firstIndex(where: { $0.id == workflow.id }) {
            workflows[index] = workflow
        } else {
            workflows.insert(workflow, at: 0)
        }
    }

    private func updateNode(nodeID: String, mutate: (inout WorkflowNode) -> Void) {
        guard let workflowIndex = workflows.firstIndex(where: { $0.id == selectedWorkflowID }),
              let nodeIndex = workflows[workflowIndex].nodes.firstIndex(where: { $0.id == nodeID }) else { return }
        mutate(&workflows[workflowIndex].nodes[nodeIndex])
        workflows[workflowIndex].updatedAt = Date()
    }

    private func nextNodePosition(after node: WorkflowNode?) -> WorkflowPosition {
        guard let node else {
            return WorkflowPosition(x: 120, y: 180)
        }
        return WorkflowPosition(x: node.position.x + 240, y: node.position.y)
    }

    private static func nodeTemplate(type: WorkflowNodeType, position: WorkflowPosition) -> WorkflowNode {
        if let template = WorkflowNodeCatalog.defaultTemplate(for: type) {
            return template.makeNode(position: position)
        }
        let suffix = UUID().uuidString.prefix(8)
        switch type {
        case .triggerManual:
            return WorkflowNode(id: "node-trigger-\(suffix)", type: type, title: "手动开始", summary: "手动触发或预览这个工作流", position: position, status: .ready)
        case .conditionIf:
            return WorkflowNode(id: "node-condition-\(suffix)", type: type, title: "条件判断", summary: "根据条件选择下一步", position: position, status: .ready, config: ["expression": .string("")])
        case .automationAction:
            return WorkflowNode(id: "node-action-\(suffix)", type: type, title: "自动化动作", summary: "配置后可生成手动预览", position: position, status: .needsConfig, config: ["capability": .string("")])
        case .agentStep:
            return WorkflowNode(id: "node-agent-\(suffix)", type: type, title: "Agent 处理", summary: "让 Agent 理解、拆解或生成内容", position: position, status: .needsConfig, config: ["goal": .string("")])
        case .searchStep:
            return WorkflowNode(id: "node-search-\(suffix)", type: type, title: "搜索", summary: "检索本机或知识库信息", position: position, status: .ready, config: ["query": .string("")])
        case .humanConfirm:
            return WorkflowNode(id: "node-confirm-\(suffix)", type: type, title: "人工确认", summary: "执行前由用户确认", position: position, status: .ready, config: ["message": .string("")])
        case .outputNotify:
            return WorkflowNode(id: "node-output-\(suffix)", type: type, title: "通知输出", summary: "展示或发送结果", position: position, status: .ready, config: ["note": .string("")])
        }
    }

    private static func status(for node: WorkflowNode) -> WorkflowNodeStatus {
        if WorkflowNodeCatalog.hasExplicitTemplateID(node) {
            guard WorkflowNodeCatalog.template(for: node) != nil else {
                return .unsupported
            }
            return WorkflowNodeCatalog.missingRequiredFields(for: node).isEmpty ? .ready : .needsConfig
        }
        if WorkflowNodeCatalog.template(for: node) != nil {
            return WorkflowNodeCatalog.missingRequiredFields(for: node).isEmpty ? .ready : .needsConfig
        }
        guard node.type == .automationAction else {
            return node.status == .unsupported ? .unsupported : .ready
        }
        let capability = node.config["capability"]?.stringValue ?? ""
        if capability.isEmpty {
            return .needsConfig
        }
        if capability == "macos.open_app" && (node.config["target"]?.stringValue ?? "").isEmpty {
            return .needsConfig
        }
        if capability == "browser.open_url" && (node.config["url"]?.stringValue ?? "").isEmpty {
            return .needsConfig
        }
        if capability == "shortcut.run" && (node.config["target"]?.stringValue ?? node.config["shortcut"]?.stringValue ?? "").isEmpty {
            return .needsConfig
        }
        if capability == "dev.run_cli_task" && (node.config["prompt"]?.stringValue ?? "").isEmpty {
            return .needsConfig
        }
        return .ready
    }
}

public extension JSONValue {
    var stringValue: String? {
        if case let .string(value) = self {
            return value
        }
        return nil
    }
}
