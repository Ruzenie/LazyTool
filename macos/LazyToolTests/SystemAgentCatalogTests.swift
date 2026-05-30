import Foundation
import Testing
@testable import LazyToolCore

@Suite("System Agent Catalog Tests")
struct SystemAgentCatalogTests {
    @Test("system agent decodes backend catalog shape")
    func systemAgentDecodesBackendShape() throws {
        let json = """
        {
          "id": "requirements_analyst",
          "name": "需求分析师",
          "category": "core",
          "role": "澄清目标",
          "capabilities": ["requirements"],
          "default_provider": "openai",
          "default_model": "gpt-4o",
          "system_prompt": "澄清问题",
          "style_rules": ["先给结论"],
          "output_contract": "输出验收标准",
          "available_in": ["discussion"]
        }
        """.data(using: .utf8)!

        let agent = try JSONDecoder.lazyTool.decode(SystemAgent.self, from: json)

        #expect(agent.id == "requirements_analyst")
        #expect(agent.defaultProvider == "openai")
        #expect(agent.defaultModel == "gpt-4o")
        #expect(agent.availableIn == ["discussion"])
    }

    @Test("discussion preset decodes backend catalog shape")
    func discussionPresetDecodesBackendShape() throws {
        let json = """
        {
          "id": "technical_architecture",
          "name": "技术架构方案",
          "purpose": "评审架构",
          "stages": ["discussion", "solution"],
          "agent_ids": ["requirements_analyst", "architecture_engineer"],
          "recommended_rounds": 3,
          "artifact_types": ["solution_draft"]
        }
        """.data(using: .utf8)!

        let preset = try JSONDecoder.lazyTool.decode(DiscussionPreset.self, from: json)

        #expect(preset.id == "technical_architecture")
        #expect(preset.agentIDs == ["requirements_analyst", "architecture_engineer"])
        #expect(preset.recommendedRounds == 3)
        #expect(preset.artifactTypes == ["solution_draft"])
    }

    @Test("APIClient fetches system agents and presets")
    func apiClientFetchesCatalog() async throws {
        let recorder = MockURLProtocol.Recorder()
        recorder.responses["/api/system-agents"] = """
        [{"id":"requirements_analyst","name":"需求分析师","category":"core","role":"澄清目标","capabilities":["requirements"],"system_prompt":"澄清问题","style_rules":["先给结论"],"output_contract":"输出验收标准","available_in":["discussion"]}]
        """.data(using: .utf8)!
        recorder.responses["/api/discussion-presets"] = """
        [{"id":"technical_architecture","name":"技术架构方案","purpose":"评审架构","stages":["discussion"],"agent_ids":["requirements_analyst"],"recommended_rounds":3,"artifact_types":["solution_draft"]}]
        """.data(using: .utf8)!
        let client = APIClient(baseURL: "http://lazy-tool.test", session: mockSession(recorder: recorder))

        let agents = try await client.fetchSystemAgents()
        let presets = try await client.fetchDiscussionPresets()

        #expect(agents.map(\.id) == ["requirements_analyst"])
        #expect(presets.map(\.id) == ["technical_architecture"])
    }

    @MainActor
    @Test("APIClient streams discussion with preset id")
    func apiClientStreamsDiscussionWithPresetID() async throws {
        let recorder = MockURLProtocol.Recorder()
        recorder.responses["/api/discussions/stream"] = """
        {"type":"started","message":"discussion started"}
        {"type":"final","consensus_reached":true,"consensus_score":0.9,"rounds_used":1,"final_plan":"ok"}

        """.data(using: .utf8)!
        let client = APIClient(baseURL: "http://lazy-tool.test", session: mockSession(recorder: recorder))
        var events: [DiscussionStreamEvent] = []

        try await client.streamDiscussion(
            topic: "系统 Agent 库",
            presetID: "technical_architecture",
            maxRounds: 2
        ) { event in
            events.append(event)
        }

        let body = try #require(recorder.requests["/api/discussions/stream"])
        #expect(body["topic"] as? String == "系统 Agent 库")
        #expect(body["preset_id"] as? String == "technical_architecture")
        #expect(body["max_rounds"] as? Int == 2)
        #expect(body["participants"] == nil)
        #expect(events.map(\.type) == ["started", "final"])
    }

