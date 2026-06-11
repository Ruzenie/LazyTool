import Testing
import Foundation
import CoreGraphics
import SwiftUI
@testable import LazyToolCore

@Suite("WorkflowCanvasState Tests")
struct WorkflowCanvasStateTests {
    @Test("screen and workflow coordinates round-trip with pan and zoom")
    func coordinateRoundTrip() {
        var state = WorkflowCanvasState()
        state.panOffset = CGSize(width: 40, height: -20)
        state.zoomScale = 1.5

        let workflowPosition = WorkflowPosition(x: 120, y: 80)
        let screenPoint = state.screenPoint(for: workflowPosition)
        let roundTrip = state.workflowPosition(for: screenPoint)

        #expect(screenPoint == CGPoint(x: 220, y: 100))
        #expect(roundTrip == workflowPosition)
    }

    @Test("node drag translates screen movement back into workflow coordinates")
    func nodeDragUsesZoomScale() {
        var state = WorkflowCanvasState()
        state.zoomScale = 2

        let next = state.nodePosition(
            start: WorkflowPosition(x: 100, y: 200),
            translation: CGSize(width: 40, height: -20)
        )

        #expect(next == WorkflowPosition(x: 120, y: 190))
    }

    @Test("pan drag adds raw screen translation")
    func panDragUsesRawTranslation() {
        let state = WorkflowCanvasState()

        let next = state.panOffset(
            start: CGSize(width: 10, height: 20),
            translation: CGSize(width: -4, height: 12)
        )

        #expect(next == CGSize(width: 6, height: 32))
    }

    @Test("nodeID(at:) resolves the node whose rect contains the point")
    func nodeHitTestResolvesContainingNode() {
        let state = WorkflowCanvasState()
        let nodes = [
            WorkflowNode(id: "node-a", type: .triggerManual, title: "A", position: WorkflowPosition(x: 100, y: 100), status: .ready),
            WorkflowNode(id: "node-b", type: .outputNotify, title: "B", position: WorkflowPosition(x: 400, y: 100), status: .ready)
        ]

        // Inside node-b's rect (center 400,100; default size 190x120).
        #expect(state.nodeID(at: CGPoint(x: 410, y: 110), among: nodes) == "node-b")
        // Inside node-a's rect.
        #expect(state.nodeID(at: CGPoint(x: 100, y: 100), among: nodes) == "node-a")
        // In empty space between the two nodes.
        #expect(state.nodeID(at: CGPoint(x: 260, y: 100), among: nodes) == nil)
    }

    @Test("snapped rounds a position to the alignment grid")
    func snappedRoundsToGrid() {
        let state = WorkflowCanvasState()
        let snapped = state.snapped(WorkflowPosition(x: 103, y: 57), grid: 16)
        #expect(snapped == WorkflowPosition(x: 96, y: 64))
        // Already-aligned positions are unchanged.
        #expect(state.snapped(WorkflowPosition(x: 96, y: 64), grid: 16) == WorkflowPosition(x: 96, y: 64))
    }

    @Test("nodesBounds expands around node centers")
    func nodesBoundsExpandsAroundNodeCenters() {
        let nodes = [
            WorkflowNode(id: "a", type: .triggerManual, title: "A", position: WorkflowPosition(x: 100, y: 80), status: .ready),
            WorkflowNode(id: "b", type: .outputNotify, title: "B", position: WorkflowPosition(x: 300, y: 200), status: .ready)
        ]
        let bounds = WorkflowCanvasState.nodesBounds(nodes)
        #expect(bounds.minX == 5)
        #expect(bounds.minY == 20)
        #expect(bounds.width == 390)
        #expect(bounds.height == 240)
    }

    @Test("minimap transform fits bounds inside target size")
    func minimapTransformFitsBounds() {
        let bounds = CGRect(x: 0, y: 0, width: 200, height: 100)
        let transform = WorkflowCanvasState.minimapTransform(bounds: bounds, size: CGSize(width: 120, height: 80), padding: 10)
        #expect(transform.scale == 0.5)
        let point = WorkflowCanvasState.minimapPoint(for: WorkflowPosition(x: 100, y: 50), scale: transform.scale, offset: transform.offset)
        #expect(point == CGPoint(x: 60, y: 40))
    }

