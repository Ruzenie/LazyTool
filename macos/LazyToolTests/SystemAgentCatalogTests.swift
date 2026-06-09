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

    @Test("APIClient probes models with transient provider config")
    func apiClientProbesModelsWithTransientProviderConfig() async throws {
        let recorder = MockURLProtocol.Recorder()
        recorder.responses["/api/providers/probe-models"] = """
        {"provider":"probe","models":["gpt-5.5","claude-sonnet-4-6"]}
        """.data(using: .utf8)!
        let client = APIClient(baseURL: "http://lazy-tool.test", session: mockSession(recorder: recorder))

        let models = try await client.probeModels(ProviderModelProbePayload(
            apiKey: "sk-test",
            baseURL: "https://api.example.com/v1",
            protocol: "openai_chat_completions"
        ))

        let body = try #require(recorder.requests["/api/providers/probe-models"])
        #expect(body["api_key"] as? String == "sk-test")
        #expect(body["base_url"] as? String == "https://api.example.com/v1")
        #expect(body["kind"] as? String == "text")
        #expect(body["protocol"] as? String == "openai_chat_completions")
        #expect(models == ["gpt-5.5", "claude-sonnet-4-6"])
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
    @Test("APIClient streams discussion with explicit system agent ids")
    func apiClientStreamsDiscussionWithExplicitSystemAgentIDs() async throws {
        let recorder = MockURLProtocol.Recorder()
        recorder.responses["/api/discussions/stream"] = """
        {"type":"started","message":"discussion started"}
        {"type":"final","consensus_reached":true,"consensus_score":0.9,"rounds_used":1,"final_plan":"ok"}

        """.data(using: .utf8)!
        let client = APIClient(baseURL: "http://lazy-tool.test", session: mockSession(recorder: recorder))

        try await client.streamDiscussion(
            topic: "系统 Agent 库",
            presetID: "technical_architecture",
            agentIDs: ["requirements_analyst", "test_engineer"],
            maxRounds: 2
        ) { _ in }

        let body = try #require(recorder.requests["/api/discussions/stream"])
        #expect(body["preset_id"] as? String == "technical_architecture")
        #expect(body["agent_ids"] as? [String] == ["requirements_analyst", "test_engineer"])
        #expect(body["participants"] == nil)
    }

    @MainActor
    @Test("DiscussionViewModel default discussion uses catalog preset")
    func discussionViewModelDefaultDiscussionUsesCatalogPreset() async throws {
        let recorder = MockURLProtocol.Recorder()
        recorder.responses["/api/discussion-presets"] = """
        [{"id":"technical_architecture","name":"技术架构方案","purpose":"评审架构","stages":["discussion"],"agent_ids":["requirements_analyst","architecture_engineer"],"recommended_rounds":3,"artifact_types":["solution_draft"]}]
        """.data(using: .utf8)!
        recorder.responses["/api/discussions"] = """
        {"id":"discussion-1","topic":"系统 Agent 库","preset_id":"technical_architecture","stage":"discussion","status":"idle","participants":[{"id":"requirements_analyst","name":"需求分析师","role":"澄清目标"},{"id":"architecture_engineer","name":"架构工程师","role":"设计方案"}],"messages":[],"artifacts":[],"suggested_next_action":"","active_run_id":"","stream_url":"/api/discussions/discussion-1/stream","max_rounds":8,"created_at":"2026-05-30T12:00:00Z","updated_at":"2026-05-30T12:00:00Z"}
        """.data(using: .utf8)!
        recorder.responses["/api/discussions/discussion-1/stage-actions"] = """
        {"session_id":"discussion-1","run_id":"run-1","stage":"discussion","status":"waiting_user","stream_url":"/api/discussions/discussion-1/stream?run_id=run-1"}
        """.data(using: .utf8)!
        recorder.responses["/api/discussions/discussion-1/stream"] = """
        {"type":"started","id":"discussion-1","run_id":"run-1","stage":"discussion","status":"running"}
        {"type":"message","id":"discussion-1","run_id":"run-1","stage":"discussion","status":"running","message":{"id":"m1","sender_type":"agent","sender_id":"requirements_analyst","content":"先澄清目标","round":1,"stage":"discussion","created_at":"2026-05-30T12:00:00Z"}}
        {"type":"final","id":"discussion-1","run_id":"run-1","stage":"discussion","status":"waiting_user"}

        """.data(using: .utf8)!
        recorder.responses["/api/discussions/discussion-1"] = """
        {"id":"discussion-1","topic":"系统 Agent 库","preset_id":"technical_architecture","stage":"discussion","status":"waiting_user","participants":[{"id":"requirements_analyst","name":"需求分析师","role":"澄清目标"},{"id":"architecture_engineer","name":"架构工程师","role":"设计方案"}],"messages":[{"id":"m1","sender_type":"agent","sender_id":"requirements_analyst","content":"先澄清目标","round":1,"stage":"discussion","created_at":"2026-05-30T12:00:00Z"}],"artifacts":[],"suggested_next_action":"generate_solution","active_run_id":"run-1","stream_url":"/api/discussions/discussion-1/stream","max_rounds":8,"created_at":"2026-05-30T12:00:00Z","updated_at":"2026-05-30T12:00:01Z"}
        """.data(using: .utf8)!
        let client = APIClient(baseURL: "http://lazy-tool.test", session: mockSession(recorder: recorder))
        let viewModel = DiscussionViewModel(apiClient: client)

        await viewModel.createDefaultDiscussion(topic: "  系统 Agent 库  ", maxRounds: 9)

        let body = try #require(recorder.requests["/api/discussions"])
        #expect(body["topic"] as? String == "系统 Agent 库")
        #expect(body["preset_id"] as? String == "technical_architecture")
        #expect(body["max_rounds"] as? Int == 8)
        #expect(body["stage_mode"] as? String == "guided")
        #expect(viewModel.discussions.count == 1)
        #expect(viewModel.discussions[0].participants.map(\.name) == ["需求分析师", "架构工程师"])
        #expect(viewModel.discussions[0].messages.map(\.content) == ["先澄清目标"])
        #expect(viewModel.discussions[0].suggestedNextAction == "generate_solution")
    }

    @MainActor
    @Test("DiscussionViewModel preset discussion can override selected system agents")
    func discussionViewModelPresetDiscussionCanOverrideSelectedSystemAgents() async throws {
        let recorder = MockURLProtocol.Recorder()
        recorder.responses["/api/discussions/stream"] = """
        {"type":"started","message":"discussion started"}
        {"type":"final","consensus_reached":true,"consensus_score":0.9,"rounds_used":1,"final_plan":"ok"}

        """.data(using: .utf8)!
        let client = APIClient(baseURL: "http://lazy-tool.test", session: mockSession(recorder: recorder))
        let viewModel = DiscussionViewModel(apiClient: client)
        let preset = DiscussionPreset(
            id: "technical_architecture",
            name: "技术架构方案",
            purpose: "评审架构",
            stages: ["discussion"],
            agentIDs: ["requirements_analyst", "architecture_engineer"],
            recommendedRounds: 3,
            artifactTypes: ["solution_draft"]
        )

        await viewModel.createPresetDiscussion(
            topic: "系统 Agent 库",
            preset: preset,
            selectedAgentIDs: ["requirements_analyst", "test_engineer"],
            maxRounds: 2
        )

        let body = try #require(recorder.requests["/api/discussions/stream"])
        #expect(body["preset_id"] as? String == "technical_architecture")
        #expect(body["agent_ids"] as? [String] == ["requirements_analyst", "test_engineer"])
        #expect(viewModel.discussions[0].participants.map(\.name) == ["需求分析师", "测试工程师"])
        #expect(viewModel.discussions[0].participants.map(\.role) == [
            "澄清目标、约束、边界、验收标准，识别未定义问题",
            "设计测试策略、验收用例、回归范围和可观测结果"
        ])
    }

    @MainActor
    @Test("DiscussionViewModel preset discussion omits override when agent selection matches preset")
    func discussionViewModelPresetDiscussionOmitsOverrideWhenSelectionMatchesPreset() async throws {
        let recorder = MockURLProtocol.Recorder()
        recorder.responses["/api/discussions/stream"] = """
        {"type":"started","message":"discussion started"}
        {"type":"final","consensus_reached":true,"consensus_score":0.9,"rounds_used":1,"final_plan":"ok"}

        """.data(using: .utf8)!
        let client = APIClient(baseURL: "http://lazy-tool.test", session: mockSession(recorder: recorder))
        let viewModel = DiscussionViewModel(apiClient: client)
        let preset = DiscussionPreset(
            id: "technical_architecture",
            name: "技术架构方案",
            purpose: "评审架构",
            stages: ["discussion"],
            agentIDs: ["requirements_analyst", "architecture_engineer"],
            recommendedRounds: 3,
            artifactTypes: ["solution_draft"]
        )

        await viewModel.createPresetDiscussion(
            topic: "系统 Agent 库",
            preset: preset,
            selectedAgentIDs: ["requirements_analyst", "architecture_engineer"],
            maxRounds: 2
        )

        let body = try #require(recorder.requests["/api/discussions/stream"])
        #expect(body["preset_id"] as? String == "technical_architecture")
        #expect(body["agent_ids"] == nil)
    }

    @Test("system agent selection keeps preset order before catalog extras")
    func systemAgentSelectionKeepsPresetOrderBeforeCatalogExtras() {
        let selected: Set<String> = [
            "test_engineer",
            "architecture_engineer",
            "requirements_analyst",
            "security_engineer"
        ]

        let ordered = SystemAgentSelection.orderedAgentIDs(
            selectedIDs: selected,
            presetIDs: ["requirements_analyst", "architecture_engineer"],
            catalogIDs: ["security_engineer", "requirements_analyst", "test_engineer", "architecture_engineer"]
        )

        #expect(ordered == [
            "requirements_analyst",
            "architecture_engineer",
            "security_engineer",
            "test_engineer"
        ])
    }

    @Test("discussion round input clamps to supported range")
    func discussionRoundInputClampsToSupportedRange() {
        #expect(DiscussionRoundSelection.normalized("1") == 2)
        #expect(DiscussionRoundSelection.normalized("6") == 6)
        #expect(DiscussionRoundSelection.normalized("12") == 8)
        #expect(DiscussionRoundSelection.normalized("abc", fallback: 5) == 5)
    }

    @Test("system agent selection restores preset when returning from custom mode")
    func systemAgentSelectionRestoresPresetWhenReturningFromCustomMode() {
        let restored = SystemAgentSelection.restoredPresetIDs(
            presetIDs: ["requirements_analyst", "architecture_engineer"],
            currentIDs: ["test_engineer"]
        )

        #expect(restored == Set(["requirements_analyst", "architecture_engineer"]))
    }

    @Test("discussion preset selector treats custom role as a catalog option")
    func discussionPresetSelectorTreatsCustomRoleAsCatalogOption() {
        #expect(DiscussionPresetSelection.customID == "custom_roles")
        #expect(DiscussionPresetSelection.isCustom("custom_roles"))
        #expect(!DiscussionPresetSelection.isCustom("technical_architecture"))
        #expect(DiscussionPresetSelection.mode(for: "custom_roles") == .customRoles)
        #expect(DiscussionPresetSelection.mode(for: "technical_architecture") == .systemPreset)
    }

    @Test("custom role selection combines system agents and hand written roles")
    func customRoleSelectionCombinesSystemAgentsAndHandWrittenRoles() {
        let participants = DiscussionParticipantBuilder.customParticipants(
            selectedSystemAgentIDs: ["architecture_engineer"],
            systemAgents: [
                SystemAgent(
                    id: "architecture_engineer",
                    name: "架构工程师",
                    category: "core",
                    role: "设计模块边界",
                    capabilities: ["architecture"],
                    defaultProvider: "openai",
                    defaultModel: "gpt-4o",
                    systemPrompt: "系统 prompt",
                    styleRules: [],
                    outputContract: "输出架构方案",
                    availableIn: ["discussion"]
                )
            ],
            customRoles: [
                DiscussionParticipantBuilder.CustomRole(
                    id: "custom-risk",
                    name: "风险审查",
                    role: "反方质疑",
                    provider: "anthropic",
                    model: "claude",
                    system: "找风险"
                )
            ]
        )

        #expect(participants.map(\.id) == ["architecture_engineer", "custom-risk"])
        #expect(participants[0].provider == "openai")
        #expect(participants[0].model == "gpt-4o")
        #expect(participants[0].system == "系统 prompt")
        #expect(participants[1].name == "风险审查")
    }

    @Test("local system agent catalog exposes display roles")
    func localSystemAgentCatalogExposesDisplayRoles() {
        #expect(SystemAgentCatalog.displayRole(for: "requirements_analyst") == "澄清目标、约束、边界、验收标准，识别未定义问题")
        #expect(SystemAgentCatalog.displayRole(for: "test_engineer") == "设计测试策略、验收用例、回归范围和可观测结果")
        #expect(SystemAgentCatalog.displayRole(for: "missing") == "系统 Agent")
    }

    @MainActor
    @Test("APIClient creates discussion artifact")
    func apiClientCreatesDiscussionArtifact() async throws {
        let recorder = MockURLProtocol.Recorder()
        recorder.responses["/api/discussions/artifacts"] = """
        {"artifact_type":"plan","content":"1. 拆分任务","agent_id":"plan_decomposer","agent_name":"计划拆解员"}
        """.data(using: .utf8)!
        let client = APIClient(baseURL: "http://lazy-tool.test", session: mockSession(recorder: recorder))

        let response = try await client.createDiscussionArtifact(
            topic: "讨论室优化",
            artifactType: .plan,
            summary: "方案",
            solutionDraft: "方案草案",
            planDraft: "计划草案",
            messages: [
                Discussion.DiscussionMessage(
                    id: "m1",
                    participantID: "architect",
                    content: "需要拆分计划",
                    round: 1,
                    timestamp: Date()
                ),
                Discussion.DiscussionMessage(
                    id: "human-1",
                    participantID: Discussion.humanParticipantID,
                    content: "用户补充约束",
                    round: 1,
                    timestamp: Date()
                )
            ],
            participants: [
                Discussion.Participant(id: "architect", name: "架构工程师", role: "方案", provider: "openai", model: "gpt-4o")
            ]
        )

        let body = try #require(recorder.requests["/api/discussions/artifacts"])
        #expect(body["topic"] as? String == "讨论室优化")
        #expect(body["artifact_type"] as? String == "plan")
        #expect(body["solution_draft"] as? String == "方案草案")
        #expect(body["plan_draft"] as? String == "计划草案")
        #expect(body["provider"] as? String == "openai")
        #expect(body["model"] as? String == "gpt-4o")
        let messages = try #require(body["messages"] as? [[String: Any]])
        #expect(messages[0]["participant"] as? String == "架构工程师")
        #expect(messages[1]["participant"] as? String == "用户")
        #expect(response.artifactType == .plan)
        #expect(response.content == "1. 拆分任务")
    }

    @MainActor
    @Test("APIClient creates session and posts stage action")
    func apiClientCreatesSessionAndPostsStageAction() async throws {
        let recorder = MockURLProtocol.Recorder()
        recorder.responses["/api/discussions"] = """
        {"id":"discussion-1","topic":"讨论室优化","preset_id":"technical_architecture","stage":"discussion","status":"idle","participants":[{"id":"requirements_analyst","name":"需求分析师","role":"澄清目标","provider":"openai","model":"gpt-4o","system":"sys"}],"messages":[],"artifacts":[],"suggested_next_action":"","active_run_id":"","stream_url":"/api/discussions/discussion-1/stream","max_rounds":2,"created_at":"2026-05-30T12:00:00Z","updated_at":"2026-05-30T12:00:00Z"}
        """.data(using: .utf8)!
        recorder.responses["/api/discussions/discussion-1/stage-actions"] = """
        {"session_id":"discussion-1","run_id":"run-1","stage":"discussion","status":"waiting_user","stream_url":"/api/discussions/discussion-1/stream?run_id=run-1"}
        """.data(using: .utf8)!
        let client = APIClient(baseURL: "http://lazy-tool.test", session: mockSession(recorder: recorder))

        let session = try await client.createDiscussionSession(
            topic: "讨论室优化",
            presetID: "technical_architecture",
            agentIDs: ["requirements_analyst"],
            maxRounds: 2,
            startImmediately: false
        )
        let action = try await client.postDiscussionStageAction(
            sessionID: session.id,
            action: "run_round",
            clientRequestID: "test-request"
        )

        let createBody = try #require(recorder.requests["/api/discussions"])
        #expect(createBody["stage_mode"] as? String == "guided")
        #expect(createBody["start_immediately"] as? Bool == false)
        #expect(createBody["agent_ids"] as? [String] == ["requirements_analyst"])
        let actionBody = try #require(recorder.requests["/api/discussions/discussion-1/stage-actions"])
        #expect(actionBody["action"] as? String == "run_round")
        #expect(actionBody["client_request_id"] as? String == "test-request")
        #expect(session.participants[0].provider == "openai")
        #expect(action.status == "waiting_user")
    }

    @Test("DiscussionStreamEvent decodes session message and artifact events")
    func discussionStreamEventDecodesSessionEvents() throws {
        let messageJSON = """
        {"type":"message","id":"discussion-1","run_id":"run-1","stage":"discussion","status":"running","message":{"id":"m1","sender_type":"agent","sender_id":"architecture_engineer","content":"先做 session","round":1,"stage":"discussion","created_at":"2026-05-30T12:00:00Z"}}
        """.data(using: .utf8)!
        let artifactJSON = """
        {"type":"artifact_updated","id":"discussion-1","run_id":"run-1","stage":"solution","status":"waiting_user","artifact":{"id":"a1","type":"solution_draft","stage":"solution","status":"ready","version":1,"content":"方案草案","content_json":{"recommended_solution":"方案草案","risks":["持久化失败"]},"source_message_ids":["m1"],"updated_at":"2026-05-30T12:00:00Z"}}
        """.data(using: .utf8)!

        let messageEvent = try JSONDecoder.lazyTool.decode(DiscussionStreamEvent.self, from: messageJSON)
        let artifactEvent = try JSONDecoder.lazyTool.decode(DiscussionStreamEvent.self, from: artifactJSON)

        #expect(messageEvent.sessionMessage?.senderID == "architecture_engineer")
        #expect(messageEvent.message == nil)
        #expect(artifactEvent.artifact?.type == "solution_draft")
        #expect(artifactEvent.artifact?.content == "方案草案")
        #expect(artifactEvent.artifact?.contentJSON != nil)
    }

    @Test("DiscussionSessionArtifact decodes null source message ids as empty")
    func discussionSessionArtifactDecodesNullSourceMessageIDsAsEmpty() throws {
        let json = """
        {"id":"a1","type":"working_note","stage":"discussion","status":"ready","version":1,"content":"工作文档","content_json":{"raw_text":"工作文档"},"source_message_ids":null,"updated_at":"2026-05-30T12:00:00Z"}
        """.data(using: .utf8)!

        let artifact = try JSONDecoder.lazyTool.decode(DiscussionSessionArtifact.self, from: json)

        #expect(artifact.sourceMessageIDs.isEmpty)
    }

    @Test("message post response decodes moderator classification details")
    func messagePostResponseDecodesClassificationDetails() throws {
        let json = """
        {"session_id":"discussion-1","message_id":"m1","classification":"mention","confidence":0.92,"target_agent_ids":["architecture_engineer"],"suggested_action":"run_round","reason":"matched @ mention to participant"}
        """.data(using: .utf8)!

        let response = try JSONDecoder.lazyTool.decode(DiscussionMessagePostResponse.self, from: json)

        #expect(response.classification == "mention")
        #expect(response.confidence == 0.92)
        #expect(response.targetAgentIDs == ["architecture_engineer"])
        #expect(response.reason == "matched @ mention to participant")
    }

    @MainActor
    @Test("DiscussionViewModel stores generated artifact drafts")
    func discussionViewModelStoresGeneratedArtifactDrafts() async throws {
        let recorder = MockURLProtocol.Recorder()
        recorder.responses["/api/discussions/artifacts"] = """
        {"artifact_type":"dispatch","content":"任务单草案","agent_id":"task_dispatcher","agent_name":"任务调度员"}
        """.data(using: .utf8)!
        let client = APIClient(baseURL: "http://lazy-tool.test", session: mockSession(recorder: recorder))
        let viewModel = DiscussionViewModel(apiClient: client)
        viewModel.discussions = [
            Discussion(
                id: "d1",
                topic: "讨论室优化",
                status: .consensus,
                participants: [
                    Discussion.Participant(id: "planner", name: "计划拆解员", role: "拆分")
                ],
                currentRound: 1,
                maxRounds: 3,
                consensusScore: 0.9,
                messages: [
                    Discussion.DiscussionMessage(
                        id: "m1",
                        participantID: "planner",
                        content: "拆任务",
                        round: 1,
                        timestamp: Date()
                    )
                ],
                summary: "方案",
                planDraft: "计划草案",
                createdAt: Date()
            )
        ]

        await viewModel.generateArtifact(.dispatch, for: "d1")

        #expect(viewModel.discussions[0].dispatchDraft == "任务单草案")
        let body = try #require(recorder.requests["/api/discussions/artifacts"])
        #expect(body["plan_draft"] as? String == "计划草案")
        #expect(viewModel.artifactGenerationIDs.isEmpty)
    }

    @MainActor
    @Test("DiscussionViewModel stores generated solution as draft without changing lifecycle")
    func discussionViewModelStoresGeneratedSolutionAsDraft() async throws {
        let recorder = MockURLProtocol.Recorder()
        recorder.responses["/api/discussions/artifacts"] = """
        {"artifact_type":"solution","content":"方案草案","agent_id":"solution_writer","agent_name":"方案整理员"}
        """.data(using: .utf8)!
        let client = APIClient(baseURL: "http://lazy-tool.test", session: mockSession(recorder: recorder))
        let viewModel = DiscussionViewModel(apiClient: client)
        viewModel.discussions = [
            Discussion(
                id: "d1",
                topic: "讨论室优化",
                status: .active,
                participants: [],
                currentRound: 1,
                maxRounds: 3,
                consensusScore: 0.2,
                messages: [],
                summary: nil,
                createdAt: Date()
            )
        ]

        await viewModel.generateArtifact(.solution, for: "d1")

        #expect(viewModel.discussions[0].solutionDraft == "方案草案")
        #expect(viewModel.discussions[0].summary == nil)
        #expect(viewModel.discussions[0].status == .active)
    }

    @MainActor
    @Test("DiscussionViewModel appends human input to selected discussion")
    func discussionViewModelAppendsHumanInput() {
        let viewModel = DiscussionViewModel(apiClient: APIClient(baseURL: "http://localhost:9999"))
        viewModel.discussions = [
            Discussion(
                id: "d1",
                topic: "讨论室优化",
                status: .active,
                participants: [],
                currentRound: 1,
                maxRounds: 3,
                consensusScore: 0.2,
                messages: [],
                summary: nil,
                createdAt: Date()
            )
        ]
        viewModel.selectedDiscussionID = "d1"

        viewModel.addHumanMessage("  我想先拿方案再拆计划  ")
        viewModel.addHumanMessage("   ")

        #expect(viewModel.discussions[0].messages.count == 1)
        #expect(viewModel.discussions[0].messages[0].participantID == Discussion.humanParticipantID)
        #expect(viewModel.discussions[0].messages[0].content == "我想先拿方案再拆计划")
        #expect(viewModel.discussions[0].messages[0].round == 1)
    }

    @MainActor
    @Test("APIClient starts hosted agent session with explicit mode")
    func apiClientStartsHostedAgentSessionWithExplicitMode() async throws {
        let recorder = MockURLProtocol.Recorder()
        recorder.responses["/api/agent-sessions"] = """
        {"id":"s1","executor":"codex","mode":"headless","workdir":"/tmp/project","status":"running","pid":1,"transcript":"","messages":[],"waiting_input":false,"processing":false,"started_at":"2026-05-30T12:00:00Z","last_activity":"2026-05-30T12:00:00Z"}
        """.data(using: .utf8)!
        let client = APIClient(baseURL: "http://lazy-tool.test", session: mockSession(recorder: recorder))

        let session = try await client.startAgentSession(
            executor: "codex",
            workdir: "/tmp/project",
            prompt: "执行讨论任务",
            mode: HostedAgentSession.SessionMode.headless.rawValue
        )

        let body = try #require(recorder.requests["/api/agent-sessions"])
        #expect(body["executor"] as? String == "codex")
        #expect(body["workdir"] as? String == "/tmp/project")
        #expect(body["prompt"] as? String == "执行讨论任务")
        #expect(body["mode"] as? String == "headless")
        #expect(session.mode == .headless)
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
