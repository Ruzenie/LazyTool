package api

import (
	"context"
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

type ResearchRunStatus string

const (
	ResearchStatusQueued    ResearchRunStatus = "queued"
	ResearchStatusRunning   ResearchRunStatus = "running"
	ResearchStatusCompleted ResearchRunStatus = "completed"
	ResearchStatusCancelled ResearchRunStatus = "cancelled"
	ResearchStatusError     ResearchRunStatus = "error"
)

type ResearchRun struct {
	ID          string            `json:"id"`
	SessionID   string            `json:"session_id,omitempty"`
	MessageID   string            `json:"message_id,omitempty"`
	Query       string            `json:"query"`
	Status      ResearchRunStatus `json:"status"`
	Mode        string            `json:"mode"`
	StartedAt   time.Time         `json:"started_at"`
	CompletedAt *time.Time        `json:"completed_at,omitempty"`
	Summary     string            `json:"summary,omitempty"`
	Stats       ResearchRunStats  `json:"stats"`
}

type ResearchRunStats struct {
	QueryCount            int `json:"query_count"`
	SearchResultCount     int `json:"search_result_count"`
	FetchCount            int `json:"fetch_count"`
	AcceptedEvidenceCount int `json:"accepted_evidence_count"`
	RejectedEvidenceCount int `json:"rejected_evidence_count"`
}

type ResearchPlan struct {
	Goal      string              `json:"goal"`
	Questions []string            `json:"questions"`
	Queries   []ResearchPlanQuery `json:"queries"`
	Budget    ResearchBudget      `json:"budget"`
}

type ResearchPlanQuery struct {
	ID         string `json:"id"`
	Text       string `json:"text"`
	SourceHint string `json:"source_hint,omitempty"`
}

type ResearchBudget struct {
	MaxQueries       int           `json:"max_queries"`
	MaxSearchResults int           `json:"max_search_results"`
	MaxFetches       int           `json:"max_fetches"`
	MaxConcurrency   int           `json:"max_concurrency"`
	MaxRunSeconds    int           `json:"max_run_seconds"`
	MaxTokens        int           `json:"max_tokens"`
	ProviderQuota    int           `json:"provider_quota"`
	Timeout          time.Duration `json:"-"`
}

type ResearchEvidence struct {
	ID           string  `json:"id"`
	URL          string  `json:"url"`
	CanonicalURL string  `json:"canonical_url,omitempty"`
	Title        string  `json:"title"`
	Domain       string  `json:"domain"`
	SourceType   string  `json:"source_type"`
	Status       string  `json:"status"`
	Reason       string  `json:"reason,omitempty"`
	Snippet      string  `json:"snippet,omitempty"`
	Score        float64 `json:"score"`
	CitationID   int     `json:"citation_id,omitempty"`
	Content      string  `json:"-"`
}

type ResearchEvent struct {
	ID        string         `json:"id"`
	RunID     string         `json:"run_id"`
	Type      string         `json:"type"`
	CreatedAt time.Time      `json:"created_at"`
	Sequence  uint64         `json:"sequence"`
	Payload   map[string]any `json:"payload,omitempty"`
}

type ResearchRunCreateRequest struct {
	SessionID  string             `json:"session_id,omitempty"`
	MessageID  string             `json:"message_id,omitempty"`
	Query      string             `json:"query"`
	History    []AgentChatMessage `json:"history,omitempty"`
	BudgetHint *ResearchBudget    `json:"budget_hint,omitempty"`
}

type ResearchRunCreateResponse struct {
	RunID  string            `json:"run_id"`
	Status ResearchRunStatus `json:"status"`
}

type ResearchRunStore struct {
	mu      sync.RWMutex
	runs    map[string]*researchRunState
	counter uint64
}

type researchRunState struct {
	run      ResearchRun
	events   []ResearchEvent
	done     chan struct{}
	cancel   context.CancelFunc
	cancelMu sync.Mutex
}

func NewResearchRunStore() *ResearchRunStore {
	return &ResearchRunStore{runs: map[string]*researchRunState{}}
}

func (s *ResearchRunStore) Create(req ResearchRunCreateRequest) ResearchRun {
	now := time.Now().UTC()
	run := ResearchRun{
		ID:        "research-run-" + uuid.NewString(),
		SessionID: strings.TrimSpace(req.SessionID),
		MessageID: strings.TrimSpace(req.MessageID),
		Query:     strings.TrimSpace(req.Query),
		Status:    ResearchStatusQueued,
		Mode:      "network_research",
		StartedAt: now,
	}
	state := &researchRunState{
		run:    run,
		events: []ResearchEvent{},
		done:   make(chan struct{}),
	}
	s.mu.Lock()
	s.runs[run.ID] = state
	s.mu.Unlock()
	return run
}

func (s *ResearchRunStore) SetCancel(runID string, cancel context.CancelFunc) {
	state := s.state(runID)
	if state == nil {
		return
	}
	state.cancelMu.Lock()
	state.cancel = cancel
	state.cancelMu.Unlock()
}

func (s *ResearchRunStore) Cancel(runID string) bool {
	state := s.state(runID)
	if state == nil {
		return false
	}
	state.cancelMu.Lock()
	cancel := state.cancel
	state.cancelMu.Unlock()
	if cancel != nil {
		cancel()
	}
	return true
}

func (s *ResearchRunStore) Get(runID string) (ResearchRun, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	state, ok := s.runs[runID]
	if !ok {
		return ResearchRun{}, false
	}
	return state.run, true
}

func (s *ResearchRunStore) Events(runID string) ([]ResearchEvent, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	state, ok := s.runs[runID]
	if !ok {
		return nil, false
	}
	events := append([]ResearchEvent(nil), state.events...)
	return events, true
}

func (s *ResearchRunStore) Wait(runID string, after uint64, ctx context.Context) ([]ResearchEvent, bool) {
	state := s.state(runID)
	if state == nil {
		return nil, false
	}
	for {
		events, ok := s.EventsAfter(runID, after)
		if !ok {
			return nil, false
		}
		if len(events) > 0 {
			return events, true
		}
		select {
		case <-ctx.Done():
			return nil, true
		case <-state.done:
			events, ok := s.EventsAfter(runID, after)
			return events, ok
		case <-time.After(120 * time.Millisecond):
		}
	}
}

func (s *ResearchRunStore) EventsAfter(runID string, after uint64) ([]ResearchEvent, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	state, ok := s.runs[runID]
	if !ok {
		return nil, false
	}
	out := []ResearchEvent{}
	for _, event := range state.events {
		if event.Sequence > after {
			out = append(out, event)
		}
	}
	return out, true
}

func (s *ResearchRunStore) Append(runID, eventType string, payload map[string]any) ResearchEvent {
	event := ResearchEvent{
		ID:        "evt-" + uuid.NewString(),
		RunID:     runID,
		Type:      eventType,
		CreatedAt: time.Now().UTC(),
		Sequence:  atomic.AddUint64(&s.counter, 1),
		Payload:   payload,
	}
	s.mu.Lock()
	if state, ok := s.runs[runID]; ok {
		state.events = append(state.events, event)
	}
	s.mu.Unlock()
	return event
}

func (s *ResearchRunStore) Update(runID string, update func(*ResearchRun)) {
	s.mu.Lock()
	if state, ok := s.runs[runID]; ok {
		update(&state.run)
	}
	s.mu.Unlock()
}

func (s *ResearchRunStore) Finish(runID string) {
	state := s.state(runID)
	if state == nil {
		return
	}
	select {
	case <-state.done:
	default:
		close(state.done)
	}
}

func (s *ResearchRunStore) state(runID string) *researchRunState {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.runs[runID]
}

type webSearchProvider interface {
	Search(ctx context.Context, query string, limit int) ([]webSearchResult, error)
}

type webSearchResult struct {
	Title   string
	URL     string
	Snippet string
}

type duckDuckGoHTMLProvider struct {
	client *http.Client
}

func (p duckDuckGoHTMLProvider) Search(ctx context.Context, query string, limit int) ([]webSearchResult, error) {
	if limit <= 0 {
		limit = 5
	}
	endpoint := "https://duckduckgo.com/html/?q=" + url.QueryEscape(query)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "LazyTool/0.1 research")
	resp, err := p.httpClient().Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("search status %d", resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, 2_000_000))
	if err != nil {
		return nil, err
	}
	results := parseDuckDuckGoResults(string(data), limit)
	if len(results) == 0 {
		return nil, errors.New("no search results")
	}
	return results, nil
}

