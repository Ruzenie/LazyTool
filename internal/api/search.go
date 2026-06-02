package api

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/ruzenie/lazy-tool/internal/config"
	"github.com/ruzenie/lazy-tool/internal/core"
	"github.com/ruzenie/lazy-tool/internal/discussion"
	"github.com/ruzenie/lazy-tool/internal/search"
)

type searchSourceRequest struct {
	Type    search.SourceType `json:"type"`
	Title   string            `json:"title"`
	Path    string            `json:"path"`
	Enabled bool              `json:"enabled"`
}

type searchIndexRequest struct {
	SourceID string `json:"source_id"`
}

type SearchConfigResponse struct {
	DeepSearchEnabled     bool   `json:"deep_search_enabled"`
	EmbeddingProvider     string `json:"embedding_provider"`
	EmbeddingModel        string `json:"embedding_model"`
	RerankEnabled         bool   `json:"rerank_enabled"`
	QueryExpansionEnabled bool   `json:"query_expansion_enabled"`
}

type SearchAnswerRequest struct {
	Query string       `json:"query"`
	Hits  []search.Hit `json:"hits"`
}

type SearchAnswerResponse struct {
	Answer    string           `json:"answer"`
	Citations []SearchCitation `json:"citations"`
}

type SearchCitation struct {
	CitationID string `json:"citation_id"`
	Title      string `json:"title"`
	URI        string `json:"uri"`
	Snippet    string `json:"snippet"`
}

type searchFeedbackRequest struct {
	QueryLogID string `json:"query_log_id"`
	CitationID string `json:"citation_id"`
	Rating     string `json:"rating"`
	Note       string `json:"note"`
}

func (s *Server) searchService() *search.Store {
	return s.searchStore
}

func (s *Server) GetSearchConfig(w http.ResponseWriter, r *http.Request) {
	s.cfgMu.RLock()
	defer s.cfgMu.RUnlock()
	if s.cfg == nil {
		writeJSON(w, http.StatusOK, searchConfigResponse(config.SearchConfig{}))
		return
	}
	writeJSON(w, http.StatusOK, searchConfigResponse(s.cfg.Search))
}

func (s *Server) UpdateSearchConfig(w http.ResponseWriter, r *http.Request) {
	var req config.SearchConfig
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid request", http.StatusBadRequest)
		return
	}
	req.EmbeddingProvider = strings.TrimSpace(req.EmbeddingProvider)
	req.EmbeddingModel = strings.TrimSpace(req.EmbeddingModel)
	if !req.DeepSearchEnabled {
		req.RerankEnabled = false
	}
	if s.cfg == nil || s.cfgPath == "" {
		http.Error(w, "config is not writable", http.StatusInternalServerError)
		return
	}
	if req.DeepSearchEnabled && req.EmbeddingProvider != "" {
		s.cfgMu.RLock()
		provider, ok := s.cfg.Providers[req.EmbeddingProvider]
		s.cfgMu.RUnlock()
		if !ok {
			http.Error(w, "embedding provider not found", http.StatusBadRequest)
			return
		}
		if strings.TrimSpace(provider.APIKey) == "" {
			http.Error(w, "embedding provider has no API key", http.StatusBadRequest)
			return
		}
		if req.EmbeddingModel == "" {
			http.Error(w, "embedding model is required", http.StatusBadRequest)
			return
		}
	}

	s.cfgMu.Lock()
	defer s.cfgMu.Unlock()
	s.cfg.Search = req
	if err := config.Save(s.cfgPath, s.cfg); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	writeJSON(w, http.StatusOK, searchConfigResponse(s.cfg.Search))
}

func (s *Server) ensureDefaultAppSearchSource(store *search.Store) (search.Source, error) {
	id := search.NewSourceID(search.SourceApp, "LazyTool 内部数据", "")
	if existing, ok, err := store.GetSource(id); err != nil || ok {
		return existing, err
	}
	source := search.Source{
		ID:      id,
		Type:    search.SourceApp,
		Title:   "LazyTool 内部数据",
		Enabled: true,
		Status:  search.SourceStatusIdle,
	}
	return source, store.UpsertSource(source)
}

