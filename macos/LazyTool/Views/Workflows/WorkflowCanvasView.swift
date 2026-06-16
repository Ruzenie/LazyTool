import SwiftUI

public struct WorkflowCanvasView: View {
    @Bindable public var viewModel: WorkflowViewModel
    @State private var canvasState = WorkflowCanvasState()
    @State private var isInspectorVisible = false
    @State private var showAddNodeSheet = false
    @State private var showRunHistorySheet = false
    @Environment(\.scenePhase) private var scenePhase
    private let inspectorToolbarAvoidance: CGFloat = 374

    private var isEdgeAnimationActive: Bool {
        scenePhase == .active && viewModel.selectedRun?.status == .running
    }
    public let onNodeDrag: (String, WorkflowPosition) -> Void
    public let onDeleteWorkflow: (Workflow) -> Void
    public let onRunWorkflowActions: ([AppAgentAction]) -> Void

    public init(
        viewModel: WorkflowViewModel,
        onNodeDrag: @escaping (String, WorkflowPosition) -> Void = { _, _ in },
        onDeleteWorkflow: @escaping (Workflow) -> Void = { _ in },
        onRunWorkflowActions: @escaping ([AppAgentAction]) -> Void = { _ in }
    ) {
        self.viewModel = viewModel
        self.onNodeDrag = onNodeDrag
        self.onDeleteWorkflow = onDeleteWorkflow
        self.onRunWorkflowActions = onRunWorkflowActions
    }

    public var body: some View {
        ZStack(alignment: .trailing) {
            canvas

            if isInspectorVisible {
                inspector
                    .padding(.vertical, 14)
                    .padding(.trailing, Theme.contentPadding)
                    .transition(.move(edge: .trailing).combined(with: .opacity))
                    .shadow(color: Theme.shadowColor(0.08), radius: 18, x: -6, y: 0)
            }
        }
        .frame(maxWidth: .infinity, maxHeight: .infinity)
        .background(Theme.workspace)
        .sheet(isPresented: $showAddNodeSheet) {
            WorkflowAddNodeSheet { template in
                viewModel.addNode(template: template)
                showAddNodeSheet = false
                viewModel.selectNode(viewModel.selectedNodeID)
                withAnimation(.easeInOut(duration: 0.16)) {
                    isInspectorVisible = viewModel.selectedNodeID != nil
                }
            }
            .frame(width: 460, height: 520)
        }
        .sheet(isPresented: $showRunHistorySheet) {
            WorkflowRunHistorySheet(
                runs: viewModel.selectedWorkflowRuns,
                selectedRunID: viewModel.selectedRunID,
                onSelectRun: { id in
                    viewModel.selectWorkflowRun(id)
                },
                onClearRun: {
                    viewModel.clearSelectedWorkflowRun()
                },
                onCancelRun: {
                    Task { await viewModel.cancelSelectedWorkflowRun() }
                }
            )
            .frame(width: 360, height: 480)
        }
        .task {
            await viewModel.loadLLMProviders()
        }
        .onChange(of: viewModel.selectedWorkflowID) { _, _ in
            isInspectorVisible = false
        }
        .onChange(of: viewModel.selectedNodeID) { _, nodeID in
            if nodeID == nil {
                isInspectorVisible = false
            }
        }
    }