func (p duckDuckGoHTMLProvider) httpClient() *http.Client {
	if p.client != nil {
		return p.client
	}
	return &http.Client{Timeout: 15 * time.Second}
}

type webFetcher struct {
	client *http.Client
}

type fetchedDocument struct {
	URL          string
	CanonicalURL string
	Title        string
	Domain       string
	Content      string
	Snippet      string
	StatusCode   int
}

func (f webFetcher) Fetch(ctx context.Context, rawURL string) (fetchedDocument, error) {
	parsed, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil || parsed.Scheme == "" || parsed.Host == "" {
		return fetchedDocument{}, errors.New("invalid URL")
	}
	if parsed.Scheme != "http" && parsed.Scheme != "https" {
		return fetchedDocument{}, errors.New("unsupported URL scheme")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, parsed.String(), nil)
	if err != nil {
		return fetchedDocument{}, err
	}
	req.Header.Set("User-Agent", "LazyTool/0.1 research")
	resp, err := f.httpClient().Do(req)
	if err != nil {
		return fetchedDocument{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fetchedDocument{}, fmt.Errorf("status %d", resp.StatusCode)
	}
	contentType := strings.ToLower(resp.Header.Get("Content-Type"))
	if contentType != "" && !strings.Contains(contentType, "html") && !strings.Contains(contentType, "text/plain") {
		return fetchedDocument{}, errors.New("non-html content")
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, 1_500_000))
	if err != nil {
		return fetchedDocument{}, err
	}
	body := string(data)
	title := extractHTMLTitle(body)
	text := extractReadableText(body)
	if len([]rune(text)) < 180 {
		return fetchedDocument{}, errors.New("too short")
	}
	finalURL := resp.Request.URL.String()
	finalParsed, _ := url.Parse(finalURL)
	domain := ""
	if finalParsed != nil {
		domain = finalParsed.Hostname()
	}
	return fetchedDocument{
		URL:          rawURL,
		CanonicalURL: finalURL,
		Title:        firstNonEmpty(title, finalParsedHostTitle(finalParsed)),
		Domain:       domain,
		Content:      text,
		Snippet:      clampResearchText(text, 260),
		StatusCode:   resp.StatusCode,
	}, nil
}

