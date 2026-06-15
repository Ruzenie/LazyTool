package api

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"math"
	"sort"
	"strings"

	"github.com/ruzenie/lazy-tool/internal/agentapi"
	"github.com/ruzenie/lazy-tool/internal/automation"
	"github.com/ruzenie/lazy-tool/internal/config"
	"github.com/ruzenie/lazy-tool/internal/discussion"
)

type searchQueryExpansion struct {
	Queries []string `json:"queries"`
}

func (s *Server) deepSearchEnabled() bool {
	if s == nil || s.cfg == nil {
		return false
	}
	s.cfgMu.RLock()
	defer s.cfgMu.RUnlock()
	return s.cfg != nil && s.cfg.Search.DeepSearchEnabled
}

// aiQueryExpansionEnabled reports whether the AI query-understanding step
// should run. It is no longer gated behind deep search: as long as an agent
// provider is configured, query understanding is on by default so that
// cross-language/semantic queries (e.g. "搜索模块" -> "search") can resolve.
// When no provider is available the search pipeline falls back to literal +
// n-gram matching automatically.
func (s *Server) aiQueryExpansionEnabled() bool {
	if s == nil || s.cfg == nil {
		return false
	}
	s.cfgMu.RLock()
	defer s.cfgMu.RUnlock()
	if s.cfg == nil || s.llmClient == nil {
		return false
	}
	providerName, _, model := configuredAgentProvider(s.cfg.Agent, s.cfg.Providers)
	return providerName != "" && model != ""
}

func (s *Server) aiRerankEnabled() bool {
	if s == nil || s.cfg == nil {
		return false
	}
	s.cfgMu.RLock()
	defer s.cfgMu.RUnlock()
	return s.cfg != nil && s.cfg.Search.DeepSearchEnabled && s.cfg.Search.RerankEnabled
}

func (s *Server) llmSearchQueryExpansion(ctx context.Context, query string) []string {
	query = strings.TrimSpace(query)
	if query == "" {
		return nil
	}
	s.cfgMu.RLock()
	llmClient := s.llmClient
	providerName, _, model := configuredAgentProvider(s.cfg.Agent, s.cfg.Providers)
	s.cfgMu.RUnlock()
	if llmClient == nil || providerName == "" {
		return nil
	}

	system := `你是 LazyTool 本地搜索引擎的查询理解器。只返回 JSON，不要 Markdown，不要解释。
格式：{"queries":["检索词1","检索词2","检索词3"]}
任务：把用户的自然语言问题改写成适合本地代码、文件路径、模块名、配置名和文档内容检索的短查询。
要求：
- 保留用户原始实体。
- 为中文产品词补充常见英文工程命名。
- 为“模块/功能/页面/设置/服务”等说法补充可能的目录、文件、类型或 API 名。
- 不要回答问题，只生成最多 5 条检索式。
- 每条检索式 2 到 8 个词，避免长句。`
	prompt := "用户查询：" + query
	text, err := llmClient.Chat(ctx, providerName, model, system, prompt, 220)
	if err != nil {
		return nil
	}
	var expansion searchQueryExpansion
	if err := json.Unmarshal([]byte(extractJSONObject(text)), &expansion); err != nil {
		return nil
	}
	return expansion.Queries
}