    private var canvas: some View {
        GeometryReader { proxy in
            ZStack(alignment: .topLeading) {
                Theme.workspace
                    .contentShape(Rectangle())
                    .onTapGesture {
                        viewModel.selectNode(nil)
                        withAnimation(.easeInOut(duration: 0.16)) {
                            isInspectorVisible = false
                        }
                    }
                    .gesture(canvasPanGesture)

                if let workflow = viewModel.selectedWorkflow {
                    if isEdgeAnimationActive {
                        TimelineView(.animation(minimumInterval: 1.0 / 30.0)) { timeline in
                            edgeCanvas(workflow: workflow, timeline: timeline)
                        }
                        .allowsHitTesting(false)
                    } else {
                        edgeCanvas(workflow: workflow, timeline: nil)
                            .allowsHitTesting(false)
                    }

                    workflowHeader(workflow)
                        .padding(.top, 16)
                        .padding(.leading, Theme.contentPadding)
                        .allowsHitTesting(false)

                    ForEach(workflow.nodes) { node in
                        let point = canvasState.screenPoint(for: node.position)
                        let runNode = selectedRunNode(for: node.id)
                        let portOffset = (WorkflowCanvasState.nodeSize.width / 2) * canvasState.zoomScale
                        WorkflowNodeView(
                            node: node,
                            isSelected: node.id == viewModel.selectedNodeID,
                            previewState: viewModel.previewState(for: node.id),
                            runStatus: runNode?.status,
                            outputSummary: runNode?.outputSummary ?? ""
                        )
                            .scaleEffect(canvasState.zoomScale)
                            .position(x: point.x, y: point.y)
                            .gesture(dragGesture(for: node, canvasSize: proxy.size))
                            .onTapGesture {
                                viewModel.selectNode(node.id)
                                withAnimation(.easeInOut(duration: 0.16)) {
                                    isInspectorVisible = true
                                }
                            }

                        connectionPort(for: node, isTarget: canvasState.pendingConnection?.targetNodeID == node.id)
                            .position(x: point.x + portOffset, y: point.y)
                    }

                    ForEach(workflow.edges) { edge in
                        if let point = edgeDeletePoint(edge: edge, workflow: workflow) {
                            edgeControl(edge: edge)
                                .position(point)
                        }
                    }

                    VStack {
                        Spacer()
                        HStack(alignment: .bottom) {
                            Spacer(minLength: 0)
                            minimap(workflow: workflow, canvasSize: proxy.size)
                                .padding(.trailing, Theme.contentPadding)
                                .padding(.bottom, Theme.contentPadding)
                        }
                    }
                    .allowsHitTesting(false)

                    HStack(alignment: .top) {
                        floatingToolbar
                            .padding(.leading, Theme.contentPadding)
                            .padding(.top, 200)
                        Spacer(minLength: 0)
                    }
                    .frame(maxWidth: .infinity, maxHeight: .infinity)
                } else {
                    EmptyStateView(
                        icon: "point.3.connected.trianglepath.dotted",
                        title: "还没有工作流",
                        message: "从首页生成工作流草案，或在这里新建一个手动工作流。"
                    )
                }
            }
            .simultaneousGesture(canvasMagnificationGesture)
        }
    }

    private var floatingToolbar: some View {
        VStack(spacing: 0) {
            VStack(spacing: 6) {
                toolbarIconButton(icon: "plus.magnifyingglass", help: "放大", disabled: viewModel.selectedWorkflow == nil) {
                    canvasState.zoomIn()
                }
                Text("\(Int(canvasState.zoomScale * 100))%")
                    .font(.system(size: 10, weight: .semibold))
                    .foregroundStyle(Theme.textSecondary)
                    .frame(height: 16)
                toolbarIconButton(icon: "minus.magnifyingglass", help: "缩小", disabled: viewModel.selectedWorkflow == nil) {
                    canvasState.zoomOut()
                }
                toolbarIconButton(icon: "arrow.up.left.and.arrow.down.right", help: "重置画布", disabled: viewModel.selectedWorkflow == nil) {
                    canvasState.resetViewport()
                }
            }
            .padding(.vertical, 10)

            Divider()
                .padding(.horizontal, 10)

            VStack(spacing: 6) {
                toolbarIconButton(icon: "plus", help: "添加节点", disabled: viewModel.selectedWorkflow == nil, isPrimary: true) {
                    showAddNodeSheet = true
                }
                toolbarIconButton(icon: "play.fill", help: "运行工作流", disabled: viewModel.selectedWorkflow == nil || viewModel.isSaving || viewModel.isStartingRun) {
                    Task { await viewModel.startSelectedWorkflowRun() }
                }
                toolbarIconButton(icon: "square.and.arrow.down", help: "保存工作流", disabled: viewModel.selectedWorkflow == nil || viewModel.isSaving) {
                    Task { await viewModel.saveSelectedWorkflow() }
                }
                toolbarIconButton(icon: "trash", help: "删除工作流", disabled: viewModel.selectedWorkflow == nil || viewModel.isSaving, role: .destructive) {
                    if let workflow = viewModel.selectedWorkflow {
                        onDeleteWorkflow(workflow)
                    }
                }
            }
            .padding(.vertical, 10)

            Divider()
                .padding(.horizontal, 10)

            VStack(spacing: 6) {
                WorkflowRunToolbarView(
                    runs: viewModel.selectedWorkflowRuns,
                    selectedRunID: viewModel.selectedRunID,
                    onShowHistory: { showRunHistorySheet = true }
                )
            }
            .padding(.vertical, 10)
        }
        .frame(width: 52)
        .background(.ultraThinMaterial)
        .clipShape(RoundedRectangle(cornerRadius: 14, style: .continuous))
        .overlay {
            RoundedRectangle(cornerRadius: 14, style: .continuous)
                .stroke(Theme.separator.opacity(0.5), lineWidth: Theme.hairline)
        }
    }

