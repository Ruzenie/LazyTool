import Testing
@testable import LazyToolCore

@Suite("Provider Preset Catalog Tests")
struct ProviderPresetCatalogTests {
    @Test("catalog exposes the shared built-in provider presets")
    func catalogExposesSharedBuiltInPresets() {
        #expect(ProviderPresetCatalog.all.map(\.id) == [
            "custom",
            "openai",
            "claude",
            "gemini",
            "deepseek",
            "glm",
            "kimi",
            "siliconflow",
            "modelscope",
            "openrouter",
            "aihubmix",
            "dmxapi",
            "therouter",
            "novita",
            "nvidia",
            "minimax"
        ])
    }

    @Test("catalog uses current default model suggestions")
    func catalogUsesCurrentDefaultModelSuggestions() {
        #expect(ProviderPresetCatalog.defaultModel(for: ProviderPresetCatalog.all[1]) == "gpt-5.5")
        #expect(ProviderPresetCatalog.defaultModel(for: ProviderPresetCatalog.all[2]) == "claude-sonnet-4-6")
        #expect(ProviderPresetCatalog.defaultModel(for: ProviderPresetCatalog.all[3]) == "gemini-3-pro-preview")
        #expect(ProviderPresetCatalog.defaultModel(for: ProviderPresetCatalog.all[4]) == "deepseek-v4-flash")
        #expect(ProviderPresetCatalog.defaultModel(for: ProviderPresetCatalog.all[5]) == "glm-5.1")
        #expect(ProviderPresetCatalog.defaultModel(for: ProviderPresetCatalog.all[6]) == "kimi-k2.6")
        #expect(ProviderPresetCatalog.defaultModel(for: ProviderPresetCatalog.all[7]) == "deepseek-ai/DeepSeek-V4-Flash")
        #expect(ProviderPresetCatalog.defaultModel(for: ProviderPresetCatalog.all[8]) == "Qwen/Qwen3.6-35B-A3B")
        #expect(ProviderPresetCatalog.defaultModel(for: ProviderPresetCatalog.all[9]) == "openai/gpt-5.5")
    }
}
