import Foundation

public enum ProviderKind: String, Codable, CaseIterable, Identifiable {
    case text
    case image
    case video

    public var id: String { rawValue }

    public var title: String {
        switch self {
        case .text:
            return "文本"
        case .image:
            return "图片"
        case .video:
            return "视频"
        }
    }

    public var supportedProtocols: [String] {
        switch self {
        case .text:
            return [
                "anthropic_messages",
                "openai_chat_completions",
                "openai_responses_api",
                "gemini_generate_content"
            ]
        case .image:
            return [
                "openai_chat_completions",
                "openai_responses_api",
                "openai_images",
                "gemini_image",
                "stability_image",
                "replicate_predictions",
                "fal_queue",
                "custom_http_json"
            ]
        case .video:
            return [
                "openai_chat_completions",
                "openai_responses_api",
                "gemini_video",
                "replicate_predictions",
                "fal_queue",
                "runway_video",
                "custom_http_json"
            ]
        }
    }
}
