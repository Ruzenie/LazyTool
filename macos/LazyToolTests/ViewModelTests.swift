import Testing
import Foundation
@testable import LazyToolCore

@Suite("DeviceViewModel Tests")
struct DeviceViewModelTests {
    @Test("updateDevice adds new device")
    func updateDeviceAddsNew() {
        let vm = DeviceViewModel(apiClient: APIClient(baseURL: "http://localhost:9999"))
        let device = Device(id: "d1", name: "Test", platform: "macos", isOnline: true)
        vm.updateDevice(device)
        #expect(vm.devices.count == 1)
        #expect(vm.devices[0].name == "Test")
    }

    @Test("updateDevice replaces existing device")
    func updateDeviceReplacesExisting() {
        let vm = DeviceViewModel(apiClient: APIClient(baseURL: "http://localhost:9999"))
        vm.updateDevice(Device(id: "d1", name: "Old", platform: "macos", isOnline: true))
        vm.updateDevice(Device(id: "d1", name: "New", platform: "macos", isOnline: false))
        #expect(vm.devices.count == 1)
        #expect(vm.devices[0].name == "New")
    }

    @Test("onlineCount filters correctly")
    func onlineCount() {
        let vm = DeviceViewModel(apiClient: APIClient(baseURL: "http://localhost:9999"))
        vm.updateDevice(Device(id: "d1", name: "A", platform: "macos", isOnline: true))
        vm.updateDevice(Device(id: "d2", name: "B", platform: "ios", isOnline: false))
        #expect(vm.onlineCount == 1)
    }
}

@Suite("TaskViewModel Tests")
struct TaskViewModelTests {
    @Test("filterByStatus returns matching tasks")
    func filterByStatus() {
        let vm = TaskViewModel(apiClient: APIClient(baseURL: "http://localhost:9999"))
        vm.tasks = [
            TaskRecord(id: "t1", name: "A", source: .rule, status: .success),
            TaskRecord(id: "t2", name: "B", source: .manual, status: .failed),
        ]
        vm.filterStatus = .failed
        #expect(vm.filteredTasks.count == 1)
        #expect(vm.filteredTasks[0].id == "t2")
    }

    @Test("addTask inserts at front")
    func addTaskInsertsAtFront() {
        let vm = TaskViewModel(apiClient: APIClient(baseURL: "http://localhost:9999"))
        vm.tasks = [TaskRecord(id: "t1", name: "Old", source: .rule, status: .success)]
        let newTask = TaskRecord(id: "t2", name: "New", source: .discussion, status: .running)
        vm.addTask(newTask)
        #expect(vm.tasks[0].id == "t2")
    }

    @Test("addTask updates existing task")
    func addTaskUpdatesExisting() {
        let vm = TaskViewModel(apiClient: APIClient(baseURL: "http://localhost:9999"))
        vm.tasks = [TaskRecord(id: "t1", name: "Old", source: .rule, status: .running)]
        vm.addTask(TaskRecord(id: "t1", name: "Old", source: .rule, status: .success))
        #expect(vm.tasks.count == 1)
        #expect(vm.tasks[0].status == .success)
    }
}

