import Foundation

public struct SettingsProviderOverview: Equatable {
    public let totalConfigured: Int
    public let availableConfigured: Int
    private let countsByKind: [ProviderKind: Int]

    public init(totalConfigured: Int, availableConfigured: Int, countsByKind: [ProviderKind: Int]) {
        self.totalConfigured = totalConfigured
        self.availableConfigured = availableConfigured
        self.countsByKind = countsByKind
    }

    public func count(for kind: ProviderKind) -> Int {
        countsByKind[kind, default: 0]
    }
}

public enum SettingsProviderFilter: String, CaseIterable, Identifiable, Equatable {
    case all
    case text
    case image
    case video

    public var id: String { rawValue }

    public var title: String {
        switch self {
        case .all: return "全部"
        case .text: return "文本"
        case .image: return "图片"
        case .video: return "视频"
        }
    }

    public var kind: ProviderKind? {
        switch self {
        case .all: return nil
        case .text: return .text
        case .image: return .image
        case .video: return .video
        }
    }
}

public enum SettingsPresentation {
    public static func providerOverview(_ providers: [LLMProviderInfo]) -> SettingsProviderOverview {
        let configured = providers.filter(\.apiKeyConfigured)
        let counts = Dictionary(grouping: configured, by: \.kind)
            .mapValues(\.count)
        return SettingsProviderOverview(
            totalConfigured: configured.count,
            availableConfigured: configured.filter(\.available).count,
            countsByKind: counts
        )
    }

    public static func shouldLoadAutomationAudit(in category: SettingsCategory) -> Bool {
        switch category {
        case .general:
            return false
        case .api, .agentLibrary, .backend, .notifications, .about:
            return false
        }
    }

    public static func filteredProviders(_ providers: [LLMProviderInfo], filter: SettingsProviderFilter) -> [LLMProviderInfo] {
        providers.filter { provider in
            provider.apiKeyConfigured && (filter.kind == nil || provider.kind == filter.kind)
        }
    }

    public static func shouldShowDefaultModelEditor(isEditing: Bool, isConfigured: Bool) -> Bool {
        isEditing || !isConfigured
    }
}