func searchConfigResponse(cfg config.SearchConfig) SearchConfigResponse {
	if !cfg.DeepSearchEnabled {
		cfg.RerankEnabled = false
	}
	return SearchConfigResponse{
		DeepSearchEnabled:     cfg.DeepSearchEnabled,
		EmbeddingProvider:     strings.TrimSpace(cfg.EmbeddingProvider),
		EmbeddingModel:        strings.TrimSpace(cfg.EmbeddingModel),
		RerankEnabled:         cfg.RerankEnabled,
		QueryExpansionEnabled: cfg.QueryExpansionEnabled,
	}
}

func (s *Server) ListSearchSources(w http.ResponseWriter, r *http.Request) {
	store := s.searchService()
	if store == nil {
		http.Error(w, "search store is not configured", http.StatusInternalServerError)
		return
	}
	if _, err := s.ensureDefaultAppSearchSource(store); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	sources, err := store.ListSources()
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	writeJSON(w, http.StatusOK, sources)
}

func (s *Server) CreateSearchSource(w http.ResponseWriter, r *http.Request) {
	store := s.searchService()
	if store == nil {
		http.Error(w, "search store is not configured", http.StatusInternalServerError)
		return
	}
	var req searchSourceRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid request", http.StatusBadRequest)
		return
	}
	source := sourceFromRequest("", req)
	if source.Type == "" || strings.TrimSpace(source.Title) == "" {
		http.Error(w, "source type and title are required", http.StatusBadRequest)
		return
	}
	if source.Type == search.SourceFolder && strings.TrimSpace(source.Path) == "" {
		http.Error(w, "folder path is required", http.StatusBadRequest)
		return
	}
	if err := store.UpsertSource(source); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	writeJSON(w, http.StatusOK, source)
}

func (s *Server) UpdateSearchSource(w http.ResponseWriter, r *http.Request) {
	store := s.searchService()
	if store == nil {
		http.Error(w, "search store is not configured", http.StatusInternalServerError)
		return
	}
	var req searchSourceRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid request", http.StatusBadRequest)
		return
	}
	source := sourceFromRequest(chi.URLParam(r, "id"), req)
	if source.ID == "" {
		http.Error(w, "source id is required", http.StatusBadRequest)
		return
	}
	if err := store.UpsertSource(source); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	writeJSON(w, http.StatusOK, source)
}

func (s *Server) DeleteSearchSource(w http.ResponseWriter, r *http.Request) {
	store := s.searchService()
	if store == nil {
		http.Error(w, "search store is not configured", http.StatusInternalServerError)
		return
	}
	deleted, err := store.DeleteSource(chi.URLParam(r, "id"))
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	if !deleted {
		http.Error(w, "source not found", http.StatusNotFound)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "deleted"})
}

func (s *Server) IndexSearchSource(w http.ResponseWriter, r *http.Request) {
	store := s.searchService()
	if store == nil {
		http.Error(w, "search store is not configured", http.StatusInternalServerError)
		return
	}
	var req searchIndexRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid request", http.StatusBadRequest)
		return
	}
	sources, err := store.ListSources()
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	var selected []search.Source
	for _, source := range sources {
		if req.SourceID == "" || source.ID == req.SourceID {
			selected = append(selected, source)
		}
	}
	if len(selected) == 0 {
		http.Error(w, "source not found", http.StatusNotFound)
		return
	}
	total := search.IndexResult{}
	indexer := search.NewFolderIndexer(store)
	for _, source := range selected {
		if !source.Enabled {
			continue
		}
		var result search.IndexResult
		switch source.Type {
		case search.SourceFolder:
			result, err = indexer.Index(r.Context(), source)
		case search.SourceApp:
			result, err = s.indexAppSearchSource(r.Context(), store, source)
		default:
			continue
		}
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		total.IndexedDocuments += result.IndexedDocuments
		total.SkippedDocuments += result.SkippedDocuments
		total.IndexedChunks += result.IndexedChunks
	}
	writeJSON(w, http.StatusOK, total)
}

func (s *Server) SearchStatus(w http.ResponseWriter, r *http.Request) {
	s.ListSearchSources(w, r)
}

func (s *Server) SearchQuery(w http.ResponseWriter, r *http.Request) {
	store := s.searchService()
	if store == nil {
		http.Error(w, "search store is not configured", http.StatusInternalServerError)
		return
	}
	var req search.QueryRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid request", http.StatusBadRequest)
		return
	}
	response, err := s.querySearch(r.Context(), store, req)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	writeJSON(w, http.StatusOK, response)
}