func (s *Server) llmAgentResponse(ctx context.Context, req agentapi.ChatRequest, knowledge []agentapi.KnowledgeItem) (agentapi.ChatResponse, bool) {
	s.cfgMu.RLock()
	llmClient := s.llmClient
	var providerName, model string
	if s.cfg != nil {
		providerName, _, model = configuredAgentProvider(s.cfg.Agent, s.cfg.Providers)
	}
	s.cfgMu.RUnlock()
	if llmClient == nil || providerName == "" {
		return agentapi.ChatResponse{}, false
	}

	system := `你是 LazyTool 的应用驱动 AI。你的任务是理解用户意图，并返回可以驱动整个应用的结构化动作。

必须只返回 JSON，不要 Markdown，不要解释 JSON 外的内容。格式：
{"message":"给用户看的简短回复","actions":[{"type":"navigate","target":"home|devices|workflows|discussion|agents|tasks|settings"},{"type":"open_settings","target":"general|api|agent-library|backend|notifications|about"},{"type":"start_discussion","payload":{"topic":"讨论主题","max_rounds":"3"}},{"type":"confirm_kill_process","payload":{"pid":"1234","name":"进程名","device_id":"local-mac","force":"false"}},{"type":"run_executor","payload":{"executor":"codex|claude-code|opencode","prompt":"要交给执行器的任务","workdir":""}},{"type":"automation_request","payload":{"capability":"macos.open_app|browser.open_url|dev.run_cli_task|lark.open_search|shortcut.run|macos.read_frontmost_context","target":"目标应用或工具","url":"https://example.com","prompt":"任务内容","query":"搜索关键词","shortcut":"快捷指令名称","device_id":"local-mac"}},{"type":"refresh","target":"devices|agents|tasks"}]}

约束：
- 只能直接执行 LazyTool 内部页面和工作流；外部动作只能返回 automation_request 预览请求，等待用户确认。
- 不要编造已经执行的外部操作。
- 用户想控制外部应用、打开 URL、运行快捷指令、读取当前窗口上下文或驱动开发 CLI 时，用 automation_request。
- automation_request 只描述 capability 和参数，不要生成脚本，不要声称已经执行。
- automation_request 的 target 字段必须使用用户原文中的应用名称，不要自行推断或补充后缀。
- 外部应用动作必须等待 LazyTool 展示预览并由用户确认。
- 普通“找一下/找下/搜索/查找 文件或资料”是 LazyTool 本地搜索，不要臆测成飞书、浏览器或其他外部应用动作。
- 只有用户明确说“飞书/Lark/多维表/云文档/妙记”时，才可以返回 capability=lark.open_search。
- 用户想配置模型/API 时，用 navigate settings + open_settings api；用户想管理、启停或自定义 Agent 时，用 navigate settings + open_settings agent-library。
- 用户想查看或手动配置工作流时，用 navigate workflows。用户明确要求生成、创建或编排工作流时，应走 v2 工作流草稿链路，不要在 v1 JSON 中伪造草稿。
- 用户想看设备或状态时，用 navigate devices + refresh devices。
- 用户想看任务历史时，用 navigate tasks + refresh tasks。
- 用户想讨论方案，或明确说创建/新建/开始/发起讨论时，用 navigate discussion + start_discussion；start_discussion 必须在 payload.topic 填入从用户输入提炼出的讨论主题。
- 只有用户明确要求终止/杀死进程时，才可以返回 confirm_kill_process；必须使用已知 PID，并等待用户点击确认。
- 用户明确要求调用 Codex、Claude Code 或 OpenCode 时，用 run_executor，这会启动 LazyTool 托管会话；不要替用户编造执行结果。
- 如果只是闲聊或问题不明确，可以不返回 actions。`

	prompt := buildAgentPrompt(req, knowledge)
	text, err := llmClient.Chat(ctx, providerName, model, system, prompt, 700)
	if err != nil {
		return agentapi.ChatResponse{}, false
	}
	response, err := parseAgentJSON(text)
	if err != nil || strings.TrimSpace(response.Message) == "" {
		return agentapi.ChatResponse{}, false
	}
	response.Provider = providerName
	response.Actions = filterAgentActionsForMessage(req.Message, response.Actions)
	return response, true
}

