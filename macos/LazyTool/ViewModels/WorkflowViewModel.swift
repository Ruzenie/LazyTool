import Foundation

public enum WorkflowNodePreviewState: Equatable {
    case queued
    case blocked(String)
}

public struct WorkflowReusableInputOption: Identifiable, Equatable {
    public let id: String
    public let title: String
    public let type: WorkflowIOType
    public let source: String
    public let value: String
}

@Observable
public final class WorkflowViewModel {
    public var workflows: [Workflow] = []
    public var selectedWorkflowID: String?
    public var selectedRunID: String?
    public var selectedNodeID: String?
    public var previewPlan: WorkflowPreviewPlan?
    public var runsByWorkflowID: [String: [WorkflowRun]] = [:]
    public var runSnapshots: [String: WorkflowRun] = [:]
    public var isLoading = false
    public var isSaving = false
    public var isStartingRun = false
    public var errorMessage: String?
    public var llmProviders: [LLMProviderInfo] = []
    public var reusableInputOptions: [WorkflowReusableInputOption] = []

    private let apiClient: APIClient
    private var workflowRunWatchTasks: [String: Task<Void, Never>] = [:]
    private var workflowRunWatchTokens: [String: UUID] = [:]
    private var autoSaveTask: Task<Void, Never>?
    private static let workflowRunWatchPollIntervalNanoseconds: UInt64 = 750_000_000
    private static let autoSaveDebounceNanoseconds: UInt64 = 1_500_000_000

    public init(apiClient: APIClient) {
        self.apiClient = apiClient
    }

    /// Loads configured model providers so LLM nodes can offer a provider/model
    /// picker. Failures are non-fatal — the inspector falls back to text fields.
    @MainActor
    public func loadLLMProviders() async {
        guard llmProviders.isEmpty else { return }
        if let providers = try? await apiClient.fetchProviders() {
            llmProviders = providers
        }
    }

    deinit {
        for task in workflowRunWatchTasks.values {
            task.cancel()
        }
    }

    public var selectedWorkflow: Workflow? {
        guard let selectedWorkflowID else { return nil }
        return workflows.first { $0.id == selectedWorkflowID }
    }

    public var selectedRun: WorkflowRun? {
        guard let selectedRunID,
              let selectedWorkflowID,
              let run = runSnapshots[selectedRunID],
              run.workflowID == selectedWorkflowID else { return nil }
        return run
    }

    public var selectedWorkflowRuns: [WorkflowRun] {
        guard let selectedWorkflowID else { return [] }
        return runsByWorkflowID[selectedWorkflowID] ?? []
    }

    public var selectedNode: WorkflowNode? {
        guard let selectedNodeID, let selectedWorkflow else { return nil }
        return selectedWorkflow.nodes.first { $0.id == selectedNodeID }
    }