    @Test("minimap viewport stays inside the thumbnail with padding")
    func minimapViewportStaysInsideThumbnail() {
        let rect = WorkflowCanvasState.minimapViewportRect(
            canvasSize: CGSize(width: 900, height: 600),
            panOffset: .zero,
            zoomScale: 1,
            transform: (scale: 0.2, offset: CGPoint(x: 10, y: 12)),
            minimapSize: CGSize(width: 132, height: 88),
            margin: 6
        )

        #expect(rect == CGRect(x: 10, y: 12, width: 116, height: 70))
    }

    @Test("minimap node markers stay compact at large transform scales")
    func minimapNodeMarkersStayCompact() {
        let size = WorkflowCanvasState.minimapNodeMarkerSize(scale: 0.5)

        #expect(size.width <= 18)
        #expect(size.height <= 11)
        #expect(size.width >= 5)
        #expect(size.height >= 4)
    }

    @Test("zoom is clamped to supported canvas range")
    func zoomClamps() {
        var state = WorkflowCanvasState()

        state.setZoom(0.1)
        #expect(state.zoomScale == WorkflowCanvasState.minZoom)

        state.setZoom(4)
        #expect(state.zoomScale == WorkflowCanvasState.maxZoom)

        state.setZoom(1.25)
        #expect(state.zoomScale == 1.25)
    }

    @Test("pinch magnification scales from gesture start zoom")
    func magnificationUsesStartZoom() {
        let state = WorkflowCanvasState()

        #expect(state.zoomScale(start: 1.2, magnification: 1.5) == 1.8)
        #expect(state.zoomScale(start: 1.2, magnification: 0.5) == 0.6)
        #expect(state.zoomScale(start: 1.2, magnification: 0.1) == WorkflowCanvasState.minZoom)
    }

    @Test("node position is clamped inside visible canvas bounds")
    func nodePositionClampsInsideCanvas() {
        var state = WorkflowCanvasState()
        state.zoomScale = 1
        state.panOffset = .zero

        let clamped = state.clampedNodePosition(
            WorkflowPosition(x: -80, y: 500),
            in: CGSize(width: 500, height: 400)
        )

        #expect(clamped == WorkflowPosition(x: 95, y: 340))
    }

    @Test("node clamp accounts for zoom and pan")
    func nodeClampAccountsForZoomAndPan() {
        var state = WorkflowCanvasState()
        state.zoomScale = 2
        state.panOffset = CGSize(width: 30, height: -10)

        let clamped = state.clampedNodePosition(
            WorkflowPosition(x: 400, y: 20),
            in: CGSize(width: 600, height: 500)
        )

        #expect(clamped == WorkflowPosition(x: 190, y: 65))
    }
}