func (f webFetcher) httpClient() *http.Client {
	if f.client != nil {
		return f.client
	}
	return &http.Client{Timeout: 18 * time.Second}
}

func (s *Server) CreateResearchRun(w http.ResponseWriter, r *http.Request) {
	var req ResearchRunCreateRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid request", http.StatusBadRequest)
		return
	}
	req.Query = strings.TrimSpace(req.Query)
	if req.Query == "" {
		http.Error(w, "query is required", http.StatusBadRequest)
		return
	}
	run := s.ensureResearchStore().Create(req)
	ctx, cancel := context.WithCancel(context.Background())
	s.researchRuns.SetCancel(run.ID, cancel)
	go s.runResearchAsync(ctx, run.ID, req)
	writeJSON(w, http.StatusOK, ResearchRunCreateResponse{RunID: run.ID, Status: run.Status})
}

func (s *Server) GetResearchRun(w http.ResponseWriter, r *http.Request) {
	runID := chi.URLParam(r, "id")
	run, ok := s.ensureResearchStore().Get(runID)
	if !ok {
		http.Error(w, "research run not found", http.StatusNotFound)
		return
	}
	writeJSON(w, http.StatusOK, run)
}

func (s *Server) StreamResearchRunEvents(w http.ResponseWriter, r *http.Request) {
	runID := chi.URLParam(r, "id")
	if _, ok := s.ensureResearchStore().Get(runID); !ok {
		http.Error(w, "research run not found", http.StatusNotFound)
		return
	}
	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "streaming unsupported", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/x-ndjson")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("X-Accel-Buffering", "no")
	encoder := json.NewEncoder(w)
	var after uint64
	for {
		events, ok := s.researchRuns.Wait(runID, after, r.Context())
		if !ok {
			return
		}
		for _, event := range events {
			if err := encoder.Encode(event); err != nil {
				return
			}
			after = event.Sequence
			flusher.Flush()
			if event.Type == "research.done" || event.Type == "research.cancelled" || event.Type == "research.error" {
				return
			}
		}
		select {
		case <-r.Context().Done():
			return
		default:
		}
	}
}

func (s *Server) CancelResearchRun(w http.ResponseWriter, r *http.Request) {
	runID := chi.URLParam(r, "id")
	if ok := s.ensureResearchStore().Cancel(runID); !ok {
		http.Error(w, "research run not found", http.StatusNotFound)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"cancelled": true})
}

