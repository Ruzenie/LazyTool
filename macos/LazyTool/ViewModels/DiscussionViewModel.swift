import Foundation

@Observable
public final class DiscussionViewModel {
    public var discussions: [Discussion] = []
    public var selectedDiscussionID: String?
    public var isCreatingDiscussion = false
    public var isStartingDiscussion = false
    public var errorMessage: String?
    private let apiClient: APIClient

    public init(apiClient: APIClient) {
        self.apiClient = apiClient
    }

    public var selectedDiscussion: Discussion? {
        discussions.first { $0.id == selectedDiscussionID }
    }

    public func startNewDiscussion() {
        isCreatingDiscussion = true
        selectedDiscussionID = nil
        errorMessage = nil
    }

    public func cancelNewDiscussion() {
        isCreatingDiscussion = false
        errorMessage = nil
    }

    @MainActor
    public func createDiscussion(topic: String, maxRounds: Int, participants: [Discussion.Participant]) async {
        guard !isStartingDiscussion else { return }
        let discussionID = UUID().uuidString
        let discussion = Discussion(
            id: discussionID,
            topic: topic,
            status: .active,
            participants: participants,
            currentRound: 0,
            maxRounds: maxRounds,
            consensusScore: 0,
            messages: [],
            summary: nil,
            createdAt: Date()
        )
        discussions.insert(discussion, at: 0)
        selectedDiscussionID = discussion.id
        isStartingDiscussion = true
        errorMessage = nil
        defer { isStartingDiscussion = false }

        let payload = participants.map { participant in
            [
                "name": participant.name,
                "role": participant.role,
                "provider": participant.provider ?? "",
                "model": participant.model ?? "",
                "system": participant.system ?? ""
            ]
        }

        do {
            let response = try await apiClient.startDiscussion(
                topic: topic,
                participants: payload,
                maxRounds: maxRounds
            )
            updateDiscussion(id: discussionID, response: response, participants: participants, maxRounds: maxRounds)
            isCreatingDiscussion = false
        } catch {
            errorMessage = error.localizedDescription
            updateDiscussionFailure(id: discussionID, message: error.localizedDescription)
            isCreatingDiscussion = false
        }
    }

    private func updateDiscussion(id: String, response: DiscussionRunResponse, participants: [Discussion.Participant], maxRounds: Int) {
        guard let index = discussions.firstIndex(where: { $0.id == id }) else { return }
        let participantIDs = Dictionary(uniqueKeysWithValues: participants.map { ($0.name, $0.id) })
        let messages = response.history.map { item in
            Discussion.DiscussionMessage(
                id: UUID().uuidString,
                participantID: participantIDs[item.participant] ?? participants.first?.id ?? "",
                content: item.content,
                round: item.round,
                timestamp: Date()
            )
        }
        discussions[index].status = response.consensusReached ? .consensus : .active
        discussions[index].currentRound = response.roundsUsed
        discussions[index].maxRounds = maxRounds
        discussions[index].consensusScore = response.consensusScore
        discussions[index].messages = messages
        discussions[index].summary = response.finalPlan
    }

    private func updateDiscussionFailure(id: String, message: String) {
        guard let index = discussions.firstIndex(where: { $0.id == id }) else { return }
        discussions[index].summary = "讨论启动失败：\(message)"
        discussions[index].messages = [
            Discussion.DiscussionMessage(
                id: UUID().uuidString,
                participantID: discussions[index].participants.first?.id ?? "",
                content: "讨论启动失败：\(message)",
                round: 0,
                timestamp: Date()
            )
        ]
    }
}
