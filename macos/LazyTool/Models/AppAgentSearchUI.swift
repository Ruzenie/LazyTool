import AppKit
import Foundation
import ImageIO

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

public enum AppAgentThinkingIndicator {
    public static func shouldShow(
        activeSearchProgress: AppAgentSearchProgress?,
        isSending: Bool,
        lastMessageRole: AppAgentMessageRole?
    ) -> Bool {
        activeSearchProgress != nil || (isSending && lastMessageRole == .user)
    }
}

public enum AppAgentInlineMedia {
    public static func visibleMedia(from media: [SearchMediaResult]) -> [SearchMediaResult] {
        media.filter(AppAgentMediaRenderer.isRenderable)
    }
}

public enum AppAgentMediaDownloadError: LocalizedError, Equatable {
    case noMediaData
    case httpStatus(Int)

    public var errorDescription: String? {
        switch self {
        case .noMediaData:
            "没有可下载的媒体数据。"
        case let .httpStatus(status):
            "媒体下载失败：HTTP \(status)"
        }
    }
}

public enum AppAgentMediaDownload {
    public static func suggestedFilename(for media: SearchMediaResult) -> String {
        let rawName = media.title.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty
            ? media.id
            : media.title
        let baseName = sanitizedBasename(rawName).isEmpty ? media.id : sanitizedBasename(rawName)
        return baseName + "." + fileExtension(for: media)
    }

    public static func canDownload(_ media: SearchMediaResult) -> Bool {
        AppAgentMediaRenderer.hasEmbeddedData(media.base64Data) || sourceURL(for: media) != nil
    }

    public static func save(_ media: SearchMediaResult, to destination: URL) async throws {
        try FileManager.default.createDirectory(
            at: destination.deletingLastPathComponent(),
            withIntermediateDirectories: true
        )
        if FileManager.default.fileExists(atPath: destination.path) {
            try FileManager.default.removeItem(at: destination)
        }

        if let data = AppAgentMediaRenderer.decodedData(from: media.base64Data) {
            try data.write(to: destination, options: .atomic)
            return
        }
        guard let source = sourceURL(for: media) else {
            throw AppAgentMediaDownloadError.noMediaData
        }
        if source.isFileURL {
            try FileManager.default.copyItem(at: source, to: destination)
            return
        }
        let (temporaryURL, response) = try await URLSession.shared.download(from: source)
        if let http = response as? HTTPURLResponse,
           !(200..<300).contains(http.statusCode) {
            throw AppAgentMediaDownloadError.httpStatus(http.statusCode)
        }
        try FileManager.default.copyItem(at: temporaryURL, to: destination)
    }

    private static func sourceURL(for media: SearchMediaResult) -> URL? {
        guard let mediaURL = media.mediaURL?.trimmingCharacters(in: .whitespacesAndNewlines),
              !mediaURL.isEmpty else {
            return nil
        }
        return URL(string: mediaURL)
    }

    private static func fileExtension(for media: SearchMediaResult) -> String {
        if let mediaURL = media.mediaURL,
           let url = URL(string: mediaURL) {
            let ext = url.pathExtension.trimmingCharacters(in: .whitespacesAndNewlines)
            if !ext.isEmpty {
                return ext.lowercased()
            }
        }
        switch media.mimeType?.lowercased() {
        case "image/jpeg", "image/jpg":
            return "jpg"
        case "image/webp":
            return "webp"
        case "image/gif":
            return "gif"
        case "video/webm":
            return "webm"
        case "video/quicktime":
            return "mov"
        case "video/x-m4v":
            return "m4v"
        case "video/mp4":
            return "mp4"
        default:
            return media.kind == .video ? "mp4" : "png"
        }
    }

