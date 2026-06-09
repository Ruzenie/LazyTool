import Foundation

public enum WorkflowConfigFieldKind: String, Codable, Equatable {
    case text
    case multiline
    case picker
    case number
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
                defaults: ["capability": .string("search.web"), "query": .string(""), "max_results": .string("")],
                fields: [
                    field("query", "调研问题", "调研主题", kind: .multiline, required: true),
                    field("max_results", "来源上限", "10", kind: .number)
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

    private static func stringValue(_ value: JSONValue?) -> String? {
        if case let .string(text) = value {
            return text
        }
        return nil
    }
}
