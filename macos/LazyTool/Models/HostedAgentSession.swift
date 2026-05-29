import Foundation

public struct HostedAgentSession: Codable, Identifiable, Equatable {
    public let id: String
    public let executor: String
    public let workdir: String
    public let status: SessionStatus
    public let pid: Int
    public let transcript: String
    public let error: String?
    public let waitingInput: Bool
    public let lastPrompt: String?
    public let startedAt: Date
    public let lastActivity: Date
    public let endedAt: Date?

    public enum SessionStatus: String, Codable, Equatable {
        case starting, running, completed, failed, cancelled
    }

    private enum CodingKeys: String, CodingKey {
        case id, executor, workdir, status, pid, transcript, error
        case waitingInput = "waiting_input"
        case lastPrompt = "last_prompt"
        case startedAt = "started_at"
        case lastActivity = "last_activity"
        case endedAt = "ended_at"
    }
}

public struct HostedAgentSessionEvent: Decodable, Equatable {
    public let type: String
    public let sessionID: String
    public let chunk: String?
    public let input: String?
    public let session: HostedAgentSession
    public let timestamp: Date

    private enum CodingKeys: String, CodingKey {
        case type, chunk, input, session, timestamp
        case sessionID = "session_id"
    }
}
