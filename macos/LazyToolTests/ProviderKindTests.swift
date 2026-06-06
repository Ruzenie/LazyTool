import Foundation
import Testing
@testable import LazyToolCore

@Suite("Provider Kind Tests")
struct ProviderKindTests {
    @Test("provider kind defaults to text when JSON omits kind")
    func providerKindDefaultsToTextWhenJSONOmitsKind() throws {
        let json = """
        {
            "name": "openai",
            "api_key_configured": true,
            "base_url": "https://api.openai.com/v1",
            "default_model": "gpt-5.1",
            "protocol": "openai_chat_completions",
            "models": ["gpt-5.1"],
            "available": true
        }
        """

        let provider = try JSONDecoder().decode(LLMProviderInfo.self, from: Data(json.utf8))

        #expect(provider.kind == .text)
    }

    @Test("protocols filter by kind")
    func protocolsFilterByKind() {
        #expect(ProviderKind.text.supportedProtocols == [
            "anthropic_messages",
            "openai_chat_completions",
            "openai_responses_api",
            "gemini_generate_content"
        ])
        #expect(ProviderKind.image.supportedProtocols == [
            "openai_images",
            "gemini_image",
            "stability_image",
            "replicate_predictions",
            "fal_queue",
            "custom_http_json"
        ])
        #expect(ProviderKind.video.supportedProtocols == [
            "gemini_video",
            "replicate_predictions",
            "fal_queue",
            "runway_video",
            "custom_http_json"
        ])
    }

    @Test("provider presets include media kinds")
    func providerPresetsIncludeMediaKinds() {
        let presetsByID = Dictionary(uniqueKeysWithValues: ProviderPresetCatalog.all.map { ($0.id, $0) })

        #expect(presetsByID["openai_image"]?.kind == .image)
        #expect(presetsByID["gemini_image"]?.kind == .image)
        #expect(presetsByID["gemini_veo"]?.kind == .video)
        #expect(presetsByID["stability_image"]?.kind == .image)
        #expect(presetsByID["replicate"]?.kind == .image)
        #expect(presetsByID["fal"]?.kind == .image)
        #expect(presetsByID["runway"]?.kind == .video)
    }

    @Test("media config payload decodes snake case keys")
    func mediaConfigPayloadDecodesSnakeCaseKeys() throws {
        let json = """
        {
            "output_dir": "/tmp/lazy-tool-media",
            "task_ttl_hours": 72
        }
        """

        let payload = try JSONDecoder().decode(MediaConfigPayload.self, from: Data(json.utf8))

        #expect(payload == MediaConfigPayload(outputDir: "/tmp/lazy-tool-media", taskTTLHours: 72))
    }
}