    private func toolbarIconButton(
        icon: String,
        help: String,
        disabled: Bool = false,
        isPrimary: Bool = false,
        role: ButtonRole? = nil,
        action: @escaping () -> Void
    ) -> some View {
        Button(role: role) {
            action()
        } label: {
            Image(systemName: icon)
                .font(.system(size: 15, weight: .medium))
                .foregroundStyle(isPrimary ? Theme.onPrimary : (role == .destructive ? Theme.danger : Theme.textSecondary))
                .frame(width: 32, height: 32)
                .background(isPrimary ? Theme.primary : Theme.hoverBackground.opacity(0.4))
                .clipShape(RoundedRectangle(cornerRadius: 8, style: .continuous))
        }
        .buttonStyle(.plain)
        .disabled(disabled)
        .help(help)
    }

    @ViewBuilder
    private func workflowHeader(_ workflow: Workflow) -> some View {
        let name = workflow.name.trimmingCharacters(in: .whitespacesAndNewlines)
        if !name.isEmpty {
            VStack(alignment: .leading, spacing: 4) {
                Text(name)
                    .font(.system(size: 18, weight: .semibold))
                    .foregroundStyle(Theme.textPrimary)
                    .lineLimit(1)

                if !workflow.description.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty {
                    Text(workflow.description)
                        .font(.system(size: 12))
                        .foregroundStyle(Theme.textSecondary)
                        .lineLimit(2)
                        .fixedSize(horizontal: false, vertical: true)
                }
            }
            .frame(maxWidth: 460, alignment: .leading)
        }
    }

    @ViewBuilder
    private var inspector: some View {
        if let selectedNode = viewModel.selectedNode,
           let runNode = selectedRunNode(for: selectedNode.id) {
            WorkflowRunInspectorView(
                workflowNode: workflowNodeForRunInspector(liveNode: selectedNode, run: viewModel.selectedRun),
                runNode: runNode,
                onResume: { approved, comment in
                    Task {
                        await viewModel.resumeSelectedRunNode(
                            nodeID: selectedNode.id,
                            approved: approved,
                            comment: comment
                        )
                    }
                },
                onRetry: {
                    Task { await viewModel.retrySelectedRunNode(nodeID: selectedNode.id) }
                }
            )
        } else {
            WorkflowInspectorView(
                workflow: viewModel.selectedWorkflow,
                node: viewModel.selectedNode,
                llmProviders: viewModel.llmProviders,
                onUpdateWorkflowName: { name in
                    viewModel.updateSelectedWorkflowName(name)
                },
                onUpdateWorkflowDescription: { description in
                    viewModel.updateSelectedWorkflowDescription(description)
                },
                onUpdateNodeTitle: { title in
                    guard let nodeID = viewModel.selectedNodeID else { return }
                    viewModel.updateNodeTitle(nodeID: nodeID, title: title)
                },
                onUpdateNodeSummary: { summary in
                    guard let nodeID = viewModel.selectedNodeID else { return }
                    viewModel.updateNodeSummary(nodeID: nodeID, summary: summary)
                },
                canDeleteNode: viewModel.canDeleteSelectedNode,
                onDeleteNode: {
                    withAnimation(.easeInOut(duration: 0.16)) {
                        viewModel.deleteSelectedNode()
                        isInspectorVisible = viewModel.selectedNodeID != nil
                    }
                }
            ) { key, value in
                guard let nodeID = viewModel.selectedNodeID else { return }
                viewModel.updateNodeConfig(nodeID: nodeID, key: key, value: value)
            }
        }
    }

