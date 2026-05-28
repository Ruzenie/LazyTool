package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/ruzenie/lazy-tool/internal/config"
	"github.com/ruzenie/lazy-tool/internal/core"
)

type AgentChatMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type AgentChatRequest struct {
	Message string             `json:"message"`
	History []AgentChatMessage `json:"history"`
}

type AgentConfigRequest struct {
	Provider string `json:"provider"`
	Model    string `json:"model"`
}

type AgentConfigResponse struct {
	Provider string `json:"provider"`
	Model    string `json:"model"`
	Ready    bool   `json:"ready"`
}

type AgentAction struct {
	Type    string            `json:"type"`
	Target  string            `json:"target,omitempty"`
	Payload map[string]string `json:"payload,omitempty"`
}

type AgentKnowledgeItem struct {
	Title   string `json:"title"`
	Content string `json:"content"`
}

type AgentChatResponse struct {
	Message   string               `json:"message"`
	Actions   []AgentAction        `json:"actions"`
	Knowledge []AgentKnowledgeItem `json:"knowledge"`
	Provider  string               `json:"provider,omitempty"`
}

func (s *Server) GetAgentConfig(w http.ResponseWriter, r *http.Request) {
	s.cfgMu.RLock()
	defer s.cfgMu.RUnlock()
	writeJSON(w, http.StatusOK, agentConfigResponse(s.cfg.Agent, s.cfg.Providers))
}

func (s *Server) UpdateAgentConfig(w http.ResponseWriter, r *http.Request) {
	var req AgentConfigRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid request", http.StatusBadRequest)
		return
	}

	req.Provider = strings.TrimSpace(req.Provider)
	req.Model = strings.TrimSpace(req.Model)

	s.cfgMu.Lock()
	defer s.cfgMu.Unlock()

	if req.Provider != "" {
		provider, ok := s.cfg.Providers[req.Provider]
		if !ok {
			http.Error(w, "agent provider not found", http.StatusBadRequest)
			return
		}
		if strings.TrimSpace(provider.APIKey) == "" {
			http.Error(w, "agent provider has no API key", http.StatusBadRequest)
			return
		}
		if req.Model == "" {
			http.Error(w, "agent model is required", http.StatusBadRequest)
			return
		}
	}

	s.cfg.Agent = config.AgentConfig{
		Provider: req.Provider,
		Model:    req.Model,
	}
	if err := config.Save(s.cfgPath, s.cfg); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	writeJSON(w, http.StatusOK, agentConfigResponse(s.cfg.Agent, s.cfg.Providers))
}

func (s *Server) AgentChat(w http.ResponseWriter, r *http.Request) {
	var req AgentChatRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid request", http.StatusBadRequest)
		return
	}
	req.Message = strings.TrimSpace(req.Message)
	if req.Message == "" {
		http.Error(w, "message is required", http.StatusBadRequest)
		return
	}

	knowledge := s.agentKnowledge()
	if response, ok := s.localProcessControlResponse(req.Message); ok {
		response.Knowledge = knowledge
		writeJSON(w, http.StatusOK, response)
		return
	}
	response, ok := s.llmAgentResponse(r.Context(), req, knowledge)
	if !ok {
		response = heuristicAgentResponse(req.Message)
	}
	response.Actions = ensureAgentIntentActions(req.Message, response.Actions)
	response.Knowledge = knowledge
	writeJSON(w, http.StatusOK, response)
}