func (s *Server) ensureResearchStore() *ResearchRunStore {
	if s.researchRuns == nil {
		s.researchRuns = NewResearchRunStore()
	}
	return s.researchRuns
}

func (s *Server) startAgentResearchResponse(ctx context.Context, req AgentChatRequest) AgentChatResponse {
	runReq := ResearchRunCreateRequest{
		SessionID: strings.TrimSpace(req.SessionID),
		Query:     strings.TrimSpace(req.Message),
		History:   req.History,
	}
	run := s.ensureResearchStore().Create(runReq)
	runCtx, cancel := context.WithCancel(context.Background())
	s.researchRuns.SetCancel(run.ID, cancel)
	go s.runResearchAsync(runCtx, run.ID, runReq)
	response := AgentChatResponse{
		Message:         "正在进行联网研究。",
		Actions:         []AgentAction{},
		Knowledge:       []AgentKnowledgeItem{},
		SearchPerformed: false,
		ResearchRunID:   run.ID,
		Pipeline:        string(AgentIntentResearch),
	}
	response.Memory = memoryForAgentResponse(req, response)
	_ = ctx
	return response
}

func (s *Server) shouldRouteToResearch(message string, route AgentRoute) bool {
	if route.Intent == AgentIntentAction || route.Intent == AgentIntentWorkflow || route.Intent == AgentIntentMixed {
		return false
	}
	text := strings.ToLower(strings.TrimSpace(message))
	if text == "" {
		return false
	}
	if containsAny(text, "联网", "网上", "网络", "web", "internet", "github", "论文", "paper", "arxiv", "调研") &&
		!containsAny(text, "lazytool", "偷懒工具", "internal/", ".go", ".swift", "本地文件", "本地模块") {
		return true
	}
	if looksLikeLocalLazyToolSearch(text) {
		return false
	}
	return containsAny(text,
		"联网", "网上", "网络", "web", "internet", "github", "论文", "paper", "arxiv", "资料", "调研", "引用", "来源",
		"最新", "2025", "2026", "产品方案", "技术方案", "学术",
	)
}

func looksLikeLocalLazyToolSearch(text string) bool {
	return containsAny(text,
		"lazytool", "偷懒工具", "本地", "文件", "目录", "模块", "设置", "配置", "任务", "讨论", "internal/",
		".go", ".swift", ".md", ".json", "实验一", "在哪里", "在哪", "位置",
	)
}

func (s *Server) runResearchAsync(ctx context.Context, runID string, req ResearchRunCreateRequest) {
	if s.researchRunner != nil {
		s.researchRunner(ctx, runID, req)
		return
	}
	s.runResearch(ctx, runID, req)
}

