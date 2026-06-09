import Foundation
import CoreGraphics

public struct WorkflowCanvasState: Equatable {
    public static let minZoom = 0.5
    public static let maxZoom = 1.8
    public static let zoomStep = 0.12
    public static let nodeSize = CGSize(width: 190, height: 120)

    public var panOffset: CGSize
    public var zoomScale: Double
    public var activeNodeDrag: ActiveNodeDrag?
    public var activePanDrag: ActivePanDrag?
    public var activeZoomStart: Double?

    public init(
        panOffset: CGSize = .zero,
        zoomScale: Double = 1,
        activeNodeDrag: ActiveNodeDrag? = nil,
        activePanDrag: ActivePanDrag? = nil,
        activeZoomStart: Double? = nil
    ) {
        self.panOffset = panOffset
        self.zoomScale = Self.clampZoom(zoomScale)
        self.activeNodeDrag = activeNodeDrag
        self.activePanDrag = activePanDrag
        self.activeZoomStart = activeZoomStart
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
