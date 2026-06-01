package api

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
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
	response, err := store.Query(r.Context(), req)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	writeJSON(w, http.StatusOK, response)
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
			{Title: "导航页面", Content: "首页、设备监控、规则管理、讨论室、任务历史、设置。"},
			{Title: "应用控制动作", Content: "可跳转页面、打开设置分类、刷新设备/任务/Agent 会话、进入规则创建、进入新建讨论、按 PID 终止进程、启动托管会话。"},
		}
	}
	return s.agentKnowledge()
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
	b.WriteString("根据已检索到的证据：")
	for i, citation := range citations {
		if i > 0 {
			b.WriteString("；")
		}
		b.WriteString(citation.Snippet)
		b.WriteString(" [")
		b.WriteString(citation.CitationID)
		b.WriteString("]")
	}
	return b.String()
}