func (s *Server) llmAgentResponse(ctx context.Context, req AgentChatRequest, knowledge []AgentKnowledgeItem) (AgentChatResponse, bool) {
	s.cfgMu.RLock()
	llmClient := s.llmClient
	providerName, _, model := configuredAgentProvider(s.cfg.Agent, s.cfg.Providers)
	s.cfgMu.RUnlock()
	if llmClient == nil || providerName == "" {
		return AgentChatResponse{}, false
	}

	system := `你是 LazyTool 的应用驱动 AI。你的任务是理解用户意图，并返回可以驱动整个应用的结构化动作。

必须只返回 JSON，不要 Markdown，不要解释 JSON 外的内容。格式：
{"message":"给用户看的简短回复","actions":[{"type":"navigate","target":"home|devices|rules|discussion|tasks|settings"},{"type":"open_settings","target":"general|api|backend|notifications|about"},{"type":"start_rule"},{"type":"start_discussion","payload":{"topic":"讨论主题","max_rounds":"3"}},{"type":"confirm_kill_process","payload":{"pid":"1234","name":"进程名","device_id":"local-mac","force":"false"}},{"type":"run_executor","payload":{"executor":"codex|claude-code|opencode|script","prompt":"要交给执行器的任务","workdir":""}},{"type":"automation_request","payload":{"capability":"macos.open_app|browser.open_url|dev.run_cli_task|lark.open_search|shortcut.run|macos.read_frontmost_context","target":"目标应用或工具","url":"https://example.com","prompt":"任务内容","query":"搜索关键词","shortcut":"快捷指令名称","device_id":"local-mac"}},{"type":"refresh","target":"devices|tasks"}]}

约束：
- 只能直接执行 LazyTool 内部页面和工作流；外部动作只能返回 automation_request 预览请求，等待用户确认。
- 不要编造已经执行的外部操作。
- 用户想控制外部应用、打开 URL、运行快捷指令、读取当前窗口上下文或驱动开发 CLI 时，用 automation_request。
- automation_request 只描述 capability 和参数，不要生成脚本，不要声称已经执行。
- automation_request 的 target 字段必须使用用户原文中的应用名称，不要自行推断或补充后缀。
- 外部应用动作必须等待 LazyTool 展示预览并由用户确认。
- 用户想配置模型/API 时，用 navigate settings + open_settings api。
- 用户想自动化或创建规则时，用 navigate rules + start_rule。
- 用户想看设备或状态时，用 navigate devices + refresh devices。
- 用户想看任务历史时，用 navigate tasks + refresh tasks。
- 用户想讨论方案，或明确说创建/新建/开始/发起讨论时，用 navigate discussion + start_discussion；start_discussion 必须在 payload.topic 填入从用户输入提炼出的讨论主题。
- 只有用户明确要求终止/杀死进程时，才可以返回 confirm_kill_process；必须使用已知 PID，并等待用户点击确认。
- 用户明确要求调用 Codex、Claude Code、OpenCode 或脚本执行时，用 run_executor；不要替用户编造执行结果。
- 如果只是闲聊或问题不明确，可以不返回 actions。`

	prompt := buildAgentPrompt(req, knowledge)
	text, err := llmClient.Chat(ctx, providerName, model, system, prompt, 700)
	if err != nil {
		return AgentChatResponse{}, false
	}
	response, err := parseAgentJSON(text)
	if err != nil || strings.TrimSpace(response.Message) == "" {
		return AgentChatResponse{}, false
	}
	response.Provider = providerName
	response.Actions = normalizeAgentActions(response.Actions)
	return response, true
}

func buildAgentPrompt(req AgentChatRequest, knowledge []AgentKnowledgeItem) string {
	var b strings.Builder
	b.WriteString("当前应用知识：\n")
	for _, item := range knowledge {
		b.WriteString("- ")
		b.WriteString(item.Title)
		b.WriteString(": ")
		b.WriteString(item.Content)
		b.WriteString("\n")
	}
	if len(req.History) > 0 {
		b.WriteString("\n最近对话：\n")
		start := len(req.History) - 8
		if start < 0 {
			start = 0
		}
		for _, item := range req.History[start:] {
			b.WriteString(item.Role)
			b.WriteString(": ")
			b.WriteString(item.Content)
			b.WriteString("\n")
		}
	}
	b.WriteString("\n用户当前输入：")
	b.WriteString(req.Message)
	return b.String()
}

func parseAgentJSON(text string) (AgentChatResponse, error) {
	text = strings.TrimSpace(text)
	start := strings.Index(text, "{")
	end := strings.LastIndex(text, "}")
	if start >= 0 && end > start {
		text = text[start : end+1]
	}
	var response AgentChatResponse
	if err := json.Unmarshal([]byte(text), &response); err != nil {
		return AgentChatResponse{}, err
	}
	return response, nil
}

func firstConfiguredProvider(providers map[string]config.Provider) (string, config.Provider) {
	names := make([]string, 0, len(providers))
	for name, provider := range providers {
		if strings.TrimSpace(provider.APIKey) != "" {
			names = append(names, name)
		}
	}
	sort.Strings(names)
	if len(names) == 0 {
		return "", config.Provider{}
	}
	return names[0], providers[names[0]]
}

func configuredAgentProvider(agent config.AgentConfig, providers map[string]config.Provider) (string, config.Provider, string) {
	providerName := strings.TrimSpace(agent.Provider)
	if providerName == "" {
		return "", config.Provider{}, ""
	}
	provider, ok := providers[providerName]
	if !ok || strings.TrimSpace(provider.APIKey) == "" {
		return "", config.Provider{}, ""
	}
	model := strings.TrimSpace(agent.Model)
	if model == "" {
		return "", config.Provider{}, ""
	}
	return providerName, provider, model
}