    private func selectedRunNode(for nodeID: String) -> WorkflowRunNode? {
        viewModel.selectedRun?.nodes.first { $0.nodeID == nodeID }
    }

    private func dragGesture(for node: WorkflowNode, canvasSize: CGSize) -> some Gesture {
        DragGesture(minimumDistance: 2)
            .onChanged { value in
                viewModel.selectNode(node.id)
                isInspectorVisible = true
                if canvasState.activeNodeDrag?.nodeID != node.id {
                    canvasState.activeNodeDrag = ActiveNodeDrag(nodeID: node.id, startPosition: node.position)
                }
                guard let activeDrag = canvasState.activeNodeDrag else { return }
                let nextPosition = canvasState.nodePosition(
                    start: activeDrag.startPosition,
                    translation: value.translation
                )
                let clampedPosition = canvasState.clampedNodePosition(nextPosition, in: canvasSize)
                viewModel.updateNodePosition(nodeID: node.id, position: clampedPosition)
                onNodeDrag(node.id, clampedPosition)
            }
            .onEnded { _ in
                if let current = viewModel.selectedWorkflow?.nodes.first(where: { $0.id == node.id })?.position {
                    let snapped = canvasState.snapped(current)
                    viewModel.updateNodePosition(nodeID: node.id, position: snapped)
                    onNodeDrag(node.id, snapped)
                }
                canvasState.activeNodeDrag = nil
            }
    }

    private func connectionPort(for node: WorkflowNode, isTarget: Bool) -> some View {
        Circle()
            .fill(isTarget ? Theme.success : Theme.primary)
            .frame(width: 11, height: 11)
            .overlay {
                Circle().stroke(Color.white.opacity(0.92), lineWidth: 1.5)
            }
            .shadow(color: Theme.shadowColor(0.18), radius: 2, x: 0, y: 1)
            .opacity(0.92)
            .contentShape(Circle().inset(by: -6))
            .gesture(connectionPortGesture(for: node))
            .help("从这里拖拽以连接到另一个节点")
    }

    private func connectionPortGesture(for node: WorkflowNode) -> some Gesture {
        DragGesture(minimumDistance: 1)
            .onChanged { value in
                let start = portPoint(for: node)
                let current = CGPoint(
                    x: start.x + value.translation.width,
                    y: start.y + value.translation.height
                )
                let nodes = viewModel.selectedWorkflow?.nodes ?? []
                let hovered = canvasState.nodeID(at: current, among: nodes)
                canvasState.pendingConnection = PendingConnection(
                    sourceNodeID: node.id,
                    currentPoint: current,
                    targetNodeID: hovered == node.id ? nil : hovered
                )
            }
            .onEnded { _ in
                if let pending = canvasState.pendingConnection, let target = pending.targetNodeID {
                    viewModel.connectNodes(from: pending.sourceNodeID, to: target)
                }
                canvasState.pendingConnection = nil
            }
    }

    private func portPoint(for node: WorkflowNode) -> CGPoint {
        let center = canvasState.screenPoint(for: node.position)
        let half = (WorkflowCanvasState.nodeSize.width / 2) * canvasState.zoomScale
        return CGPoint(x: center.x + half, y: center.y)
    }

