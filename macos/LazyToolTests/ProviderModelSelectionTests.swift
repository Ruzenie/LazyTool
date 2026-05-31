import Testing
@testable import LazyToolCore

@Suite("Provider Model Selection Tests")
struct ProviderModelSelectionTests {
    @Test("save models keeps the chosen default model with probed models")
    func saveModelsKeepsChosenDefaultModelWithProbedModels() {
        let models = ProviderModelSelection.modelsForSave(
            defaultModel: "custom-latest",
            probedModels: ["gpt-5.5", "claude-sonnet-4-6", "gpt-5.5"]
        )

        #expect(models == ["custom-latest", "gpt-5.5", "claude-sonnet-4-6"])
    }

    @Test("save models falls back to the default model when probe is empty")
    func saveModelsFallsBackToDefaultModelWhenProbeIsEmpty() {
        let models = ProviderModelSelection.modelsForSave(
            defaultModel: "deepseek-v4-flash",
            probedModels: []
        )

        #expect(models == ["deepseek-v4-flash"])
    }
}
