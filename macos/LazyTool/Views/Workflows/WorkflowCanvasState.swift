import Foundation
import CoreGraphics

public struct WorkflowCanvasState: Equatable {
    public static let minZoom = 0.5
    public static let maxZoom = 1.8
    public static let zoomStep = 0.12
    public static let nodeSize = CGSize(width: 190, height: 120)
    public static let gridSize: Double = 16

    public var panOffset: CGSize
    public var zoomScale: Double
    public var activeNodeDrag: ActiveNodeDrag?
    public var activePanDrag: ActivePanDrag?
    public var activeZoomStart: Double?
    public var pendingConnection: PendingConnection?

    public init(
        panOffset: CGSize = .zero,
        zoomScale: Double = 1,
        activeNodeDrag: ActiveNodeDrag? = nil,
        activePanDrag: ActivePanDrag? = nil,
        activeZoomStart: Double? = nil,
        pendingConnection: PendingConnection? = nil
    ) {
        self.panOffset = panOffset
        self.zoomScale = Self.clampZoom(zoomScale)
        self.activeNodeDrag = activeNodeDrag
        self.activePanDrag = activePanDrag
        self.activeZoomStart = activeZoomStart
        self.pendingConnection = pendingConnection
    }

    /// Returns the id of the node whose (scaled) rect contains the given screen
    /// point, used to resolve the drop target while dragging a connection.
    public func nodeID(at point: CGPoint, among nodes: [WorkflowNode], nodeSize: CGSize = Self.nodeSize) -> String? {
        let halfWidth = nodeSize.width * zoomScale / 2
        let halfHeight = nodeSize.height * zoomScale / 2
        for node in nodes {
            let center = screenPoint(for: node.position)
            if abs(point.x - center.x) <= halfWidth && abs(point.y - center.y) <= halfHeight {
                return node.id
            }
        }
        return nil
    }

    public func screenPoint(for position: WorkflowPosition) -> CGPoint {
        CGPoint(
            x: position.x * zoomScale + panOffset.width,
            y: position.y * zoomScale + panOffset.height
        )
    }

    public func workflowPosition(for point: CGPoint) -> WorkflowPosition {
        WorkflowPosition(
            x: (point.x - panOffset.width) / zoomScale,
            y: (point.y - panOffset.height) / zoomScale
        )
    }

    public func nodePosition(start: WorkflowPosition, translation: CGSize) -> WorkflowPosition {
        WorkflowPosition(
            x: start.x + translation.width / zoomScale,
            y: start.y + translation.height / zoomScale
        )
    }

    public func clampedNodePosition(
        _ position: WorkflowPosition,
        in canvasSize: CGSize,
        nodeSize: CGSize = Self.nodeSize
    ) -> WorkflowPosition {
        let point = screenPoint(for: position)
        let halfWidth = nodeSize.width * zoomScale / 2
        let halfHeight = nodeSize.height * zoomScale / 2
        let clampedPoint = CGPoint(
            x: Self.clamp(point.x, lower: halfWidth, upper: canvasSize.width - halfWidth),
            y: Self.clamp(point.y, lower: halfHeight, upper: canvasSize.height - halfHeight)
        )
        return workflowPosition(for: clampedPoint)
    }

    public func panOffset(start: CGSize, translation: CGSize) -> CGSize {
        CGSize(width: start.width + translation.width, height: start.height + translation.height)
    }

    /// Snaps a workflow position to the alignment grid, used when a node drag
    /// ends so layouts stay tidy.
    public func snapped(_ position: WorkflowPosition, grid: Double = WorkflowCanvasState.gridSize) -> WorkflowPosition {
        guard grid > 0 else { return position }
        return WorkflowPosition(
            x: (position.x / grid).rounded() * grid,
            y: (position.y / grid).rounded() * grid
        )
    }

    public func zoomScale(start: Double, magnification: Double) -> Double {
        Self.clampZoom(start * magnification)
    }

    public mutating func setZoom(_ value: Double) {
        zoomScale = Self.clampZoom(value)
    }

    public mutating func zoomIn() {
        setZoom(zoomScale + Self.zoomStep)
    }

    public mutating func zoomOut() {
        setZoom(zoomScale - Self.zoomStep)
    }

    public mutating func resetViewport() {
        panOffset = .zero
        zoomScale = 1
        activeNodeDrag = nil
        activePanDrag = nil
        activeZoomStart = nil
    }

    public static func clampZoom(_ value: Double) -> Double {
        min(max(value, minZoom), maxZoom)
    }