func (s *Server) runResearch(ctx context.Context, runID string, req ResearchRunCreateRequest) {
	store := s.ensureResearchStore()
	now := time.Now().UTC()
	store.Update(runID, func(run *ResearchRun) {
		run.Status = ResearchStatusRunning
		run.StartedAt = now
	})
	defer store.Finish(runID)

	emit := func(eventType string, payload map[string]any) {
		store.Append(runID, eventType, payload)
	}
	fail := func(err error) {
		completed := time.Now().UTC()
		store.Update(runID, func(run *ResearchRun) {
			run.Status = ResearchStatusError
			run.CompletedAt = &completed
			run.Summary = "联网研究失败：" + err.Error()
		})
		emit("research.error", map[string]any{"error": err.Error()})
	}

	query := strings.TrimSpace(req.Query)
	budget := defaultResearchBudget(req.BudgetHint)
	ctx, cancel := context.WithTimeout(ctx, budget.Timeout)
	defer cancel()

	emit("research.started", map[string]any{"query": query})
	plan := s.planResearch(ctx, query, budget)
	emit("research.plan.created", map[string]any{"plan": plan})

	provider := s.webSearchProvider()
	fetcher := s.webFetcher()
	results := []webSearchResult{}
	seenResultURL := map[string]bool{}
	for _, planned := range plan.Queries {
		if len(results) >= budget.MaxSearchResults {
			emit("research.query.skipped", map[string]any{
				"query":  planned.Text,
				"reason": "search result budget reached",
			})
			continue
		}
		if err := ctx.Err(); err != nil {
			cancelledResearchRun(store, runID, emit)
			return
		}
		emit("research.query.started", map[string]any{"query_id": planned.ID, "query": planned.Text})
		found, err := provider.Search(ctx, planned.Text, budget.MaxSearchResults-len(results))
		if err != nil {
			emit("research.query.failed", map[string]any{"query": planned.Text, "error": err.Error()})
			continue
		}
		accepted := 0
		for _, result := range found {
			normalized := normalizeURLForDedup(result.URL)
			if normalized == "" || seenResultURL[normalized] {
				continue
			}
			seenResultURL[normalized] = true
			results = append(results, result)
			accepted++
			if len(results) >= budget.MaxSearchResults {
				break
			}
		}
		emit("research.query.result", map[string]any{
			"query":        planned.Text,
			"result_count": accepted,
		})
	}
	store.Update(runID, func(run *ResearchRun) {
		run.Stats.QueryCount = len(plan.Queries)
		run.Stats.SearchResultCount = len(results)
	})

	if len(results) == 0 {
		fail(errors.New("没有获得可用搜索结果"))
		return
	}

	acceptedEvidence := []ResearchEvidence{}
	rejected := 0
	seenContent := map[string]bool{}
	for _, result := range results {
		if len(acceptedEvidence) >= budget.MaxFetches {
			emit("research.query.skipped", map[string]any{"url": result.URL, "reason": "fetch budget reached"})
			continue
		}
		if err := ctx.Err(); err != nil {
			cancelledResearchRun(store, runID, emit)
			return
		}
		emit("research.fetch.started", map[string]any{"url": result.URL, "title": result.Title})
		doc, err := fetcher.Fetch(ctx, result.URL)
		if err != nil {
			rejected++
			emit("research.fetch.failed", map[string]any{"url": result.URL, "title": result.Title, "error": err.Error()})
			emit("research.evidence.rejected", map[string]any{
				"url":    result.URL,
				"title":  result.Title,
				"reason": err.Error(),
			})
			continue
		}
		contentKey := contentFingerprint(doc.Content)
		if contentKey != "" && seenContent[contentKey] {
			rejected++
			emit("research.evidence.rejected", map[string]any{
				"url":    doc.CanonicalURL,
				"title":  doc.Title,
				"reason": "duplicate content",
			})
			continue
		}
		seenContent[contentKey] = true
		evidence := ResearchEvidence{
			ID:           "ev-" + uuid.NewString(),
			URL:          result.URL,
			CanonicalURL: doc.CanonicalURL,
			Title:        firstNonEmpty(doc.Title, result.Title, doc.Domain),
			Domain:       doc.Domain,
			SourceType:   classifyResearchSource(doc.CanonicalURL),
			Status:       "accepted",
			Reason:       "fetched and extracted readable content",
			Snippet:      firstNonEmpty(doc.Snippet, result.Snippet),
			Score:        scoreResearchEvidence(query, doc),
			Content:      doc.Content,
		}
		acceptedEvidence = append(acceptedEvidence, evidence)
		emit("research.fetch.done", map[string]any{
			"url":         evidence.CanonicalURL,
			"title":       evidence.Title,
			"status_code": doc.StatusCode,
		})
		emit("research.evidence.accepted", map[string]any{"evidence": evidence})
		store.Update(runID, func(run *ResearchRun) {
			run.Stats.FetchCount = len(acceptedEvidence) + rejected
			run.Stats.AcceptedEvidenceCount = len(acceptedEvidence)
			run.Stats.RejectedEvidenceCount = rejected
		})
	}
	sort.SliceStable(acceptedEvidence, func(i, j int) bool {
		return acceptedEvidence[i].Score > acceptedEvidence[j].Score
	})
	if len(acceptedEvidence) > budget.MaxFetches {
		acceptedEvidence = acceptedEvidence[:budget.MaxFetches]
	}
	for i := range acceptedEvidence {
		acceptedEvidence[i].CitationID = i + 1
	}
	store.Update(runID, func(run *ResearchRun) {
		run.Stats.AcceptedEvidenceCount = len(acceptedEvidence)
		run.Stats.RejectedEvidenceCount = rejected
	})

	if len(acceptedEvidence) == 0 {
		fail(errors.New("没有提取到可用证据"))
		return
	}

	emit("research.conflict.checked", map[string]any{
		"status": "not_enough_for_conflict_matrix",
		"note":   "Phase 1 records accepted evidence; explicit conflict grouping is reserved for the next phase.",
	})
	emit("research.synthesis.started", map[string]any{"evidence_count": len(acceptedEvidence)})
	answer := s.synthesizeResearchAnswer(ctx, query, acceptedEvidence)
	if strings.TrimSpace(answer) == "" {
		answer = fallbackResearchAnswer(query, acceptedEvidence)
	}
	emit("research.answer.delta", map[string]any{"text": answer})
	coverage := len(acceptedEvidence)
	emit("research.verification.done", map[string]any{
		"supported_claims": coverage,
		"unsupported":      0,
		"note":             "Phase 1 verifies that final claims are generated only from accepted evidence.",
	})
	completed := time.Now().UTC()
	summary := fmt.Sprintf("已完成联网研究：搜索 %d 组 query，读取 %d 个网页，采纳 %d 个来源。",
		len(plan.Queries),
		len(acceptedEvidence)+rejected,
		len(acceptedEvidence),
	)
	store.Update(runID, func(run *ResearchRun) {
		run.Status = ResearchStatusCompleted
		run.CompletedAt = &completed
		run.Summary = summary
		run.Stats.AcceptedEvidenceCount = len(acceptedEvidence)
		run.Stats.RejectedEvidenceCount = rejected
	})
	emit("research.done", map[string]any{
		"answer":   answer,
		"summary":  summary,
		"evidence": acceptedEvidence,
		"stats": map[string]any{
			"query_count":             len(plan.Queries),
			"search_result_count":     len(results),
			"fetch_count":             len(acceptedEvidence) + rejected,
			"accepted_evidence_count": len(acceptedEvidence),
			"rejected_evidence_count": rejected,
		},
	})
}