    private func edgeDeletePoint(edge: WorkflowEdge, workflow: Workflow) -> CGPoint? {
        guard let source = workflow.nodes.first(where: { $0.id == edge.sourceNodeID }),
              let target = workflow.nodes.first(where: { $0.id == edge.targetNodeID }) else { return nil }
        let sourceCenter = canvasState.screenPoint(for: source.position)
        let targetCenter = canvasState.screenPoint(for: target.position)
        let halfNodeWidth = (WorkflowCanvasState.nodeSize.width / 2) * canvasState.zoomScale
        return CGPoint(
            x: (sourceCenter.x + halfNodeWidth + targetCenter.x - halfNodeWidth) / 2,
            y: (sourceCenter.y + targetCenter.y) / 2
        )
    }

    private func edgeControl(edge: WorkflowEdge) -> some View {
        HStack(spacing: 4) {
            LTTextInput("label", text: Binding(
                get: { currentEdgeLabel(edge.id) },
                set: { viewModel.updateEdgeLabel(id: edge.id, label: $0) }
            ), width: 48, height: 20, alignment: .center)
            .font(.system(size: 9, weight: .medium))
            .help("分支标签: true/false/default 或自定义 switch case")

            Button {
                viewModel.removeEdge(id: edge.id)
            } label: {
                Image(systemName: "xmark")
                    .font(.system(size: 7, weight: .bold))
                    .foregroundStyle(Theme.onPrimary)
                    .frame(width: 13, height: 13)
                    .background(Theme.danger.opacity(0.9), in: Circle())
            }
            .buttonStyle(.plain)
            .help("删除连线")
        }
        .padding(.horizontal, 5)
        .padding(.vertical, 3)
        .background(.ultraThinMaterial, in: Capsule())
        .overlay {
            Capsule().stroke(Theme.separator.opacity(0.45), lineWidth: Theme.hairline)
        }
        .shadow(color: Theme.shadowColor(0.12), radius: 3, x: 0, y: 1)
    }

    private func currentEdgeLabel(_ edgeID: String) -> String {
        viewModel.selectedWorkflow?.edges.first(where: { $0.id == edgeID })?.label ?? ""
    }

    private func minimap(workflow: Workflow, canvasSize: CGSize) -> some View {
        let size = CGSize(width: 132, height: 88)
        let bounds = WorkflowCanvasState.nodesBounds(workflow.nodes)
        let transform = WorkflowCanvasState.minimapTransform(bounds: bounds, size: size, padding: 10)
        return ZStack(alignment: .topLeading) {
            RoundedRectangle(cornerRadius: 12, style: .continuous)
                .fill(.thinMaterial.opacity(0.76))
            RoundedRectangle(cornerRadius: 10, style: .continuous)
                .fill(Theme.workspace.opacity(0.24))
                .padding(4)
            RoundedRectangle(cornerRadius: 12, style: .continuous)
                .stroke(Theme.separator.opacity(0.36), lineWidth: Theme.hairline)
            ForEach(workflow.edges) { edge in
                if let source = workflow.nodes.first(where: { $0.id == edge.sourceNodeID }),
                   let target = workflow.nodes.first(where: { $0.id == edge.targetNodeID }) {
                    Path { path in
                        path.move(to: WorkflowCanvasState.minimapPoint(for: source.position, scale: transform.scale, offset: transform.offset))
                        path.addLine(to: WorkflowCanvasState.minimapPoint(for: target.position, scale: transform.scale, offset: transform.offset))
                    }
                    .stroke(Theme.textTertiary.opacity(0.24), lineWidth: 0.7)
                }
            }
            ForEach(workflow.nodes) { node in
                let point = WorkflowCanvasState.minimapPoint(for: node.position, scale: transform.scale, offset: transform.offset)
                let markerSize = WorkflowCanvasState.minimapNodeMarkerSize(scale: transform.scale)
                RoundedRectangle(cornerRadius: 3, style: .continuous)
                    .fill(minimapNodeColor(node))
                    .overlay {
                        RoundedRectangle(cornerRadius: 3, style: .continuous)
                            .stroke(Color.white.opacity(node.id == viewModel.selectedNodeID ? 0.75 : 0.38), lineWidth: 0.5)
                    }
                    .frame(width: markerSize.width, height: markerSize.height)
                    .position(point)
            }
            let viewport = WorkflowCanvasState.minimapViewportRect(
                canvasSize: canvasSize,
                panOffset: canvasState.panOffset,
                zoomScale: canvasState.zoomScale,
                transform: transform,
                minimapSize: size
            )
            RoundedRectangle(cornerRadius: 5, style: .continuous)
                .stroke(Theme.primary.opacity(0.34), style: StrokeStyle(lineWidth: 0.8, dash: [3, 4]))
                .background(
                    RoundedRectangle(cornerRadius: 5, style: .continuous)
                        .fill(Theme.primary.opacity(0.025))
                )
                .frame(width: max(6, viewport.width), height: max(6, viewport.height))
                .position(x: viewport.midX, y: viewport.midY)
        }
        .frame(width: size.width, height: size.height)
        .opacity(workflow.nodes.isEmpty ? 0 : 1)
    }

