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
}