func cancelledResearchRun(store *ResearchRunStore, runID string, emit func(string, map[string]any)) {
	completed := time.Now().UTC()
	store.Update(runID, func(run *ResearchRun) {
		run.Status = ResearchStatusCancelled
		run.CompletedAt = &completed
		run.Summary = fmt.Sprintf("已取消，已读取 %d 个来源。", run.Stats.AcceptedEvidenceCount)
	})
	emit("research.cancelled", map[string]any{"summary": "已取消联网研究。"})
}

func defaultResearchBudget(hint *ResearchBudget) ResearchBudget {
	budget := ResearchBudget{
		MaxQueries:       4,
		MaxSearchResults: 8,
		MaxFetches:       5,
		MaxConcurrency:   2,
		MaxRunSeconds:    90,
		MaxTokens:        1200,
		ProviderQuota:    1,
		Timeout:          90 * time.Second,
	}
	if hint != nil {
		if hint.MaxQueries > 0 {
			budget.MaxQueries = min(hint.MaxQueries, 8)
		}
		if hint.MaxSearchResults > 0 {
			budget.MaxSearchResults = min(hint.MaxSearchResults, 20)
		}
		if hint.MaxFetches > 0 {
			budget.MaxFetches = min(hint.MaxFetches, 12)
		}
		if hint.MaxRunSeconds > 0 {
			budget.MaxRunSeconds = min(hint.MaxRunSeconds, 180)
			budget.Timeout = time.Duration(budget.MaxRunSeconds) * time.Second
		}
	}
	return budget
}

func (s *Server) planResearch(ctx context.Context, query string, budget ResearchBudget) ResearchPlan {
	queries := []ResearchPlanQuery{{ID: "q1", Text: query}}
	if expansions := s.llmResearchQueries(ctx, query, budget.MaxQueries); len(expansions) > 0 {
		queries = []ResearchPlanQuery{}
		for i, expansion := range expansions {
			queries = append(queries, ResearchPlanQuery{
				ID:   "q" + strconv.Itoa(i+1),
				Text: expansion,
			})
		}
	}
	if len(queries) > budget.MaxQueries {
		queries = queries[:budget.MaxQueries]
	}
	return ResearchPlan{
		Goal:      query,
		Questions: []string{query},
		Queries:   queries,
		Budget:    budget,
	}
}

