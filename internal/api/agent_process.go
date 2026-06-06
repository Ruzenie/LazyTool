package api

import (
	"fmt"
	"github.com/ruzenie/lazy-tool/internal/agentapi"
	"sort"
	"strconv"
	"strings"

	"github.com/ruzenie/lazy-tool/internal/core"
)

type processControlCandidate struct {
	DeviceID   string
	DeviceName string
	Name       string
	BundleID   string
	PID        int
	Kind       string
	Command    string
	Args       string
	Score      int
}

func (s *Server) localProcessControlResponse(message string) (agentapi.ChatResponse, bool) {
	lower := strings.ToLower(strings.TrimSpace(message))
	if !containsAny(lower, "关闭", "关掉", "退出", "杀死", "终止", "停止", "结束进程", "强杀", "close", "quit", "kill") {
		return agentapi.ChatResponse{}, false
	}

	if s == nil || s.store == nil {
		return agentapi.ChatResponse{}, false
	}
	devices, err := s.store.ListDevices()
	if err != nil || len(devices) == 0 {
		return agentapi.ChatResponse{}, false
	}

	force := "false"
	if containsAny(lower, "强制", "强杀", "force", "kill -9") {
		force = "true"
	}

	if pid := extractPID(lower); pid > 0 {
		if candidate, ok := findCandidateByPID(devices, pid); ok {
			return confirmKillResponse(candidate, force), true
		}
		return agentapi.ChatResponse{
			Message: fmt.Sprintf("当前设备列表中没有找到 PID %d。你可以先刷新设备监控后再试。", pid),
			Actions: []agentapi.Action{
				{Type: "navigate", Target: "devices", Payload: map[string]string{}},
				{Type: "refresh", Target: "devices", Payload: map[string]string{}},
			},
		}, true
	}

	query := processControlQuery(message)
	if query == "" {
		return agentapi.ChatResponse{}, false
	}
	if isBroadOtherAppsProcessQuery(query) {
		candidates := otherAppProcessControlCandidates(devices)
		if len(candidates) == 0 {
			return agentapi.ChatResponse{
				Message: "当前设备列表中没有找到可关闭的其他应用。你可以先刷新设备监控后再试。",
				Actions: []agentapi.Action{
					{Type: "navigate", Target: "devices", Payload: map[string]string{}},
					{Type: "refresh", Target: "devices", Payload: map[string]string{}},
				},
			}, true
		}
		if len(candidates) > 1 {
			return agentapi.ChatResponse{
				Message: fmt.Sprintf("我找到了多个其他应用，请先指定要关闭哪一个：%s。", summarizeProcessCandidates(candidates, 8)),
				Actions: []agentapi.Action{{Type: "navigate", Target: "devices", Payload: map[string]string{}}},
			}, true
		}
		return confirmKillResponse(candidates[0], force), true
	}
	candidates := findProcessControlCandidates(devices, query)
	if len(candidates) == 0 {
		return agentapi.ChatResponse{
			Message: fmt.Sprintf("当前设备列表中未找到名称包含“%s”的进程或应用。你可以提供进程名或 PID，我来帮你终止。", query),
			Actions: []agentapi.Action{
				{Type: "navigate", Target: "devices", Payload: map[string]string{}},
				{Type: "refresh", Target: "devices", Payload: map[string]string{}},
			},
		}, true
	}

	deviceIDs := map[string]bool{}
	for _, candidate := range candidates {
		deviceIDs[candidate.DeviceID] = true
	}
	if len(deviceIDs) > 1 {
		return agentapi.ChatResponse{
			Message: fmt.Sprintf("我在多个设备上都找到了“%s”。请指定设备名或直接给 PID：%s。", query, summarizeProcessCandidates(candidates, 6)),
			Actions: []agentapi.Action{{Type: "navigate", Target: "devices", Payload: map[string]string{}}},
		}, true
	}

	topScore := candidates[0].Score
	top := []processControlCandidate{}
	for _, candidate := range candidates {
		if candidate.Score == topScore {
			top = append(top, candidate)
		}
	}
	if len(top) > 1 {
		return agentapi.ChatResponse{
			Message: fmt.Sprintf("我找到了多个匹配“%s”的进程，请指定要关闭哪一个：%s。", query, summarizeProcessCandidates(top, 6)),
			Actions: []agentapi.Action{{Type: "navigate", Target: "devices", Payload: map[string]string{}}},
		}, true
	}

	return confirmKillResponse(candidates[0], force), true
}

func confirmKillResponse(candidate processControlCandidate, force string) agentapi.ChatResponse {
	return agentapi.ChatResponse{
		Message: fmt.Sprintf("找到 %s（PID %d，设备 %s）。确认要关闭吗？", candidate.Name, candidate.PID, candidate.DeviceName),
		Actions: []agentapi.Action{
			{
				Type: "confirm_kill_process",
				Payload: map[string]string{
					"pid":       strconv.Itoa(candidate.PID),
					"name":      candidate.Name,
					"device_id": candidate.DeviceID,
					"device":    candidate.DeviceName,
					"force":     force,
				},
			},
		},
	}
}