func agentConfigResponse(agent config.AgentConfig, providers map[string]config.Provider) AgentConfigResponse {
	providerName, _, model := configuredAgentProvider(agent, providers)
	return AgentConfigResponse{
		Provider: strings.TrimSpace(agent.Provider),
		Model:    strings.TrimSpace(agent.Model),
		Ready:    providerName != "" && model != "",
	}
}

func normalizeAgentActions(actions []AgentAction) []AgentAction {
	cleaned := make([]AgentAction, 0, len(actions))
	for _, action := range actions {
		action.Type = strings.ToLower(strings.TrimSpace(action.Type))
		action.Target = strings.ToLower(strings.TrimSpace(action.Target))
		if action.Payload == nil {
			action.Payload = map[string]string{}
		}
		switch action.Type {
		case "navigate", "open_settings", "start_rule", "start_discussion", "confirm_kill_process", "kill_process", "run_executor", "refresh", "automation_request":
			if action.Type == "kill_process" {
				action.Type = "confirm_kill_process"
			}
			cleaned = append(cleaned, action)
		}
	}
	return cleaned
}

func ensureAgentIntentActions(message string, actions []AgentAction) []AgentAction {
	actions = normalizeAgentActions(actions)
	lower := strings.ToLower(message)
	wantsDiscussion := containsAny(lower, "讨论", "共识", "评审", "头脑风暴") ||
		(containsAny(lower, "方案") && containsAny(lower, "创建", "新建", "开始", "发起", "讨论"))
	wantsCreateDiscussion := wantsDiscussion && containsAny(lower, "创建", "新建", "开始", "发起", "建一个", "开一个", "讨论一下", "讨论下")
	hasStartDiscussion := hasAction(actions, "start_discussion", "")
	if wantsCreateDiscussion && !hasAction(actions, "navigate", "discussion") {
		actions = append([]AgentAction{{Type: "navigate", Target: "discussion", Payload: map[string]string{}}}, actions...)
	}
	if wantsCreateDiscussion && !hasStartDiscussion {
		actions = append(actions, AgentAction{Type: "start_discussion", Payload: map[string]string{}})
		hasStartDiscussion = true
	}
	if !hasStartDiscussion {
		return actions
	}
	for index := range actions {
		if actions[index].Type != "start_discussion" {
			continue
		}
		if actions[index].Payload == nil {
			actions[index].Payload = map[string]string{}
		}
		if strings.TrimSpace(actions[index].Payload["topic"]) == "" {
			actions[index].Payload["topic"] = inferDiscussionTopic(message)
		}
		if strings.TrimSpace(actions[index].Payload["max_rounds"]) == "" {
			actions[index].Payload["max_rounds"] = inferDiscussionMaxRounds(message)
		}
	}
	return normalizeAgentActions(actions)
}

func hasAction(actions []AgentAction, actionType string, target string) bool {
	for _, action := range actions {
		if action.Type != actionType {
			continue
		}
		if target == "" || action.Target == target {
			return true
		}
	}
	return false
}

func inferDiscussionTopic(message string) string {
	topic := strings.TrimSpace(message)
	replacers := []string{
		"帮我", "请", "麻烦", "创建一个讨论", "新建一个讨论", "发起一个讨论", "开始一个讨论",
		"创建讨论", "新建讨论", "发起讨论", "开始讨论", "开一个讨论", "建一个讨论",
		"讨论一下", "讨论下", "讨论",
	}
	for _, old := range replacers {
		topic = strings.ReplaceAll(topic, old, "")
	}
	topic = strings.Trim(topic, " ：:，,。.!！?？\n\t")
	if topic == "" {
		return "新讨论"
	}
	if len([]rune(topic)) > 80 {
		runes := []rune(topic)
		return string(runes[:80])
	}
	return topic
}

func inferDiscussionMaxRounds(message string) string {
	for _, field := range strings.FieldsFunc(message, func(r rune) bool {
		return r < '0' || r > '9'
	}) {
		rounds, err := strconv.Atoi(field)
		if err != nil {
			continue
		}
		if rounds < 2 {
			return "2"
		}
		if rounds > 8 {
			return "8"
		}
		return strconv.Itoa(rounds)
	}
	return "3"
}

