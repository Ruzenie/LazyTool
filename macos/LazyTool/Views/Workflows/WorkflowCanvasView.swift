import SwiftUI

public struct WorkflowCanvasView: View {
    @Bindable public var viewModel: WorkflowViewModel
    @State private var canvasState = WorkflowCanvasState()
    @State private var isInspectorVisible = false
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
                    .transition(.move(edge: .trailing).combined(with: .opacity))
                    .shadow(color: Color.black.opacity(0.08), radius: 18, x: -6, y: 0)
            }
        }
        .background(Theme.workspace)
    }

    private var canvas: some View {
        GeometryReader { proxy in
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
                            .gesture(dragGesture(for: node, canvasSize: proxy.size))
                            .onTapGesture {
                                viewModel.selectNode(node.id)
                            }
                    }

                    VStack {
                        Spacer()
                        floatingToolbar
                            .padding(.bottom, 18)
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
        HStack(spacing: 8) {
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
                ForEach(WorkflowNodeCatalog.categories) { category in
                    Section(category.title) {
                        ForEach(category.templates) { template in
                            Button {
                                viewModel.addNode(template: template)
                            } label: {
                                Label(template.title, systemImage: template.icon)
                            }
                        }
                    }
                }
            } label: {
                Label("添加", systemImage: "plus")
            }
            .disabled(viewModel.selectedWorkflow == nil)

            Button {
                withAnimation(.easeInOut(duration: 0.16)) {
                    isInspectorVisible.toggle()
                }
            } label: {
                Label("检查器", systemImage: "sidebar.trailing")
            }
            .disabled(viewModel.selectedWorkflow == nil)
            .help(isInspectorVisible ? "隐藏检查器" : "显示检查器")

            Button(role: .destructive) {
                if let workflow = viewModel.selectedWorkflow {
                    onDeleteWorkflow(workflow)
                }
            } label: {
                Label("删除", systemImage: "trash")
            }
            .disabled(viewModel.selectedWorkflow == nil || viewModel.isSaving)

            Button {
                Task {
                    let actions = await viewModel.runSelectedWorkflowPreview()
                    if !actions.isEmpty {
                        onRunWorkflowActions(actions)
                    }
                }
            } label: {
                Label("运行", systemImage: "play.fill")
            }
            .disabled(viewModel.selectedWorkflow == nil || viewModel.isSaving)

            Button {
                Task { await viewModel.saveSelectedWorkflow() }
            } label: {
                Label("保存", systemImage: "square.and.arrow.down")
            }
            .disabled(viewModel.selectedWorkflow == nil || viewModel.isSaving)
        }
        .buttonStyle(.borderless)
        .controlSize(.small)
        .padding(.horizontal, 12)
        .padding(.vertical, 9)
        .background(.ultraThinMaterial, in: RoundedRectangle(cornerRadius: 14, style: .continuous))
        .overlay {
            RoundedRectangle(cornerRadius: 14, style: .continuous)
                .stroke(Theme.separator.opacity(0.55), lineWidth: Theme.hairline)
        }
    }

    private var inspector: some View {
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

    private func dragGesture(for node: WorkflowNode, canvasSize: CGSize) -> some Gesture {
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
                let clampedPosition = canvasState.clampedNodePosition(nextPosition, in: canvasSize)
                viewModel.updateNodePosition(nodeID: node.id, position: clampedPosition)
                onNodeDrag(node.id, clampedPosition)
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
