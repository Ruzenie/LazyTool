import Foundation
import Testing
@testable import LazyToolCore

@Suite("Settings Presentation Tests")
struct SettingsPresentationTests {
    @Test("provider overview groups configured providers by kind")
    func providerOverviewGroupsConfiguredProvidersByKind() throws {
        let providers = try decodeProviders("""
        [
          {
            "name": "openai-main",
            "kind": "text",
            "api_key_configured": true,
            "base_url": "https://api.openai.com/v1",
            "default_model": "gpt-5.1",
            "protocol": "openai_responses_api",
            "models": ["gpt-5.1"],
            "available": true
          },
          {
            "name": "openai-image",
            "kind": "image",
            "api_key_configured": true,
            "base_url": "https://api.openai.com/v1",
            "default_model": "gpt-image-1",
            "protocol": "openai_images",
            "models": ["gpt-image-1"],
            "available": true
          },
          {
            "name": "draft-video",
            "kind": "video",
            "api_key_configured": false,
            "base_url": "https://example.com",
            "default_model": "video-preview",
            "protocol": "custom_http_json",
            "models": [],
            "available": false
          }
        ]
        """)

        let overview = SettingsPresentation.providerOverview(providers)

        #expect(overview.totalConfigured == 2)
        #expect(overview.availableConfigured == 2)
        #expect(overview.count(for: .text) == 1)
        #expect(overview.count(for: .image) == 1)
        #expect(overview.count(for: .video) == 0)
    }

    @Test("general settings does not load automation audit")
    func generalSettingsDoesNotLoadAutomationAudit() {
        #expect(!SettingsPresentation.shouldLoadAutomationAudit(in: .general))
    }

    @Test("provider filter returns configured providers for selected kind")
    func providerFilterReturnsConfiguredProvidersForSelectedKind() throws {
        let providers = try decodeProviders("""
        [
          {
            "name": "text-main",
            "kind": "text",
            "api_key_configured": true,
            "base_url": "https://api.example.com/v1",
            "default_model": "chat-latest",
            "protocol": "openai_chat_completions",
            "models": ["chat-latest"],
            "available": true
          },
          {
            "name": "image-main",
            "kind": "image",
            "api_key_configured": true,
            "base_url": "https://api.example.com/v1",
            "default_model": "image-latest",
            "protocol": "openai_images",
            "models": ["image-latest"],
            "available": true
          },
          {
            "name": "video-draft",
            "kind": "video",
            "api_key_configured": false,
            "base_url": "https://api.example.com/v1",
            "default_model": "video-latest",
            "protocol": "custom_http_json",
            "models": ["video-latest"],
            "available": false
          }
        ]
        """)

        #expect(SettingsPresentation.filteredProviders(providers, filter: .all).map(\.name) == ["text-main", "image-main"])
        #expect(SettingsPresentation.filteredProviders(providers, filter: .image).map(\.name) == ["image-main"])
        #expect(SettingsPresentation.filteredProviders(providers, filter: .video).isEmpty)
    }

    @Test("default model editor stays collapsed after save")
    func defaultModelEditorStaysCollapsedAfterSave() {
        #expect(!SettingsPresentation.shouldShowDefaultModelEditor(isEditing: false, isConfigured: true))
        #expect(SettingsPresentation.shouldShowDefaultModelEditor(isEditing: true, isConfigured: true))
        #expect(SettingsPresentation.shouldShowDefaultModelEditor(isEditing: false, isConfigured: false))
    }

    private func decodeProviders(_ json: String) throws -> [LLMProviderInfo] {
        try JSONDecoder().decode([LLMProviderInfo].self, from: Data(json.utf8))
    }
}
