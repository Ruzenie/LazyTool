import SwiftUI

public struct WorkflowCanvasView: View {
    @Bindable public var viewModel: WorkflowViewModel
    @State private var canvasState = WorkflowCanvasState()
    public let onNodeDrag: (String, WorkflowPosition) -> Void
    public let onDeleteWorkflow: (Workflow) -> Void

    public init(
        viewModel: WorkflowViewModel,
        onNodeDrag: @escaping (String, WorkflowPosition) -> Void = { _, _ in },
        onDeleteWorkflow: @escaping (Workflow) -> Void = { _ in }
    ) {
        self.viewModel = viewModel
        self.onNodeDrag = onNodeDrag
        self.onDeleteWorkflow = onDeleteWorkflow
    }

    public var body: some View {
        HStack(spacing: 0) {
            VStack(spacing: 0) {
                toolbar
                canvas
            }
            WorkflowInspectorView(
                workflow: viewModel.selectedWorkflow,
                node: viewModel.selectedNode,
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
                }
            ) { key, value in
                guard let nodeID = viewModel.selectedNodeID else { return }
                viewModel.updateNodeConfig(nodeID: nodeID, key: key, value: value)
            }
        }
        .background(Theme.workspace)
    }

    private var toolbar: some View {
        HStack(spacing: 8) {
            VStack(alignment: .leading, spacing: 2) {
                Text(viewModel.selectedWorkflow?.name ?? "工作流")
                    .font(Theme.pageTitleFont())
                    .foregroundStyle(Theme.textPrimary)
                    .lineLimit(1)
                Text(toolbarSubtitle)
                    .font(Theme.metadataFont())
                    .foregroundStyle(Theme.textTertiary)
                    .lineLimit(1)
            }

            Spacer()

            HStack(spacing: 4) {
                Button {
                    canvasState.zoomOut()
                } label: {
                    Image(systemName: "minus.magnifyingglass")
                }
                .help("缩小")

                Button {
                    canvasState.resetViewport()
                } label: {
                    Text("\(Int(canvasState.zoomScale * 100))%")
                        .font(.system(size: 11, weight: .medium))
                        .frame(minWidth: 42)
                }
                .help("重置画布")

                Button {
                    canvasState.zoomIn()
                } label: {
                    Image(systemName: "plus.magnifyingglass")
                }
                .help("放大")
            }
            .disabled(viewModel.selectedWorkflow == nil)

            Menu {
                ForEach(WorkflowNodeType.canvasAddableTypes, id: \.self) { type in
                    Button(type.canvasLabel) {
                        viewModel.addNode(type: type)
                    }
                }
            } label: {
                Label("添加节点", systemImage: "plus")
            }
            .disabled(viewModel.selectedWorkflow == nil)

            Button(role: .destructive) {
                if let workflow = viewModel.selectedWorkflow {
                    onDeleteWorkflow(workflow)
                }
            } label: {
                Label("删除", systemImage: "trash")
            }
            .disabled(viewModel.selectedWorkflow == nil || viewModel.isSaving)

            Button {
                Task { await viewModel.previewSelectedWorkflow() }
            } label: {
                Label("预览", systemImage: "doc.text.magnifyingglass")
            }
            .disabled(viewModel.selectedWorkflow == nil)

            Button {
                Task { await viewModel.saveSelectedWorkflow() }
            } label: {
                Label("保存", systemImage: "square.and.arrow.down")
            }
            .disabled(viewModel.selectedWorkflow == nil || viewModel.isSaving)
        }
        .buttonStyle(.bordered)
        .controlSize(.small)
        .padding(.horizontal, 16)
        .padding(.vertical, 12)
        .background(Theme.panelBackground)
        .overlay(alignment: .bottom) {
            Rectangle()
                .fill(Theme.separator)
                .frame(height: Theme.hairline)
        }
    }

    private var canvas: some View {
        ZStack(alignment: .topLeading) {
            Theme.workspace
                .contentShape(Rectangle())
                .gesture(canvasPanGesture)

            if let workflow = viewModel.selectedWorkflow {
                Canvas { context, _ in
                    drawEdges(context: context, workflow: workflow)
                }
                .allowsHitTesting(false)

                ForEach(workflow.nodes) { node in
                    let point = canvasState.screenPoint(for: node.position)
                    WorkflowNodeView(node: node, isSelected: node.id == viewModel.selectedNodeID)
                        .scaleEffect(canvasState.zoomScale)
                        .position(x: point.x, y: point.y)
                        .gesture(dragGesture(for: node))
                        .onTapGesture {
                            viewModel.selectNode(node.id)
                        }
                }

                VStack {
                    Spacer()
                    HStack {
                        WorkflowPreviewPanel(plan: viewModel.previewPlan)
                            .frame(width: 320)
                        Spacer()
                    }
                    .padding(16)
                }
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

    private var toolbarSubtitle: String {
        guard let workflow = viewModel.selectedWorkflow else {
            return "保存草案，手动预览可执行动作"
        }
        return "\(workflow.nodes.count) 个节点 · \(workflow.previewableActionCount) 个可预览动作"
    }

    private func dragGesture(for node: WorkflowNode) -> some Gesture {
        DragGesture(minimumDistance: 2)
            .onChanged { value in
                viewModel.selectNode(node.id)
                if canvasState.activeNodeDrag?.nodeID != node.id {
                    canvasState.activeNodeDrag = ActiveNodeDrag(nodeID: node.id, startPosition: node.position)
                }
                guard let activeDrag = canvasState.activeNodeDrag else { return }
                let nextPosition = canvasState.nodePosition(
                    start: activeDrag.startPosition,
                    translation: value.translation
                )
                viewModel.updateNodePosition(nodeID: node.id, position: nextPosition)
                onNodeDrag(node.id, nextPosition)
            }
            .onEnded { _ in
                canvasState.activeNodeDrag = nil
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

    private func drawEdges(context: GraphicsContext, workflow: Workflow) {
        for edge in workflow.edges {
            guard let source = workflow.nodes.first(where: { $0.id == edge.sourceNodeID }),
                  let target = workflow.nodes.first(where: { $0.id == edge.targetNodeID }) else { continue }

            let sourceCenter = canvasState.screenPoint(for: source.position)
            let targetCenter = canvasState.screenPoint(for: target.position)
            let halfNodeWidth = 95 * canvasState.zoomScale
            let sourcePoint = CGPoint(x: sourceCenter.x + halfNodeWidth, y: sourceCenter.y)
            let targetPoint = CGPoint(x: targetCenter.x - halfNodeWidth, y: targetCenter.y)
            let controlOffset = max(56, abs(targetPoint.x - sourcePoint.x) * 0.42)

            var path = Path()
            path.move(to: sourcePoint)
            path.addCurve(
                to: targetPoint,
                control1: CGPoint(x: sourcePoint.x + controlOffset, y: sourcePoint.y),
                control2: CGPoint(x: targetPoint.x - controlOffset, y: targetPoint.y)
            )

            context.stroke(path, with: .color(Theme.textTertiary.opacity(0.42)), lineWidth: 1.2)
            drawArrowhead(context: context, at: targetPoint)
        }
    }

    private func drawArrowhead(context: GraphicsContext, at point: CGPoint) {
        var arrow = Path()
        arrow.move(to: point)
        arrow.addLine(to: CGPoint(x: point.x - 7, y: point.y - 4))
        arrow.addLine(to: CGPoint(x: point.x - 7, y: point.y + 4))
        arrow.closeSubpath()
        context.fill(arrow, with: .color(Theme.textTertiary.opacity(0.5)))
    }
}

private extension WorkflowNodeType {
    static var canvasAddableTypes: [WorkflowNodeType] {
        [.agentStep, .searchStep, .automationAction, .humanConfirm, .conditionIf, .outputNotify]
    }

    var canvasLabel: String {
        switch self {
        case .triggerManual: return "手动触发"
        case .conditionIf: return "条件判断"
        case .automationAction: return "自动化动作"
        case .agentStep: return "Agent 处理"
        case .searchStep: return "搜索"
        case .humanConfirm: return "人工确认"
        case .outputNotify: return "通知输出"
        }
    }
}
