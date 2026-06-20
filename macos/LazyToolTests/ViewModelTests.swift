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

@Suite("App Toast Tests")
struct AppToastTests {
    @MainActor
    @Test("toast does not enter bell notifications")
    func toastDoesNotEnterBellNotifications() {
        let state = AppState()

        state.showToast("model list API returned HTTP 403", level: .error)

        #expect(state.toastMessages.count == 1)
        #expect(state.toastMessages[0].message == "model list API returned HTTP 403")
        #expect(state.toastMessages[0].level == .error)
        #expect(state.notifications.isEmpty)
    }
}

@Suite("AppAgent Action Tests")
struct AppAgentActionTests {
    @Test("appendAction adds automation request to existing assistant message once")
    func appendActionAddsAutomationRequestToExistingAssistantMessageOnce() {
        let persistenceDir = FileManager.default.temporaryDirectory.appendingPathComponent(UUID().uuidString)
        let vm = AppAgentViewModel(
            apiClient: APIClient(baseURL: "http://lazy-tool.test"),
            persistence: AppAgentSessionPersistence(directory: persistenceDir)
        )
        let messageID = UUID()
        let originalAction = AppAgentAction(type: "confirm_kill_process", payload: ["pid": "123"])
        vm.sessions = [
            AppAgentSession(
                id: "session-1",
                messages: [
                    AppAgentMessage(
                        id: messageID,
                        role: .assistant,
                        content: "确认终止进程？",
                        actions: [originalAction]
                    )
                ]
            )
        ]
        vm.selectedSessionID = "session-1"
        let automationAction = AppAgentAction(
            type: "automation_request",
            target: "123",
            payload: ["capability": "process.kill", "target": "123", "pid": "123", "force": "false", "device_id": "local-mac"]
        )

        #expect(vm.appendAction(automationAction, toMessageID: messageID))
        #expect(vm.appendAction(automationAction, toMessageID: messageID))

        let actions = vm.sessions[0].messages[0].actions
        #expect(actions == [originalAction, automationAction])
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

    @Test("thinking indicator stops after short assistant reply")
    func thinkingIndicatorStopsAfterShortAssistantReply() {
        #expect(AppAgentThinkingIndicator.shouldShow(
            activeSearchProgress: nil,
            isSending: true,
            lastMessageRole: .user
        ))
        #expect(!AppAgentThinkingIndicator.shouldShow(
            activeSearchProgress: nil,
            isSending: false,
            lastMessageRole: .assistant
        ))
        #expect(!AppAgentThinkingIndicator.shouldShow(
            activeSearchProgress: nil,
            isSending: true,
            lastMessageRole: .assistant
        ))
    }

    @Test("knowledge items map to citation sources")
    func knowledgeItemsMapToCitationSources() {
        let sources = AppAgentCitationSource.sources(from: [
            AppAgentKnowledgeItem(title: "系统状态", content: "设备在线，最近任务成功"),
            AppAgentKnowledgeItem(
                title: "实验一.md",
                content: "实验一 报告",
                uri: "file:///Users/me/课程A/实验一.md",
                sourceTitle: "课程资料",
                sourceType: "folder",
                relativePath: "课程A/实验一.md",
                parentPath: "课程A"
            )
        ])

        #expect(sources.map(\.title) == ["系统状态", "课程A/实验一.md"])
        #expect(sources.map(\.detail) == ["LazyTool 内部数据", "课程资料 / 课程A"])
        #expect(sources.map(\.snippet) == ["设备在线，最近任务成功", "实验一 报告"])
        // URI carries through so the source card can open the underlying file.
        #expect(sources.map(\.uri) == [nil, "file:///Users/me/课程A/实验一.md"])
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

    @Test("result navigation shows generated media")
    func resultNavigationShowsGeneratedMedia() {
        let media = SearchMediaResult(
            id: "generated-1",
            kind: .image,
            title: "生成图片",
            sourceURL: nil,
            mediaURL: nil,
            base64Data: "aW1hZ2U=",
            mimeType: "image/png",
            thumbnailURL: nil,
            width: nil,
            height: nil,
            duration: nil,
            citationID: nil
        )

        #expect(AppAgentSearchResult.shouldShowNavigation(searchPerformed: false, sources: [], media: [media]))
    }

    @Test("media download suggests safe filenames")
    func mediaDownloadSuggestsSafeFilenames() {
        let image = SearchMediaResult(
            id: "generated-1",
            kind: .image,
            title: "小狗/图片?",
            sourceURL: nil,
            mediaURL: nil,
            base64Data: "aW1hZ2U=",
            mimeType: "image/png",
            thumbnailURL: nil,
            width: nil,
            height: nil,
            duration: nil,
            citationID: nil
        )
        let video = SearchMediaResult(
            id: "generated-video-1",
            kind: .video,
            title: "短片",
            sourceURL: nil,
            mediaURL: "https://example.com/render/output.webm",
            base64Data: nil,
            mimeType: "video/mp4",
            thumbnailURL: nil,
            width: nil,
            height: nil,
            duration: nil,
            citationID: nil
        )

        #expect(AppAgentMediaDownload.suggestedFilename(for: image) == "小狗-图片.png")
        #expect(AppAgentMediaDownload.suggestedFilename(for: video) == "短片.webm")
    }

    @Test("media download writes base64 media to disk")
    func mediaDownloadWritesBase64MediaToDisk() async throws {
        let media = SearchMediaResult(
            id: "generated-1",
            kind: .video,
            title: "生成视频",
            sourceURL: nil,
            mediaURL: nil,
            base64Data: "dmlkZW8=",
            mimeType: "video/mp4",
            thumbnailURL: nil,
            width: nil,
            height: nil,
            duration: nil,
            citationID: nil
        )
        let destination = FileManager.default.temporaryDirectory
            .appendingPathComponent("LazyTool-MediaDownloadTests-\(UUID().uuidString)", isDirectory: true)
            .appendingPathComponent("video.mp4")

        try await AppAgentMediaDownload.save(media, to: destination)

        let saved = try Data(contentsOf: destination)
        #expect(String(data: saved, encoding: .utf8) == "video")
    }

    @Test("question rail highlight follows the prompt under interaction")
    func questionRailHighlightFollowsPromptUnderInteraction() {
        let activeID = UUID()
        let railHoveredID = UUID()
        let panelHoveredID = UUID()

        #expect(AppAgentQuestionRailVisualState.highlightedID(
            activeID: activeID,
            railHoveredID: nil,
            panelHoveredID: nil
        ) == activeID)
        #expect(AppAgentQuestionRailVisualState.highlightedID(
            activeID: activeID,
            railHoveredID: railHoveredID,
            panelHoveredID: nil
        ) == railHoveredID)
        #expect(AppAgentQuestionRailVisualState.highlightedID(
            activeID: activeID,
            railHoveredID: railHoveredID,
            panelHoveredID: panelHoveredID
        ) == panelHoveredID)
    }

    @Test("question rail panel highlight is owned by pointer prompt")
    func questionRailPanelHighlightIsOwnedByPointerPrompt() {
        let activeID = UUID()
        let railHoveredID = UUID()
        let panelHoveredID = UUID()

        #expect(AppAgentQuestionRailVisualState.highlightedID(
            activeID: activeID,
            railHoveredID: nil,
            panelHoveredID: nil,
            mode: .panel
        ) == nil)
        #expect(AppAgentQuestionRailVisualState.highlightedID(
            activeID: activeID,
            railHoveredID: railHoveredID,
            panelHoveredID: nil,
            mode: .panel
        ) == railHoveredID)
        #expect(AppAgentQuestionRailVisualState.highlightedID(
            activeID: activeID,
            railHoveredID: railHoveredID,
            panelHoveredID: panelHoveredID,
            mode: .panel
        ) == panelHoveredID)
    }

    @Test("question rail uses one visual surface for idle and hover")
    func questionRailUsesOneVisualSurfaceForIdleAndHover() {
        #expect(AppAgentQuestionRailVisualState.displayMode(hoveredID: nil) == .rail)
        #expect(AppAgentQuestionRailVisualState.displayMode(hoveredID: UUID()) == .panel)
    }

    @Test("question rail panel cursor aligns with idle rail cursor")
    func questionRailPanelCursorAlignsWithIdleRailCursor() {
        #expect(AppAgentQuestionRailLayout.cursorCenterTrailingOffset(for: .rail) == AppAgentQuestionRailLayout.cursorCenterTrailingOffset(for: .panel))
        #expect(AppAgentQuestionRailLayout.cursorCenterTrailingOffset(for: .rail) == 33)
        #expect(AppAgentQuestionRailLayout.panelRowTrailingPadding >= 0)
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
            kind: .text,
            apiKey: "sk-test",
            baseURL: "https://api.deepseek.com",
            defaultModel: "deepseek-v4-pro",
            protocol: "openai_chat_completions",
            models: ["deepseek-v4-pro"],
            setAsAgentDefault: true
        )

        #expect(payload.body["set_as_agent_default"] as? Bool == true)
        #expect(payload.body["kind"] as? String == "text")
    }

    @Test("provider payload can mark image provider kind")
    func providerPayloadCanMarkImageProviderKind() {
        let payload = ProviderConfigPayload(
            name: "openai-image",
            kind: .image,
            apiKey: "sk-test",
            baseURL: "https://api.openai.com/v1",
            defaultModel: "gpt-image-1",
            protocol: "openai_images",
            models: ["gpt-image-1"]
        )

        #expect(payload.body["kind"] as? String == "image")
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

    @Test("agent response decodes structured memory")
    func agentResponseDecodesStructuredMemory() throws {
        let data = """
        {
          "message":"ok",
          "actions":[],
          "knowledge":[],
          "search_performed":true,
          "memory":{
            "last_intent":"search",
            "last_pipeline":"search",
            "last_search_query":"工具模块",
            "last_resolved_targets":[{
              "type":"app_module",
              "title":"工具模块",
              "uri":"app://module/tools",
              "path":"internal/api/tools.go",
              "source_title":"LazyTool 内部数据",
              "summary":"工具模块位置"
            }],
            "active_task":{"topic":"工具模块","status":"answered"},
            "updated_at":"2026-06-01T06:00:00Z"
          }
        }
        """.data(using: .utf8)!

        let response = try JSONDecoder.lazyTool.decode(AppAgentResponse.self, from: data)

        #expect(response.memory.lastPipeline == "search")
        #expect(response.memory.lastSearchQuery == "工具模块")
        #expect(response.memory.lastResolvedTargets.first?.path == "internal/api/tools.go")
        #expect(response.memory.activeTask?.status == "answered")
    }

    @Test("agent response decodes research run reference")
    func agentResponseDecodesResearchRunReference() throws {
        let data = """
        {
          "message":"正在进行联网研究。",
          "actions":[],
          "knowledge":[],
          "search_performed":false,
          "pipeline":"research",
          "research_run_id":"research-run-1"
        }
        """.data(using: .utf8)!

        let response = try JSONDecoder.lazyTool.decode(AppAgentResponse.self, from: data)

        #expect(response.pipeline == "research")
        #expect(response.researchRunID == "research-run-1")
    }

    @Test("agent response decodes generated media")
    func agentResponseDecodesGeneratedMedia() throws {
        let data = """
        {
          "message":"已生成图片。",
          "actions":[],
          "knowledge":[],
          "search_performed":false,
          "pipeline":"media",
          "media":[{
            "id":"generated-image-1",
            "kind":"image",
            "title":"生成图片",
            "base64_data":"aW1hZ2U=",
            "mime_type":"image/png"
          }]
        }
        """.data(using: .utf8)!

        let response = try JSONDecoder.lazyTool.decode(AppAgentResponse.self, from: data)

        #expect(response.pipeline == "media")
        #expect(response.media.count == 1)
        #expect(response.media.first?.kind == .image)
        #expect(response.media.first?.base64Data == "aW1hZ2U=")
    }

    @Test("agent turn event decodes v2 route and result")
    func agentTurnEventDecodesV2RouteAndResult() throws {
        let data = """
        {
          "protocol_version":"v2",
          "event_id":"turn-1-000004",
          "turn_id":"turn-1",
          "sequence":4,
          "created_at":"2026-06-04T12:00:00Z",
          "type":"turn.completed",
          "payload":{
            "result":{
              "protocol_version":"v2",
              "turn_id":"turn-1",
              "message":"回答",
              "route":{"kind":"qa","name":"general_qa","query":"agent 如何落地"},
              "trace":[{"component":"router","message":"fallback qa"}]
            }
          }
        }
        """.data(using: .utf8)!

        let event = try JSONDecoder.lazyTool.decode(AgentTurnEvent.self, from: data)

        #expect(event.protocolVersion == "v2")
        #expect(event.turnID == "turn-1")
        #expect(event.payload?.result?.route.kind == "qa")
        #expect(event.payload?.result?.trace.first?.component == "router")
    }

    @Test("agent turn search result decodes evidence proposal and trace")
    func agentTurnSearchResultDecodesEvidenceProposalAndTrace() throws {
        let data = """
        {
          "protocol_version":"v2",
          "event_id":"turn-search-1-000006",
          "turn_id":"turn-search-1",
          "sequence":6,
          "created_at":"2026-06-04T12:00:02Z",
          "type":"turn.completed",
          "payload":{
            "result":{
              "protocol_version":"v2",
              "turn_id":"turn-search-1",
              "message":"本机找到了 2 条可能相关的结果。",
              "route":{
                "kind":"search",
                "name":"local_machine_search",
                "query":"预算表在哪",
                "scope":"local",
                "tags":["local","file"]
              },
              "evidence":[{
                "id":"local-1",
                "title":"预算表.xlsx",
                "uri":"local://agent-turn/turn-search-1/evidence/local-1",
                "snippet":"本机文件名匹配",
                "source":"spotlight"
              }],
              "proposals":[{
                "type":"search.select_target",
                "id":"select-local-result",
                "title":"选择本机结果",
                "payload":{
                  "control_action":"select_search_target",
                  "targets":[{
                    "id":"local-1",
                    "title":"预算表.xlsx",
                    "uri":"local://agent-turn/turn-search-1/evidence/local-1"
                  }]
                }
              }],
              "trace":[{
                "component":"search",
                "message":"spotlight returned local candidates",
                "data":{"provider":"spotlight","result_count":2}
              }]
            }
          }
        }
        """.data(using: .utf8)!

        let event = try JSONDecoder.lazyTool.decode(AgentTurnEvent.self, from: data)
        let result = event.payload?.result

        #expect(result?.route.kind == "search")
        #expect(result?.route.scope == "local")
        #expect(result?.evidence.first?.title == "预算表.xlsx")
        #expect(result?.evidence.first?.uri == "local://agent-turn/turn-search-1/evidence/local-1")
        #expect(result?.proposals.first?.type == "search.select_target")
        #expect(result?.proposals.first?.payload["control_action"] == .string("select_search_target"))
        #expect(result?.trace.first?.component == "search")
        #expect(result?.trace.first?.data["provider"] == .string("spotlight"))
        #expect(result?.trace.first?.data["result_count"] == .number(2))
    }

    @Test("agent turn research result decodes run artifact and escalation trace")
    func agentTurnResearchResultDecodesRunArtifactAndEscalationTrace() throws {
        let data = """
        {
          "protocol_version":"v2",
          "event_id":"turn-research-1-000006",
          "turn_id":"turn-research-1",
          "sequence":6,
          "created_at":"2026-06-04T12:00:03Z",
          "type":"turn.completed",
          "payload":{
            "result":{
              "protocol_version":"v2",
              "turn_id":"turn-research-1",
              "message":"正在进行联网研究。",
              "route":{
                "kind":"research",
                "name":"web_research",
                "query":"今天最新 AI 搜索产品动态",
                "scope":"network",
                "allow_network":true
              },
              "artifacts":[{
                "type":"research.run",
                "id":"research-run-1",
                "title":"联网研究",
                "payload":{
                  "research_run_id":"research-run-1",
                  "stream_url":"/api/research/runs/research-run-1/events",
                  "status":"queued"
                }
              }],
              "proposals":[{
                "type":"research.follow_run",
                "id":"turn-research-1-research-follow-run",
                "title":"查看联网研究进度",
                "payload":{"research_run_id":"research-run-1"}
              }],
              "trace":[{
                "component":"research",
                "message":"research run created",
                "data":{
                  "reason":"问题依赖最新或当前信息，直接回答证据不足，自动启动联网补研",
                  "mode":"smart",
                  "allow_network":true
                }
              }]
            }
          }
        }
        """.data(using: .utf8)!

        let event = try JSONDecoder.lazyTool.decode(AgentTurnEvent.self, from: data)
        let result = event.payload?.result

        #expect(result?.route.kind == "research")
        #expect(result?.artifacts.first?.payload["research_run_id"] == .string("research-run-1"))
        #expect(result?.artifacts.first?.payload["stream_url"] == .string("/api/research/runs/research-run-1/events"))
        #expect(result?.artifacts.first?.payload["status"] == .string("queued"))
        #expect(result?.proposals.first?.payload["research_run_id"] == .string("research-run-1"))
        #expect(result?.trace.first?.data["mode"] == .string("smart"))
        #expect(result?.trace.first?.data["allow_network"] == .bool(true))
        #expect(result?.trace.first?.data["reason"] == .string("问题依赖最新或当前信息，直接回答证据不足，自动启动联网补研"))
    }

    @Test("agent turn research event keeps raw projected payload fields")
    func agentTurnResearchEventKeepsRawProjectedPayloadFields() throws {
        let data = """
        {
          "protocol_version":"v2",
          "event_id":"turn-research-1-evt-research-1",
          "turn_id":"turn-research-1",
          "sequence":7,
          "created_at":"2026-06-04T12:00:04Z",
          "type":"research.evidence.accepted",
          "payload":{
            "research_run_id":"research-run-1",
            "research_event_id":"evt-research-1",
            "citation_id":3,
            "evidence_item":{
              "id":"ev-1",
              "url":"https://docs.example.com/research",
              "title":"Research Docs",
              "citation_id":3
            },
            "unknown_research_field":"kept"
          }
        }
        """.data(using: .utf8)!

        let event = try JSONDecoder.lazyTool.decode(AgentTurnEvent.self, from: data)
        let raw = event.payload?.raw

        #expect(event.type == "research.evidence.accepted")
        #expect(raw?["research_run_id"] == .string("research-run-1"))
        #expect(raw?["citation_id"] == .number(3))
        #expect(raw?["unknown_research_field"] == .string("kept"))
        if case let .object(evidence)? = raw?["evidence_item"] {
            #expect(evidence["citation_id"] == .number(3))
            #expect(evidence["title"] == .string("Research Docs"))
        } else {
            Issue.record("expected evidence_item object")
        }
    }

    @Test("agent turn action proposal exposes preview id")
    func agentTurnActionProposalExposesPreviewID() throws {
        let data = """
        {
          "protocol_version":"v2",
          "event_id":"turn-action-1-000006",
          "turn_id":"turn-action-1",
          "sequence":6,
          "created_at":"2026-06-04T12:00:05Z",
          "type":"turn.completed",
          "payload":{
            "result":{
              "protocol_version":"v2",
              "turn_id":"turn-action-1",
              "message":"请确认是否执行这个操作。",
              "route":{
                "kind":"action",
                "name":"open_app",
                "query":"打开飞书"
              },
              "proposals":[{
                "type":"action.execute",
                "id":"turn-action-1-action-execute",
                "title":"确认执行",
                "payload":{
                  "preview_id":"preview-action-1",
                  "capability":"macos.open_app",
                  "target":"飞书",
                  "risk":"low",
                  "requires_confirmation":true,
                  "summary":"将打开或切换到 飞书",
                  "device_id":"local-mac"
                }
              }]
            }
          }
        }
        """.data(using: .utf8)!

        let event = try JSONDecoder.lazyTool.decode(AgentTurnEvent.self, from: data)
        let proposal = try #require(event.payload?.result?.proposals.first)

        #expect(proposal.actionPreviewID == "preview-action-1")
        #expect(proposal.automationAction?.type == "automation_request")
        #expect(proposal.automationAction?.payload["preview_id"] == "preview-action-1")
        #expect(proposal.automationAction?.payload["capability"] == "macos.open_app")
    }

    @Test("agent turn discussion proposal exposes start action")
    func agentTurnDiscussionProposalExposesStartAction() throws {
        let data = """
        {
          "protocol_version":"v2",
          "event_id":"turn-discussion-1-000006",
          "turn_id":"turn-discussion-1",
          "sequence":6,
          "created_at":"2026-06-04T12:00:06Z",
          "type":"turn.completed",
          "payload":{
            "result":{
              "protocol_version":"v2",
              "turn_id":"turn-discussion-1",
              "message":"我可以为这个主题创建一个讨论室，确认后开始多角色推演。",
              "route":{
                "kind":"discussion",
                "name":"start_discussion_proposal",
                "query":"Agent 落地方案"
              },
              "proposals":[{
                "type":"discussion.start",
                "id":"turn-discussion-1-discussion-proposal",
                "title":"开始讨论",
                "payload":{
                  "proposal_id":"turn-discussion-1-discussion-proposal",
                  "topic":"Agent 落地方案",
                  "status":"proposal_created"
                }
              }]
            }
          }
        }
        """.data(using: .utf8)!

        let event = try JSONDecoder.lazyTool.decode(AgentTurnEvent.self, from: data)
        let action = try #require(event.payload?.result?.discussionStartActions.first)

        #expect(action.type == "start_discussion")
        #expect(action.payload["proposal_id"] == "turn-discussion-1-discussion-proposal")
        #expect(action.payload["topic"] == "Agent 落地方案")
        #expect(action.payload["status"] == "proposal_created")
        #expect(action.payload["route_kind"] == "discussion")
        #expect(action.payload["route_name"] == "start_discussion_proposal")
        #expect(action.payload["route_query"] == "Agent 落地方案")
    }

    @Test("agent turn workflow draft exposes edit workflow action")
    func agentTurnWorkflowDraftExposesEditWorkflowAction() throws {
        let data = """
        {
          "protocol_version":"v2",
          "event_id":"turn-workflow-1-000006",
          "turn_id":"turn-workflow-1",
          "sequence":6,
          "created_at":"2026-06-04T12:00:06Z",
          "type":"turn.completed",
          "payload":{
            "result":{
              "protocol_version":"v2",
              "turn_id":"turn-workflow-1",
              "message":"我生成了一份工作流草案。",
              "route":{"kind":"workflow","name":"create_workflow_draft","query":"打开飞书"},
              "proposals":[{
                "type":"workflow.draft",
                "id":"workflow-draft-1",
                "title":"编辑工作流",
                "payload":{
                  "workflow":{
                    "id":"workflow-draft-1",
                    "name":"打开飞书",
                    "description":"打开飞书",
                    "status":"draft",
                    "source":"agent_draft",
                    "nodes":[],
                    "edges":[],
                    "created_at":"2026-06-07T00:00:00Z",
                    "updated_at":"2026-06-07T00:00:00Z"
                  }
                }
              }]
            }
          }
        }
        """.data(using: .utf8)!

        let event = try JSONDecoder.lazyTool.decode(AgentTurnEvent.self, from: data)
        let action = try #require(event.payload?.result?.workflowDraftActions.first)

        #expect(action.type == "edit_workflow_draft")
        #expect(action.payload["workflow_id"] == "workflow-draft-1")
        #expect(action.payload["workflow_json"]?.contains("\"name\":\"打开飞书\"") == true)
    }

    @Test("agent turn event decodes string payload error")
    func agentTurnEventDecodesStringPayloadError() throws {
        let data = """
        {
          "protocol_version":"v2",
          "event_id":"turn-1-000005",
          "turn_id":"turn-1",
          "sequence":5,
          "created_at":"2026-06-04T12:00:01Z",
          "type":"turn.error",
          "payload":{
            "result":{
              "protocol_version":"v2",
              "turn_id":"turn-1",
              "message":"失败",
              "route":{"kind":"qa","name":"general_qa","query":"agent 如何落地"},
              "error":{"code":"turn_cancelled","message":"被取消"}
            },
            "error":"被取消"
          }
        }
        """.data(using: .utf8)!

        let event = try JSONDecoder.lazyTool.decode(AgentTurnEvent.self, from: data)

        #expect(event.payload?.error?.message == "被取消")
        #expect(event.payload?.result?.error?.code == "turn_cancelled")
    }

    @Test("research run event decodes flexible payload")
    func researchRunEventDecodesFlexiblePayload() throws {
        let data = """
        {
          "id":"evt-1",
          "run_id":"research-run-1",
          "type":"research.done",
          "created_at":"2026-06-01T06:00:00Z",
          "sequence":12,
          "payload":{
            "answer":"结论",
            "summary":"已完成联网研究",
            "stats":{
              "query_count":2,
              "search_result_count":5,
              "fetch_count":3,
              "accepted_evidence_count":2,
              "rejected_evidence_count":1
            },
            "evidence":[{
              "id":"ev-1",
              "url":"https://example.com",
              "canonical_url":"https://example.com",
              "title":"Example",
              "domain":"example.com",
              "source_type":"article",
              "status":"accepted",
              "reason":"ok",
              "snippet":"snippet",
              "score":0.8,
              "citation_id":1
            }]
          }
        }
        """.data(using: .utf8)!

        let event = try JSONDecoder.lazyTool.decode(ResearchRunEvent.self, from: data)

        #expect(event.type == "research.done")
        #expect(event.payload?.answer == "结论")
        #expect(event.payload?.stats?.acceptedEvidenceCount == 2)
        #expect(event.payload?.evidence?.first?.citationID == 1)
    }

    @Test("research accepted evidence event decodes single evidence item")
    func researchAcceptedEvidenceEventDecodesSingleEvidenceItem() throws {
        let data = """
        {
          "id":"evt-accepted-1",
          "run_id":"research-run-1",
          "type":"research.evidence.accepted",
          "created_at":"2026-06-01T06:00:00Z",
          "sequence":6,
          "payload":{
            "url":"https://docs.example.com/research",
            "title":"Research Docs",
            "domain":"docs.example.com",
            "source_type":"docs",
            "source_weight":0.2,
            "score":0.82,
            "content_length":1860,
            "matched_query_terms":3,
            "accepted_domain_count":1,
            "language":"zh",
            "evidence_item":{
              "id":"ev-1",
              "url":"https://docs.example.com/research",
              "canonical_url":"https://docs.example.com/research",
              "title":"Research Docs",
              "domain":"docs.example.com",
              "source_type":"docs",
              "source_weight":0.2,
              "language":"zh",
              "status":"accepted",
              "reason":"ok",
              "snippet":"snippet",
              "score":0.82
            }
          }
        }
        """.data(using: .utf8)!

        let event = try JSONDecoder.lazyTool.decode(ResearchRunEvent.self, from: data)

        #expect(event.payload?.title == "Research Docs")
        #expect(event.payload?.sourceType == "docs")
        #expect(event.payload?.sourceWeight == 0.2)
        #expect(event.payload?.language == "zh")
        #expect(event.payload?.contentLength == 1860)
        #expect(event.payload?.matchedQueryTerms == 3)
        #expect(event.payload?.acceptedDomainCount == 1)
        #expect(event.payload?.evidenceItem?.title == "Research Docs")
        #expect(event.payload?.evidenceItem?.sourceWeight == 0.2)
        #expect(event.payload?.evidenceItem?.language == "zh")
    }

    @Test("research process event decodes visible progress fields")
    func researchProcessEventDecodesVisibleProgressFields() throws {
        let data = """
        {
          "id":"evt-plan-1",
          "run_id":"research-run-1",
          "type":"research.plan.created",
          "created_at":"2026-06-01T06:00:00Z",
          "sequence":2,
          "payload":{
            "query_count":3,
            "max_queries":6,
            "max_search_results":8,
            "max_fetches":5,
            "max_concurrency":2,
            "max_run_seconds":90,
            "max_tokens":1200,
            "provider_quota":1,
            "evidence_count":2,
            "supported_claims":2,
            "weakly_supported_claims":1,
            "unsupported":0,
            "agreement_count":2,
            "conflict_count":0,
            "weak_count":1,
            "source_count":3,
            "domain_count":2,
            "source_types":["community","docs"],
            "conflicting_claims":["Docs 支持；Issue 不支持"],
            "citation_count":2,
            "coverage_ratio":0.75,
            "citation_coverage_ratio":0.5,
            "invalid_citations":[9],
            "unused_citations":[2],
            "status_code":200,
            "content_type":"application/pdf",
            "language":"en",
            "rendered":true,
            "content_length":720,
            "matched_query_terms":2,
            "accepted_domain_count":2,
            "status":"not_enough_for_conflict_matrix",
            "note":"ok",
            "notes":["visible"],
            "unsupported_claim_texts":["缺少引用的结论"],
            "weak_claim_texts":["证据主题匹配较弱的结论"]
          }
        }
        """.data(using: .utf8)!

        let event = try JSONDecoder.lazyTool.decode(ResearchRunEvent.self, from: data)

        #expect(event.payload?.queryCount == 3)
        #expect(event.payload?.maxQueries == 6)
        #expect(event.payload?.maxSearchResults == 8)
        #expect(event.payload?.maxFetches == 5)
        #expect(event.payload?.maxConcurrency == 2)
        #expect(event.payload?.maxRunSeconds == 90)
        #expect(event.payload?.maxTokens == 1200)
        #expect(event.payload?.providerQuota == 1)
        #expect(event.payload?.evidenceCount == 2)
        #expect(event.payload?.supportedClaims == 2)
        #expect(event.payload?.weaklySupportedClaims == 1)
        #expect(event.payload?.unsupported == 0)
        #expect(event.payload?.agreementCount == 2)
        #expect(event.payload?.conflictCount == 0)
        #expect(event.payload?.weakCount == 1)
        #expect(event.payload?.sourceCount == 3)
        #expect(event.payload?.domainCount == 2)
        #expect(event.payload?.sourceTypes == ["community", "docs"])
        #expect(event.payload?.conflictingClaims == ["Docs 支持；Issue 不支持"])
        #expect(event.payload?.citationCount == 2)
        #expect(event.payload?.coverageRatio == 0.75)
        #expect(event.payload?.citationCoverageRatio == 0.5)
        #expect(event.payload?.invalidCitations == [9])
        #expect(event.payload?.unusedCitations == [2])
        #expect(event.payload?.statusCode == 200)
        #expect(event.payload?.contentType == "application/pdf")
        #expect(event.payload?.language == "en")
        #expect(event.payload?.rendered == true)
        #expect(event.payload?.contentLength == 720)
        #expect(event.payload?.matchedQueryTerms == 2)
        #expect(event.payload?.acceptedDomainCount == 2)
        #expect(event.payload?.status == "not_enough_for_conflict_matrix")
        #expect(event.payload?.note == "ok")
        #expect(event.payload?.notes == ["visible"])
        #expect(event.payload?.unsupportedClaimTexts == ["缺少引用的结论"])
        #expect(event.payload?.weakClaimTexts == ["证据主题匹配较弱的结论"])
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

@Suite("Workflow Model Tests")
struct WorkflowModelTests {
    @Test("workflow decodes backend schema")
    func workflowDecodesBackendSchema() throws {
        let json = """
        {
          "id":"workflow-1",
          "name":"Morning setup",
          "description":"Open tools",
          "status":"draft",
          "source":"agent_draft",
          "nodes":[{
            "id":"node-1",
            "type":"automation.action",
            "title":"Open docs",
            "summary":"Open URL",
            "position":{"x":120,"y":180},
            "status":"ready",
            "config":{"capability":"browser.open_url","url":"https://example.com"}
          }],
          "edges":[],
          "created_at":"2026-06-07T00:00:00Z",
          "updated_at":"2026-06-07T00:00:00Z"
        }
        """.data(using: .utf8)!

        let workflow = try JSONDecoder.lazyTool.decode(Workflow.self, from: json)

        #expect(workflow.id == "workflow-1")
        #expect(workflow.nodes.first?.type == .automationAction)
        #expect(workflow.nodes.first?.config["capability"] == .string("browser.open_url"))
    }

    @Test("workflow node counts needs config")
    func workflowNodeCountsNeedsConfig() {
        let workflow = Workflow(
            id: "workflow-1",
            name: "Draft",
            description: "",
            status: .draft,
            source: .manual,
            nodes: [
                WorkflowNode(
                    id: "node-1",
                    type: .automationAction,
                    title: "Open app",
                    summary: "",
                    position: WorkflowPosition(x: 0, y: 0),
                    status: .needsConfig,
                    config: [:]
                )
            ],
            edges: [],
            createdAt: Date(),
            updatedAt: Date()
        )

        #expect(workflow.needsConfigCount == 1)
    }

    @Test("workflow decodes omitted optional backend fields")
    func workflowDecodesOmittedOptionalBackendFields() throws {
        let json = """
        {
          "id":"workflow-1",
          "name":"Draft",
          "status":"draft",
          "source":"manual",
          "nodes":[{
            "id":"node-trigger",
            "type":"trigger.manual",
            "title":"Start",
            "position":{"x":120,"y":180},
            "status":"ready"
          }],
          "edges":[{
            "id":"edge-1",
            "source_node_id":"node-trigger",
            "target_node_id":"node-trigger"
          }],
          "created_at":"2026-06-07T00:00:00Z",
          "updated_at":"2026-06-07T00:00:00Z"
        }
        """.data(using: .utf8)!

        let workflow = try JSONDecoder.lazyTool.decode(Workflow.self, from: json)

        #expect(workflow.description == "")
        #expect(workflow.nodes.first?.summary == "")
        #expect(workflow.nodes.first?.config == [:])
        #expect(workflow.edges.first?.label == "")
    }
}

@Suite("Workflow Run Tests")
struct WorkflowRunTests {
    @Test("workflow run decodes node outputs")
    func workflowRunDecodesNodeOutputs() throws {
        let json = """
        {
          "id":"run-1",
          "workflow_id":"workflow-1",
          "status":"succeeded",
          "trigger":"manual",
          "workflow_snapshot":{
            "id":"workflow-1",
            "name":"Flow",
            "status":"draft",
            "source":"manual",
            "nodes":[],
            "edges":[],
            "created_at":"2026-06-10T00:00:00Z",
            "updated_at":"2026-06-10T00:00:00Z"
          },
          "nodes":[{
            "run_id":"run-1",
            "node_id":"node-search",
            "title":"Research",
            "type":"search.step",
            "status":"succeeded",
            "input":{"query":"agent"},
            "output":{"answer":"result"},
            "logs":["done"],
            "duration_ms":42
          }],
          "events":[{
            "run_id":"run-1",
            "sequence":1,
            "type":"node.succeeded",
            "node_id":"node-search",
            "created_at":"2026-06-10T00:00:01Z"
          }],
          "created_at":"2026-06-10T00:00:00Z"
        }
        """.data(using: .utf8)!

        let run = try JSONDecoder.lazyTool.decode(WorkflowRun.self, from: json)

        #expect(run.id == "run-1")
        #expect(run.nodes.first?.output["answer"] == .string("result"))
        #expect(run.nodes.first?.outputSummary == "result")
        #expect(run.nodes.first?.durationMS == 42)
        #expect(run.nodes.first?.logs == ["done"])
        #expect(run.events.first?.sequence == 1)
    }

    @Test("workflow run API encodes slash IDs as path segments")
    func workflowRunAPIEncodesSlashIDsAsPathSegments() async throws {
        let recorder = AgentMessageMockURLProtocol.Recorder()
        recorder.responses["/api/workflows/workflow%2Fwith%2Fslash/runs"] = workflowRunResponseJSON(
            id: "run/slash",
            workflowID: "workflow/with/slash"
        )
        let client = APIClient(baseURL: "http://lazy-tool.test", session: agentMessageMockSession(recorder: recorder))

        let run = try await client.createWorkflowRun(id: "workflow/with/slash")

        #expect(run.workflowID == "workflow/with/slash")
        #expect(recorder.requestedPaths.contains("/api/workflows/workflow%2Fwith%2Fslash/runs"))
    }

    @MainActor
    @Test("workflow run event stream throws decoding error for malformed lines")
    func workflowRunEventStreamThrowsDecodingErrorForMalformedLines() async throws {
        let recorder = AgentMessageMockURLProtocol.Recorder()
        recorder.responses["/api/workflow-runs/run-1/events"] = "not-json\n".data(using: .utf8)!
        let client = APIClient(baseURL: "http://lazy-tool.test", session: agentMessageMockSession(recorder: recorder))

        do {
            try await client.streamWorkflowRunEvents(runID: "run-1") { _ in }
            Issue.record("expected decoding error")
        } catch APIClientError.decoding(let message) {
            #expect(message.contains("workflow run event"))
        } catch {
            Issue.record("expected decoding error, got \(error)")
        }
    }

    @MainActor
    @Test("workflow run event stream preserves HTTP error status")
    func workflowRunEventStreamPreservesHTTPErrorStatus() async throws {
        let recorder = AgentMessageMockURLProtocol.Recorder()
        recorder.statusCodes["/api/workflow-runs/run-1/events"] = 404
        recorder.responses["/api/workflow-runs/run-1/events"] = "workflow run not found\n".data(using: .utf8)!
        let client = APIClient(baseURL: "http://lazy-tool.test", session: agentMessageMockSession(recorder: recorder))

        do {
            try await client.streamWorkflowRunEvents(runID: "run-1") { _ in }
            Issue.record("expected HTTP status error")
        } catch APIClientError.httpStatus(let status, let message) {
            #expect(status == 404)
            #expect(message.contains("workflow run not found"))
        } catch {
            Issue.record("expected HTTP status error, got \(error)")
        }
    }
}

@Suite("WorkflowViewModel Tests")
struct WorkflowViewModelTests {
    @MainActor
    @Test("loadWorkflows selects first workflow")
    func loadWorkflowsSelectsFirstWorkflow() async throws {
        let recorder = AgentMessageMockURLProtocol.Recorder()
        recorder.responses["/api/workflows"] = """
        [{
          "id":"workflow-1",
          "name":"Morning setup",
          "description":"",
          "status":"draft",
          "source":"manual",
          "nodes":[],
          "edges":[],
          "created_at":"2026-06-07T00:00:00Z",
          "updated_at":"2026-06-07T00:00:00Z"
        }]
        """.data(using: .utf8)!
        let vm = WorkflowViewModel(apiClient: APIClient(baseURL: "http://lazy-tool.test", session: agentMessageMockSession(recorder: recorder)))

        await vm.loadWorkflows()

        #expect(vm.workflows.count == 1)
        #expect(vm.selectedWorkflowID == "workflow-1")
    }

    @MainActor
    @Test("startSelectedWorkflowRun stores and selects returned run")
    func startSelectedWorkflowRunStoresAndSelectsReturnedRun() async throws {
        let recorder = AgentMessageMockURLProtocol.Recorder()
        recorder.responses["/api/workflows/workflow-1/runs"] = workflowRunResponseJSON(id: "run-1", workflowID: "workflow-1")
        let vm = WorkflowViewModel(apiClient: APIClient(baseURL: "http://lazy-tool.test", session: agentMessageMockSession(recorder: recorder)))
        vm.selectedWorkflowID = "workflow-1"

        await vm.startSelectedWorkflowRun()

        #expect(vm.selectedRunID == "run-1")
        #expect(vm.selectedRun?.id == "run-1")
        #expect(vm.runSnapshots["run-1"]?.workflowID == "workflow-1")
        #expect(vm.runsByWorkflowID["workflow-1"]?.map(\.id) == ["run-1"])
    }

    @MainActor
    @Test("startSelectedWorkflowRun does not select stale run after workflow switch")
    func startSelectedWorkflowRunDoesNotSelectStaleRunAfterWorkflowSwitch() async throws {
        let recorder = AgentMessageMockURLProtocol.Recorder()
        recorder.responses["/api/workflows/workflow-1/runs"] = workflowRunResponseJSON(id: "run-1", workflowID: "workflow-1")
        recorder.responseDelay = 0.12
        let vm = WorkflowViewModel(apiClient: APIClient(baseURL: "http://lazy-tool.test", session: agentMessageMockSession(recorder: recorder)))
        vm.selectedWorkflowID = "workflow-1"

        let startTask = Task { await vm.startSelectedWorkflowRun() }
        let deadline = Date().addingTimeInterval(1)
        while recorder.requestedPaths.isEmpty && Date() < deadline {
            try await Task.sleep(nanoseconds: 5_000_000)
        }
        #expect(recorder.requestedPaths.contains("/api/workflows/workflow-1/runs"))
        vm.selectedWorkflowID = "workflow-2"
        await startTask.value

        #expect(vm.runSnapshots["run-1"]?.workflowID == "workflow-1")
        #expect(vm.selectedRunID == nil)
        #expect(vm.selectedRun == nil)
    }

    @MainActor
    @Test("selectWorkflowRun ignores runs from another workflow")
    func selectWorkflowRunIgnoresRunsFromAnotherWorkflow() throws {
        let run1 = try JSONDecoder.lazyTool.decode(WorkflowRun.self, from: workflowRunResponseJSON(id: "run-1", workflowID: "workflow-1"))
        let run2 = try JSONDecoder.lazyTool.decode(WorkflowRun.self, from: workflowRunResponseJSON(id: "run-2", workflowID: "workflow-2"))
        let vm = WorkflowViewModel(apiClient: APIClient(baseURL: "http://localhost:9999"))
        vm.selectedWorkflowID = "workflow-1"
        vm.runSnapshots = ["run-1": run1, "run-2": run2]
        vm.runsByWorkflowID = ["workflow-1": [run1], "workflow-2": [run2]]

        vm.selectWorkflowRun("run-2")

        #expect(vm.selectedRunID == nil)

        vm.selectWorkflowRun("run-1")

        #expect(vm.selectedRunID == "run-1")
        #expect(vm.selectedRun?.workflowID == "workflow-1")
    }

    @MainActor
    @Test("applyWorkflowRunEvent upserts background workflow run list")
    func applyWorkflowRunEventUpsertsBackgroundWorkflowRunList() async throws {
        let recorder = AgentMessageMockURLProtocol.Recorder()
        recorder.responses["/api/workflow-runs/run-1"] = workflowRunResponseJSON(id: "run-1", workflowID: "workflow-1")
        let vm = WorkflowViewModel(apiClient: APIClient(baseURL: "http://lazy-tool.test", session: agentMessageMockSession(recorder: recorder)))
        vm.selectedWorkflowID = "workflow-2"
        let event = try JSONDecoder.lazyTool.decode(WorkflowRunEvent.self, from: workflowRunEventJSON(runID: "run-1", sequence: 1))

        await vm.applyWorkflowRunEvent(event)

        #expect(vm.runSnapshots["run-1"]?.workflowID == "workflow-1")
        #expect(vm.runsByWorkflowID["workflow-1"]?.map(\.id) == ["run-1"])
    }

    @MainActor
    @Test("retry selected run node restarts watcher for running run")
    func retrySelectedRunNodeRestartsWatcherForRunningRun() async throws {
        let recorder = AgentMessageMockURLProtocol.Recorder()
        recorder.responses["/api/workflow-runs/run-1/nodes/node-search/retry"] = workflowRunResponseJSON(
            id: "run-1",
            workflowID: "workflow-1",
            status: "running"
        )
        recorder.responses["/api/workflow-runs/run-1/events"] = Data()
        let vm = WorkflowViewModel(apiClient: APIClient(baseURL: "http://lazy-tool.test", session: agentMessageMockSession(recorder: recorder)))
        vm.selectedWorkflowID = "workflow-1"
        vm.selectedRunID = "run-1"

        await vm.retrySelectedRunNode(nodeID: "node-search")
        let deadline = Date().addingTimeInterval(1)
        while !recorder.requestedPaths.contains("/api/workflow-runs/run-1/events") && Date() < deadline {
            try await Task.sleep(nanoseconds: 5_000_000)
        }

        #expect(recorder.requestedPaths.contains("/api/workflow-runs/run-1/events"))
    }

    @MainActor
    @Test("updateNodePosition changes selected workflow node")
    func updateNodePositionChangesSelectedWorkflowNode() {
        let vm = WorkflowViewModel(apiClient: APIClient(baseURL: "http://localhost:9999"))
        vm.workflows = [
            Workflow(
                id: "workflow-1",
                name: "Draft",
                description: "",
                status: .draft,
                source: .manual,
                nodes: [
                    WorkflowNode(
                        id: "node-1",
                        type: .triggerManual,
                        title: "Start",
                        position: WorkflowPosition(x: 0, y: 0),
                        status: .ready
                    )
                ],
                edges: [],
                createdAt: Date(),
                updatedAt: Date()
            )
        ]
        vm.selectedWorkflowID = "workflow-1"

        vm.updateNodePosition(nodeID: "node-1", position: WorkflowPosition(x: 240, y: 160))

        #expect(vm.selectedWorkflow?.nodes.first?.position == WorkflowPosition(x: 240, y: 160))
    }

    @MainActor
    @Test("createManualWorkflow posts starter workflow")
    func createManualWorkflowPostsStarterWorkflow() async throws {
        let recorder = AgentMessageMockURLProtocol.Recorder()
        recorder.responses["/api/workflows"] = """
        {
          "id":"workflow-created",
          "name":"手动工作流",
          "description":"",
          "status":"draft",
          "source":"manual",
          "nodes":[{
            "id":"node-trigger",
            "type":"trigger.manual",
            "title":"手动开始",
            "summary":"手动触发或预览这个工作流",
            "position":{"x":120,"y":180},
            "status":"ready",
            "config":{}
          }],
          "edges":[],
          "created_at":"2026-06-07T00:00:00Z",
          "updated_at":"2026-06-07T00:00:00Z"
        }
        """.data(using: .utf8)!
        let vm = WorkflowViewModel(apiClient: APIClient(baseURL: "http://lazy-tool.test", session: agentMessageMockSession(recorder: recorder)))

        await vm.createManualWorkflow()

        #expect(vm.selectedWorkflowID == "workflow-created")
        #expect(vm.selectedWorkflow?.nodes.first?.type == .triggerManual)
        #expect(recorder.requests["/api/workflows"]?["source"] as? String == "manual")
    }

    @MainActor
    @Test("addNode appends node and edge to selected workflow")
    func addNodeAppendsNodeAndEdgeToSelectedWorkflow() {
        let vm = WorkflowViewModel(apiClient: APIClient(baseURL: "http://localhost:9999"))
        vm.workflows = [
            Workflow(
                id: "workflow-1",
                name: "Draft",
                description: "",
                status: .draft,
                source: .manual,
                nodes: [
                    WorkflowNode(
                        id: "node-trigger",
                        type: .triggerManual,
                        title: "Start",
                        position: WorkflowPosition(x: 120, y: 180),
                        status: .ready
                    )
                ],
                edges: [],
                createdAt: Date(),
                updatedAt: Date()
            )
        ]
        vm.selectedWorkflowID = "workflow-1"
        vm.selectedNodeID = "node-trigger"

        vm.addNode(type: .agentStep)

        #expect(vm.selectedWorkflow?.nodes.count == 2)
        #expect(vm.selectedWorkflow?.nodes.last?.type == .agentStep)
        #expect(vm.selectedWorkflow?.edges.last?.sourceNodeID == "node-trigger")
    }

    @Test("connectNodes adds an edge and rejects duplicates and self-loops")
    func connectNodesAddsEdgeRejectsDuplicatesAndSelfLoops() {
        let vm = WorkflowViewModel(apiClient: APIClient(baseURL: "http://localhost:9999"))
        vm.workflows = [
            Workflow(
                id: "workflow-1",
                name: "Draft",
                description: "",
                status: .draft,
                source: .manual,
                nodes: [
                    WorkflowNode(id: "node-a", type: .triggerManual, title: "A", position: WorkflowPosition(x: 0, y: 0), status: .ready),
                    WorkflowNode(id: "node-b", type: .outputNotify, title: "B", position: WorkflowPosition(x: 200, y: 0), status: .ready)
                ],
                edges: [],
                createdAt: Date(),
                updatedAt: Date()
            )
        ]
        vm.selectedWorkflowID = "workflow-1"

        #expect(vm.connectNodes(from: "node-a", to: "node-b") == true)
        #expect(vm.selectedWorkflow?.edges.count == 1)
        // Duplicate edge rejected.
        #expect(vm.connectNodes(from: "node-a", to: "node-b") == false)
        // Self-loop rejected.
        #expect(vm.connectNodes(from: "node-a", to: "node-a") == false)
        // Unknown node rejected.
        #expect(vm.connectNodes(from: "node-a", to: "node-missing") == false)
        #expect(vm.selectedWorkflow?.edges.count == 1)
    }

    @Test("removeEdge deletes a matching edge")
    func removeEdgeDeletesMatchingEdge() {
        let vm = WorkflowViewModel(apiClient: APIClient(baseURL: "http://localhost:9999"))
        vm.workflows = [
            Workflow(
                id: "workflow-1",
                name: "Draft",
                description: "",
                status: .draft,
                source: .manual,
                nodes: [
                    WorkflowNode(id: "node-a", type: .triggerManual, title: "A", position: WorkflowPosition(x: 0, y: 0), status: .ready),
                    WorkflowNode(id: "node-b", type: .outputNotify, title: "B", position: WorkflowPosition(x: 200, y: 0), status: .ready)
                ],
                edges: [WorkflowEdge(id: "edge-a-b", sourceNodeID: "node-a", targetNodeID: "node-b")],
                createdAt: Date(),
                updatedAt: Date()
            )
        ]
        vm.selectedWorkflowID = "workflow-1"

        #expect(vm.removeEdge(id: "edge-a-b") == true)
        #expect(vm.selectedWorkflow?.edges.isEmpty == true)
        #expect(vm.removeEdge(id: "edge-a-b") == false)
    }

    @Test("updateEdgeLabel edits a matching edge label")
    func updateEdgeLabelEditsMatchingEdgeLabel() {
        let vm = WorkflowViewModel(apiClient: APIClient(baseURL: "http://localhost:9999"))
        vm.workflows = [
            Workflow(
                id: "workflow-1",
                name: "Draft",
                description: "",
                status: .draft,
                source: .manual,
                nodes: [
                    WorkflowNode(id: "node-a", type: .triggerManual, title: "A", position: WorkflowPosition(x: 0, y: 0), status: .ready),
                    WorkflowNode(id: "node-b", type: .outputNotify, title: "B", position: WorkflowPosition(x: 200, y: 0), status: .ready)
                ],
                edges: [WorkflowEdge(id: "edge-a-b", sourceNodeID: "node-a", targetNodeID: "node-b")],
                createdAt: Date(),
                updatedAt: Date()
            )
        ]
        vm.selectedWorkflowID = "workflow-1"

        #expect(vm.updateEdgeLabel(id: "edge-a-b", label: " true ") == true)
        #expect(vm.selectedWorkflow?.edges.first?.label == "true")
        #expect(vm.updateEdgeLabel(id: "missing", label: "false") == false)
    }

    @MainActor
    @Test("runSelectedWorkflowPreview returns preview actions")
    func runSelectedWorkflowPreviewReturnsPreviewActions() async throws {
        let recorder = AgentMessageMockURLProtocol.Recorder()
        recorder.responses["/api/workflows/workflow-1"] = """
        {
          "id":"workflow-1",
          "name":"Draft",
          "description":"",
          "status":"draft",
          "source":"manual",
          "nodes":[],
          "edges":[],
          "created_at":"2026-06-07T00:00:00Z",
          "updated_at":"2026-06-07T00:00:00Z"
        }
        """.data(using: .utf8)!
        recorder.responses["/api/workflows/workflow-1/preview"] = """
        {
          "nodes":[{
            "node_id":"node-codex",
            "title":"Codex",
            "action":{
              "type":"run_executor",
              "target":"codex",
              "payload":{
                "executor":"codex",
                "mode":"headless",
                "prompt":"Summarize this repo",
                "workdir":"/tmp/project"
              }
            }
          }],
          "blocked":[]
        }
        """.data(using: .utf8)!
        let vm = WorkflowViewModel(apiClient: APIClient(baseURL: "http://lazy-tool.test", session: agentMessageMockSession(recorder: recorder)))
        let now = Date(timeIntervalSince1970: 1_700_000_000)
        vm.workflows = [
            Workflow(
                id: "workflow-1",
                name: "Draft",
                description: "",
                status: .draft,
                source: .manual,
                nodes: [
                    WorkflowNode(
                        id: "node-codex",
                        type: .agentStep,
                        title: "Codex",
                        position: WorkflowPosition(x: 120, y: 180),
                        status: .ready,
                        config: [
                            "template_id": .string("agent.codex"),
                            "executor": .string("codex"),
                            "mode": .string("headless"),
                            "prompt": .string("Summarize this repo"),
                            "workdir": .string("/tmp/project")
                        ]
                    )
                ],
                edges: [],
                createdAt: now,
                updatedAt: now
            )
        ]
        vm.selectedWorkflowID = "workflow-1"

        let actions = await vm.runSelectedWorkflowPreview()

        #expect(actions.count == 1)
        #expect(actions.first?.type == "run_executor")
        #expect(actions.first?.payload["mode"] == "headless")
        #expect(actions.first?.payload["prompt"] == "Summarize this repo")
        #expect(vm.previewPlan?.nodes.count == 1)
        #expect(recorder.requests["/api/workflows/workflow-1"]?["id"] as? String == "workflow-1")
    }
}

@Suite("Workflow Navigation Tests")
struct WorkflowNavigationTests {
    @Test("rules navigation slot is labeled workflow")
    func rulesNavigationSlotIsLabeledWorkflow() {
        #expect(NavigationPage.rules.rawValue == "工作流")
    }

    @Test("assets navigation slot is available")
    func assetsNavigationSlotIsAvailable() {
        #expect(NavigationPage.assets.rawValue == "资产中心")
        #expect(NavigationPage.assets.icon == "shippingbox")
        #expect(NavigationPage.allCases.contains(.assets))
    }
}

@Suite("AppAgentViewModel Tests")
struct AppAgentViewModelTests {
    @Test("app agent session decodes old files with empty draft and memory")
    func appAgentSessionDecodesOldFilesWithEmptyDraftAndMemory() throws {
        let json = """
        [{
          "id":"s1",
          "title":"旧会话",
          "createdAt":"2026-06-01T06:00:00Z",
          "updatedAt":"2026-06-01T06:00:00Z",
          "messages":[]
        }]
        """.data(using: .utf8)!

        let sessions = try JSONDecoder.lazyTool.decode([AppAgentSession].self, from: json)

        #expect(sessions.first?.draftText == "")
        #expect(sessions.first?.memory == AppAgentMemory())
    }

    @Test("app agent message persists search result state")
    func appAgentMessagePersistsSearchResultState() throws {
        let message = AppAgentMessage(
            role: .assistant,
            content: "答案 [1]",
            citationSources: [
                AppAgentCitationSource(
                    id: "c1",
                    title: "搜索模块",
                    detail: "LazyTool 内部数据",
                    snippet: "搜索模块负责混合检索"
                )
            ],
            searchChoices: [
                SearchChoice(
                    id: "choice-1",
                    kind: "file",
                    sourceID: "folder-docs",
                    sourceTitle: "课程资料",
                    documentID: "doc-1",
                    pathPrefix: nil,
                    title: "实验一.md",
                    relativePath: "课程A/实验一.md",
                    parentPath: "课程A",
                    snippet: "实验一 报告",
                    updatedAt: Date(timeIntervalSince1970: 0),
                    score: 0.1
                )
            ],
            searchMedia: [
                SearchMediaResult(
                    id: "media-1",
                    kind: .image,
                    title: "示例图",
                    sourceURL: "https://example.com/page",
                    mediaURL: "https://example.com/image.png",
                    base64Data: nil,
                    mimeType: "image/png",
                    thumbnailURL: nil,
                    width: 640,
                    height: 480,
                    duration: nil,
                    citationID: "c1"
                )
            ],
            searchPerformed: true,
            searchQuery: "搜索模块"
        )
        let encoder = JSONEncoder()
        encoder.dateEncodingStrategy = .iso8601
        let data = try encoder.encode(message)

        let decoded = try JSONDecoder.lazyTool.decode(AppAgentMessage.self, from: data)

        #expect(decoded.searchPerformed)
        #expect(decoded.kind == .text)
        #expect(decoded.searchQuery == "搜索模块")
        #expect(decoded.citationSources.first?.title == "搜索模块")
        #expect(decoded.searchChoices.first?.relativePath == "课程A/实验一.md")
        #expect(decoded.searchMedia.first?.mediaURL == "https://example.com/image.png")
    }

    @Test("legacy agent message defaults to text kind")
    func legacyAgentMessageDefaultsToTextKind() throws {
        let data = """
        {
          "id":"00000000-0000-0000-0000-000000000001",
          "role":"assistant",
          "content":"旧消息",
          "createdAt":"2026-06-01T06:00:00Z",
          "actions":[],
          "citationSources":[],
          "searchChoices":[],
          "searchMedia":[],
          "searchPerformed":false
        }
        """.data(using: .utf8)!

        let decoded = try JSONDecoder.lazyTool.decode(AppAgentMessage.self, from: data)

        #expect(decoded.kind == .text)
        #expect(decoded.researchRunID == nil)
    }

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
    @Test("session draft persists per selected session")
    func sessionDraftPersistsPerSelectedSession() throws {
        let directory = FileManager.default.temporaryDirectory
            .appendingPathComponent("LazyTool-AppAgentDraftTests-\(UUID().uuidString)", isDirectory: true)
        let persistence = AppAgentSessionPersistence(directory: directory)
        let vm = AppAgentViewModel(apiClient: APIClient(baseURL: "http://localhost:9999"), persistence: persistence)
        vm.sessions = [
            AppAgentSession(id: "s1"),
            AppAgentSession(id: "s2")
        ]

        vm.selectedSessionID = "s1"
        vm.updateSelectedDraft("查工具模块")
        vm.selectedSessionID = "s2"
        vm.updateSelectedDraft("查搜索模块")

        let reloaded = AppAgentViewModel(apiClient: APIClient(baseURL: "http://localhost:9999"), persistence: persistence)

        #expect(reloaded.sessions.first(where: { $0.id == "s1" })?.draftText == "查工具模块")
        #expect(reloaded.sessions.first(where: { $0.id == "s2" })?.draftText == "查搜索模块")
    }

    @Test("empty draft does not create a session, real input does")
    func emptyDraftDoesNotCreateSession() {
        let vm = makeIsolatedAppAgentViewModel()
        #expect(vm.sessions.isEmpty)
        #expect(vm.selectedSessionID == nil)

        // Input field reporting an empty draft (e.g. on focus/appear) must not
        // spawn a session.
        vm.updateSelectedDraft("")
        #expect(vm.sessions.isEmpty)
        #expect(vm.selectedSessionID == nil)

        vm.updateSelectedDraft("   ")
        #expect(vm.sessions.isEmpty)

        // Actual typing materializes exactly one session.
        vm.updateSelectedDraft("搜索模块在哪")
        #expect(vm.sessions.count == 1)
        #expect(vm.selectedSession?.draftText == "搜索模块在哪")
    }

    @MainActor
    @Test("rethinkAssistantMessage removes answer and resends previous user message")
    func rethinkAssistantMessageRemovesAnswerAndResendsPreviousUserMessage() async throws {
        let userID = UUID()
        let assistantID = UUID()
        let recorder = AgentMessageMockURLProtocol.Recorder()
        recorder.responses["/api/agent/turns/stream"] = agentTurnCompletedResponse(message: "重新回答", query: "原问题")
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
        let body = try #require(recorder.requests["/api/agent/turns/stream"])
        #expect(body["message"] as? String == "原问题")
    }

    @MainActor
    @Test("supplementAssistantMessageWithResearch starts controlled research turn")
    func supplementAssistantMessageWithResearchStartsControlledResearchTurn() async throws {
        let userID = UUID()
        let assistantID = UUID()
        let recorder = AgentMessageMockURLProtocol.Recorder()
        recorder.responses["/api/agent/turns/stream"] = """
        {"protocol_version":"v2","event_id":"turn-research-000001","turn_id":"turn-research","sequence":1,"created_at":"2026-06-04T12:00:00Z","type":"turn.completed","payload":{"result":{"protocol_version":"v2","turn_id":"turn-research","message":"正在进行联网研究。","route":{"kind":"research","name":"web_research","query":"agent 如何落地","scope":"network","allow_network":true},"artifacts":[{"type":"research.run","id":"research-run-1","title":"联网研究","payload":{"research_run_id":"research-run-1","query":"agent 如何落地"}}]}}}
        """.data(using: .utf8)!
        recorder.responses["/api/research/runs/research-run-1/events"] = Data()
        let vm = makeIsolatedAppAgentViewModel(
            apiClient: APIClient(baseURL: "http://lazy-tool.test", session: agentMessageMockSession(recorder: recorder))
        )
        vm.sessions = [
            AppAgentSession(
                id: "s1",
                messages: [
                    AppAgentMessage(id: userID, role: .user, content: "agent 如何落地"),
                    AppAgentMessage(id: assistantID, role: .assistant, content: "可以从规划、工具和记忆落地。")
                ]
            )
        ]
        vm.selectedSessionID = "s1"

        let response = await vm.supplementAssistantMessageWithResearch(assistantID)

        #expect(response?.pipeline == "research")
        #expect(response?.researchRunID == "research-run-1")
        #expect(vm.messages.filter { $0.id == userID }.count == 1)
        #expect(vm.messages.contains { $0.id == assistantID })
        #expect(vm.messages.last?.kind == .researchProcess)
        #expect(vm.messages.last?.researchRunID == "research-run-1")
        let body = try #require(recorder.requests["/api/agent/turns/stream"])
        #expect(body["message"] as? String == "agent 如何落地")
        #expect(body["control_action"] as? String == "supplement_with_research")
        #expect(body["allow_network"] as? Bool == true)
        let context = try #require(body["context"] as? [String: Any])
        let route = try #require(context["previous_route"] as? [String: Any])
        #expect(route["kind"] as? String == "qa")
        #expect(route["name"] as? String == "general_qa")
    }

    @MainActor
    @Test("sendResearch sends draft through controlled research turn")
    func sendResearchSendsDraftThroughControlledResearchTurn() async throws {
        let recorder = AgentMessageMockURLProtocol.Recorder()
        recorder.responses["/api/agent/turns/stream"] = """
        {"protocol_version":"v2","event_id":"turn-research-000001","turn_id":"turn-research","sequence":1,"created_at":"2026-06-04T12:00:00Z","type":"turn.completed","payload":{"result":{"protocol_version":"v2","turn_id":"turn-research","message":"正在进行联网研究。","route":{"kind":"research","name":"web_research","query":"如何开发一个管理系统","scope":"network","allow_network":true},"artifacts":[{"type":"research.run","id":"research-run-1","title":"联网研究","payload":{"research_run_id":"research-run-1","query":"如何开发一个管理系统"}}]}}}
        """.data(using: .utf8)!
        recorder.responses["/api/research/runs/research-run-1/events"] = Data()
        let vm = makeIsolatedAppAgentViewModel(
            apiClient: APIClient(baseURL: "http://lazy-tool.test", session: agentMessageMockSession(recorder: recorder))
        )
        vm.sessions = [AppAgentSession(id: "s1", draftText: "如何开发一个管理系统")]
        vm.selectedSessionID = "s1"

        let response = await vm.sendResearch("如何开发一个管理系统")

        #expect(response?.pipeline == "research")
        #expect(response?.researchRunID == "research-run-1")
        #expect(vm.selectedDraftText == "")
        #expect(vm.messages.first?.role == .user)
        #expect(vm.messages.first?.content == "如何开发一个管理系统")
        #expect(vm.messages.last?.kind == .researchProcess)
        #expect(vm.messages.last?.researchRunID == "research-run-1")
        let body = try #require(recorder.requests["/api/agent/turns/stream"])
        #expect(body["message"] as? String == "如何开发一个管理系统")
        #expect(body["control_action"] as? String == "supplement_with_research")
        #expect(body["allow_network"] as? Bool == true)
        #expect(!body.keys.contains("context"))
    }

    @MainActor
    @Test("send clears stale search memory for explicit new question")
    func sendClearsStaleSearchMemoryForExplicitNewQuestion() async throws {
        let recorder = AgentMessageMockURLProtocol.Recorder()
        recorder.responses["/api/agent/turns/stream"] = agentTurnCompletedResponse(
            message: "ok",
            query: "偷懒工具的搜索模块在哪"
        )
        let staleChoice = SearchChoice(
            id: "choice-exp",
            kind: "folder",
            sourceID: "folder-docs",
            sourceTitle: "实验目录",
            documentID: nil,
            pathPrefix: "实验一",
            title: "实验一",
            relativePath: "实验一",
            parentPath: nil,
            snippet: "实验一报告",
            updatedAt: Date(timeIntervalSince1970: 0),
            score: 0
        )
        let vm = makeIsolatedAppAgentViewModel(
            apiClient: APIClient(baseURL: "http://lazy-tool.test", session: agentMessageMockSession(recorder: recorder))
        )
        vm.sessions = [
            AppAgentSession(
                id: "s1",
                memory: AppAgentMemory(
                    lastPipeline: "search",
                    lastSearchQuery: "实验一在哪",
                    lastResolvedTargets: [
                        AppAgentMemoryTarget(type: "file", title: "实验一", path: "实验一/实验报告.md")
                    ],
                    lastSearchChoices: [staleChoice],
                    lastSelectedTarget: AppAgentMemoryTarget(type: "folder", title: "实验一", path: "实验一")
                )
            )
        ]
        vm.selectedSessionID = "s1"

        _ = await vm.send("偷懒工具的搜索模块在哪")

        let body = try #require(recorder.requests["/api/agent/turns/stream"])
        #expect(body["message"] as? String == "偷懒工具的搜索模块在哪")
        let memory = try #require(body["memory"] as? [String: Any])
        #expect(memory["last_search_query"] == nil)
        #expect((memory["last_resolved_targets"] as? [Any])?.isEmpty == true)
        #expect((memory["last_search_choices"] as? [Any])?.isEmpty == true)
        #expect(memory["last_selected_target"] == nil)
    }

    @MainActor
    @Test("send writes response memory and clears selected draft")
    func sendWritesResponseMemoryAndClearsSelectedDraft() async throws {
        let recorder = AgentMessageMockURLProtocol.Recorder()
        recorder.responses["/api/agent/turns/stream"] = agentTurnCompletedResponse(
            message: "在 internal/api/tools.go",
            kind: "search",
            name: "local_machine_search",
            query: "工具模块"
        )
        recorder.responses["/api/agent/config"] = """
        {"provider":"deepseek","model":"deepseek-v4-pro","ready":true}
        """.data(using: .utf8)!
        let vm = makeIsolatedAppAgentViewModel(
            apiClient: APIClient(baseURL: "http://lazy-tool.test", session: agentMessageMockSession(recorder: recorder))
        )
        vm.sessions = [AppAgentSession(id: "s1", draftText: "在哪里")]
        vm.selectedSessionID = "s1"

        _ = await vm.send("在哪里")

        #expect(vm.sessions.first?.draftText == "")
        #expect(vm.sessions.first?.memory.lastSearchQuery == "工具模块")
        let body = try #require(recorder.requests["/api/agent/turns/stream"])
        #expect(body["session_id"] as? String == "s1")
    }

    @MainActor
    @Test("send uses response memory search query for follow-up result state")
    func sendUsesResponseMemorySearchQueryForFollowUpResultState() async throws {
        let recorder = AgentMessageMockURLProtocol.Recorder()
        recorder.responses["/api/agent/turns/stream"] = agentTurnCompletedResponse(
            message: "在工具模块",
            kind: "search",
            name: "local_machine_search",
            query: "工具模块",
            proposals: """
            [{"type":"search.select_target","id":"proposal-tools","title":"选择结果","payload":{"targets":[{"id":"choice-tools","title":"工具模块","snippet":"工具模块","source":"lazytool"}]}}]
            """
        )
        recorder.responses["/api/agent/config"] = """
        {"provider":"deepseek","model":"deepseek-v4-pro","ready":true}
        """.data(using: .utf8)!
        let vm = makeIsolatedAppAgentViewModel(
            apiClient: APIClient(baseURL: "http://lazy-tool.test", session: agentMessageMockSession(recorder: recorder))
        )
        vm.sessions = [AppAgentSession(id: "s1")]
        vm.selectedSessionID = "s1"

        _ = await vm.send("在哪里")

        #expect(vm.lastSearchQuery == "工具模块")
        #expect(vm.searchResultSessionID == "s1")
        #expect(vm.searchChoices.first?.title == "工具模块")
    }

    @MainActor
    @Test("media turn does not leave search progress after completion")
    func mediaTurnDoesNotLeaveSearchProgressAfterCompletion() async throws {
        let recorder = AgentMessageMockURLProtocol.Recorder()
        recorder.responses["/api/agent/turns/stream"] = """
        {"protocol_version":"v2","event_id":"turn-media-000001","turn_id":"turn-media","sequence":1,"created_at":"2026-06-04T12:00:00Z","type":"route.started","payload":{"message_length":9}}
        {"protocol_version":"v2","event_id":"turn-media-000002","turn_id":"turn-media","sequence":2,"created_at":"2026-06-04T12:00:00Z","type":"turn.completed","payload":{"result":{"protocol_version":"v2","turn_id":"turn-media","message":"已生成图片。","route":{"kind":"media","name":"generate_image","query":"小狗图片"},"artifacts":[{"type":"media.generated","id":"media-1","title":"生成图片","payload":{"media":[{"id":"generated-image-1","kind":"image","title":"生成图片","base64_data":"aW1hZ2U=","mime_type":"image/png"}]}}]}}}
        """.data(using: .utf8)!
        recorder.responses["/api/agent/config"] = """
        {"provider":"deepseek","model":"deepseek-v4-pro","ready":true}
        """.data(using: .utf8)!
        let vm = makeIsolatedAppAgentViewModel(
            apiClient: APIClient(baseURL: "http://lazy-tool.test", session: agentMessageMockSession(recorder: recorder))
        )
        vm.sessions = [AppAgentSession(id: "s1")]
        vm.selectedSessionID = "s1"

        _ = await vm.send("生成一张小狗图片")

        #expect(vm.activeSearchProgress == nil)
        #expect(vm.lastSearchPerformed == false)
        #expect(vm.searchMedia.first?.base64Data == "aW1hZ2U=")
        let assistant = try #require(vm.sessions.first?.messages.last)
        #expect(assistant.role == .assistant)
        #expect(assistant.searchPerformed == false)
        #expect(assistant.searchMedia.first?.base64Data == "aW1hZ2U=")
    }

    @MainActor
    @Test("search result state does not leak after session switch")
    func searchResultStateDoesNotLeakAfterSessionSwitch() async throws {
        let recorder = AgentMessageMockURLProtocol.Recorder()
        recorder.responseDelay = 0.15
        recorder.responses["/api/agent/turns/stream"] = agentTurnCompletedResponse(
            message: "原会话搜索回答",
            kind: "search",
            name: "local_machine_search",
            query: "工具模块",
            proposals: """
            [{"type":"search.select_target","id":"proposal-tools","title":"选择结果","payload":{"targets":[{"id":"choice-tools","title":"工具模块","snippet":"工具模块","source":"lazytool"}]}}]
            """
        )
        recorder.responses["/api/agent/config"] = """
        {"provider":"deepseek","model":"deepseek-v4-pro","ready":true}
        """.data(using: .utf8)!
        let vm = makeIsolatedAppAgentViewModel(
            apiClient: APIClient(baseURL: "http://lazy-tool.test", session: agentMessageMockSession(recorder: recorder))
        )
        vm.sessions = [
            AppAgentSession(id: "s1"),
            AppAgentSession(id: "s2")
        ]
        vm.selectedSessionID = "s1"

        let sendTask = Task {
            await vm.send("在哪里")
        }
        try await Task.sleep(nanoseconds: 40_000_000)
        vm.selectedSessionID = "s2"

        _ = await sendTask.value

        #expect(vm.selectedSessionID == "s2")
        #expect(vm.searchChoices.isEmpty)
        #expect(vm.lastSearchPerformed == false)
        #expect(vm.lastSearchQuery.isEmpty)
        #expect(vm.searchResultSessionID == nil)
        let originalMessages = try #require(vm.sessions.first(where: { $0.id == "s1" })?.messages)
        #expect(originalMessages.map(\.role) == [.user, .assistant])
    }

    @MainActor
    @Test("send appends response to original session after session list changes")
    func sendAppendsResponseToOriginalSessionAfterSessionListChanges() async throws {
        let recorder = AgentMessageMockURLProtocol.Recorder()
        recorder.responseDelay = 0.15
        recorder.responses["/api/agent/turns/stream"] = agentTurnCompletedResponse(message: "原会话回答", query: "在哪里")
        recorder.responses["/api/agent/config"] = """
        {"provider":"deepseek","model":"deepseek-v4-pro","ready":true}
        """.data(using: .utf8)!
        let vm = makeIsolatedAppAgentViewModel(
            apiClient: APIClient(baseURL: "http://lazy-tool.test", session: agentMessageMockSession(recorder: recorder))
        )
        vm.sessions = [
            AppAgentSession(id: "s1"),
            AppAgentSession(id: "s2")
        ]
        vm.selectedSessionID = "s1"

        let sendTask = Task {
            await vm.send("在哪里")
        }
        try await Task.sleep(nanoseconds: 40_000_000)
        vm.sessions.insert(AppAgentSession(id: "inserted"), at: 0)

        _ = await sendTask.value

        let originalMessages = try #require(vm.sessions.first(where: { $0.id == "s1" })?.messages)
        let insertedMessages = try #require(vm.sessions.first(where: { $0.id == "inserted" })?.messages)
        #expect(originalMessages.map(\.role) == [.user, .assistant])
        #expect(insertedMessages.isEmpty)
    }

    @MainActor
    @Test("send preserves draft typed during in-flight request")
    func sendPreservesDraftTypedDuringInFlightRequest() async throws {
        let recorder = AgentMessageMockURLProtocol.Recorder()
        recorder.responseDelay = 0.15
        recorder.responses["/api/agent/turns/stream"] = agentTurnCompletedResponse(message: "回答", query: "在哪里")
        recorder.responses["/api/agent/config"] = """
        {"provider":"deepseek","model":"deepseek-v4-pro","ready":true}
        """.data(using: .utf8)!
        let vm = makeIsolatedAppAgentViewModel(
            apiClient: APIClient(baseURL: "http://lazy-tool.test", session: agentMessageMockSession(recorder: recorder))
        )
        vm.sessions = [AppAgentSession(id: "s1", draftText: "在哪里")]
        vm.selectedSessionID = "s1"

        let sendTask = Task {
            await vm.send("在哪里")
        }
        try await Task.sleep(nanoseconds: 40_000_000)
        vm.updateSelectedDraft("继续查一下")

        _ = await sendTask.value

        #expect(vm.sessions.first?.draftText == "继续查一下")
    }

    @MainActor
    @Test("cancelCurrentResponse stops in-flight send without appending error reply")
    func cancelCurrentResponseStopsInFlightSendWithoutAppendingErrorReply() async throws {
        let recorder = AgentMessageMockURLProtocol.Recorder()
        recorder.responseDelay = 0.4
        recorder.responses["/api/agent/turns/stream"] = agentTurnCompletedResponse(message: "回答", query: "慢一点回答")
        let vm = makeIsolatedAppAgentViewModel(
            apiClient: APIClient(baseURL: "http://lazy-tool.test", session: agentMessageMockSession(recorder: recorder))
        )
        vm.sessions = [AppAgentSession(id: "s1", draftText: "慢一点回答")]
        vm.selectedSessionID = "s1"

        let sendTask = vm.runCancellableResponseTask {
            _ = await vm.send("慢一点回答")
        }
        try await Task.sleep(nanoseconds: 40_000_000)

        #expect(vm.isSending)
        #expect(vm.canCancelCurrentResponse)

        vm.cancelCurrentResponse()
        _ = await sendTask?.value

        #expect(!vm.isSending)
        #expect(!vm.canCancelCurrentResponse)
        #expect(vm.errorMessage == nil)
        #expect(vm.messages.map(\.role) == [.user])
        #expect(vm.messages.first?.content == "慢一点回答")
    }

    @MainActor
    @Test("activeCancellableResearchRunID follows latest running research in selected session")
    func activeCancellableResearchRunIDFollowsLatestRunningResearchInSelectedSession() {
        let vm = makeIsolatedAppAgentViewModel()
        vm.sessions = [
            AppAgentSession(
                id: "s1",
                messages: [
                    AppAgentMessage(role: .user, content: "如何学习 agent"),
                    AppAgentMessage(role: .assistant, content: "", kind: .researchProcess, researchRunID: "run-completed"),
                    AppAgentMessage(role: .assistant, content: "", kind: .researchProcess, researchRunID: "run-active")
                ]
            ),
            AppAgentSession(
                id: "s2",
                messages: [
                    AppAgentMessage(role: .assistant, content: "", kind: .researchProcess, researchRunID: "run-other")
                ]
            )
        ]
        vm.researchProcesses = [
            "run-completed": AppAgentResearchProcessState(runID: "run-completed", query: "旧搜索", status: .completed),
            "run-active": AppAgentResearchProcessState(runID: "run-active", query: "如何学习 agent", status: .running),
            "run-other": AppAgentResearchProcessState(runID: "run-other", query: "别的会话", status: .running)
        ]

        vm.selectedSessionID = "s1"
        #expect(vm.activeCancellableResearchRunID == "run-active")

        vm.researchProcesses["run-active"]?.status = .cancelled
        #expect(vm.activeCancellableResearchRunID == nil)

        vm.selectedSessionID = "s2"
        #expect(vm.activeCancellableResearchRunID == "run-other")
    }

    @MainActor
    @Test("failed send keeps draft")
    func failedSendKeepsDraft() async throws {
        let recorder = AgentMessageMockURLProtocol.Recorder()
        let vm = makeIsolatedAppAgentViewModel(
            apiClient: APIClient(baseURL: "http://lazy-tool.test", session: agentMessageMockSession(recorder: recorder))
        )
        vm.sessions = [AppAgentSession(id: "s1", draftText: "在哪里")]
        vm.selectedSessionID = "s1"

        _ = await vm.send("在哪里")

        #expect(vm.sessions.first?.draftText == "在哪里")
        #expect(vm.sessions.first?.messages.map(\.role) == [.user, .assistant])
    }

    @MainActor
    @Test("sendAgentMessage includes session id and memory")
    func sendAgentMessageIncludesSessionIDAndMemory() async throws {
        let recorder = AgentMessageMockURLProtocol.Recorder()
        recorder.responses["/api/agent/chat"] = """
        {"message":"ok","actions":[],"knowledge":[],"search_performed":false,"memory":{"last_pipeline":"qa"}}
        """.data(using: .utf8)!
        let client = APIClient(baseURL: "http://lazy-tool.test", session: agentMessageMockSession(recorder: recorder))

        _ = try await client.sendAgentMessage(
            "在哪里",
            sessionID: "s1",
            history: [],
            memory: AppAgentMemory(
                lastPipeline: "search",
                lastSearchQuery: "工具模块",
                lastResolvedTargets: [
                    AppAgentMemoryTarget(type: "app_module", title: "工具模块", uri: nil, path: "internal/api/tools.go", sourceTitle: nil, summary: nil)
                ]
            )
        )

        let body = try #require(recorder.requests["/api/agent/chat"])
        #expect(body["session_id"] as? String == "s1")
        let memory = try #require(body["memory"] as? [String: Any])
        #expect(memory["last_pipeline"] as? String == "search")
        #expect(memory["last_search_query"] as? String == "工具模块")
    }

    @MainActor
    @Test("streamAgentTurn sends start discussion control context")
    func streamAgentTurnSendsStartDiscussionControlContext() async throws {
        let recorder = AgentMessageMockURLProtocol.Recorder()
        recorder.responses["/api/agent/turns/stream"] = """
        {"protocol_version":"v2","event_id":"turn-1-000001","turn_id":"turn-1","sequence":1,"created_at":"2026-06-04T12:00:00Z","type":"turn.completed","payload":{"result":{"protocol_version":"v2","turn_id":"turn-1","message":"讨论室已创建。","route":{"kind":"discussion","name":"start_discussion_proposal","query":"Agent 落地方案"}}}}
        """.data(using: .utf8)!
        let client = APIClient(baseURL: "http://lazy-tool.test", session: agentMessageMockSession(recorder: recorder))
        var events: [AgentTurnEvent] = []

        try await client.streamAgentTurn(
            "",
            sessionID: "s1",
            controlAction: "start_discussion",
            previousRoute: AgentTurnRoute(kind: "discussion", name: "start_discussion_proposal", query: "Agent 落地方案"),
            contextParams: [
                "proposal_id": "proposal-1",
                "topic": "Agent 落地方案"
            ]
        ) { event in
            events.append(event)
        }

        let body = try #require(recorder.requests["/api/agent/turns/stream"])
        #expect(body["message"] as? String == "")
        #expect(body["session_id"] as? String == "s1")
        #expect(body["control_action"] as? String == "start_discussion")
        let context = try #require(body["context"] as? [String: Any])
        let params = try #require(context["params"] as? [String: Any])
        let route = try #require(context["previous_route"] as? [String: Any])
        #expect(params["proposal_id"] as? String == "proposal-1")
        #expect(params["topic"] as? String == "Agent 落地方案")
        #expect(route["kind"] as? String == "discussion")
        #expect(events.first?.type == "turn.completed")
    }

    @MainActor
    @Test("streamAgentTurn sends research supplement control")
    func streamAgentTurnSendsResearchSupplementControl() async throws {
        let recorder = AgentMessageMockURLProtocol.Recorder()
        recorder.responses["/api/agent/turns/stream"] = """
        {"protocol_version":"v2","event_id":"turn-1-000001","turn_id":"turn-1","sequence":1,"created_at":"2026-06-04T12:00:00Z","type":"turn.completed","payload":{"result":{"protocol_version":"v2","turn_id":"turn-1","message":"正在进行联网研究。","route":{"kind":"research","name":"web_research","query":"agent 如何落地","scope":"network","allow_network":true},"artifacts":[{"type":"research.run","id":"research-run-1","title":"联网研究","payload":{"research_run_id":"research-run-1","query":"agent 如何落地"}}]}}}
        """.data(using: .utf8)!
        let client = APIClient(baseURL: "http://lazy-tool.test", session: agentMessageMockSession(recorder: recorder))
        var events: [AgentTurnEvent] = []

        try await client.streamAgentTurn(
            "agent 如何落地",
            sessionID: "s1",
            history: [AppAgentHistoryItem(role: "user", content: "agent 如何落地")],
            allowNetwork: true,
            controlAction: "supplement_with_research",
            previousRoute: AgentTurnRoute(kind: "qa", name: "general_qa", query: "agent 如何落地")
        ) { event in
            events.append(event)
        }

        let body = try #require(recorder.requests["/api/agent/turns/stream"])
        #expect(body["message"] as? String == "agent 如何落地")
        #expect(body["session_id"] as? String == "s1")
        #expect(body["allow_network"] as? Bool == true)
        #expect(body["control_action"] as? String == "supplement_with_research")
        let context = try #require(body["context"] as? [String: Any])
        let route = try #require(context["previous_route"] as? [String: Any])
        #expect(route["kind"] as? String == "qa")
        #expect(events.first?.payload?.result?.researchRunID == "research-run-1")
    }

    @MainActor
    @Test("confirm discussion proposal streams v2 control action")
    func confirmDiscussionProposalStreamsV2ControlAction() async throws {
        let recorder = AgentMessageMockURLProtocol.Recorder()
        recorder.responses["/api/agent/turns/stream"] = """
        {"protocol_version":"v2","event_id":"turn-confirm-000001","turn_id":"turn-confirm","sequence":1,"created_at":"2026-06-04T12:00:00Z","type":"turn.completed","payload":{"result":{"protocol_version":"v2","turn_id":"turn-confirm","message":"讨论室已创建。","route":{"kind":"discussion","name":"start_discussion_proposal","query":"Agent 落地方案"},"artifacts":[{"type":"discussion.session","id":"discussion-1","title":"Agent 落地方案","payload":{"session_id":"discussion-1","proposal_id":"proposal-1","topic":"Agent 落地方案","status":"session_created","stream_url":"/api/discussions/discussion-1/stream"}}]}}}
        """.data(using: .utf8)!
        let vm = makeIsolatedAppAgentViewModel(
            apiClient: APIClient(baseURL: "http://lazy-tool.test", session: agentMessageMockSession(recorder: recorder))
        )
        let action = AppAgentAction(type: "start_discussion", payload: [
            "proposal_id": "proposal-1",
            "topic": "Agent 落地方案",
            "route_kind": "discussion",
            "route_name": "start_discussion_proposal",
            "route_query": "Agent 落地方案"
        ])
        let assistant = AppAgentMessage(role: .assistant, content: "可以开始讨论。", actions: [action])
        vm.sessions = [AppAgentSession(id: "s1", messages: [assistant])]
        vm.selectedSessionID = "s1"

        let response = await vm.confirmDiscussionStart(messageID: assistant.id, action: action)

        #expect(response?.actions.first?.type == "open_discussion_session")
        #expect(response?.actions.first?.payload["session_id"] == "discussion-1")
        #expect(vm.actionDecision(messageID: assistant.id, action: action) == .confirmed)
        #expect(response?.message == "讨论室已创建。")
        #expect(vm.messages.last?.role == .assistant)
        let body = try #require(recorder.requests["/api/agent/turns/stream"])
        #expect(body["control_action"] as? String == "start_discussion")
    }

    @MainActor
    @Test("failed discussion confirmation keeps proposal pending")
    func failedDiscussionConfirmationKeepsProposalPending() async throws {
        let recorder = AgentMessageMockURLProtocol.Recorder()
        recorder.responses["/api/agent/turns/stream"] = """
        {"protocol_version":"v2","event_id":"turn-confirm-000001","turn_id":"turn-confirm","sequence":1,"created_at":"2026-06-04T12:00:00Z","type":"turn.completed","payload":{"result":{"protocol_version":"v2","turn_id":"turn-confirm","message":"无法开始讨论。","route":{"kind":"discussion","name":"start_discussion_proposal","query":"Agent 落地方案"},"error":{"code":"discussion_start_failed","message":"no LLM providers configured"},"proposals":[{"type":"discussion.start","id":"proposal-1","title":"开始讨论","payload":{"proposal_id":"proposal-1","topic":"Agent 落地方案","status":"proposal_created"}}]}}}
        """.data(using: .utf8)!
        let vm = makeIsolatedAppAgentViewModel(
            apiClient: APIClient(baseURL: "http://lazy-tool.test", session: agentMessageMockSession(recorder: recorder))
        )
        let action = AppAgentAction(type: "start_discussion", payload: [
            "proposal_id": "proposal-1",
            "topic": "Agent 落地方案",
            "route_kind": "discussion",
            "route_name": "start_discussion_proposal",
            "route_query": "Agent 落地方案"
        ])
        let assistant = AppAgentMessage(role: .assistant, content: "可以开始讨论。", actions: [action])
        vm.sessions = [AppAgentSession(id: "s1", messages: [assistant])]
        vm.selectedSessionID = "s1"

        let response = await vm.confirmDiscussionStart(messageID: assistant.id, action: action)

        #expect(response == nil)
        #expect(vm.actionDecision(messageID: assistant.id, action: action) == .pending)
        #expect(vm.errorMessage == "no LLM providers configured")
    }

    @MainActor
    @Test("sendAgentMessage encodes memory choices with ISO dates")
    func sendAgentMessageEncodesMemoryChoicesWithISODates() async throws {
        let recorder = AgentMessageMockURLProtocol.Recorder()
        recorder.responses["/api/agent/chat"] = """
        {"message":"ok","actions":[],"knowledge":[],"search_performed":false,"memory":{"last_pipeline":"qa"}}
        """.data(using: .utf8)!
        let client = APIClient(baseURL: "http://lazy-tool.test", session: agentMessageMockSession(recorder: recorder))

        _ = try await client.sendAgentMessage(
            "在哪里",
            sessionID: "s1",
            history: [],
            memory: AppAgentMemory(
                lastSearchChoices: [
                    SearchChoice(
                        id: "choice-1",
                        kind: "file",
                        sourceID: "folder-docs",
                        sourceTitle: "课程资料",
                        documentID: "doc-1",
                        pathPrefix: nil,
                        title: "实验一.md",
                        relativePath: "课程A/实验一.md",
                        parentPath: "课程A",
                        snippet: "实验一 报告",
                        updatedAt: Date(timeIntervalSince1970: 1_801_288_800),
                        score: 0.1
                    )
                ]
            )
        )

        let body = try #require(recorder.requests["/api/agent/chat"])
        let memory = try #require(body["memory"] as? [String: Any])
        let choices = try #require(memory["last_search_choices"] as? [[String: Any]])
        let updatedAt = try #require(choices.first?["updated_at"])
        #expect(updatedAt is String)
    }

    @MainActor
    @Test("send stores v2 action preview state without preview request")
    func sendStoresV2ActionPreviewStateWithoutPreviewRequest() async throws {
        let recorder = AgentMessageMockURLProtocol.Recorder()
        recorder.responses["/api/agent/turns/stream"] = agentTurnCompletedResponse(
            message: "请确认是否执行这个操作。",
            kind: "action",
            name: "open_app",
            query: "打开飞书",
            proposals: """
            [{"type":"action.execute","id":"preview-action-1","title":"打开飞书","payload":{"preview_id":"preview-action-1","capability":"macos.open_app","target":"飞书","device_id":"local-mac","risk":"low","summary":"将打开或切换到 飞书","requires_confirmation":"true"}}]
            """
        )
        recorder.responses["/api/agent/config"] = """
        {"provider":"deepseek","model":"deepseek-v4-pro","ready":true}
        """.data(using: .utf8)!
        let vm = makeIsolatedAppAgentViewModel(
            apiClient: APIClient(baseURL: "http://lazy-tool.test", session: agentMessageMockSession(recorder: recorder))
        )
        vm.sessions = [AppAgentSession(id: "s1")]
        vm.selectedSessionID = "s1"

        let response = await vm.send("打开飞书")

        #expect(response?.pipeline == "action")
        let assistant = try #require(vm.sessions.first?.messages.last)
        let action = try #require(assistant.actions.first)
        let state = try #require(vm.automationState(messageID: assistant.id, action: action))
        #expect(state.status == .ready)
        #expect(state.preview?.id == "preview-action-1")
        #expect(state.preview?.action == "macos.open_app")
        #expect(recorder.requests["/api/automation/preview"] == nil)
    }

    @MainActor
    @Test("executeAutomation sends confirmed true with preview id")
    func executeAutomationSendsConfirmedTrueWithPreviewID() async throws {
        let recorder = AgentMessageMockURLProtocol.Recorder()
        recorder.responses["/api/automation/execute"] = """
        {
          "receipt":{
            "id":"automation-1",
            "preview_id":"preview-action-1",
            "status":"success",
            "action":"macos.open_app",
            "target":"飞书",
            "device_id":"local-mac",
            "summary":"已打开飞书",
            "duration_ms":12,
            "risk":"low",
            "created_at":"2026-06-04T12:00:06Z"
          }
        }
        """.data(using: .utf8)!
        let client = APIClient(baseURL: "http://lazy-tool.test", session: agentMessageMockSession(recorder: recorder))

        let receipt = try await client.executeAutomation(previewID: "preview-action-1", rememberForLowRisk: true)

        #expect(receipt.previewID == "preview-action-1")
        let body = try #require(recorder.requests["/api/automation/execute"])
        #expect(body["preview_id"] as? String == "preview-action-1")
        #expect(body["confirmed"] as? Bool == true)
        #expect(body["remember_for_low_risk"] as? Bool == true)
    }

    @MainActor
    @Test("cancel research process shows cancelling state immediately")
    func cancelResearchProcessShowsCancellingStateImmediately() async throws {
        let recorder = AgentMessageMockURLProtocol.Recorder()
        recorder.responses["/api/research/runs/research-run-1/cancel"] = "{}".data(using: .utf8)!
        let vm = makeIsolatedAppAgentViewModel(
            apiClient: APIClient(baseURL: "http://lazy-tool.test", session: agentMessageMockSession(recorder: recorder))
        )
        vm.researchProcesses["research-run-1"] = AppAgentResearchProcessState(
            runID: "research-run-1",
            query: "联网调研",
            stats: ResearchRunStats(
                queryCount: 2,
                searchResultCount: 5,
                fetchCount: 3,
                acceptedEvidenceCount: 1,
                rejectedEvidenceCount: 2
            )
        )

        await vm.cancelResearchProcess("research-run-1")

        let state = try #require(vm.researchProcesses["research-run-1"])
        #expect(state.status == .cancelling)
        #expect(state.summary == "正在取消联网研究：搜索 2 组 query，发现 5 条候选，读取 3 个网页，采纳 1 个来源，拒绝 2 个。")
        #expect(recorder.requests["/api/research/runs/research-run-1/cancel"] != nil)
    }

    @MainActor
    @Test("research accepted evidence event updates visible process evidence")
    func researchAcceptedEvidenceEventUpdatesVisibleProcessEvidence() async throws {
        let recorder = AgentMessageMockURLProtocol.Recorder()
        recorder.responses["/api/agent/turns/stream"] = researchTurnCompletedResponse(query: "联网调研")
        recorder.responses["/api/research/runs/research-run-1/events"] = """
        {"id":"evt-1","run_id":"research-run-1","type":"research.started","created_at":"2026-06-01T06:00:00Z","sequence":1,"payload":{"query":"联网调研"}}
        {"id":"evt-2","run_id":"research-run-1","type":"research.evidence.accepted","created_at":"2026-06-01T06:00:01Z","sequence":2,"payload":{"evidence_item":{"id":"ev-1","url":"https://docs.example.com/research","canonical_url":"https://docs.example.com/research","title":"Research Docs","domain":"docs.example.com","source_type":"docs","source_weight":0.2,"language":"zh","status":"accepted","reason":"ok","snippet":"snippet","score":0.82},"url":"https://docs.example.com/research","title":"Research Docs","domain":"docs.example.com","source_type":"docs","source_weight":0.2,"language":"zh","score":0.82}}
        """.data(using: .utf8)!
        let vm = makeIsolatedAppAgentViewModel(
            apiClient: APIClient(baseURL: "http://lazy-tool.test", session: agentMessageMockSession(recorder: recorder))
        )
        vm.sessions = [AppAgentSession(id: "s1")]
        vm.selectedSessionID = "s1"

        _ = await vm.send("联网调研")
        try await Task.sleep(nanoseconds: 80_000_000)

        let state = try #require(vm.researchProcesses["research-run-1"])
        #expect(state.status == .running)
        #expect(state.evidence.count == 1)
        #expect(state.evidence.first?.title == "Research Docs")
        #expect(state.evidence.first?.sourceType == "docs")
        #expect(state.evidence.first?.language == "zh")
        #expect(state.events.map(\.type) == ["research.started", "research.evidence.accepted"])
    }

    @MainActor
    @Test("research done exposes answer sources in message and source panel state")
    func researchDoneExposesAnswerSourcesInMessageAndSourcePanelState() async throws {
        let recorder = AgentMessageMockURLProtocol.Recorder()
        recorder.responses["/api/agent/turns/stream"] = researchTurnCompletedResponse(query: "agent 如何落地")
        recorder.responses["/api/research/runs/research-run-1/events"] = """
        {"id":"evt-1","run_id":"research-run-1","type":"research.started","created_at":"2026-06-01T06:00:00Z","sequence":1,"payload":{"query":"agent 如何落地"}}
        {"id":"evt-2","run_id":"research-run-1","type":"research.done","created_at":"2026-06-01T06:00:02Z","sequence":2,"payload":{"answer":"综合答案 [1]","summary":"已完成联网研究：搜索 1 组 query，发现 1 条候选，读取 1 个网页，采纳 1 个来源，拒绝 0 个。","evidence":[{"id":"ev-1","url":"https://docs.example.com/research","canonical_url":"https://docs.example.com/research","title":"Research Docs","domain":"docs.example.com","source_type":"docs","source_weight":0.2,"language":"zh","status":"accepted","reason":"ok","snippet":"source snippet","score":0.82,"citation_id":1}],"stats":{"query_count":1,"search_result_count":1,"fetch_count":1,"accepted_evidence_count":1,"rejected_evidence_count":0}}}
        """.data(using: .utf8)!
        let vm = makeIsolatedAppAgentViewModel(
            apiClient: APIClient(baseURL: "http://lazy-tool.test", session: agentMessageMockSession(recorder: recorder))
        )
        vm.sessions = [AppAgentSession(id: "s1")]
        vm.selectedSessionID = "s1"

        _ = await vm.send("agent 如何落地")
        try await Task.sleep(nanoseconds: 220_000_000)

        let state = try #require(vm.researchProcesses["research-run-1"])
        #expect(state.status == .completed)
        #expect(state.evidence.first?.citationID == 1)
        #expect(vm.lastSearchPerformed)
        #expect(vm.searchResultSessionID == "s1")
        #expect(vm.citationSources.first?.title == "Research Docs")
        #expect(vm.citationSources.first?.uri == "https://docs.example.com/research")

        let messages = try #require(vm.sessions.first(where: { $0.id == "s1" })?.messages)
        let answer = try #require(messages.last(where: { $0.role == .assistant && $0.kind == .text }))
        #expect(answer.content == "综合答案 [1]")
        #expect(answer.searchPerformed)
        #expect(answer.searchQuery == "agent 如何落地")
        #expect(answer.citationSources.first?.title == "Research Docs")
        #expect(answer.citationSources.first?.snippet == "source snippet")
    }

    @MainActor
    @Test("restoring missing research run preserves local process record")
    func restoringMissingResearchRunPreservesLocalProcessRecord() async throws {
        let recorder = AgentMessageMockURLProtocol.Recorder()
        recorder.statusCodes["/api/research/runs/research-run-1/events"] = 404
        recorder.responses["/api/research/runs/research-run-1/events"] = "not found".data(using: .utf8)!
        let vm = makeIsolatedAppAgentViewModel(
            apiClient: APIClient(baseURL: "http://lazy-tool.test", session: agentMessageMockSession(recorder: recorder))
        )
        vm.sessions = [
            AppAgentSession(
                id: "s1",
                messages: [
                    AppAgentMessage(role: .user, content: "联网调研 agent 如何落地"),
                    AppAgentMessage(
                        role: .assistant,
                        content: "",
                        kind: .researchProcess,
                        researchRunID: "research-run-1"
                    ),
                    AppAgentMessage(
                        role: .assistant,
                        content: "旧的最终综合答案",
                        searchPerformed: true,
                        searchQuery: "agent 如何落地",
                        researchRunID: "research-run-1"
                    )
                ]
            )
        ]

        vm.selectSession("s1")
        try await Task.sleep(nanoseconds: 80_000_000)

        let state = try #require(vm.researchProcesses["research-run-1"])
        #expect(state.status == .failed)
        #expect(state.isExpanded)
        #expect(state.summary.contains("无法恢复联网搜索记录"))
        #expect(vm.errorMessage == nil)
        let messages = try #require(vm.sessions.first(where: { $0.id == "s1" })?.messages)
        #expect(messages.contains { $0.kind == .researchProcess && $0.researchRunID == "research-run-1" })
        #expect(messages.contains { $0.content == "旧的最终综合答案" })
        #expect(!messages.contains { $0.content.contains("无法恢复联网搜索记录") })
    }

    @MainActor
    @Test("select research evidence keeps stable detail selection")
    func selectResearchEvidenceKeepsStableDetailSelection() throws {
        let vm = makeIsolatedAppAgentViewModel()
        vm.researchProcesses["research-run-1"] = AppAgentResearchProcessState(
            runID: "research-run-1",
            query: "联网调研",
            isExpanded: false,
            evidence: [
                ResearchEvidence(
                    id: "ev-1",
                    url: "https://docs.example.com/research",
                    canonicalURL: "https://docs.example.com/research",
                    title: "Research Docs",
                    domain: "docs.example.com",
                    sourceType: "docs",
                    sourceWeight: 0.2,
                    language: "zh",
                    status: "accepted",
                    reason: "ok",
                    snippet: "snippet",
                    score: 0.82,
                    citationID: 1
                )
            ]
        )

        vm.selectResearchEvidence("ev-1", runID: "research-run-1")
        var state = try #require(vm.researchProcesses["research-run-1"])
        #expect(state.selectedEvidenceID == "ev-1")
        #expect(state.isExpanded)

        vm.selectResearchEvidence("missing", runID: "research-run-1")
        state = try #require(vm.researchProcesses["research-run-1"])
        #expect(state.selectedEvidenceID == "ev-1")

        vm.selectResearchEvidence(nil, runID: "research-run-1")
        state = try #require(vm.researchProcesses["research-run-1"])
        #expect(state.selectedEvidenceID == nil)
    }

    @MainActor
    @Test("toggle research debug panel keeps process expanded")
    func toggleResearchDebugPanelKeepsProcessExpanded() throws {
        let vm = makeIsolatedAppAgentViewModel()
        vm.researchProcesses["research-run-1"] = AppAgentResearchProcessState(
            runID: "research-run-1",
            query: "联网调研",
            isExpanded: false
        )

        vm.toggleResearchDebugPanel("research-run-1")
        var state = try #require(vm.researchProcesses["research-run-1"])
        #expect(state.isDebugPanelVisible)
        #expect(state.isExpanded)

        vm.toggleResearchDebugPanel("research-run-1")
        state = try #require(vm.researchProcesses["research-run-1"])
        #expect(!state.isDebugPanelVisible)
        #expect(state.isExpanded)
    }

    @MainActor
    @Test("research plan event updates visible budget state")
    func researchPlanEventUpdatesVisibleBudgetState() async throws {
        let recorder = AgentMessageMockURLProtocol.Recorder()
        recorder.responses["/api/agent/turns/stream"] = researchTurnCompletedResponse(query: "联网调研")
        recorder.responses["/api/research/runs/research-run-1/events"] = """
        {"id":"evt-1","run_id":"research-run-1","type":"research.plan.created","created_at":"2026-06-01T06:00:00Z","sequence":1,"payload":{"query_count":3,"max_queries":6,"max_search_results":8,"max_fetches":5,"max_concurrency":2,"max_run_seconds":90,"max_tokens":1200,"provider_quota":1}}
        """.data(using: .utf8)!
        let vm = makeIsolatedAppAgentViewModel(
            apiClient: APIClient(baseURL: "http://lazy-tool.test", session: agentMessageMockSession(recorder: recorder))
        )
        vm.sessions = [AppAgentSession(id: "s1")]
        vm.selectedSessionID = "s1"

        _ = await vm.send("联网调研")
        try await Task.sleep(nanoseconds: 80_000_000)

        let budget = try #require(vm.researchProcesses["research-run-1"]?.budget)
        #expect(budget.queryCount == 3)
        #expect(budget.maxQueries == 6)
        #expect(budget.maxSearchResults == 8)
        #expect(budget.maxFetches == 5)
        #expect(budget.maxConcurrency == 2)
        #expect(budget.maxRunSeconds == 90)
        #expect(budget.maxTokens == 1200)
        #expect(budget.providerQuota == 1)
        #expect(budget.hasVisibleValues)
    }

    @MainActor
    @Test("retry research process appends new running process")
    func retryResearchProcessAppendsNewRunningProcess() async throws {
        let recorder = AgentMessageMockURLProtocol.Recorder()
        recorder.responses["/api/research/runs"] = """
        {
          "run_id":"research-run-2",
          "status":"queued"
        }
        """.data(using: .utf8)!
        recorder.responses["/api/research/runs/research-run-2/events"] = Data()
        let vm = makeIsolatedAppAgentViewModel(
            apiClient: APIClient(baseURL: "http://lazy-tool.test", session: agentMessageMockSession(recorder: recorder))
        )
        vm.sessions = [
            AppAgentSession(
                id: "s1",
                messages: [
                    AppAgentMessage(
                        role: .assistant,
                        content: "",
                        kind: .researchProcess,
                        researchRunID: "research-run-1"
                    )
                ]
            )
        ]
        vm.selectedSessionID = "s1"
        vm.researchProcesses["research-run-1"] = AppAgentResearchProcessState(
            runID: "research-run-1",
            query: "联网调研 deep research",
            status: .failed,
            isExpanded: true,
            summary: "联网研究失败：provider timeout"
        )

        await vm.retryResearchProcess("research-run-1")
        try await Task.sleep(nanoseconds: 40_000_000)

        let body = try #require(recorder.requests["/api/research/runs"])
        #expect(body["query"] as? String == "联网调研 deep research")
        #expect(body["session_id"] as? String == "s1")

        let retryState = try #require(vm.researchProcesses["research-run-2"])
        #expect(retryState.status == .running)
        #expect(retryState.query == "联网调研 deep research")

        let messages = try #require(vm.sessions.first(where: { $0.id == "s1" })?.messages)
        #expect(messages.count == 2)
        #expect(messages.last?.role == .assistant)
        #expect(messages.last?.kind == .researchProcess)
        #expect(messages.last?.researchRunID == "research-run-2")
    }

    @MainActor
    @Test("retry research process with evidence retries synthesis in same run")
    func retryResearchProcessWithEvidenceRetriesSynthesisInSameRun() async throws {
        let recorder = AgentMessageMockURLProtocol.Recorder()
        recorder.responses["/api/research/runs/research-run-1/retry-synthesis"] = """
        {
          "run_id":"research-run-1",
          "status":"completed",
          "events":[
            {"id":"evt-r1","run_id":"research-run-1","type":"research.synthesis.started","created_at":"2026-06-01T06:00:02Z","sequence":3,"payload":{"evidence_count":1,"retry":true}},
            {"id":"evt-r2","run_id":"research-run-1","type":"research.answer.delta","created_at":"2026-06-01T06:00:03Z","sequence":4,"payload":{"text":"新综合答案 [1]","retry":true}},
            {"id":"evt-r3","run_id":"research-run-1","type":"research.verification.done","created_at":"2026-06-01T06:00:04Z","sequence":5,"payload":{"status":"supported","citation_count":1,"evidence_count":1,"retry":true}},
            {"id":"evt-r4","run_id":"research-run-1","type":"research.done","created_at":"2026-06-01T06:00:05Z","sequence":6,"payload":{"answer":"新综合答案 [1]","summary":"已完成联网研究：搜索 1 组 query，发现 1 条候选，读取 1 个网页，采纳 1 个来源，拒绝 0 个。","evidence":[{"id":"ev-1","url":"https://docs.example.com/research","canonical_url":"https://docs.example.com/research","title":"Research Docs","domain":"docs.example.com","source_type":"docs","source_weight":0.2,"language":"zh","status":"accepted","reason":"ok","snippet":"snippet","score":0.82,"citation_id":1}],"stats":{"query_count":1,"search_result_count":1,"fetch_count":1,"accepted_evidence_count":1,"rejected_evidence_count":0},"retry":true}}
          ]
        }
        """.data(using: .utf8)!
        let vm = makeIsolatedAppAgentViewModel(
            apiClient: APIClient(baseURL: "http://lazy-tool.test", session: agentMessageMockSession(recorder: recorder))
        )
        let evidence = ResearchEvidence(
            id: "ev-1",
            url: "https://docs.example.com/research",
            canonicalURL: "https://docs.example.com/research",
            title: "Research Docs",
            domain: "docs.example.com",
            sourceType: "docs",
            sourceWeight: 0.2,
            language: "zh",
            status: "accepted",
            reason: "ok",
            snippet: "snippet",
            score: 0.82,
            citationID: 1
        )
        vm.sessions = [
            AppAgentSession(
                id: "s1",
                messages: [
                    AppAgentMessage(
                        role: .assistant,
                        content: "",
                        kind: .researchProcess,
                        researchRunID: "research-run-1"
                    ),
                    AppAgentMessage(
                        role: .assistant,
                        content: "旧答案",
                        citationSources: [],
                        searchPerformed: true,
                        searchQuery: "联网调研 deep research",
                        researchRunID: "research-run-1"
                    )
                ]
            )
        ]
        vm.selectedSessionID = "s1"
        vm.researchProcesses["research-run-1"] = AppAgentResearchProcessState(
            runID: "research-run-1",
            query: "联网调研 deep research",
            status: .completed,
            isExpanded: false,
            summary: "已完成联网研究。",
            answer: "旧答案",
            evidence: [evidence]
        )

        await vm.retryResearchProcess("research-run-1")

        #expect(recorder.requests["/api/research/runs/research-run-1/retry-synthesis"] != nil)
        #expect(recorder.requests["/api/research/runs"] == nil)

        let state = try #require(vm.researchProcesses["research-run-1"])
        #expect(state.status == .completed)
        #expect(state.answer == "新综合答案 [1]")
        #expect(state.events.map(\.type) == [
            "research.synthesis.started",
            "research.answer.delta",
            "research.verification.done",
            "research.done"
        ])

        let messages = try #require(vm.sessions.first(where: { $0.id == "s1" })?.messages)
        #expect(messages.count == 2)
        #expect(messages.last?.content == "新综合答案 [1]")
        #expect(messages.last?.citationSources.first?.title == "Research Docs")
        #expect(messages.last?.researchRunID == "research-run-1")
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
        vm.sessions = [
            AppAgentSession(
                id: "s1",
                messages: [
                    AppAgentMessage(
                        role: .assistant,
                        content: "找到多个可能位置，请先选择一个文件或目录。",
                        searchChoices: [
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
                        ],
                        searchPerformed: true,
                        searchQuery: "实验一在哪"
                    )
                ]
            )
        ]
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
        vm.searchResultSessionID = "s1"

        await vm.selectSearchChoice(vm.searchChoices[0])

        let body = try #require(recorder.requests["/api/search/query"])
        #expect(body["document_id"] as? String == "doc-b")
        #expect(vm.searchChoices.isEmpty)
        #expect(vm.citationSources.first?.title == "课程B/实验一.md")
        #expect(vm.messages.last?.role == .assistant)
        #expect(vm.messages.first?.searchChoices.isEmpty == true)
        try await Task.sleep(nanoseconds: 900_000_000)
        let reply = vm.messages.last?.content ?? ""
        #expect(reply == "已限定到文件 课程B/实验一.md，找到 1 条来源。")
        #expect(reply.contains("实验一 Beta") == false)
    }

    @MainActor
    @Test("selectSearchChoice stores selected target in memory")
    func selectSearchChoiceStoresSelectedTargetInMemory() async throws {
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
        vm.sessions = [AppAgentSession(id: "s1", memory: AppAgentMemory(lastSearchQuery: "实验一在哪"))]
        vm.selectedSessionID = "s1"
        vm.lastSearchQuery = "实验一在哪"
        let choice = SearchChoice(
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
        vm.searchChoices = [choice]
        vm.searchResultSessionID = "s1"

        await vm.selectSearchChoice(choice)

        #expect(vm.sessions.first?.memory.lastSelectedTarget?.path == "课程B/实验一.md")
        #expect(vm.sessions.first?.memory.lastResolvedTargets.first?.path == "课程B/实验一.md")
        #expect(vm.sessions.first?.memory.lastSearchChoices.isEmpty == true)
    }

    @MainActor
    @Test("selectSearchChoice ignores stale result state for another session")
    func selectSearchChoiceIgnoresStaleResultStateForAnotherSession() async throws {
        let recorder = AgentMessageMockURLProtocol.Recorder()
        recorder.responses["/api/search/query"] = """
        {
          "hits":[],
          "needs_selection":false,
          "media":[],
          "latency_ms":1
        }
        """.data(using: .utf8)!
        let vm = makeIsolatedAppAgentViewModel(
            apiClient: APIClient(baseURL: "http://lazy-tool.test", session: agentMessageMockSession(recorder: recorder))
        )
        let choice = SearchChoice(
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
        vm.sessions = [
            AppAgentSession(id: "s1"),
            AppAgentSession(id: "s2")
        ]
        vm.selectedSessionID = "s2"
        vm.lastSearchQuery = "实验一在哪"
        vm.searchChoices = [choice]
        vm.searchResultSessionID = "s1"

        await vm.selectSearchChoice(choice)

        #expect(recorder.requests["/api/search/query"] == nil)
        #expect(vm.sessions.first(where: { $0.id == "s2" })?.memory.lastSelectedTarget == nil)
        #expect(vm.sessions.first(where: { $0.id == "s2" })?.messages.isEmpty == true)
    }

    @MainActor
    @Test("selectSearchChoice appends response to original session after session list changes")
    func selectSearchChoiceAppendsResponseToOriginalSessionAfterSessionListChanges() async throws {
        let recorder = AgentMessageMockURLProtocol.Recorder()
        recorder.responseDelay = 0.15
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
        vm.sessions = [
            AppAgentSession(id: "s1"),
            AppAgentSession(id: "s2")
        ]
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
        vm.searchResultSessionID = "s1"

        let choice = vm.searchChoices[0]
        let choiceTask = Task {
            await vm.selectSearchChoice(choice)
        }
        try await Task.sleep(nanoseconds: 40_000_000)
        vm.sessions.insert(AppAgentSession(id: "inserted"), at: 0)

        await choiceTask.value

        let originalMessages = try #require(vm.sessions.first(where: { $0.id == "s1" })?.messages)
        let insertedMessages = try #require(vm.sessions.first(where: { $0.id == "inserted" })?.messages)
        #expect(originalMessages.map(\.role) == [.assistant])
        #expect(insertedMessages.isEmpty)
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

private func workflowRunResponseJSON(id: String = "run-1", workflowID: String = "workflow-1", status: String = "running") -> Data {
    """
    {
      "id":"\(id)",
      "workflow_id":"\(workflowID)",
      "status":"\(status)",
      "trigger":"manual",
      "workflow_snapshot":{
        "id":"\(workflowID)",
        "name":"Flow",
        "description":"",
        "status":"draft",
        "source":"manual",
        "nodes":[],
        "edges":[],
        "created_at":"2026-06-10T00:00:00Z",
        "updated_at":"2026-06-10T00:00:00Z"
      },
      "nodes":[{
        "run_id":"\(id)",
        "node_id":"node-search",
        "title":"Research",
        "type":"search.step",
        "status":"\(status == "succeeded" ? "succeeded" : "running")",
        "input":{"query":"agent"},
        "output":{"answer":"result"},
        "logs":["started"],
        "duration_ms":12
      }],
      "created_at":"2026-06-10T00:00:00Z"
    }
    """.data(using: .utf8)!
}

private func workflowRunEventJSON(runID: String = "run-1", sequence: UInt64 = 1, type: String = "node.succeeded") -> Data {
    """
    {
      "run_id":"\(runID)",
      "sequence":\(sequence),
      "type":"\(type)",
      "node_id":"node-search",
      "created_at":"2026-06-10T00:00:01Z"
    }
    """.data(using: .utf8)!
}

private func makeIsolatedAppAgentViewModel(apiClient: APIClient = APIClient(baseURL: "http://localhost:9999")) -> AppAgentViewModel {
    let directory = FileManager.default.temporaryDirectory
        .appendingPathComponent("LazyTool-AppAgentViewModelTests-\(UUID().uuidString)", isDirectory: true)
    return AppAgentViewModel(
        apiClient: apiClient,
        persistence: AppAgentSessionPersistence(directory: directory)
    )
}

private func agentTurnCompletedResponse(
    message: String,
    kind: String = "qa",
    name: String = "general_qa",
    query: String = "",
    artifacts: String = "[]",
    proposals: String = "[]",
    evidence: String = "[]"
) -> Data {
    """
    {"protocol_version":"v2","event_id":"turn-test-000001","turn_id":"turn-test","sequence":1,"created_at":"2026-06-04T12:00:00Z","type":"turn.completed","payload":{"result":{"protocol_version":"v2","turn_id":"turn-test","message":"\(message)","route":{"kind":"\(kind)","name":"\(name)","query":"\(query)"},"artifacts":\(artifacts),"proposals":\(proposals),"evidence":\(evidence)}}}
    """.data(using: .utf8)!
}

private func researchTurnCompletedResponse(query: String, runID: String = "research-run-1") -> Data {
    agentTurnCompletedResponse(
        message: "正在进行联网研究。",
        kind: "research",
        name: "web_research",
        query: query,
        artifacts: """
        [{"type":"research.run","id":"\(runID)","title":"联网研究","payload":{"research_run_id":"\(runID)","query":"\(query)"}}]
        """
    )
}

private final class AgentMessageMockURLProtocol: URLProtocol {
    final class Recorder: @unchecked Sendable {
        let id = UUID().uuidString
        var responses: [String: Data] = [:]
        var statusCodes: [String: Int] = [:]
        var requests: [String: [String: Any]] = [:]
        var requestedPaths: [String] = []
        var responseDelay: TimeInterval = 0
    }

    private static var recorders: [String: Recorder] = [:]
    private static let lock = NSLock()
    private let stoppedLock = NSLock()
    private var stopped = false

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
        let percentEncodedPath = URLComponents(url: url, resolvingAgainstBaseURL: false)?.percentEncodedPath ?? url.path
        recorder.requestedPaths.append(percentEncodedPath)
        if let body = request.httpBody,
           let json = try? JSONSerialization.jsonObject(with: body) as? [String: Any] {
            recorder.requests[url.path] = json
            recorder.requests[percentEncodedPath] = json
        }
        if recorder.responseDelay > 0 {
            let deadline = Date().addingTimeInterval(recorder.responseDelay)
            while Date() < deadline {
                if hasStoppedLoading { return }
                Thread.sleep(forTimeInterval: min(0.01, max(0, deadline.timeIntervalSinceNow)))
            }
        }
        if hasStoppedLoading { return }
        let data = recorder.responses[percentEncodedPath] ?? recorder.responses[url.path] ?? Data()
        let statusCode = recorder.statusCodes[percentEncodedPath] ?? recorder.statusCodes[url.path] ?? 200
        let response = HTTPURLResponse(url: url, statusCode: statusCode, httpVersion: nil, headerFields: ["Content-Type": "application/json"])!
        client?.urlProtocol(self, didReceive: response, cacheStoragePolicy: .notAllowed)
        client?.urlProtocol(self, didLoad: data)
        client?.urlProtocolDidFinishLoading(self)
    }

    override func stopLoading() {
        stoppedLock.lock()
        stopped = true
        stoppedLock.unlock()
    }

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

    private var hasStoppedLoading: Bool {
        stoppedLock.lock()
        defer { stoppedLock.unlock() }
        return stopped
    }
}

@Suite("MarkdownBlock parsing")
struct MarkdownBlockTests {
    @Test("headings, bullets, numbered lists and paragraphs are classified")
    func parsesBlocks() {
        let source = """
        # 标题
        这是第一段
        换行继续同一段

        - 第一点
        * 第二点
        1. 步骤一
        2. 步骤二
        """
        let blocks = MarkdownBlock.parse(source)

        guard case let .heading(level, text) = blocks[0] else {
            Issue.record("expected heading, got \(blocks[0])"); return
        }
        #expect(level == 1)
        #expect(text == "标题")

        // Wrapped prose lines merge into one paragraph.
        guard case let .paragraph(p) = blocks[1] else {
            Issue.record("expected paragraph, got \(blocks[1])"); return
        }
        #expect(p == "这是第一段 换行继续同一段")

        guard case .bullet = blocks[2], case .bullet = blocks[3] else {
            Issue.record("expected two bullets"); return
        }
        guard case let .numbered(_, n, _) = blocks[4] else {
            Issue.record("expected numbered, got \(blocks[4])"); return
        }
        #expect(n == 1)
    }

    @Test("blank lines split paragraphs")
    func splitsParagraphs() {
        let blocks = MarkdownBlock.parse("第一段\n\n第二段")
        let paragraphs = blocks.compactMap { block -> String? in
            if case let .paragraph(text) = block { return text }
            return nil
        }
        #expect(paragraphs == ["第一段", "第二段"])
    }
}
