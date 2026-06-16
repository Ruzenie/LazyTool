import Foundation

public enum WorkflowConfigFieldKind: String, Codable, Equatable {
    case text
    case multiline
    case picker
    case number
    case keyValue
    case images
}

public struct WorkflowConfigOption: Identifiable, Codable, Equatable {
    public let value: String
    public let label: String

    public var id: String { value }

    public init(value: String, label: String) {
        self.value = value
        self.label = label
    }
}

public struct WorkflowConfigField: Identifiable, Codable, Equatable {
    public let key: String
    public let label: String
    public let prompt: String
    public let kind: WorkflowConfigFieldKind
    public let options: [WorkflowConfigOption]
    public let required: Bool

    public var id: String { key }

    public init(
        key: String,
        label: String,
        prompt: String = "",
        kind: WorkflowConfigFieldKind = .text,
        options: [WorkflowConfigOption] = [],
        required: Bool = false
    ) {
        self.key = key
        self.label = label
        self.prompt = prompt
        self.kind = kind
        self.options = options
        self.required = required
    }
}

public struct WorkflowNodeTemplate: Identifiable, Codable, Equatable {
    public let id: String
    public let categoryID: String
    public let nodeType: WorkflowNodeType
    public let title: String
    public let summary: String
    public let icon: String
    public let defaultConfig: [String: JSONValue]
    public let fields: [WorkflowConfigField]
    public let requiredKeys: [String]
    public let requiredAnyGroups: [[String]]

    public init(
        id: String,
        categoryID: String,
        nodeType: WorkflowNodeType,
        title: String,
        summary: String,
        icon: String,
        defaultConfig: [String: JSONValue],
        fields: [WorkflowConfigField],
        requiredKeys: [String] = [],
        requiredAnyGroups: [[String]] = []
    ) {
        self.id = id
        self.categoryID = categoryID
        self.nodeType = nodeType
        self.title = title
        self.summary = summary
        self.icon = icon
        self.defaultConfig = defaultConfig
        self.fields = fields
        self.requiredKeys = requiredKeys
        self.requiredAnyGroups = requiredAnyGroups
    }

    public func makeNode(position: WorkflowPosition) -> WorkflowNode {
        let safeID = id.replacingOccurrences(of: ".", with: "-").replacingOccurrences(of: "_", with: "-")
        let node = WorkflowNode(
            id: "node-\(safeID)-\(UUID().uuidString.prefix(8))",
            type: nodeType,
            title: title,
            summary: summary,
            position: position,
            status: .ready,
            config: defaultConfig
        )
        let status: WorkflowNodeStatus = WorkflowNodeCatalog.missingRequiredFields(for: node).isEmpty ? .ready : .needsConfig
        return WorkflowNode(
            id: node.id,
            type: node.type,
            title: node.title,
            summary: node.summary,
            position: node.position,
            status: status,
            config: node.config
        )
    }
}

public struct WorkflowNodeCategory: Identifiable, Codable, Equatable {
    public let id: String
    public let title: String
    public let templates: [WorkflowNodeTemplate]

    public init(id: String, title: String, templates: [WorkflowNodeTemplate]) {
        self.id = id
        self.title = title
        self.templates = templates
    }
}