    private static func sanitizedBasename(_ value: String) -> String {
        let invalid = CharacterSet(charactersIn: "/\\:*?\"<>|\n\r\t")
        return value
            .components(separatedBy: invalid)
            .joined(separator: "-")
            .trimmingCharacters(in: CharacterSet(charactersIn: " .-"))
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
    private static let dataCache = NSCache<NSString, NSData>()
    private static let imageCache = NSCache<NSString, NSImage>()
    private static let previewMaxPixelSize = 1_600

    public static func image(from media: SearchMediaResult) -> NSImage? {
        guard let key = cacheKey(for: media) else {
            return nil
        }
        if let cached = imageCache.object(forKey: key as NSString) {
            return cached
        }
        guard let image = decodeImage(from: media) else {
            return nil
        }
        imageCache.setObject(image, forKey: key as NSString)
        return image
    }

    public static func cachedImage(from media: SearchMediaResult) -> NSImage? {
        guard let key = cacheKey(for: media) else {
            return nil
        }
        return imageCache.object(forKey: key as NSString)
    }

    public static func loadImage(from media: SearchMediaResult) async -> NSImage? {
        if let cached = cachedImage(from: media) {
            return cached
        }
        return await Task.detached(priority: .userInitiated) {
            guard let key = cacheKey(for: media),
                  let image = decodeImage(from: media) else {
                return nil
            }
            imageCache.setObject(image, forKey: key as NSString)
            return image
        }.value
    }

    public static func isRenderable(_ media: SearchMediaResult) -> Bool {
        if let mediaURL = media.mediaURL?.trimmingCharacters(in: .whitespacesAndNewlines), URL(string: mediaURL) != nil {
            return true
        }
        return hasEmbeddedData(media.base64Data)
    }

    public static func hasEmbeddedData(_ value: String?) -> Bool {
        guard let value else {
            return false
        }
        return value.contains { !$0.isWhitespace }
    }

    public static func renderIdentifier(for media: SearchMediaResult) -> String {
        cacheKey(for: media) ?? "\(media.kind.rawValue):\(media.id)"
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
        let key = dataCacheKey(for: text) as NSString
        if let cached = dataCache.object(forKey: key) {
            return cached as Data
        }
        guard let data = Data(base64Encoded: text) else {
            return nil
        }
        dataCache.setObject(data as NSData, forKey: key)
        return data
    }

    public static func clearCachesForTesting() {
        dataCache.removeAllObjects()
        imageCache.removeAllObjects()
    }

    private static func videoExtension(for mimeType: String?) -> String {
        switch mimeType?.lowercased() {
        case "video/webm": return "webm"
        case "video/quicktime": return "mov"
        case "video/x-m4v": return "m4v"
        default: return "mp4"
        }
    }

    private static func decodeImage(from media: SearchMediaResult) -> NSImage? {
        guard media.kind == .image,
              let data = decodedData(from: media.base64Data) else {
            return nil
        }
        return downsampledImage(from: data) ?? NSImage(data: data)
    }

    private static func downsampledImage(from data: Data) -> NSImage? {
        guard let source = CGImageSourceCreateWithData(data as CFData, nil),
              let cgImage = CGImageSourceCreateThumbnailAtIndex(source, 0, [
                kCGImageSourceCreateThumbnailFromImageAlways: true,
                kCGImageSourceCreateThumbnailWithTransform: true,
                kCGImageSourceThumbnailMaxPixelSize: previewMaxPixelSize
              ] as CFDictionary) else {
            return nil
        }
        return NSImage(cgImage: cgImage, size: NSSize(width: cgImage.width, height: cgImage.height))
    }

    private static func cacheKey(for media: SearchMediaResult) -> String? {
        if let mediaURL = media.mediaURL?.trimmingCharacters(in: .whitespacesAndNewlines), !mediaURL.isEmpty {
            return "url:\(mediaURL)"
        }
        guard hasEmbeddedData(media.base64Data) else {
            return nil
        }
        return "base64:\(media.kind.rawValue):\(media.id):\(media.mimeType ?? ""):\(media.width ?? 0)x\(media.height ?? 0)"
    }

    private static func dataCacheKey(for normalizedBase64: String) -> String {
        let prefix = normalizedBase64.prefix(32)
        let suffix = normalizedBase64.suffix(32)
        return "data:\(normalizedBase64.count):\(prefix):\(suffix)"
    }
}
