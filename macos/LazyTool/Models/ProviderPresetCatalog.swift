import Foundation

public struct ProviderPreset: Identifiable, Equatable {
    public let id: String
    public let name: String
    public let title: String
    public let baseURL: String
    public let `protocol`: String
    public let kind: ProviderKind
    public let badge: String?

    public init(id: String, name: String, title: String, baseURL: String, protocol: String, kind: ProviderKind = .text, badge: String? = nil) {
        self.id = id
        self.name = name
        self.title = title
        self.baseURL = baseURL
        self.protocol = `protocol`
        self.kind = kind
        self.badge = badge
    }
}

public enum ProviderPresetCatalog {
    public static let all: [ProviderPreset] = [
        ProviderPreset(id: "custom", name: "", title: "自定义配置", baseURL: "", protocol: "openai_chat_completions"),
        ProviderPreset(id: "openai", name: "openai", title: "OpenAI Official", baseURL: "https://api.openai.com/v1", protocol: "openai_chat_completions"),
        ProviderPreset(id: "claude", name: "claude", title: "Claude Official", baseURL: "https://api.anthropic.com/v1", protocol: "anthropic_messages"),
        ProviderPreset(id: "gemini", name: "gemini", title: "Gemini Native", baseURL: "https://generativelanguage.googleapis.com/v1beta", protocol: "gemini_generate_content"),
        ProviderPreset(id: "deepseek", name: "deepseek", title: "DeepSeek", baseURL: "https://api.deepseek.com", protocol: "openai_chat_completions"),
        ProviderPreset(id: "glm", name: "glm", title: "Zhipu GLM", baseURL: "https://open.bigmodel.cn/api/paas/v4", protocol: "openai_chat_completions"),
        ProviderPreset(id: "kimi", name: "kimi", title: "Kimi / Moonshot", baseURL: "https://api.moonshot.ai/v1", protocol: "openai_chat_completions"),
        ProviderPreset(id: "siliconflow", name: "siliconflow", title: "SiliconFlow", baseURL: "https://api.siliconflow.cn/v1", protocol: "openai_chat_completions"),
        ProviderPreset(id: "modelscope", name: "modelscope", title: "ModelScope", baseURL: "https://api-inference.modelscope.cn/v1", protocol: "openai_chat_completions"),
        ProviderPreset(id: "openrouter", name: "openrouter", title: "OpenRouter", baseURL: "https://openrouter.ai/api/v1", protocol: "openai_chat_completions"),
        ProviderPreset(id: "aihubmix", name: "aihubmix", title: "AiHubMix", baseURL: "https://aihubmix.com/v1", protocol: "openai_chat_completions"),
        ProviderPreset(id: "dmxapi", name: "dmxapi", title: "DMXAPI", baseURL: "https://www.dmxapi.com/v1", protocol: "openai_chat_completions"),
        ProviderPreset(id: "therouter", name: "therouter", title: "TheRouter", baseURL: "https://api.therouter.ai/v1", protocol: "openai_chat_completions"),
        ProviderPreset(id: "novita", name: "novita", title: "Novita AI", baseURL: "https://api.novita.ai/openai/v1", protocol: "openai_chat_completions"),
        ProviderPreset(id: "nvidia", name: "nvidia", title: "Nvidia", baseURL: "https://integrate.api.nvidia.com/v1", protocol: "openai_chat_completions"),
        ProviderPreset(id: "minimax", name: "minimax", title: "MiniMax", baseURL: "https://api.minimax.io/v1", protocol: "openai_chat_completions"),
        ProviderPreset(id: "openai_image", name: "openai-image", title: "OpenAI Image", baseURL: "https://api.openai.com/v1", protocol: "openai_images", kind: .image),
        ProviderPreset(id: "gemini_image", name: "gemini-image", title: "Gemini Image", baseURL: "https://generativelanguage.googleapis.com/v1beta", protocol: "gemini_image", kind: .image),
        ProviderPreset(id: "stability_image", name: "stability-image", title: "Stability Image", baseURL: "https://api.stability.ai", protocol: "stability_image", kind: .image),
        ProviderPreset(id: "replicate_image", name: "replicate-image", title: "Replicate Image", baseURL: "https://api.replicate.com/v1", protocol: "replicate_predictions", kind: .image),
        ProviderPreset(id: "fal_image", name: "fal-image", title: "fal Image", baseURL: "https://queue.fal.run", protocol: "fal_queue", kind: .image),
        ProviderPreset(id: "gemini_veo", name: "gemini-veo", title: "Gemini Veo", baseURL: "https://generativelanguage.googleapis.com/v1beta", protocol: "gemini_video", kind: .video),
        ProviderPreset(id: "runway", name: "runway", title: "Runway", baseURL: "https://api.dev.runwayml.com/v1", protocol: "runway_video", kind: .video),
        ProviderPreset(id: "replicate_video", name: "replicate-video", title: "Replicate Video", baseURL: "https://api.replicate.com/v1", protocol: "replicate_predictions", kind: .video),
        ProviderPreset(id: "fal_video", name: "fal-video", title: "fal Video", baseURL: "https://queue.fal.run", protocol: "fal_queue", kind: .video),
    ]

    public static let defaultPresetID = "deepseek"

    public static var defaultPreset: ProviderPreset {
        all.first { $0.id == defaultPresetID } ?? all[0]
    }

    public static func defaultModel(for preset: ProviderPreset) -> String {
        switch preset.id {
        case "openai": return "gpt-5.5"
        case "claude": return "claude-sonnet-4-6"
        case "gemini": return "gemini-3-pro-preview"
        case "deepseek": return "deepseek-v4-flash"
        case "glm": return "glm-5.1"
        case "kimi": return "kimi-k2.6"
        case "siliconflow": return "deepseek-ai/DeepSeek-V4-Flash"
        case "modelscope": return "Qwen/Qwen3.6-35B-A3B"
        case "openrouter": return "openai/gpt-5.5"
        case "aihubmix": return "gpt-5.5"
        case "dmxapi": return "gpt-5.5"
        case "therouter": return "openai/gpt-5.5"
        case "novita": return "deepseek/deepseek-v4-pro"
        case "nvidia": return "deepseek-ai/deepseek-v4-flash"
        case "minimax": return "MiniMax-M2.7"
        case "openai_image": return "gpt-image-1"
        case "gemini_image": return "gemini-2.5-flash-image-preview"
        case "stability_image": return "stable-image-core"
        case "replicate_image": return "black-forest-labs/flux-schnell"
        case "fal_image": return "fal-ai/flux/schnell"
        case "gemini_veo": return "veo-3.1-generate-preview"
        case "runway": return "gen4_turbo"
        case "replicate_video": return "minimax/video-01"
        case "fal_video": return "fal-ai/veo3"
        default: return ""
        }
    }
}