    public var selectedRunOutputOptions: [WorkflowReusableInputOption] {
        guard let selectedRun else { return [] }
        return selectedRun.nodes.flatMap { node in
            node.outputRefs.compactMap { ref in
                guard ref.status == .stored else { return nil }
                return WorkflowReusableInputOption(
                    id: "\(node.nodeID):\(ref.portID):\(ref.resultID ?? ref.assetID ?? ref.uri ?? "")",
                    title: "\(node.title) / \(ref.portID.isEmpty ? ref.type.rawValue : ref.portID)",
                    type: ref.type,
                    source: "本次运行",
                    value: ref.resultID ?? ref.assetID ?? ref.uri ?? ""
                )
            }
        }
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
            syncSelectedRunWithSelectedWorkflow()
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

    private func scheduleAutoSave() {
        autoSaveTask?.cancel()
        autoSaveTask = Task { [weak self] in
            try? await Task.sleep(nanoseconds: Self.autoSaveDebounceNanoseconds)
            guard let self, !Task.isCancelled else { return }
            await self.saveSelectedWorkflow()
        }
    }

    @MainActor
    @discardableResult
    public func createWorkflow(from draft: Workflow) async -> Workflow? {
        guard !isSaving else { return nil }
        isSaving = true
        defer { isSaving = false }
        do {
            let created = try await apiClient.createWorkflow(draft)
            workflows.removeAll { $0.id == created.id }
            workflows.insert(created, at: 0)
            selectedWorkflowID = created.id
            selectedRunID = nil
            selectedNodeID = created.nodes.first?.id
            previewPlan = nil
            errorMessage = nil
            return created
        } catch {
            errorMessage = error.localizedDescription
            return nil
        }
    }

    @MainActor
    public func createManualWorkflow() async {
        await createWorkflowFromDescription("")
    }

    @MainActor
    @discardableResult
    public func createWorkflowFromDescription(_ description: String) async -> Workflow? {
        let now = Date()
        let summary = description.trimmingCharacters(in: .whitespacesAndNewlines)
        let name = summary.isEmpty ? "" : String(summary.prefix(40))
        let actionNode = Self.actionNode(from: summary)
        return await createWorkflow(from: Workflow(
            id: "workflow-draft-\(UUID().uuidString)",
            name: name,
            description: summary,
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
                ),
                actionNode
            ],
            edges: [
                WorkflowEdge(
                    id: "edge-trigger-action",
                    sourceNodeID: "node-trigger",
                    targetNodeID: actionNode.id
                )
            ],
            createdAt: now,
            updatedAt: now
        ))
    }

    private static func actionNode(from description: String) -> WorkflowNode {
        let lowercased = description.lowercased()
        if lowercased.contains("http") || lowercased.contains("请求") || lowercased.contains("api") {
            return WorkflowNode(
                id: "node-http",
                type: .httpRequest,
                title: "HTTP 请求",
                summary: "发送一个 HTTP 请求",
                position: WorkflowPosition(x: 360, y: 180),
                status: .ready,
                config: [
                    "method": .string("GET"),
                    "url": .string("https://httpbin.org/get"),
                ]
            )
        }
        if lowercased.contains("搜索") || lowercased.contains("search") {
            return WorkflowNode(
                id: "node-search",
                type: .searchStep,
                title: "网络搜索",
                summary: "执行一次网络搜索",
                position: WorkflowPosition(x: 360, y: 180),
                status: .ready,
                config: [
                    "capability": .string("search.web"),
                    "query": .string(description),
                ]
            )
        }
        if lowercased.contains("ai") || lowercased.contains("llm") || lowercased.contains("gpt") || lowercased.contains("模型") {
            return WorkflowNode(
                id: "node-llm",
                type: .llmChat,
                title: "AI 对话",
                summary: "调用大模型生成回复",
                position: WorkflowPosition(x: 360, y: 180),
                status: .ready,
                config: [
                    "prompt": .string(description),
                    "system_prompt": .string("你是一个有帮助的助手。"),
                ]
            )
        }
        return WorkflowNode(
            id: "node-notify",
            type: .outputNotify,
            title: "发送通知",
            summary: "输出一条应用内通知",
            position: WorkflowPosition(x: 360, y: 180),
            status: .ready,
            config: [
                "message": .string(description.isEmpty ? "工作流运行完成" : description),
                "level": .string("info"),
            ]
        )
    }

    @MainActor
    public func runWorkflow(id: String) async {
        selectWorkflow(id)
        await startSelectedWorkflowRun()
    }

    @MainActor
    public func deleteWorkflow(id: String) async {
        guard !isSaving else { return }
        guard let deletingIndex = workflows.firstIndex(where: { $0.id == id }) else { return }
        isSaving = true
        defer { isSaving = false }
        do {
            try await apiClient.deleteWorkflow(id: id)
            deleteRunState(forWorkflowID: id)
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
            syncSelectedRunWithSelectedWorkflow()
            previewPlan = nil
            errorMessage = nil
        } catch {
            errorMessage = error.localizedDescription
        }
    }

    public func selectWorkflow(_ id: String) {
        selectedWorkflowID = id
        selectedNodeID = selectedWorkflow?.nodes.first?.id
        syncSelectedRunWithSelectedWorkflow()
        previewPlan = nil
    }

    public func selectWorkflowRun(_ runID: String) {
        guard let selectedWorkflowID else {
            selectedRunID = nil
            return
        }
        if let run = runSnapshots[runID], run.workflowID == selectedWorkflowID {
            selectedRunID = runID
            return
        }
        if let run = runsByWorkflowID[selectedWorkflowID]?.first(where: { $0.id == runID }) {
            runSnapshots[run.id] = run
            selectedRunID = runID
            return
        }
        selectedRunID = nil
    }

    @MainActor
    public func loadReusableInputOptions() async {
        do {
            let response = try await apiClient.fetchResultRecords(filters: ResultRecordFilters(limit: 50))
            reusableInputOptions = response.records.map { record in
                WorkflowReusableInputOption(
                    id: record.id,
                    title: record.title,
                    type: workflowIOType(for: record.type),
                    source: record.sourceType.rawValue,
                    value: record.id
                )
            }
            errorMessage = nil
        } catch {
            errorMessage = error.localizedDescription
        }
    }

    private func workflowIOType(for resultType: ResultRecordType) -> WorkflowIOType {
        switch resultType {
        case .text:
            return .text
        case .report:
            return .report
        case .json:
            return .json
        }
    }

    public func clearSelectedWorkflowRun() {
        selectedRunID = nil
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
        scheduleAutoSave()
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
        scheduleAutoSave()
    }

    public func updateSelectedWorkflowDescription(_ description: String) {
        guard let workflowIndex = workflows.firstIndex(where: { $0.id == selectedWorkflowID }) else { return }
        workflows[workflowIndex].description = description
        workflows[workflowIndex].updatedAt = Date()
        scheduleAutoSave()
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
            let downstreamEdgeIndices = workflows[workflowIndex].edges.enumerated().compactMap { index, edge in
                edge.sourceNodeID == previousNode.id ? index : nil
            }
            if downstreamEdgeIndices.count == 1, let oldEdgeIndex = downstreamEdgeIndices.first {
                let oldEdge = workflows[workflowIndex].edges[oldEdgeIndex]
                workflows[workflowIndex].edges.remove(at: oldEdgeIndex)
                workflows[workflowIndex].edges.append(WorkflowEdge(
                    id: "edge-\(previousNode.id)-\(node.id)",
                    sourceNodeID: previousNode.id,
                    targetNodeID: node.id
                ))
                workflows[workflowIndex].edges.append(WorkflowEdge(
                    id: "edge-\(node.id)-\(oldEdge.targetNodeID)",
                    sourceNodeID: node.id,
                    targetNodeID: oldEdge.targetNodeID
                ))
            } else {
                workflows[workflowIndex].edges.append(WorkflowEdge(
                    id: "edge-\(previousNode.id)-\(node.id)",
                    sourceNodeID: previousNode.id,
                    targetNodeID: node.id
                ))
            }
        }
        workflows[workflowIndex].updatedAt = Date()
        selectedNodeID = node.id
        previewPlan = nil
        scheduleAutoSave()
    }

    @discardableResult
    public func connectNodes(from sourceID: String, to targetID: String) -> Bool {
        guard sourceID != targetID else { return false }
        guard let workflowIndex = workflows.firstIndex(where: { $0.id == selectedWorkflowID }) else { return false }
        let nodes = workflows[workflowIndex].nodes
        guard nodes.contains(where: { $0.id == sourceID }), nodes.contains(where: { $0.id == targetID }) else { return false }
        let exists = workflows[workflowIndex].edges.contains {
            $0.sourceNodeID == sourceID && $0.targetNodeID == targetID
        }
        guard !exists else { return false }
        workflows[workflowIndex].edges.append(WorkflowEdge(
            id: "edge-\(sourceID)-\(targetID)",
            sourceNodeID: sourceID,
            targetNodeID: targetID
        ))
        workflows[workflowIndex].updatedAt = Date()
        previewPlan = nil
        scheduleAutoSave()
        return true
    }

    @discardableResult
    public func removeEdge(id edgeID: String) -> Bool {
        guard let workflowIndex = workflows.firstIndex(where: { $0.id == selectedWorkflowID }) else { return false }
        let before = workflows[workflowIndex].edges.count
        workflows[workflowIndex].edges.removeAll { $0.id == edgeID }
        guard workflows[workflowIndex].edges.count != before else { return false }
        workflows[workflowIndex].updatedAt = Date()
        previewPlan = nil
        scheduleAutoSave()
        return true
    }

    @discardableResult
    public func updateEdgeLabel(id edgeID: String, label: String) -> Bool {
        guard let workflowIndex = workflows.firstIndex(where: { $0.id == selectedWorkflowID }),
              let edgeIndex = workflows[workflowIndex].edges.firstIndex(where: { $0.id == edgeID }) else { return false }
        workflows[workflowIndex].edges[edgeIndex].label = label.trimmingCharacters(in: .whitespacesAndNewlines)
        workflows[workflowIndex].updatedAt = Date()
        previewPlan = nil
        scheduleAutoSave()
        return true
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
        selectedRunID = nil
        selectedNodeID = workflow.nodes.first?.id
        previewPlan = nil
    }

    @MainActor
    public func startSelectedWorkflowRun() async {
        guard let selectedWorkflowID, !isStartingRun else { return }
        isStartingRun = true
        defer { isStartingRun = false }
        do {
            let run = try await apiClient.createWorkflowRun(id: selectedWorkflowID)
            storeRunSnapshot(run)
            watchWorkflowRun(run.id)
            if self.selectedWorkflowID == run.workflowID {
                selectedRunID = run.id
            }
            errorMessage = nil
        } catch {
            errorMessage = error.localizedDescription
        }
    }

    @MainActor
    public func cancelSelectedWorkflowRun() async {
        guard let runID = selectedRunID else { return }
        do {
            try await apiClient.cancelWorkflowRun(id: runID)
            let run = try await apiClient.fetchWorkflowRun(id: runID)
            storeRunSnapshot(run)
            errorMessage = nil
        } catch {
            errorMessage = error.localizedDescription
        }
    }

    @MainActor
    public func resumeSelectedRunNode(nodeID: String, approved: Bool, comment: String = "") async {
        guard let runID = selectedRunID else { return }
        do {
            let run = try await apiClient.resumeWorkflowRunNode(runID: runID, nodeID: nodeID, approved: approved, comment: comment)
            storeRunSnapshot(run)
            if !Self.isTerminalWorkflowRunStatus(run.status) {
                watchWorkflowRun(run.id)
            }
            errorMessage = nil
        } catch {
            errorMessage = error.localizedDescription
        }
    }

    @MainActor
    public func retrySelectedRunNode(nodeID: String) async {
        guard let runID = selectedRunID else { return }
        do {
            let run = try await apiClient.retryWorkflowRunNode(runID: runID, nodeID: nodeID)
            storeRunSnapshot(run)
            if !Self.isTerminalWorkflowRunStatus(run.status) {
                watchWorkflowRun(run.id)
            }
            errorMessage = nil
        } catch {
            errorMessage = error.localizedDescription
        }
    }

    @MainActor
    public func watchWorkflowRun(_ runID: String) {
        workflowRunWatchTasks[runID]?.cancel()
        let token = UUID()
        workflowRunWatchTokens[runID] = token
        let apiClient = self.apiClient

        let task = Task { @MainActor [weak self] in
            var after: UInt64 = 0
            var shouldContinue = true

            defer {
                if self?.workflowRunWatchTokens[runID] == token {
                    self?.workflowRunWatchTasks[runID] = nil
                    self?.workflowRunWatchTokens[runID] = nil
                }
            }

            while !Task.isCancelled && shouldContinue {
                if self?.workflowRunWatchTokens[runID] != token {
                    break
                }
                var receivedEvent = false
                do {
                    try await apiClient.streamWorkflowRunEvents(runID: runID, after: after) { [weak self] event in
                        receivedEvent = true
                        after = max(after, event.sequence)
                        await self?.applyWorkflowRunEvent(event)
                        if Self.isTerminalWorkflowRunEvent(event) {
                            shouldContinue = false
                        }
                    }
                } catch is CancellationError {
                    break
                } catch {
                    if !Task.isCancelled, self?.workflowRunWatchTokens[runID] == token {
                        self?.errorMessage = error.localizedDescription
                    }
                    break
                }

                if !receivedEvent && shouldContinue && !Task.isCancelled {
                    try? await Task.sleep(nanoseconds: Self.workflowRunWatchPollIntervalNanoseconds)
                }
            }
        }
        workflowRunWatchTasks[runID] = task
    }

    @MainActor
    public func applyWorkflowRunEvent(_ event: WorkflowRunEvent) async {
        do {
            let run = try await apiClient.fetchWorkflowRun(id: event.runID)
            storeRunSnapshot(run)
            errorMessage = nil
        } catch {
            errorMessage = error.localizedDescription
        }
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

    private func storeRunSnapshot(_ run: WorkflowRun) {
        runSnapshots[run.id] = run
        upsertRun(run, forWorkflowID: run.workflowID)
    }

    private func upsertRun(_ run: WorkflowRun, forWorkflowID workflowID: String) {
        var runs = runsByWorkflowID[workflowID] ?? []
        runs.removeAll { $0.id == run.id }
        runs.insert(run, at: 0)
        runsByWorkflowID[workflowID] = runs
    }

    private func deleteRunState(forWorkflowID workflowID: String) {
        let selectedRunBelongsToWorkflow = selectedRunID.map { runID in
            runSnapshots[runID]?.workflowID == workflowID ||
                runsByWorkflowID[workflowID]?.contains(where: { $0.id == runID }) == true
        } ?? false
        let runIDs = Set((runsByWorkflowID[workflowID] ?? []).map(\.id))
            .union(runSnapshots.compactMap { $0.value.workflowID == workflowID ? $0.key : nil })
        for runID in runIDs {
            workflowRunWatchTasks[runID]?.cancel()
            workflowRunWatchTasks[runID] = nil
            workflowRunWatchTokens[runID] = nil
        }
        runsByWorkflowID[workflowID] = nil
        runSnapshots = runSnapshots.filter { $0.value.workflowID != workflowID }
        if selectedRunBelongsToWorkflow || selectedWorkflowID == workflowID {
            selectedRunID = nil
        }
    }

    private func syncSelectedRunWithSelectedWorkflow() {
        guard let selectedWorkflowID else {
            selectedRunID = nil
            return
        }
        guard let selectedRunID else { return }
        if runSnapshots[selectedRunID]?.workflowID == selectedWorkflowID {
            return
        }
        if runsByWorkflowID[selectedWorkflowID]?.contains(where: { $0.id == selectedRunID }) == true {
            return
        }
        self.selectedRunID = nil
    }

    private func updateNode(nodeID: String, mutate: (inout WorkflowNode) -> Void) {
        guard let workflowIndex = workflows.firstIndex(where: { $0.id == selectedWorkflowID }),
              let nodeIndex = workflows[workflowIndex].nodes.firstIndex(where: { $0.id == nodeID }) else { return }
        mutate(&workflows[workflowIndex].nodes[nodeIndex])
        workflows[workflowIndex].updatedAt = Date()
        scheduleAutoSave()
    }

    private func nextNodePosition(after node: WorkflowNode?) -> WorkflowPosition {
        guard let node else {
            return WorkflowPosition(x: 120, y: 180)
        }
        return WorkflowPosition(x: node.position.x + 240, y: node.position.y)
    }

    private static func isTerminalWorkflowRunEvent(_ event: WorkflowRunEvent) -> Bool {
        event.type == "run.completed" ||
            event.type == "run.failed" ||
            event.type == "run.cancelled"
    }

    private static func isTerminalWorkflowRunStatus(_ status: WorkflowRunStatus) -> Bool {
        switch status {
        case .succeeded, .failed, .cancelled:
            return true
        case .queued, .running, .waiting, .blocked:
            return false
        }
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
        case .httpRequest:
            return WorkflowNode(id: "node-http-\(suffix)", type: type, title: "HTTP 请求", summary: "调用外部 HTTP/REST 接口", position: position, status: .needsConfig, config: ["method": .string("GET"), "url": .string("")])
        case .switchMulti:
            return WorkflowNode(id: "node-switch-\(suffix)", type: type, title: "多分支", summary: "按多个条件选择分支", position: position, status: .ready, config: ["cases": .object([:])])
        case .dataSet:
            return WorkflowNode(id: "node-set-\(suffix)", type: type, title: "变量赋值", summary: "设置可被下游引用的变量", position: position, status: .ready, config: ["assignments": .object([:])])
        case .delay:
            return WorkflowNode(id: "node-delay-\(suffix)", type: type, title: "延时等待", summary: "等待指定秒数后继续", position: position, status: .ready, config: ["seconds": .string("5")])
        case .llmChat:
            return WorkflowNode(id: "node-llm-\(suffix)", type: type, title: "LLM 对话", summary: "调用大模型生成内容", position: position, status: .needsConfig, config: ["prompt": .string("")])
        case .workflowCall:
            return WorkflowNode(id: "node-workflow-call-\(suffix)", type: type, title: "调用工作流", summary: "运行另一个工作流并返回结果", position: position, status: .needsConfig, config: ["workflow_id": .string("")])
        case .forEach:
            return WorkflowNode(id: "node-foreach-\(suffix)", type: type, title: "For Each", summary: "展开数组供下游处理", position: position, status: .needsConfig, config: ["items": .string("")])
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