@Suite("AppAgent Search UI Tests")
struct AppAgentSearchUITests {
    @Test("search progress uses query, source search, evidence filtering, and thinking stages")
    func searchProgressStagesForPromptAndKnowledge() {
        let progress = AppAgentSearchProgress.started(
            query: "AI 搜索架构",
            sources: [
                AppAgentCitationSource(title: "LazyTool 讨论记录", detail: "讨论室", snippet: "混合检索、引用、评估"),
                AppAgentCitationSource(title: "search-architecture.md", detail: "/Documents/Projects", snippet: "FTS5、chunk、metadata")
            ]
        )

        #expect(progress.steps.map(\.title) == [
            "查询「AI 搜索架构」中",
            "搜索 LazyTool 讨论记录 中",
            "搜索 search-architecture.md 中",
            "找到 2 条候选，正在筛选证据",
            "思考中"
        ])
        #expect(progress.steps.map(\.phase) == [.querying, .searching, .searching, .filtering, .thinking])
    }

    @Test("pending search progress uses internal LazyTool source before response")
    func pendingSearchProgressUsesInternalSourceBeforeResponse() {
        let progress = AppAgentSearchProgress.pending(query: "最近讨论了什么")

        #expect(progress.sources.map(\.title) == ["LazyTool 内部数据"])
        #expect(progress.steps.map(\.title) == [
            "查询「最近讨论了什么」中",
            "搜索 LazyTool 内部数据 中",
            "找到 1 条候选，正在筛选证据",
            "思考中"
        ])
    }

    @Test("knowledge items map to citation sources")
    func knowledgeItemsMapToCitationSources() {
        let sources = AppAgentCitationSource.sources(from: [
            AppAgentKnowledgeItem(title: "系统状态", content: "设备在线，最近任务成功"),
            AppAgentKnowledgeItem(
                title: "实验一.md",
                content: "实验一 报告",
                sourceTitle: "课程资料",
                sourceType: "folder",
                relativePath: "课程A/实验一.md",
                parentPath: "课程A"
            )
        ])

        #expect(sources.map(\.title) == ["系统状态", "课程A/实验一.md"])
        #expect(sources.map(\.detail) == ["LazyTool 内部数据", "课程资料 / 课程A"])
        #expect(sources.map(\.snippet) == ["设备在线，最近任务成功", "实验一 报告"])
    }

    @Test("result navigation requires a completed search with citations")
    func resultNavigationRequiresCompletedSearchWithCitations() {
        let sources = [
            AppAgentCitationSource(title: "讨论记录", detail: "LazyTool 内部数据", snippet: "索引方案")
        ]

        #expect(AppAgentSearchResult.shouldShowNavigation(searchPerformed: true, sources: sources))
        #expect(!AppAgentSearchResult.shouldShowNavigation(searchPerformed: false, sources: sources))
        #expect(!AppAgentSearchResult.shouldShowNavigation(searchPerformed: true, sources: []))
    }

    @Test("media renderer accepts remote URLs and base64 data URLs")
    func mediaRendererAcceptsRemoteURLAndBase64DataURL() {
        let remote = SearchMediaResult(
            id: "m1",
            kind: .image,
            title: "远程图",
            sourceURL: nil,
            mediaURL: "https://example.com/a.png",
            base64Data: nil,
            mimeType: nil,
            thumbnailURL: nil,
            width: nil,
            height: nil,
            duration: nil,
            citationID: nil
        )
        let embedded = SearchMediaResult(
            id: "m2",
            kind: .video,
            title: "内嵌视频",
            sourceURL: nil,
            mediaURL: nil,
            base64Data: "data:video/mp4;base64,AAAA",
            mimeType: "video/mp4",
            thumbnailURL: nil,
            width: nil,
            height: nil,
            duration: nil,
            citationID: nil
        )

        #expect(AppAgentMediaRenderer.isRenderable(remote))
        #expect(AppAgentMediaRenderer.isRenderable(embedded))
        #expect(AppAgentMediaRenderer.decodedData(from: embedded.base64Data) != nil)
    }

    @Test("provider payload can request app agent default")
    func providerPayloadCanRequestAppAgentDefault() {
        let payload = ProviderConfigPayload(
            name: "deepseek",
            apiKey: "sk-test",
            baseURL: "https://api.deepseek.com",
            defaultModel: "deepseek-v4-pro",
            protocol: "openai_chat_completions",
            models: ["deepseek-v4-pro"],
            setAsAgentDefault: true
        )

        #expect(payload.body["set_as_agent_default"] as? Bool == true)
    }

    @Test("message copy feedback uses copied title")
    func messageCopyFeedbackUsesCopiedTitle() {
        #expect(AppAgentMessageActionFeedback.copied.title == "已复制")
    }

    @Test("message delete confirmation describes role-specific impact")
    func messageDeleteConfirmationDescribesRoleSpecificImpact() {
        let userConfirmation = AppAgentMessageDeleteConfirmation(role: .user)
        let assistantConfirmation = AppAgentMessageDeleteConfirmation(role: .assistant)

        #expect(userConfirmation.title == "删除这条消息？")
        #expect(userConfirmation.destructiveTitle == "删除")
        #expect(userConfirmation.cancelTitle == "取消")
        #expect(userConfirmation.message == "只会删除这条用户消息，不会删除后续 AI 回复。")
        #expect(assistantConfirmation.message == "只会删除这条 AI 回复，不会删除前后的聊天记录。")
    }

    @Test("agent response decodes ambiguous search choices")
    func agentResponseDecodesAmbiguousSearchChoices() throws {
        let data = """
        {
          "message":"找到多个可能位置，请先选择一个文件或目录。",
          "actions":[],
          "knowledge":[],
          "search_performed":true,
          "needs_selection":true,
          "search_choices":[{
            "id":"choice-1",
            "kind":"file",
            "source_id":"folder-docs",
            "source_title":"课程资料",
            "document_id":"doc-1",
            "title":"实验一.md",
            "relative_path":"课程A/实验一.md",
            "parent_path":"课程A",
            "snippet":"实验一 报告",
            "updated_at":"2026-06-01T06:00:00Z",
            "score":0.1
          }]
        }
        """.data(using: .utf8)!

        let response = try JSONDecoder.lazyTool.decode(AppAgentResponse.self, from: data)

        #expect(response.searchPerformed)
        #expect(response.needsSelection)
        #expect(response.searchChoices.first?.relativePath == "课程A/实验一.md")
    }

    @Test("agent response decodes mixed pipeline plan")
    func agentResponseDecodesMixedPipelinePlan() throws {
        let data = """
        {
          "message": "ok",
          "actions": [],
          "knowledge": [],
          "search_performed": true,
          "needs_selection": false,
          "pipeline": "mixed",
          "plan": [
            {"intent": "search", "query": "工具模块"},
            {"intent": "action", "query": "打开设置"}
          ]
        }
        """.data(using: .utf8)!

        let response = try JSONDecoder.lazyTool.decode(AppAgentResponse.self, from: data)

        #expect(response.pipeline == "mixed")
        #expect(response.plan.map(\.intent) == ["search", "action"])
    }
}