func (s *Server) querySearch(ctx context.Context, store *search.Store, req search.QueryRequest) (search.QueryResponse, error) {
	// Standard search matches paths/file names only; deep search additionally
	// reaches into indexed file body text. Honour an explicit body_content
	// request, otherwise derive it from the deep-search setting.
	if !req.BodyContent && s.deepSearchEnabled() {
		req.BodyContent = true
	}
	queries := s.searchQueries(ctx, req.Query)
	if len(queries) <= 1 {
		return store.Query(ctx, req)
	}
	return queryExpandedSearch(ctx, store, req, queries)
}

func (s *Server) searchQueries(ctx context.Context, query string) []string {
	queries := []string{strings.TrimSpace(query)}
	if !s.aiQueryExpansionEnabled() {
		return compactSearchQueries(queries)
	}
	queries = append(queries, s.llmSearchQueryExpansion(ctx, query)...)
	return compactSearchQueries(queries)
}

func queryExpandedSearch(ctx context.Context, store *search.Store, req search.QueryRequest, queries []string) (search.QueryResponse, error) {
	start := time.Now()
	limit := req.Limit
	if limit <= 0 || limit > 50 {
		limit = 10
	}
	seenHits := map[string]bool{}
	seenMedia := map[string]bool{}
	hits := []search.Hit{}
	media := []search.MediaResult{}
	var firstErr error
	for _, query := range prioritizedExpandedQueries(queries) {
		expandedReq := req
		expandedReq.Query = query
		expandedReq.Limit = limit
		if expandedReq.Limit < 12 {
			expandedReq.Limit = 12
		}
		result, err := store.Query(ctx, expandedReq)
		if err != nil {
			if firstErr == nil {
				firstErr = err
			}
			continue
		}
		for _, hit := range result.Hits {
			key := hit.CitationID
			if key == "" {
				key = hit.ChunkID
			}
			if key == "" || seenHits[key] {
				continue
			}
			seenHits[key] = true
			hits = append(hits, hit)
		}
		for _, item := range result.Media {
			key := item.ID
			if key == "" {
				key = item.MediaURL + item.Base64Data
			}
			if key == "" || seenMedia[key] {
				continue
			}
			seenMedia[key] = true
			media = append(media, item)
		}
	}
	if len(hits) == 0 && firstErr != nil {
		return search.QueryResponse{}, firstErr
	}
	rankExpandedHits(queries, hits)
	if len(hits) > limit {
		hits = hits[:limit]
	}
	choices := search.BuildChoices(hits)
	return search.QueryResponse{
		Hits:           hits,
		Choices:        choices,
		NeedsSelection: queryNeedsSelection(req, hits, choices),
		Media:          media,
		LatencyMS:      time.Since(start).Milliseconds(),
	}, nil
}

func rankExpandedHits(queries []string, hits []search.Hit) {
	if len(hits) < 2 {
		return
	}
	terms := expandedRankTerms(queries)
	sort.SliceStable(hits, func(i, j int) bool {
		left := expandedHitRank(hits[i], terms)
		right := expandedHitRank(hits[j], terms)
		if left != right {
			return left > right
		}
		return hits[i].Score < hits[j].Score
	})
}

func expandedRankTerms(queries []string) []string {
	terms := []string{}
	for _, query := range queries {
		terms = append(terms, query)
		terms = append(terms, searchTermHints(query)...)
	}
	return compactSearchQueries(terms)
}

func expandedHitRank(hit search.Hit, terms []string) int {
	rank := 0
	if hit.SourceType == string(search.SourceApp) && strings.HasPrefix(hit.URI, "lazytool://project-structure/") {
		rank += 20
		if strings.Contains(hit.URI, "/") {
			rank += 10
		}
		if strings.TrimSpace(hit.RelativePath) != "" {
			rank += 15
		}
	}
	title := strings.ToLower(hit.Title)
	path := strings.ToLower(hit.RelativePath)
	snippet := strings.ToLower(hit.Snippet)
	matchedTerms := 0
	for _, term := range terms {
		term = strings.ToLower(strings.TrimSpace(term))
		if term == "" {
			continue
		}
		matched := true
		switch {
		case title == term || path == term:
			rank += 120
		case strings.Contains(path, term):
			rank += 80
		case strings.Contains(title, term):
			rank += 65
		case strings.Contains(snippet, term):
			rank += 35
		default:
			matched = false
		}
		if matched {
			matchedTerms++
		}
	}
	rank += matchedTerms * 500
	return rank
}

