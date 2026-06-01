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
            AppAgentKnowledgeItem(title: "讨论记录", content: "混合检索和引用方案")
        ])

        #expect(sources.map(\.title) == ["系统状态", "讨论记录"])
        #expect(sources.map(\.detail) == ["LazyTool 内部数据", "LazyTool 内部数据"])
        #expect(sources.map(\.snippet) == ["设备在线，最近任务成功", "混合检索和引用方案"])
    }

    @Test("search intent only enables search UI for lookup requests")
    func searchIntentOnlyEnablesSearchUIForLookupRequests() {
        #expect(AppAgentSearchIntent.shouldSearch("搜索最近讨论里的索引方案"))
        #expect(AppAgentSearchIntent.shouldSearch("帮我查一下最近失败的任务"))
        #expect(!AppAgentSearchIntent.shouldSearch("打开 API 设置"))
        #expect(!AppAgentSearchIntent.shouldSearch("关闭飞书"))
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