@Suite("HostedAgentSession Tests")
struct HostedAgentSessionTests {
    @Test("displayTranscript strips terminal control sequences")
    func displayTranscriptStripsTerminalControlSequences() {
        let session = HostedAgentSession(
            id: "s1",
            executor: "codex",
            workdir: "/tmp/project",
            status: .running,
            pid: 123,
            transcript: "\u{001B}[?2004h\u{001B}[>4;0m阅读项目\n\u{001B}[31m完成\u{001B}[0m",
            error: nil,
            waitingInput: false,
            lastPrompt: nil,
            startedAt: Date(),
            lastActivity: Date(),
            endedAt: nil
        )

        #expect(session.displayTranscript == "阅读项目\n完成")
    }

    @Test("displayTranscript renders terminal cursor rewrites")
    func displayTranscriptRendersCursorRewrites() {
        let session = HostedAgentSession(
            id: "s2",
            executor: "codex",
            workdir: "/tmp/project",
            status: .running,
            pid: 124,
            transcript: "\u{001B}[1;1Hold line\u{001B}[1;1Hnew\u{001B}[K\u{001B}[3;4HTip",
            error: nil,
            waitingInput: false,
            lastPrompt: nil,
            startedAt: Date(),
            lastActivity: Date(),
            endedAt: nil
        )

        #expect(session.displayTranscript == "new\n\n   Tip")
    }

    @Test("terminal submit uses carriage return for TUI enter")
    func terminalSubmitUsesCarriageReturnForTUIEnter() {
        #expect(HostedAgentSessionViewModel.terminalSubmitText("/resume") == "/resume\r")
        #expect(HostedAgentSessionViewModel.terminalSubmitText("", allowEmpty: true) == "\r")
        #expect(HostedAgentSessionViewModel.terminalSubmitText("   ") == "")
    }