func searchTermHints(query string) []string {
	return search.CompoundObjectTerms(query)
}

func prioritizedExpandedQueries(queries []string) []string {
	queries = compactSearchQueries(queries)
	if len(queries) <= 1 {
		return queries
	}
	prioritized := make([]string, 0, len(queries))
	prioritized = append(prioritized, queries[1:]...)
	prioritized = append(prioritized, queries[0])
	return prioritized
}

func queryNeedsSelection(req search.QueryRequest, hits []search.Hit, choices []search.SearchChoice) bool {
	if strings.TrimSpace(req.DocumentID) != "" || strings.TrimSpace(req.PathPrefix) != "" {
		return false
	}
	if len(hits) > 0 && hits[0].SourceType != string(search.SourceFolder) {
		return false
	}
	return len(choices) > 1
}

func compactSearchQueries(values []string) []string {
	seen := map[string]bool{}
	out := []string{}
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value == "" {
			continue
		}
		key := strings.ToLower(value)
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, value)
		if len(out) >= 6 {
			break
		}
	}
	return out
}

func (s *Server) SearchAnswer(w http.ResponseWriter, r *http.Request) {
	var req SearchAnswerRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid request", http.StatusBadRequest)
		return
	}
	if len(req.Hits) == 0 {
		writeJSON(w, http.StatusOK, SearchAnswerResponse{
			Answer:    "没有找到足够证据，无法可靠回答这个问题。",
			Citations: []SearchCitation{},
		})
		return
	}
	citations := make([]SearchCitation, 0, len(req.Hits))
	for _, hit := range req.Hits {
		citations = append(citations, SearchCitation{
			CitationID: hit.CitationID,
			Title:      hit.Title,
			URI:        hit.URI,
			Snippet:    hit.Snippet,
		})
	}
	answer := groundedAnswer(req.Query, citations)
	writeJSON(w, http.StatusOK, SearchAnswerResponse{
		Answer:    answer,
		Citations: citations,
	})
}

func (s *Server) SearchFeedback(w http.ResponseWriter, r *http.Request) {
	store := s.searchService()
	if store == nil {
		http.Error(w, "search store is not configured", http.StatusInternalServerError)
		return
	}
	var req searchFeedbackRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid request", http.StatusBadRequest)
		return
	}
	feedback := search.Feedback{
		QueryLogID: req.QueryLogID,
		CitationID: req.CitationID,
		Rating:     req.Rating,
		Note:       req.Note,
	}
	if strings.TrimSpace(feedback.QueryLogID) == "" || strings.TrimSpace(feedback.Rating) == "" {
		http.Error(w, "query_log_id and rating are required", http.StatusBadRequest)
		return
	}
	recorded, err := store.RecordFeedback(feedback)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"id": recorded.ID, "status": "recorded"})
}

func sourceFromRequest(id string, req searchSourceRequest) search.Source {
	title := strings.TrimSpace(req.Title)
	path := strings.TrimSpace(req.Path)
	if strings.TrimSpace(id) == "" {
		id = search.NewSourceID(req.Type, title, path)
	}
	return search.Source{
		ID:      strings.TrimSpace(id),
		Type:    req.Type,
		Title:   title,
		Path:    path,
		Enabled: req.Enabled,
		Status:  search.SourceStatusIdle,
	}
}

func (s *Server) indexAppSearchSource(ctx context.Context, store *search.Store, source search.Source) (search.IndexResult, error) {
	result := search.IndexResult{}
	now := time.Now().UTC()
	seenURIs := map[string]bool{}
	for _, doc := range s.appSearchDocuments(now) {
		if ctx.Err() != nil {
			return result, ctx.Err()
		}
		seenURIs[doc.URI] = true
		documentID := search.NewSourceID(search.SourceApp, doc.URI, doc.Title)
		document := search.Document{
			ID:          documentID,
			SourceID:    source.ID,
			URI:         doc.URI,
			Title:       doc.Title,
			ContentHash: appContentHash(doc.Content),
			ModifiedAt:  doc.ModifiedAt,
			Metadata:    doc.Metadata,
		}
		if existing, ok, err := store.DocumentBySourceURI(source.ID, doc.URI); err != nil {
			return result, err
		} else if ok && existing.ContentHash == document.ContentHash && existing.ModifiedAt.Equal(document.ModifiedAt) {
			result.SkippedDocuments++
			continue
		}
		chunks := search.ChunkText(documentID, doc.Content)
		if len(chunks) == 0 {
			continue
		}
		if err := store.ReplaceDocument(document, chunks); err != nil {
			return result, err
		}
		result.IndexedDocuments++
		result.IndexedChunks += len(chunks)
	}
	if _, err := store.DeleteDocumentsExcept(source.ID, seenURIs); err != nil {
		return result, err
	}
	source.LastIndexedAt = &now
	source.Status = search.SourceStatusIdle
	if err := store.UpsertSource(source); err != nil {
		return result, err
	}
	return result, nil
}