func processControlQuery(message string) string {
	replacements := []string{"关闭", "关掉", "退出", "杀死", "终止", "停止", "结束进程", "强制", "强杀", "close", "quit", "kill", "帮我", "请", "一下"}
	query := strings.TrimSpace(message)
	for _, item := range replacements {
		query = strings.ReplaceAll(query, item, " ")
		query = strings.ReplaceAll(query, strings.ToUpper(item), " ")
	}
	query = strings.Trim(query, " \t\r\n，。,.!?！？“”\"'")
	return strings.Join(strings.Fields(query), " ")
}

func isBroadOtherAppsProcessQuery(query string) bool {
	compact := compactSemanticText(query)
	return containsAny(compact, "其他应用", "其它应用", "别的应用", "其他app", "其它app", "无关应用")
}

func findCandidateByPID(devices []core.Device, pid int) (processControlCandidate, bool) {
	for _, candidate := range allProcessControlCandidates(devices) {
		if candidate.PID == pid {
			return candidate, true
		}
	}
	return processControlCandidate{}, false
}

func findProcessControlCandidates(devices []core.Device, query string) []processControlCandidate {
	query = strings.ToLower(strings.TrimSpace(query))
	candidates := []processControlCandidate{}
	for _, candidate := range allProcessControlCandidates(devices) {
		score := processCandidateScore(candidate, query)
		if score == 0 {
			continue
		}
		candidate.Score = score
		candidates = append(candidates, candidate)
	}
	sort.SliceStable(candidates, func(i, j int) bool {
		if candidates[i].Score != candidates[j].Score {
			return candidates[i].Score > candidates[j].Score
		}
		if candidates[i].Kind != candidates[j].Kind {
			return candidates[i].Kind == "app"
		}
		return candidates[i].Name < candidates[j].Name
	})
	return candidates
}

func allProcessControlCandidates(devices []core.Device) []processControlCandidate {
	candidates := []processControlCandidate{}
	for _, device := range devices {
		meta := parseDeviceMeta(device.Meta)
		for _, app := range meta.Apps {
			if app.PID <= 1 || strings.TrimSpace(app.Name) == "" {
				continue
			}
			candidates = append(candidates, processControlCandidate{
				DeviceID:   device.ID,
				DeviceName: device.Name,
				Name:       app.Name,
				BundleID:   app.BundleID,
				PID:        app.PID,
				Kind:       "app",
			})
		}
		for _, process := range meta.Processes {
			if process.PID <= 1 || strings.TrimSpace(process.Name) == "" {
				continue
			}
			candidates = append(candidates, processControlCandidate{
				DeviceID:   device.ID,
				DeviceName: device.Name,
				Name:       process.Name,
				PID:        process.PID,
				Kind:       process.Kind,
				Command:    process.Command,
				Args:       process.Args,
			})
		}
	}
	return candidates
}

func otherAppProcessControlCandidates(devices []core.Device) []processControlCandidate {
	candidates := []processControlCandidate{}
	for _, candidate := range allProcessControlCandidates(devices) {
		if candidate.Kind != "app" || shouldSkipOtherAppCandidate(candidate) {
			continue
		}
		candidate.Score = 50
		candidates = append(candidates, candidate)
	}
	sort.SliceStable(candidates, func(i, j int) bool {
		if candidates[i].DeviceID != candidates[j].DeviceID {
			return candidates[i].DeviceID < candidates[j].DeviceID
		}
		return candidates[i].Name < candidates[j].Name
	})
	return candidates
}

func shouldSkipOtherAppCandidate(candidate processControlCandidate) bool {
	name := strings.ToLower(strings.TrimSpace(candidate.Name))
	bundleID := strings.ToLower(strings.TrimSpace(candidate.BundleID))
	return name == "" ||
		name == "lazytool" ||
		strings.Contains(bundleID, "lazytool") ||
		strings.Contains(name, "finder") ||
		strings.Contains(name, "dock") ||
		strings.Contains(name, "system settings") ||
		strings.Contains(name, "系统设置")
}

func processCandidateScore(candidate processControlCandidate, query string) int {
	name := strings.ToLower(candidate.Name)
	bundleID := strings.ToLower(candidate.BundleID)
	command := strings.ToLower(candidate.Command)
	args := strings.ToLower(candidate.Args)
	switch {
	case name == query:
		return 100
	case strings.Contains(name, query):
		return 90
	case strings.Contains(query, name) && name != "":
		return 80
	case bundleID == query:
		return 78
	case strings.Contains(bundleID, query):
		return 72
	case strings.Contains(command, query):
		return 55
	case strings.Contains(args, query):
		return 45
	default:
		return 0
	}
}

func summarizeProcessCandidates(candidates []processControlCandidate, limit int) string {
	parts := []string{}
	for index, candidate := range candidates {
		if index >= limit {
			break
		}
		parts = append(parts, fmt.Sprintf("%s(pid:%d, %s)", candidate.Name, candidate.PID, candidate.DeviceName))
	}
	return strings.Join(parts, "、")
}