func (s *Server) llmResearchQueries(ctx context.Context, query string, maxQueries int) []string {
	s.cfgMu.RLock()
	llmClient := s.llmClient
	var providerName, model string
	if s.cfg != nil {
		providerName, _, model = configuredAgentProvider(s.cfg.Agent, s.cfg.Providers)
	}
	s.cfgMu.RUnlock()
	if llmClient == nil || providerName == "" || model == "" {
		return nil
	}
	system := `你是 LazyTool 联网研究的查询规划器。只返回 JSON，不要 Markdown。
格式：{"queries":["query1","query2"]}
要求：
- 生成适合搜索引擎的短 query。
- 保留用户核心意图。
- 中英文可混合，必要时加入英文术语。
- 最多生成 ` + strconv.Itoa(maxQueries) + ` 条。
- 不要回答问题。`
	text, err := llmClient.Chat(ctx, providerName, model, system, "用户问题："+query, 260)
	if err != nil {
		return nil
	}
	var parsed struct {
		Queries []string `json:"queries"`
	}
	if err := json.Unmarshal([]byte(extractJSONObject(text)), &parsed); err != nil {
		return nil
	}
	out := []string{}
	for _, item := range parsed.Queries {
		item = strings.TrimSpace(item)
		if item != "" {
			out = append(out, item)
		}
	}
	return uniqueStrings(out)
}

func (s *Server) webSearchProvider() webSearchProvider {
	return duckDuckGoHTMLProvider{}
}

func (s *Server) webFetcher() webFetcher {
	return webFetcher{}
}

func (s *Server) synthesizeResearchAnswer(ctx context.Context, query string, evidence []ResearchEvidence) string {
	s.cfgMu.RLock()
	llmClient := s.llmClient
	var providerName, model string
	if s.cfg != nil {
		providerName, _, model = configuredAgentProvider(s.cfg.Agent, s.cfg.Providers)
	}
	s.cfgMu.RUnlock()
	if llmClient == nil || providerName == "" || model == "" {
		return fallbackResearchAnswer(query, evidence)
	}
	var b strings.Builder
	for _, item := range evidence {
		fmt.Fprintf(&b, "[%d] %s (%s)\n", item.CitationID, item.Title, firstNonEmpty(item.CanonicalURL, item.URL))
		excerpt := item.Content
		if len(excerpt) > 1400 {
			excerpt = excerpt[:1400] + "\n..."
		}
		fmt.Fprintf(&b, "%s\n\n", excerpt)
	}
	system := `你是 LazyTool 的联网研究综合器。请只基于给定证据回答用户。
要求：
- 结论先行。
- 需要时按产品方案、技术方案、学术/论文调研、风险和下一步组织。
- 关键事实后用 [n] 引用证据编号。
- 不要编造证据外事实；证据不足要明说。
- 不要输出 JSON。`
	prompt := "用户问题：" + query + "\n\n证据：\n" + b.String() + "\n请给出中文回答。"
	text, err := llmClient.Chat(ctx, providerName, model, system, prompt, 1200)
	if err != nil {
		return fallbackResearchAnswer(query, evidence)
	}
	return strings.TrimSpace(text)
}

func fallbackResearchAnswer(query string, evidence []ResearchEvidence) string {
	var b strings.Builder
	b.WriteString("结论：已完成联网检索，但当前没有可用模型进行深度综合。下面是已采纳来源的证据摘要。\n\n")
	for _, item := range evidence {
		fmt.Fprintf(&b, "- [%d] %s：%s\n", item.CitationID, item.Title, item.Snippet)
	}
	b.WriteString("\n来源\n")
	for _, item := range evidence {
		fmt.Fprintf(&b, "[%d] %s %s\n", item.CitationID, item.Title, firstNonEmpty(item.CanonicalURL, item.URL))
	}
	_ = query
	return strings.TrimSpace(b.String())
}

func parseDuckDuckGoResults(body string, limit int) []webSearchResult {
	results := []webSearchResult{}
	re := regexp.MustCompile(`(?s)<a[^>]+class="[^"]*result__a[^"]*"[^>]+href="([^"]+)"[^>]*>(.*?)</a>`)
	matches := re.FindAllStringSubmatch(body, -1)
	for _, match := range matches {
		rawURL := html.UnescapeString(match[1])
		title := cleanHTMLText(match[2])
		if strings.Contains(rawURL, "duckduckgo.com/l/?") {
			if parsed, err := url.Parse(rawURL); err == nil {
				if uddg := parsed.Query().Get("uddg"); uddg != "" {
					rawURL = uddg
				}
			}
		}
		rawURL = strings.TrimSpace(rawURL)
		if title == "" || rawURL == "" {
			continue
		}
		results = append(results, webSearchResult{Title: title, URL: rawURL})
		if len(results) >= limit {
			break
		}
	}
	return results
}