func (s *Server) deleteSearchDocument(sourceType search.SourceType, uri string) {
	if s == nil || s.searchStore == nil {
		return
	}
	source, ok, err := s.findSearchSource(sourceType, "LazyTool 内部数据", "")
	if err != nil || !ok {
		return
	}
	_, _ = s.searchStore.DeleteDocumentBySourceURI(source.ID, uri)
}

func (s *Server) findSearchSource(sourceType search.SourceType, title, path string) (search.Source, bool, error) {
	if s == nil || s.searchStore == nil {
		return search.Source{}, false, nil
	}
	return s.searchStore.GetSource(search.NewSourceID(sourceType, title, path))
}

type appSearchDocument struct {
	URI        string
	Title      string
	Content    string
	ModifiedAt time.Time
	Metadata   string
}

func (s *Server) appSearchDocuments(now time.Time) []appSearchDocument {
	documents := []appSearchDocument{}
	for _, item := range s.safeAgentKnowledge() {
		documents = append(documents, appSearchDocument{
			URI:        "lazytool://knowledge/" + search.NewSourceID(search.SourceApp, item.Title, item.Content),
			Title:      item.Title,
			Content:    item.Content,
			ModifiedAt: now,
			Metadata:   `{"type":"knowledge"}`,
		})
	}
	documents = append(documents, s.projectStructureDocuments(now)...)
	if s.store != nil {
		if devices, err := s.store.ListDevices(); err == nil {
			for _, device := range devices {
				documents = append(documents, appDeviceDocument(device, now))
			}
		}
		if tasks, err := s.store.ListTaskResults(50); err == nil {
			for _, task := range tasks {
				content := fmt.Sprintf("任务 ID：%s\n状态：%s\n输出：%s", task.TaskID, task.Status, task.Output)
				documents = append(documents, appSearchDocument{
					URI:        "lazytool://tasks/" + task.TaskID,
					Title:      "任务 " + task.TaskID,
					Content:    content,
					ModifiedAt: appTaskTime(task, now),
					Metadata:   `{"type":"task"}`,
				})
			}
		}
	}
	if s.discussionSessions != nil {
		for _, session := range s.discussionSessions.List() {
			documents = append(documents, appDiscussionDocuments(session, now)...)
		}
	}
	return documents
}

func appDeviceDocument(device core.Device, fallback time.Time) appSearchDocument {
	modified := device.LastSeen
	if modified.IsZero() {
		modified = fallback
	}
	meta := parseDeviceMeta(device.Meta)
	var body strings.Builder
	body.WriteString("设备 ID：")
	body.WriteString(device.ID)
	body.WriteString("\n名称：")
	body.WriteString(device.Name)
	body.WriteString("\n平台：")
	body.WriteString(device.Platform)
	body.WriteString("\n状态：")
	body.WriteString(device.Status)
	for _, app := range meta.Apps {
		body.WriteString("\n运行应用：")
		body.WriteString(app.Name)
		if app.BundleID != "" {
			body.WriteString(" bundle:")
			body.WriteString(app.BundleID)
		}
		if app.PID != 0 {
			body.WriteString(fmt.Sprintf(" pid:%d", app.PID))
		}
		if app.IsFront {
			body.WriteString(" 前台应用")
		}
	}
	for _, process := range meta.Processes {
		body.WriteString("\n进程：")
		body.WriteString(process.Name)
		if process.PID != 0 {
			body.WriteString(fmt.Sprintf(" pid:%d", process.PID))
		}
		if process.PPID != 0 {
			body.WriteString(fmt.Sprintf(" ppid:%d", process.PPID))
		}
		if process.Kind != "" {
			body.WriteString(" 类型:")
			body.WriteString(process.Kind)
		}
		if process.Command != "" {
			body.WriteString(" 命令:")
			body.WriteString(process.Command)
		}
		if process.Args != "" {
			body.WriteString(" 参数:")
			body.WriteString(process.Args)
		}
		if process.WorkingDir != "" {
			body.WriteString(" 工作目录:")
			body.WriteString(process.WorkingDir)
		}
		if process.IsAgent {
			body.WriteString(" AI进程 Agent进程")
		}
	}
	return appSearchDocument{
		URI:        "lazytool://devices/" + device.ID,
		Title:      "设备 " + device.Name,
		Content:    body.String(),
		ModifiedAt: modified,
		Metadata:   `{"type":"device"}`,
	}
}