public enum WorkflowNodeCatalog {
    public static let categories: [WorkflowNodeCategory] = [
        WorkflowNodeCategory(id: "trigger", title: "触发", templates: [
            template(
                id: "trigger.manual",
                categoryID: "trigger",
                nodeType: .triggerManual,
                title: "手动开始",
                summary: "手动触发这个工作流",
                icon: "play.circle",
                fields: []
            ),
            template(
                id: "trigger.webhook",
                categoryID: "trigger",
                nodeType: .triggerManual,
                title: "Webhook 触发",
                summary: "HTTP POST /api/workflows/{id}/webhook 触发,输入可用 {{input.xxx}} 引用",
                icon: "link.circle",
                fields: []
            ),
            template(
                id: "trigger.cron",
                categoryID: "trigger",
                nodeType: .triggerManual,
                title: "定时触发",
                summary: "外部调度器按 cron 表达式 POST /api/workflows/{id}/cron 触发",
                icon: "calendar.badge.clock",
                defaults: ["cron": .string("0 9 * * *")],
                fields: [field("cron", "Cron", "0 9 * * *", required: true)],
                required: ["cron"]
            )
        ]),
        WorkflowNodeCategory(id: "control", title: "控制", templates: [
            template(
                id: "control.condition",
                categoryID: "control",
                nodeType: .conditionIf,
                title: "条件判断",
                summary: "根据条件选择下一步",
                icon: "arrow.triangle.branch",
                defaults: ["expression": .string("")],
                fields: [field("expression", "条件", "status == success", required: true)],
                required: ["expression"]
            ),
            template(
                id: "control.human_confirm",
                categoryID: "control",
                nodeType: .humanConfirm,
                title: "人工确认",
                summary: "执行前由用户确认",
                icon: "checkmark.shield",
                defaults: ["message": .string("")],
                fields: [field("message", "确认文案", "继续执行？", required: true)],
                required: ["message"]
            ),
            template(
                id: "control.switch",
                categoryID: "control",
                nodeType: .switchMulti,
                title: "多分支",
                summary: "按多个条件选择分支",
                icon: "arrow.triangle.branch",
                defaults: ["cases": .object([:])],
                fields: [keyValue("cases", "分支(标签→条件)")]
            ),
            template(
                id: "control.delay",
                categoryID: "control",
                nodeType: .delay,
                title: "延时等待",
                summary: "等待指定秒数后继续",
                icon: "clock",
                defaults: ["seconds": .string("5")],
                fields: [field("seconds", "秒数", "5", kind: .number, required: true)],
                required: ["seconds"]
            ),
            template(
                id: "control.foreach",
                categoryID: "control",
                nodeType: .forEach,
                title: "For Each",
                summary: "逐项执行子工作流，可并行",
                icon: "repeat",
                defaults: ["items": .string("")],
                fields: [
                    field("items", "数组/列表", "{{nodes.search.output.items}} 或 [\"a\",\"b\"]", kind: .multiline, required: true),
                    field("workflow_id", "子工作流 ID", "留空则仅展开数组", kind: .text, required: false),
                    field("parallel", "并行执行", "true / false", kind: .text, required: false),
                    field("max_parallel", "并行上限", "4", kind: .number, required: false),
                    field("continue_on_error", "出错继续", "true / false", kind: .text, required: false)
                ],
                required: ["items"]
            )
        ]),
        WorkflowNodeCategory(id: "data", title: "数据", templates: [
            template(
                id: "data.set",
                categoryID: "data",
                nodeType: .dataSet,
                title: "变量赋值",
                summary: "设置可被下游引用的变量",
                icon: "square.stack.3d.down.right",
                defaults: ["assignments": .object([:])],
                fields: [keyValue("assignments", "变量(名称→值)")]
            )
        ]),
        WorkflowNodeCategory(id: "workflow", title: "工作流", templates: [
            template(
                id: "workflow.call",
                categoryID: "workflow",
                nodeType: .workflowCall,
                title: "调用工作流",
                summary: "运行另一个工作流并返回结果",
                icon: "point.3.connected.trianglepath.dotted",
                defaults: ["workflow_id": .string("")],
                fields: [field("workflow_id", "工作流 ID", "workflow-...", required: true)],
                required: ["workflow_id"]
            )
        ]),
        WorkflowNodeCategory(id: "ai", title: "AI", templates: [
            template(
                id: "llm.chat",
                categoryID: "ai",
                nodeType: .llmChat,
                title: "LLM 对话",
                summary: "调用大模型生成内容",
                icon: "wand.and.stars",
                defaults: [
                    "provider": .string(""),
                    "model": .string(""),
                    "system": .string(""),
                    "prompt": .string(""),
                    "max_tokens": .string("")
                ],
                fields: [
                    field("provider", "模型服务", "默认 Agent 服务"),
                    field("model", "模型", "默认模型"),
                    field("system", "系统提示", "你是一个有用的助手", kind: .multiline),
                    field("prompt", "提示词", "需要模型完成的任务，可用 {{nodes.x.output.y}} 引用上游", kind: .multiline, required: true),
                    field("images", "图片", "", kind: .images),
                    field("max_tokens", "最大 token", "800", kind: .number)
                ],
                required: ["prompt"]
            )
        ]),
        WorkflowNodeCategory(id: "macos", title: "macOS", templates: [
            template(
                id: "macos.open_app",
                categoryID: "macos",
                nodeType: .automationAction,
                title: "打开应用",
                summary: "打开指定 macOS 应用",
                icon: "macwindow",
                defaults: ["capability": .string("macos.open_app"), "target": .string("")],
                fields: [field("target", "应用", "Safari", required: true)],
                required: ["capability", "target"]
            ),
            template(
                id: "macos.read_frontmost_context",
                categoryID: "macos",
                nodeType: .automationAction,
                title: "读取前台上下文",
                summary: "读取当前前台应用和窗口信息",
                icon: "rectangle.inset.filled.and.person.filled",
                defaults: ["capability": .string("macos.read_frontmost_context")],
                fields: [],
                required: ["capability"]
            ),
            template(
                id: "shortcut.run",
                categoryID: "macos",
                nodeType: .automationAction,
                title: "运行快捷指令",
                summary: "运行指定 macOS 快捷指令",
                icon: "square.stack.3d.up",
                defaults: ["capability": .string("shortcut.run"), "target": .string("")],
                fields: [field("target", "快捷指令", "Daily Report", required: true)],
                required: ["capability"],
                requiredAny: [["target", "shortcut"]]
            )
        ]),
        WorkflowNodeCategory(id: "browser", title: "浏览器", templates: [
            template(
                id: "browser.open_url",
                categoryID: "browser",
                nodeType: .automationAction,
                title: "打开 URL",
                summary: "在浏览器打开指定链接",
                icon: "safari",
                defaults: ["capability": .string("browser.open_url"), "url": .string("")],
                fields: [field("url", "URL", "https://example.com", required: true)],
                required: ["capability", "url"]
            )
        ]),
        WorkflowNodeCategory(id: "search", title: "搜索", templates: [
            template(
                id: "search.local",
                categoryID: "search",
                nodeType: .searchStep,
                title: "本地检索",
                summary: "检索 LazyTool 和本机内容",
                icon: "magnifyingglass",
                defaults: ["capability": .string("search.local"), "query": .string(""), "scope": .string("local")],
                fields: [
                    field("query", "搜索词", "最近的任务", kind: .multiline, required: true),
                    picker("scope", "范围", [("local", "本地"), ("project", "项目"), ("global", "全局")])
                ],
                required: ["query"]
            ),
            template(
                id: "search.web",
                categoryID: "search",
                nodeType: .searchStep,
                title: "联网调研",
                summary: "联网检索并综合回答",
                icon: "network",
                defaults: [
                    "capability": .string("search.web"),
                    "query": .string(""),
                    "max_results": .string(""),
                    "provider": .string(""),
                    "model": .string("")
                ],
                fields: [
                    field("query", "调研问题", "调研主题", kind: .multiline, required: true),
                    field("max_results", "来源上限", "10", kind: .number),
                    field("provider", "模型服务", "默认 Agent 服务"),
                    field("model", "模型", "默认模型")
                ],
                required: ["query"]
            )
        ]),
        WorkflowNodeCategory(id: "development", title: "开发", templates: [
            agentTemplate(id: "agent.codex", title: "Codex", executor: "codex", icon: "sparkles"),
            agentTemplate(id: "agent.claude_code", title: "Claude Code", executor: "claude-code", icon: "terminal"),
            agentTemplate(id: "agent.opencode", title: "OpenCode", executor: "opencode", icon: "chevron.left.forwardslash.chevron.right"),
            template(
                id: "dev.run_cli_task",
                categoryID: "development",
                nodeType: .automationAction,
                title: "通用 CLI 任务",
                summary: "派发开发任务给执行器",
                icon: "terminal",
                defaults: [
                    "capability": .string("dev.run_cli_task"),
                    "target": .string("codex"),
                    "prompt": .string(""),
                    "workdir": .string("")
                ],
                fields: [
                    picker("target", "执行器", [("codex", "Codex"), ("claude-code", "Claude Code"), ("opencode", "OpenCode")]),
                    field("prompt", "任务", "要执行的开发任务", kind: .multiline, required: true),
                    field("workdir", "目录", "/Users/me/project")
                ],
                required: ["capability", "prompt"]
            )
        ]),
        WorkflowNodeCategory(id: "internal", title: "内部", templates: [
            template(
                id: "internal.create_discussion",
                categoryID: "internal",
                nodeType: .automationAction,
                title: "创建讨论",
                summary: "创建多 Agent 讨论",
                icon: "bubble.left.and.bubble.right",
                defaults: ["internal_action": .string("create_discussion"), "topic": .string(""), "max_rounds": .string("3")],
                fields: [
                    field("topic", "主题", "讨论主题", kind: .multiline, required: true),
                    field("max_rounds", "轮数", "3", kind: .number)
                ],
                required: ["internal_action", "topic"]
            ),
            template(
                id: "internal.refresh_devices",
                categoryID: "internal",
                nodeType: .automationAction,
                title: "刷新设备",
                summary: "刷新设备和进程状态",
                icon: "desktopcomputer",
                defaults: ["internal_action": .string("refresh_devices")],
                fields: [],
                required: ["internal_action"]
            ),
            template(
                id: "internal.refresh_tasks",
                categoryID: "internal",
                nodeType: .automationAction,
                title: "刷新任务",
                summary: "刷新任务列表",
                icon: "list.bullet.rectangle",
                defaults: ["internal_action": .string("refresh_tasks")],
                fields: [],
                required: ["internal_action"]
            ),
            template(
                id: "internal.kill_process",
                categoryID: "internal",
                nodeType: .automationAction,
                title: "终止进程",
                summary: "确认后终止指定 PID",
                icon: "xmark.octagon",
                defaults: ["internal_action": .string("kill_process"), "pid": .string(""), "force": .string("false")],
                fields: [
                    field("pid", "PID", "1234", kind: .number, required: true),
                    field("name", "进程名", "进程名"),
                    picker("force", "强制", [("false", "否"), ("true", "是")])
                ],
                required: ["internal_action", "pid"]
            )
        ]),
        WorkflowNodeCategory(id: "integration", title: "集成", templates: [
            template(
                id: "http.request",
                categoryID: "integration",
                nodeType: .httpRequest,
                title: "HTTP 请求",
                summary: "调用外部 HTTP/REST 接口",
                icon: "globe",
                defaults: [
                    "method": .string("GET"),
                    "url": .string(""),
                    "headers": .object([:]),
                    "body": .string(""),
                    "timeout_seconds": .string("")
                ],
                fields: [
                    picker("method", "方法", [("GET", "GET"), ("POST", "POST"), ("PUT", "PUT"), ("PATCH", "PATCH"), ("DELETE", "DELETE")]),
                    field("url", "URL", "https://api.example.com/v1/...", required: true),
                    keyValue("headers", "请求头"),
                    field("body", "请求体", "{\"key\": \"value\"}", kind: .multiline),
                    field("timeout_seconds", "超时秒数", "30", kind: .number)
                ],
                required: ["method", "url"]
            )
        ]),
        WorkflowNodeCategory(id: "output", title: "输出", templates: [
            template(
                id: "output.notification",
                categoryID: "output",
                nodeType: .outputNotify,
                title: "通知输出",
                summary: "在应用内显示通知",
                icon: "bell",
                defaults: ["message": .string(""), "level": .string("info")],
                fields: [
                    field("title", "标题", "工作流完成"),
                    field("message", "内容", "通知内容", kind: .multiline, required: true),
                    picker("level", "级别", [("info", "信息"), ("success", "成功"), ("warning", "警告"), ("error", "错误")])
                ],
                required: ["message"]
            )
        ])
    ]

