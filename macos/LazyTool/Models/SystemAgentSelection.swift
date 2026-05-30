import Foundation

public enum SystemAgentSelection {
    public static func orderedAgentIDs(
        selectedIDs: Set<String>,
        presetIDs: [String],
        catalogIDs: [String]
    ) -> [String] {
        var seen = Set<String>()
        let orderedIDs = presetIDs + catalogIDs
        let orderedSelected = orderedIDs
            .filter { selectedIDs.contains($0) }
            .filter { seen.insert($0).inserted }
        let missingSelected = selectedIDs
            .subtracting(Set(orderedIDs))
            .sorted()
        return orderedSelected + missingSelected
    }

    public static func restoredPresetIDs(
        presetIDs: [String],
        currentIDs: [String] = []
    ) -> Set<String> {
        let presetSet = Set(presetIDs.filter { !$0.isEmpty })
        if !presetSet.isEmpty {
            return presetSet
        }
        return Set(currentIDs.filter { !$0.isEmpty })
    }
}

public enum DiscussionRoundSelection {
    public static let minimum = 2
    public static let maximum = 8
    public static let presets = [2, 3, 5, 8]

    public static func normalized(_ value: Int) -> Int {
        min(max(value, minimum), maximum)
    }

    public static func normalized(_ text: String, fallback: Int = 3) -> Int {
        let trimmed = text.trimmingCharacters(in: .whitespacesAndNewlines)
        guard let value = Int(trimmed) else {
            return normalized(fallback)
        }
        return normalized(value)
    }
}