    private func minimapNodeColor(_ node: WorkflowNode) -> Color {
        if node.id == viewModel.selectedNodeID {
            return Theme.primary.opacity(0.86)
        }
        switch node.status {
        case .ready:
            return Theme.textSecondary.opacity(0.46)
        case .needsConfig:
            return Theme.warning.opacity(0.55)
        case .unsupported:
            return Theme.textTertiary.opacity(0.34)
        }
    }

    private var canvasPanGesture: some Gesture {
        DragGesture(minimumDistance: 3)
            .onChanged { value in
                if canvasState.activePanDrag == nil {
                    canvasState.activePanDrag = ActivePanDrag(startOffset: canvasState.panOffset)
                }
                guard let activePanDrag = canvasState.activePanDrag else { return }
                canvasState.panOffset = canvasState.panOffset(
                    start: activePanDrag.startOffset,
                    translation: value.translation
                )
            }
            .onEnded { _ in
                canvasState.activePanDrag = nil
            }
    }

    private var canvasMagnificationGesture: some Gesture {
        MagnificationGesture()
            .onChanged { value in
                if canvasState.activeZoomStart == nil {
                    canvasState.activeZoomStart = canvasState.zoomScale
                }
                guard let startZoom = canvasState.activeZoomStart else { return }
                canvasState.setZoom(canvasState.zoomScale(start: startZoom, magnification: value))
            }
            .onEnded { _ in
                canvasState.activeZoomStart = nil
            }
    }

    @ViewBuilder
    private func edgeCanvas(workflow: Workflow, timeline: TimelineViewDefaultContext?) -> some View {
        Canvas { context, _ in
            let phase: Double
            if let timeline {
                phase = timeline.date.timeIntervalSinceReferenceDate
                    .truncatingRemainder(dividingBy: 1.6) * 24
            } else {
                phase = 0
            }
            drawEdges(context: context, workflow: workflow, animationPhase: phase)
            if let pending = canvasState.pendingConnection {
                drawPendingConnection(context: context, workflow: workflow, pending: pending)
            }
        }
    }