    @MainActor
    @Test("incremental output deltas render identically to a full transcript")
    func incrementalDeltasMatchFullRender() {
        let vm = HostedAgentSessionViewModel(apiClient: APIClient(baseURL: "http://localhost:9999"))
        let full = "\u{001B}[31m中文\u{001B}[0m line1\nline2\u{001B}[1;1Htop"

        // Feed the transcript split across deltas, including a split that lands
        // in the middle of an escape sequence (mirrors backend coalescing).
        let chunks = ["\u{001B}[31m中", "文\u{001B}", "[0m line1\nline2\u{001B}[1;", "1Htop"]
        var acc = ""
        for (i, chunk) in chunks.enumerated() {
            acc += chunk
            let event = HostedAgentSessionEvent(
                type: i == 0 ? "agent.started" : "agent.output",
                sessionID: "s1",
                chunk: i == 0 ? nil : chunk,
                input: nil,
                session: makeSession(id: "s1", transcript: i == 0 ? "" : acc),
                timestamp: Date()
            )
            vm.applyEvent(event)
        }

        let incremental = vm.renderedTranscript(for: makeSession(id: "s1", transcript: full))
        #expect(incremental == TerminalScreenRenderer.render(full))
    }

    @MainActor
    private func makeSession(id: String, transcript: String) -> HostedAgentSession {
        HostedAgentSession(
            id: id, executor: "codex", workdir: "/tmp", status: .running, pid: 1,
            transcript: transcript, error: nil, waitingInput: false, lastPrompt: nil,
            startedAt: Date(), lastActivity: Date(), endedAt: nil
        )
    }
}

@Suite("RuleViewModel Tests")
struct RuleViewModelTests {
    @Test("startNewRule creates welcome message")
    func startNewRuleCreatesWelcomeMessage() {
        let vm = RuleViewModel(apiClient: APIClient(baseURL: "http://localhost:9999"))
        vm.startNewRule()
        #expect(vm.isCreatingNew == true)
        #expect(vm.chatMessages.count == 1)
        #expect(vm.chatMessages[0].role == .assistant)
    }

    @Test("confirmRule adds to list")
    func confirmRuleAddsToList() {
        let vm = RuleViewModel(apiClient: APIClient(baseURL: "http://localhost:9999"))
        vm.startNewRule()
        let rule = Rule(id: "r1", name: "Test Rule", isEnabled: true, triggerSummary: "test", actionSummary: "action", lastTriggered: nil, createdAt: Date())
        vm.confirmRule(rule)
        #expect(vm.rules.count == 1)
        #expect(vm.isCreatingNew == false)
        #expect(vm.selectedRuleID == "r1")
    }
}

@Suite("AppAgentViewModel Tests")
struct AppAgentViewModelTests {
    @Test("session persistence uses injected storage directory")
    func sessionPersistenceUsesInjectedStorageDirectory() throws {
        let directory = FileManager.default.temporaryDirectory
            .appendingPathComponent("LazyTool-AppAgentViewModelTests-\(UUID().uuidString)", isDirectory: true)
        let persistence = AppAgentSessionPersistence(directory: directory)
        let userID = UUID()
        let assistantID = UUID()
        let vm = AppAgentViewModel(
            apiClient: APIClient(baseURL: "http://localhost:9999"),
            persistence: persistence
        )
        vm.sessions = [
            AppAgentSession(
                id: "s1",
                messages: [
                    AppAgentMessage(id: userID, role: .user, content: "测试问题"),
                    AppAgentMessage(id: assistantID, role: .assistant, content: "测试回答")
                ]
            )
        ]
        vm.selectedSessionID = "s1"

        vm.deleteMessage(userID)

        let data = try Data(contentsOf: persistence.sessionsURL)
        let persisted = try JSONDecoder.lazyTool.decode([AppAgentSession].self, from: data)
        #expect(persisted.first?.messages.map { $0.id } == [assistantID])
    }

