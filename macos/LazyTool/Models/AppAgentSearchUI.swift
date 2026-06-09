import Foundation
import AppKit

public enum AppAgentSearchPhase: String, Codable, Equatable {
    case querying
    case searching
    case filtering
    case thinking
}

public struct AppAgentCitationSource: Identifiable, Codable, Equatable {
    public let id: String
    public let title: String
    public let detail: String
    public let snippet: String
    public let uri: String?

    public init(
        id: String = UUID().uuidString,
        title: String,
        detail: String,
        snippet: String,
        uri: String? = nil
    ) {
        self.id = id
        self.title = title
        self.detail = detail
        self.snippet = snippet
        self.uri = uri
    }

    public static func sources(from knowledge: [AppAgentKnowledgeItem]) -> [AppAgentCitationSource] {
        knowledge.map {
            AppAgentCitationSource(
                id: $0.id,
                title: $0.relativePath ?? $0.title,
                detail: sourceDetail(for: $0),
                snippet: $0.content,
                uri: $0.uri
            )
        }
    }

    public static func sources(from hits: [SearchHit]) -> [AppAgentCitationSource] {
        hits.map {
            AppAgentCitationSource(
                id: $0.citationID,
                title: $0.relativePath ?? $0.title,
                detail: [$0.sourceTitle, $0.parentPath].compactMap { value in
                    guard let value, !value.isEmpty else { return nil }
                    return value
                }.joined(separator: " / "),
                snippet: $0.snippet,
                uri: $0.uri
            )
        }
    }

    private static func sourceDetail(for item: AppAgentKnowledgeItem) -> String {
        let detail = [item.sourceTitle, item.parentPath].compactMap { value in
            guard let value, !value.isEmpty else { return nil }
            return value
        }.joined(separator: " / ")
        if !detail.isEmpty {
            return detail
        }
        return "LazyTool 内部数据"
    }
}

public struct AppAgentSearchStep: Identifiable, Codable, Equatable {
    public let id: String
    public let phase: AppAgentSearchPhase
    public let title: String

    public init(
        id: String = UUID().uuidString,
        phase: AppAgentSearchPhase,
        title: String
    ) {
        self.id = id
        self.phase = phase
        self.title = title
    }
}

public struct AppAgentSearchProgress: Codable, Equatable {
    public var steps: [AppAgentSearchStep]
    public var sources: [AppAgentCitationSource]

    public init(steps: [AppAgentSearchStep], sources: [AppAgentCitationSource]) {
        self.steps = steps
        self.sources = sources
    }

    public static func started(query: String, sources: [AppAgentCitationSource]) -> AppAgentSearchProgress {
        var steps = [
            AppAgentSearchStep(phase: .querying, title: "查询「\(query)」中")
        ]
        steps.append(contentsOf: sources.map {
            AppAgentSearchStep(phase: .searching, title: "搜索 \($0.title) 中")
        })
        steps.append(
            AppAgentSearchStep(
                phase: .filtering,
                title: "找到 \(sources.count) 条候选，正在筛选证据"
            )
        )
        steps.append(AppAgentSearchStep(phase: .thinking, title: "思考中"))
        return AppAgentSearchProgress(steps: steps, sources: sources)
    }

    public static func pending(query: String) -> AppAgentSearchProgress {
        started(
            query: query,
            sources: [
                AppAgentCitationSource(
                    id: "lazytool-internal",
                    title: "LazyTool 内部数据",
                    detail: "应用数据",
                    snippet: "正在检索任务、讨论、Agent 会话和设备状态。"
                )
            ]
        )
    }

    /// Builds progress from the backend's agentic search trace so the UI shows
    /// the real step-by-step reasoning ("列出 search/ → 检索 func Query → 找到了").
    public static func fromBackendSteps(
        _ steps: [AppAgentBackendSearchStep],
        sources: [AppAgentCitationSource]
    ) -> AppAgentSearchProgress? {
        guard !steps.isEmpty else { return nil }
        let mapped: [AppAgentSearchStep] = steps.map { step in
            let phase: AppAgentSearchPhase
            switch step.kind {
            case "thought": phase = .thinking
            case "tool": phase = .searching
            case "result": phase = .filtering
            case "answer": phase = .filtering
            default: phase = .querying
            }
            let prefix = step.ok ? "" : "⚠️ "
            return AppAgentSearchStep(phase: phase, title: prefix + step.summary)
        }
        return AppAgentSearchProgress(steps: mapped, sources: sources)
    }
}

public enum AppAgentSearchResult {
    public static func shouldShowNavigation(
        searchPerformed: Bool,
        sources: [AppAgentCitationSource],
        media: [SearchMediaResult] = []
    ) -> Bool {
        (searchPerformed && !sources.isEmpty) || media.contains(where: AppAgentMediaRenderer.isRenderable)
    }
}

