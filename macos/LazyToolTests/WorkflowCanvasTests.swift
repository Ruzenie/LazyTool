import Testing
import Foundation
import CoreGraphics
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
