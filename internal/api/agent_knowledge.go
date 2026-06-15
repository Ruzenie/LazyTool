package api

import (
	"encoding/json"
	"fmt"
	"github.com/ruzenie/lazy-tool/internal/agentapi"
	"strings"
	"sync"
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

func (s *Server) agentKnowledge() []agentapi.KnowledgeItem {
	items := []agentapi.KnowledgeItem{
		{Title: "导航页面", Content: "首页、设备、工作流、讨论室、任务、设置。"},
		{Title: "应用控制", Content: "支持页面跳转、设置分类、设备/任务/Agent 刷新、工作流草稿编辑、讨论创建、托管会话启动、进程确认终止。"},
		{Title: "搜索设置", Content: "搜索源和检索模式在设置的知识库区域。AI 查询理解独立于深度检索；深度检索用于文件正文、向量和重排。"},
	}

	if summary := s.cachedDeviceSummary(); summary != "" {
		items = append(items, agentapi.KnowledgeItem{
			Title:   "设备状态",
			Content: summary,
		})
	}
	if tasks, err := s.store.ListTaskResults(8); err == nil {
		items = append(items, agentapi.KnowledgeItem{
			Title:   "最近任务",
			Content: summarizeTasks(tasks),
		})
	}

	s.cfgMu.RLock()
	providerName, _, model := configuredAgentProvider(s.cfg.Agent, s.cfg.Providers)
	s.cfgMu.RUnlock()
	if providerName == "" {
		items = append(items, agentapi.KnowledgeItem{Title: "模型配置", Content: "尚未单独配置应用驱动 AI，系统会使用本地启发式执行基础应用控制。"})
	} else {
		items = append(items, agentapi.KnowledgeItem{Title: "模型配置", Content: fmt.Sprintf("应用驱动 AI 使用 provider：%s，model：%s。", providerName, model)})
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

// deviceCache memoises the device summary for a few seconds so repeated agent
// turns don't re-list devices on every request.
type deviceCache struct {
	mu  sync.Mutex
	at  time.Time
	val string
}

func (s *Server) cachedDeviceSummary() string {
	s.device.mu.Lock()
	defer s.device.mu.Unlock()
	if time.Since(s.device.at) < 5*time.Second && s.device.val != "" {
		return s.device.val
	}
	devices, err := s.store.ListDevices()
	if err != nil || len(devices) == 0 {
		return ""
	}
	s.device.val = summarizeDevices(devices)
	s.device.at = time.Now()
	return s.device.val
}