    private func drawEdges(context: GraphicsContext, workflow: Workflow, animationPhase: Double) {
        for edge in workflow.edges {
            guard let source = workflow.nodes.first(where: { $0.id == edge.sourceNodeID }),
                  let target = workflow.nodes.first(where: { $0.id == edge.targetNodeID }) else { continue }

            let sourceCenter = canvasState.screenPoint(for: source.position)
            let targetCenter = canvasState.screenPoint(for: target.position)
            let halfNodeWidth = (WorkflowCanvasState.nodeSize.width / 2) * canvasState.zoomScale
            let sourcePoint = CGPoint(x: sourceCenter.x + halfNodeWidth, y: sourceCenter.y)
            let targetPoint = CGPoint(x: targetCenter.x - halfNodeWidth, y: targetCenter.y)
            let controlOffset = max(56, abs(targetPoint.x - sourcePoint.x) * 0.42)
            let isActive = viewModel.isPreviewActive(edge: edge)
            let isBlocked = viewModel.previewState(for: source.id)?.isBlocked == true
                || viewModel.previewState(for: target.id)?.isBlocked == true
            let lineColor = edgeColor(isActive: isActive, isBlocked: isBlocked)
            let baseLineWidth = isActive || isBlocked ? 2.0 : 1.15
            let flowLineWidth = isActive || isBlocked ? 1.8 : 1.05

            var path = Path()
            path.move(to: sourcePoint)
            path.addCurve(
                to: targetPoint,
                control1: CGPoint(x: sourcePoint.x + controlOffset, y: sourcePoint.y),
                control2: CGPoint(x: targetPoint.x - controlOffset, y: targetPoint.y)
            )

            context.stroke(
                path,
                with: .color(lineColor.opacity(isActive || isBlocked ? 0.38 : 0.22)),
                style: StrokeStyle(lineWidth: baseLineWidth, lineCap: .round, lineJoin: .round)
            )
            context.stroke(
                path,
                with: .color(lineColor.opacity(isActive || isBlocked ? 0.88 : 0.38)),
                style: StrokeStyle(
                    lineWidth: flowLineWidth,
                    lineCap: .round,
                    lineJoin: .round,
                    dash: [7, 11],
                    dashPhase: -animationPhase
                )
            )
            drawArrowhead(context: context, at: targetPoint, color: lineColor.opacity(isActive || isBlocked ? 0.86 : 0.5))
        }
    }

    private func drawPendingConnection(context: GraphicsContext, workflow: Workflow, pending: PendingConnection) {
        guard let source = workflow.nodes.first(where: { $0.id == pending.sourceNodeID }) else { return }
        let sourceCenter = canvasState.screenPoint(for: source.position)
        let half = (WorkflowCanvasState.nodeSize.width / 2) * canvasState.zoomScale
        let start = CGPoint(x: sourceCenter.x + half, y: sourceCenter.y)
        let end = pending.currentPoint
        let controlOffset = max(56, abs(end.x - start.x) * 0.42)

        var path = Path()
        path.move(to: start)
        path.addCurve(
            to: end,
            control1: CGPoint(x: start.x + controlOffset, y: start.y),
            control2: CGPoint(x: end.x - controlOffset, y: end.y)
        )
        let color = pending.targetNodeID != nil ? Theme.success : Theme.primary
        context.stroke(
            path,
            with: .color(color.opacity(0.9)),
            style: StrokeStyle(lineWidth: 2, lineCap: .round, lineJoin: .round, dash: [5, 6])
        )
        drawArrowhead(context: context, at: end, color: color.opacity(0.9))
    }

    private func drawArrowhead(context: GraphicsContext, at point: CGPoint, color: Color) {
        var arrow = Path()
        arrow.move(to: point)
        arrow.addLine(to: CGPoint(x: point.x - 7, y: point.y - 4))
        arrow.addLine(to: CGPoint(x: point.x - 7, y: point.y + 4))
        arrow.closeSubpath()
        context.fill(arrow, with: .color(color))
    }

    private func edgeColor(isActive: Bool, isBlocked: Bool) -> Color {
        if isBlocked {
            return Theme.warning
        }
        if isActive {
            return Theme.primary
        }
        return Theme.textTertiary
    }
}

private extension WorkflowNodePreviewState {
    var isBlocked: Bool {
        if case .blocked = self {
            return true
        }
        return false
    }
}

func workflowNodeForRunInspector(liveNode: WorkflowNode, run: WorkflowRun?) -> WorkflowNode {
    run?.workflowSnapshot.nodes.first { $0.id == liveNode.id } ?? liveNode
}