@Suite("WorkflowViewModel Deletion Tests")
struct WorkflowViewModelDeletionTests {
    @MainActor
    @Test("delete selected node bridges incoming and outgoing edges")
    func deleteSelectedNodeBridgesEdges() {
        let vm = WorkflowViewModel(apiClient: APIClient(baseURL: "http://localhost:9999"))
        let now = Date(timeIntervalSince1970: 1_700_000_000)
        vm.workflows = [
            Workflow(
                id: "wf-1",
                name: "Flow",
                description: "",
                status: .draft,
                source: .manual,
                nodes: [
                    WorkflowNode(
                        id: "node-start",
                        type: .triggerManual,
                        title: "Start",
                        position: WorkflowPosition(x: 120, y: 180),
                        status: .ready
                    ),
                    WorkflowNode(
                        id: "node-agent",
                        type: .agentStep,
                        title: "Agent",
                        position: WorkflowPosition(x: 360, y: 180),
                        status: .ready
                    ),
                    WorkflowNode(
                        id: "node-output",
                        type: .outputNotify,
                        title: "Output",
                        position: WorkflowPosition(x: 600, y: 180),
                        status: .ready
                    )
                ],
                edges: [
                    WorkflowEdge(id: "edge-start-agent", sourceNodeID: "node-start", targetNodeID: "node-agent"),
                    WorkflowEdge(id: "edge-agent-output", sourceNodeID: "node-agent", targetNodeID: "node-output")
                ],
                createdAt: now,
                updatedAt: now
            )
        ]
        vm.selectedWorkflowID = "wf-1"
        vm.selectedNodeID = "node-agent"
        vm.previewPlan = WorkflowPreviewPlan(nodes: [], blocked: [])

        vm.deleteSelectedNode()

        #expect(vm.selectedWorkflow?.nodes.map(\.id) == ["node-start", "node-output"])
        #expect(vm.selectedWorkflow?.edges == [
            WorkflowEdge(id: "edge-node-start-node-output", sourceNodeID: "node-start", targetNodeID: "node-output")
        ])
        #expect(vm.selectedNodeID == "node-output")
        #expect(vm.previewPlan == nil)
    }

    @MainActor
    @Test("delete selected node keeps trigger node")
    func deleteSelectedNodeKeepsTriggerNode() {
        let vm = WorkflowViewModel(apiClient: APIClient(baseURL: "http://localhost:9999"))
        vm.workflows = [workflowFixture(id: "wf-1", name: "Only")]
        vm.selectedWorkflowID = "wf-1"
        vm.selectedNodeID = "node-wf-1"

        vm.deleteSelectedNode()

        #expect(vm.selectedWorkflow?.nodes.map(\.id) == ["node-wf-1"])
        #expect(vm.selectedNodeID == "node-wf-1")
    }

    @MainActor
    @Test("preview state exposes queued and blocked nodes")
    func previewStateExposesQueuedAndBlockedNodes() {
        let vm = WorkflowViewModel(apiClient: APIClient(baseURL: "http://localhost:9999"))
        vm.previewPlan = WorkflowPreviewPlan(
            nodes: [
                WorkflowPreviewNode(
                    nodeID: "node-ready",
                    title: "Ready",
                    action: AppAgentAction(type: "run_executor")
                )
            ],
            blocked: [
                WorkflowBlockedNode(
                    nodeID: "node-blocked",
                    title: "Blocked",
                    reason: "缺少配置"
                )
            ]
        )

        #expect(vm.previewState(for: "node-ready") == .queued)
        #expect(vm.previewState(for: "node-blocked") == .blocked("缺少配置"))
        #expect(vm.previewState(for: "node-idle") == nil)
    }

    @MainActor
    @Test("preview edge is active from trigger into first queued node")
    func previewEdgeIsActiveFromTriggerIntoFirstQueuedNode() {
        let vm = WorkflowViewModel(apiClient: APIClient(baseURL: "http://localhost:9999"))
        let edge = WorkflowEdge(id: "edge-start-agent", sourceNodeID: "node-start", targetNodeID: "node-agent")
        vm.workflows = [
            Workflow(
                id: "wf-1",
                name: "Flow",
                description: "",
                status: .draft,
                source: .manual,
                nodes: [
                    WorkflowNode(
                        id: "node-start",
                        type: .triggerManual,
                        title: "Start",
                        position: WorkflowPosition(x: 120, y: 180),
                        status: .ready
                    ),
                    WorkflowNode(
                        id: "node-agent",
                        type: .agentStep,
                        title: "Agent",
                        position: WorkflowPosition(x: 360, y: 180),
                        status: .ready
                    )
                ],
                edges: [edge],
                createdAt: Date(),
                updatedAt: Date()
            )
        ]
        vm.selectedWorkflowID = "wf-1"
        vm.previewPlan = WorkflowPreviewPlan(
            nodes: [
                WorkflowPreviewNode(
                    nodeID: "node-agent",
                    title: "Agent",
                    action: AppAgentAction(type: "run_executor")
                )
            ],
            blocked: []
        )

        #expect(vm.isPreviewActive(edge: edge))
    }

    @MainActor
    @Test("delete selected workflow removes it and selects next workflow")
    func deleteSelectedWorkflowSelectsNext() async {
        let recorder = WorkflowMockURLProtocol.Recorder()
        recorder.responses["/api/workflows/wf-1"] = #"{"status":"deleted","id":"wf-1"}"#.data(using: .utf8)!
        let client = APIClient(baseURL: "http://lazy-tool.test", session: workflowMockSession(recorder: recorder))
        let vm = WorkflowViewModel(apiClient: client)
        vm.workflows = [
            workflowFixture(id: "wf-1", name: "First"),
            workflowFixture(id: "wf-2", name: "Second"),
            workflowFixture(id: "wf-3", name: "Third")
        ]
        vm.selectedWorkflowID = "wf-1"
        vm.selectedNodeID = "node-wf-1"
        vm.previewPlan = WorkflowPreviewPlan(nodes: [], blocked: [])

        await vm.deleteWorkflow(id: "wf-1")

        #expect(recorder.methods["/api/workflows/wf-1"] == "DELETE")
        #expect(vm.workflows.map(\.id) == ["wf-2", "wf-3"])
        #expect(vm.selectedWorkflowID == "wf-2")
        #expect(vm.selectedNodeID == "node-wf-2")
        #expect(vm.previewPlan == nil)
        #expect(vm.errorMessage == nil)
    }

    @MainActor
    @Test("delete last workflow clears workflow selection")
    func deleteLastWorkflowClearsSelection() async {
        let recorder = WorkflowMockURLProtocol.Recorder()
        recorder.responses["/api/workflows/wf-1"] = #"{"status":"deleted","id":"wf-1"}"#.data(using: .utf8)!
        let client = APIClient(baseURL: "http://lazy-tool.test", session: workflowMockSession(recorder: recorder))
        let vm = WorkflowViewModel(apiClient: client)
        vm.workflows = [workflowFixture(id: "wf-1", name: "Only")]
        vm.selectedWorkflowID = "wf-1"
        vm.selectedNodeID = "node-wf-1"
        vm.previewPlan = WorkflowPreviewPlan(nodes: [], blocked: [])

        await vm.deleteWorkflow(id: "wf-1")

        #expect(vm.workflows.isEmpty)
        #expect(vm.selectedWorkflowID == nil)
        #expect(vm.selectedNodeID == nil)
        #expect(vm.previewPlan == nil)
        #expect(vm.errorMessage == nil)
    }
}