    @MainActor
    @Test("DiscussionViewModel default discussion uses catalog preset")
    func discussionViewModelDefaultDiscussionUsesCatalogPreset() async throws {
        let recorder = MockURLProtocol.Recorder()
        recorder.responses["/api/discussion-presets"] = """
        [{"id":"technical_architecture","name":"技术架构方案","purpose":"评审架构","stages":["discussion"],"agent_ids":["requirements_analyst","architecture_engineer"],"recommended_rounds":3,"artifact_types":["solution_draft"]}]
        """.data(using: .utf8)!
        recorder.responses["/api/discussions/stream"] = """
        {"type":"started","message":"discussion started"}
        {"type":"final","consensus_reached":true,"consensus_score":0.9,"rounds_used":1,"final_plan":"ok"}

        """.data(using: .utf8)!
        let client = APIClient(baseURL: "http://lazy-tool.test", session: mockSession(recorder: recorder))
        let viewModel = DiscussionViewModel(apiClient: client)

        await viewModel.createDefaultDiscussion(topic: "  系统 Agent 库  ", maxRounds: 9)

        let body = try #require(recorder.requests["/api/discussions/stream"])
        #expect(body["topic"] as? String == "系统 Agent 库")
        #expect(body["preset_id"] as? String == "technical_architecture")
        #expect(body["max_rounds"] as? Int == 8)
        #expect(body["participants"] == nil)
        #expect(viewModel.discussions.count == 1)
        #expect(viewModel.discussions[0].participants.map(\.name) == ["需求分析师", "架构工程师"])
        #expect(viewModel.discussions[0].summary == "ok")
    }
}

private func mockSession(recorder: MockURLProtocol.Recorder) -> URLSession {
    MockURLProtocol.register(recorder)
    let configuration = URLSessionConfiguration.ephemeral
    configuration.protocolClasses = [MockURLProtocol.self]
    configuration.httpAdditionalHeaders = ["X-Test-Recorder": recorder.id]
    return URLSession(configuration: configuration)
}

private final class MockURLProtocol: URLProtocol {
    final class Recorder: @unchecked Sendable {
        let id = UUID().uuidString
        var responses: [String: Data] = [:]
        var requests: [String: [String: Any]] = [:]
    }

    private static var recorders: [String: Recorder] = [:]
    private static let lock = NSLock()

    override class func canInit(with request: URLRequest) -> Bool {
        true
    }

    override class func canonicalRequest(for request: URLRequest) -> URLRequest {
        request
    }

    override func startLoading() {
        guard let url = request.url,
              let recorderID = request.value(forHTTPHeaderField: "X-Test-Recorder"),
              let recorder = Self.recorder(id: recorderID) else {
            client?.urlProtocol(self, didFailWithError: APIClientError.invalidResponse)
            return
        }
        let path = url.path
        if let body = request.httpBody,
           let json = try? JSONSerialization.jsonObject(with: body) as? [String: Any] {
            recorder.requests[path] = json
        }
        let data = recorder.responses[path] ?? Data()
        let response = HTTPURLResponse(url: url, statusCode: 200, httpVersion: nil, headerFields: ["Content-Type": "application/json"])!
        client?.urlProtocol(self, didReceive: response, cacheStoragePolicy: .notAllowed)
        client?.urlProtocol(self, didLoad: data)
        client?.urlProtocolDidFinishLoading(self)
    }

    override func stopLoading() {}

    static func register(_ recorder: Recorder) {
        lock.lock()
        recorders[recorder.id] = recorder
        lock.unlock()
    }

    private static func recorder(id: String) -> Recorder? {
        lock.lock()
        defer { lock.unlock() }
        return recorders[id]
    }
}