    @Test("deleteMessage removes only the selected message")
    func deleteMessageRemovesOnlySelectedMessage() {
        let userID = UUID()
        let assistantID = UUID()
        let vm = makeIsolatedAppAgentViewModel()
        vm.sessions = [
            AppAgentSession(
                id: "s1",
                messages: [
                    AppAgentMessage(id: userID, role: .user, content: "问题"),
                    AppAgentMessage(id: assistantID, role: .assistant, content: "回答")
                ]
            )
        ]
        vm.selectedSessionID = "s1"

        vm.deleteMessage(userID)

        #expect(vm.messages.map(\.id) == [assistantID])
    }

    @MainActor
    @Test("rethinkAssistantMessage removes answer and resends previous user message")
    func rethinkAssistantMessageRemovesAnswerAndResendsPreviousUserMessage() async throws {
        let userID = UUID()
        let assistantID = UUID()
        let recorder = AgentMessageMockURLProtocol.Recorder()
        recorder.responses["/api/agent/chat"] = """
        {"message":"重新回答","actions":[],"knowledge":[],"search_performed":false}
        """.data(using: .utf8)!
        recorder.responses["/api/agent/config"] = """
        {"provider":"deepseek","model":"deepseek-v4-pro","ready":true}
        """.data(using: .utf8)!
        let vm = makeIsolatedAppAgentViewModel(
            apiClient: APIClient(baseURL: "http://lazy-tool.test", session: agentMessageMockSession(recorder: recorder))
        )
        vm.sessions = [
            AppAgentSession(
                id: "s1",
                messages: [
                    AppAgentMessage(id: userID, role: .user, content: "原问题"),
                    AppAgentMessage(id: assistantID, role: .assistant, content: "旧回答")
                ]
            )
        ]
        vm.selectedSessionID = "s1"

        let response = await vm.rethinkAssistantMessage(assistantID)

        #expect(response?.message == "重新回答")
        #expect(vm.messages.filter { $0.id == userID }.count == 1)
        #expect(!vm.messages.contains { $0.id == assistantID })
        #expect(vm.messages.last?.role == .assistant)
        let body = try #require(recorder.requests["/api/agent/chat"])
        #expect(body["message"] as? String == "原问题")
    }

    @MainActor
    @Test("selectSearchChoice queries selected document and appends answer")
    func selectSearchChoiceQueriesSelectedDocumentAndAppendsAnswer() async throws {
        let recorder = AgentMessageMockURLProtocol.Recorder()
        recorder.responses["/api/search/query"] = """
        {
          "hits":[{
            "citation_id":"c1",
            "source_id":"folder-docs",
            "source_type":"folder",
            "source_title":"课程资料",
            "document_id":"doc-b",
            "chunk_id":"chunk-b",
            "title":"课程B/实验一.md",
            "uri":"file:///tmp/课程B/实验一.md",
            "relative_path":"课程B/实验一.md",
            "parent_path":"课程B",
            "file_name":"实验一.md",
            "extension":"md",
            "snippet":"实验一 Beta",
            "score":0.0,
            "updated_at":"2026-06-01T06:00:00Z"
          }],
          "needs_selection":false,
          "media":[],
          "latency_ms":1
        }
        """.data(using: .utf8)!
        let vm = makeIsolatedAppAgentViewModel(
            apiClient: APIClient(baseURL: "http://lazy-tool.test", session: agentMessageMockSession(recorder: recorder))
        )
        vm.sessions = [AppAgentSession(id: "s1")]
        vm.selectedSessionID = "s1"
        vm.lastSearchQuery = "实验一在哪"
        vm.searchChoices = [
            SearchChoice(
                id: "choice-b",
                kind: "file",
                sourceID: "folder-docs",
                sourceTitle: "课程资料",
                documentID: "doc-b",
                pathPrefix: nil,
                title: "实验一.md",
                relativePath: "课程B/实验一.md",
                parentPath: "课程B",
                snippet: "实验一 Beta",
                updatedAt: Date(timeIntervalSince1970: 0),
                score: 0
            )
        ]

        await vm.selectSearchChoice(vm.searchChoices[0])

        let body = try #require(recorder.requests["/api/search/query"])
        #expect(body["document_id"] as? String == "doc-b")
        #expect(vm.searchChoices.isEmpty)
        #expect(vm.citationSources.first?.title == "课程B/实验一.md")
        #expect(vm.messages.last?.role == .assistant)
    }
}