@Suite("Workflow Run Canvas UI Tests")
struct WorkflowRunCanvasUITests {
    @Test("run node status exposes Chinese pill metadata")
    func runNodeStatusExposesPillMetadata() {
        #expect(WorkflowRunNodeStatus.pending.label == "等待")
        #expect(WorkflowRunNodeStatus.running.label == "运行中")
        #expect(WorkflowRunNodeStatus.waiting.label == "待确认")
        #expect(WorkflowRunNodeStatus.succeeded.label == "完成")
        #expect(WorkflowRunNodeStatus.failed.label == "失败")
        #expect(WorkflowRunNodeStatus.blocked.label == "阻塞")
        #expect(WorkflowRunNodeStatus.skipped.label == "跳过")
        #expect(WorkflowRunNodeStatus.cancelled.label == "取消")

        #expect(!WorkflowRunNodeStatus.succeeded.icon.isEmpty)
        _ = WorkflowRunNodeStatus.failed.color
    }

    @Test("run toolbar labels include time status and completed count")
    func runToolbarLabelsIncludeTimeStatusAndCompletedCount() throws {
        let run = try workflowRunFixture(
            id: "run-1",
            status: "running",
            nodeStatuses: ["succeeded", "skipped", "running"],
            createdAt: "2026-06-10T08:15:00Z"
        )

        let label = WorkflowRunToolbarView.menuLabel(for: run, timeZone: TimeZone(secondsFromGMT: 0)!)

        #expect(label.contains("08:15"))
        #expect(label.contains("运行中"))
        #expect(label.contains("2/3"))
    }

    @Test("run toolbar only offers cancel for active runs")
    func runToolbarOnlyCancelsActiveRuns() {
        #expect(WorkflowRunStatus.queued.isCancelable)
        #expect(WorkflowRunStatus.running.isCancelable)
        #expect(WorkflowRunStatus.waiting.isCancelable)
        #expect(!WorkflowRunStatus.succeeded.isCancelable)
        #expect(!WorkflowRunStatus.failed.isCancelable)
        #expect(!WorkflowRunStatus.blocked.isCancelable)
        #expect(!WorkflowRunStatus.cancelled.isCancelable)
    }

    @MainActor
    @Test("clear selected workflow run exits run inspection")
    func clearSelectedWorkflowRunExitsRunInspection() {
        let vm = WorkflowViewModel(apiClient: APIClient(baseURL: "http://localhost:9999"))
        vm.selectedRunID = "run-1"

        vm.clearSelectedWorkflowRun()

        #expect(vm.selectedRunID == nil)
    }

    @Test("run inspector uses snapshot node config")
    func runInspectorUsesSnapshotNodeConfig() throws {
        let liveNode = WorkflowNode(
            id: "node-agent",
            type: .agentStep,
            title: "Live Agent",
            position: WorkflowPosition(x: 120, y: 180),
            status: .ready,
            config: ["prompt": .string("live")]
        )
        let run = try workflowRunFixtureWithSnapshotNode(
            nodeID: "node-agent",
            config: ["prompt": "snapshot"]
        )

        let inspectorNode = workflowNodeForRunInspector(liveNode: liveNode, run: run)

        #expect(inspectorNode.config["prompt"] == .string("snapshot"))
    }
}

