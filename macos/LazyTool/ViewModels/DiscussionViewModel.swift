import Foundation

@Observable
public final class DiscussionViewModel {
    public var discussions: [Discussion] = []
    public var selectedDiscussionID: String?
    private let apiClient: APIClient

    public init(apiClient: APIClient) {
        self.apiClient = apiClient
    }

    public var selectedDiscussion: Discussion? {
        discussions.first { $0.id == selectedDiscussionID }
    }

    public func createDiscussion(topic: String, participants: [Discussion.Participant]) {
        let discussion = Discussion(id: UUID().uuidString, topic: topic, status: .active, participants: participants, currentRound: 1, maxRounds: 5, consensusScore: 0, messages: [], summary: nil, createdAt: Date())
        discussions.append(discussion)
        selectedDiscussionID = discussion.id
        Task {
            let dicts = participants.map { ["name": $0.name, "role": $0.role] }
            try? await apiClient.startDiscussion(topic: topic, participants: dicts)
        }
    }
}