func (s *Server) safeAgentKnowledge() []AgentKnowledgeItem {
	if s == nil || s.store == nil || s.cfg == nil {
		return []AgentKnowledgeItem{
			{Title: "导航页面", Content: "首页、设备、规则、讨论室、任务、设置。"},
			{Title: "应用控制", Content: "支持页面跳转、设置分类、刷新、讨论创建、托管会话启动、进程确认终止。"},
		}
	}
	return s.agentKnowledge()
}

func (s *Server) projectStructureDocuments(now time.Time) []appSearchDocument {
	root := s.projectRoot()
	if root == "" {
		return nil
	}
	groups := map[string][]string{}
	directories := map[string][]string{}
	err := filepath.WalkDir(root, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if entry.IsDir() {
			if path != root && search.ShouldSkipDirName(entry.Name()) {
				return filepath.SkipDir
			}
			return nil
		}
		if !search.IsTextLikePath(path) {
			return nil
		}
		relative, err := filepath.Rel(root, path)
		if err != nil {
			return nil
		}
		relative = filepath.ToSlash(relative)
		top := strings.Split(relative, "/")[0]
		if top == "" {
			return nil
		}
		groups[top] = append(groups[top], relative)
		dir := filepath.ToSlash(filepath.Dir(relative))
		for dir != "." && dir != "" {
			directories[dir] = append(directories[dir], relative)
			parent := filepath.ToSlash(filepath.Dir(dir))
			if parent == dir {
				break
			}
			dir = parent
		}
		return nil
	})
	if err != nil || len(groups) == 0 {
		return nil
	}
	keys := make([]string, 0, len(groups))
	for key := range groups {
		keys = append(keys, key)
	}
	sortStrings(keys)
	documents := make([]appSearchDocument, 0, len(keys))
	for _, key := range keys {
		paths := groups[key]
		sortStrings(paths)
		if len(paths) > 300 {
			paths = paths[:300]
		}
		title := "项目结构 " + key
		documents = append(documents, appSearchDocument{
			URI:        "lazytool://project-structure/" + key,
			Title:      title,
			Content:    strings.Join(append([]string{title}, paths...), "\n"),
			ModifiedAt: now,
			Metadata:   `{"type":"project_structure"}`,
		})
	}
	dirKeys := make([]string, 0, len(directories))
	for key := range directories {
		dirKeys = append(dirKeys, key)
	}
	sortProjectDirectories(dirKeys)
	for _, key := range dirKeys {
		paths := uniqueStrings(directories[key])
		sortStrings(paths)
		if len(paths) > 120 {
			paths = paths[:120]
		}
		title := "项目目录 " + key
		documents = append(documents, appSearchDocument{
			URI:        "lazytool://project-structure/" + key,
			Title:      title,
			Content:    strings.Join(append([]string{title, key}, paths...), "\n"),
			ModifiedAt: now,
			Metadata:   projectDirectoryMetadata(key, len(paths)),
		})
	}
	return documents
}

func (s *Server) projectRoot() string {
	candidates := []string{}
	if s != nil {
		if cfgPath := strings.TrimSpace(s.cfgPath); cfgPath != "" {
			candidates = append(candidates, filepath.Dir(cfgPath))
		}
		if s.cfg != nil && strings.TrimSpace(s.cfg.Server.DataDir) != "" {
			candidates = append(candidates, s.cfg.Server.DataDir)
		}
	}
	if cwd, err := os.Getwd(); err == nil {
		candidates = append(candidates, cwd)
	}
	if exe, err := os.Executable(); err == nil {
		candidates = append(candidates, filepath.Dir(exe))
	}
	for _, candidate := range candidates {
		if root := findProjectRoot(candidate); root != "" {
			return root
		}
	}
	return ""
}

