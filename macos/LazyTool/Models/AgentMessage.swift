import Foundation

/// A normalized structured message from a headless agent session, mirroring the
/// backend `agenthost.Message` shape.
public struct AgentMessage: Codable, Equatable, Identifiable {
    public let kind: Kind
    public let role: String?
    public let text: String?
    public let toolName: String?
    public let toolInput: String?
    public let toolID: String?
    public let isError: Bool
    public let timestamp: Date

    // Stable identity for SwiftUI lists. Backend messages have no id, so we
    // synthesize one from content + timestamp.
    public var id: String {
        "\(timestamp.timeIntervalSince1970)-\(kind.rawValue)-\(toolID ?? "")-\((text ?? "").prefix(24))"
    }

    public enum Kind: String, Codable, Equatable {
        case text, thinking, toolCall, toolResult, permission, result, error, system

        public init(from decoder: Decoder) throws {
            let raw = (try? decoder.singleValueContainer().decode(String.self)) ?? ""
            switch raw {
            case "text": self = .text
            case "thinking": self = .thinking
            case "tool_call": self = .toolCall
            case "tool_result": self = .toolResult
            case "permission": self = .permission
            case "result": self = .result
            case "error": self = .error
            case "system": self = .system
            default: self = .system
            }
        }
    }

    private enum CodingKeys: String, CodingKey {
        case kind, role, text
        case toolName = "tool_name"
        case toolInput = "tool_input"
        case toolID = "tool_id"
        case isError = "is_error"
        case timestamp
    }

    public init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        kind = (try? c.decode(Kind.self, forKey: .kind)) ?? .system
        role = try? c.decode(String.self, forKey: .role)
        text = try? c.decode(String.self, forKey: .text)
        toolName = try? c.decode(String.self, forKey: .toolName)
        toolInput = try? c.decode(String.self, forKey: .toolInput)
        toolID = try? c.decode(String.self, forKey: .toolID)
        isError = (try? c.decode(Bool.self, forKey: .isError)) ?? false
        timestamp = (try? c.decode(Date.self, forKey: .timestamp)) ?? Date()
    }

    public init(
        kind: Kind, role: String? = nil, text: String? = nil,
        toolName: String? = nil, toolInput: String? = nil, toolID: String? = nil,
        isError: Bool = false, timestamp: Date = Date()
    ) {
        self.kind = kind; self.role = role; self.text = text
        self.toolName = toolName; self.toolInput = toolInput; self.toolID = toolID
        self.isError = isError; self.timestamp = timestamp
    }
}
