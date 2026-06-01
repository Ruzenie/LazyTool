package api

import (
	"sort"
	"strings"
)

type AppModule struct {
	ID             string
	Title          string
	Aliases        []string
	Description    string
	BackendFiles   []string
	FrontendFiles  []string
	APIRoutes      []string
	SearchTerms    []string
	SettingsEntry  string
	SupportsAction bool
}

func AppModules() []AppModule {
	return []AppModule{
		{
			ID:           "search",
			Title:        "搜索模块",
			Aliases:      []string{"搜索模块", "检索模块", "搜索引擎", "检索引擎", "知识库", "搜索源", "深度检索", "search module"},
			Description:  "负责本地检索、搜索源、引用、文件路径匹配、FTS 查询、深度检索开关和 AI 查询理解。",
			BackendFiles: []string{"internal/search/store.go", "internal/search/indexer.go", "internal/search/types.go", "internal/api/search.go", "internal/api/agent_llm.go"},
			FrontendFiles: []string{
				"macos/LazyTool/Views/Settings/SettingsView.swift",
				"macos/LazyTool/Services/APIClient.swift",
				"macos/LazyTool/Models/AppAgentSearchUI.swift",
			},
			APIRoutes:     []string{"/api/search/config", "/api/search/sources", "/api/search/index", "/api/search/query", "/api/search/answer"},
			SearchTerms:   []string{"search", "query", "indexer", "FTS", "BM25", "citation", "knowledge"},
			SettingsEntry: "设置 > 知识库/搜索源",
		},
		{
			ID:             "tools",
			Title:          "工具模块",
			Aliases:        []string{"工具模块", "工具系统", "工具执行", "工具审计", "工具注册", "tool module", "tool registry", "internal/tools", "internal/api/tools.go", "/api/tools"},
			Description:    "负责内置工具注册、工具详情、动作预览、工具执行和工具审计。",
			BackendFiles:   []string{"internal/tools/registry.go", "internal/tools/service.go", "internal/tools/defaults.go", "internal/api/tools.go"},
			FrontendFiles:  []string{"macos/LazyTool/ViewModels/AppAgentViewModel.swift", "macos/LazyTool/Views/Agent/AgentHomeView.swift"},
			APIRoutes:      []string{"/api/tools", "/api/tools/audit", "/api/tools/{name}", "/api/tools/preview", "/api/tools/execute"},
			SearchTerms:    []string{"tools", "registry", "preview", "execute", "audit", "工具审计"},
			SupportsAction: true,
		},
		{
			ID:            "discussion",
			Title:         "讨论室",
			Aliases:       []string{"讨论室", "讨论模块", "多 Agent 讨论", "多智能体讨论", "共识", "方案产物"},
			Description:   "负责多 Agent 讨论、阶段流转、共识分数、方案产物和任务拆解。",
			BackendFiles:  []string{"internal/discussion/session.go", "internal/discussion/room.go", "internal/api/discussion.go"},
			FrontendFiles: []string{"macos/LazyTool/Views/Discussion/DiscussionChatView.swift", "macos/LazyTool/ViewModels/DiscussionViewModel.swift"},
			APIRoutes:     []string{"/api/discussions", "/api/discussions/stream", "/api/discussion-presets"},
			SearchTerms:   []string{"discussion", "consensus", "artifact", "preset"},
			SettingsEntry: "讨论室",
		},
		{
			ID:            "agents",
			Title:         "Agent 库",
			Aliases:       []string{"Agent 库", "Agent库", "Agent 市场", "智能体库", "智能体市场", "自定义 Agent"},
			Description:   "负责系统 Agent、自定义 Agent、启用停用和讨论室可用性。",
			BackendFiles:  []string{"internal/api/agent_catalog.go", "internal/agent/catalog.go"},
			FrontendFiles: []string{"macos/LazyTool/Views/Settings/AgentLibrarySettingsView.swift"},
			APIRoutes:     []string{"/api/agents", "/api/system-agents", "/api/custom-agents"},
			SearchTerms:   []string{"agent", "catalog", "system agents", "custom agents"},
			SettingsEntry: "设置 > Agent 库",
		},
		{
			ID:            "devices",
			Title:         "设备模块",
			Aliases:       []string{"设备模块", "设备监控", "设备列表", "进程状态", "应用状态", "本机状态"},
			Description:   "负责设备列表、运行应用、进程上下文和前台应用信息。",
			BackendFiles:  []string{"internal/core/store.go", "internal/api/devices.go", "internal/probes/macos.go"},
			FrontendFiles: []string{"macos/LazyTool/Views/Devices/DeviceDetailView.swift", "macos/LazyTool/ViewModels/DeviceViewModel.swift"},
			APIRoutes:     []string{"/api/devices", "/api/devices/{id}"},
			SearchTerms:   []string{"device", "process", "app", "pid", "frontmost"},
		},
		{
			ID:             "automation",
			Title:          "自动化模块",
			Aliases:        []string{"自动化", "动作预览", "权限", "外部应用控制", "打开应用", "关闭应用"},
			Description:    "负责自动化权限、动作预览、外部应用动作和安全确认。",
			BackendFiles:   []string{"internal/automation/bridge.go", "internal/api/automation.go", "internal/api/agent_process.go"},
			FrontendFiles:  []string{"macos/LazyTool/ViewModels/AppAgentViewModel.swift", "macos/LazyTool/Views/Agent/AgentHomeView.swift"},
			APIRoutes:      []string{"/api/automation/preview", "/api/automation/execute", "/api/automation/permissions", "/api/process/{pid}/kill"},
			SearchTerms:    []string{"automation", "preview", "permission", "kill process", "open app"},
			SupportsAction: true,
		},
		{
			ID:            "tasks",
			Title:         "任务模块",
			Aliases:       []string{"任务模块", "任务历史", "执行结果", "失败任务"},
			Description:   "负责任务创建、任务历史、执行结果和任务索引。",
			BackendFiles:  []string{"internal/api/tasks.go", "internal/core/store.go"},
			FrontendFiles: []string{"macos/LazyTool/Views/Tasks/TaskDetailView.swift", "macos/LazyTool/ViewModels/TaskViewModel.swift"},
			APIRoutes:     []string{"/api/tasks"},
			SearchTerms:   []string{"task", "tasks", "result", "history"},
		},
		{
			ID:            "settings",
			Title:         "设置模块",
			Aliases:       []string{"设置模块", "设置", "API 配置", "模型供应商", "后端服务", "通知设置"},
			Description:   "负责通用设置、API 供应商、应用驱动 AI、知识库、后端服务和通知。",
			BackendFiles:  []string{"internal/api/providers.go", "internal/api/agent.go", "internal/config/config.go"},
			FrontendFiles: []string{"macos/LazyTool/Views/Settings/SettingsView.swift"},
			APIRoutes:     []string{"/api/providers", "/api/agent/config", "/api/search/config"},
			SearchTerms:   []string{"settings", "provider", "config", "model", "api key"},
			SettingsEntry: "设置",
		},
	}
}