func (s *Server) agentKnowledge() []AgentKnowledgeItem {
	items := []AgentKnowledgeItem{
		{Title: "导航页面", Content: "首页、设备监控、规则管理、讨论室、任务历史、设置。"},
		{Title: "设置分类", Content: "通用设置、API 设置、后端服务、通知设置、关于。"},
		{Title: "应用控制动作", Content: "可跳转页面、打开设置分类、刷新设备/任务、进入规则创建、进入新建讨论、按 PID 终止进程、派发任务给 codex/claude-code/opencode/script。"},
		{Title: "讨论室工作流", Content: "讨论室可新建讨论，为多个 AI 分配名称、职责、provider、model 和 system prompt，运行后展示多轮观点、共识分数和执行方案。"},
		{Title: "文档知识系统", Content: "当前版本使用应用状态和内置功能说明作为检索上下文；后续可接入文件索引、向量库和权限系统。"},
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
		var meta struct {
			Apps []struct {
				Name    string
				PID     int
				IsFront bool
			}
			Processes []struct {
				Name    string
				PID     int
				IsAgent bool
			}
		}
		_ = json.Unmarshal([]byte(device.Meta), &meta)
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

func (s *Server) localProcessControlResponse(message string) (AgentChatResponse, bool) {
	lower := strings.ToLower(strings.TrimSpace(message))
	if !containsAny(lower, "关闭", "关掉", "退出", "杀死", "终止", "结束进程", "强杀", "close", "quit", "kill") {
		return AgentChatResponse{}, false
	}

	devices, err := s.store.ListDevices()
	if err != nil || len(devices) == 0 {
		return AgentChatResponse{}, false
	}

	force := "false"
	if containsAny(lower, "强制", "强杀", "force", "kill -9") {
		force = "true"
	}

	if pid := extractPID(lower); pid > 0 {
		if candidate, ok := findCandidateByPID(devices, pid); ok {
			return confirmKillResponse(candidate, force), true
		}
		return AgentChatResponse{
			Message: fmt.Sprintf("当前设备列表中没有找到 PID %d。你可以先刷新设备监控后再试。", pid),
			Actions: []AgentAction{
				{Type: "navigate", Target: "devices", Payload: map[string]string{}},
				{Type: "refresh", Target: "devices", Payload: map[string]string{}},
			},
		}, true
	}

	query := processControlQuery(message)
	if query == "" {
		return AgentChatResponse{}, false
	}
	candidates := findProcessControlCandidates(devices, query)
	if len(candidates) == 0 {
		return AgentChatResponse{
			Message: fmt.Sprintf("当前设备列表中未找到名称包含“%s”的进程或应用。你可以提供进程名或 PID，我来帮你终止。", query),
			Actions: []AgentAction{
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
		return AgentChatResponse{
			Message: fmt.Sprintf("我在多个设备上都找到了“%s”。请指定设备名或直接给 PID：%s。", query, summarizeProcessCandidates(candidates, 6)),
			Actions: []AgentAction{{Type: "navigate", Target: "devices", Payload: map[string]string{}}},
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
		return AgentChatResponse{
			Message: fmt.Sprintf("我找到了多个匹配“%s”的进程，请指定要关闭哪一个：%s。", query, summarizeProcessCandidates(top, 6)),
			Actions: []AgentAction{{Type: "navigate", Target: "devices", Payload: map[string]string{}}},
		}, true
	}

	return confirmKillResponse(candidates[0], force), true
}

func confirmKillResponse(candidate processControlCandidate, force string) AgentChatResponse {
	return AgentChatResponse{
		Message: fmt.Sprintf("找到 %s（PID %d，设备 %s）。确认要关闭吗？", candidate.Name, candidate.PID, candidate.DeviceName),
		Actions: []AgentAction{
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
	replacements := []string{"关闭", "关掉", "退出", "杀死", "终止", "结束进程", "强制", "强杀", "close", "quit", "kill", "帮我", "请", "一下"}
	query := strings.TrimSpace(message)
	for _, item := range replacements {
		query = strings.ReplaceAll(query, item, " ")
		query = strings.ReplaceAll(query, strings.ToUpper(item), " ")
	}
	query = strings.Trim(query, " \t\r\n，。,.!?！？“”\"'")
	return strings.Join(strings.Fields(query), " ")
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
		var meta struct {
			Apps []struct {
				BundleID string
				Name     string
				PID      int
			}
			Processes []struct {
				Name    string
				Command string
				Args    string
				PID     int
				Kind    string
			}
		}
		_ = json.Unmarshal([]byte(device.Meta), &meta)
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

func heuristicAgentResponse(message string) AgentChatResponse {
	lower := strings.ToLower(message)
	urlValue := firstURL(message)
	actions := []AgentAction{}
	addNavigate := func(target string) {
		actions = append(actions, AgentAction{Type: "navigate", Target: target, Payload: map[string]string{}})
	}
	addSettings := func(category string) {
		addNavigate("settings")
		actions = append(actions, AgentAction{Type: "open_settings", Target: category, Payload: map[string]string{}})
	}

	switch {
	case containsAny(lower, "打开") && urlValue != "":
		actions = append(actions, AgentAction{
			Type: "automation_request",
			Payload: map[string]string{
				"capability": "browser.open_url",
				"url":        urlValue,
				"device_id":  "local-mac",
			},
		})
	case containsAny(lower, "打开飞书", "切到飞书"):
		actions = append(actions, AgentAction{
			Type: "automation_request",
			Payload: map[string]string{
				"capability": "macos.open_app",
				"target":     "飞书",
				"device_id":  "local-mac",
			},
		})
	case containsAny(lower, "api", "模型", "provider", "供应商", "key", "密钥"):
		addSettings("api")
	case containsAny(lower, "通知", "铃铛", "消息"):
		addSettings("notifications")
	case containsAny(lower, "后端", "服务", "端口", "日志"):
		addSettings("backend")
	case containsAny(lower, "kill", "杀死", "终止", "结束进程", "强杀"):
		if pid := extractPID(lower); pid > 0 {
			force := "false"
			if containsAny(lower, "强制", "强杀", "force", "kill -9") {
				force = "true"
			}
			actions = append(actions, AgentAction{Type: "confirm_kill_process", Payload: map[string]string{"pid": strconv.Itoa(pid), "force": force}})
		} else {
			addNavigate("devices")
		}
	case containsAny(lower, "codex", "claude code", "opencode"):
		executor := "codex"
		if strings.Contains(lower, "opencode") {
			executor = "opencode"
		} else if strings.Contains(lower, "claude") {
			executor = "claude-code"
		}
		actions = append(actions, AgentAction{
			Type: "run_executor",
			Payload: map[string]string{
				"executor": executor,
				"prompt":   message,
				"workdir":  "",
			},
		})
		addNavigate("tasks")
	case containsAny(lower, "设置", "配置"):
		addNavigate("settings")
	case containsAny(lower, "设备", "电脑", "状态", "监控"):
		addNavigate("devices")
		actions = append(actions, AgentAction{Type: "refresh", Target: "devices", Payload: map[string]string{}})
	case containsAny(lower, "任务", "历史", "执行记录"):
		addNavigate("tasks")
		actions = append(actions, AgentAction{Type: "refresh", Target: "tasks", Payload: map[string]string{}})
	case containsAny(lower, "讨论", "方案", "共识"):
		addNavigate("discussion")
		actions = append(actions, AgentAction{Type: "start_discussion", Payload: map[string]string{
			"topic":      inferDiscussionTopic(message),
			"max_rounds": inferDiscussionMaxRounds(message),
		}})
	case containsAny(lower, "规则", "自动化", "懒人", "帮我做", "创建"):
		addNavigate("rules")
		actions = append(actions, AgentAction{Type: "start_rule", Payload: map[string]string{}})
	default:
		addNavigate("home")
	}

	return AgentChatResponse{
		Message: "我已经理解你的意图，会先在应用内完成可控操作；需要外部执行时会进入规则创建或任务流程。",
		Actions: normalizeAgentActions(actions),
	}
}

func containsAny(value string, needles ...string) bool {
	for _, needle := range needles {
		if strings.Contains(value, strings.ToLower(needle)) {
			return true
		}
	}
	return false
}

var firstURLPattern = regexp.MustCompile(`https?://[^\s]*`)

func firstURL(value string) string {
	for _, candidate := range firstURLPattern.FindAllString(value, -1) {
		cleaned := strings.TrimRight(candidate, "，。,.!?！？\"'”’)]}>")
		parsed, err := url.Parse(cleaned)
		if err != nil {
			continue
		}
		scheme := strings.ToLower(parsed.Scheme)
		if (scheme == "http" || scheme == "https") && parsed.Host != "" {
			return cleaned
		}
	}
	return ""
}

func extractPID(value string) int {
	cleaned := strings.Map(func(r rune) rune {
		if r >= '0' && r <= '9' {
			return r
		}
		return ' '
	}, value)
	for _, field := range strings.Fields(cleaned) {
		pid, err := strconv.Atoi(field)
		if err == nil && pid > 1 {
			return pid
		}
	}
	return 0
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