func (s *Server) llmAgentQAResponse(ctx context.Context, req agentapi.ChatRequest, knowledge []agentapi.KnowledgeItem) (agentapi.ChatResponse, bool) {
	s.cfgMu.RLock()
	llmClient := s.llmClient
	var providerName, model string
	if s.cfg != nil {
		providerName, _, model = configuredAgentProvider(s.cfg.Agent, s.cfg.Providers)
	}
	s.cfgMu.RUnlock()
	if llmClient == nil || providerName == "" || model == "" {
		return agentapi.ChatResponse{}, false
	}

	useAppContext := qaNeedsAppContext(req)
	system := qaSystemPrompt(useAppContext)

	var text string
	var err error
	prompt := buildAgentQAPrompt(req, knowledge, useAppContext)
	if len(req.Images) > 0 && llmClient.IsMultimodal(providerName) {
		images, parseErr := parseAgentImages(req.Images)
		if parseErr != nil {
			prompt = prompt + "\n\n" + imageUnavailableContext(len(req.Images), "无法解析图片数据")
		} else {
			text, err = llmClient.ChatWithImages(ctx, providerName, model, system, prompt, 900, images)
		}
	}
	if len(req.Images) > 0 && (text == "" || err != nil) {
		// For non-multimodal providers, build a textual understanding layer from
		// local Vision analysis (OCR, tags, scenes, rectangles, barcodes, faces).
		imageContext := s.buildImageContext(ctx, req.Images)
		if imageContext != "" {
			prompt = injectImageUnderstanding(prompt, imageContext)
		} else {
			prompt = prompt + "\n\n[用户上传了图片，但当前模型无法识别图片中的内容。请根据已有文字信息回答，或建议用户上传文字描述。]"
		}
		text, err = llmClient.Chat(ctx, providerName, model, system, prompt, 900)
	}
	if text == "" && err == nil {
		text, err = llmClient.Chat(ctx, providerName, model, system, prompt, 900)
	}
	if err != nil {
		return agentapi.ChatResponse{}, false
	}
	text = strings.TrimSpace(text)
	if text == "" {
		return agentapi.ChatResponse{}, false
	}
	if response, err := parseAgentJSON(text); err == nil && strings.TrimSpace(response.Message) != "" {
		text = strings.TrimSpace(response.Message)
	}
	return agentapi.ChatResponse{
		Message:  text,
		Actions:  []agentapi.Action{},
		Provider: providerName,
	}, true
}

func qaSystemPrompt(useAppContext bool) string {
	if useAppContext {
		return `你是 LazyTool 的普通问答助手。直接回答用户当前问题。

约束：
- 只输出自然语言答案，不要返回 JSON 或结构化动作。
- 可以使用简洁 Markdown；需要代码时使用 fenced code block。
- 可以结合提供的应用知识解释 LazyTool 的能力、页面、规则、任务、搜索、讨论或自动化流程。
- 不要声称已经创建、打开、发起或执行任何 LazyTool 页面和工作流；涉及执行时只说明用户可以怎么做。`
	}
	return `你是通用问答助手。直接回答用户当前问题。

约束：
- 只输出自然语言答案，不要返回 JSON 或结构化动作。
- 可以使用简洁 Markdown；需要代码时使用 fenced code block。
- 不要把普通概念题、架构题、写作题或闲聊自动套进某个具体产品、应用、本机工具、规则、任务或工作流。
- 历史回答如果曾把普通问题套进产品语境，除非用户当前输入明确要求，否则忽略这种套用。
- 用户问概念、架构、落地方法、写作或闲聊时，按问题本身给出简洁可执行的解释。
- 如果对话上下文中提供了【系统图片分析】，请把它当作你“看到”的图片内容来回答用户问题，不要质疑它的来源。`
}

func injectImageUnderstanding(prompt, imageSummary string) string {
	marker := "\n用户当前输入："
	if idx := strings.LastIndex(prompt, marker); idx != -1 {
		return prompt[:idx] + "\n\n【系统图片分析】\n" + imageSummary + prompt[idx:]
	}
	return prompt + "\n\n【系统图片分析】\n" + imageSummary
}