    public static var templates: [WorkflowNodeTemplate] {
        categories.flatMap(\.templates)
    }

    public static func template(id: String) -> WorkflowNodeTemplate? {
        templates.first { $0.id == id }
    }

    /// Fuzzy-ish search over the catalog for the quick-add panel. An empty query
    /// returns every template; otherwise matches title/summary/category/id
    /// case-insensitively. Results preserve catalog order.
    public static func search(_ query: String) -> [WorkflowNodeTemplate] {
        let trimmed = query.trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
        guard !trimmed.isEmpty else { return templates }
        return templates.filter { template in
            let haystack = [
                template.title,
                template.summary,
                template.id,
                categoryTitle(for: template.categoryID)
            ].joined(separator: " ").lowercased()
            return haystack.contains(trimmed)
        }
    }

    public static func template(for node: WorkflowNode) -> WorkflowNodeTemplate? {
        if let templateID = stringValue(node.config["template_id"]), let template = template(id: templateID) {
            return template
        }
        if let capability = stringValue(node.config["capability"]), let template = template(id: capability) {
            return template
        }
        if let internalAction = stringValue(node.config["internal_action"]) {
            return template(id: "internal.\(internalAction)")
        }
        if node.type == .agentStep, let executor = stringValue(node.config["executor"]) {
            switch executor {
            case "codex": return template(id: "agent.codex")
            case "claude-code": return template(id: "agent.claude_code")
            case "opencode": return template(id: "agent.opencode")
            default: return nil
            }
        }
        if node.type == .searchStep, let capability = stringValue(node.config["capability"]) {
            return template(id: capability)
        }
        if node.type == .llmChat {
            return template(id: "llm.chat")
        }
        return nil
    }

