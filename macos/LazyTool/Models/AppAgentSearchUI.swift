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

    public init(
        id: String = UUID().uuidString,
        title: String,
        detail: String,
        snippet: String
    ) {
        self.id = id
        self.title = title
        self.detail = detail
        self.snippet = snippet
    }

    public static func sources(from knowledge: [AppAgentKnowledgeItem]) -> [AppAgentCitationSource] {
        knowledge.map {
            AppAgentCitationSource(
                id: $0.id,
                title: $0.title,
                detail: "LazyTool 内部数据",
                snippet: $0.content
            )
        }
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
}

public enum AppAgentSearchIntent {
    public static func shouldSearch(_ text: String) -> Bool {
        let value = text.trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
        guard !value.isEmpty else { return false }
        let actionWords = ["打开", "关闭", "关掉", "退出", "杀死", "终止", "设置", "配置", "新建", "创建", "启动", "运行", "执行", "跳转", "刷新", "open ", "close ", "kill "]
        if actionWords.contains(where: { value.contains($0) }) {
            return false
        }
        let searchWords = ["搜索", "查找", "查询", "查一下", "找一下", "资料", "引用", "来源", "最近", "什么", "为什么", "怎么", "如何", "where", "what", "why", "how", "search", "find", "lookup"]
        return searchWords.contains(where: { value.contains($0) })
    }
}

public enum AppAgentSearchResult {
    public static func shouldShowNavigation(searchPerformed: Bool, sources: [AppAgentCitationSource]) -> Bool {
        searchPerformed && !sources.isEmpty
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