func buildAgentQAPrompt(req agentapi.ChatRequest, knowledge []agentapi.KnowledgeItem, includeAppContext bool) string {
	if includeAppContext {
		return buildAgentPrompt(req, knowledge)
	}
	var b strings.Builder
	if len(req.History) > 0 {
		b.WriteString("最近对话（仅用于理解代词和追问，不要继承未被当前输入明确要求的产品或本机语境）：\n")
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

func qaNeedsAppContext(req agentapi.ChatRequest) bool {
	if hasExplicitAppContext(req.Message) {
		return true
	}
	message := strings.TrimSpace(req.Message)
	if message == "" || !isShortAgentFollowup(message) {
		return false
	}
	for i := len(req.History) - 1; i >= 0 && i >= len(req.History)-4; i-- {
		if hasExplicitAppContext(req.History[i].Content) {
			return true
		}
	}
	return false
}

func hasExplicitAppContext(value string) bool {
	lower := strings.ToLower(strings.TrimSpace(value))
	compact := compactSemanticText(value)
	if lower == "" {
		return false
	}
	return containsAny(lower,
		"lazytool", "lazy tool", "偷懒工具",
		"这个软件", "这个应用", "这个 app", "这个app",
		"本软件", "本应用", "本 app", "本app",
		"应用内", "app 内", "app内",
	) || containsAny(compact,
		"你这个工具", "这个工具怎么用", "这款工具", "这款软件", "这个产品",
	)
}

func buildAgentPrompt(req agentapi.ChatRequest, knowledge []agentapi.KnowledgeItem) string {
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

func parseAgentJSON(text string) (agentapi.ChatResponse, error) {
	text = extractJSONObject(text)
	var response agentapi.ChatResponse
	if err := json.Unmarshal([]byte(text), &response); err != nil {
		return agentapi.ChatResponse{}, err
	}
	return response, nil
}

func extractJSONObject(text string) string {
	text = strings.TrimSpace(text)
	start := strings.Index(text, "{")
	end := strings.LastIndex(text, "}")
	if start >= 0 && end > start {
		return text[start : end+1]
	}
	return text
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
	if !isAgentProviderAllowed(provider) {
		return "", config.Provider{}, ""
	}
	model := strings.TrimSpace(agent.Model)
	if model == "" {
		return "", config.Provider{}, ""
	}
	return providerName, provider, model
}

// isAgentProviderAllowed reports whether a provider may be used as the Agent
// chat provider. Text providers are always allowed; explicitly multimodal
// providers are also allowed because they can handle plain-text turns and
// support image inputs.
func isAgentProviderAllowed(p config.Provider) bool {
	return config.NormalizeProviderKind(p.Kind) == "text" || p.Multimodal
}

func agentConfigResponse(agent config.AgentConfig, providers map[string]config.Provider) AgentConfigResponse {
	providerName, _, model := configuredAgentProvider(agent, providers)
	return AgentConfigResponse{
		Provider: strings.TrimSpace(agent.Provider),
		Model:    strings.TrimSpace(agent.Model),
		Ready:    providerName != "" && model != "",
	}
}

func parseAgentImages(dataURLs []string) ([]discussion.ImageContent, error) {
	var images []discussion.ImageContent
	for _, dataURL := range dataURLs {
		if !strings.HasPrefix(dataURL, "data:") {
			return nil, fmt.Errorf("invalid image data URL")
		}
		comma := strings.Index(dataURL, ",")
		if comma == -1 {
			return nil, fmt.Errorf("invalid image data URL")
		}
		header := dataURL[:comma]
		data := dataURL[comma+1:]
		mime := "image/png"
		if idx := strings.Index(header, ";"); idx != -1 {
			mime = strings.TrimPrefix(header[:idx], "data:")
		} else {
			mime = strings.TrimPrefix(header, "data:")
		}
		decoded, err := base64.StdEncoding.DecodeString(data)
		if err != nil {
			return nil, fmt.Errorf("invalid image base64: %w", err)
		}
		images = append(images, discussion.ImageContent{MIMEType: mime, Data: decoded})
	}
	return images, nil
}

func (s *Server) ocrImagesForAgent(ctx context.Context, dataURLs []string) (string, error) {
	if s == nil || s.screenCaptureAdapter == nil {
		return "", fmt.Errorf("screen capture adapter is not configured")
	}
	var parts []string
	for index, dataURL := range dataURLs {
		if !strings.HasPrefix(dataURL, "data:") {
			continue
		}
		comma := strings.Index(dataURL, ",")
		if comma == -1 {
			continue
		}
		data := dataURL[comma+1:]
		decoded, err := base64.StdEncoding.DecodeString(data)
		if err != nil {
			continue
		}
		text, err := s.screenCaptureAdapter.RecognizeImage(ctx, decoded, []string{"zh-Hans", "en-US"})
		if err != nil {
			continue
		}
		if strings.TrimSpace(text) == "" {
			parts = append(parts, fmt.Sprintf("[图片%d（未识别到文字）]", index+1))
		} else {
			parts = append(parts, fmt.Sprintf("[图片%d识别内容]\n%s", index+1, text))
		}
	}
	if len(parts) == 0 {
		return "", nil
	}
	return strings.Join(parts, "\n\n"), nil
}

// buildImageContext runs local Vision analysis over the attached images and
// returns a structured, text-only context that non-multimodal providers can
// read directly. It includes OCR text with layout, tags, scenes, detected
// rectangles, barcodes and faces.
func (s *Server) buildImageContext(ctx context.Context, dataURLs []string) string {
	if s == nil || s.screenCaptureAdapter == nil || len(dataURLs) == 0 {
		return ""
	}
	images, err := parseAgentImages(dataURLs)
	if err != nil {
		return ""
	}
	var parts []string
	for i, img := range images {
		understanding, uErr := s.screenCaptureAdapter.UnderstandImage(ctx, img.Data, []string{"zh-Hans", "en-US"})
		if uErr != nil {
			continue
		}
		part := formatImageUnderstanding(understanding, i)
		if part != "" {
			parts = append(parts, part)
		}
	}
	if len(parts) == 0 {
		return ""
	}
	return strings.Join(parts, "\n\n")
}

func formatImageUnderstanding(u automation.ImageUnderstanding, index int) string {
	var b strings.Builder
	b.WriteString(fmt.Sprintf("[图片%d]", index+1))
	if len(u.Tags) > 0 {
		b.WriteString("\n标签：")
		b.WriteString(strings.Join(u.Tags, ", "))
	}
	if len(u.Scenes) > 0 {
		b.WriteString("\n场景：")
		b.WriteString(strings.Join(u.Scenes, ", "))
	}
	if u.Rectangles > 0 {
		b.WriteString(fmt.Sprintf("\n检测到 %d 个矩形区域（可能是窗口、卡片或表格）", u.Rectangles))
	}
	if u.Faces > 0 {
		b.WriteString(fmt.Sprintf("\n检测到 %d 张人脸", u.Faces))
	}
	if len(u.Barcodes) > 0 {
		b.WriteString("\n条码/二维码：")
		b.WriteString(strings.Join(u.Barcodes, ", "))
	}
	if len(u.OCRBlocks) > 0 {
		b.WriteString("\n结构化文字：\n")
		b.WriteString(analyzeOCRLayout(u.OCRBlocks))
	} else if u.Text != "" {
		b.WriteString("\n文字：")
		b.WriteString(u.Text)
	}
	if b.String() == fmt.Sprintf("[图片%d]", index+1) {
		return ""
	}
	return b.String()
}

// analyzeOCRLayout groups OCR blocks into rows, detects simple tables,
// multi-column layouts, and heading levels, then returns a Markdown-ish
// representation that non-multimodal models can read more accurately.
func analyzeOCRLayout(blocks []automation.OCRBlock) string {
	if len(blocks) == 0 {
		return ""
	}
	rows := groupOCRBlocksIntoRows(blocks)
	// Tables have priority over multi-column documents.
	if isOCRTable(rows) {
		return formatOCRTable(rows)
	}
	columns := detectColumns(blocks)
	if len(columns) >= 2 {
		return formatColumns(columns)
	}
	return formatOCRParagraphsWithHeadings(rows)
}

func detectColumns(blocks []automation.OCRBlock) [][]automation.OCRBlock {
	if len(blocks) < 4 {
		return [][]automation.OCRBlock{blocks}
	}
	sorted := make([]automation.OCRBlock, len(blocks))
	copy(sorted, blocks)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i].X < sorted[j].X })

	var splitIndices []int
	for i := 1; i < len(sorted); i++ {
		gap := sorted[i].X - sorted[i-1].X
		if gap > 0.18 { // 18% of image width
			splitIndices = append(splitIndices, i)
		}
	}
	if len(splitIndices) == 0 {
		return [][]automation.OCRBlock{blocks}
	}

	var columns [][]automation.OCRBlock
	start := 0
	for _, idx := range splitIndices {
		columns = append(columns, sorted[start:idx])
		start = idx
	}
	columns = append(columns, sorted[start:])

	var valid [][]automation.OCRBlock
	for _, col := range columns {
		if len(col) >= 2 {
			valid = append(valid, col)
		}
	}
	if len(valid) < 2 {
		return [][]automation.OCRBlock{blocks}
	}
	return valid
}

