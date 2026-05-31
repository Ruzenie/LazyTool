import Foundation

public enum ProviderModelSelection {
    public static func uniqueModels(_ models: [String]) -> [String] {
        var seen = Set<String>()
        return models
            .map { $0.trimmingCharacters(in: .whitespacesAndNewlines) }
            .filter { !$0.isEmpty && seen.insert($0).inserted }
    }

    public static func modelsForSave(defaultModel: String, probedModels: [String]) -> [String] {
        let defaultModel = defaultModel.trimmingCharacters(in: .whitespacesAndNewlines)
        return uniqueModels([defaultModel] + probedModels)
    }
}
