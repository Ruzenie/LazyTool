package api

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/ruzenie/lazy-tool/internal/core"
)

type deviceMetaApp struct {
	BundleID string
	Name     string
	PID      int
	IsFront  bool
}

type deviceMetaProcess struct {
	Name          string
	Command       string
	Args          string
	WorkingDir    string
	PID           int
	PPID          int
	Kind          string
	CPUPercent    float64
	MemoryPercent float64
	IsAgent       bool
}

type deviceMeta struct {
	Apps      []deviceMetaApp
	Processes []deviceMetaProcess
}

func parseDeviceMeta(raw string) deviceMeta {
	var meta deviceMeta
	_ = json.Unmarshal([]byte(raw), &meta)
	return meta
}

func (s *Server) agentKnowledge() []AgentKnowledgeItem {
	items := []AgentKnowledgeItem{
		{Title: "导航页面", Content: "首页、设备监控、规则管理、讨论室、任务历史、设置。"},
		{Title: "设置分类", Content: "通用设置、API 设置、后端服务、通知设置、关于。"},
		{Title: "应用控制动作", Content: "可跳转页面、打开设置分类、刷新设备/任务/Agent 会话、进入规则创建、进入新建讨论、按 PID 终止进程、启动 codex/claude-code/opencode 托管会话。"},
		{Title: "讨论室工作流", Content: "讨论室可新建讨论，为多个 AI 分配名称、职责、provider、model 和 system prompt，运行后展示多轮观点、共识分数和执行方案。"},
		{Title: "文档知识系统", Content: "当前版本使用应用状态和内置功能说明作为检索上下文；后续可接入文件索引、向量库和权限系统。"},
		{Title: "搜索模块", Content: "搜索模块 search module 负责 LazyTool 的本地检索、知识库、搜索源、引用、文件路径匹配、FTS 查询和深度检索开关。后端主要在 internal/search/store.go、internal/search/indexer.go、internal/search/types.go、internal/api/search.go、internal/api/agent_llm.go；路由在 /api/search/config、/api/search/sources、/api/search/index、/api/search/query、/api/search/answer。macOS 设置入口在设置 > 知识库/搜索源，前端代码主要在 macos/LazyTool/Views/Settings/SettingsView.swift 和 macos/LazyTool/Services/APIClient.swift。"},
		{Title: "搜索源设置", Content: "搜索源、知识库、本机目录、检索模式和深度检索开关位于设置页面的知识库区域。标准检索不消耗 token；深度检索开启后才允许 AI 查询理解、embedding、AI rerank 等高成本能力。"},
	}

	if summary := s.cachedDeviceSummary(); summary != "" {
		items = append(items, AgentKnowledgeItem{
			Title:   "设备状态",
			Content: summary,
		})
	}
	if tasks, err := s.store.ListTaskResults(8); err == nil {
		items = append(items, AgentKnowledgeItem{
			Title:   "最近任务",
			Content: summarizeTasks(tasks),
		})
	}

	s.cfgMu.RLock()
	providerName, _, model := configuredAgentProvider(s.cfg.Agent, s.cfg.Providers)
	s.cfgMu.RUnlock()
	if providerName == "" {
		items = append(items, AgentKnowledgeItem{Title: "模型配置", Content: "尚未单独配置应用驱动 AI，系统会使用本地规则执行基础应用控制。"})
	} else {
		items = append(items, AgentKnowledgeItem{Title: "模型配置", Content: fmt.Sprintf("应用驱动 AI 使用 provider：%s，model：%s。", providerName, model)})
	}
	return items
}

func summarizeDevices(devices []core.Device) string {
	if len(devices) == 0 {
		return "暂无设备。"
	}
	parts := make([]string, 0, len(devices))
	for _, device := range devices {
		meta := parseDeviceMeta(device.Meta)
		agents := []string{}
		for _, process := range meta.Processes {
			if process.IsAgent {
				agents = append(agents, fmt.Sprintf("%s(pid:%d)", process.Name, process.PID))
			}
		}
		apps := []string{}
		for _, app := range meta.Apps {
			if len(apps) >= 24 {
				break
			}
			apps = append(apps, fmt.Sprintf("%s(pid:%d)", app.Name, app.PID))
		}
		frontApp := ""
		for _, app := range meta.Apps {
			if app.IsFront {
				frontApp = fmt.Sprintf("，前台:%s(pid:%d)", app.Name, app.PID)
				break
			}
		}
		agentText := ""
		if len(agents) > 0 {
			agentText = "，AI进程:" + strings.Join(agents, "、")
		}
		appText := ""
		if len(apps) > 0 {
			appText = "，可关闭应用:" + strings.Join(apps, "、")
		}
		parts = append(parts, fmt.Sprintf("%s[%s](%s%s，应用:%d，进程:%d%s%s)", device.Name, device.ID, device.Status, frontApp, len(meta.Apps), len(meta.Processes), appText, agentText))
	}
	return strings.Join(parts, "、")
}

func summarizeTasks(tasks []core.TaskResult) string {
	if len(tasks) == 0 {
		return "暂无任务。"
	}
	parts := make([]string, 0, len(tasks))
	for _, task := range tasks {
		parts = append(parts, fmt.Sprintf("%s:%s", task.TaskID, task.Status))
	}
	return strings.Join(parts, "、")
}

func (s *Server) cachedDeviceSummary() string {
	s.deviceCacheMu.Lock()
	defer s.deviceCacheMu.Unlock()
	if time.Since(s.deviceCacheTime) < 5*time.Second && s.deviceCacheVal != "" {
		return s.deviceCacheVal
	}
	devices, err := s.store.ListDevices()
	if err != nil || len(devices) == 0 {
		return ""
	}
	s.deviceCacheVal = summarizeDevices(devices)
	s.deviceCacheTime = time.Now()
	return s.deviceCacheVal
}