func AppModuleByID(id string) (AppModule, bool) {
	for _, module := range AppModules() {
		if module.ID == id {
			return module, true
		}
	}
	return AppModule{}, false
}

func ResolveAppModules(query string) []AppModule {
	normalized := normalizeModuleText(query)
	type scored struct {
		module AppModule
		score  int
	}
	matches := []scored{}
	for _, module := range AppModules() {
		score := 0
		for _, alias := range module.Aliases {
			if strings.Contains(normalized, normalizeModuleText(alias)) {
				score += 100 + len([]rune(alias))
			}
		}
		for _, term := range module.SearchTerms {
			if strings.Contains(normalized, normalizeModuleText(term)) {
				score += 20
			}
		}
		if score > 0 {
			matches = append(matches, scored{module: module, score: score})
		}
	}
	sort.SliceStable(matches, func(i, j int) bool {
		if matches[i].score != matches[j].score {
			return matches[i].score > matches[j].score
		}
		return matches[i].module.ID < matches[j].module.ID
	})
	out := make([]AppModule, 0, len(matches))
	for _, match := range matches {
		out = append(out, match.module)
	}
	return out
}

func (m AppModule) SearchText() string {
	parts := []string{m.ID, m.Title, m.Description, m.SettingsEntry}
	parts = append(parts, m.Aliases...)
	parts = append(parts, m.BackendFiles...)
	parts = append(parts, m.FrontendFiles...)
	parts = append(parts, m.APIRoutes...)
	parts = append(parts, m.SearchTerms...)
	return strings.Join(uniqueStrings(parts), "\n")
}

func normalizeModuleText(value string) string {
	value = strings.ToLower(strings.TrimSpace(value))
	replacer := strings.NewReplacer(" ", "", "\t", "", "\n", "", "　", "", "-", "", "_", "")
	return replacer.Replace(value)
}

func uniqueStrings(values []string) []string {
	seen := map[string]bool{}
	out := []string{}
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value == "" || seen[value] {
			continue
		}
		seen[value] = true
		out = append(out, value)
	}
	return out
}
