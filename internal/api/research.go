package api

import (
	"context"
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"html"
	"io"
	"mime"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/ruzenie/lazy-tool/internal/config"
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

type llmResearchPlan struct {
	Goal      string            `json:"goal"`
	Questions []string          `json:"questions"`
	Queries   []json.RawMessage `json:"queries"`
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
	SourceWeight float64 `json:"source_weight,omitempty"`
	Language     string  `json:"language,omitempty"`
	Status       string  `json:"status"`
	Reason       string  `json:"reason,omitempty"`
	Snippet      string  `json:"snippet,omitempty"`
	Score        float64 `json:"score"`
	CitationID   int     `json:"citation_id,omitempty"`
	Content      string  `json:"-"`
}

type ResearchConflictReport struct {
	Status            string   `json:"status"`
	AgreementCount    int      `json:"agreement_count"`
	ConflictCount     int      `json:"conflict_count"`
	WeakCount         int      `json:"weak_count"`
	SourceCount       int      `json:"source_count"`
	DomainCount       int      `json:"domain_count"`
	SourceTypes       []string `json:"source_types,omitempty"`
	ConflictingClaims []string `json:"conflicting_claims,omitempty"`
	Notes             []string `json:"notes,omitempty"`
}

type ResearchVerificationReport struct {
	Status                string   `json:"status"`
	SupportedClaims       int      `json:"supported_claims"`
	WeaklySupportedClaims int      `json:"weakly_supported_claims"`
	UnsupportedClaims     int      `json:"unsupported_claims"`
	CitationCount         int      `json:"citation_count"`
	InvalidCitations      []int    `json:"invalid_citations,omitempty"`
	UnusedCitations       []int    `json:"unused_citations,omitempty"`
	EvidenceCount         int      `json:"evidence_count"`
	CoverageRatio         float64  `json:"coverage_ratio"`
	CitationCoverageRatio float64  `json:"citation_coverage_ratio"`
	UnsupportedClaimTexts []string `json:"unsupported_claim_texts,omitempty"`
	WeakClaimTexts        []string `json:"weak_claim_texts,omitempty"`
	Notes                 []string `json:"notes,omitempty"`
}

type ResearchEvidenceQuality struct {
	Reason            string
	ContentLength     int
	MatchedQueryTerms int
}

type ResearchSourcePolicyDecision struct {
	Allowed bool
	Reason  string
}

type ResearchCitationPolicyReport struct {
	InvalidCitations []int
	UnusedCitations  []int
	Notes            []string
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

type ResearchSynthesisRetryResponse struct {
	RunID  string            `json:"run_id"`
	Status ResearchRunStatus `json:"status"`
	Events []ResearchEvent   `json:"events"`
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

type webFetcherClient interface {
	Fetch(ctx context.Context, rawURL string) (fetchedDocument, error)
}

type ResearchTTLCache struct {
	mu     sync.RWMutex
	ttl    time.Duration
	now    func() time.Time
	search map[string]researchSearchCacheEntry
	fetch  map[string]researchFetchCacheEntry
}

type researchSearchCacheEntry struct {
	createdAt time.Time
	results   []webSearchResult
}

type researchFetchCacheEntry struct {
	createdAt time.Time
	doc       fetchedDocument
}

func NewResearchTTLCache(ttl time.Duration) *ResearchTTLCache {
	if ttl <= 0 {
		ttl = 5 * time.Minute
	}
	return &ResearchTTLCache{
		ttl:    ttl,
		now:    time.Now,
		search: map[string]researchSearchCacheEntry{},
		fetch:  map[string]researchFetchCacheEntry{},
	}
}

func (c *ResearchTTLCache) GetSearch(query string, limit int) ([]webSearchResult, bool) {
	if c == nil {
		return nil, false
	}
	key := researchSearchCacheKey(query, limit)
	if key == "" {
		return nil, false
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	entry, ok := c.search[key]
	if !ok || c.expiredLocked(entry.createdAt) {
		if ok {
			delete(c.search, key)
		}
		return nil, false
	}
	return cloneWebSearchResults(entry.results), true
}

func (c *ResearchTTLCache) SetSearch(query string, limit int, results []webSearchResult) {
	if c == nil {
		return
	}
	key := researchSearchCacheKey(query, limit)
	if key == "" {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.search[key] = researchSearchCacheEntry{
		createdAt: c.nowUTCLocked(),
		results:   cloneWebSearchResults(results),
	}
}

func (c *ResearchTTLCache) GetFetch(rawURL string) (fetchedDocument, bool) {
	if c == nil {
		return fetchedDocument{}, false
	}
	key := researchFetchCacheKey(rawURL)
	if key == "" {
		return fetchedDocument{}, false
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	entry, ok := c.fetch[key]
	if !ok || c.expiredLocked(entry.createdAt) {
		if ok {
			delete(c.fetch, key)
		}
		return fetchedDocument{}, false
	}
	return entry.doc, true
}

func (c *ResearchTTLCache) SetFetch(rawURL string, doc fetchedDocument) {
	if c == nil {
		return
	}
	key := researchFetchCacheKey(rawURL)
	if key == "" {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.fetch[key] = researchFetchCacheEntry{
		createdAt: c.nowUTCLocked(),
		doc:       doc,
	}
}

func (c *ResearchTTLCache) expiredLocked(createdAt time.Time) bool {
	return c.nowUTCLocked().Sub(createdAt) > c.ttl
}

func (c *ResearchTTLCache) nowUTCLocked() time.Time {
	if c.now != nil {
		return c.now().UTC()
	}
	return time.Now().UTC()
}

func researchSearchCacheKey(query string, limit int) string {
	query = strings.ToLower(strings.Join(strings.Fields(query), " "))
	if query == "" {
		return ""
	}
	if limit <= 0 {
		limit = 5
	}
	return query + "\x00" + strconv.Itoa(limit)
}

func researchFetchCacheKey(rawURL string) string {
	key := normalizeURLForDedup(rawURL)
	if key != "" {
		return key
	}
	return strings.ToLower(strings.TrimSpace(rawURL))
}

func cloneWebSearchResults(results []webSearchResult) []webSearchResult {
	return append([]webSearchResult(nil), results...)
}

type cachedResearchProvider struct {
	inner webSearchProvider
	cache *ResearchTTLCache
}

func (p cachedResearchProvider) Search(ctx context.Context, query string, limit int) ([]webSearchResult, error) {
	if results, ok := p.cache.GetSearch(query, limit); ok {
		return results, nil
	}
	results, err := p.inner.Search(ctx, query, limit)
	if err != nil {
		return nil, err
	}
	p.cache.SetSearch(query, limit, results)
	return cloneWebSearchResults(results), nil
}

type cachedResearchFetcher struct {
	inner webFetcherClient
	cache *ResearchTTLCache
}

func (f cachedResearchFetcher) Fetch(ctx context.Context, rawURL string) (fetchedDocument, error) {
	if doc, ok := f.cache.GetFetch(rawURL); ok {
		return doc, nil
	}
	doc, err := f.inner.Fetch(ctx, rawURL)
	if err != nil {
		return fetchedDocument{}, err
	}
	f.cache.SetFetch(rawURL, doc)
	return doc, nil
}

type browserRenderClient interface {
	Render(ctx context.Context, rawURL string) (renderedPage, error)
}

type webSearchResult struct {
	Title   string
	URL     string
	Snippet string
}

type duckDuckGoHTMLProvider struct {
	client *http.Client
}

type defaultResearchProvider struct {
	duckDuckGo duckDuckGoHTMLProvider
	arxiv      arxivAtomProvider
	github     githubRepositoryProvider
	providers  []namedWebSearchProvider
}

type namedWebSearchProvider struct {
	name     string
	provider webSearchProvider
}

func (p defaultResearchProvider) Search(ctx context.Context, query string, limit int) ([]webSearchResult, error) {
	if limit <= 0 {
		limit = 5
	}
	providers := p.searchProviders(query)
	results := []webSearchResult{}
	seen := map[string]bool{}
	var lastErr error
	for _, candidate := range providers {
		if len(results) >= limit {
			break
		}
		found, err := candidate.provider.Search(ctx, query, limit-len(results))
		if err != nil {
			lastErr = fmt.Errorf("%s: %w", candidate.name, err)
			continue
		}
		appendUniqueSearchResults(&results, seen, found, limit)
	}
	if len(results) > 0 {
		return results, nil
	}
	if lastErr != nil {
		return nil, lastErr
	}
	return nil, errors.New("no search results")
}

func (p defaultResearchProvider) searchProviders(query string) []namedWebSearchProvider {
	if len(p.providers) > 0 {
		return p.providers
	}
	providers := []namedWebSearchProvider{}
	if shouldUseArxivProvider(query) {
		providers = append(providers, namedWebSearchProvider{name: "arxiv", provider: p.arxiv})
	}
	if shouldUseGitHubProvider(query) {
		providers = append(providers, namedWebSearchProvider{name: "github", provider: p.github})
	}
	providers = append(providers, namedWebSearchProvider{name: "duckduckgo", provider: p.duckDuckGo})
	return providers
}

func appendUniqueSearchResults(out *[]webSearchResult, seen map[string]bool, found []webSearchResult, limit int) {
	for _, result := range found {
		key := normalizeURLForDedup(result.URL)
		if key == "" {
			key = strings.ToLower(strings.TrimSpace(result.URL))
		}
		if key == "" || seen[key] {
			continue
		}
		seen[key] = true
		*out = append(*out, result)
		if len(*out) >= limit {
			return
		}
	}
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

type arxivAtomProvider struct {
	client   *http.Client
	endpoint string
}

type arxivFeed struct {
	Entries []arxivEntry `xml:"entry"`
}

type arxivEntry struct {
	ID      string      `xml:"id"`
	Title   string      `xml:"title"`
	Summary string      `xml:"summary"`
	Links   []arxivLink `xml:"link"`
}

type arxivLink struct {
	Href string `xml:"href,attr"`
	Type string `xml:"type,attr"`
}

func (p arxivAtomProvider) Search(ctx context.Context, query string, limit int) ([]webSearchResult, error) {
	if limit <= 0 {
		limit = 5
	}
	cleanQuery := cleanArxivSearchQuery(query)
	if cleanQuery == "" {
		return nil, errors.New("empty arxiv query")
	}
	endpoint := p.endpoint
	if endpoint == "" {
		endpoint = "https://export.arxiv.org/api/query"
	}
	parsed, err := url.Parse(endpoint)
	if err != nil {
		return nil, err
	}
	params := parsed.Query()
	params.Set("search_query", "all:"+cleanQuery)
	params.Set("start", "0")
	params.Set("max_results", strconv.Itoa(limit))
	parsed.RawQuery = params.Encode()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, parsed.String(), nil)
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
		return nil, fmt.Errorf("arxiv status %d", resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, 2_000_000))
	if err != nil {
		return nil, err
	}
	return parseArxivAtomResults(data, limit)
}

func (p arxivAtomProvider) httpClient() *http.Client {
	if p.client != nil {
		return p.client
	}
	return &http.Client{Timeout: 15 * time.Second}
}

func shouldUseArxivProvider(query string) bool {
	lower := strings.ToLower(query)
	return strings.Contains(lower, "site:arxiv.org") || strings.Contains(lower, "arxiv.org") || strings.Contains(lower, "arxiv")
}

func cleanArxivSearchQuery(query string) string {
	parts := strings.Fields(query)
	kept := []string{}
	for _, part := range parts {
		lower := strings.ToLower(strings.TrimSpace(part))
		if lower == "" || strings.HasPrefix(lower, "site:") || lower == "arxiv" || lower == "arxiv.org" {
			continue
		}
		kept = append(kept, part)
	}
	return strings.TrimSpace(strings.Join(kept, " "))
}

func parseArxivAtomResults(data []byte, limit int) ([]webSearchResult, error) {
	var feed arxivFeed
	if err := xml.Unmarshal(data, &feed); err != nil {
		return nil, err
	}
	results := []webSearchResult{}
	for _, entry := range feed.Entries {
		title := normalizeAtomText(entry.Title)
		resultURL := firstNonEmpty(arxivEntryAbsURL(entry), strings.TrimSpace(entry.ID))
		if title == "" || resultURL == "" {
			continue
		}
		results = append(results, webSearchResult{
			Title:   title,
			URL:     resultURL,
			Snippet: clampResearchText(normalizeAtomText(entry.Summary), 320),
		})
		if len(results) >= limit {
			break
		}
	}
	if len(results) == 0 {
		return nil, errors.New("no arxiv results")
	}
	return results, nil
}

func arxivEntryAbsURL(entry arxivEntry) string {
	for _, link := range entry.Links {
		if strings.Contains(strings.ToLower(link.Type), "html") && strings.TrimSpace(link.Href) != "" {
			return strings.TrimSpace(link.Href)
		}
	}
	return ""
}

func normalizeAtomText(value string) string {
	return strings.TrimSpace(whitespaceRe.ReplaceAllString(value, " "))
}

type githubRepositoryProvider struct {
	client   *http.Client
	endpoint string
}

type githubRepositorySearchResponse struct {
	Items []githubRepositoryItem `json:"items"`
}

type githubRepositoryItem struct {
	FullName        string `json:"full_name"`
	HTMLURL         string `json:"html_url"`
	Description     string `json:"description"`
	Language        string `json:"language"`
	StargazersCount int    `json:"stargazers_count"`
}

func (p githubRepositoryProvider) Search(ctx context.Context, query string, limit int) ([]webSearchResult, error) {
	if limit <= 0 {
		limit = 5
	}
	cleanQuery := cleanGitHubSearchQuery(query)
	if cleanQuery == "" {
		return nil, errors.New("empty github query")
	}
	endpoint := p.endpoint
	if endpoint == "" {
		endpoint = "https://api.github.com/search/repositories"
	}
	parsed, err := url.Parse(endpoint)
	if err != nil {
		return nil, err
	}
	params := parsed.Query()
	params.Set("q", cleanQuery+" in:name,description,readme")
	params.Set("sort", "stars")
	params.Set("order", "desc")
	params.Set("per_page", strconv.Itoa(limit))
	parsed.RawQuery = params.Encode()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, parsed.String(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "LazyTool/0.1 research")
	req.Header.Set("Accept", "application/vnd.github+json")
	resp, err := p.httpClient().Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("github status %d", resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, 2_000_000))
	if err != nil {
		return nil, err
	}
	return parseGitHubRepositoryResults(data, limit)
}

func (p githubRepositoryProvider) httpClient() *http.Client {
	if p.client != nil {
		return p.client
	}
	return &http.Client{Timeout: 15 * time.Second}
}

func shouldUseGitHubProvider(query string) bool {
	lower := strings.ToLower(query)
	return strings.Contains(lower, "site:github.com") || strings.Contains(lower, "github.com") || strings.Contains(lower, "github")
}

func cleanGitHubSearchQuery(query string) string {
	parts := strings.Fields(query)
	kept := []string{}
	for _, part := range parts {
		lower := strings.ToLower(strings.TrimSpace(part))
		if lower == "" || strings.HasPrefix(lower, "site:") || lower == "github" || lower == "github.com" || lower == "repo" || lower == "repository" || lower == "repositories" {
			continue
		}
		kept = append(kept, part)
	}
	return strings.TrimSpace(strings.Join(kept, " "))
}

func parseGitHubRepositoryResults(data []byte, limit int) ([]webSearchResult, error) {
	var response githubRepositorySearchResponse
	if err := json.Unmarshal(data, &response); err != nil {
		return nil, err
	}
	results := []webSearchResult{}
	for _, item := range response.Items {
		title := strings.TrimSpace(item.FullName)
		resultURL := strings.TrimSpace(item.HTMLURL)
		if title == "" || resultURL == "" {
			continue
		}
		snippetParts := []string{}
		if description := strings.TrimSpace(item.Description); description != "" {
			snippetParts = append(snippetParts, description)
		}
		if item.Language != "" {
			snippetParts = append(snippetParts, "Language: "+item.Language)
		}
		if item.StargazersCount > 0 {
			snippetParts = append(snippetParts, fmt.Sprintf("Stars: %d", item.StargazersCount))
		}
		results = append(results, webSearchResult{
			Title:   title,
			URL:     resultURL,
			Snippet: clampResearchText(strings.Join(snippetParts, " | "), 320),
		})
		if len(results) >= limit {
			break
		}
	}
	if len(results) == 0 {
		return nil, errors.New("no github results")
	}
	return results, nil
}

type webFetcher struct {
	client     *http.Client
	renderer   browserRenderClient
	retryDelay time.Duration
}

type renderedPage struct {
	URL     string
	Title   string
	HTML    string
	Text    string
	Snippet string
}

type fetchedDocument struct {
	URL          string
	CanonicalURL string
	Title        string
	Domain       string
	Content      string
	Snippet      string
	StatusCode   int
	ContentType  string
	Language     string
	Rendered     bool
}

func (f webFetcher) Fetch(ctx context.Context, rawURL string) (fetchedDocument, error) {
	parsed, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil || parsed.Scheme == "" || parsed.Host == "" {
		return fetchedDocument{}, errors.New("invalid URL")
	}
	if parsed.Scheme != "http" && parsed.Scheme != "https" {
		return fetchedDocument{}, errors.New("unsupported URL scheme")
	}
	if allowed, err := f.robotsAllows(ctx, parsed); err == nil && !allowed {
		return fetchedDocument{}, errors.New("robots disallow")
	}
	resp, err := f.fetchWithRetry(ctx, parsed.String())
	if err != nil {
		return fetchedDocument{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fetchedDocument{}, fmt.Errorf("status %d", resp.StatusCode)
	}
	contentType := strings.ToLower(resp.Header.Get("Content-Type"))
	data, err := io.ReadAll(io.LimitReader(resp.Body, 1_500_000))
	if err != nil {
		return fetchedDocument{}, err
	}
	isPDF := looksLikePDF(contentType, parsed.Path, data)
	if contentType != "" && !strings.Contains(contentType, "html") && !strings.Contains(contentType, "text/plain") && !isPDF {
		return fetchedDocument{}, errors.New("non-html content")
	}
	finalURL := resp.Request.URL.String()
	finalParsed, _ := url.Parse(finalURL)
	domain := ""
	if finalParsed != nil {
		domain = finalParsed.Hostname()
	}
	normalizedContentType := strings.TrimSpace(strings.Split(contentType, ";")[0])
	if isPDF && normalizedContentType == "" {
		normalizedContentType = "application/pdf"
	}
	body := string(data)
	if hasNoIndexRobotsHeader(resp.Header.Values("X-Robots-Tag")) {
		return fetchedDocument{}, errors.New("noindex content")
	}
	canonicalURL := finalURL
	canonicalParsed := finalParsed
	if !isPDF {
		if htmlHasNoIndexMeta(body) {
			return fetchedDocument{}, errors.New("noindex content")
		}
		if extractedCanonical := extractHTMLCanonicalURL(body, finalURL); extractedCanonical != "" {
			canonicalURL = extractedCanonical
			canonicalParsed, _ = url.Parse(canonicalURL)
		}
	}
	domain = ""
	if canonicalParsed != nil {
		domain = canonicalParsed.Hostname()
	}
	title := ""
	text := ""
	if isPDF {
		title = extractPDFTitle(data)
		text = extractPDFText(data)
	} else {
		title = extractHTMLTitle(body)
		text = extractReadableText(body)
	}
	if len([]rune(text)) < 180 {
		if isPDF {
			return fetchedDocument{}, errors.New("pdf text too short")
		}
		if looksLikeBrowserRenderedPage(body) {
			if f.renderer != nil {
				rendered, renderErr := f.renderer.Render(ctx, finalURL)
				if renderErr != nil {
					return fetchedDocument{}, fmt.Errorf("browser rendering failed: %w", renderErr)
				}
				doc, docErr := fetchedDocumentFromRenderedPage(rawURL, finalURL, finalParsed, normalizedContentType, resp.StatusCode, rendered)
				if docErr == nil {
					return doc, nil
				}
				return fetchedDocument{}, docErr
			}
			return fetchedDocument{}, errors.New("browser rendering required")
		}
		return fetchedDocument{}, errors.New("too short")
	}
	return fetchedDocument{
		URL:          rawURL,
		CanonicalURL: canonicalURL,
		Title:        firstNonEmpty(title, finalParsedHostTitle(canonicalParsed), finalParsedHostTitle(finalParsed)),
		Domain:       domain,
		Content:      text,
		Snippet:      clampResearchText(text, 260),
		StatusCode:   resp.StatusCode,
		ContentType:  normalizedContentType,
		Language:     detectResearchLanguage(text),
	}, nil
}

func fetchedDocumentFromRenderedPage(rawURL, finalURL string, finalParsed *url.URL, contentType string, statusCode int, rendered renderedPage) (fetchedDocument, error) {
	text := strings.TrimSpace(rendered.Text)
	if text == "" && rendered.HTML != "" {
		text = extractReadableText(rendered.HTML)
	}
	if rendered.HTML != "" && htmlHasNoIndexMeta(rendered.HTML) {
		return fetchedDocument{}, errors.New("noindex content")
	}
	if len([]rune(text)) < 180 {
		return fetchedDocument{}, errors.New("rendered content too short")
	}
	canonicalURL := firstNonEmpty(rendered.URL, finalURL)
	canonicalParsed, _ := url.Parse(canonicalURL)
	if rendered.HTML != "" {
		if extractedCanonical := extractHTMLCanonicalURL(rendered.HTML, canonicalURL); extractedCanonical != "" {
			canonicalURL = extractedCanonical
			canonicalParsed, _ = url.Parse(canonicalURL)
		}
	}
	domain := ""
	if canonicalParsed != nil {
		domain = canonicalParsed.Hostname()
	} else if finalParsed != nil {
		domain = finalParsed.Hostname()
	}
	return fetchedDocument{
		URL:          rawURL,
		CanonicalURL: canonicalURL,
		Title:        firstNonEmpty(rendered.Title, extractHTMLTitle(rendered.HTML), finalParsedHostTitle(canonicalParsed), finalParsedHostTitle(finalParsed)),
		Domain:       domain,
		Content:      text,
		Snippet:      firstNonEmpty(rendered.Snippet, clampResearchText(text, 260)),
		StatusCode:   statusCode,
		ContentType:  firstNonEmpty(contentType, "text/html"),
		Language:     detectResearchLanguage(text),
		Rendered:     true,
	}, nil
}

func (f webFetcher) httpClient() *http.Client {
	if f.client != nil {
		return f.client
	}
	return &http.Client{Timeout: 18 * time.Second}
}

func (f webFetcher) fetchWithRetry(ctx context.Context, rawURL string) (*http.Response, error) {
	const maxAttempts = 3
	var lastErr error
	for attempt := 1; attempt <= maxAttempts; attempt++ {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
		if err != nil {
			return nil, err
		}
		req.Header.Set("User-Agent", "LazyTool/0.1 research")
		resp, err := f.httpClient().Do(req)
		if err != nil {
			lastErr = err
			if attempt >= maxAttempts || ctx.Err() != nil {
				break
			}
			if err := f.sleepBeforeRetry(ctx); err != nil {
				return nil, err
			}
			continue
		}
		if isRetryableFetchStatus(resp.StatusCode) {
			statusCode := resp.StatusCode
			resp.Body.Close()
			if attempt >= maxAttempts {
				return nil, fmt.Errorf("status %d after %d attempts", statusCode, attempt)
			}
			if err := f.sleepBeforeRetry(ctx); err != nil {
				return nil, err
			}
			continue
		}
		return resp, nil
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if lastErr != nil {
		return nil, fmt.Errorf("fetch failed after %d attempts: %w", maxAttempts, lastErr)
	}
	return nil, errors.New("fetch failed")
}

func (f webFetcher) sleepBeforeRetry(ctx context.Context) error {
	delay := f.retryDelay
	if delay <= 0 {
		delay = 200 * time.Millisecond
	}
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

func isRetryableFetchStatus(statusCode int) bool {
	return statusCode == http.StatusTooManyRequests || statusCode >= 500
}

func (f webFetcher) robotsAllows(ctx context.Context, target *url.URL) (bool, error) {
	if target == nil || target.Scheme == "" || target.Host == "" {
		return true, nil
	}
	robotsURL := *target
	robotsURL.Path = "/robots.txt"
	robotsURL.RawPath = ""
	robotsURL.RawQuery = ""
	robotsURL.Fragment = ""
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, robotsURL.String(), nil)
	if err != nil {
		return true, err
	}
	req.Header.Set("User-Agent", "LazyTool/0.1 research")
	resp, err := f.httpClient().Do(req)
	if err != nil {
		return true, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return true, nil
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, 256_000))
	if err != nil {
		return true, err
	}
	return robotsAllowsPath(string(data), target.EscapedPath()), nil
}

type robotsRule struct {
	allow   bool
	pattern string
}

func robotsAllowsPath(body, escapedPath string) bool {
	path := strings.TrimSpace(escapedPath)
	if path == "" {
		path = "/"
	}
	rules := parseResearchRobotsRules(body)
	var matched *robotsRule
	for i := range rules {
		rule := rules[i]
		if rule.pattern == "" || !robotsPathMatches(path, rule.pattern) {
			continue
		}
		if matched == nil || len(rule.pattern) > len(matched.pattern) || (len(rule.pattern) == len(matched.pattern) && rule.allow) {
			matched = &rule
		}
	}
	if matched == nil {
		return true
	}
	return matched.allow
}

func parseResearchRobotsRules(body string) []robotsRule {
	lines := strings.Split(body, "\n")
	active := false
	seenDirective := false
	rules := []robotsRule{}
	for _, line := range lines {
		if i := strings.Index(line, "#"); i >= 0 {
			line = line[:i]
		}
		key, value, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		key = strings.ToLower(strings.TrimSpace(key))
		value = strings.TrimSpace(value)
		switch key {
		case "user-agent":
			if seenDirective {
				active = false
			}
			agent := strings.ToLower(value)
			if agent == "*" || strings.Contains(agent, "lazytool") {
				active = true
			}
			seenDirective = false
		case "allow", "disallow":
			seenDirective = true
			if !active {
				continue
			}
			pattern := normalizeRobotsPattern(value)
			if key == "disallow" && pattern == "" {
				continue
			}
			rules = append(rules, robotsRule{allow: key == "allow", pattern: pattern})
		}
	}
	return rules
}

func normalizeRobotsPattern(value string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return ""
	}
	if parsed, err := url.Parse(value); err == nil && parsed.Path != "" {
		value = parsed.EscapedPath()
		if parsed.RawQuery != "" {
			value += "?" + parsed.RawQuery
		}
	}
	if !strings.HasPrefix(value, "/") {
		value = "/" + value
	}
	return value
}

func robotsPathMatches(path, pattern string) bool {
	if pattern == "" {
		return false
	}
	pattern = strings.TrimSuffix(pattern, "$")
	pattern = strings.ReplaceAll(regexp.QuoteMeta(pattern), `\*`, ".*")
	re, err := regexp.Compile("^" + pattern)
	if err != nil {
		return strings.HasPrefix(path, pattern)
	}
	return re.MatchString(path)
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

func (s *Server) RetryResearchSynthesis(w http.ResponseWriter, r *http.Request) {
	runID := chi.URLParam(r, "id")
	store := s.ensureResearchStore()
	run, ok := store.Get(runID)
	if !ok {
		http.Error(w, "research run not found", http.StatusNotFound)
		return
	}
	evidence := researchEvidenceForSynthesisRetry(store, runID)
	if len(evidence) == 0 {
		http.Error(w, "no accepted evidence for synthesis retry", http.StatusBadRequest)
		return
	}
	conflictReport := checkResearchConflicts(evidence)
	created := []ResearchEvent{}
	emit := func(eventType string, payload map[string]any) {
		created = append(created, store.Append(runID, eventType, payload))
	}
	emit("research.synthesis.started", map[string]any{
		"evidence_count": len(evidence),
		"retry":          true,
	})
	answer, verificationReport := s.synthesizeVerifiedResearchAnswer(r.Context(), run.Query, evidence, conflictReport)
	emit("research.answer.delta", map[string]any{"text": answer, "retry": true})
	emit("research.verification.done", map[string]any{
		"status":                  verificationReport.Status,
		"supported_claims":        verificationReport.SupportedClaims,
		"weakly_supported_claims": verificationReport.WeaklySupportedClaims,
		"unsupported":             verificationReport.UnsupportedClaims,
		"citation_count":          verificationReport.CitationCount,
		"invalid_citations":       verificationReport.InvalidCitations,
		"unused_citations":        verificationReport.UnusedCitations,
		"evidence_count":          verificationReport.EvidenceCount,
		"coverage_ratio":          verificationReport.CoverageRatio,
		"citation_coverage_ratio": verificationReport.CitationCoverageRatio,
		"unsupported_claim_texts": verificationReport.UnsupportedClaimTexts,
		"weak_claim_texts":        verificationReport.WeakClaimTexts,
		"notes":                   verificationReport.Notes,
		"retry":                   true,
	})
	completed := time.Now().UTC()
	summary := completedResearchSummary(run.Stats)
	store.Update(runID, func(run *ResearchRun) {
		run.Status = ResearchStatusCompleted
		run.CompletedAt = &completed
		run.Summary = summary
	})
	emit("research.done", map[string]any{
		"answer":   answer,
		"summary":  summary,
		"evidence": evidence,
		"stats":    researchStatsPayload(run.Stats),
		"retry":    true,
	})
	writeJSON(w, http.StatusOK, ResearchSynthesisRetryResponse{
		RunID:  runID,
		Status: ResearchStatusCompleted,
		Events: created,
	})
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
		stats := currentResearchRunStats(store, runID)
		summary := "联网研究失败：" + err.Error()
		store.Update(runID, func(run *ResearchRun) {
			run.Status = ResearchStatusError
			run.CompletedAt = &completed
			run.Summary = summary
		})
		emit("research.error", map[string]any{
			"error":   err.Error(),
			"summary": summary,
			"stats":   researchStatsPayload(stats),
		})
	}

	query := strings.TrimSpace(req.Query)
	budget := defaultResearchBudget(req.BudgetHint)
	ctx, cancel := context.WithTimeout(ctx, budget.Timeout)
	defer cancel()

	emit("research.started", map[string]any{"query": query})
	plan := s.planResearch(ctx, query, budget)
	emit("research.plan.created", map[string]any{
		"plan":               plan,
		"query_count":        len(plan.Queries),
		"max_queries":        budget.MaxQueries,
		"max_search_results": budget.MaxSearchResults,
		"max_fetches":        budget.MaxFetches,
		"max_concurrency":    budget.MaxConcurrency,
		"max_run_seconds":    budget.MaxRunSeconds,
		"max_tokens":         budget.MaxTokens,
		"provider_quota":     budget.ProviderQuota,
	})

	provider := s.webSearchProvider()
	fetcher := s.webFetcher()
	sourcePolicy := s.researchSourcePolicy()
	results := []webSearchResult{}
	seenResultURL := map[string]bool{}
	providerCalls := 0
	for _, planned := range plan.Queries {
		if len(results) >= budget.MaxSearchResults {
			emit("research.query.skipped", map[string]any{
				"query":  planned.Text,
				"reason": "search result budget reached",
			})
			continue
		}
		if providerCalls >= budget.ProviderQuota {
			emit("research.query.skipped", map[string]any{
				"query":  planned.Text,
				"reason": "provider quota reached",
			})
			continue
		}
		if err := ctx.Err(); err != nil {
			cancelledResearchRun(store, runID, emit)
			return
		}
		emit("research.query.started", map[string]any{"query_id": planned.ID, "query": planned.Text})
		providerCalls++
		found, err := provider.Search(ctx, planned.Text, budget.MaxSearchResults-len(results))
		if err != nil {
			emit("research.query.failed", map[string]any{"query": planned.Text, "error": err.Error()})
			continue
		}
		accepted := 0
		for _, result := range found {
			normalized := normalizeURLForDedup(result.URL)
			if normalized == "" {
				emit("research.query.skipped", map[string]any{
					"query":  planned.Text,
					"url":    result.URL,
					"title":  result.Title,
					"reason": "invalid url",
				})
				continue
			}
			if seenResultURL[normalized] {
				emit("research.query.skipped", map[string]any{
					"query":  planned.Text,
					"url":    result.URL,
					"title":  result.Title,
					"reason": "duplicate result",
				})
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
		run.Stats.QueryCount = providerCalls
		run.Stats.SearchResultCount = len(results)
	})

	if len(results) == 0 {
		fail(errors.New("没有获得可用搜索结果"))
		return
	}

	acceptedEvidence := []ResearchEvidence{}
	rejected := 0
	fetchAttempts := 0
	seenContent := map[string]bool{}
	seenContentSignatures := []map[string]bool{}
	acceptedDomainCounts := map[string]int{}
	updateEvidenceStats := func() {
		store.Update(runID, func(run *ResearchRun) {
			run.Stats.FetchCount = fetchAttempts
			run.Stats.AcceptedEvidenceCount = len(acceptedEvidence)
			run.Stats.RejectedEvidenceCount = rejected
		})
	}
	fetchTargets := []webSearchResult{}
	for _, result := range results {
		if len(fetchTargets) >= budget.MaxFetches {
			emit("research.query.skipped", map[string]any{
				"url":    result.URL,
				"title":  result.Title,
				"reason": "fetch budget reached",
			})
			continue
		}
		if err := ctx.Err(); err != nil {
			cancelledResearchRun(store, runID, emit)
			return
		}
		fetchTargets = append(fetchTargets, result)
		emit("research.fetch.started", map[string]any{"url": result.URL, "title": result.Title})
	}
	fetchAttempts = len(fetchTargets)
	updateEvidenceStats()
	fetchedResults := fetchResearchDocuments(ctx, fetcher, fetchTargets, budget.MaxConcurrency)
	if err := ctx.Err(); err != nil {
		cancelledResearchRun(store, runID, emit)
		return
	}
	for _, fetched := range fetchedResults {
		result := fetched.Result
		doc := fetched.Document
		err := fetched.Err
		if err != nil {
			rejected++
			emit("research.fetch.failed", map[string]any{"url": result.URL, "title": result.Title, "error": err.Error()})
			emit("research.evidence.rejected", map[string]any{
				"url":    result.URL,
				"title":  result.Title,
				"reason": err.Error(),
			})
			updateEvidenceStats()
			continue
		}
		fetchURL := firstNonEmpty(doc.CanonicalURL, doc.URL, result.URL)
		fetchTitle := firstNonEmpty(doc.Title, result.Title, doc.Domain, fetchURL)
		emit("research.fetch.done", map[string]any{
			"url":          fetchURL,
			"title":        fetchTitle,
			"status_code":  doc.StatusCode,
			"content_type": doc.ContentType,
			"language":     doc.Language,
			"rendered":     doc.Rendered,
		})
		sourceType := classifyResearchSource(fetchURL)
		sourceWeight := researchSourceWeightWithPolicy(sourceType, sourcePolicy)
		if decision := applyResearchSourcePolicy(fetchURL, sourceType, sourcePolicy); !decision.Allowed {
			rejected++
			emit("research.evidence.rejected", map[string]any{
				"url":           fetchURL,
				"title":         fetchTitle,
				"domain":        doc.Domain,
				"source_type":   sourceType,
				"source_weight": sourceWeight,
				"content_type":  doc.ContentType,
				"language":      doc.Language,
				"rendered":      doc.Rendered,
				"reason":        decision.Reason,
			})
			updateEvidenceStats()
			continue
		}
		contentKey := contentFingerprint(doc.Content)
		if contentKey != "" && seenContent[contentKey] {
			rejected++
			emit("research.evidence.rejected", map[string]any{
				"url":           fetchURL,
				"title":         fetchTitle,
				"domain":        doc.Domain,
				"source_type":   sourceType,
				"source_weight": sourceWeight,
				"content_type":  doc.ContentType,
				"language":      doc.Language,
				"rendered":      doc.Rendered,
				"reason":        "duplicate content",
			})
			updateEvidenceStats()
			continue
		}
		contentSignature := contentSimilaritySignature(doc.Content)
		if duplicateSimilarity := maxContentSimilarity(contentSignature, seenContentSignatures); duplicateSimilarity >= 0.86 {
			rejected++
			emit("research.evidence.rejected", map[string]any{
				"url":                  fetchURL,
				"title":                fetchTitle,
				"domain":               doc.Domain,
				"source_type":          sourceType,
				"source_weight":        sourceWeight,
				"content_type":         doc.ContentType,
				"language":             doc.Language,
				"rendered":             doc.Rendered,
				"reason":               "near duplicate content",
				"duplicate_similarity": duplicateSimilarity,
			})
			updateEvidenceStats()
			continue
		}
		score := scoreResearchEvidenceWithWeight(query, doc, sourceType, sourceWeight)
		acceptedDomainCount := 0
		if doc.Domain != "" {
			acceptedDomainCount = acceptedDomainCounts[doc.Domain]
		}
		quality := assessResearchEvidenceQuality(query, doc, sourceType, score, acceptedDomainCount)
		if quality.Reason != "" {
			rejected++
			emit("research.evidence.rejected", map[string]any{
				"url":                 fetchURL,
				"title":               fetchTitle,
				"domain":              doc.Domain,
				"source_type":         sourceType,
				"source_weight":       sourceWeight,
				"content_type":        doc.ContentType,
				"language":            doc.Language,
				"rendered":            doc.Rendered,
				"score":               score,
				"reason":              quality.Reason,
				"content_length":      quality.ContentLength,
				"matched_query_terms": quality.MatchedQueryTerms,
			})
			updateEvidenceStats()
			continue
		}
		if contentKey != "" {
			seenContent[contentKey] = true
		}
		if len(contentSignature) > 0 {
			seenContentSignatures = append(seenContentSignatures, contentSignature)
		}
		evidence := ResearchEvidence{
			ID:           "ev-" + uuid.NewString(),
			URL:          result.URL,
			CanonicalURL: fetchURL,
			Title:        fetchTitle,
			Domain:       doc.Domain,
			SourceType:   sourceType,
			SourceWeight: sourceWeight,
			Language:     doc.Language,
			Status:       "accepted",
			Reason:       "fetched and extracted readable content",
			Snippet:      firstNonEmpty(doc.Snippet, result.Snippet),
			Score:        score,
			Content:      doc.Content,
		}
		acceptedEvidence = append(acceptedEvidence, evidence)
		if evidence.Domain != "" {
			acceptedDomainCounts[evidence.Domain]++
		}
		emit("research.evidence.accepted", map[string]any{
			"evidence_item":         evidence,
			"url":                   evidence.CanonicalURL,
			"title":                 evidence.Title,
			"domain":                evidence.Domain,
			"source_type":           evidence.SourceType,
			"source_weight":         evidence.SourceWeight,
			"content_type":          doc.ContentType,
			"language":              evidence.Language,
			"rendered":              doc.Rendered,
			"score":                 evidence.Score,
			"content_length":        quality.ContentLength,
			"matched_query_terms":   quality.MatchedQueryTerms,
			"accepted_domain_count": acceptedDomainCounts[evidence.Domain],
		})
		updateEvidenceStats()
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

	conflictReport := checkResearchConflicts(acceptedEvidence)
	emit("research.conflict.checked", map[string]any{
		"status":             conflictReport.Status,
		"agreement_count":    conflictReport.AgreementCount,
		"conflict_count":     conflictReport.ConflictCount,
		"weak_count":         conflictReport.WeakCount,
		"source_count":       conflictReport.SourceCount,
		"domain_count":       conflictReport.DomainCount,
		"source_types":       conflictReport.SourceTypes,
		"conflicting_claims": conflictReport.ConflictingClaims,
		"notes":              conflictReport.Notes,
	})
	emit("research.synthesis.started", map[string]any{"evidence_count": len(acceptedEvidence)})
	answer, verificationReport := s.synthesizeVerifiedResearchAnswer(ctx, query, acceptedEvidence, conflictReport)
	emit("research.answer.delta", map[string]any{"text": answer})
	emit("research.verification.done", map[string]any{
		"status":                  verificationReport.Status,
		"supported_claims":        verificationReport.SupportedClaims,
		"weakly_supported_claims": verificationReport.WeaklySupportedClaims,
		"unsupported":             verificationReport.UnsupportedClaims,
		"citation_count":          verificationReport.CitationCount,
		"invalid_citations":       verificationReport.InvalidCitations,
		"unused_citations":        verificationReport.UnusedCitations,
		"evidence_count":          verificationReport.EvidenceCount,
		"coverage_ratio":          verificationReport.CoverageRatio,
		"citation_coverage_ratio": verificationReport.CitationCoverageRatio,
		"unsupported_claim_texts": verificationReport.UnsupportedClaimTexts,
		"weak_claim_texts":        verificationReport.WeakClaimTexts,
		"notes":                   verificationReport.Notes,
	})
	completed := time.Now().UTC()
	finalStats := ResearchRunStats{
		QueryCount:            providerCalls,
		SearchResultCount:     len(results),
		FetchCount:            fetchAttempts,
		AcceptedEvidenceCount: len(acceptedEvidence),
		RejectedEvidenceCount: rejected,
	}
	summary := completedResearchSummary(finalStats)
	store.Update(runID, func(run *ResearchRun) {
		run.Status = ResearchStatusCompleted
		run.CompletedAt = &completed
		run.Summary = summary
		run.Stats = finalStats
	})
	emit("research.done", map[string]any{
		"answer":   answer,
		"summary":  summary,
		"evidence": acceptedEvidence,
		"stats":    researchStatsPayload(finalStats),
	})
}

func cancelledResearchRun(store *ResearchRunStore, runID string, emit func(string, map[string]any)) {
	completed := time.Now().UTC()
	stats := currentResearchRunStats(store, runID)
	summary := cancelledResearchSummary(stats)
	store.Update(runID, func(run *ResearchRun) {
		run.Status = ResearchStatusCancelled
		run.CompletedAt = &completed
		run.Summary = summary
	})
	emit("research.cancelled", map[string]any{
		"summary": summary,
		"stats":   researchStatsPayload(stats),
	})
}

type researchFetchResult struct {
	Index    int
	Result   webSearchResult
	Document fetchedDocument
	Err      error
}

func fetchResearchDocuments(ctx context.Context, fetcher webFetcherClient, targets []webSearchResult, maxConcurrency int) []researchFetchResult {
	results := make([]researchFetchResult, len(targets))
	for i, target := range targets {
		results[i] = researchFetchResult{Index: i, Result: target}
	}
	if len(targets) == 0 {
		return results
	}
	if maxConcurrency <= 0 {
		maxConcurrency = 1
	}
	if maxConcurrency > len(targets) {
		maxConcurrency = len(targets)
	}

	jobs := make(chan int)
	var wg sync.WaitGroup
	for worker := 0; worker < maxConcurrency; worker++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for index := range jobs {
				if err := ctx.Err(); err != nil {
					results[index].Err = err
					continue
				}
				doc, err := fetcher.Fetch(ctx, targets[index].URL)
				results[index].Document = doc
				results[index].Err = err
			}
		}()
	}
	for index := range targets {
		if err := ctx.Err(); err != nil {
			results[index].Err = err
			continue
		}
		jobs <- index
	}
	close(jobs)
	wg.Wait()
	return results
}

func researchEvidenceForSynthesisRetry(store *ResearchRunStore, runID string) []ResearchEvidence {
	events, ok := store.Events(runID)
	if !ok {
		return nil
	}
	for i := len(events) - 1; i >= 0; i-- {
		event := events[i]
		if event.Type != "research.done" {
			continue
		}
		if evidence, ok := event.Payload["evidence"].([]ResearchEvidence); ok && len(evidence) > 0 {
			return cloneResearchEvidenceWithCitationIDs(evidence)
		}
	}
	evidence := []ResearchEvidence{}
	for _, event := range events {
		if event.Type != "research.evidence.accepted" {
			continue
		}
		if item, ok := event.Payload["evidence_item"].(ResearchEvidence); ok {
			evidence = append(evidence, item)
		}
	}
	sort.SliceStable(evidence, func(i, j int) bool {
		return evidence[i].Score > evidence[j].Score
	})
	return cloneResearchEvidenceWithCitationIDs(evidence)
}

func cloneResearchEvidenceWithCitationIDs(evidence []ResearchEvidence) []ResearchEvidence {
	out := append([]ResearchEvidence(nil), evidence...)
	for i := range out {
		if out[i].CitationID <= 0 {
			out[i].CitationID = i + 1
		}
	}
	return out
}

func currentResearchRunStats(store *ResearchRunStore, runID string) ResearchRunStats {
	run, ok := store.Get(runID)
	if !ok {
		return ResearchRunStats{}
	}
	return run.Stats
}

func researchStatsPayload(stats ResearchRunStats) map[string]any {
	return map[string]any{
		"query_count":             stats.QueryCount,
		"search_result_count":     stats.SearchResultCount,
		"fetch_count":             stats.FetchCount,
		"accepted_evidence_count": stats.AcceptedEvidenceCount,
		"rejected_evidence_count": stats.RejectedEvidenceCount,
	}
}

func completedResearchSummary(stats ResearchRunStats) string {
	return fmt.Sprintf(
		"已完成联网研究：搜索 %d 组 query，发现 %d 条候选，读取 %d 个网页，采纳 %d 个来源，拒绝 %d 个。",
		stats.QueryCount,
		stats.SearchResultCount,
		stats.FetchCount,
		stats.AcceptedEvidenceCount,
		stats.RejectedEvidenceCount,
	)
}

func cancelledResearchSummary(stats ResearchRunStats) string {
	if stats.QueryCount == 0 && stats.FetchCount == 0 && stats.AcceptedEvidenceCount == 0 && stats.RejectedEvidenceCount == 0 {
		return "已取消联网研究。"
	}
	return fmt.Sprintf(
		"已取消联网研究：已搜索 %d 组 query，读取 %d 个网页，采纳 %d 个来源，拒绝 %d 个。",
		stats.QueryCount,
		stats.FetchCount,
		stats.AcceptedEvidenceCount,
		stats.RejectedEvidenceCount,
	)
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
		if hint.MaxConcurrency > 0 {
			budget.MaxConcurrency = min(hint.MaxConcurrency, 6)
		}
		if hint.MaxRunSeconds > 0 {
			budget.MaxRunSeconds = min(hint.MaxRunSeconds, 180)
			budget.Timeout = time.Duration(budget.MaxRunSeconds) * time.Second
		}
		if hint.MaxTokens > 0 {
			budget.MaxTokens = min(hint.MaxTokens, 4000)
		}
		if hint.ProviderQuota > 0 {
			budget.ProviderQuota = min(hint.ProviderQuota, 4)
		}
	}
	return budget
}

func (s *Server) planResearch(ctx context.Context, query string, budget ResearchBudget) ResearchPlan {
	goal := query
	questions := []string{query}
	queries := deterministicResearchQueries(query)
	if llmPlan, ok := s.llmResearchPlan(ctx, query, budget.MaxQueries); ok {
		if strings.TrimSpace(llmPlan.Goal) != "" {
			goal = strings.TrimSpace(llmPlan.Goal)
		}
		if cleanedQuestions := cleanResearchQuestions(llmPlan.Questions); len(cleanedQuestions) > 0 {
			questions = cleanedQuestions
		}
		queries = append(queries, researchPlanQueriesFromRaw(llmPlan.Queries)...)
	}
	queries = dedupeResearchPlanQueries(queries)
	for i := range queries {
		queries[i].ID = "q" + strconv.Itoa(i+1)
	}
	if len(queries) > budget.MaxQueries {
		queries = queries[:budget.MaxQueries]
	}
	return ResearchPlan{
		Goal:      goal,
		Questions: questions,
		Queries:   queries,
		Budget:    budget,
	}
}

func deterministicResearchQueries(query string) []ResearchPlanQuery {
	queries := []ResearchPlanQuery{{Text: query}}
	lower := strings.ToLower(query)
	if wantsAcademicResearch(lower) {
		queries = append(queries,
			ResearchPlanQuery{Text: query + " site:arxiv.org", SourceHint: "paper"},
			ResearchPlanQuery{Text: query + " site:openreview.net", SourceHint: "paper"},
		)
	}
	if wantsGitHubResearch(lower) {
		queries = append(queries,
			ResearchPlanQuery{Text: query + " site:github.com", SourceHint: "github"},
		)
	}
	return queries
}

func wantsAcademicResearch(lower string) bool {
	return containsAny(lower,
		"论文", "学术", "paper", "papers", "arxiv", "openreview", "conference", "survey", "综述",
	)
}

func wantsGitHubResearch(lower string) bool {
	return containsAny(lower,
		"github", "开源", "源码", "repo", "repository", "repositories", "代码实现", "实现项目",
	)
}

func researchQueriesFromTexts(texts []string, sourceHint string) []ResearchPlanQuery {
	queries := []ResearchPlanQuery{}
	for _, text := range texts {
		text = strings.TrimSpace(text)
		if text == "" {
			continue
		}
		queries = append(queries, ResearchPlanQuery{Text: text, SourceHint: sourceHint})
	}
	return queries
}

func cleanResearchQuestions(questions []string) []string {
	out := []string{}
	for _, question := range questions {
		question = strings.TrimSpace(question)
		if question != "" {
			out = append(out, question)
		}
	}
	return out
}

func researchPlanQueriesFromRaw(raw []json.RawMessage) []ResearchPlanQuery {
	queries := []ResearchPlanQuery{}
	for _, item := range raw {
		var text string
		if err := json.Unmarshal(item, &text); err == nil {
			queries = append(queries, researchQueriesFromTexts([]string{text}, "")...)
			continue
		}
		var query ResearchPlanQuery
		if err := json.Unmarshal(item, &query); err != nil {
			continue
		}
		query.ID = ""
		query.Text = strings.TrimSpace(query.Text)
		query.SourceHint = strings.TrimSpace(query.SourceHint)
		if query.Text != "" {
			queries = append(queries, query)
		}
	}
	return queries
}

func dedupeResearchPlanQueries(queries []ResearchPlanQuery) []ResearchPlanQuery {
	out := []ResearchPlanQuery{}
	seen := map[string]int{}
	for _, query := range queries {
		text := strings.TrimSpace(query.Text)
		if text == "" {
			continue
		}
		key := strings.ToLower(text)
		if existing, ok := seen[key]; ok {
			if out[existing].SourceHint == "" && query.SourceHint != "" {
				out[existing].SourceHint = query.SourceHint
			}
			continue
		}
		query.Text = text
		seen[key] = len(out)
		out = append(out, query)
	}
	return out
}

func (s *Server) llmResearchPlan(ctx context.Context, query string, maxQueries int) (llmResearchPlan, bool) {
	s.cfgMu.RLock()
	llmClient := s.llmClient
	var providerName, model string
	if s.cfg != nil {
		providerName, _, model = configuredAgentProvider(s.cfg.Agent, s.cfg.Providers)
	}
	s.cfgMu.RUnlock()
	if llmClient == nil || providerName == "" || model == "" {
		return llmResearchPlan{}, false
	}
	system := `你是 LazyTool 联网研究的查询规划器。只返回 JSON，不要 Markdown。
格式：{"goal":"研究目标","questions":["子问题1","子问题2"],"queries":[{"text":"query1","source_hint":"paper|github|docs|official|product|article|community"}]}
要求：
- 生成适合搜索引擎的短 query。
- 保留用户核心意图。
- 中英文可混合，必要时加入英文术语。
- source_hint 只能使用 paper、github、docs、official、product、article、community 之一；不确定就留空。
- 最多生成 ` + strconv.Itoa(maxQueries) + ` 条。
- 不要回答问题。`
	text, err := llmClient.Chat(ctx, providerName, model, system, "用户问题："+query, 260)
	if err != nil {
		return llmResearchPlan{}, false
	}
	var parsed llmResearchPlan
	if err := json.Unmarshal([]byte(extractJSONObject(text)), &parsed); err != nil {
		return llmResearchPlan{}, false
	}
	return parsed, len(parsed.Queries) > 0 || strings.TrimSpace(parsed.Goal) != "" || len(cleanResearchQuestions(parsed.Questions)) > 0
}

func (s *Server) webSearchProvider() webSearchProvider {
	provider := s.researchProvider
	if provider == nil {
		provider = defaultResearchProvider{}
	}
	return cachedResearchProvider{inner: provider, cache: s.ensureResearchCache()}
}

func (s *Server) webFetcher() webFetcherClient {
	fetcher := s.researchFetcher
	if fetcher == nil {
		fetcher = webFetcher{renderer: s.researchRenderer}
	}
	return cachedResearchFetcher{inner: fetcher, cache: s.ensureResearchCache()}
}

func (s *Server) ensureResearchCache() *ResearchTTLCache {
	if s.researchCache != nil {
		return s.researchCache
	}
	s.researchCacheMu.Lock()
	defer s.researchCacheMu.Unlock()
	if s.researchCache == nil {
		s.researchCache = NewResearchTTLCache(5 * time.Minute)
	}
	return s.researchCache
}

func (s *Server) researchSourcePolicy() config.ResearchSourcePolicyConfig {
	s.cfgMu.RLock()
	defer s.cfgMu.RUnlock()
	if s.cfg == nil {
		return config.ResearchSourcePolicyConfig{}
	}
	policy := s.cfg.Research.SourcePolicy
	policy.AllowDomains = append([]string(nil), policy.AllowDomains...)
	policy.DenyDomains = append([]string(nil), policy.DenyDomains...)
	if len(policy.SourceWeights) > 0 {
		weights := map[string]float64{}
		for sourceType, weight := range policy.SourceWeights {
			weights[strings.ToLower(strings.TrimSpace(sourceType))] = weight
		}
		policy.SourceWeights = weights
	}
	return policy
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

func (s *Server) synthesizeVerifiedResearchAnswer(ctx context.Context, query string, evidence []ResearchEvidence, conflictReport ResearchConflictReport) (string, ResearchVerificationReport) {
	answer := s.synthesizeResearchAnswer(ctx, query, evidence)
	if strings.TrimSpace(answer) == "" {
		answer = fallbackResearchAnswer(query, evidence)
	}
	answer = appendResearchConflictNotice(answer, conflictReport)
	answer, citationReport := applyResearchCitationPolicy(answer, evidence)
	verificationReport := verifyResearchAnswer(answer, evidence)
	verificationReport.InvalidCitations = citationReport.InvalidCitations
	verificationReport.UnusedCitations = citationReport.UnusedCitations
	verificationReport.Notes = append(citationReport.Notes, verificationReport.Notes...)
	if len(verificationReport.InvalidCitations) > 0 && verificationReport.Status == "supported" {
		verificationReport.Status = "citation_policy_warning"
	}
	if verificationReport.UnsupportedClaims > 0 || verificationReport.WeaklySupportedClaims > 0 || len(verificationReport.InvalidCitations) > 0 {
		answer = appendResearchVerificationNotice(answer, verificationReport)
	}
	return answer, verificationReport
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
var htmlMetaTagRe = regexp.MustCompile(`(?is)<meta\b[^>]*>`)
var htmlLinkTagRe = regexp.MustCompile(`(?is)<link\b[^>]*>`)
var htmlAttrRe = regexp.MustCompile(`(?is)([a-zA-Z_:][-a-zA-Z0-9_:.]*)\s*=\s*("([^"]*)"|'([^']*)'|([^\s"'>]+))`)
var pdfTitleRe = regexp.MustCompile(`(?s)/Title\s*\((.*?)\)`)
var pdfStringRe = regexp.MustCompile(`\(([^()\x00-\x08\x0b\x0c\x0e-\x1f]{20,})\)`)

func looksLikeBrowserRenderedPage(body string) bool {
	lower := strings.ToLower(body)
	return containsAny(lower,
		"__next_data__",
		"id=\"root\"",
		"id=\"app\"",
		"id=\"__next\"",
		"data-reactroot",
		"ng-version",
		"ng-app",
		"app-root",
		"window.__initial_state__",
		"webpackjsonp",
		"vite",
		"you need to enable javascript",
		"requires javascript",
	)
}

func looksLikePDF(contentType, path string, data []byte) bool {
	mediaType, _, _ := mime.ParseMediaType(contentType)
	mediaType = strings.ToLower(mediaType)
	if mediaType == "application/pdf" || mediaType == "application/x-pdf" {
		return true
	}
	if strings.HasSuffix(strings.ToLower(path), ".pdf") {
		return true
	}
	return len(data) >= 5 && bytesHasPrefix(data, []byte("%PDF-"))
}

func bytesHasPrefix(data, prefix []byte) bool {
	if len(data) < len(prefix) {
		return false
	}
	for i := range prefix {
		if data[i] != prefix[i] {
			return false
		}
	}
	return true
}

func hasNoIndexRobotsHeader(values []string) bool {
	for _, value := range values {
		if robotsDirectiveHasNoIndex(value) {
			return true
		}
	}
	return false
}

func htmlHasNoIndexMeta(body string) bool {
	for _, tag := range htmlMetaTagRe.FindAllString(body, -1) {
		attrs := htmlTagAttrs(tag)
		name := strings.ToLower(strings.TrimSpace(firstNonEmpty(attrs["name"], attrs["property"])))
		if name != "robots" && name != "googlebot" && name != "bingbot" {
			continue
		}
		if robotsDirectiveHasNoIndex(attrs["content"]) {
			return true
		}
	}
	return false
}

func robotsDirectiveHasNoIndex(value string) bool {
	for _, part := range strings.FieldsFunc(strings.ToLower(value), func(r rune) bool {
		return r == ',' || unicode.IsSpace(r) || r == ';'
	}) {
		if strings.TrimSpace(part) == "noindex" {
			return true
		}
	}
	return false
}

func extractHTMLCanonicalURL(body, baseURL string) string {
	for _, tag := range htmlLinkTagRe.FindAllString(body, -1) {
		attrs := htmlTagAttrs(tag)
		if !htmlRelContains(attrs["rel"], "canonical") {
			continue
		}
		href := strings.TrimSpace(attrs["href"])
		if href == "" {
			continue
		}
		parsedHref, err := url.Parse(html.UnescapeString(href))
		if err != nil {
			continue
		}
		if parsedHref.Scheme != "" && parsedHref.Host != "" {
			if parsedHref.Scheme == "http" || parsedHref.Scheme == "https" {
				return parsedHref.String()
			}
			continue
		}
		base, err := url.Parse(baseURL)
		if err != nil {
			continue
		}
		resolved := base.ResolveReference(parsedHref)
		if resolved.Scheme == "http" || resolved.Scheme == "https" {
			return resolved.String()
		}
	}
	return ""
}

func htmlRelContains(value, wanted string) bool {
	wanted = strings.ToLower(strings.TrimSpace(wanted))
	for _, part := range strings.Fields(strings.ToLower(value)) {
		if strings.TrimSpace(part) == wanted {
			return true
		}
	}
	return false
}

func htmlTagAttrs(tag string) map[string]string {
	attrs := map[string]string{}
	for _, match := range htmlAttrRe.FindAllStringSubmatch(tag, -1) {
		if len(match) < 6 {
			continue
		}
		key := strings.ToLower(strings.TrimSpace(match[1]))
		value := firstNonEmpty(match[3], match[4], match[5])
		if key != "" {
			attrs[key] = html.UnescapeString(strings.TrimSpace(value))
		}
	}
	return attrs
}

func extractPDFTitle(data []byte) string {
	match := pdfTitleRe.FindSubmatch(data)
	if len(match) < 2 {
		return ""
	}
	return cleanPDFString(string(match[1]))
}

func extractPDFText(data []byte) string {
	matches := pdfStringRe.FindAllSubmatch(data, -1)
	if len(matches) == 0 {
		return ""
	}
	seen := map[string]bool{}
	lines := []string{}
	for _, match := range matches {
		if len(match) < 2 {
			continue
		}
		line := cleanPDFString(string(match[1]))
		if len([]rune(line)) < 20 || seen[line] {
			continue
		}
		seen[line] = true
		lines = append(lines, line)
	}
	text := strings.Join(lines, "\n")
	if len(text) > 12000 {
		text = text[:12000]
	}
	return strings.TrimSpace(text)
}

func cleanPDFString(value string) string {
	value = strings.ReplaceAll(value, `\(`, "(")
	value = strings.ReplaceAll(value, `\)`, ")")
	value = strings.ReplaceAll(value, `\\`, `\`)
	value = strings.ReplaceAll(value, `\r`, "\n")
	value = strings.ReplaceAll(value, `\n`, "\n")
	value = whitespaceRe.ReplaceAllString(value, " ")
	return strings.TrimSpace(value)
}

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

func detectResearchLanguage(text string) string {
	text = strings.TrimSpace(text)
	if text == "" {
		return "unknown"
	}
	han := 0
	latin := 0
	otherLetters := 0
	for _, r := range text {
		switch {
		case unicode.In(r, unicode.Han):
			han++
		case r <= unicode.MaxASCII && unicode.IsLetter(r):
			latin++
		case unicode.IsLetter(r):
			otherLetters++
		}
	}
	totalLetters := han + latin + otherLetters
	if totalLetters < 12 {
		return "unknown"
	}
	hanRatio := float64(han) / float64(totalLetters)
	latinRatio := float64(latin) / float64(totalLetters)
	if han >= 8 && latin >= 20 && hanRatio >= 0.15 && latinRatio >= 0.15 {
		return "mixed"
	}
	if han >= 8 && hanRatio >= 0.45 {
		return "zh"
	}
	if latin >= 20 && latinRatio >= 0.65 {
		return "en"
	}
	return "unknown"
}

func classifyResearchSource(rawURL string) string {
	host := ""
	path := ""
	if parsed, err := url.Parse(rawURL); err == nil {
		host = strings.ToLower(parsed.Hostname())
		path = strings.ToLower(parsed.EscapedPath())
	}
	host = strings.TrimPrefix(host, "www.")
	switch {
	case host == "":
		return "article"
	case strings.HasPrefix(host, "docs."),
		strings.Contains(host, ".readthedocs.io"),
		strings.Contains(host, "developer."),
		strings.Contains(host, "learn."),
		strings.Contains(host, "devdocs."),
		strings.HasPrefix(path, "/docs"),
		strings.HasPrefix(path, "/documentation"),
		strings.HasPrefix(path, "/developers"):
		return "docs"
	case researchHostMatches(host, "github.com"):
		return "github"
	case researchHostMatches(host, "arxiv.org"),
		researchHostMatches(host, "openreview.net"),
		researchHostMatches(host, "acm.org"),
		researchHostMatches(host, "ieee.org"),
		researchHostMatches(host, "semanticscholar.org"),
		strings.HasSuffix(host, ".scholar.google.com"):
		return "paper"
	case researchHostMatches(host, "stackoverflow.com"),
		researchHostMatches(host, "reddit.com"),
		researchHostMatches(host, "news.ycombinator.com"),
		researchHostMatches(host, "medium.com"),
		researchHostMatches(host, "dev.to"):
		return "community"
	case researchHostMatches(host, "x.com"),
		researchHostMatches(host, "twitter.com"),
		researchHostMatches(host, "linkedin.com"),
		researchHostMatches(host, "facebook.com"),
		researchHostMatches(host, "youtube.com"):
		return "social"
	default:
		if strings.Count(host, ".") <= 1 {
			return "official"
		}
		return "article"
	}
}

func researchHostMatches(host, domain string) bool {
	return host == domain || strings.HasSuffix(host, "."+domain)
}

func researchSourceWeight(sourceType string) float64 {
	switch sourceType {
	case "official":
		return 0.22
	case "docs":
		return 0.2
	case "paper":
		return 0.18
	case "github":
		return 0.16
	case "community":
		return -0.08
	case "social":
		return -0.14
	default:
		return 0
	}
}

func researchSourceWeightWithPolicy(sourceType string, policy config.ResearchSourcePolicyConfig) float64 {
	sourceType = strings.ToLower(strings.TrimSpace(sourceType))
	if policy.SourceWeights != nil {
		if weight, ok := policy.SourceWeights[sourceType]; ok {
			return weight
		}
	}
	return researchSourceWeight(sourceType)
}

func applyResearchSourcePolicy(rawURL, sourceType string, policy config.ResearchSourcePolicyConfig) ResearchSourcePolicyDecision {
	host := researchURLHost(rawURL)
	if host != "" {
		if researchDomainListMatches(host, policy.DenyDomains) {
			return ResearchSourcePolicyDecision{Allowed: false, Reason: "source policy deny domain"}
		}
		if len(policy.AllowDomains) > 0 && !researchDomainListMatches(host, policy.AllowDomains) {
			return ResearchSourcePolicyDecision{Allowed: false, Reason: "source policy outside allowlist"}
		}
	}
	if policy.BlockUGC && (sourceType == "community" || sourceType == "social") {
		return ResearchSourcePolicyDecision{Allowed: false, Reason: "source policy blocks UGC"}
	}
	return ResearchSourcePolicyDecision{Allowed: true}
}

func researchDomainListMatches(host string, domains []string) bool {
	host = strings.TrimPrefix(strings.ToLower(strings.TrimSpace(host)), "www.")
	for _, domain := range domains {
		domain = strings.TrimPrefix(strings.ToLower(strings.TrimSpace(domain)), "www.")
		if domain != "" && researchHostMatches(host, domain) {
			return true
		}
	}
	return false
}

func researchURLHost(rawURL string) string {
	parsed, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil {
		return ""
	}
	return strings.TrimPrefix(strings.ToLower(parsed.Hostname()), "www.")
}

func scoreResearchEvidence(query string, doc fetchedDocument, sourceType string) float64 {
	return scoreResearchEvidenceWithWeight(query, doc, sourceType, researchSourceWeight(sourceType))
}

func scoreResearchEvidenceWithWeight(query string, doc fetchedDocument, sourceType string, sourceWeight float64) float64 {
	score := 0.5
	lower := strings.ToLower(doc.Title + " " + doc.Domain + " " + doc.Content[:min(len(doc.Content), 500)])
	for _, token := range researchQueryTokens(query) {
		if token != "" && strings.Contains(lower, token) {
			score += 0.04
		}
	}
	score += sourceWeight
	if len(doc.Content) > 1500 {
		score += 0.1
	}
	if len(doc.Content) < 500 {
		score -= 0.06
	}
	if score > 1 {
		score = 1
	}
	if score < 0 {
		score = 0
	}
	return score
}

func assessResearchEvidenceQuality(query string, doc fetchedDocument, sourceType string, score float64, acceptedDomainCount int) ResearchEvidenceQuality {
	quality := ResearchEvidenceQuality{
		ContentLength:     len([]rune(doc.Content)),
		MatchedQueryTerms: countResearchQueryMatches(query, doc),
	}
	if quality.ContentLength < 260 {
		quality.Reason = "content too short after extraction"
		return quality
	}
	if acceptedDomainCount >= 2 && sourceType != "official" && sourceType != "docs" && sourceType != "paper" {
		quality.Reason = "domain diversity limit"
		return quality
	}
	if quality.MatchedQueryTerms == 0 && score < 0.68 {
		quality.Reason = "low query relevance"
		return quality
	}
	if (sourceType == "community" || sourceType == "social") && quality.MatchedQueryTerms <= 1 && score < 0.62 {
		quality.Reason = "weak source with low relevance"
		return quality
	}
	return quality
}

func countResearchQueryMatches(query string, doc fetchedDocument) int {
	haystack := strings.ToLower(doc.Title + " " + doc.Domain + " " + doc.Content)
	matched := 0
	for _, token := range researchQueryTokens(query) {
		if token != "" && strings.Contains(haystack, token) {
			matched++
		}
	}
	return matched
}

func researchQueryTokens(query string) []string {
	query = strings.ToLower(strings.TrimSpace(query))
	if query == "" {
		return nil
	}
	tokens := []string{}
	var b strings.Builder
	currentClass := 0
	flush := func() {
		token := strings.TrimSpace(b.String())
		b.Reset()
		if token == "" {
			currentClass = 0
			return
		}
		tokens = appendResearchQueryToken(tokens, token, currentClass)
		currentClass = 0
	}
	for _, r := range query {
		runeClass := researchQueryRuneClass(r)
		if runeClass == 0 {
			flush()
			continue
		}
		if currentClass != 0 && currentClass != runeClass {
			flush()
		}
		currentClass = runeClass
		b.WriteRune(r)
	}
	flush()
	tokens = uniqueStrings(tokens)
	if len(tokens) > 24 {
		return tokens[:24]
	}
	return tokens
}

func researchQueryRuneClass(r rune) int {
	if unicode.In(r, unicode.Han, unicode.Hiragana, unicode.Katakana, unicode.Hangul) {
		return 2
	}
	if unicode.IsLetter(r) || unicode.IsDigit(r) {
		return 1
	}
	return 0
}

func appendResearchQueryToken(tokens []string, token string, tokenClass int) []string {
	runes := []rune(token)
	if len(runes) < 2 {
		return tokens
	}
	if tokenClass != 2 {
		return append(tokens, token)
	}
	if len(runes) <= 8 {
		tokens = append(tokens, token)
	}
	for i := 0; i+2 <= len(runes); i++ {
		tokens = append(tokens, string(runes[i:i+2]))
	}
	return tokens
}

func checkResearchConflicts(evidence []ResearchEvidence) ResearchConflictReport {
	report := ResearchConflictReport{
		Status:      "agreement_limited",
		SourceCount: len(evidence),
	}
	domains := map[string]bool{}
	sourceTypes := map[string]bool{}
	weak := 0
	for _, item := range evidence {
		if item.Domain != "" {
			domains[item.Domain] = true
		}
		if item.SourceType != "" {
			sourceTypes[item.SourceType] = true
		}
		switch item.SourceType {
		case "community", "social":
			weak++
		}
	}
	report.DomainCount = len(domains)
	report.SourceTypes = sortedMapKeys(sourceTypes)
	report.WeakCount = weak

	if len(evidence) == 0 {
		report.Status = "insufficient_evidence"
		report.Notes = []string{"没有可用于冲突检查的采纳来源。"}
		return report
	}
	if len(evidence) == 1 {
		report.Status = "single_source"
		report.Notes = []string{"只有一个采纳来源，无法交叉验证。"}
		return report
	}
	report.AgreementCount = len(evidence)
	report.ConflictingClaims = researchConflictingClaims(evidence)
	report.ConflictCount = len(report.ConflictingClaims)
	if report.DomainCount < 2 {
		report.Status = "single_domain"
		report.Notes = append(report.Notes, "采纳来源集中在同一域名，交叉验证有限。")
	}
	if weak > 0 {
		report.Notes = append(report.Notes, fmt.Sprintf("包含 %d 个社区或社交来源，需要降低证据权重。", weak))
	}
	if report.ConflictCount > 0 {
		report.Status = "conflicting_evidence"
		report.Notes = append(report.Notes, fmt.Sprintf("检测到 %d 组来源之间的相反证据。", report.ConflictCount))
	} else if report.DomainCount >= 2 && weak == 0 {
		report.Status = "no_obvious_conflict"
		report.Notes = []string{"采纳来源覆盖多个域名，未检测到明显来源风险。"}
	}
	return report
}

type researchPolarityObservation struct {
	Polarity   string
	CitationID int
	Title      string
	Sentence   string
	Tokens     map[string]bool
}

func researchConflictingClaims(evidence []ResearchEvidence) []string {
	observations := []researchPolarityObservation{}
	for _, item := range evidence {
		body := strings.TrimSpace(firstNonEmpty(item.Content, item.Snippet, item.Title))
		if body == "" {
			continue
		}
		for _, sentence := range splitResearchEvidenceSentences(body) {
			polarity := detectResearchClaimPolarity(sentence)
			if polarity == "" {
				continue
			}
			tokens := researchClaimTopicTokens(sentence)
			if len(tokens) < 2 {
				continue
			}
			observations = append(observations, researchPolarityObservation{
				Polarity:   polarity,
				CitationID: item.CitationID,
				Title:      item.Title,
				Sentence:   sentence,
				Tokens:     tokens,
			})
		}
	}

	claims := []string{}
	seen := map[string]bool{}
	for i := 0; i < len(observations); i++ {
		for j := i + 1; j < len(observations); j++ {
			left := observations[i]
			right := observations[j]
			if left.Polarity == right.Polarity || sameResearchEvidenceSource(left, right) {
				continue
			}
			overlap, similarity := researchTokenOverlap(left.Tokens, right.Tokens)
			if overlap < 2 || similarity < 0.55 {
				continue
			}
			key := researchConflictPairKey(left, right)
			if seen[key] {
				continue
			}
			seen[key] = true
			claims = append(claims, formatResearchConflictingClaim(left, right))
			if len(claims) >= 5 {
				return claims
			}
		}
	}
	return claims
}

func splitResearchEvidenceSentences(content string) []string {
	content = whitespaceRe.ReplaceAllString(strings.TrimSpace(content), " ")
	if content == "" {
		return nil
	}
	parts := regexp.MustCompile(`[。！？!?；;]+|\.\s+`).Split(content, -1)
	sentences := []string{}
	for _, part := range parts {
		part = strings.TrimSpace(part)
		if len([]rune(part)) < 12 {
			continue
		}
		sentences = append(sentences, part)
		if len(sentences) >= 80 {
			break
		}
	}
	return sentences
}

func detectResearchClaimPolarity(sentence string) string {
	lower := strings.ToLower(sentence)
	masked := lower
	hasNegative := false
	for _, phrase := range researchNegativeClaimPhrases {
		if strings.Contains(lower, phrase) {
			hasNegative = true
			masked = strings.ReplaceAll(masked, phrase, " ")
		}
	}
	hasPositive := false
	for _, phrase := range researchPositiveClaimPhrases {
		if strings.Contains(masked, phrase) {
			hasPositive = true
			break
		}
	}
	if hasNegative && !hasPositive {
		return "negative"
	}
	if hasPositive && !hasNegative {
		return "positive"
	}
	return ""
}

func researchClaimTopicTokens(sentence string) map[string]bool {
	lower := strings.ToLower(sentence)
	lower = citationRefRe.ReplaceAllString(lower, " ")
	lower = regexp.MustCompile(`https?://\S+`).ReplaceAllString(lower, " ")
	for _, phrase := range append(append([]string{}, researchNegativeClaimPhrases...), researchPositiveClaimPhrases...) {
		lower = strings.ReplaceAll(lower, phrase, " ")
	}
	tokens := map[string]bool{}
	for _, token := range researchQueryTokens(lower) {
		token = strings.TrimSpace(token)
		if token == "" || researchClaimStopTokens[token] {
			continue
		}
		if isLatinResearchToken(token) && len(token) < 3 {
			continue
		}
		tokens[token] = true
	}
	return tokens
}

func isLatinResearchToken(token string) bool {
	for _, r := range token {
		if r > 127 {
			return false
		}
	}
	return true
}

func sameResearchEvidenceSource(left, right researchPolarityObservation) bool {
	if left.CitationID > 0 && right.CitationID > 0 {
		return left.CitationID == right.CitationID
	}
	return left.Title != "" && left.Title == right.Title
}

func researchTokenOverlap(left, right map[string]bool) (int, float64) {
	if len(left) == 0 || len(right) == 0 {
		return 0, 0
	}
	overlap := 0
	for token := range left {
		if right[token] {
			overlap++
		}
	}
	union := len(left) + len(right) - overlap
	if union <= 0 {
		return overlap, 0
	}
	return overlap, float64(overlap) / float64(union)
}

func researchConflictPairKey(left, right researchPolarityObservation) string {
	a := clampResearchText(left.Sentence, 80)
	b := clampResearchText(right.Sentence, 80)
	if a > b {
		a, b = b, a
	}
	return a + "\n" + b
}

func formatResearchConflictingClaim(left, right researchPolarityObservation) string {
	return fmt.Sprintf("%s：%s；%s：%s",
		firstNonEmpty(left.Title, fmt.Sprintf("[%d]", left.CitationID)),
		clampResearchText(left.Sentence, 120),
		firstNonEmpty(right.Title, fmt.Sprintf("[%d]", right.CitationID)),
		clampResearchText(right.Sentence, 120),
	)
}

var researchNegativeClaimPhrases = []string{
	"not supported",
	"does not support",
	"do not support",
	"unsupported",
	"not compatible",
	"incompatible",
	"not allowed",
	"not recommended",
	"not feasible",
	"not possible",
	"cannot",
	"can't",
	"fails",
	"failed",
	"failure",
	"forbidden",
	"prohibited",
	"不支持",
	"无法支持",
	"不兼容",
	"不可行",
	"不可用",
	"不能",
	"无法",
	"失败",
	"禁止",
	"不允许",
	"不推荐",
}

var researchPositiveClaimPhrases = []string{
	"supported",
	"supports",
	"compatible",
	"works",
	"allowed",
	"recommended",
	"feasible",
	"possible",
	"can",
	"succeeds",
	"successful",
	"available",
	"enabled",
	"支持",
	"兼容",
	"可行",
	"可用",
	"可以",
	"成功",
	"允许",
	"推荐",
}

var researchClaimStopTokens = map[string]bool{
	"a": true, "an": true, "and": true, "are": true, "as": true, "at": true, "be": true, "but": true,
	"by": true, "for": true, "from": true, "in": true, "into": true, "is": true, "it": true, "of": true,
	"on": true, "or": true, "that": true, "the": true, "this": true, "to": true, "with": true,
	"without": true, "when": true, "where": true, "while": true,
	"not": true, "support": true, "supported": true, "supports": true, "unsupported": true, "works": true,
	"fails": true, "failed": true, "allowed": true, "recommended": true, "feasible": true, "possible": true,
	"支持": true, "不支持": true, "可行": true, "不可行": true, "成功": true, "失败": true,
	"允许": true, "禁止": true, "推荐": true, "不推荐": true, "可以": true, "不能": true, "无法": true,
}

func verifyResearchAnswer(answer string, evidence []ResearchEvidence) ResearchVerificationReport {
	report := ResearchVerificationReport{
		Status:        "supported",
		EvidenceCount: len(evidence),
	}
	if strings.TrimSpace(answer) == "" {
		report.Status = "empty_answer"
		report.Notes = []string{"最终答案为空，无法校验证据覆盖。"}
		return report
	}
	validCitations := map[int]bool{}
	for _, item := range evidence {
		if item.CitationID > 0 {
			validCitations[item.CitationID] = true
		}
	}
	evidenceByCitation := map[int]ResearchEvidence{}
	for _, item := range evidence {
		if item.CitationID > 0 {
			evidenceByCitation[item.CitationID] = item
		}
	}
	used := map[int]bool{}
	for _, match := range citationRefRe.FindAllStringSubmatch(answer, -1) {
		if len(match) < 2 {
			continue
		}
		citationID, err := strconv.Atoi(match[1])
		if err == nil && validCitations[citationID] {
			used[citationID] = true
		}
	}
	report.CitationCount = len(used)
	if len(evidence) > 0 {
		report.CitationCoverageRatio = float64(report.CitationCount) / float64(len(evidence))
	}
	claimChecks := checkResearchAnswerClaims(answer, evidenceByCitation)
	for _, claim := range claimChecks {
		switch claim.Status {
		case "supported":
			report.SupportedClaims++
		case "weak":
			report.WeaklySupportedClaims++
			report.WeakClaimTexts = append(report.WeakClaimTexts, claim.Text)
		default:
			report.UnsupportedClaims++
			report.UnsupportedClaimTexts = append(report.UnsupportedClaimTexts, claim.Text)
		}
	}
	totalClaims := report.SupportedClaims + report.WeaklySupportedClaims + report.UnsupportedClaims
	if totalClaims > 0 {
		report.CoverageRatio = float64(report.SupportedClaims) / float64(totalClaims)
	}
	if report.CitationCount == 0 {
		report.Status = "missing_citations"
		report.Notes = []string{"最终答案没有检测到有效 citation，需要人工复核。"}
		return report
	}
	if report.UnsupportedClaims > 0 {
		report.Status = "unsupported_claims"
		report.Notes = []string{fmt.Sprintf("检测到 %d 条没有有效证据支撑的结论。", report.UnsupportedClaims)}
		return report
	}
	if report.WeaklySupportedClaims > 0 {
		report.Status = "weak_support"
		report.Notes = []string{fmt.Sprintf("检测到 %d 条引用主题与证据正文匹配较弱的结论。", report.WeaklySupportedClaims)}
		return report
	}
	report.Notes = []string{"最终答案中的引用能匹配已采纳来源。"}
	return report
}

var citationRefRe = regexp.MustCompile(`\[(\d+)\]`)

func applyResearchCitationPolicy(answer string, evidence []ResearchEvidence) (string, ResearchCitationPolicyReport) {
	validCitations := map[int]bool{}
	for _, item := range evidence {
		if item.CitationID > 0 {
			validCitations[item.CitationID] = true
		}
	}
	usedCitations := map[int]bool{}
	invalidCitations := map[int]bool{}
	cleaned := citationRefRe.ReplaceAllStringFunc(answer, func(match string) string {
		parts := citationRefRe.FindStringSubmatch(match)
		if len(parts) < 2 {
			return match
		}
		citationID, err := strconv.Atoi(parts[1])
		if err != nil {
			return match
		}
		if validCitations[citationID] {
			usedCitations[citationID] = true
			return match
		}
		invalidCitations[citationID] = true
		return ""
	})
	cleaned = cleanupResearchCitationSpacing(cleaned)

	report := ResearchCitationPolicyReport{
		InvalidCitations: sortedIntSet(invalidCitations),
	}
	unused := map[int]bool{}
	for citationID := range validCitations {
		if !usedCitations[citationID] {
			unused[citationID] = true
		}
	}
	report.UnusedCitations = sortedIntSet(unused)
	if len(report.InvalidCitations) > 0 {
		report.Notes = append(report.Notes, fmt.Sprintf("已移除 %d 个无效 citation。", len(report.InvalidCitations)))
	}
	if len(report.UnusedCitations) > 0 {
		report.Notes = append(report.Notes, fmt.Sprintf("%d 个采纳来源未被最终答案引用。", len(report.UnusedCitations)))
	}
	return cleaned, report
}

func cleanupResearchCitationSpacing(answer string) string {
	lines := strings.Split(answer, "\n")
	for i, line := range lines {
		line = regexp.MustCompile(`[ \t]{2,}`).ReplaceAllString(line, " ")
		line = strings.ReplaceAll(line, " 。", "。")
		line = strings.ReplaceAll(line, " ，", "，")
		line = strings.ReplaceAll(line, " .", ".")
		line = strings.ReplaceAll(line, " ,", ",")
		lines[i] = strings.TrimRight(line, " \t")
	}
	return strings.TrimSpace(strings.Join(lines, "\n"))
}

func appendResearchVerificationNotice(answer string, report ResearchVerificationReport) string {
	notes := []string{}
	if len(report.InvalidCitations) > 0 {
		notes = append(notes, fmt.Sprintf("已移除无效引用 ID %s。", formatCitationIDs(report.InvalidCitations)))
	}
	if report.UnsupportedClaims > 0 {
		notes = append(notes, fmt.Sprintf("%d 条结论缺少证据支撑，已在过程校验中标记。", report.UnsupportedClaims))
	}
	if report.WeaklySupportedClaims > 0 {
		notes = append(notes, fmt.Sprintf("%d 条结论证据匹配较弱，需复核。", report.WeaklySupportedClaims))
	}
	if len(notes) == 0 {
		return strings.TrimSpace(answer)
	}
	return strings.TrimSpace(answer) + "\n\n证据校验提示：" + strings.Join(notes, " ")
}

func appendResearchConflictNotice(answer string, report ResearchConflictReport) string {
	answer = strings.TrimSpace(answer)
	if report.ConflictCount <= 0 {
		return answer
	}
	notice := fmt.Sprintf("证据冲突提示：检测到 %d 组相互矛盾证据，最终结论需要按不确定处理。", report.ConflictCount)
	if len(report.ConflictingClaims) > 0 {
		notice += " " + clampResearchText(strings.Join(report.ConflictingClaims, "；"), 260)
	}
	if answer == "" {
		return notice
	}
	if strings.Contains(answer, "证据冲突提示") {
		return answer
	}
	return answer + "\n\n" + notice
}

func formatCitationIDs(values []int) string {
	parts := []string{}
	for _, value := range values {
		parts = append(parts, strconv.Itoa(value))
	}
	return strings.Join(parts, ", ")
}

func sortedIntSet(values map[int]bool) []int {
	out := []int{}
	for value := range values {
		out = append(out, value)
	}
	sort.Ints(out)
	return out
}

type researchAnswerClaimCheck struct {
	Text      string
	Status    string
	Citations []int
}

func checkResearchAnswerClaims(answer string, evidenceByCitation map[int]ResearchEvidence) []researchAnswerClaimCheck {
	checks := []researchAnswerClaimCheck{}
	for _, line := range strings.Split(answer, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "来源") || strings.HasPrefix(strings.ToLower(line), "sources") {
			continue
		}
		if strings.HasPrefix(line, "[") {
			continue
		}
		if isResearchVerifierProcessLine(line) {
			continue
		}
		if len([]rune(line)) < 12 {
			continue
		}
		checks = append(checks, checkResearchAnswerClaim(line, evidenceByCitation))
	}
	if len(checks) == 0 && strings.TrimSpace(answer) != "" {
		checks = append(checks, researchAnswerClaimCheck{Text: clampResearchText(answer, 180), Status: "unsupported"})
	}
	return checks
}

func isResearchVerifierProcessLine(line string) bool {
	line = strings.TrimSpace(line)
	return strings.Contains(line, "已完成联网检索") ||
		strings.Contains(line, "当前没有可用模型进行深度综合") ||
		strings.Contains(line, "证据冲突提示") ||
		strings.Contains(strings.ToLower(line), "completed online research")
}

func checkResearchAnswerClaim(line string, evidenceByCitation map[int]ResearchEvidence) researchAnswerClaimCheck {
	citations := researchLineCitationIDs(line, evidenceByCitation)
	check := researchAnswerClaimCheck{
		Text:      clampResearchText(stripResearchCitations(line), 180),
		Status:    "unsupported",
		Citations: citations,
	}
	if len(citations) == 0 {
		return check
	}
	claimTokens := researchClaimTopicTokens(line)
	if len(claimTokens) == 0 {
		check.Status = "weak"
		return check
	}
	bestOverlap := 0
	bestSimilarity := 0.0
	for _, citationID := range citations {
		item := evidenceByCitation[citationID]
		evidenceTokens := researchClaimTopicTokens(item.Title + " " + item.Snippet + " " + item.Content)
		overlap, similarity := researchTokenOverlap(claimTokens, evidenceTokens)
		if overlap > bestOverlap || (overlap == bestOverlap && similarity > bestSimilarity) {
			bestOverlap = overlap
			bestSimilarity = similarity
		}
	}
	switch {
	case bestOverlap >= 3 || (bestOverlap >= 2 && bestSimilarity >= 0.18):
		check.Status = "supported"
	case bestOverlap >= 1:
		check.Status = "weak"
	default:
		check.Status = "unsupported"
	}
	return check
}

func researchLineCitationIDs(line string, evidenceByCitation map[int]ResearchEvidence) []int {
	citations := []int{}
	for _, match := range citationRefRe.FindAllStringSubmatch(line, -1) {
		if len(match) < 2 {
			continue
		}
		citationID, err := strconv.Atoi(match[1])
		if err == nil {
			if _, ok := evidenceByCitation[citationID]; ok {
				citations = append(citations, citationID)
			}
		}
	}
	return uniqueInts(citations)
}

func stripResearchCitations(line string) string {
	line = citationRefRe.ReplaceAllString(line, " ")
	return strings.TrimSpace(whitespaceRe.ReplaceAllString(line, " "))
}

func uniqueInts(values []int) []int {
	seen := map[int]bool{}
	out := []int{}
	for _, value := range values {
		if seen[value] {
			continue
		}
		seen[value] = true
		out = append(out, value)
	}
	return out
}

func sortedMapKeys(values map[string]bool) []string {
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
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

func contentSimilaritySignature(content string) map[string]bool {
	content = strings.ToLower(strings.TrimSpace(content))
	if content == "" {
		return nil
	}
	signature := map[string]bool{}
	var b strings.Builder
	currentClass := 0
	processed := 0
	flush := func() {
		token := strings.TrimSpace(b.String())
		b.Reset()
		if token == "" {
			currentClass = 0
			return
		}
		appendContentSignatureToken(signature, token, currentClass)
		currentClass = 0
	}
	for _, r := range content {
		if processed >= 6000 {
			break
		}
		processed++
		runeClass := researchQueryRuneClass(r)
		if runeClass == 0 {
			flush()
			continue
		}
		if currentClass != 0 && currentClass != runeClass {
			flush()
		}
		currentClass = runeClass
		b.WriteRune(r)
	}
	flush()
	return signature
}

func appendContentSignatureToken(signature map[string]bool, token string, tokenClass int) {
	runes := []rune(token)
	if tokenClass == 2 {
		if len(runes) < 2 {
			return
		}
		for i := 0; i+2 <= len(runes); i++ {
			signature[string(runes[i:i+2])] = true
		}
		return
	}
	if len(runes) < 4 || researchContentStopWords[token] {
		return
	}
	signature[token] = true
}

var researchContentStopWords = map[string]bool{
	"about": true, "after": true, "also": true, "from": true, "have": true, "into": true, "that": true,
	"their": true, "there": true, "this": true, "with": true, "without": true,
}

func maxContentSimilarity(signature map[string]bool, seen []map[string]bool) float64 {
	if len(signature) < 8 {
		return 0
	}
	maxSimilarity := 0.0
	for _, existing := range seen {
		if len(existing) < 8 {
			continue
		}
		similarity := contentSignatureSimilarity(signature, existing)
		if similarity > maxSimilarity {
			maxSimilarity = similarity
		}
	}
	return maxSimilarity
}

func contentSignatureSimilarity(a, b map[string]bool) float64 {
	if len(a) == 0 || len(b) == 0 {
		return 0
	}
	intersection := 0
	for token := range a {
		if b[token] {
			intersection++
		}
	}
	union := len(a) + len(b) - intersection
	if union == 0 {
		return 0
	}
	return float64(intersection) / float64(union)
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