func formatColumns(columns [][]automation.OCRBlock) string {
	var b strings.Builder
	b.WriteString("[多栏文档]\n")
	for i, col := range columns {
		b.WriteString(fmt.Sprintf("--- 第%d栏 ---\n", i+1))
		// Sort top-to-bottom within the column.
		sort.Slice(col, func(a, b int) bool { return col[a].Y > col[b].Y })
		rows := groupOCRBlocksIntoRows(col)
		b.WriteString(formatOCRParagraphsWithHeadings(rows))
		if i < len(columns)-1 {
			b.WriteString("\n")
		}
	}
	return b.String()
}

func groupOCRBlocksIntoRows(blocks []automation.OCRBlock) [][]automation.OCRBlock {
	var rows [][]automation.OCRBlock
	current := []automation.OCRBlock{blocks[0]}
	for i := 1; i < len(blocks); i++ {
		prev := current[0]
		curr := blocks[i]
		threshold := math.Max(prev.Height, curr.Height) * 0.8
		if math.Abs(curr.Y-prev.Y) <= threshold {
			current = append(current, curr)
		} else {
			rows = append(rows, current)
			current = []automation.OCRBlock{curr}
		}
	}
	if len(current) > 0 {
		rows = append(rows, current)
	}
	for i := range rows {
		sort.Slice(rows[i], func(a, b int) bool { return rows[i][a].X < rows[i][b].X })
	}
	return rows
}

