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

public enum DiscussionPresetSelection {
    public enum Mode {
        case systemPreset
        case customRoles
    }

    public static let customID = "custom_roles"

    public static func isCustom(_ id: String?) -> Bool {
        id == customID
    }

    public static func mode(for id: String?) -> Mode {
        isCustom(id) ? .customRoles : .systemPreset
    }
}

public enum DiscussionParticipantBuilder {
    public struct AgentModelOverride: Equatable {
        public let provider: String
        public let model: String

        public init(provider: String, model: String) {
            self.provider = provider
            self.model = model
        }
    }

    public struct CustomRole: Equatable {
        public let id: String
        public let name: String
        public let role: String
        public let provider: String
        public let model: String
        public let system: String

        public init(id: String, name: String, role: String, provider: String, model: String, system: String) {
            self.id = id
            self.name = name
            self.role = role
            self.provider = provider
            self.model = model
            self.system = system
        }
    }

    public static func customParticipants(
        selectedSystemAgentIDs: Set<String>,
        systemAgents: [SystemAgent],
        customRoles: [CustomRole],
        agentModelOverrides: [String: AgentModelOverride] = [:]
    ) -> [Discussion.Participant] {
        let selectedAgents = SystemAgentSelection.orderedAgentIDs(
            selectedIDs: selectedSystemAgentIDs,
            presetIDs: [],
            catalogIDs: systemAgents.map(\.id)
        )
        .compactMap { id in systemAgents.first { $0.id == id } }
        .map { agent in
            let override = agentModelOverrides[agent.id]
            return Discussion.Participant(
                id: agent.id,
                name: agent.name,
                role: agent.role,
                provider: override?.provider ?? agent.defaultProvider,
                model: override?.model ?? agent.defaultModel,
                system: agent.systemPrompt,
                avatarSymbol: agent.avatarSymbol,
                avatarAccent: agent.avatarAccent,
                avatarBackground: agent.avatarBackground,
                avatarImage: agent.avatarImage
            )
        }

        let customParticipants = customRoles.map { role in
            Discussion.Participant(
                id: role.id,
                name: role.name,
                role: role.role,
                provider: role.provider,
                model: role.model,
                system: role.system
            )
        }

        return selectedAgents + customParticipants
    }
}
