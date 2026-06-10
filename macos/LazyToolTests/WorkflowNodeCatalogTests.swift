import Testing
import Foundation
@testable import LazyToolCore

@Suite("WorkflowNodeCatalog Tests")
struct WorkflowNodeCatalogTests {
    @Test("catalog exposes concrete workflow node templates")
    func catalogExposesConcreteWorkflowNodeTemplates() {
        let ids = WorkflowNodeCatalog.categories.flatMap { $0.templates.map(\.id) }

        #expect(ids.contains("trigger.webhook"))
        #expect(ids.contains("trigger.cron"))
        #expect(ids.contains("macos.open_app"))
        #expect(ids.contains("macos.read_frontmost_context"))
        #expect(ids.contains("browser.open_url"))
        #expect(ids.contains("shortcut.run"))
        #expect(ids.contains("search.local"))
        #expect(ids.contains("search.web"))
        #expect(ids.contains("agent.codex"))
        #expect(ids.contains("agent.claude_code"))
        #expect(ids.contains("agent.opencode"))
        #expect(ids.contains("dev.run_cli_task"))
        #expect(ids.contains("internal.create_discussion"))
        #expect(ids.contains("internal.refresh_devices"))
        #expect(ids.contains("internal.refresh_tasks"))
        #expect(ids.contains("internal.kill_process"))
        #expect(ids.contains("output.notification"))
    }

    @Test("catalog includes the new Dify-style nodes")
    func catalogIncludesNewNodes() {
        let ids = WorkflowNodeCatalog.templates.map(\.id)
        #expect(ids.contains("http.request"))
        #expect(ids.contains("control.switch"))
        #expect(ids.contains("control.delay"))
        #expect(ids.contains("data.set"))
        #expect(ids.contains("llm.chat"))
        #expect(ids.contains("workflow.call"))
        #expect(ids.contains("control.foreach"))
    }

    @Test("search filters templates by query and returns all when empty")
    func searchFiltersTemplates() {
        // Empty query returns the full catalog.
        #expect(WorkflowNodeCatalog.search("").count == WorkflowNodeCatalog.templates.count)
        // Matches by title/summary keyword.
        let llm = WorkflowNodeCatalog.search("LLM")
        #expect(llm.contains { $0.id == "llm.chat" })
        // Matches by template id.
        let http = WorkflowNodeCatalog.search("http")
        #expect(http.contains { $0.id == "http.request" })
        // No match yields an empty result.
        #expect(WorkflowNodeCatalog.search("zzz-not-a-node").isEmpty)
    }

    @Test("development templates default to headless hosted agent sessions")
    func developmentTemplatesDefaultToHeadlessHostedAgentSessions() throws {
        let codex = try #require(WorkflowNodeCatalog.template(id: "agent.codex"))
        let claude = try #require(WorkflowNodeCatalog.template(id: "agent.claude_code"))

        #expect(codex.nodeType == .agentStep)
        #expect(codex.defaultConfig["executor"] == .string("codex"))
        #expect(codex.defaultConfig["mode"] == .string("headless"))
        #expect(codex.defaultConfig["prompt"] == .string(""))

        #expect(claude.nodeType == .agentStep)
        #expect(claude.defaultConfig["executor"] == .string("claude-code"))
        #expect(claude.defaultConfig["mode"] == .string("headless"))
        #expect(claude.defaultConfig["prompt"] == .string(""))
    }

    @MainActor
    @Test("view model adds concrete catalog node")
    func viewModelAddsConcreteCatalogNode() throws {
        let vm = WorkflowViewModel(apiClient: APIClient(baseURL: "http://localhost:9999"))
        let now = Date()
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
                createdAt: now,
                updatedAt: now
            )
        ]
        vm.selectedWorkflowID = "workflow-1"
        vm.selectedNodeID = "node-trigger"

        let template = try #require(WorkflowNodeCatalog.template(id: "agent.codex"))
        vm.addNode(template: template)

        let node = try #require(vm.selectedWorkflow?.nodes.last)
        #expect(node.type == .agentStep)
        #expect(node.title == "Codex")
        #expect(node.config["template_id"] == .string("agent.codex"))
        #expect(node.config["executor"] == .string("codex"))
        #expect(node.config["mode"] == .string("headless"))
        #expect(node.status == .needsConfig)
        #expect(vm.selectedWorkflow?.edges.last?.sourceNodeID == "node-trigger")
        #expect(vm.selectedWorkflow?.edges.last?.targetNodeID == node.id)
    }
}