func isOCRTable(rows [][]automation.OCRBlock) bool {
	if len(rows) < 2 {
		return false
	}
	counts := make(map[int]int)
	for _, row := range rows {
		counts[len(row)]++
	}
	maxCount := 0
	maxCols := 0
	for cols, count := range counts {
		if count > maxCount && cols >= 2 {
			maxCount = count
			maxCols = cols
		}
	}
	return maxCols >= 2 && maxCount >= 2 && maxCount*2 >= len(rows)
}

func formatOCRTable(rows [][]automation.OCRBlock) string {
	var b strings.Builder
	b.WriteString("[表格内容]\n")
	for i, row := range rows {
		cells := make([]string, len(row))
		for j, block := range row {
			cells[j] = strings.TrimSpace(block.Text)
		}
		b.WriteString(fmt.Sprintf("第%d行：%s\n", i+1, strings.Join(cells, " | ")))
	}
	return b.String()
}

func formatOCRParagraphsWithHeadings(rows [][]automation.OCRBlock) string {
	avgHeight := averageBlockHeight(rows)
	var lines []string
	for _, row := range rows {
		texts := make([]string, len(row))
		maxHeight := 0.0
		for i, block := range row {
			texts[i] = block.Text
			if block.Height > maxHeight {
				maxHeight = block.Height
			}
		}
		line := strings.Join(texts, " ")
		if maxHeight > avgHeight*1.4 {
			line = "# " + line
		} else if maxHeight > avgHeight*1.15 {
			line = "## " + line
		}
		lines = append(lines, line)
	}
	return strings.Join(lines, "\n")
}

func averageBlockHeight(rows [][]automation.OCRBlock) float64 {
	var sum, count float64
	for _, row := range rows {
		for _, b := range row {
			sum += b.Height
			count++
		}
	}
	if count == 0 {
		return 1
	}
	return sum / count
}

// imageUnavailableContext produces a user-visible note that images were
// attached but could not be fed to the model. It keeps the LLM aware of the
// attachments instead of silently dropping them.
func imageUnavailableContext(count int, reason string) string {
	return fmt.Sprintf("[用户上传了 %d 张图片，但当前模型不支持直接识图且 %s，无法提取图片内容。请根据已有文字信息回答，或建议用户更换支持多模态的模型。]", count, reason)
}