@Suite("DiscussionViewModel Tests")
struct DiscussionViewModelTests {
    @Test("renameDiscussion trims and updates topic")
    func renameDiscussionUpdatesTopic() {
        let vm = DiscussionViewModel(apiClient: APIClient(baseURL: "http://localhost:9999"))
        vm.discussions = [
            Discussion(
                id: "d1",
                topic: "旧方案",
                status: .active,
                participants: [],
                currentRound: 0,
                maxRounds: 3,
                consensusScore: 0,
                messages: [],
                summary: nil,
                createdAt: Date()
            )
        ]

        vm.renameDiscussion("d1", topic: "  新方案  ")

        #expect(vm.discussions[0].topic == "新方案")
    }

    @Test("renameDiscussion ignores blank topic")
    func renameDiscussionIgnoresBlankTopic() {
        let vm = DiscussionViewModel(apiClient: APIClient(baseURL: "http://localhost:9999"))
        vm.discussions = [
            Discussion(
                id: "d1",
                topic: "保留名称",
                status: .active,
                participants: [],
                currentRound: 0,
                maxRounds: 3,
                consensusScore: 0,
                messages: [],
                summary: nil,
                createdAt: Date()
            )
        ]

        vm.renameDiscussion("d1", topic: "   ")

        #expect(vm.discussions[0].topic == "保留名称")
    }

    @Test("deleteDiscussion removes discussion and clears selection")
    func deleteDiscussionRemovesDiscussionAndClearsSelection() {
        let vm = DiscussionViewModel(apiClient: APIClient(baseURL: "http://localhost:9999"))
        vm.discussions = [
            Discussion(
                id: "d1",
                topic: "待删讨论",
                status: .active,
                participants: [],
                currentRound: 0,
                maxRounds: 3,
                consensusScore: 0,
                messages: [],
                summary: nil,
                createdAt: Date()
            ),
            Discussion(
                id: "d2",
                topic: "保留讨论",
                status: .consensus,
                participants: [],
                currentRound: 3,
                maxRounds: 3,
                consensusScore: 0.9,
                messages: [],
                summary: "方案",
                createdAt: Date()
            )
        ]
        vm.selectedDiscussionID = "d1"
        vm.streamingDiscussionIDs = ["d1"]

        vm.deleteDiscussion("d1")

        #expect(vm.discussions.map(\.id) == ["d2"])
        #expect(vm.selectedDiscussionID == nil)
        #expect(vm.streamingDiscussionIDs.isEmpty)
    }
}

private func agentMessageMockSession(recorder: AgentMessageMockURLProtocol.Recorder) -> URLSession {
    AgentMessageMockURLProtocol.register(recorder)
    let configuration = URLSessionConfiguration.ephemeral
    configuration.protocolClasses = [AgentMessageMockURLProtocol.self]
    configuration.httpAdditionalHeaders = ["X-Agent-Message-Test-Recorder": recorder.id]
    return URLSession(configuration: configuration)
}

private func makeIsolatedAppAgentViewModel(apiClient: APIClient = APIClient(baseURL: "http://localhost:9999")) -> AppAgentViewModel {
    let directory = FileManager.default.temporaryDirectory
        .appendingPathComponent("LazyTool-AppAgentViewModelTests-\(UUID().uuidString)", isDirectory: true)
    return AppAgentViewModel(
        apiClient: apiClient,
        persistence: AppAgentSessionPersistence(directory: directory)
    )
}

private final class AgentMessageMockURLProtocol: URLProtocol {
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
              let recorderID = request.value(forHTTPHeaderField: "X-Agent-Message-Test-Recorder"),
              let recorder = Self.recorder(id: recorderID) else {
            client?.urlProtocol(self, didFailWithError: APIClientError.invalidResponse)
            return
        }
        if let body = request.httpBody,
           let json = try? JSONSerialization.jsonObject(with: body) as? [String: Any] {
            recorder.requests[url.path] = json
        }
        let data = recorder.responses[url.path] ?? Data()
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