private func workflowFixture(id: String, name: String) -> Workflow {
    let now = Date(timeIntervalSince1970: 1_700_000_000)
    return Workflow(
        id: id,
        name: name,
        description: "",
        status: .draft,
        source: .manual,
        nodes: [
            WorkflowNode(
                id: "node-\(id)",
                type: .triggerManual,
                title: "Start \(name)",
                position: WorkflowPosition(x: 120, y: 180),
                status: .ready
            )
        ],
        edges: [],
        createdAt: now,
        updatedAt: now
    )
}

private func workflowRunFixture(
    id: String,
    status: String,
    nodeStatuses: [String],
    createdAt: String
) throws -> WorkflowRun {
    let nodes = nodeStatuses.enumerated().map { index, nodeStatus in
        """
        {
          "run_id":"\(id)",
          "node_id":"node-\(index)",
          "title":"Node \(index)",
          "type":"agent.step",
          "status":"\(nodeStatus)",
          "input":{"query":"task"},
          "output":{"answer":"result \(index)"},
          "logs":["log \(index)"]
        }
        """
    }.joined(separator: ",")

    let json = """
    {
      "id":"\(id)",
      "workflow_id":"workflow-1",
      "status":"\(status)",
      "trigger":"manual",
      "workflow_snapshot":{
        "id":"workflow-1",
        "name":"Flow",
        "description":"",
        "status":"draft",
        "source":"manual",
        "nodes":[],
        "edges":[],
        "created_at":"2026-06-10T00:00:00Z",
        "updated_at":"2026-06-10T00:00:00Z"
      },
      "nodes":[\(nodes)],
      "events":[],
      "created_at":"\(createdAt)"
    }
    """.data(using: .utf8)!

    return try JSONDecoder.lazyTool.decode(WorkflowRun.self, from: json)
}

private func workflowRunFixtureWithSnapshotNode(nodeID: String, config: [String: String]) throws -> WorkflowRun {
    let configJSON = config
        .map { #""\#($0.key)":"\#($0.value)""# }
        .sorted()
        .joined(separator: ",")
    let json = """
    {
      "id":"run-1",
      "workflow_id":"workflow-1",
      "status":"succeeded",
      "trigger":"manual",
      "workflow_snapshot":{
        "id":"workflow-1",
        "name":"Flow",
        "description":"",
        "status":"draft",
        "source":"manual",
        "nodes":[{
          "id":"\(nodeID)",
          "type":"agent.step",
          "title":"Snapshot Agent",
          "summary":"",
          "position":{"x":120,"y":180},
          "status":"ready",
          "config":{\(configJSON)}
        }],
        "edges":[],
        "created_at":"2026-06-10T00:00:00Z",
        "updated_at":"2026-06-10T00:00:00Z"
      },
      "nodes":[{
        "run_id":"run-1",
        "node_id":"\(nodeID)",
        "title":"Snapshot Agent",
        "type":"agent.step",
        "status":"succeeded"
      }],
      "events":[],
      "created_at":"2026-06-10T00:00:00Z"
    }
    """.data(using: .utf8)!

    return try JSONDecoder.lazyTool.decode(WorkflowRun.self, from: json)
}

private func workflowMockSession(recorder: WorkflowMockURLProtocol.Recorder) -> URLSession {
    WorkflowMockURLProtocol.register(recorder)
    let configuration = URLSessionConfiguration.ephemeral
    configuration.protocolClasses = [WorkflowMockURLProtocol.self]
    configuration.httpAdditionalHeaders = ["X-Workflow-Test-Recorder": recorder.id]
    return URLSession(configuration: configuration)
}

private final class WorkflowMockURLProtocol: URLProtocol {
    final class Recorder: @unchecked Sendable {
        let id = UUID().uuidString
        var responses: [String: Data] = [:]
        var statusCodes: [String: Int] = [:]
        var methods: [String: String] = [:]
    }

    private static var recorders: [String: Recorder] = [:]
    private static let lock = NSLock()

    override class func canInit(with request: URLRequest) -> Bool { true }
    override class func canonicalRequest(for request: URLRequest) -> URLRequest { request }

    override func startLoading() {
        guard let url = request.url,
              let recorderID = request.value(forHTTPHeaderField: "X-Workflow-Test-Recorder"),
              let recorder = Self.recorder(id: recorderID) else {
            client?.urlProtocol(self, didFailWithError: APIClientError.invalidResponse)
            return
        }
        recorder.methods[url.path] = request.httpMethod
        let data = recorder.responses[url.path] ?? Data()
        let statusCode = recorder.statusCodes[url.path] ?? 200
        let response = HTTPURLResponse(
            url: url,
            statusCode: statusCode,
            httpVersion: nil,
            headerFields: ["Content-Type": "application/json"]
        )!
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