    public static func defaultTemplate(for type: WorkflowNodeType) -> WorkflowNodeTemplate? {
        switch type {
        case .triggerManual: return template(id: "trigger.manual")
        case .conditionIf: return template(id: "control.condition")
        case .automationAction: return template(id: "macos.open_app")
        case .agentStep: return template(id: "agent.codex")
        case .searchStep: return template(id: "search.local")
        case .humanConfirm: return template(id: "control.human_confirm")
        case .outputNotify: return template(id: "output.notification")
        case .httpRequest: return template(id: "http.request")
        case .switchMulti: return template(id: "control.switch")
        case .dataSet: return template(id: "data.set")
        case .delay: return template(id: "control.delay")
        case .llmChat: return template(id: "llm.chat")
        case .workflowCall: return template(id: "workflow.call")
        case .forEach: return template(id: "control.foreach")
        }
    }

    public static func categoryTitle(for id: String) -> String {
        categories.first { $0.id == id }?.title ?? id
    }

    public static func hasExplicitTemplateID(_ node: WorkflowNode) -> Bool {
        guard let templateID = stringValue(node.config["template_id"]) else { return false }
        return !templateID.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty
    }

    public static func missingRequiredFields(for node: WorkflowNode) -> [String] {
        guard let template = template(for: node) else { return [] }
        return missingRequiredFields(template: template, config: node.config)
    }