func findProjectRoot(start string) string {
	start = strings.TrimSpace(start)
	if start == "" {
		return ""
	}
	abs, err := filepath.Abs(start)
	if err != nil {
		return ""
	}
	if info, err := os.Stat(abs); err == nil && !info.IsDir() {
		abs = filepath.Dir(abs)
	}
	if root := nearestAncestorWithMarker(abs, ".git"); root != "" {
		return root
	}
	if root := nearestAncestorWithMarker(abs, "go.mod"); root != "" {
		return root
	}
	if root := nearestAncestorWithMarker(abs, "Package.swift"); root != "" {
		return root
	}
	return ""
}

func nearestAncestorWithMarker(start string, marker string) string {
	start = strings.TrimSpace(start)
	if start == "" || strings.TrimSpace(marker) == "" {
		return ""
	}
	abs, err := filepath.Abs(start)
	if err != nil {
		return ""
	}
	for {
		if _, err := os.Stat(filepath.Join(abs, marker)); err == nil {
			return abs
		}
		parent := filepath.Dir(abs)
		if parent == abs {
			return ""
		}
		abs = parent
	}
}

func sortStrings(values []string) {
	sort.SliceStable(values, func(i, j int) bool {
		return values[i] < values[j]
	})
}

func sortProjectDirectories(values []string) {
	sort.SliceStable(values, func(i, j int) bool {
		leftDepth := strings.Count(values[i], "/")
		rightDepth := strings.Count(values[j], "/")
		if leftDepth != rightDepth {
			return leftDepth < rightDepth
		}
		return values[i] < values[j]
	})
}

func projectDirectoryMetadata(relativePath string, size int) string {
	metadata := struct {
		Type         string `json:"type"`
		Kind         string `json:"kind"`
		RelativePath string `json:"relative_path"`
		ParentPath   string `json:"parent_path,omitempty"`
		FileName     string `json:"file_name"`
		Size         int    `json:"size"`
	}{
		Type:         "project_structure",
		Kind:         "folder",
		RelativePath: relativePath,
		ParentPath:   filepath.ToSlash(filepath.Dir(relativePath)),
		FileName:     filepath.Base(relativePath),
		Size:         size,
	}
	if metadata.ParentPath == "." {
		metadata.ParentPath = ""
	}
	raw, _ := json.Marshal(metadata)
	return string(raw)
}

func appDiscussionDocuments(session discussion.DiscussionSession, fallback time.Time) []appSearchDocument {
	modified := session.UpdatedAt
	if modified.IsZero() {
		modified = session.CreatedAt
	}
	if modified.IsZero() {
		modified = fallback
	}
	var body strings.Builder
	body.WriteString("讨论主题：")
	body.WriteString(session.Topic)
	for _, message := range session.Messages {
		body.WriteString("\n")
		body.WriteString(string(message.SenderType))
		body.WriteString("：")
		body.WriteString(message.Content)
	}
	for _, artifact := range session.Artifacts {
		body.WriteString("\n产物 ")
		body.WriteString(string(artifact.Type))
		body.WriteString("：")
		body.WriteString(artifact.Content)
	}
	return []appSearchDocument{{
		URI:        "lazytool://discussions/" + session.ID,
		Title:      "讨论 " + session.Topic,
		Content:    body.String(),
		ModifiedAt: modified,
		Metadata:   `{"type":"discussion"}`,
	}}
}

func appTaskTime(task core.TaskResult, fallback time.Time) time.Time {
	if task.CreatedAt.IsZero() {
		return fallback
	}
	return task.CreatedAt
}

func appContentHash(content string) string {
	sum := sha256.Sum256([]byte(content))
	return hex.EncodeToString(sum[:])
}

func groundedAnswer(query string, citations []SearchCitation) string {
	if len(citations) == 0 {
		return "没有找到足够证据，无法可靠回答这个问题。"
	}
	var b strings.Builder
	b.WriteString("找到了 ")
	b.WriteString(fmt.Sprintf("%d", len(citations)))
	b.WriteString(" 条相关证据，具体来源见下方引用")
	for i := range citations {
		if i > 0 {
			b.WriteString(" ")
		}
		b.WriteString(" [")
		b.WriteString(fmt.Sprintf("%d", i+1))
		b.WriteString("]")
	}
	b.WriteString("。")
	return b.String()
}