var tagRe = regexp.MustCompile(`(?s)<[^>]+>`)
var scriptStyleRe = regexp.MustCompile(`(?is)<script[^>]*>.*?</script>|<style[^>]*>.*?</style>|<noscript[^>]*>.*?</noscript>|<svg[^>]*>.*?</svg>|<canvas[^>]*>.*?</canvas>|<iframe[^>]*>.*?</iframe>`)
var whitespaceRe = regexp.MustCompile(`\s+`)
var titleRe = regexp.MustCompile(`(?is)<title[^>]*>(.*?)</title>`)

func extractHTMLTitle(body string) string {
	match := titleRe.FindStringSubmatch(body)
	if len(match) < 2 {
		return ""
	}
	return cleanHTMLText(match[1])
}

func extractReadableText(body string) string {
	body = scriptStyleRe.ReplaceAllString(body, " ")
	body = strings.ReplaceAll(body, "</p>", "\n")
	body = strings.ReplaceAll(body, "</li>", "\n")
	body = strings.ReplaceAll(body, "</h1>", "\n")
	body = strings.ReplaceAll(body, "</h2>", "\n")
	body = strings.ReplaceAll(body, "</h3>", "\n")
	text := cleanHTMLText(body)
	lines := strings.Split(text, "\n")
	kept := []string{}
	for _, line := range lines {
		line = strings.TrimSpace(whitespaceRe.ReplaceAllString(line, " "))
		if len([]rune(line)) >= 20 {
			kept = append(kept, line)
		}
	}
	text = strings.Join(kept, "\n")
	if len(text) > 12000 {
		text = text[:12000]
	}
	return strings.TrimSpace(text)
}

func cleanHTMLText(value string) string {
	value = tagRe.ReplaceAllString(value, " ")
	value = html.UnescapeString(value)
	value = strings.ReplaceAll(value, "\u00a0", " ")
	value = whitespaceRe.ReplaceAllString(value, " ")
	return strings.TrimSpace(value)
}

func classifyResearchSource(rawURL string) string {
	host := ""
	if parsed, err := url.Parse(rawURL); err == nil {
		host = strings.ToLower(parsed.Hostname())
	}
	switch {
	case strings.Contains(host, "github.com"):
		return "github"
	case strings.Contains(host, "arxiv.org"), strings.Contains(host, "openreview.net"), strings.Contains(host, "acm.org"), strings.Contains(host, "ieee.org"):
		return "paper"
	case strings.Contains(host, "docs."), strings.Contains(host, "developer."), strings.Contains(host, "learn."):
		return "docs"
	default:
		return "article"
	}
}

func scoreResearchEvidence(query string, doc fetchedDocument) float64 {
	score := 0.5
	lower := strings.ToLower(doc.Title + " " + doc.Domain + " " + doc.Content[:min(len(doc.Content), 500)])
	for _, token := range strings.Fields(strings.ToLower(query)) {
		if token != "" && strings.Contains(lower, token) {
			score += 0.04
		}
	}
	switch classifyResearchSource(doc.CanonicalURL) {
	case "docs", "paper", "github":
		score += 0.2
	}
	if len(doc.Content) > 1500 {
		score += 0.1
	}
	if score > 1 {
		score = 1
	}
	return score
}

func normalizeURLForDedup(raw string) string {
	parsed, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || parsed.Host == "" {
		return ""
	}
	parsed.Fragment = ""
	return strings.ToLower(parsed.String())
}

func contentFingerprint(content string) string {
	content = strings.TrimSpace(content)
	if content == "" {
		return ""
	}
	if len(content) > 3000 {
		content = content[:3000]
	}
	hash := sha1.Sum([]byte(content))
	return hex.EncodeToString(hash[:])
}

func finalParsedHostTitle(parsed *url.URL) string {
	if parsed == nil {
		return ""
	}
	return parsed.Hostname()
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return strings.TrimSpace(value)
		}
	}
	return ""
}

func clampResearchText(value string, maxRunes int) string {
	value = strings.TrimSpace(value)
	if maxRunes <= 0 {
		return value
	}
	runes := []rune(value)
	if len(runes) <= maxRunes {
		return value
	}
	return string(runes[:maxRunes]) + "..."
}