    /// Bounding box of all nodes in workflow space, expanded by half a node so
    /// node bodies sit fully inside it. Used to lay out the minimap.
    public static func nodesBounds(_ nodes: [WorkflowNode], nodeSize: CGSize = nodeSize) -> CGRect {
        guard let first = nodes.first else { return .zero }
        var minX = first.position.x
        var minY = first.position.y
        var maxX = first.position.x
        var maxY = first.position.y
        for node in nodes {
            minX = Swift.min(minX, node.position.x)
            minY = Swift.min(minY, node.position.y)
            maxX = Swift.max(maxX, node.position.x)
            maxY = Swift.max(maxY, node.position.y)
        }
        return CGRect(
            x: minX - nodeSize.width / 2,
            y: minY - nodeSize.height / 2,
            width: (maxX - minX) + nodeSize.width,
            height: (maxY - minY) + nodeSize.height
        )
    }

    /// Uniform scale + offset that fits `bounds` (workflow space) centered inside
    /// a minimap of `size`, leaving `padding` on every edge.
    public static func minimapTransform(bounds: CGRect, size: CGSize, padding: Double = 8) -> (scale: Double, offset: CGPoint) {
        guard bounds.width > 0, bounds.height > 0, size.width > 2 * padding, size.height > 2 * padding else {
            return (1, CGPoint(x: padding, y: padding))
        }
        let usableWidth = size.width - 2 * padding
        let usableHeight = size.height - 2 * padding
        let scale = Swift.min(usableWidth / bounds.width, usableHeight / bounds.height)
        let offsetX = padding + (usableWidth - bounds.width * scale) / 2 - bounds.minX * scale
        let offsetY = padding + (usableHeight - bounds.height * scale) / 2 - bounds.minY * scale
        return (scale, CGPoint(x: offsetX, y: offsetY))
    }

    public static func minimapPoint(for position: WorkflowPosition, scale: Double, offset: CGPoint) -> CGPoint {
        CGPoint(x: position.x * scale + offset.x, y: position.y * scale + offset.y)
    }

    public static func minimapNodeMarkerSize(
        scale: Double,
        nodeSize: CGSize = nodeSize,
        minSize: CGSize = CGSize(width: 5, height: 4),
        maxSize: CGSize = CGSize(width: 18, height: 11)
    ) -> CGSize {
        CGSize(
            width: min(max(minSize.width, nodeSize.width * scale * 0.22), maxSize.width),
            height: min(max(minSize.height, nodeSize.height * scale * 0.22), maxSize.height)
        )
    }

    public static func minimapViewportRect(
        canvasSize: CGSize,
        panOffset: CGSize,
        zoomScale: Double,
        transform: (scale: Double, offset: CGPoint),
        minimapSize: CGSize,
        margin: Double = 6
    ) -> CGRect {
        let zoom = max(zoomScale, minZoom)
        let rawRect = CGRect(
            x: (-panOffset.width / zoom) * transform.scale + transform.offset.x,
            y: (-panOffset.height / zoom) * transform.scale + transform.offset.y,
            width: (canvasSize.width / zoom) * transform.scale,
            height: (canvasSize.height / zoom) * transform.scale
        )
        let bounds = CGRect(origin: .zero, size: minimapSize).insetBy(dx: margin, dy: margin)
        let clipped = rawRect.intersection(bounds)
        if clipped.isNull || clipped.isEmpty {
            let centerX = Self.clamp(rawRect.midX, lower: bounds.minX, upper: bounds.maxX)
            let centerY = Self.clamp(rawRect.midY, lower: bounds.minY, upper: bounds.maxY)
            return CGRect(x: centerX - 3, y: centerY - 3, width: 6, height: 6).intersection(bounds)
        }
        return clipped
    }

    private static func clamp(_ value: Double, lower: Double, upper: Double) -> Double {
        guard lower <= upper else {
            return (lower + upper) / 2
        }
        return min(max(value, lower), upper)
    }
}

public struct ActiveNodeDrag: Equatable {
    public let nodeID: String
    public let startPosition: WorkflowPosition

    public init(nodeID: String, startPosition: WorkflowPosition) {
        self.nodeID = nodeID
        self.startPosition = startPosition
    }
}

public struct ActivePanDrag: Equatable {
    public let startOffset: CGSize

    public init(startOffset: CGSize) {
        self.startOffset = startOffset
    }
}

/// In-flight edge being dragged from a node's output port to a target node.
public struct PendingConnection: Equatable {
    public let sourceNodeID: String
    public var currentPoint: CGPoint
    public var targetNodeID: String?

    public init(sourceNodeID: String, currentPoint: CGPoint, targetNodeID: String? = nil) {
        self.sourceNodeID = sourceNodeID
        self.currentPoint = currentPoint
        self.targetNodeID = targetNodeID
    }
}