    public static func missingRequiredFields(template: WorkflowNodeTemplate, config: [String: JSONValue]) -> [String] {
        var missing: [String] = []
        for key in template.requiredKeys {
            if stringValue(config[key])?.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty ?? true {
                missing.append(key)
            }
        }
        for group in template.requiredAnyGroups {
            let hasValue = group.contains { key in
                !(stringValue(config[key])?.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty ?? true)
            }
            if !hasValue {
                missing.append(group.joined(separator: "|"))
            }
        }
        return missing
    }

    private static func template(
        id: String,
        categoryID: String,
        nodeType: WorkflowNodeType,
        title: String,
        summary: String,
        icon: String,
        defaults: [String: JSONValue] = [:],
        fields: [WorkflowConfigField],
        required: [String] = [],
        requiredAny: [[String]] = []
    ) -> WorkflowNodeTemplate {
        var config = defaults
        config["template_id"] = .string(id)
        return WorkflowNodeTemplate(
            id: id,
            categoryID: categoryID,
            nodeType: nodeType,
            title: title,
            summary: summary,
            icon: icon,
            defaultConfig: config,
            fields: fields,
            requiredKeys: required,
            requiredAnyGroups: requiredAny
        )
    }

    private static func agentTemplate(id: String, title: String, executor: String, icon: String) -> WorkflowNodeTemplate {
        template(
            id: id,
            categoryID: "development",
            nodeType: .agentStep,
            title: title,
            summary: "用 \(title) 执行开发任务",
            icon: icon,
            defaults: [
                "executor": .string(executor),
                "mode": .string("headless"),
                "prompt": .string(""),
                "workdir": .string(""),
                "timeout_seconds": .string("")
            ],
            fields: [
                picker("executor", "执行器", [("codex", "Codex"), ("claude-code", "Claude Code"), ("opencode", "OpenCode")]),
                picker("mode", "模式", [("headless", "Headless"), ("terminal", "Terminal")]),
                field("prompt", "任务", "要交给执行器的任务", kind: .multiline, required: true),
                field("workdir", "目录", "/Users/me/project"),
                field("timeout_seconds", "超时秒数", "0", kind: .number)
            ],
            required: ["executor", "prompt"]
        )
    }

    private static func field(
        _ key: String,
        _ label: String,
        _ prompt: String,
        kind: WorkflowConfigFieldKind = .text,
        required: Bool = false
    ) -> WorkflowConfigField {
        WorkflowConfigField(key: key, label: label, prompt: prompt, kind: kind, required: required)
    }

    private static func picker(_ key: String, _ label: String, _ values: [(String, String)], required: Bool = false) -> WorkflowConfigField {
        WorkflowConfigField(
            key: key,
            label: label,
            kind: .picker,
            options: values.map { WorkflowConfigOption(value: $0.0, label: $0.1) },
            required: required
        )
    }

    private static func keyValue(_ key: String, _ label: String, required: Bool = false) -> WorkflowConfigField {
        WorkflowConfigField(key: key, label: label, kind: .keyValue, required: required)
    }

    private static func stringValue(_ value: JSONValue?) -> String? {
        if case let .string(text) = value {
            return text
        }
        return nil
    }
}