public enum AppAgentQuestionRailVisualState {
    public enum DisplayMode: Equatable {
        case rail
        case panel
    }

    public static func highlightedID(
        activeID: UUID?,
        railHoveredID: UUID?,
        panelHoveredID: UUID?
    ) -> UUID? {
        panelHoveredID ?? railHoveredID ?? activeID
    }

    public static func highlightedID(
        activeID: UUID?,
        railHoveredID: UUID?,
        panelHoveredID: UUID?,
        mode: DisplayMode
    ) -> UUID? {
        switch mode {
        case .rail:
            panelHoveredID ?? railHoveredID ?? activeID
        case .panel:
            panelHoveredID ?? railHoveredID
        }
    }

    public static func displayMode(hoveredID: UUID?) -> DisplayMode {
        hoveredID == nil ? .rail : .panel
    }
}

public enum AppAgentQuestionRailLayout {
    public static let railWidth: CGFloat = 42
    public static let railTrailingPadding: CGFloat = 12
    public static let panelWidth: CGFloat = 242
    public static let panelTrailingPadding: CGFloat = 8
    public static let panelOuterTrailingPadding: CGFloat = 3
    public static let markerLaneWidth: CGFloat = 12

    public static var panelRowTrailingPadding: CGFloat {
        cursorCenterTrailingOffset(for: .rail) - panelTrailingPadding - panelOuterTrailingPadding - markerLaneWidth / 2
    }

    public static func width(for mode: AppAgentQuestionRailVisualState.DisplayMode) -> CGFloat {
        switch mode {
        case .rail: railWidth
        case .panel: panelWidth
        }
    }

    public static func trailingPadding(for mode: AppAgentQuestionRailVisualState.DisplayMode) -> CGFloat {
        switch mode {
        case .rail: railTrailingPadding
        case .panel: panelTrailingPadding
        }
    }

    public static func cursorCenterTrailingOffset(for mode: AppAgentQuestionRailVisualState.DisplayMode) -> CGFloat {
        switch mode {
        case .rail:
            railTrailingPadding + railWidth / 2
        case .panel:
            panelTrailingPadding + panelOuterTrailingPadding + panelRowTrailingPadding + markerLaneWidth / 2
        }
    }
}

public enum AppAgentMessageActionFeedback: Equatable {
    case copied

    public var title: String {
        switch self {
        case .copied: "已复制"
        }
    }
}

public struct AppAgentMessageDeleteConfirmation: Equatable {
    public let title: String
    public let message: String
    public let destructiveTitle: String
    public let cancelTitle: String

    public init(role: AppAgentMessageRole) {
        title = "删除这条消息？"
        destructiveTitle = "删除"
        cancelTitle = "取消"
        message = switch role {
        case .user:
            "只会删除这条用户消息，不会删除后续 AI 回复。"
        case .assistant:
            "只会删除这条 AI 回复，不会删除前后的聊天记录。"
        }
    }
}

public enum AppAgentMediaRenderer {
    public static func image(from media: SearchMediaResult) -> NSImage? {
        if let base64 = decodedData(from: media.base64Data) {
            return NSImage(data: base64)
        }
        return nil
    }

    public static func isRenderable(_ media: SearchMediaResult) -> Bool {
        if let mediaURL = media.mediaURL?.trimmingCharacters(in: .whitespacesAndNewlines), URL(string: mediaURL) != nil {
            return true
        }
        return decodedData(from: media.base64Data) != nil
    }

    public static func url(from media: SearchMediaResult) -> URL? {
        if let mediaURL = media.mediaURL?.trimmingCharacters(in: .whitespacesAndNewlines),
           !mediaURL.isEmpty,
           let url = URL(string: mediaURL) {
            return url
        }
        guard media.kind == .video,
              let data = decodedData(from: media.base64Data) else {
            return nil
        }
        let filename = "\(media.id).\(videoExtension(for: media.mimeType))"
        let url = FileManager.default.temporaryDirectory
            .appendingPathComponent("LazyToolSearchMedia", isDirectory: true)
            .appendingPathComponent(filename)
        do {
            try FileManager.default.createDirectory(at: url.deletingLastPathComponent(), withIntermediateDirectories: true)
            if !FileManager.default.fileExists(atPath: url.path) {
                try data.write(to: url)
            }
            return url
        } catch {
            return nil
        }
    }

    public static func decodedData(from value: String?) -> Data? {
        guard var text = value?.trimmingCharacters(in: .whitespacesAndNewlines), !text.isEmpty else {
            return nil
        }
        if let comma = text.firstIndex(of: ",") {
            text = String(text[text.index(after: comma)...])
        }
        return Data(base64Encoded: text)
    }

    private static func videoExtension(for mimeType: String?) -> String {
        switch mimeType?.lowercased() {
        case "video/webm": return "webm"
        case "video/quicktime": return "mov"
        case "video/x-m4v": return "m4v"
        default: return "mp4"
        }
    }
}
