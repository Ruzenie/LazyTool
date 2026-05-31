import Foundation

public struct Discussion: Codable, Identifiable, Equatable {
    public static let humanParticipantID = "__human__"

    public let id: String
    public var topic: String
    public var status: DiscussionStatus
    public var participants: [Participant]
    public var currentRound: Int
    public var maxRounds: Int
    public var consensusScore: Double
    public var messages: [DiscussionMessage]
    public var summary: String?
    public var workingNote: String?
    public var solutionDraft: String?
    public var planDraft: String?
    public var dispatchDraft: String?
    public var backendStage: String?
    public var backendStatus: String?
    public var backendProgress: String?
    public var suggestedNextAction: String?
    public var createdAt: Date

    public enum DiscussionStatus: String, Codable, Equatable {
        case active, consensus, executed
    }

    private enum CodingKeys: String, CodingKey {
        case id, topic, status, participants, currentRound, maxRounds, consensusScore, messages, summary, workingNote, solutionDraft, planDraft, dispatchDraft, backendStage, backendStatus, backendProgress, suggestedNextAction, createdAt
    }

    public struct Participant: Codable, Identifiable, Equatable {
        public let id: String
        public let name: String
        public let role: String
        public let provider: String?
        public let model: String?
        public let system: String?
        public let avatarSymbol: String?
        public let avatarAccent: String?
        public let avatarBackground: String?
        public let avatarImage: String?
        public var stance: String?

        public init(
            id: String,
            name: String,
            role: String,
            provider: String? = nil,
            model: String? = nil,
            system: String? = nil,
            avatarSymbol: String? = nil,
            avatarAccent: String? = nil,
            avatarBackground: String? = nil,
            avatarImage: String? = nil,
            stance: String? = nil
        ) {
            self.id = id; self.name = name; self.role = role; self.provider = provider; self.model = model; self.system = system
            self.avatarSymbol = avatarSymbol; self.avatarAccent = avatarAccent; self.avatarBackground = avatarBackground; self.avatarImage = avatarImage
            self.stance = stance
        }
    }

    public struct DiscussionMessage: Codable, Identifiable, Equatable {
        public let id: String
        public let participantID: String
        public var content: String
        public let round: Int
        public let timestamp: Date

        public var isHumanInput: Bool {
            participantID == Discussion.humanParticipantID
        }
    }

    public init(id: String, topic: String, status: DiscussionStatus, participants: [Participant], currentRound: Int, maxRounds: Int, consensusScore: Double, messages: [DiscussionMessage], summary: String?, workingNote: String? = nil, solutionDraft: String? = nil, planDraft: String? = nil, dispatchDraft: String? = nil, backendStage: String? = nil, backendStatus: String? = nil, backendProgress: String? = nil, suggestedNextAction: String? = nil, createdAt: Date) {
        self.id = id; self.topic = topic; self.status = status; self.participants = participants
        self.currentRound = currentRound; self.maxRounds = maxRounds; self.consensusScore = consensusScore
        self.messages = messages; self.summary = summary; self.workingNote = workingNote; self.solutionDraft = solutionDraft; self.planDraft = planDraft; self.dispatchDraft = dispatchDraft
        self.backendStage = backendStage; self.backendStatus = backendStatus; self.backendProgress = backendProgress; self.suggestedNextAction = suggestedNextAction; self.createdAt = createdAt
    }
}
