package api

import (
	"bytes"
	"context"
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"github.com/ruzenie/lazy-tool/internal/agentapi"
	"html"
	"io"
	"mime"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode"

	"github.com/google/uuid"
	"github.com/ruzenie/lazy-tool/internal/config"
	"github.com/ruzenie/lazy-tool/internal/researchrun"
)

type ResearchPlan struct {
	Goal      string              `json:"goal"`
	Questions []string            `json:"questions"`
	Queries   []ResearchPlanQuery `json:"queries"`
	Budget    researchrun.Budget  `json:"budget"`
}

type ResearchPlanQuery struct {
	ID         string `json:"id"`
	Text       string `json:"text"`
	SourceHint string `json:"source_hint,omitempty"`
}

type llmResearchPlan struct {
	Goal         string            `json:"goal"`
	Questions    []string          `json:"questions"`
	Queries      []json.RawMessage `json:"queries"`
	EnglishQuery string            `json:"english_query"`
}

type ResearchEvidence struct {
	ID              string   `json:"id"`
	URL             string   `json:"url"`
	CanonicalURL    string   `json:"canonical_url,omitempty"`
	Title           string   `json:"title"`
	Domain          string   `json:"domain"`
	SourceType      string   `json:"source_type"`
	SourceWeight    float64  `json:"source_weight,omitempty"`
	Language        string   `json:"language,omitempty"`
	Status          string   `json:"status"`
	Reason          string   `json:"reason,omitempty"`
	Snippet         string   `json:"snippet,omitempty"`
	SearchProviders []string `json:"search_providers,omitempty"`
	Score           float64  `json:"score"`
	CitationID      int      `json:"citation_id,omitempty"`
	Content         string   `json:"-"`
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

type ResearchRunStore struct {
	mu      sync.RWMutex
	runs    map[string]*researchRunState
	counter uint64
	path    string
}

type researchRunState struct {
	run      researchrun.Run
	events   []researchrun.Event
	done     chan struct{}
	cancel   context.CancelFunc
	cancelMu sync.Mutex
}

func NewResearchRunStore() *ResearchRunStore {
	return &ResearchRunStore{runs: map[string]*researchRunState{}}
}

func NewPersistentResearchRunStore(path string) (*ResearchRunStore, error) {
	store := NewResearchRunStore()
	store.path = strings.TrimSpace(path)
	if store.path == "" {
		return store, nil
	}
	data, err := os.ReadFile(store.path)
	if err != nil {
		if os.IsNotExist(err) {
			return store, nil
		}
		return nil, err
	}
	var snapshot researchRunStoreSnapshot
	if err := json.Unmarshal(data, &snapshot); err != nil {
		return nil, err
	}
	maxSequence := snapshot.Counter
	now := time.Now().UTC()
	for _, item := range snapshot.Runs {
		run := item.Run
		if strings.TrimSpace(run.ID) == "" {
			continue
		}
		events := append([]researchrun.Event(nil), item.Events...)
		for _, event := range events {
			if event.Sequence > maxSequence {
				maxSequence = event.Sequence
			}
		}
		done := researchRunHasTerminalEvent(events)
		if !done {
			maxSequence++
			run.Status = researchrun.StatusError
			run.CompletedAt = &now
			run.Summary = "联网研究已中断：服务重启后无法继续未完成的联网搜索。"
			events = append(events, researchrun.Event{
				ID:        "evt-" + uuid.NewString(),
				RunID:     run.ID,
				Type:      "research.error",
				CreatedAt: now,
				Sequence:  maxSequence,
				Payload: map[string]any{
					"error":   "research interrupted by server restart",
					"reason":  "server_restart",
					"summary": run.Summary,
					"stats":   researchStatsPayload(run.Stats),
				},
			})
			done = true
		}
		state := &researchRunState{
			run:    run,
			events: events,
			done:   make(chan struct{}),
		}
		if done {
			close(state.done)
		}
		store.runs[run.ID] = state
	}
	atomic.StoreUint64(&store.counter, maxSequence)
	_ = store.saveLocked()
	return store, nil
}

type researchRunStoreSnapshot struct {
	Counter uint64                       `json:"counter"`
	Runs    []persistentResearchRunState `json:"runs"`
}

type persistentResearchRunState struct {
	Run    researchrun.Run     `json:"run"`
	Events []researchrun.Event `json:"events"`
}

func (s *ResearchRunStore) Create(req researchrun.CreateRequest) researchrun.Run {
	now := time.Now().UTC()
	run := researchrun.Run{
		ID:        "research-run-" + uuid.NewString(),
		SessionID: strings.TrimSpace(req.SessionID),
		MessageID: strings.TrimSpace(req.MessageID),
		Query:     strings.TrimSpace(req.Query),
		Status:    researchrun.StatusQueued,
		Mode:      "network_research",
		StartedAt: now,
	}
	state := &researchRunState{
		run:    run,
		events: []researchrun.Event{},
		done:   make(chan struct{}),
	}
	s.mu.Lock()
	s.runs[run.ID] = state
	_ = s.saveLocked()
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

func (s *ResearchRunStore) Get(runID string) (researchrun.Run, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	state, ok := s.runs[runID]
	if !ok {
		return researchrun.Run{}, false
	}
	return state.run, true
}

func (s *ResearchRunStore) Events(runID string) ([]researchrun.Event, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	state, ok := s.runs[runID]
	if !ok {
		return nil, false
	}
	events := append([]researchrun.Event(nil), state.events...)
	return events, true
}

func (s *ResearchRunStore) Wait(runID string, after uint64, ctx context.Context) ([]researchrun.Event, bool) {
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

func (s *ResearchRunStore) EventsAfter(runID string, after uint64) ([]researchrun.Event, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	state, ok := s.runs[runID]
	if !ok {
		return nil, false
	}
	out := []researchrun.Event{}
	for _, event := range state.events {
		if event.Sequence > after {
			out = append(out, event)
		}
	}
	return out, true
}

func (s *ResearchRunStore) Append(runID, eventType string, payload map[string]any) researchrun.Event {
	event := researchrun.Event{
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
		_ = s.saveLocked()
	}
	s.mu.Unlock()
	return event
}

func (s *ResearchRunStore) Update(runID string, update func(*researchrun.Run)) {
	s.mu.Lock()
	if state, ok := s.runs[runID]; ok {
		update(&state.run)
		_ = s.saveLocked()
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

func (s *ResearchRunStore) saveLocked() error {
	if strings.TrimSpace(s.path) == "" {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(s.path), 0o755); err != nil {
		return err
	}
	snapshot := researchRunStoreSnapshot{
		Counter: atomic.LoadUint64(&s.counter),
		Runs:    make([]persistentResearchRunState, 0, len(s.runs)),
	}
	for _, state := range s.runs {
		snapshot.Runs = append(snapshot.Runs, persistentResearchRunState{
			Run:    state.run,
			Events: append([]researchrun.Event(nil), state.events...),
		})
	}
	sort.SliceStable(snapshot.Runs, func(i, j int) bool {
		return snapshot.Runs[i].Run.StartedAt.After(snapshot.Runs[j].Run.StartedAt)
	})
	data, err := json.MarshalIndent(snapshot, "", "  ")
	if err != nil {
		return err
	}
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, s.path)
}

func researchRunHasTerminalEvent(events []researchrun.Event) bool {
	for _, event := range events {
		if researchRunEventIsTerminal(event.Type) {
			return true
		}
	}
	return false
}

func researchRunEventIsTerminal(eventType string) bool {
	return eventType == "research.done" || eventType == "research.cancelled" || eventType == "research.error"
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
	Title     string
	URL       string
	Snippet   string
	Providers []string
}

type duckDuckGoHTMLProvider struct {
	client *http.Client
}

type bingHTMLProvider struct {
	client *http.Client
}

type wikipediaProvider struct {
	client   *http.Client
	endpoint string
	language string
}

type stackExchangeProvider struct {
	client   *http.Client
	endpoint string
	site     string
}

type hackerNewsAlgoliaProvider struct {
	client   *http.Client
	endpoint string
}

type semanticScholarProvider struct {
	client   *http.Client
	endpoint string
}

type openAlexProvider struct {
	client   *http.Client
	endpoint string
}

type crossrefProvider struct {
	client   *http.Client
	endpoint string
}

type europePMCProvider struct {
	client   *http.Client
	endpoint string
}

type gitLabProjectProvider struct {
	client   *http.Client
	endpoint string
}

type npmPackageProvider struct {
	client   *http.Client
	endpoint string
}

type cratesPackageProvider struct {
	client   *http.Client
	endpoint string
}

type mavenCentralProvider struct {
	client   *http.Client
	endpoint string
}

type openAIWebSearchProvider struct {
	client          *http.Client
	baseURL         string
	apiKey          string
	model           string
	capabilityCache *openAIWebSearchCapabilityCache
}

type deepSeekWebSearchProvider struct {
	client          *http.Client
	baseURL         string
	apiKey          string
	model           string
	capabilityCache *openAIWebSearchCapabilityCache
}

type defaultResearchProvider struct {
	duckDuckGo  duckDuckGoHTMLProvider
	bing        bingHTMLProvider
	wikipedia   wikipediaProvider
	stackEx     stackExchangeProvider
	hackerNews  hackerNewsAlgoliaProvider
	semantic    semanticScholarProvider
	openAlex    openAlexProvider
	crossref    crossrefProvider
	pubmed      europePMCProvider
	gitlab      gitLabProjectProvider
	npm         npmPackageProvider
	crates      cratesPackageProvider
	maven       mavenCentralProvider
	arxiv       arxivAtomProvider
	github      githubRepositoryProvider
	brave       braveSearchAPIProvider
	serpAPI     serpAPISearchProvider
	googleCSE   googleCustomSearchProvider
	openAIWeb   openAIWebSearchProvider
	deepSeekWeb deepSeekWebSearchProvider
	searxng     []searxNGProvider
	providers   []namedWebSearchProvider
}

type namedWebSearchProvider struct {
	name     string
	provider webSearchProvider
}

type providerSearchResponse struct {
	index   int
	name    string
	results []webSearchResult
	err     error
}

type searchResultAggregate struct {
	result        webSearchResult
	providers     map[string]bool
	firstProvider int
	firstPosition int
}

func (p defaultResearchProvider) Search(ctx context.Context, query string, limit int) ([]webSearchResult, error) {
	if limit <= 0 {
		limit = 5
	}
	providers := p.searchProviders(query)
	if len(providers) == 0 {
		return nil, errors.New("no search providers configured")
	}
	responses := make(chan providerSearchResponse, len(providers))
	for providerIndex, candidate := range providers {
		providerIndex := providerIndex
		candidate := candidate
		go func() {
			found, err := candidate.provider.Search(ctx, query, maxResearchProviderLimit(limit))
			responses <- providerSearchResponse{index: providerIndex, name: candidate.name, results: found, err: err}
		}()
	}
	collected := make([]providerSearchResponse, len(providers))
	for range providers {
		response := <-responses
		if response.index >= 0 && response.index < len(collected) {
			collected[response.index] = response
		}
	}
	results := crossValidatedSearchResults(collected, limit)
	if len(results) > 0 {
		return results, nil
	}
	var lastErr error
	for i := len(collected) - 1; i >= 0; i-- {
		if collected[i].err != nil {
			lastErr = fmt.Errorf("%s: %w", collected[i].name, collected[i].err)
			break
		}
	}
	if lastErr != nil {
		return nil, lastErr
	}
	return nil, errors.New("no search results")
}

func (p defaultResearchProvider) searchProviders(query string) []namedWebSearchProvider {
	if len(p.providers) > 0 {
		return researchProvidersForQuery(p.providers, query)
	}
	providers := []namedWebSearchProvider{}
	providers = append(providers, namedWebSearchProvider{name: "bing", provider: p.bing})
	providers = append(providers, namedWebSearchProvider{name: "duckduckgo", provider: p.duckDuckGo})
	providers = append(providers, namedWebSearchProvider{name: "wikipedia", provider: p.wikipedia})
	providers = append(providers, namedWebSearchProvider{name: "stackexchange", provider: p.stackEx})
	providers = append(providers, namedWebSearchProvider{name: "hackernews", provider: p.hackerNews})
	providers = append(providers, namedWebSearchProvider{name: "semantic_scholar", provider: p.semantic})
	providers = append(providers, namedWebSearchProvider{name: "openalex", provider: p.openAlex})
	providers = append(providers, namedWebSearchProvider{name: "crossref", provider: p.crossref})
	providers = append(providers, namedWebSearchProvider{name: "pubmed", provider: p.pubmed})
	providers = append(providers, namedWebSearchProvider{name: "github", provider: p.github})
	providers = append(providers, namedWebSearchProvider{name: "gitlab", provider: p.gitlab})
	providers = append(providers, namedWebSearchProvider{name: "npm", provider: p.npm})
	providers = append(providers, namedWebSearchProvider{name: "crates", provider: p.crates})
	providers = append(providers, namedWebSearchProvider{name: "maven", provider: p.maven})
	providers = append(providers, namedWebSearchProvider{name: "arxiv", provider: p.arxiv})
	for i, provider := range p.searxng {
		name := "searxng"
		if len(p.searxng) > 1 {
			name = fmt.Sprintf("searxng_%d", i+1)
		}
		providers = append(providers, namedWebSearchProvider{name: name, provider: provider})
	}
	if p.brave.apiKey != "" {
		providers = append(providers, namedWebSearchProvider{name: "brave", provider: p.brave})
	}
	if p.serpAPI.apiKey != "" {
		providers = append(providers, namedWebSearchProvider{name: "serpapi", provider: p.serpAPI})
	}
	if p.googleCSE.apiKey != "" && p.googleCSE.cx != "" {
		providers = append(providers, namedWebSearchProvider{name: "google_cse", provider: p.googleCSE})
	}
	return researchProvidersForQuery(providers, query)
}

func researchProvidersForQuery(providers []namedWebSearchProvider, query string) []namedWebSearchProvider {
	if len(providers) == 0 {
		return nil
	}
	lower := strings.ToLower(strings.TrimSpace(query))
	out := []namedWebSearchProvider{}
	for _, provider := range providers {
		if researchProviderMatchesQuery(provider.name, lower) {
			out = append(out, provider)
		}
	}
	if len(out) > 0 {
		return out
	}
	return providers
}

func researchProviderMatchesQuery(name, lowerQuery string) bool {
	name = strings.ToLower(strings.TrimSpace(name))
	switch {
	case strings.HasPrefix(name, "searxng"):
		return true
	}
	switch name {
	case "bing", "duckduckgo", "wikipedia", "wikipedia_en", "wikipedia_zh", "brave", "serpapi", "google_cse", "openai_web_search", "deepseek_web_search":
		return true
	case "stackoverflow", "stackexchange", "hackernews":
		return wantsTechnicalResearch(lowerQuery)
	case "semantic_scholar", "openalex", "crossref", "arxiv":
		return wantsAcademicResearch(lowerQuery)
	case "pubmed":
		return wantsMedicalResearch(lowerQuery)
	case "github", "gitlab":
		return wantsGitHubResearch(lowerQuery) || wantsNamedOpenSourceProjectResearch(lowerQuery)
	case "npm", "crates", "maven":
		return wantsPackageResearch(lowerQuery)
	default:
		return true
	}
}

func maxResearchProviderLimit(limit int) int {
	if limit <= 0 {
		return 5
	}
	if limit < 5 {
		return 5
	}
	if limit > 10 {
		return limit
	}
	return limit + 3
}

func crossValidatedSearchResults(responses []providerSearchResponse, limit int) []webSearchResult {
	domainProviders := map[string]map[string]bool{}
	aggregates := map[string]*searchResultAggregate{}
	for providerIndex, response := range responses {
		providerName := strings.TrimSpace(response.name)
		if providerName == "" {
			providerName = fmt.Sprintf("provider_%d", providerIndex+1)
		}
		for position, result := range response.results {
			result.URL = strings.TrimSpace(result.URL)
			if result.URL == "" {
				continue
			}
			key := normalizeURLForDedup(result.URL)
			if key == "" {
				key = strings.ToLower(result.URL)
			}
			agg, ok := aggregates[key]
			if !ok {
				agg = &searchResultAggregate{
					result:        result,
					providers:     map[string]bool{},
					firstProvider: providerIndex,
					firstPosition: position,
				}
				aggregates[key] = agg
			}
			agg.providers[providerName] = true
			if strings.TrimSpace(agg.result.Title) == "" {
				agg.result.Title = strings.TrimSpace(result.Title)
			}
			if strings.TrimSpace(agg.result.Snippet) == "" {
				agg.result.Snippet = strings.TrimSpace(result.Snippet)
			}
			domain := normalizedResearchResultDomain(result.URL)
			if domain != "" {
				if domainProviders[domain] == nil {
					domainProviders[domain] = map[string]bool{}
				}
				domainProviders[domain][providerName] = true
			}
		}
	}
	ranked := make([]*searchResultAggregate, 0, len(aggregates))
	for _, agg := range aggregates {
		agg.result.Providers = sortedResearchProviderNames(agg.providers)
		ranked = append(ranked, agg)
	}
	sort.SliceStable(ranked, func(i, j int) bool {
		left := searchValidationScore(ranked[i], domainProviders)
		right := searchValidationScore(ranked[j], domainProviders)
		if left != right {
			return left > right
		}
		if ranked[i].firstProvider != ranked[j].firstProvider {
			return ranked[i].firstProvider < ranked[j].firstProvider
		}
		return ranked[i].firstPosition < ranked[j].firstPosition
	})
	out := make([]webSearchResult, 0, len(ranked))
	for _, agg := range ranked {
		out = append(out, agg.result)
		if len(out) >= limit {
			break
		}
	}
	return out
}

func searchValidationScore(agg *searchResultAggregate, domainProviders map[string]map[string]bool) int {
	return len(agg.providers)*100 + len(domainProviders[normalizedResearchResultDomain(agg.result.URL)])*20 - agg.firstPosition
}

func sortedResearchProviderNames(providers map[string]bool) []string {
	out := make([]string, 0, len(providers))
	for provider := range providers {
		out = append(out, provider)
	}
	sort.Strings(out)
	return out
}

func normalizedResearchResultDomain(rawURL string) string {
	parsed, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil {
		return ""
	}
	domain := strings.ToLower(parsed.Hostname())
	return strings.TrimPrefix(domain, "www.")
}

func (p defaultResearchProvider) legacySearchProviders(query string) []namedWebSearchProvider {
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
	setResearchSearchHeaders(req)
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

func (p bingHTMLProvider) Search(ctx context.Context, query string, limit int) ([]webSearchResult, error) {
	if limit <= 0 {
		limit = 5
	}
	endpoint := "https://www.bing.com/search?q=" + url.QueryEscape(query)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, err
	}
	setResearchSearchHeaders(req)
	resp, err := p.httpClient().Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("bing status %d", resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, 2_000_000))
	if err != nil {
		return nil, err
	}
	results := parseBingHTMLResults(string(data), limit)
	if len(results) == 0 {
		return nil, errors.New("no bing results")
	}
	return results, nil
}

func (p bingHTMLProvider) httpClient() *http.Client {
	if p.client != nil {
		return p.client
	}
	return &http.Client{Timeout: 15 * time.Second}
}

func setResearchSearchHeaders(req *http.Request) {
	req.Header.Set("User-Agent", "Mozilla/5.0 (Macintosh; Intel Mac OS X 14_0) AppleWebKit/537.36 (KHTML, like Gecko) LazyTool/0.1 Safari/537.36")
	if req.Header.Get("Accept") == "" {
		req.Header.Set("Accept", "text/html,application/xhtml+xml,application/xml;q=0.9,application/json;q=0.8,*/*;q=0.7")
	}
	if req.Header.Get("Accept-Language") == "" {
		req.Header.Set("Accept-Language", "zh-CN,zh;q=0.9,en;q=0.8")
	}
}

func parseBingHTMLResults(body string, limit int) []webSearchResult {
	results := []webSearchResult{}
	blockRe := regexp.MustCompile(`(?is)<li[^>]+class="[^"]*\bb_algo\b[^"]*"[^>]*>(.*?)</li>`)
	linkRe := regexp.MustCompile(`(?is)<h2[^>]*>\s*<a[^>]+href=("([^"]*)"|'([^']*)'|([^\s"'>]+))[^>]*>(.*?)</a>`)
	snippetRe := regexp.MustCompile(`(?is)<p[^>]*>(.*?)</p>`)
	blocks := blockRe.FindAllStringSubmatch(body, -1)
	for _, block := range blocks {
		link := linkRe.FindStringSubmatch(block[1])
		if len(link) == 0 {
			continue
		}
		rawURL := html.UnescapeString(firstNonEmpty(link[2], link[3], link[4]))
		title := cleanHTMLText(link[5])
		if strings.HasPrefix(strings.ToLower(rawURL), "javascript:") || strings.Contains(rawURL, "bing.com/ck/a") {
			continue
		}
		snippet := ""
		if snippetMatch := snippetRe.FindStringSubmatch(block[1]); len(snippetMatch) > 0 {
			snippet = cleanHTMLText(snippetMatch[1])
		}
		rawURL = strings.TrimSpace(rawURL)
		if title == "" || rawURL == "" {
			continue
		}
		results = append(results, webSearchResult{Title: title, URL: rawURL, Snippet: clampResearchText(snippet, 320)})
		if len(results) >= limit {
			break
		}
	}
	return results
}

type wikipediaSearchResponse struct {
	Query struct {
		Search []wikipediaSearchItem `json:"search"`
	} `json:"query"`
}

type wikipediaSearchItem struct {
	Title   string `json:"title"`
	Snippet string `json:"snippet"`
}

func (p wikipediaProvider) Search(ctx context.Context, query string, limit int) ([]webSearchResult, error) {
	if limit <= 0 {
		limit = 5
	}
	endpoint := strings.TrimSpace(p.endpoint)
	language := strings.ToLower(strings.TrimSpace(p.language))
	if language == "" {
		language = "en"
	}
	if endpoint == "" {
		endpoint = "https://" + language + ".wikipedia.org/w/api.php"
	}
	parsed, err := url.Parse(endpoint)
	if err != nil {
		return nil, err
	}
	params := parsed.Query()
	params.Set("action", "query")
	params.Set("format", "json")
	params.Set("list", "search")
	params.Set("srlimit", strconv.Itoa(limit))
	params.Set("srsearch", query)
	parsed.RawQuery = params.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, parsed.String(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	setResearchSearchHeaders(req)
	resp, err := p.httpClient().Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("wikipedia status %d", resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, 2_000_000))
	if err != nil {
		return nil, err
	}
	return parseWikipediaResults(data, language, limit)
}

func (p wikipediaProvider) httpClient() *http.Client {
	if p.client != nil {
		return p.client
	}
	return &http.Client{Timeout: 15 * time.Second}
}

func parseWikipediaResults(data []byte, language string, limit int) ([]webSearchResult, error) {
	var response wikipediaSearchResponse
	if err := json.Unmarshal(data, &response); err != nil {
		return nil, err
	}
	language = strings.ToLower(strings.TrimSpace(language))
	if language == "" {
		language = "en"
	}
	results := []webSearchResult{}
	for _, item := range response.Query.Search {
		title := strings.TrimSpace(item.Title)
		if title == "" {
			continue
		}
		pathTitle := strings.ReplaceAll(title, " ", "_")
		resultURL := "https://" + language + ".wikipedia.org/wiki/" + url.PathEscape(pathTitle)
		results = append(results, webSearchResult{
			Title:   title + " - Wikipedia",
			URL:     resultURL,
			Snippet: clampResearchText(cleanHTMLText(item.Snippet), 320),
		})
		if len(results) >= limit {
			break
		}
	}
	if len(results) == 0 {
		return nil, errors.New("no wikipedia results")
	}
	return results, nil
}

type stackExchangeSearchResponse struct {
	Items []stackExchangeSearchItem `json:"items"`
}

type stackExchangeSearchItem struct {
	Title       string   `json:"title"`
	Link        string   `json:"link"`
	Tags        []string `json:"tags"`
	Score       int      `json:"score"`
	AnswerCount int      `json:"answer_count"`
	IsAnswered  bool     `json:"is_answered"`
}

func (p stackExchangeProvider) Search(ctx context.Context, query string, limit int) ([]webSearchResult, error) {
	if limit <= 0 {
		limit = 5
	}
	endpoint := strings.TrimSpace(p.endpoint)
	if endpoint == "" {
		endpoint = "https://api.stackexchange.com/2.3/search/advanced"
	}
	site := strings.TrimSpace(p.site)
	if site == "" {
		site = "stackoverflow"
	}
	parsed, err := url.Parse(endpoint)
	if err != nil {
		return nil, err
	}
	params := parsed.Query()
	params.Set("order", "desc")
	params.Set("sort", "relevance")
	params.Set("site", site)
	params.Set("pagesize", strconv.Itoa(limit))
	params.Set("q", query)
	parsed.RawQuery = params.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, parsed.String(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	setResearchSearchHeaders(req)
	resp, err := p.httpClient().Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("stackexchange status %d", resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, 2_000_000))
	if err != nil {
		return nil, err
	}
	return parseStackExchangeResults(data, limit)
}

func (p stackExchangeProvider) httpClient() *http.Client {
	if p.client != nil {
		return p.client
	}
	return &http.Client{Timeout: 15 * time.Second}
}

func parseStackExchangeResults(data []byte, limit int) ([]webSearchResult, error) {
	var response stackExchangeSearchResponse
	if err := json.Unmarshal(data, &response); err != nil {
		return nil, err
	}
	results := []webSearchResult{}
	for _, item := range response.Items {
		title := cleanHTMLText(item.Title)
		resultURL := strings.TrimSpace(item.Link)
		if title == "" || resultURL == "" {
			continue
		}
		details := []string{}
		if len(item.Tags) > 0 {
			details = append(details, "Tags: "+strings.Join(item.Tags, ", "))
		}
		if item.AnswerCount > 0 {
			details = append(details, fmt.Sprintf("Answers: %d", item.AnswerCount))
		}
		if item.Score != 0 {
			details = append(details, fmt.Sprintf("Score: %d", item.Score))
		}
		if item.IsAnswered {
			details = append(details, "Answered")
		}
		results = append(results, webSearchResult{Title: title, URL: resultURL, Snippet: clampResearchText(strings.Join(details, " | "), 320)})
		if len(results) >= limit {
			break
		}
	}
	if len(results) == 0 {
		return nil, errors.New("no stackexchange results")
	}
	return results, nil
}

type hackerNewsAlgoliaResponse struct {
	Hits []hackerNewsAlgoliaHit `json:"hits"`
}

type hackerNewsAlgoliaHit struct {
	Title       string `json:"title"`
	URL         string `json:"url"`
	StoryTitle  string `json:"story_title"`
	StoryURL    string `json:"story_url"`
	ObjectID    string `json:"objectID"`
	Author      string `json:"author"`
	Points      int    `json:"points"`
	NumComments int    `json:"num_comments"`
}

func (p hackerNewsAlgoliaProvider) Search(ctx context.Context, query string, limit int) ([]webSearchResult, error) {
	if limit <= 0 {
		limit = 5
	}
	endpoint := strings.TrimSpace(p.endpoint)
	if endpoint == "" {
		endpoint = "https://hn.algolia.com/api/v1/search"
	}
	parsed, err := url.Parse(endpoint)
	if err != nil {
		return nil, err
	}
	params := parsed.Query()
	params.Set("query", query)
	params.Set("tags", "story")
	params.Set("hitsPerPage", strconv.Itoa(limit))
	parsed.RawQuery = params.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, parsed.String(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	setResearchSearchHeaders(req)
	resp, err := p.httpClient().Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("hackernews status %d", resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, 2_000_000))
	if err != nil {
		return nil, err
	}
	return parseHackerNewsAlgoliaResults(data, limit)
}

func (p hackerNewsAlgoliaProvider) httpClient() *http.Client {
	if p.client != nil {
		return p.client
	}
	return &http.Client{Timeout: 15 * time.Second}
}

func parseHackerNewsAlgoliaResults(data []byte, limit int) ([]webSearchResult, error) {
	var response hackerNewsAlgoliaResponse
	if err := json.Unmarshal(data, &response); err != nil {
		return nil, err
	}
	results := []webSearchResult{}
	for _, item := range response.Hits {
		title := firstNonEmpty(item.Title, item.StoryTitle)
		resultURL := firstNonEmpty(item.URL, item.StoryURL)
		if resultURL == "" && strings.TrimSpace(item.ObjectID) != "" {
			resultURL = "https://news.ycombinator.com/item?id=" + strings.TrimSpace(item.ObjectID)
		}
		title = cleanHTMLText(title)
		resultURL = strings.TrimSpace(resultURL)
		if title == "" || resultURL == "" {
			continue
		}
		details := []string{"Hacker News"}
		if item.Author != "" {
			details = append(details, "Author: "+item.Author)
		}
		if item.Points > 0 {
			details = append(details, fmt.Sprintf("Points: %d", item.Points))
		}
		if item.NumComments > 0 {
			details = append(details, fmt.Sprintf("Comments: %d", item.NumComments))
		}
		results = append(results, webSearchResult{Title: title, URL: resultURL, Snippet: clampResearchText(strings.Join(details, " | "), 320)})
		if len(results) >= limit {
			break
		}
	}
	if len(results) == 0 {
		return nil, errors.New("no hackernews results")
	}
	return results, nil
}

type semanticScholarResponse struct {
	Data []semanticScholarPaper `json:"data"`
}

type semanticScholarPaper struct {
	Title         string                  `json:"title"`
	URL           string                  `json:"url"`
	Abstract      string                  `json:"abstract"`
	Year          int                     `json:"year"`
	Venue         string                  `json:"venue"`
	CitationCount int                     `json:"citationCount"`
	Authors       []semanticScholarAuthor `json:"authors"`
}

type semanticScholarAuthor struct {
	Name string `json:"name"`
}

func (p semanticScholarProvider) Search(ctx context.Context, query string, limit int) ([]webSearchResult, error) {
	if limit <= 0 {
		limit = 5
	}
	endpoint := strings.TrimSpace(p.endpoint)
	if endpoint == "" {
		endpoint = "https://api.semanticscholar.org/graph/v1/paper/search"
	}
	parsed, err := url.Parse(endpoint)
	if err != nil {
		return nil, err
	}
	params := parsed.Query()
	params.Set("query", query)
	params.Set("limit", strconv.Itoa(limit))
	params.Set("fields", "title,url,abstract,year,venue,citationCount,authors")
	parsed.RawQuery = params.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, parsed.String(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	setResearchSearchHeaders(req)
	resp, err := p.httpClient().Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("semantic_scholar status %d", resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, 2_000_000))
	if err != nil {
		return nil, err
	}
	return parseSemanticScholarResults(data, limit)
}

func (p semanticScholarProvider) httpClient() *http.Client {
	if p.client != nil {
		return p.client
	}
	return &http.Client{Timeout: 15 * time.Second}
}

func parseSemanticScholarResults(data []byte, limit int) ([]webSearchResult, error) {
	var response semanticScholarResponse
	if err := json.Unmarshal(data, &response); err != nil {
		return nil, err
	}
	results := []webSearchResult{}
	for _, item := range response.Data {
		title := strings.TrimSpace(item.Title)
		resultURL := strings.TrimSpace(item.URL)
		if title == "" || resultURL == "" {
			continue
		}
		details := []string{}
		if item.Year > 0 {
			details = append(details, strconv.Itoa(item.Year))
		}
		if venue := strings.TrimSpace(item.Venue); venue != "" {
			details = append(details, venue)
		}
		if item.CitationCount > 0 {
			details = append(details, fmt.Sprintf("Citations: %d", item.CitationCount))
		}
		authors := []string{}
		for _, author := range item.Authors {
			if name := strings.TrimSpace(author.Name); name != "" {
				authors = append(authors, name)
			}
			if len(authors) >= 3 {
				break
			}
		}
		if len(authors) > 0 {
			details = append(details, "Authors: "+strings.Join(authors, ", "))
		}
		if abstract := strings.TrimSpace(item.Abstract); abstract != "" {
			details = append(details, abstract)
		}
		results = append(results, webSearchResult{Title: title, URL: resultURL, Snippet: clampResearchText(strings.Join(details, " | "), 320)})
		if len(results) >= limit {
			break
		}
	}
	if len(results) == 0 {
		return nil, errors.New("no semantic scholar results")
	}
	return results, nil
}

type openAlexResponse struct {
	Results []openAlexWork `json:"results"`
}

type openAlexWork struct {
	ID                    string           `json:"id"`
	DisplayName           string           `json:"display_name"`
	DOI                   string           `json:"doi"`
	PublicationYear       int              `json:"publication_year"`
	CitedByCount          int              `json:"cited_by_count"`
	AbstractInvertedIndex map[string][]int `json:"abstract_inverted_index"`
	PrimaryLocation       struct {
		Source struct {
			DisplayName string `json:"display_name"`
		} `json:"source"`
	} `json:"primary_location"`
	Authorships []struct {
		Author struct {
			DisplayName string `json:"display_name"`
		} `json:"author"`
	} `json:"authorships"`
}

func (p openAlexProvider) Search(ctx context.Context, query string, limit int) ([]webSearchResult, error) {
	if limit <= 0 {
		limit = 5
	}
	endpoint := strings.TrimSpace(p.endpoint)
	if endpoint == "" {
		endpoint = "https://api.openalex.org/works"
	}
	parsed, err := url.Parse(endpoint)
	if err != nil {
		return nil, err
	}
	params := parsed.Query()
	params.Set("search", query)
	params.Set("per-page", strconv.Itoa(limit))
	parsed.RawQuery = params.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, parsed.String(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	setResearchSearchHeaders(req)
	resp, err := p.httpClient().Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("openalex status %d", resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, 3_000_000))
	if err != nil {
		return nil, err
	}
	return parseOpenAlexResults(data, limit)
}

func (p openAlexProvider) httpClient() *http.Client {
	if p.client != nil {
		return p.client
	}
	return &http.Client{Timeout: 15 * time.Second}
}

func parseOpenAlexResults(data []byte, limit int) ([]webSearchResult, error) {
	var response openAlexResponse
	if err := json.Unmarshal(data, &response); err != nil {
		return nil, err
	}
	results := []webSearchResult{}
	for _, item := range response.Results {
		title := strings.TrimSpace(item.DisplayName)
		resultURL := firstNonEmpty(strings.TrimSpace(item.DOI), strings.TrimSpace(item.ID))
		if title == "" || resultURL == "" {
			continue
		}
		details := []string{}
		if item.PublicationYear > 0 {
			details = append(details, strconv.Itoa(item.PublicationYear))
		}
		if venue := strings.TrimSpace(item.PrimaryLocation.Source.DisplayName); venue != "" {
			details = append(details, venue)
		}
		if item.CitedByCount > 0 {
			details = append(details, fmt.Sprintf("Citations: %d", item.CitedByCount))
		}
		authors := []string{}
		for _, authorship := range item.Authorships {
			if name := strings.TrimSpace(authorship.Author.DisplayName); name != "" {
				authors = append(authors, name)
			}
			if len(authors) >= 3 {
				break
			}
		}
		if len(authors) > 0 {
			details = append(details, "Authors: "+strings.Join(authors, ", "))
		}
		if abstract := openAlexAbstractText(item.AbstractInvertedIndex); abstract != "" {
			details = append(details, abstract)
		}
		results = append(results, webSearchResult{Title: title, URL: resultURL, Snippet: clampResearchText(strings.Join(details, " | "), 320)})
		if len(results) >= limit {
			break
		}
	}
	if len(results) == 0 {
		return nil, errors.New("no openalex results")
	}
	return results, nil
}

func openAlexAbstractText(index map[string][]int) string {
	if len(index) == 0 {
		return ""
	}
	words := map[int]string{}
	maxPosition := -1
	for word, positions := range index {
		word = strings.TrimSpace(word)
		if word == "" {
			continue
		}
		for _, position := range positions {
			if position < 0 {
				continue
			}
			words[position] = word
			if position > maxPosition {
				maxPosition = position
			}
		}
	}
	if maxPosition < 0 {
		return ""
	}
	out := []string{}
	for position := 0; position <= maxPosition && len(out) < 80; position++ {
		if word := words[position]; word != "" {
			out = append(out, word)
		}
	}
	return strings.Join(out, " ")
}

type crossrefResponse struct {
	Message struct {
		Items []crossrefWork `json:"items"`
	} `json:"message"`
}

type crossrefWork struct {
	Title               []string     `json:"title"`
	URL                 string       `json:"URL"`
	DOI                 string       `json:"DOI"`
	ContainerTitle      []string     `json:"container-title"`
	IsReferencedByCount int          `json:"is-referenced-by-count"`
	PublishedPrint      crossrefDate `json:"published-print"`
	PublishedOnline     crossrefDate `json:"published-online"`
	Published           crossrefDate `json:"published"`
	Author              []struct {
		Given  string `json:"given"`
		Family string `json:"family"`
	} `json:"author"`
}

type crossrefDate struct {
	DateParts [][]int `json:"date-parts"`
}

func (p crossrefProvider) Search(ctx context.Context, query string, limit int) ([]webSearchResult, error) {
	if limit <= 0 {
		limit = 5
	}
	endpoint := strings.TrimSpace(p.endpoint)
	if endpoint == "" {
		endpoint = "https://api.crossref.org/works"
	}
	parsed, err := url.Parse(endpoint)
	if err != nil {
		return nil, err
	}
	params := parsed.Query()
	params.Set("query", query)
	params.Set("rows", strconv.Itoa(limit))
	parsed.RawQuery = params.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, parsed.String(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	setResearchSearchHeaders(req)
	resp, err := p.httpClient().Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("crossref status %d", resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, 3_000_000))
	if err != nil {
		return nil, err
	}
	return parseCrossrefResults(data, limit)
}

func (p crossrefProvider) httpClient() *http.Client {
	if p.client != nil {
		return p.client
	}
	return &http.Client{Timeout: 15 * time.Second}
}

func parseCrossrefResults(data []byte, limit int) ([]webSearchResult, error) {
	var response crossrefResponse
	if err := json.Unmarshal(data, &response); err != nil {
		return nil, err
	}
	results := []webSearchResult{}
	for _, item := range response.Message.Items {
		title := firstTrimmedString(item.Title)
		resultURL := firstNonEmpty(strings.TrimSpace(item.URL), doiURL(item.DOI))
		if title == "" || resultURL == "" {
			continue
		}
		details := []string{}
		if year := firstCrossrefYear(item.PublishedOnline, item.PublishedPrint, item.Published); year > 0 {
			details = append(details, strconv.Itoa(year))
		}
		if venue := firstTrimmedString(item.ContainerTitle); venue != "" {
			details = append(details, venue)
		}
		if item.IsReferencedByCount > 0 {
			details = append(details, fmt.Sprintf("Citations: %d", item.IsReferencedByCount))
		}
		authors := []string{}
		for _, author := range item.Author {
			name := strings.TrimSpace(strings.TrimSpace(author.Given) + " " + strings.TrimSpace(author.Family))
			if name != "" {
				authors = append(authors, name)
			}
			if len(authors) >= 3 {
				break
			}
		}
		if len(authors) > 0 {
			details = append(details, "Authors: "+strings.Join(authors, ", "))
		}
		results = append(results, webSearchResult{Title: title, URL: resultURL, Snippet: clampResearchText(strings.Join(details, " | "), 320)})
		if len(results) >= limit {
			break
		}
	}
	if len(results) == 0 {
		return nil, errors.New("no crossref results")
	}
	return results, nil
}

func firstCrossrefYear(dates ...crossrefDate) int {
	for _, date := range dates {
		for _, parts := range date.DateParts {
			if len(parts) > 0 && parts[0] > 0 {
				return parts[0]
			}
		}
	}
	return 0
}

type europePMCResponse struct {
	ResultList struct {
		Results []europePMCItem `json:"result"`
	} `json:"resultList"`
}

type europePMCItem struct {
	Title        string `json:"title"`
	DOI          string `json:"doi"`
	PMID         string `json:"pmid"`
	PMCID        string `json:"pmcid"`
	JournalTitle string `json:"journalTitle"`
	PubYear      string `json:"pubYear"`
	AuthorString string `json:"authorString"`
	AbstractText string `json:"abstractText"`
	CitedByCount int    `json:"citedByCount"`
}

func (p europePMCProvider) Search(ctx context.Context, query string, limit int) ([]webSearchResult, error) {
	if limit <= 0 {
		limit = 5
	}
	endpoint := strings.TrimSpace(p.endpoint)
	if endpoint == "" {
		endpoint = "https://www.ebi.ac.uk/europepmc/webservices/rest/search"
	}
	parsed, err := url.Parse(endpoint)
	if err != nil {
		return nil, err
	}
	params := parsed.Query()
	params.Set("query", query)
	params.Set("format", "json")
	params.Set("pageSize", strconv.Itoa(limit))
	parsed.RawQuery = params.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, parsed.String(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	setResearchSearchHeaders(req)
	resp, err := p.httpClient().Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("pubmed status %d", resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, 3_000_000))
	if err != nil {
		return nil, err
	}
	return parseEuropePMCResults(data, limit)
}

func (p europePMCProvider) httpClient() *http.Client {
	if p.client != nil {
		return p.client
	}
	return &http.Client{Timeout: 15 * time.Second}
}

func parseEuropePMCResults(data []byte, limit int) ([]webSearchResult, error) {
	var response europePMCResponse
	if err := json.Unmarshal(data, &response); err != nil {
		return nil, err
	}
	results := []webSearchResult{}
	for _, item := range response.ResultList.Results {
		title := strings.TrimSpace(item.Title)
		resultURL := europePMCURL(item)
		if title == "" || resultURL == "" {
			continue
		}
		details := []string{}
		if year := strings.TrimSpace(item.PubYear); year != "" {
			details = append(details, year)
		}
		if journal := strings.TrimSpace(item.JournalTitle); journal != "" {
			details = append(details, journal)
		}
		if item.CitedByCount > 0 {
			details = append(details, fmt.Sprintf("Citations: %d", item.CitedByCount))
		}
		if authors := strings.TrimSpace(item.AuthorString); authors != "" {
			details = append(details, "Authors: "+authors)
		}
		if abstract := cleanHTMLText(item.AbstractText); abstract != "" {
			details = append(details, abstract)
		}
		results = append(results, webSearchResult{Title: title, URL: resultURL, Snippet: clampResearchText(strings.Join(details, " | "), 320)})
		if len(results) >= limit {
			break
		}
	}
	if len(results) == 0 {
		return nil, errors.New("no pubmed results")
	}
	return results, nil
}

func europePMCURL(item europePMCItem) string {
	if doi := doiURL(item.DOI); doi != "" {
		return doi
	}
	if pmcid := strings.TrimSpace(item.PMCID); pmcid != "" {
		return "https://europepmc.org/article/PMC/" + url.PathEscape(strings.TrimPrefix(strings.ToUpper(pmcid), "PMC"))
	}
	if pmid := strings.TrimSpace(item.PMID); pmid != "" {
		return "https://pubmed.ncbi.nlm.nih.gov/" + url.PathEscape(pmid) + "/"
	}
	return ""
}

type gitLabProject struct {
	NameWithNamespace string `json:"name_with_namespace"`
	WebURL            string `json:"web_url"`
	Description       string `json:"description"`
	StarCount         int    `json:"star_count"`
	LastActivityAt    string `json:"last_activity_at"`
}

func (p gitLabProjectProvider) Search(ctx context.Context, query string, limit int) ([]webSearchResult, error) {
	if limit <= 0 {
		limit = 5
	}
	endpoint := strings.TrimSpace(p.endpoint)
	if endpoint == "" {
		endpoint = "https://gitlab.com/api/v4/projects"
	}
	parsed, err := url.Parse(endpoint)
	if err != nil {
		return nil, err
	}
	params := parsed.Query()
	params.Set("search", query)
	params.Set("order_by", "stars")
	params.Set("sort", "desc")
	params.Set("per_page", strconv.Itoa(limit))
	parsed.RawQuery = params.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, parsed.String(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	setResearchSearchHeaders(req)
	resp, err := p.httpClient().Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("gitlab status %d", resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, 2_000_000))
	if err != nil {
		return nil, err
	}
	return parseGitLabProjectResults(data, limit)
}

func (p gitLabProjectProvider) httpClient() *http.Client {
	if p.client != nil {
		return p.client
	}
	return &http.Client{Timeout: 15 * time.Second}
}

func parseGitLabProjectResults(data []byte, limit int) ([]webSearchResult, error) {
	var response []gitLabProject
	if err := json.Unmarshal(data, &response); err != nil {
		return nil, err
	}
	results := []webSearchResult{}
	for _, item := range response {
		title := strings.TrimSpace(item.NameWithNamespace)
		resultURL := strings.TrimSpace(item.WebURL)
		if title == "" || resultURL == "" {
			continue
		}
		details := []string{}
		if description := strings.TrimSpace(item.Description); description != "" {
			details = append(details, description)
		}
		if item.StarCount > 0 {
			details = append(details, fmt.Sprintf("Stars: %d", item.StarCount))
		}
		if last := strings.TrimSpace(item.LastActivityAt); last != "" {
			details = append(details, "Updated: "+last)
		}
		results = append(results, webSearchResult{Title: title, URL: resultURL, Snippet: clampResearchText(strings.Join(details, " | "), 320)})
		if len(results) >= limit {
			break
		}
	}
	if len(results) == 0 {
		return nil, errors.New("no gitlab results")
	}
	return results, nil
}

type npmSearchResponse struct {
	Objects []npmSearchObject `json:"objects"`
}

type npmSearchObject struct {
	Package struct {
		Name        string `json:"name"`
		Description string `json:"description"`
		Version     string `json:"version"`
		Links       struct {
			NPM        string `json:"npm"`
			Repository string `json:"repository"`
			Homepage   string `json:"homepage"`
		} `json:"links"`
	} `json:"package"`
	Score struct {
		Final float64 `json:"final"`
	} `json:"score"`
}

func (p npmPackageProvider) Search(ctx context.Context, query string, limit int) ([]webSearchResult, error) {
	if limit <= 0 {
		limit = 5
	}
	endpoint := strings.TrimSpace(p.endpoint)
	if endpoint == "" {
		endpoint = "https://registry.npmjs.org/-/v1/search"
	}
	parsed, err := url.Parse(endpoint)
	if err != nil {
		return nil, err
	}
	params := parsed.Query()
	params.Set("text", query)
	params.Set("size", strconv.Itoa(limit))
	parsed.RawQuery = params.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, parsed.String(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	setResearchSearchHeaders(req)
	resp, err := p.httpClient().Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("npm status %d", resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, 2_000_000))
	if err != nil {
		return nil, err
	}
	return parseNPMPackageResults(data, limit)
}

func (p npmPackageProvider) httpClient() *http.Client {
	if p.client != nil {
		return p.client
	}
	return &http.Client{Timeout: 15 * time.Second}
}

func parseNPMPackageResults(data []byte, limit int) ([]webSearchResult, error) {
	var response npmSearchResponse
	if err := json.Unmarshal(data, &response); err != nil {
		return nil, err
	}
	results := []webSearchResult{}
	for _, item := range response.Objects {
		name := strings.TrimSpace(item.Package.Name)
		resultURL := firstNonEmpty(strings.TrimSpace(item.Package.Links.NPM), "https://www.npmjs.com/package/"+url.PathEscape(name))
		if name == "" || resultURL == "" {
			continue
		}
		details := []string{}
		if description := strings.TrimSpace(item.Package.Description); description != "" {
			details = append(details, description)
		}
		if version := strings.TrimSpace(item.Package.Version); version != "" {
			details = append(details, "Version: "+version)
		}
		if repository := strings.TrimSpace(item.Package.Links.Repository); repository != "" {
			details = append(details, "Repo: "+repository)
		}
		if item.Score.Final > 0 {
			details = append(details, fmt.Sprintf("Score: %.2f", item.Score.Final))
		}
		results = append(results, webSearchResult{Title: name, URL: resultURL, Snippet: clampResearchText(strings.Join(details, " | "), 320)})
		if len(results) >= limit {
			break
		}
	}
	if len(results) == 0 {
		return nil, errors.New("no npm results")
	}
	return results, nil
}

type cratesSearchResponse struct {
	Crates []cratesSearchItem `json:"crates"`
}

type cratesSearchItem struct {
	ID              string `json:"id"`
	Name            string `json:"name"`
	Description     string `json:"description"`
	Documentation   string `json:"documentation"`
	Repository      string `json:"repository"`
	MaxVersion      string `json:"max_version"`
	Downloads       int    `json:"downloads"`
	RecentDownloads int    `json:"recent_downloads"`
}

func (p cratesPackageProvider) Search(ctx context.Context, query string, limit int) ([]webSearchResult, error) {
	if limit <= 0 {
		limit = 5
	}
	endpoint := strings.TrimSpace(p.endpoint)
	if endpoint == "" {
		endpoint = "https://crates.io/api/v1/crates"
	}
	parsed, err := url.Parse(endpoint)
	if err != nil {
		return nil, err
	}
	params := parsed.Query()
	params.Set("q", query)
	params.Set("per_page", strconv.Itoa(limit))
	parsed.RawQuery = params.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, parsed.String(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	setResearchSearchHeaders(req)
	resp, err := p.httpClient().Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("crates status %d", resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, 2_000_000))
	if err != nil {
		return nil, err
	}
	return parseCratesPackageResults(data, limit)
}

func (p cratesPackageProvider) httpClient() *http.Client {
	if p.client != nil {
		return p.client
	}
	return &http.Client{Timeout: 15 * time.Second}
}

func parseCratesPackageResults(data []byte, limit int) ([]webSearchResult, error) {
	var response cratesSearchResponse
	if err := json.Unmarshal(data, &response); err != nil {
		return nil, err
	}
	results := []webSearchResult{}
	for _, item := range response.Crates {
		name := firstNonEmpty(strings.TrimSpace(item.Name), strings.TrimSpace(item.ID))
		resultURL := "https://crates.io/crates/" + url.PathEscape(name)
		if name == "" {
			continue
		}
		details := []string{}
		if description := strings.TrimSpace(item.Description); description != "" {
			details = append(details, description)
		}
		if version := strings.TrimSpace(item.MaxVersion); version != "" {
			details = append(details, "Version: "+version)
		}
		if item.Downloads > 0 {
			details = append(details, fmt.Sprintf("Downloads: %d", item.Downloads))
		}
		if docs := strings.TrimSpace(item.Documentation); docs != "" {
			details = append(details, "Docs: "+docs)
		}
		if repo := strings.TrimSpace(item.Repository); repo != "" {
			details = append(details, "Repo: "+repo)
		}
		results = append(results, webSearchResult{Title: name, URL: resultURL, Snippet: clampResearchText(strings.Join(details, " | "), 320)})
		if len(results) >= limit {
			break
		}
	}
	if len(results) == 0 {
		return nil, errors.New("no crates results")
	}
	return results, nil
}

type mavenCentralResponse struct {
	Response struct {
		Docs []mavenCentralDoc `json:"docs"`
	} `json:"response"`
}

type mavenCentralDoc struct {
	ID            string `json:"id"`
	GroupID       string `json:"g"`
	ArtifactID    string `json:"a"`
	LatestVersion string `json:"latestVersion"`
	Packaging     string `json:"p"`
	Timestamp     int64  `json:"timestamp"`
}

func (p mavenCentralProvider) Search(ctx context.Context, query string, limit int) ([]webSearchResult, error) {
	if limit <= 0 {
		limit = 5
	}
	endpoint := strings.TrimSpace(p.endpoint)
	if endpoint == "" {
		endpoint = "https://search.maven.org/solrsearch/select"
	}
	parsed, err := url.Parse(endpoint)
	if err != nil {
		return nil, err
	}
	params := parsed.Query()
	params.Set("q", query)
	params.Set("rows", strconv.Itoa(limit))
	params.Set("wt", "json")
	parsed.RawQuery = params.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, parsed.String(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	setResearchSearchHeaders(req)
	resp, err := p.httpClient().Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("maven status %d", resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, 2_000_000))
	if err != nil {
		return nil, err
	}
	return parseMavenCentralResults(data, limit)
}

func (p mavenCentralProvider) httpClient() *http.Client {
	if p.client != nil {
		return p.client
	}
	return &http.Client{Timeout: 15 * time.Second}
}

func parseMavenCentralResults(data []byte, limit int) ([]webSearchResult, error) {
	var response mavenCentralResponse
	if err := json.Unmarshal(data, &response); err != nil {
		return nil, err
	}
	results := []webSearchResult{}
	for _, item := range response.Response.Docs {
		artifactID := strings.TrimSpace(item.ArtifactID)
		groupID := strings.TrimSpace(item.GroupID)
		title := firstNonEmpty(strings.TrimSpace(item.ID), strings.TrimSpace(groupID+"."+artifactID))
		if title == "" {
			continue
		}
		resultURL := "https://central.sonatype.com/artifact/" + url.PathEscape(groupID) + "/" + url.PathEscape(artifactID)
		details := []string{}
		if version := strings.TrimSpace(item.LatestVersion); version != "" {
			details = append(details, "Version: "+version)
		}
		if packaging := strings.TrimSpace(item.Packaging); packaging != "" {
			details = append(details, "Packaging: "+packaging)
		}
		if item.Timestamp > 0 {
			details = append(details, "Updated: "+time.UnixMilli(item.Timestamp).UTC().Format("2006-01-02"))
		}
		results = append(results, webSearchResult{Title: title, URL: resultURL, Snippet: clampResearchText(strings.Join(details, " | "), 320)})
		if len(results) >= limit {
			break
		}
	}
	if len(results) == 0 {
		return nil, errors.New("no maven results")
	}
	return results, nil
}

func firstTrimmedString(values []string) string {
	for _, value := range values {
		if trimmed := strings.TrimSpace(value); trimmed != "" {
			return trimmed
		}
	}
	return ""
}

func doiURL(doi string) string {
	doi = strings.TrimSpace(doi)
	if doi == "" {
		return ""
	}
	if strings.HasPrefix(strings.ToLower(doi), "http://") || strings.HasPrefix(strings.ToLower(doi), "https://") {
		return doi
	}
	return "https://doi.org/" + strings.TrimPrefix(doi, "doi:")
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

type searxNGProvider struct {
	client   *http.Client
	endpoint string
}

type searxNGResponse struct {
	Results []searxNGResult `json:"results"`
}

type searxNGResult struct {
	Title   string `json:"title"`
	URL     string `json:"url"`
	Content string `json:"content"`
	Engine  string `json:"engine"`
}

func (p searxNGProvider) Search(ctx context.Context, query string, limit int) ([]webSearchResult, error) {
	if limit <= 0 {
		limit = 5
	}
	endpoint := strings.TrimSpace(p.endpoint)
	if endpoint == "" {
		return nil, errors.New("empty searxng endpoint")
	}
	parsed, err := url.Parse(endpoint)
	if err != nil {
		return nil, err
	}
	params := parsed.Query()
	params.Set("q", query)
	params.Set("format", "json")
	parsed.RawQuery = params.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, parsed.String(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "LazyTool/0.1 research")
	resp, err := p.httpClient().Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("searxng status %d", resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, 2_000_000))
	if err != nil {
		return nil, err
	}
	return parseSearxNGResults(data, limit)
}

func (p searxNGProvider) httpClient() *http.Client {
	if p.client != nil {
		return p.client
	}
	return &http.Client{Timeout: 15 * time.Second}
}

func parseSearxNGResults(data []byte, limit int) ([]webSearchResult, error) {
	var response searxNGResponse
	if err := json.Unmarshal(data, &response); err != nil {
		return nil, err
	}
	results := []webSearchResult{}
	for _, item := range response.Results {
		title := strings.TrimSpace(item.Title)
		resultURL := strings.TrimSpace(item.URL)
		if title == "" || resultURL == "" {
			continue
		}
		snippet := strings.TrimSpace(item.Content)
		if item.Engine != "" {
			snippet = strings.TrimSpace(snippet + " | Engine: " + item.Engine)
		}
		results = append(results, webSearchResult{Title: title, URL: resultURL, Snippet: clampResearchText(snippet, 320)})
		if len(results) >= limit {
			break
		}
	}
	if len(results) == 0 {
		return nil, errors.New("no searxng results")
	}
	return results, nil
}

type braveSearchAPIProvider struct {
	client *http.Client
	apiKey string
}

type braveSearchResponse struct {
	Web struct {
		Results []braveSearchResult `json:"results"`
	} `json:"web"`
}

type braveSearchResult struct {
	Title       string `json:"title"`
	URL         string `json:"url"`
	Description string `json:"description"`
}

func (p braveSearchAPIProvider) Search(ctx context.Context, query string, limit int) ([]webSearchResult, error) {
	if limit <= 0 {
		limit = 5
	}
	apiKey := strings.TrimSpace(p.apiKey)
	if apiKey == "" {
		return nil, errors.New("missing brave api key")
	}
	parsed, _ := url.Parse("https://api.search.brave.com/res/v1/web/search")
	params := parsed.Query()
	params.Set("q", query)
	params.Set("count", strconv.Itoa(limit))
	parsed.RawQuery = params.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, parsed.String(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("X-Subscription-Token", apiKey)
	resp, err := p.httpClient().Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("brave status %d", resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, 2_000_000))
	if err != nil {
		return nil, err
	}
	return parseBraveSearchResults(data, limit)
}

func (p braveSearchAPIProvider) httpClient() *http.Client {
	if p.client != nil {
		return p.client
	}
	return &http.Client{Timeout: 15 * time.Second}
}

func parseBraveSearchResults(data []byte, limit int) ([]webSearchResult, error) {
	var response braveSearchResponse
	if err := json.Unmarshal(data, &response); err != nil {
		return nil, err
	}
	results := []webSearchResult{}
	for _, item := range response.Web.Results {
		title := strings.TrimSpace(item.Title)
		resultURL := strings.TrimSpace(item.URL)
		if title == "" || resultURL == "" {
			continue
		}
		results = append(results, webSearchResult{Title: title, URL: resultURL, Snippet: clampResearchText(item.Description, 320)})
		if len(results) >= limit {
			break
		}
	}
	if len(results) == 0 {
		return nil, errors.New("no brave results")
	}
	return results, nil
}

type serpAPISearchProvider struct {
	client *http.Client
	apiKey string
}

type serpAPIResponse struct {
	OrganicResults []serpAPIResult `json:"organic_results"`
}

type serpAPIResult struct {
	Title   string `json:"title"`
	Link    string `json:"link"`
	Snippet string `json:"snippet"`
}

func (p serpAPISearchProvider) Search(ctx context.Context, query string, limit int) ([]webSearchResult, error) {
	if limit <= 0 {
		limit = 5
	}
	apiKey := strings.TrimSpace(p.apiKey)
	if apiKey == "" {
		return nil, errors.New("missing serpapi key")
	}
	parsed, _ := url.Parse("https://serpapi.com/search.json")
	params := parsed.Query()
	params.Set("engine", "google")
	params.Set("q", query)
	params.Set("num", strconv.Itoa(limit))
	params.Set("api_key", apiKey)
	parsed.RawQuery = params.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, parsed.String(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	resp, err := p.httpClient().Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("serpapi status %d", resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, 2_000_000))
	if err != nil {
		return nil, err
	}
	return parseSerpAPIResults(data, limit)
}

func (p serpAPISearchProvider) httpClient() *http.Client {
	if p.client != nil {
		return p.client
	}
	return &http.Client{Timeout: 15 * time.Second}
}

func parseSerpAPIResults(data []byte, limit int) ([]webSearchResult, error) {
	var response serpAPIResponse
	if err := json.Unmarshal(data, &response); err != nil {
		return nil, err
	}
	results := []webSearchResult{}
	for _, item := range response.OrganicResults {
		title := strings.TrimSpace(item.Title)
		resultURL := strings.TrimSpace(item.Link)
		if title == "" || resultURL == "" {
			continue
		}
		results = append(results, webSearchResult{Title: title, URL: resultURL, Snippet: clampResearchText(item.Snippet, 320)})
		if len(results) >= limit {
			break
		}
	}
	if len(results) == 0 {
		return nil, errors.New("no serpapi results")
	}
	return results, nil
}

type googleCustomSearchProvider struct {
	client *http.Client
	apiKey string
	cx     string
}

type googleCustomSearchResponse struct {
	Items []googleCustomSearchItem `json:"items"`
}

type googleCustomSearchItem struct {
	Title   string `json:"title"`
	Link    string `json:"link"`
	Snippet string `json:"snippet"`
}

func (p googleCustomSearchProvider) Search(ctx context.Context, query string, limit int) ([]webSearchResult, error) {
	if limit <= 0 {
		limit = 5
	}
	apiKey := strings.TrimSpace(p.apiKey)
	cx := strings.TrimSpace(p.cx)
	if apiKey == "" || cx == "" {
		return nil, errors.New("missing google custom search config")
	}
	parsed, _ := url.Parse("https://www.googleapis.com/customsearch/v1")
	params := parsed.Query()
	params.Set("key", apiKey)
	params.Set("cx", cx)
	params.Set("q", query)
	params.Set("num", strconv.Itoa(min(limit, 10)))
	parsed.RawQuery = params.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, parsed.String(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	resp, err := p.httpClient().Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("google_cse status %d", resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, 2_000_000))
	if err != nil {
		return nil, err
	}
	return parseGoogleCustomSearchResults(data, limit)
}

func (p googleCustomSearchProvider) httpClient() *http.Client {
	if p.client != nil {
		return p.client
	}
	return &http.Client{Timeout: 15 * time.Second}
}

func parseGoogleCustomSearchResults(data []byte, limit int) ([]webSearchResult, error) {
	var response googleCustomSearchResponse
	if err := json.Unmarshal(data, &response); err != nil {
		return nil, err
	}
	results := []webSearchResult{}
	for _, item := range response.Items {
		title := strings.TrimSpace(item.Title)
		resultURL := strings.TrimSpace(item.Link)
		if title == "" || resultURL == "" {
			continue
		}
		results = append(results, webSearchResult{Title: title, URL: resultURL, Snippet: clampResearchText(item.Snippet, 320)})
		if len(results) >= limit {
			break
		}
	}
	if len(results) == 0 {
		return nil, errors.New("no google custom search results")
	}
	return results, nil
}

type openAIWebSearchCapabilityCache struct {
	mu          sync.Mutex
	positiveTTL time.Duration
	negativeTTL time.Duration
	now         func() time.Time
	entries     map[string]openAIWebSearchCapabilityEntry
}

type openAIWebSearchCapabilityEntry struct {
	available bool
	reason    string
	expiresAt time.Time
}

func newOpenAIWebSearchCapabilityCache(positiveTTL, negativeTTL time.Duration) *openAIWebSearchCapabilityCache {
	if positiveTTL <= 0 {
		positiveTTL = time.Hour
	}
	if negativeTTL <= 0 {
		negativeTTL = 5 * time.Minute
	}
	return &openAIWebSearchCapabilityCache{
		positiveTTL: positiveTTL,
		negativeTTL: negativeTTL,
		now:         time.Now,
		entries:     map[string]openAIWebSearchCapabilityEntry{},
	}
}

func (c *openAIWebSearchCapabilityCache) unavailable(key string) (string, bool) {
	if c == nil || strings.TrimSpace(key) == "" {
		return "", false
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	entry, ok := c.entries[key]
	if !ok {
		return "", false
	}
	if !entry.expiresAt.IsZero() && c.nowUTC().After(entry.expiresAt) {
		delete(c.entries, key)
		return "", false
	}
	if entry.available {
		return "", false
	}
	return entry.reason, true
}

func (c *openAIWebSearchCapabilityCache) markAvailable(key string) {
	if c == nil || strings.TrimSpace(key) == "" {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.entries[key] = openAIWebSearchCapabilityEntry{
		available: true,
		expiresAt: c.nowUTC().Add(c.positiveTTL),
	}
}

func (c *openAIWebSearchCapabilityCache) markUnavailable(key, reason string) {
	if c == nil || strings.TrimSpace(key) == "" {
		return
	}
	reason = strings.TrimSpace(reason)
	if reason == "" {
		reason = "unavailable"
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.entries[key] = openAIWebSearchCapabilityEntry{
		available: false,
		reason:    reason,
		expiresAt: c.nowUTC().Add(c.negativeTTL),
	}
}

func (c *openAIWebSearchCapabilityCache) nowUTC() time.Time {
	if c.now != nil {
		return c.now().UTC()
	}
	return time.Now().UTC()
}

type openAIWebSearchResponse struct {
	OutputText string                        `json:"output_text"`
	Output     []openAIWebSearchResponseItem `json:"output"`
}

type openAIWebSearchResponseItem struct {
	Type   string `json:"type"`
	Action struct {
		Sources []openAIWebSearchSource `json:"sources"`
	} `json:"action"`
	Content []openAIWebSearchContent `json:"content"`
}

type openAIWebSearchSource struct {
	Type    string `json:"type"`
	URL     string `json:"url"`
	Title   string `json:"title"`
	Snippet string `json:"snippet"`
	Content string `json:"content"`
}

type openAIWebSearchContent struct {
	Type        string                    `json:"type"`
	Text        string                    `json:"text"`
	Annotations []openAIWebSearchCitation `json:"annotations"`
}

type openAIWebSearchCitation struct {
	Type  string `json:"type"`
	URL   string `json:"url"`
	Title string `json:"title"`
}

func (p openAIWebSearchProvider) Search(ctx context.Context, query string, limit int) ([]webSearchResult, error) {
	if limit <= 0 {
		limit = 5
	}
	apiKey := strings.TrimSpace(p.apiKey)
	model := strings.TrimSpace(p.model)
	if apiKey == "" {
		return nil, errors.New("missing openai api key")
	}
	if model == "" {
		return nil, errors.New("missing openai model")
	}
	baseURL := openAIWebSearchBaseURL(p.baseURL)
	capabilityKey := openAIWebSearchCapabilityKey(baseURL, model)
	if reason, ok := p.capabilityCache.unavailable(capabilityKey); ok {
		return nil, fmt.Errorf("openai_web_search unavailable: %s", reason)
	}
	body := map[string]any{
		"model": model,
		"tools": []map[string]string{
			{"type": "web_search"},
		},
		"tool_choice": "auto",
		"include":     []string{"web_search_call.action.sources"},
		"input":       openAIWebSearchPrompt(query),
	}
	data, _ := json.Marshal(body)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(baseURL, "/")+"/responses", bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+apiKey)
	resp, err := p.httpClient().Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	respBody, err := io.ReadAll(io.LimitReader(resp.Body, 4_000_000))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		reason, cacheNegative := classifyOpenAIWebSearchFailure(resp.StatusCode, respBody)
		if cacheNegative {
			p.capabilityCache.markUnavailable(capabilityKey, reason)
		}
		return nil, fmt.Errorf("openai_web_search %s", reason)
	}
	p.capabilityCache.markAvailable(capabilityKey)
	results, err := parseOpenAIWebSearchResults(respBody, limit)
	if err != nil {
		return nil, err
	}
	return results, nil
}

func (p openAIWebSearchProvider) httpClient() *http.Client {
	if p.client != nil {
		return p.client
	}
	return &http.Client{Timeout: 20 * time.Second}
}

func openAIWebSearchBaseURL(baseURL string) string {
	baseURL = strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if baseURL == "" {
		return "https://api.openai.com/v1"
	}
	return baseURL
}

func openAIWebSearchCapabilityKey(baseURL, model string) string {
	return strings.ToLower(strings.TrimRight(strings.TrimSpace(baseURL), "/")) + "\x00" + strings.ToLower(strings.TrimSpace(model))
}

func openAIWebSearchPrompt(query string) string {
	query = strings.TrimSpace(query)
	return "Search the web for sources relevant to this research query. Return concise source-aware context, but prioritize discovering useful URLs.\n\nQuery: " + query
}

func classifyOpenAIWebSearchFailure(status int, body []byte) (string, bool) {
	bodyText := strings.ToLower(researchBodySnippet(body))
	switch status {
	case http.StatusUnauthorized, http.StatusForbidden:
		return "auth failed", true
	case http.StatusNotFound:
		return "responses API unsupported", true
	case http.StatusTooManyRequests:
		return "rate limited", false
	}
	if status == http.StatusBadRequest && (strings.Contains(bodyText, "unsupported") || strings.Contains(bodyText, "unknown")) && (strings.Contains(bodyText, "web_search") || strings.Contains(bodyText, "tool")) {
		return "web_search unsupported", true
	}
	return fmt.Sprintf("status %d: %s", status, researchBodySnippet(body)), false
}

func parseOpenAIWebSearchResults(data []byte, limit int) ([]webSearchResult, error) {
	if limit <= 0 {
		limit = 5
	}
	var response openAIWebSearchResponse
	if err := json.Unmarshal(data, &response); err != nil {
		return nil, fmt.Errorf("parse openai web search response: %w", err)
	}
	contextText := openAIWebSearchContextText(response)
	results := []webSearchResult{}
	seen := map[string]bool{}
	addResult := func(title, rawURL, snippet string) {
		if len(results) >= limit {
			return
		}
		rawURL = strings.TrimSpace(rawURL)
		if rawURL == "" {
			return
		}
		key := normalizeURLForDedup(rawURL)
		if key == "" {
			key = strings.ToLower(rawURL)
		}
		if key == "" || seen[key] {
			return
		}
		seen[key] = true
		title = firstNonEmpty(title, rawURL)
		snippet = clampResearchText(firstNonEmpty(snippet, contextText), 320)
		results = append(results, webSearchResult{
			Title:     title,
			URL:       rawURL,
			Snippet:   snippet,
			Providers: []string{"openai_web_search"},
		})
	}
	for _, item := range response.Output {
		for _, source := range item.Action.Sources {
			addResult(source.Title, source.URL, firstNonEmpty(source.Snippet, source.Content))
		}
	}
	for _, item := range response.Output {
		for _, content := range item.Content {
			for _, annotation := range content.Annotations {
				if strings.ToLower(strings.TrimSpace(annotation.Type)) != "url_citation" {
					continue
				}
				addResult(annotation.Title, annotation.URL, content.Text)
			}
		}
	}
	if len(results) == 0 {
		return nil, errors.New("no openai web search results")
	}
	return results, nil
}

func openAIWebSearchContextText(response openAIWebSearchResponse) string {
	if strings.TrimSpace(response.OutputText) != "" {
		return response.OutputText
	}
	parts := []string{}
	for _, item := range response.Output {
		for _, content := range item.Content {
			if strings.TrimSpace(content.Text) != "" {
				parts = append(parts, strings.TrimSpace(content.Text))
			}
		}
	}
	return strings.Join(parts, "\n")
}

type deepSeekWebSearchResponse struct {
	Content []deepSeekWebSearchContentBlock `json:"content"`
	Usage   struct {
		ServerToolUse struct {
			WebSearchRequests int `json:"web_search_requests"`
		} `json:"server_tool_use"`
	} `json:"usage"`
}

type deepSeekWebSearchContentBlock struct {
	Type    string                          `json:"type"`
	Text    string                          `json:"text"`
	Content []deepSeekWebSearchResultSource `json:"content"`
}

type deepSeekWebSearchResultSource struct {
	Type  string `json:"type"`
	Title string `json:"title"`
	URL   string `json:"url"`
}

func (p deepSeekWebSearchProvider) Search(ctx context.Context, query string, limit int) ([]webSearchResult, error) {
	if limit <= 0 {
		limit = 5
	}
	apiKey := strings.TrimSpace(p.apiKey)
	model := strings.TrimSpace(p.model)
	if apiKey == "" {
		return nil, errors.New("missing deepseek api key")
	}
	if model == "" {
		return nil, errors.New("missing deepseek model")
	}
	baseURL := deepSeekAnthropicBaseURL(p.baseURL)
	capabilityKey := openAIWebSearchCapabilityKey(baseURL, model)
	if reason, ok := p.capabilityCache.unavailable(capabilityKey); ok {
		return nil, fmt.Errorf("deepseek_web_search unavailable: %s", reason)
	}
	body := map[string]any{
		"model":      model,
		"max_tokens": 900,
		"tools": []map[string]any{
			{
				"type":     "web_search_20250305",
				"name":     "web_search",
				"max_uses": min(max(limit, 1), 5),
			},
		},
		"tool_choice": map[string]string{
			"type": "tool",
			"name": "web_search",
		},
		"messages": []map[string]string{
			{"role": "user", "content": deepSeekWebSearchPrompt(query)},
		},
	}
	data, _ := json.Marshal(body)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(baseURL, "/")+"/v1/messages", bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("x-api-key", apiKey)
	req.Header.Set("anthropic-version", "2023-06-01")
	resp, err := p.httpClient().Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	respBody, err := io.ReadAll(io.LimitReader(resp.Body, 4_000_000))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		reason, cacheNegative := classifyDeepSeekWebSearchFailure(resp.StatusCode, respBody)
		if cacheNegative {
			p.capabilityCache.markUnavailable(capabilityKey, reason)
		}
		return nil, fmt.Errorf("deepseek_web_search %s", reason)
	}
	p.capabilityCache.markAvailable(capabilityKey)
	results, err := parseDeepSeekWebSearchResults(respBody, limit)
	if err != nil {
		return nil, err
	}
	return results, nil
}

func (p deepSeekWebSearchProvider) httpClient() *http.Client {
	if p.client != nil {
		return p.client
	}
	return &http.Client{Timeout: deepSeekWebSearchTimeout}
}

const deepSeekWebSearchTimeout = 90 * time.Second

func deepSeekAnthropicBaseURL(baseURL string) string {
	baseURL = strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if baseURL == "" {
		return "https://api.deepseek.com/anthropic"
	}
	return baseURL
}

func deepSeekWebSearchPrompt(query string) string {
	query = strings.TrimSpace(query)
	return "Use web search to find sources relevant to this research query. Return concise source-aware context, but prioritize discovering useful URLs.\n\nQuery: " + query
}

func classifyDeepSeekWebSearchFailure(status int, body []byte) (string, bool) {
	bodyText := strings.ToLower(researchBodySnippet(body))
	switch status {
	case http.StatusUnauthorized, http.StatusForbidden:
		return "auth failed", true
	case http.StatusNotFound:
		return "anthropic messages API unsupported", true
	case http.StatusTooManyRequests:
		return "rate limited", false
	}
	if status == http.StatusBadRequest && (strings.Contains(bodyText, "unsupported") || strings.Contains(bodyText, "unknown") || strings.Contains(bodyText, "invalid")) && (strings.Contains(bodyText, "web_search") || strings.Contains(bodyText, "tool")) {
		return "web_search unsupported", true
	}
	return fmt.Sprintf("status %d: %s", status, researchBodySnippet(body)), false
}

func parseDeepSeekWebSearchResults(data []byte, limit int) ([]webSearchResult, error) {
	if limit <= 0 {
		limit = 5
	}
	var response deepSeekWebSearchResponse
	if err := json.Unmarshal(data, &response); err != nil {
		return nil, fmt.Errorf("parse deepseek web search response: %w", err)
	}
	contextText := deepSeekWebSearchContextText(response)
	results := []webSearchResult{}
	seen := map[string]bool{}
	for _, block := range response.Content {
		if strings.ToLower(strings.TrimSpace(block.Type)) != "web_search_tool_result" {
			continue
		}
		for _, source := range block.Content {
			if len(results) >= limit {
				break
			}
			if strings.ToLower(strings.TrimSpace(source.Type)) != "web_search_result" {
				continue
			}
			rawURL := strings.TrimSpace(source.URL)
			if rawURL == "" {
				continue
			}
			key := normalizeURLForDedup(rawURL)
			if key == "" {
				key = strings.ToLower(rawURL)
			}
			if key == "" || seen[key] {
				continue
			}
			seen[key] = true
			results = append(results, webSearchResult{
				Title:     firstNonEmpty(source.Title, rawURL),
				URL:       rawURL,
				Snippet:   clampResearchText(contextText, 320),
				Providers: []string{"deepseek_web_search"},
			})
		}
	}
	if len(results) == 0 {
		return nil, errors.New("no deepseek web search results")
	}
	return results, nil
}

func deepSeekWebSearchContextText(response deepSeekWebSearchResponse) string {
	parts := []string{}
	for _, block := range response.Content {
		if strings.ToLower(strings.TrimSpace(block.Type)) == "text" && strings.TrimSpace(block.Text) != "" {
			parts = append(parts, strings.TrimSpace(block.Text))
		}
	}
	return strings.Join(parts, "\n")
}

func researchBodySnippet(b []byte) string {
	const max = 200
	s := strings.TrimSpace(string(b))
	if len(s) > max {
		return s[:max] + "..."
	}
	return s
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

func (s *Server) CreateResearchRun(ctx context.Context, req researchrun.CreateRequest) (researchrun.CreateResponse, error) {
	req.Query = strings.TrimSpace(req.Query)
	if req.Query == "" {
		return researchrun.CreateResponse{}, errString("query is required")
	}
	run := s.ensureResearchStore().Create(req)
	runCtx, cancel := context.WithCancel(context.Background())
	s.researchRuns.SetCancel(run.ID, cancel)
	go s.runResearchAsync(runCtx, run.ID, req)
	_ = ctx
	return researchrun.CreateResponse{RunID: run.ID, Status: run.Status}, nil
}

func (s *Server) GetResearchRun(runID string) (researchrun.Run, bool) {
	return s.ensureResearchStore().Get(runID)
}

func (s *Server) WaitResearchRunEvents(ctx context.Context, runID string, after uint64) ([]researchrun.Event, bool) {
	return s.ensureResearchStore().Wait(runID, after, ctx)
}

func (s *Server) CancelResearchRun(runID string) bool {
	return s.ensureResearchStore().Cancel(runID)
}

func (s *Server) RetryResearchSynthesis(ctx context.Context, runID string) (researchrun.SynthesisRetryResponse, error) {
	store := s.ensureResearchStore()
	run, ok := store.Get(runID)
	if !ok {
		return researchrun.SynthesisRetryResponse{}, errString("research run not found")
	}
	evidence := researchEvidenceForSynthesisRetry(store, runID)
	if len(evidence) == 0 {
		return researchrun.SynthesisRetryResponse{}, errString("no accepted evidence for synthesis retry")
	}
	conflictReport := checkResearchConflicts(evidence)
	created := []researchrun.Event{}
	emit := func(eventType string, payload map[string]any) {
		created = append(created, store.Append(runID, eventType, payload))
	}
	emit("research.synthesis.started", map[string]any{
		"evidence_count": len(evidence),
		"retry":          true,
	})
	retryBudget := s.defaultResearchBudget(nil)
	if s.researchDeepSearchEnabled() {
		retryBudget = s.deepResearchBudget(retryBudget)
	}
	answer, verificationReport := s.synthesizeVerifiedResearchAnswer(ctx, run.Query, evidence, conflictReport, retryBudget.MaxTokens)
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
	store.Update(runID, func(run *researchrun.Run) {
		run.Status = researchrun.StatusCompleted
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
	return researchrun.SynthesisRetryResponse{
		RunID:  runID,
		Status: researchrun.StatusCompleted,
		Events: created,
	}, nil
}

func (s *Server) ensureResearchStore() *ResearchRunStore {
	if s.researchRuns == nil {
		s.researchRuns = NewResearchRunStore()
	}
	return s.researchRuns
}

func (s *Server) startAgentResearchResponse(ctx context.Context, req agentapi.ChatRequest) agentapi.ChatResponse {
	runReq := researchrun.CreateRequest{
		SessionID: strings.TrimSpace(req.SessionID),
		Query:     strings.TrimSpace(req.Message),
		History:   req.History,
	}
	run := s.ensureResearchStore().Create(runReq)
	runCtx, cancel := context.WithCancel(context.Background())
	s.researchRuns.SetCancel(run.ID, cancel)
	go s.runResearchAsync(runCtx, run.ID, runReq)
	response := agentapi.ChatResponse{
		Message:         "正在进行联网研究。",
		Actions:         []agentapi.Action{},
		Knowledge:       []agentapi.KnowledgeItem{},
		SearchPerformed: false,
		ResearchRunID:   run.ID,
		Pipeline:        string(AgentIntentResearch),
	}
	response.Memory = memoryForAgentResponse(req, response)
	_ = ctx
	return response
}

func (s *Server) runResearchAsync(ctx context.Context, runID string, req researchrun.CreateRequest) {
	if s.researchRunner != nil {
		s.researchRunner(ctx, runID, req)
		return
	}
	s.runResearch(ctx, runID, req)
}

func (s *Server) runResearch(ctx context.Context, runID string, req researchrun.CreateRequest) {
	store := s.ensureResearchStore()
	now := time.Now().UTC()
	store.Update(runID, func(run *researchrun.Run) {
		run.Status = researchrun.StatusRunning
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
		store.Update(runID, func(run *researchrun.Run) {
			run.Status = researchrun.StatusError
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
	budget := s.defaultResearchBudget(req.BudgetHint)
	deepNetworkSearch := s.researchDeepSearchEnabled()
	if deepNetworkSearch {
		budget = s.deepResearchBudget(budget)
	}
	ctx, cancel := context.WithTimeout(ctx, budget.Timeout)
	defer cancel()

	emit("research.started", map[string]any{"query": query})
	plan := s.planResearch(ctx, query, budget)
	searchMode := "network"
	if deepNetworkSearch {
		searchMode = "deep_network"
	}
	emit("research.plan.created", map[string]any{
		"plan":                plan,
		"query_count":         len(plan.Queries),
		"max_queries":         budget.MaxQueries,
		"max_search_results":  budget.MaxSearchResults,
		"max_fetches":         budget.MaxFetches,
		"max_concurrency":     budget.MaxConcurrency,
		"max_run_seconds":     budget.MaxRunSeconds,
		"max_tokens":          budget.MaxTokens,
		"provider_quota":      budget.ProviderQuota,
		"deep_search_enabled": deepNetworkSearch,
		"search_mode":         searchMode,
	})

	provider := s.webSearchProvider()
	fetcher := s.webFetcher()
	sourcePolicy := s.researchSourcePolicy()
	results := []webSearchResult{}
	seenResultURL := map[string]bool{}
	providerCalls := 0
	if deepNetworkSearch {
		var interrupted error
		results, providerCalls, interrupted = collectDeepResearchSearchResults(ctx, provider, plan, budget, emit)
		if interrupted != nil {
			interruptedResearchRun(store, runID, interrupted, emit)
			return
		}
	} else {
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
				interruptedResearchRun(store, runID, err, emit)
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
	}
	store.Update(runID, func(run *researchrun.Run) {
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
		store.Update(runID, func(run *researchrun.Run) {
			run.Stats.FetchCount = fetchAttempts
			run.Stats.AcceptedEvidenceCount = len(acceptedEvidence)
			run.Stats.RejectedEvidenceCount = rejected
		})
	}
	fetchTargets := selectResearchFetchTargets(query, results, budget.MaxFetches, emit)
	for _, result := range fetchTargets {
		if err := ctx.Err(); err != nil {
			interruptedResearchRun(store, runID, err, emit)
			return
		}
		emit("research.fetch.started", map[string]any{"url": result.URL, "title": result.Title, "search_providers": result.Providers})
	}
	if len(fetchTargets) == 0 {
		fail(errors.New("搜索候选与问题相关性不足，未读取网页"))
		return
	}
	fetchAttempts = len(fetchTargets)
	updateEvidenceStats()
	fetchedResults := fetchResearchDocuments(ctx, fetcher, fetchTargets, budget.MaxConcurrency)
	if err := ctx.Err(); err != nil {
		interruptedResearchRun(store, runID, err, emit)
		return
	}
	// ingestFetchedResults 把抓取结果转成已采纳/拒绝证据。抽成闭包以便 Phase 5 反馈轮复用，
	// 复用同一套去重、来源策略、质量评估与统计逻辑。
	ingestFetchedResults := func(fetchedResults []researchFetchResult) {
		for _, fetched := range fetchedResults {
			result := fetched.Result
			doc := fetched.Document
			err := fetched.Err
			if err != nil {
				rejected++
				emit("research.fetch.failed", map[string]any{"url": result.URL, "title": result.Title, "error": err.Error(), "search_providers": result.Providers})
				emit("research.evidence.rejected", map[string]any{
					"url":              result.URL,
					"title":            result.Title,
					"search_providers": result.Providers,
					"reason":           err.Error(),
				})
				updateEvidenceStats()
				continue
			}
			fetchURL := firstNonEmpty(doc.CanonicalURL, doc.URL, result.URL)
			fetchTitle := firstNonEmpty(doc.Title, result.Title, doc.Domain, fetchURL)
			emit("research.fetch.done", map[string]any{
				"url":              fetchURL,
				"title":            fetchTitle,
				"status_code":      doc.StatusCode,
				"content_type":     doc.ContentType,
				"language":         doc.Language,
				"rendered":         doc.Rendered,
				"search_providers": result.Providers,
			})
			sourceType := classifyResearchSource(fetchURL)
			sourceWeight := researchSourceWeightWithPolicy(sourceType, sourcePolicy)
			if decision := applyResearchSourcePolicy(fetchURL, sourceType, sourcePolicy); !decision.Allowed {
				rejected++
				emit("research.evidence.rejected", map[string]any{
					"url":              fetchURL,
					"title":            fetchTitle,
					"domain":           doc.Domain,
					"source_type":      sourceType,
					"source_weight":    sourceWeight,
					"content_type":     doc.ContentType,
					"language":         doc.Language,
					"rendered":         doc.Rendered,
					"search_providers": result.Providers,
					"reason":           decision.Reason,
				})
				updateEvidenceStats()
				continue
			}
			contentKey := contentFingerprint(doc.Content)
			if contentKey != "" && seenContent[contentKey] {
				rejected++
				emit("research.evidence.rejected", map[string]any{
					"url":              fetchURL,
					"title":            fetchTitle,
					"domain":           doc.Domain,
					"source_type":      sourceType,
					"source_weight":    sourceWeight,
					"content_type":     doc.ContentType,
					"language":         doc.Language,
					"rendered":         doc.Rendered,
					"search_providers": result.Providers,
					"reason":           "duplicate content",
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
					"search_providers":     result.Providers,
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
					"search_providers":    result.Providers,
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
				ID:              "ev-" + uuid.NewString(),
				URL:             result.URL,
				CanonicalURL:    fetchURL,
				Title:           fetchTitle,
				Domain:          doc.Domain,
				SourceType:      sourceType,
				SourceWeight:    sourceWeight,
				Language:        doc.Language,
				Status:          "accepted",
				Reason:          "fetched and extracted readable content",
				Snippet:         firstNonEmpty(doc.Snippet, result.Snippet),
				SearchProviders: result.Providers,
				Score:           score,
				Content:         doc.Content,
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
				"search_providers":      evidence.SearchProviders,
				"score":                 evidence.Score,
				"content_length":        quality.ContentLength,
				"matched_query_terms":   quality.MatchedQueryTerms,
				"accepted_domain_count": acceptedDomainCounts[evidence.Domain],
			})
			updateEvidenceStats()
		}
	}
	ingestFetchedResults(fetchedResults)
	sort.SliceStable(acceptedEvidence, func(i, j int) bool {
		return acceptedEvidence[i].Score > acceptedEvidence[j].Score
	})
	if len(acceptedEvidence) > budget.MaxFetches {
		acceptedEvidence = acceptedEvidence[:budget.MaxFetches]
	}
	for i := range acceptedEvidence {
		acceptedEvidence[i].CitationID = i + 1
	}
	store.Update(runID, func(run *researchrun.Run) {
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
	answer, verificationReport := s.synthesizeVerifiedResearchAnswer(ctx, query, acceptedEvidence, conflictReport, budget.MaxTokens)

	// Phase 5：反馈轮。首轮综合后若存在无支撑/弱支撑结论，且仍有时间与抓取额度，
	// 就用这些结论文本作为补充 query，定向再检索一轮，合并新证据后只重新综合一次。
	if weakClaims := researchWeakClaimQueries(verificationReport); len(weakClaims) > 0 &&
		ctx.Err() == nil && providerCalls < budget.ProviderQuota && fetchAttempts < budget.MaxFetches {
		emit("research.feedback.started", map[string]any{
			"reason":               "supplement unsupported/weak claims",
			"unsupported_claims":   verificationReport.UnsupportedClaims,
			"weak_claims":          verificationReport.WeaklySupportedClaims,
			"followup_query_count": len(weakClaims),
		})
		seenFetchURL := map[string]bool{}
		for _, ev := range acceptedEvidence {
			if key := normalizeURLForDedup(ev.CanonicalURL); key != "" {
				seenFetchURL[key] = true
			}
			if key := normalizeURLForDedup(ev.URL); key != "" {
				seenFetchURL[key] = true
			}
		}
		supplementResults := []webSearchResult{}
		supplementSeen := map[string]bool{}
		remainingProvider := budget.ProviderQuota - providerCalls
		for _, q := range weakClaims {
			if remainingProvider <= 0 || ctx.Err() != nil {
				break
			}
			emit("research.feedback.query.started", map[string]any{"query": q})
			providerCalls++
			remainingProvider--
			found, err := provider.Search(ctx, q, budget.MaxSearchResults)
			if err != nil {
				emit("research.feedback.query.failed", map[string]any{"query": q, "error": err.Error()})
				continue
			}
			for _, r := range found {
				key := normalizeURLForDedup(r.URL)
				if key == "" {
					key = strings.ToLower(strings.TrimSpace(r.URL))
				}
				if key == "" || seenFetchURL[key] || supplementSeen[key] {
					continue
				}
				supplementSeen[key] = true
				supplementResults = append(supplementResults, r)
			}
		}
		if len(supplementResults) > 0 && ctx.Err() == nil {
			remainingFetch := budget.MaxFetches - fetchAttempts
			if remainingFetch < 1 {
				remainingFetch = 1
			}
			supplementTargets := selectResearchFetchTargets(query, supplementResults, remainingFetch, emit)
			if len(supplementTargets) > 0 {
				fetchAttempts += len(supplementTargets)
				updateEvidenceStats()
				before := len(acceptedEvidence)
				ingestFetchedResults(fetchResearchDocuments(ctx, fetcher, supplementTargets, budget.MaxConcurrency))
				if len(acceptedEvidence) > before && ctx.Err() == nil {
					sort.SliceStable(acceptedEvidence, func(i, j int) bool {
						return acceptedEvidence[i].Score > acceptedEvidence[j].Score
					})
					if len(acceptedEvidence) > budget.MaxFetches {
						acceptedEvidence = acceptedEvidence[:budget.MaxFetches]
					}
					for i := range acceptedEvidence {
						acceptedEvidence[i].CitationID = i + 1
					}
					conflictReport = checkResearchConflicts(acceptedEvidence)
					emit("research.feedback.evidence.added", map[string]any{
						"added_count":    len(acceptedEvidence) - before,
						"evidence_count": len(acceptedEvidence),
					})
					emit("research.synthesis.started", map[string]any{"evidence_count": len(acceptedEvidence), "round": "feedback"})
					answer, verificationReport = s.synthesizeVerifiedResearchAnswer(ctx, query, acceptedEvidence, conflictReport, budget.MaxTokens)
				}
			}
		}
		emit("research.feedback.done", map[string]any{
			"unsupported_claims": verificationReport.UnsupportedClaims,
			"weak_claims":        verificationReport.WeaklySupportedClaims,
			"evidence_count":     len(acceptedEvidence),
		})
	}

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
	finalStats := researchrun.Stats{
		QueryCount:            providerCalls,
		SearchResultCount:     len(results),
		FetchCount:            fetchAttempts,
		AcceptedEvidenceCount: len(acceptedEvidence),
		RejectedEvidenceCount: rejected,
	}
	summary := completedResearchSummary(finalStats)
	store.Update(runID, func(run *researchrun.Run) {
		run.Status = researchrun.StatusCompleted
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

type researchEventEmitter func(string, map[string]any)

type researchSearchQueryOutcome struct {
	index   int
	planned ResearchPlanQuery
	found   []webSearchResult
	err     error
}

func collectDeepResearchSearchResults(ctx context.Context, provider webSearchProvider, plan ResearchPlan, budget researchrun.Budget, emit researchEventEmitter) ([]webSearchResult, int, error) {
	if budget.ProviderQuota <= 0 {
		budget.ProviderQuota = len(plan.Queries)
	}
	callCount := min(len(plan.Queries), budget.ProviderQuota)
	for index := callCount; index < len(plan.Queries); index++ {
		emit("research.query.skipped", map[string]any{
			"query":  plan.Queries[index].Text,
			"reason": "provider quota reached",
		})
	}
	if callCount == 0 {
		return nil, 0, nil
	}
	maxConcurrentQueries := budget.MaxConcurrency
	if maxConcurrentQueries <= 0 {
		maxConcurrentQueries = 2
	}
	if maxConcurrentQueries > callCount {
		maxConcurrentQueries = callCount
	}
	sem := make(chan struct{}, maxConcurrentQueries)
	outcomes := make(chan researchSearchQueryOutcome, callCount)
	for index := 0; index < callCount; index++ {
		planned := plan.Queries[index]
		emit("research.query.started", map[string]any{
			"query_id": planned.ID,
			"query":    planned.Text,
			"parallel": true,
		})
		go func(index int, planned ResearchPlanQuery) {
			select {
			case sem <- struct{}{}:
				defer func() { <-sem }()
			case <-ctx.Done():
				outcomes <- researchSearchQueryOutcome{index: index, planned: planned, err: ctx.Err()}
				return
			}
			if err := ctx.Err(); err != nil {
				outcomes <- researchSearchQueryOutcome{index: index, planned: planned, err: err}
				return
			}
			found, err := provider.Search(ctx, planned.Text, budget.MaxSearchResults)
			outcomes <- researchSearchQueryOutcome{index: index, planned: planned, found: found, err: err}
		}(index, planned)
	}

	collected := make([]researchSearchQueryOutcome, callCount)
	for range callCount {
		select {
		case outcome := <-outcomes:
			if outcome.index >= 0 && outcome.index < len(collected) {
				collected[outcome.index] = outcome
			}
		case <-ctx.Done():
			return nil, callCount, ctx.Err()
		}
	}

	results := []webSearchResult{}
	seenResultURL := map[string]bool{}
	for _, outcome := range collected {
		planned := outcome.planned
		if len(results) >= budget.MaxSearchResults {
			emit("research.query.skipped", map[string]any{
				"query":  planned.Text,
				"reason": "search result budget reached",
			})
			continue
		}
		if outcome.err != nil {
			emit("research.query.failed", map[string]any{"query": planned.Text, "error": outcome.err.Error(), "parallel": true})
			continue
		}
		accepted := 0
		for _, result := range outcome.found {
			normalized := normalizeURLForDedup(result.URL)
			if normalized == "" {
				emit("research.query.skipped", map[string]any{
					"query":    planned.Text,
					"url":      result.URL,
					"title":    result.Title,
					"reason":   "invalid url",
					"parallel": true,
				})
				continue
			}
			if seenResultURL[normalized] {
				emit("research.query.skipped", map[string]any{
					"query":    planned.Text,
					"url":      result.URL,
					"title":    result.Title,
					"reason":   "duplicate result",
					"parallel": true,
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
			"parallel":     true,
		})
	}
	return results, callCount, nil
}

type researchFetchCandidate struct {
	Result    webSearchResult
	Relevance float64
}

func selectResearchFetchTargets(query string, results []webSearchResult, maxFetches int, emit researchEventEmitter) []webSearchResult {
	if maxFetches <= 0 {
		maxFetches = 1
	}
	targets := []webSearchResult{}
	lowRelevance := []researchFetchCandidate{}
	for _, result := range rankResearchSearchResults(query, results) {
		relevance := researchSearchResultRelevance(query, result)
		if shouldFetchResearchSearchResult(query, result) {
			if len(targets) >= maxFetches {
				emit("research.query.skipped", map[string]any{
					"url":              result.URL,
					"title":            result.Title,
					"reason":           "fetch budget reached",
					"search_relevance": relevance,
					"search_providers": result.Providers,
				})
				continue
			}
			targets = append(targets, result)
			continue
		}
		lowRelevance = append(lowRelevance, researchFetchCandidate{Result: result, Relevance: relevance})
	}

	selectedFallback := map[string]bool{}
	// 兜底补足：即使已有部分命中，只要数量低于下限，也从低相关候选里按排序补齐，
	// 避免“过滤太狠 → 证据太少 → 综合薄/结论缺支撑”的链路。
	fetchFloor := researchFetchFloor(maxFetches)
	if len(targets) < fetchFloor && len(lowRelevance) > 0 {
		fallbackLimit := max(fetchFloor, fallbackResearchFetchLimit(maxFetches))
		if fallbackLimit > maxFetches {
			fallbackLimit = maxFetches
		}
		for _, candidate := range lowRelevance {
			if len(targets) >= fallbackLimit {
				break
			}
			if !shouldVerifyWeakResearchCandidate(candidate) {
				continue
			}
			targets = append(targets, candidate.Result)
			key := normalizeURLForDedup(candidate.Result.URL)
			if key == "" {
				key = strings.ToLower(strings.TrimSpace(candidate.Result.URL))
			}
			selectedFallback[key] = true
			emit("research.fetch.fallback_selected", map[string]any{
				"url":              candidate.Result.URL,
				"title":            candidate.Result.Title,
				"reason":           "top up below fetch floor",
				"search_relevance": candidate.Relevance,
				"search_providers": candidate.Result.Providers,
			})
		}
	}

	for _, candidate := range lowRelevance {
		key := normalizeURLForDedup(candidate.Result.URL)
		if key == "" {
			key = strings.ToLower(strings.TrimSpace(candidate.Result.URL))
		}
		if selectedFallback[key] {
			continue
		}
		emit("research.query.skipped", map[string]any{
			"url":              candidate.Result.URL,
			"title":            candidate.Result.Title,
			"reason":           "low search result relevance",
			"search_relevance": candidate.Relevance,
			"search_providers": candidate.Result.Providers,
		})
	}
	return targets
}

func shouldVerifyWeakResearchCandidate(candidate researchFetchCandidate) bool {
	if candidate.Relevance > 0 {
		return true
	}
	result := candidate.Result
	if strings.TrimSpace(result.Snippet) == "" {
		return true
	}
	return len(result.Providers) > 1
}

func fallbackResearchFetchLimit(maxFetches int) int {
	if maxFetches <= 1 {
		return 1
	}
	return min(maxFetches, min(4, max(2, maxFetches/4)))
}

// researchFetchFloor 给一次 research 的抓取数量设一个下限，确保综合阶段有足够证据。
func researchFetchFloor(maxFetches int) int {
	if maxFetches <= 1 {
		return maxFetches
	}
	floor := maxFetches / 2
	if floor < 3 {
		floor = 3
	}
	if floor > maxFetches {
		floor = maxFetches
	}
	return floor
}

func rankResearchSearchResults(query string, results []webSearchResult) []webSearchResult {
	ranked := append([]webSearchResult(nil), results...)
	sort.SliceStable(ranked, func(i, j int) bool {
		left := researchSearchResultRelevance(query, ranked[i])
		right := researchSearchResultRelevance(query, ranked[j])
		if left != right {
			return left > right
		}
		if len(ranked[i].Providers) != len(ranked[j].Providers) {
			return len(ranked[i].Providers) > len(ranked[j].Providers)
		}
		return i < j
	})
	return ranked
}

func shouldFetchResearchSearchResult(query string, result webSearchResult) bool {
	concepts := meaningfulResearchConceptTokens(query)
	if len(concepts) == 0 {
		return true
	}
	if strings.TrimSpace(result.Snippet) == "" {
		return true
	}
	text := searchResultRelevanceText(result)
	matched := matchedResearchConceptTokenCount(text, concepts)
	// 放宽抓取门槛：命中任一概念，或综合相关度达到较低阈值即抓取。
	// 中文查询经常只能精确命中 1 个概念词，旧逻辑要求 2 个概念 + relevance>=0.5 会把大量相关页过滤掉。
	if matched >= 1 {
		return true
	}
	return researchSearchResultRelevance(query, result) >= 0.2
}

func researchSearchResultRelevance(query string, result webSearchResult) float64 {
	concepts := meaningfulResearchConceptTokens(query)
	if len(concepts) == 0 {
		return 1
	}
	text := searchResultRelevanceText(result)
	matched := matchedResearchConceptTokenCount(text, concepts)
	if matched == 0 {
		return 0
	}
	score := float64(matched) / float64(len(concepts))
	titleText := strings.ToLower(result.Title)
	titleMatches := matchedResearchConceptTokenCount(titleText, concepts)
	if titleMatches > 0 {
		score += min(0.2, float64(titleMatches)*0.08)
	}
	if len(result.Providers) > 1 {
		score += min(0.12, float64(len(result.Providers)-1)*0.04)
	}
	if score > 1 {
		return 1
	}
	return score
}

func searchResultRelevanceText(result webSearchResult) string {
	return strings.ToLower(strings.Join([]string{
		result.Title,
		result.Snippet,
		result.URL,
		normalizedResearchResultDomain(result.URL),
	}, " "))
}

func meaningfulResearchQueryTokens(query string) []string {
	raw := researchQueryTokens(query)
	out := []string{}
	seen := map[string]bool{}
	for _, token := range raw {
		token = strings.ToLower(strings.TrimSpace(token))
		if token == "" || researchQueryStopToken(token) {
			continue
		}
		if seen[token] {
			continue
		}
		seen[token] = true
		out = append(out, token)
	}
	if len(out) > 12 {
		return out[:12]
	}
	return out
}

// meaningfulResearchConceptTokens 返回“概念级”token（整词，不含 CJK 2-gram 碎片），
// 作为相关度分母使用，避免中文查询被切成大量 bigram 后把分母撑大、relevance 永远过不了阈值。
func meaningfulResearchConceptTokens(query string) []string {
	raw := researchQueryConceptTokens(query)
	out := []string{}
	seen := map[string]bool{}
	for _, token := range raw {
		token = strings.ToLower(strings.TrimSpace(token))
		if token == "" || researchQueryStopToken(token) {
			continue
		}
		if seen[token] {
			continue
		}
		seen[token] = true
		out = append(out, token)
	}
	if len(out) > 12 {
		return out[:12]
	}
	return out
}

func matchedResearchTextConceptCount(text string, tokens []string) int {
	text = strings.ToLower(text)
	matched := 0
	for _, token := range tokens {
		if researchTextMatchesToken(text, token) {
			matched++
		}
	}
	return matched
}

// matchedResearchConceptTokenCount 统计命中的概念数。对 CJK 长概念词，
// 若整词不在文本中，则按其 2-gram 分片做“部分命中”判断，只要有足够分片命中即视为命中该概念，
// 从而兼顾召回（中文换种说法）与分母稳定（按概念而非碎片计数）。
func matchedResearchConceptTokenCount(text string, concepts []string) int {
	text = strings.ToLower(text)
	matched := 0
	for _, concept := range concepts {
		if researchConceptMatchesText(text, concept) {
			matched++
		}
	}
	return matched
}

func researchConceptMatchesText(text, concept string) bool {
	concept = strings.ToLower(strings.TrimSpace(concept))
	if concept == "" {
		return false
	}
	if researchTextMatchesToken(text, concept) {
		return true
	}
	runes := []rune(concept)
	// 非 CJK 概念（英文词）不做分片，直接判定为未命中。
	if researchQueryRuneClass([]rune(concept)[0]) != 2 || len(runes) < 3 {
		return false
	}
	// CJK 长概念：用 2-gram 分片做部分命中。命中过半（或至少 2 片）即认为概念命中。
	total := 0
	hit := 0
	for i := 0; i+2 <= len(runes); i++ {
		total++
		if strings.Contains(text, string(runes[i:i+2])) {
			hit++
		}
	}
	if total == 0 {
		return false
	}
	need := (total + 1) / 2
	if need < 2 {
		need = 2
	}
	if need > total {
		need = total
	}
	return hit >= need
}

func researchTextMatchesToken(text, token string) bool {
	for _, candidate := range researchQueryTokenExpansions(token) {
		candidate = strings.ToLower(strings.TrimSpace(candidate))
		if candidate != "" && strings.Contains(text, candidate) {
			return true
		}
	}
	return false
}

func researchQueryStopToken(token string) bool {
	return map[string]bool{
		"如何": true, "怎么": true, "什么": true, "一下": true, "帮我": true, "请问": true, "请": true,
		"the": true, "and": true, "for": true, "with": true, "about": true, "what": true, "how": true,
		"why": true, "when": true, "where": true, "best": true, "practice": true, "practices": true,
	}[token]
}

func researchQueryTokenExpansions(token string) []string {
	switch token {
	case "落地":
		return []string{"落地", "实践", "实施", "应用", "部署", "production", "implementation", "implement", "deployment", "deploy", "case study"}
	case "智能体", "智能代理":
		return []string{token, "agent", "agents", "ai agent", "autonomous agent"}
	case "架构":
		return []string{"架构", "architecture", "framework", "design"}
	case "方案":
		return []string{"方案", "solution", "approach", "pattern"}
	case "案例":
		return []string{"案例", "case", "case study", "example"}
	default:
		return []string{token}
	}
}

func cancelledResearchRun(store *ResearchRunStore, runID string, emit func(string, map[string]any)) {
	completed := time.Now().UTC()
	stats := currentResearchRunStats(store, runID)
	summary := cancelledResearchSummary(stats)
	store.Update(runID, func(run *researchrun.Run) {
		run.Status = researchrun.StatusCancelled
		run.CompletedAt = &completed
		run.Summary = summary
	})
	emit("research.cancelled", map[string]any{
		"summary": summary,
		"stats":   researchStatsPayload(stats),
	})
}

func interruptedResearchRun(store *ResearchRunStore, runID string, err error, emit func(string, map[string]any)) {
	if errors.Is(err, context.DeadlineExceeded) {
		timedOutResearchRun(store, runID, emit)
		return
	}
	cancelledResearchRun(store, runID, emit)
}

func timedOutResearchRun(store *ResearchRunStore, runID string, emit func(string, map[string]any)) {
	completed := time.Now().UTC()
	stats := currentResearchRunStats(store, runID)
	summary := timedOutResearchSummary(stats)
	store.Update(runID, func(run *researchrun.Run) {
		run.Status = researchrun.StatusError
		run.CompletedAt = &completed
		run.Summary = summary
	})
	emit("research.error", map[string]any{
		"error":   "research timeout",
		"reason":  "timeout",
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
		if evidence := researchEvidenceSliceFromPayload(event.Payload["evidence"]); len(evidence) > 0 {
			return cloneResearchEvidenceWithCitationIDs(evidence)
		}
	}
	evidence := []ResearchEvidence{}
	for _, event := range events {
		if event.Type != "research.evidence.accepted" {
			continue
		}
		if item, ok := researchEvidenceFromPayload(event.Payload["evidence_item"]); ok {
			evidence = append(evidence, item)
		}
	}
	sort.SliceStable(evidence, func(i, j int) bool {
		return evidence[i].Score > evidence[j].Score
	})
	return cloneResearchEvidenceWithCitationIDs(evidence)
}

func researchEvidenceSliceFromPayload(value any) []ResearchEvidence {
	switch typed := value.(type) {
	case []ResearchEvidence:
		return append([]ResearchEvidence(nil), typed...)
	case []any:
		data, err := json.Marshal(typed)
		if err != nil {
			return nil
		}
		var evidence []ResearchEvidence
		if err := json.Unmarshal(data, &evidence); err != nil {
			return nil
		}
		return evidence
	default:
		return nil
	}
}

func researchEvidenceFromPayload(value any) (ResearchEvidence, bool) {
	switch typed := value.(type) {
	case ResearchEvidence:
		return typed, true
	case map[string]any:
		data, err := json.Marshal(typed)
		if err != nil {
			return ResearchEvidence{}, false
		}
		var evidence ResearchEvidence
		if err := json.Unmarshal(data, &evidence); err != nil {
			return ResearchEvidence{}, false
		}
		return evidence, true
	default:
		return ResearchEvidence{}, false
	}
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

func currentResearchRunStats(store *ResearchRunStore, runID string) researchrun.Stats {
	run, ok := store.Get(runID)
	if !ok {
		return researchrun.Stats{}
	}
	return run.Stats
}

func researchStatsPayload(stats researchrun.Stats) map[string]any {
	return map[string]any{
		"query_count":             stats.QueryCount,
		"search_result_count":     stats.SearchResultCount,
		"fetch_count":             stats.FetchCount,
		"accepted_evidence_count": stats.AcceptedEvidenceCount,
		"rejected_evidence_count": stats.RejectedEvidenceCount,
	}
}

func completedResearchSummary(stats researchrun.Stats) string {
	return fmt.Sprintf(
		"已完成联网研究：搜索 %d 组 query，发现 %d 条候选，读取 %d 个网页，采纳 %d 个来源，拒绝 %d 个。",
		stats.QueryCount,
		stats.SearchResultCount,
		stats.FetchCount,
		stats.AcceptedEvidenceCount,
		stats.RejectedEvidenceCount,
	)
}

func cancelledResearchSummary(stats researchrun.Stats) string {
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

func timedOutResearchSummary(stats researchrun.Stats) string {
	if stats.QueryCount == 0 && stats.FetchCount == 0 && stats.AcceptedEvidenceCount == 0 && stats.RejectedEvidenceCount == 0 {
		return "联网研究超时。"
	}
	return fmt.Sprintf(
		"联网研究超时：已搜索 %d 组 query，读取 %d 个网页，采纳 %d 个来源，拒绝 %d 个。",
		stats.QueryCount,
		stats.FetchCount,
		stats.AcceptedEvidenceCount,
		stats.RejectedEvidenceCount,
	)
}

func (s *Server) researchDeepSearchEnabled() bool {
	s.cfgMu.RLock()
	defer s.cfgMu.RUnlock()
	return s.cfg != nil && s.cfg.Search.DeepSearchEnabled
}

func (s *Server) defaultResearchBudget(hint *researchrun.Budget) researchrun.Budget {
	return researchBudgetFromConfigWithFallback(s.researchBudgetConfig(false), config.DefaultResearchBudget(), hint)
}

func defaultResearchBudget(hint *researchrun.Budget) researchrun.Budget {
	return researchBudgetFromConfigWithFallback(config.DefaultResearchBudget(), config.DefaultResearchBudget(), hint)
}

func researchBudgetFromConfigWithFallback(cfg, fallback config.ResearchBudgetConfig, hint *researchrun.Budget) researchrun.Budget {
	cfg = config.NormalizeResearchBudget(cfg, fallback)
	budget := researchrun.Budget{
		MaxQueries:       cfg.MaxQueries,
		MaxSearchResults: cfg.MaxSearchResults,
		MaxFetches:       cfg.MaxFetches,
		MaxConcurrency:   cfg.MaxConcurrency,
		MaxRunSeconds:    cfg.MaxRunSeconds,
		MaxTokens:        cfg.MaxTokens,
		ProviderQuota:    cfg.ProviderQuota,
		Timeout:          time.Duration(cfg.MaxRunSeconds) * time.Second,
	}
	if hint != nil {
		if hint.MaxQueries > 0 {
			budget.MaxQueries = min(hint.MaxQueries, max(budget.MaxQueries, 12))
		}
		if hint.MaxSearchResults > 0 {
			budget.MaxSearchResults = min(hint.MaxSearchResults, max(budget.MaxSearchResults, 60))
		}
		if hint.MaxFetches > 0 {
			budget.MaxFetches = min(hint.MaxFetches, max(budget.MaxFetches, 30))
		}
		if hint.MaxConcurrency > 0 {
			budget.MaxConcurrency = min(hint.MaxConcurrency, max(budget.MaxConcurrency, 10))
		}
		if hint.MaxRunSeconds > 0 {
			budget.MaxRunSeconds = min(hint.MaxRunSeconds, max(budget.MaxRunSeconds, 300))
			budget.Timeout = time.Duration(budget.MaxRunSeconds) * time.Second
		}
		if hint.MaxTokens > 0 {
			budget.MaxTokens = min(hint.MaxTokens, max(budget.MaxTokens, 8000))
		}
		if hint.ProviderQuota > 0 {
			budget.ProviderQuota = min(hint.ProviderQuota, max(budget.ProviderQuota, 10))
		}
	}
	return budget
}

func (s *Server) researchBudgetConfig(deep bool) config.ResearchBudgetConfig {
	s.cfgMu.RLock()
	defer s.cfgMu.RUnlock()
	if s.cfg == nil {
		if deep {
			return config.DefaultDeepResearchBudget()
		}
		return config.DefaultResearchBudget()
	}
	if deep {
		return s.cfg.Research.DeepBudget
	}
	return s.cfg.Research.Budget
}

func (s *Server) deepResearchBudget(budget researchrun.Budget) researchrun.Budget {
	deep := researchBudgetFromConfigWithFallback(s.researchBudgetConfig(true), config.DefaultDeepResearchBudget(), nil)
	budget.MaxQueries = max(budget.MaxQueries, deep.MaxQueries)
	budget.MaxSearchResults = max(budget.MaxSearchResults, deep.MaxSearchResults)
	budget.MaxFetches = max(budget.MaxFetches, deep.MaxFetches)
	budget.MaxConcurrency = max(budget.MaxConcurrency, deep.MaxConcurrency)
	budget.MaxRunSeconds = max(budget.MaxRunSeconds, deep.MaxRunSeconds)
	budget.MaxTokens = max(budget.MaxTokens, deep.MaxTokens)
	budget.ProviderQuota = max(budget.ProviderQuota, deep.ProviderQuota)
	budget.Timeout = time.Duration(budget.MaxRunSeconds) * time.Second
	return budget
}

func deepResearchBudget(budget researchrun.Budget) researchrun.Budget {
	budget.MaxQueries = max(budget.MaxQueries, 12)
	budget.MaxSearchResults = max(budget.MaxSearchResults, 60)
	budget.MaxFetches = max(budget.MaxFetches, 30)
	budget.MaxConcurrency = max(budget.MaxConcurrency, 10)
	budget.MaxRunSeconds = max(budget.MaxRunSeconds, 300)
	budget.MaxTokens = max(budget.MaxTokens, 8000)
	budget.ProviderQuota = max(budget.ProviderQuota, min(budget.MaxQueries, 10))
	budget.Timeout = time.Duration(budget.MaxRunSeconds) * time.Second
	return budget
}

func (s *Server) planResearch(ctx context.Context, query string, budget researchrun.Budget) ResearchPlan {
	goal := query
	questions := []string{query}
	queries := deterministicResearchQueries(query)
	llmEnglishQuery := ""
	if llmPlan, ok := s.llmResearchPlan(ctx, query, budget.MaxQueries); ok {
		if strings.TrimSpace(llmPlan.Goal) != "" {
			goal = strings.TrimSpace(llmPlan.Goal)
		}
		if cleanedQuestions := cleanResearchQuestions(llmPlan.Questions); len(cleanedQuestions) > 0 {
			questions = cleanedQuestions
		}
		queries = append(queries, researchPlanQueriesFromRaw(llmPlan.Queries)...)
		llmEnglishQuery = strings.TrimSpace(llmPlan.EnglishQuery)
	}
	// 先对规划出的查询去重并按预算裁剪。英文双语伴随查询在裁剪之后再加入，
	// 因此它是「附加」的：不占用 MaxQueries 预算，也绝不会挤掉任何已规划的来源查询。
	queries = dedupeResearchPlanQueries(queries)
	if len(queries) > budget.MaxQueries {
		queries = queries[:budget.MaxQueries]
	}
	// Phase 6: 双语平行检索。含中文的查询生成英文等价版本，紧跟在用户原始查询之后
	// （index 1），排在所有派生（site:/LLM 扩展）查询之前，获得与原始查询相邻的高优先级。
	// 优先用 LLM 给出的忠实英文翻译（语义完整）；LLM 不可用/未给翻译时，
	// 降级到字典桥接 bridgeChineseResearchQueryToEnglish（关键词级兜底）。
	//
	// 设计要点：
	//   - 原始查询始终位于 index 0，永不被英文版挤掉，也永不被预算裁剪掉。
	//   - 英文版作为附加平行轨道在裁剪后插入，是 MaxQueries 之外的额外一槽，
	//     不会牺牲任何已规划的来源查询（arxiv/github/article 等）。
	//   - SourceHint 标记为 "english_translation"，供下游优先级与遥测识别双语轨道。
	if englishQuery := researchEnglishCompanionQuery(query, llmEnglishQuery); englishQuery != "" {
		companion := ResearchPlanQuery{Text: englishQuery, SourceHint: "english_translation"}
		// 仅当英文版尚未出现在查询列表时才插入，避免与已有英文 query 重复。
		if !researchPlanQueriesContainText(queries, companion.Text) {
			switch {
			case len(queries) == 0:
				queries = []ResearchPlanQuery{companion}
			default:
				// 在原始查询（index 0）之后插入英文等价版本。
				rest := append([]ResearchPlanQuery{companion}, queries[1:]...)
				queries = append(queries[:1:1], rest...)
			}
		}
	}
	for i := range queries {
		queries[i].ID = "q" + strconv.Itoa(i+1)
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
	if wantsAgentImplementationResearch(lower) {
		queries = append(queries,
			ResearchPlanQuery{Text: query + " AI agent 落地 架构 实践 案例", SourceHint: "article"},
			ResearchPlanQuery{Text: "AI agent implementation architecture best practices production case study", SourceHint: "docs"},
			ResearchPlanQuery{Text: "enterprise AI agent deployment workflow tools guardrails evaluation", SourceHint: "article"},
			ResearchPlanQuery{Text: "AI agent production case studies enterprise implementation examples", SourceHint: "article"},
			ResearchPlanQuery{Text: "AI 智能体 落地 案例 企业 实践 架构 工作流", SourceHint: "article"},
			ResearchPlanQuery{Text: "AI agent deployment examples customer support coding workflow operations", SourceHint: "article"},
		)
	}
	return queries
}

// researchEnglishCompanionQuery 为含中文的研究查询挑一条英文等价 query。
// 优先用 LLM 给出的忠实翻译；若 LLM 未给（或退化成和原文相同），降级到字典桥接。
// 对纯英文/无中文的查询返回空串，避免重复占用预算。
func researchEnglishCompanionQuery(query, llmEnglishQuery string) string {
	if !researchQueryContainsChinese(query) {
		return ""
	}
	english := strings.TrimSpace(llmEnglishQuery)
	// LLM 偶尔会把原文照抄到 english_query，或返回仍含中文的串；这类退化结果不可用，走兜底。
	if english != "" && english != strings.TrimSpace(query) && !researchQueryContainsChinese(english) {
		return english
	}
	// 字典桥接只对「以中文为主」的查询有意义：若查询已大量包含英文 token，
	// 其英文内容在原始查询里已可被检索，桥接只会把英文部分碎片化成噪声
	// （如 "deep research agent 论文" 被切成 "de ee ep ..."）。对这类混合查询直接放弃伴随查询。
	if researchQueryMostlyEnglish(query) {
		return ""
	}
	return bridgeChineseResearchQueryToEnglish(query)
}

// researchQueryMostlyEnglish 判断查询的字母/数字 rune 是否以拉丁（class 1）为主。
// 仅统计字母与数字 rune（忽略空白与标点），当 class-1 rune 占比 ≥ 0.5 时认为查询已以英文为主。
func researchQueryMostlyEnglish(query string) bool {
	latin := 0
	han := 0
	for _, r := range query {
		switch researchQueryRuneClass(r) {
		case 1:
			latin++
		case 2:
			han++
		}
	}
	if latin+han == 0 {
		return false
	}
	return latin*2 >= (latin + han)
}

// researchQueryContainsChinese 判断查询里是否含有汉字（rune class 2）。
func researchQueryContainsChinese(query string) bool {
	for _, r := range query {
		if researchQueryRuneClass(r) == 2 {
			return true
		}
	}
	return false
}

// bridgeChineseResearchQueryToEnglish 把含中文的查询里能识别的概念翻成英文，
// 拼成一条英文 query。无法翻译的概念会被丢弃；若没有任何可翻译概念则返回空串。
func bridgeChineseResearchQueryToEnglish(query string) string {
	concepts := meaningfulResearchConceptTokens(query)
	if len(concepts) == 0 {
		return ""
	}
	hasHan := false
	for _, r := range query {
		if researchQueryRuneClass(r) == 2 {
			hasHan = true
			break
		}
	}
	if !hasHan {
		return ""
	}
	terms := []string{}
	seen := map[string]bool{}
	add := func(t string) {
		t = strings.TrimSpace(t)
		if t == "" || seen[t] {
			return
		}
		seen[t] = true
		terms = append(terms, t)
	}
	for _, concept := range concepts {
		if en, ok := researchConceptEnglishHint(concept); ok {
			for _, t := range en {
				add(t)
			}
			continue
		}
		// 纯英文/数字概念直接保留。
		if len(concept) > 0 && researchQueryRuneClass([]rune(concept)[0]) == 1 {
			add(concept)
		}
	}
	if len(terms) < 2 {
		return ""
	}
	if len(terms) > 8 {
		terms = terms[:8]
	}
	return strings.Join(terms, " ")
}

// researchConceptEnglishHint 给常见中文概念一个英文译法。优先复用 token 展开表里的英文项。
func researchConceptEnglishHint(concept string) ([]string, bool) {
	concept = strings.ToLower(strings.TrimSpace(concept))
	if concept == "" {
		return nil, false
	}
	if en, ok := researchConceptEnglishDict[concept]; ok {
		return en, true
	}
	english := []string{}
	seen := map[string]bool{}
	addEnglish := func(values []string) {
		for _, v := range values {
			v = strings.TrimSpace(v)
			if v == "" || seen[strings.ToLower(v)] {
				continue
			}
			seen[strings.ToLower(v)] = true
			english = append(english, v)
		}
	}
	// 先在词内做滑动窗口（2-4 rune）匹配已知词典，捕捉未分词中文串里的“智能体/大模型”等术语。
	runes := []rune(concept)
	for size := 4; size >= 2; size-- {
		for i := 0; i+size <= len(runes); i++ {
			if en, ok := researchConceptEnglishDict[string(runes[i:i+size])]; ok {
				addEnglish(en)
			}
		}
	}
	// 退而求其次：从 2-gram 展开表里收集英文项。
	for i := 0; i+2 <= len(runes); i++ {
		for _, exp := range researchQueryTokenExpansions(string(runes[i : i+2])) {
			exp = strings.TrimSpace(exp)
			if exp == "" || seen[strings.ToLower(exp)] {
				continue
			}
			if len([]rune(exp)) > 0 && researchQueryRuneClass([]rune(exp)[0]) == 1 {
				seen[strings.ToLower(exp)] = true
				english = append(english, exp)
			}
		}
	}
	if len(english) == 0 {
		return nil, false
	}
	return english, true
}

var researchConceptEnglishDict = map[string][]string{
	"智能体":  {"AI agent"},
	"智能代理": {"AI agent"},
	"大模型":  {"large language model", "LLM"},
	"语言模型": {"language model"},
	"落地":   {"implementation", "production"},
	"部署":   {"deployment"},
	"架构":   {"architecture"},
	"方案":   {"solution"},
	"案例":   {"case study"},
	"实践":   {"best practices"},
	"工作流":  {"workflow"},
	"工具":   {"tools"},
	"评估":   {"evaluation"},
	"企业":   {"enterprise"},
	"开源":   {"open source"},
	"框架":   {"framework"},
	"性能":   {"performance"},
	"优化":   {"optimization"},
	"对比":   {"comparison"},
	"教程":   {"tutorial"},
	"原理":   {"how it works", "principle"},
}

func wantsAgentImplementationResearch(lower string) bool {
	return containsAny(lower,
		"agent", "智能体", "智能代理", "autogpt", "langchain", "crewai",
	) && containsAny(lower,
		"落地", "实践", "实施", "应用", "架构", "方案", "案例", "部署", "implementation", "production", "deploy", "deployment", "case study",
	)
}

func wantsAcademicResearch(lower string) bool {
	return containsAny(lower,
		"论文", "学术", "paper", "papers", "arxiv", "openreview", "conference", "survey", "综述",
	)
}

func wantsMedicalResearch(lower string) bool {
	return containsAny(lower,
		"医学", "医疗", "临床", "诊断", "治疗", "药物", "疾病", "患者", "health", "medical", "clinical", "medicine", "disease", "therapy", "treatment", "drug", "pubmed",
	)
}

func wantsGitHubResearch(lower string) bool {
	return containsAny(lower,
		"github", "开源", "源码", "repo", "repository", "repositories", "代码实现", "实现项目",
	)
}

func wantsNamedOpenSourceProjectResearch(lower string) bool {
	return containsAny(lower,
		"langchain", "crewai", "autogpt", "llamaindex", "autogen", "dify", "flowise", "open source",
	)
}

func wantsPackageResearch(lower string) bool {
	return containsAny(lower,
		"npm", "node", "nodejs", "javascript package", "typescript package",
		"crate", "crates.io", "rust crate",
		"maven", "gradle", "java package", "artifact",
		"package", "library", "sdk", "依赖", "包", "库",
	)
}

func wantsTechnicalResearch(lower string) bool {
	return wantsAgentImplementationResearch(lower) ||
		wantsGitHubResearch(lower) ||
		wantsNamedOpenSourceProjectResearch(lower) ||
		wantsPackageResearch(lower) ||
		containsAny(lower,
			"编程", "开发", "代码", "技术", "系统", "架构", "工程", "部署", "框架", "api", "sdk", "software", "developer", "architecture", "deployment", "framework", "workflow", "agent",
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

// researchPlanQueriesContainText 判断查询列表中是否已存在与 text 等价的查询，
// 大小写/首尾空白不敏感，与 dedupeResearchPlanQueries 的去重口径一致。
// 用于在追加英文双语伴随查询前避免与已有英文 query 重复。
func researchPlanQueriesContainText(queries []ResearchPlanQuery, text string) bool {
	target := strings.ToLower(strings.TrimSpace(text))
	if target == "" {
		return false
	}
	for _, query := range queries {
		if strings.ToLower(strings.TrimSpace(query.Text)) == target {
			return true
		}
	}
	return false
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
格式：{"goal":"研究目标","questions":["子问题1","子问题2"],"queries":[{"text":"query1","source_hint":"paper|github|docs|official|product|article|community"}],"english_query":"faithful English translation of the user's query"}
要求：
- 生成适合搜索引擎的短 query。
- 保留用户核心意图。
- 中英文可混合，必要时加入英文术语。
- 当用户问题包含中文时，english_query 必须是这条问题的忠实、自然的英文翻译（不是关键词堆砌），用于检索英文资料；若用户问题本身已是英文，english_query 留空。
- source_hint 只能使用 paper、github、docs、official、product、article、community 之一；不确定就留空。
- 最多生成 ` + strconv.Itoa(maxQueries) + ` 条。
- 不要回答问题。`
	// 规划输出 token 随 query 数放大，避免子问题/英文术语 query 被截断。
	planTokens := 200 + maxQueries*80
	if planTokens < 320 {
		planTokens = 320
	}
	if planTokens > 1200 {
		planTokens = 1200
	}
	text, err := llmClient.Chat(ctx, providerName, model, system, "用户问题："+query, planTokens)
	if err != nil {
		return llmResearchPlan{}, false
	}
	var parsed llmResearchPlan
	if err := json.Unmarshal([]byte(extractJSONObject(text)), &parsed); err != nil {
		return llmResearchPlan{}, false
	}
	return parsed, len(parsed.Queries) > 0 || strings.TrimSpace(parsed.Goal) != "" || strings.TrimSpace(parsed.EnglishQuery) != "" || len(cleanResearchQuestions(parsed.Questions)) > 0
}

func (s *Server) webSearchProvider() webSearchProvider {
	provider := s.researchProvider
	if provider == nil {
		s.cfgMu.RLock()
		var web config.ResearchWebSearchConfig
		var agentProviderName string
		var agentProvider config.Provider
		var agentModel string
		if s.cfg != nil {
			web = s.cfg.Research.WebSearch
			agentProviderName, agentProvider, agentModel = configuredAgentProvider(s.cfg.Agent, s.cfg.Providers)
		}
		s.cfgMu.RUnlock()
		provider = defaultResearchProviderFromWebSearchConfigWithHostedWebSearch(
			web,
			agentProviderName,
			agentProvider,
			agentModel,
			s.ensureOpenAIWebSearchCapabilityCache(),
			s.ensureDeepSeekWebSearchCapabilityCache(),
		)
	}
	return cachedResearchProvider{inner: provider, cache: s.ensureResearchCache()}
}

func defaultResearchProviderFromWebSearchConfig(web config.ResearchWebSearchConfig) defaultResearchProvider {
	return defaultResearchProviderFromWebSearchConfigWithOpenAIWebSearch(web, config.Provider{}, "", nil)
}

func defaultResearchProviderFromWebSearchConfigWithOpenAIWebSearch(web config.ResearchWebSearchConfig, agentProvider config.Provider, agentModel string, openAIWebSearchCache *openAIWebSearchCapabilityCache) defaultResearchProvider {
	return defaultResearchProviderFromWebSearchConfigWithHostedWebSearch(web, "", agentProvider, agentModel, openAIWebSearchCache, nil)
}

func defaultResearchProviderFromWebSearchConfigWithHostedWebSearch(web config.ResearchWebSearchConfig, agentProviderName string, agentProvider config.Provider, agentModel string, openAIWebSearchCache, deepSeekWebSearchCache *openAIWebSearchCapabilityCache) defaultResearchProvider {
	client := researchHTTPClient(web.ProxyURL, 15*time.Second)
	provider := defaultResearchProvider{
		duckDuckGo: duckDuckGoHTMLProvider{client: client},
		bing:       bingHTMLProvider{client: client},
		wikipedia:  wikipediaProvider{client: client, language: "en"},
		stackEx:    stackExchangeProvider{client: client, site: "stackoverflow"},
		hackerNews: hackerNewsAlgoliaProvider{client: client},
		semantic:   semanticScholarProvider{client: client},
		openAlex:   openAlexProvider{client: client},
		crossref:   crossrefProvider{client: client},
		pubmed:     europePMCProvider{client: client},
		gitlab:     gitLabProjectProvider{client: client},
		npm:        npmPackageProvider{client: client},
		crates:     cratesPackageProvider{client: client},
		maven:      mavenCentralProvider{client: client},
		arxiv:      arxivAtomProvider{client: client},
		github:     githubRepositoryProvider{client: client},
		brave:      braveSearchAPIProvider{client: client, apiKey: strings.TrimSpace(web.BraveAPIKey)},
		serpAPI:    serpAPISearchProvider{client: client, apiKey: strings.TrimSpace(web.SerpAPIKey)},
		googleCSE:  googleCustomSearchProvider{client: client, apiKey: strings.TrimSpace(web.GoogleAPIKey), cx: strings.TrimSpace(web.GoogleCX)},
	}
	openAIWebSearchEnabled := shouldEnableOpenAIWebSearch(agentProvider, agentModel)
	deepSeekWebSearchEnabled := shouldEnableDeepSeekWebSearch(agentProviderName, agentProvider)
	if openAIWebSearchEnabled {
		provider.openAIWeb = openAIWebSearchProvider{
			client:          client,
			baseURL:         agentProvider.BaseURL,
			apiKey:          agentProvider.APIKey,
			model:           agentModel,
			capabilityCache: openAIWebSearchCache,
		}
	}
	if deepSeekWebSearchEnabled {
		provider.deepSeekWeb = deepSeekWebSearchProvider{
			client:          researchHTTPClient(web.ProxyURL, deepSeekWebSearchTimeout),
			baseURL:         deepSeekAnthropicSearchBaseURL(agentProvider),
			apiKey:          agentProvider.APIKey,
			model:           deepSeekWebSearchModel(agentModel),
			capabilityCache: deepSeekWebSearchCache,
		}
	}
	for _, endpoint := range normalizedResearchSearchList(web.SearxNGEndpoints) {
		provider.searxng = append(provider.searxng, searxNGProvider{client: client, endpoint: endpoint})
	}
	providerNames := normalizedResearchProviderList(web.Providers)
	if openAIWebSearchEnabled || deepSeekWebSearchEnabled {
		if len(providerNames) == 0 {
			providerNames = defaultResearchProviderNames()
		}
	}
	if openAIWebSearchEnabled {
		providerNames = prependResearchProviderName(providerNames, "openai_web_search")
	}
	if deepSeekWebSearchEnabled {
		providerNames = prependResearchProviderName(providerNames, "deepseek_web_search")
	}
	provider.providers = buildConfiguredResearchProviders(provider, providerNames, client)
	return provider
}

func (s *Server) ensureOpenAIWebSearchCapabilityCache() *openAIWebSearchCapabilityCache {
	if s.openAIWebSearchCache != nil {
		return s.openAIWebSearchCache
	}
	s.openAIWebSearchCacheMu.Lock()
	defer s.openAIWebSearchCacheMu.Unlock()
	if s.openAIWebSearchCache == nil {
		s.openAIWebSearchCache = newOpenAIWebSearchCapabilityCache(time.Hour, 5*time.Minute)
	}
	return s.openAIWebSearchCache
}

func (s *Server) ensureDeepSeekWebSearchCapabilityCache() *openAIWebSearchCapabilityCache {
	if s.deepSeekWebSearchCache != nil {
		return s.deepSeekWebSearchCache
	}
	s.deepSeekWebSearchCacheMu.Lock()
	defer s.deepSeekWebSearchCacheMu.Unlock()
	if s.deepSeekWebSearchCache == nil {
		s.deepSeekWebSearchCache = newOpenAIWebSearchCapabilityCache(time.Hour, 5*time.Minute)
	}
	return s.deepSeekWebSearchCache
}

func shouldEnableOpenAIWebSearch(provider config.Provider, model string) bool {
	return strings.TrimSpace(provider.APIKey) != "" && isGPTModel(model)
}

func shouldEnableDeepSeekWebSearch(providerName string, provider config.Provider) bool {
	return strings.TrimSpace(provider.APIKey) != "" && isDeepSeekProvider(providerName, provider)
}

func isDeepSeekProvider(providerName string, provider config.Provider) bool {
	if strings.Contains(strings.ToLower(strings.TrimSpace(providerName)), "deepseek") {
		return true
	}
	parsed, err := url.Parse(strings.TrimSpace(provider.BaseURL))
	if err != nil {
		return false
	}
	return strings.Contains(strings.ToLower(parsed.Hostname()), "deepseek.com")
}

func deepSeekAnthropicSearchBaseURL(provider config.Provider) string {
	raw := strings.TrimRight(strings.TrimSpace(provider.BaseURL), "/")
	if raw == "" {
		return "https://api.deepseek.com/anthropic"
	}
	parsed, err := url.Parse(raw)
	if err != nil {
		return "https://api.deepseek.com/anthropic"
	}
	if parsed.Scheme == "" {
		parsed.Scheme = "https"
	}
	if strings.Contains(strings.ToLower(parsed.Hostname()), "deepseek.com") {
		parsed.RawQuery = ""
		parsed.Fragment = ""
		parts := strings.Split(strings.Trim(parsed.Path, "/"), "/")
		kept := []string{}
		for _, part := range parts {
			if part == "" {
				continue
			}
			kept = append(kept, part)
			if strings.EqualFold(part, "anthropic") {
				break
			}
		}
		if len(kept) == 0 || !strings.EqualFold(kept[len(kept)-1], "anthropic") {
			kept = []string{"anthropic"}
		}
		parsed.Path = "/" + strings.Join(kept, "/")
		return strings.TrimRight(parsed.String(), "/")
	}
	return "https://api.deepseek.com/anthropic"
}

func deepSeekWebSearchModel(agentModel string) string {
	return "deepseek-v4-pro"
}

func isGPTModel(model string) bool {
	model = strings.ToLower(strings.TrimSpace(model))
	model = strings.TrimPrefix(model, "openai/")
	model = strings.TrimPrefix(model, "models/")
	return strings.HasPrefix(model, "gpt-")
}

func prependResearchProviderName(names []string, name string) []string {
	name = strings.TrimSpace(name)
	if name == "" {
		return names
	}
	out := []string{name}
	for _, existing := range names {
		if existing == name {
			continue
		}
		out = append(out, existing)
	}
	return out
}

func researchHTTPClient(proxyURL string, timeout time.Duration) *http.Client {
	if timeout <= 0 {
		timeout = 15 * time.Second
	}
	transport := http.DefaultTransport.(*http.Transport).Clone()
	if proxyURL = strings.TrimSpace(proxyURL); proxyURL != "" {
		if parsed, err := url.Parse(proxyURL); err == nil && parsed.Scheme != "" && parsed.Host != "" {
			transport.Proxy = http.ProxyURL(parsed)
		}
	}
	return &http.Client{Timeout: timeout, Transport: transport}
}

func buildConfiguredResearchProviders(provider defaultResearchProvider, names []string, client *http.Client) []namedWebSearchProvider {
	if len(names) == 0 {
		names = defaultResearchProviderNames()
	}
	out := []namedWebSearchProvider{}
	for _, name := range names {
		switch name {
		case "bing":
			out = append(out, namedWebSearchProvider{name: "bing", provider: provider.bing})
		case "duckduckgo":
			out = append(out, namedWebSearchProvider{name: "duckduckgo", provider: provider.duckDuckGo})
		case "wikipedia":
			out = append(out,
				namedWebSearchProvider{name: "wikipedia_en", provider: wikipediaProvider{client: client, language: "en"}},
				namedWebSearchProvider{name: "wikipedia_zh", provider: wikipediaProvider{client: client, language: "zh"}},
			)
		case "stackexchange":
			out = append(out, namedWebSearchProvider{name: "stackoverflow", provider: provider.stackEx})
		case "hackernews":
			out = append(out, namedWebSearchProvider{name: "hackernews", provider: provider.hackerNews})
		case "semantic_scholar":
			out = append(out, namedWebSearchProvider{name: "semantic_scholar", provider: provider.semantic})
		case "openalex":
			out = append(out, namedWebSearchProvider{name: "openalex", provider: provider.openAlex})
		case "crossref":
			out = append(out, namedWebSearchProvider{name: "crossref", provider: provider.crossref})
		case "pubmed":
			out = append(out, namedWebSearchProvider{name: "pubmed", provider: provider.pubmed})
		case "github":
			out = append(out, namedWebSearchProvider{name: "github", provider: provider.github})
		case "gitlab":
			out = append(out, namedWebSearchProvider{name: "gitlab", provider: provider.gitlab})
		case "npm":
			out = append(out, namedWebSearchProvider{name: "npm", provider: provider.npm})
		case "crates":
			out = append(out, namedWebSearchProvider{name: "crates", provider: provider.crates})
		case "maven":
			out = append(out, namedWebSearchProvider{name: "maven", provider: provider.maven})
		case "arxiv":
			out = append(out, namedWebSearchProvider{name: "arxiv", provider: provider.arxiv})
		case "searxng":
			for i, searx := range provider.searxng {
				providerName := "searxng"
				if len(provider.searxng) > 1 {
					providerName = fmt.Sprintf("searxng_%d", i+1)
				}
				out = append(out, namedWebSearchProvider{name: providerName, provider: searx})
			}
		case "brave":
			if provider.brave.apiKey != "" {
				out = append(out, namedWebSearchProvider{name: "brave", provider: provider.brave})
			}
		case "serpapi":
			if provider.serpAPI.apiKey != "" {
				out = append(out, namedWebSearchProvider{name: "serpapi", provider: provider.serpAPI})
			}
		case "google_cse":
			if provider.googleCSE.apiKey != "" && provider.googleCSE.cx != "" {
				out = append(out, namedWebSearchProvider{name: "google_cse", provider: provider.googleCSE})
			}
		case "openai_web_search":
			if strings.TrimSpace(provider.openAIWeb.apiKey) != "" && strings.TrimSpace(provider.openAIWeb.model) != "" {
				out = append(out, namedWebSearchProvider{name: "openai_web_search", provider: provider.openAIWeb})
			}
		case "deepseek_web_search":
			if strings.TrimSpace(provider.deepSeekWeb.apiKey) != "" && strings.TrimSpace(provider.deepSeekWeb.model) != "" {
				out = append(out, namedWebSearchProvider{name: "deepseek_web_search", provider: provider.deepSeekWeb})
			}
		}
	}
	return out
}

func defaultResearchProviderNames() []string {
	return []string{"bing", "duckduckgo", "wikipedia", "stackexchange", "hackernews", "semantic_scholar", "openalex", "crossref", "pubmed", "github", "gitlab", "npm", "crates", "maven", "arxiv", "searxng", "brave", "serpapi", "google_cse"}
}

func normalizedResearchProviderList(values []string) []string {
	out := []string{}
	seen := map[string]bool{}
	for _, value := range values {
		value = strings.ToLower(strings.TrimSpace(value))
		value = strings.ReplaceAll(value, "-", "_")
		value = strings.ReplaceAll(value, " ", "_")
		switch value {
		case "ddg":
			value = "duckduckgo"
		case "stack_overflow", "stackoverflow":
			value = "stackexchange"
		case "google", "google_custom_search":
			value = "google_cse"
		case "hn", "hacker_news":
			value = "hackernews"
		case "semantic", "semanticscholar", "semantic_scholar_graph":
			value = "semantic_scholar"
		case "open_alex":
			value = "openalex"
		case "openai_search", "openai_web", "openai_web_search":
			value = "openai_web_search"
		case "deepseek_search", "deepseek_web", "deepseek_web_search":
			value = "deepseek_web_search"
		case "cross_ref":
			value = "crossref"
		case "pub_med", "europepmc", "europe_pmc":
			value = "pubmed"
		case "git_lab":
			value = "gitlab"
		case "node", "nodejs", "npmjs":
			value = "npm"
		case "crate", "crates_io", "rust":
			value = "crates"
		case "maven_central", "mvn", "java":
			value = "maven"
		}
		if value == "" || seen[value] {
			continue
		}
		seen[value] = true
		out = append(out, value)
	}
	return out
}

func normalizedResearchSearchList(values []string) []string {
	out := []string{}
	seen := map[string]bool{}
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

func (s *Server) synthesizeResearchAnswer(ctx context.Context, query string, evidence []ResearchEvidence, maxTokens int) string {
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
	// 综合输出预算：maxTokens 是配置上限，实际回复 token 按问题复杂度和证据量动态分配。
	synthTokens := researchSynthesisTokens(query, evidence, maxTokens)
	// 单条证据摘录长度也随预算放大，保证综合器有足够上下文支撑结论。
	excerptLimit := researchEvidenceExcerptLimit(maxTokens)
	var b strings.Builder
	for _, item := range evidence {
		fmt.Fprintf(&b, "[%d] %s (%s)\n", item.CitationID, item.Title, firstNonEmpty(item.CanonicalURL, item.URL))
		excerpt := item.Content
		if len([]rune(excerpt)) > excerptLimit {
			excerpt = string([]rune(excerpt)[:excerptLimit]) + "\n..."
		}
		fmt.Fprintf(&b, "%s\n\n", excerpt)
	}
	system := `你是 LazyTool 的联网研究综合器。请只基于给定证据回答用户。
证据以「[编号] 标题 (URL)」开头，后跟该来源正文。引用规则是硬性要求：
- 每个 [n] 必须是上面证据清单里真实存在的编号；严禁编造或猜测不存在的编号。
- 句子里的 [n] 必须由第 n 条证据正文直接支撑；某句若无任何证据支撑，就不要写它，或写出来但不加引用（不要硬凑引用）。
- 一个断句尽量只承载一个事实并就近标注它的来源 [n]，不要把多个不相关事实塞进一句再笼统挂一串引用。
其他要求：
- 结论先行。
- 根据用户问题选择结构，不要套固定栏目。学习类问题优先给学习路径、练习项目、资源选择和避坑；方案/选型类问题再按目标、选项、取舍、下一步组织；资料调研类问题突出来源脉络和可信度。
- 不要编造证据外事实；证据不足要明说，但已有证据支持的结论要充分展开，不要无谓收缩。
- 不要输出 JSON。`
	prompt := "用户问题：" + query + "\n\n证据：\n" + b.String() + "\n请给出中文回答。"
	text, err := llmClient.Chat(ctx, providerName, model, system, prompt, synthTokens)
	if err != nil {
		return fallbackResearchAnswer(query, evidence)
	}
	return strings.TrimSpace(text)
}

// researchSynthesisTokens 在配置上限内动态分配“最终回答”输出 token。
func researchSynthesisTokens(query string, evidence []ResearchEvidence, maxTokens int) int {
	capTokens := maxTokens
	if capTokens <= 0 {
		capTokens = 4000
	}
	if capTokens < config.ResearchMinTokens {
		capTokens = config.ResearchMinTokens
	}
	if capTokens > config.ResearchMaxTokens {
		capTokens = config.ResearchMaxTokens
	}

	lower := strings.ToLower(strings.TrimSpace(query))
	queryRunes := len([]rune(lower))
	totalEvidenceRunes := 0
	for _, item := range evidence {
		totalEvidenceRunes += len([]rune(item.Content))
	}

	tokens := 1500
	tokens += min(queryRunes*18, 3600)
	tokens += min(len(researchQueryConceptTokens(lower))*120, 1800)

	if containsAny(
		lower,
		"详细", "系统", "完整", "全面", "深入", "展开", "长文", "路线", "路径",
		"方案", "计划", "对比", "比较", "评估", "实践", "项目", "风险", "下一步",
		"detailed", "comprehensive", "complete", "in-depth", "roadmap", "guide",
		"plan", "compare", "comparison", "evaluate", "practice", "project", "next steps",
	) {
		tokens += 3200
	}
	if wantsTechnicalResearch(lower) || wantsAcademicResearch(lower) {
		tokens += 1200
	}

	switch {
	case len(evidence) >= 10:
		tokens += 6000
	case len(evidence) >= 6:
		tokens += 4200
	case len(evidence) >= 3:
		tokens += 2200
	case len(evidence) >= 1:
		tokens += 500
	}

	if totalEvidenceRunes > 0 {
		tokens += min(totalEvidenceRunes/2, capTokens/2)
	}

	if capTokens >= 32000 {
		scale := 0.18
		switch {
		case queryRunes >= 120 || len(evidence) >= 10 || totalEvidenceRunes >= 40000:
			scale = 0.62
		case queryRunes >= 60 || len(evidence) >= 6 || totalEvidenceRunes >= 18000:
			scale = 0.42
		case queryRunes >= 32 || len(evidence) >= 3 || totalEvidenceRunes >= 6000:
			scale = 0.28
		}
		if containsAny(
			lower,
			"详细", "系统", "完整", "全面", "深入", "展开", "长文", "路线", "路径",
			"方案", "计划", "对比", "比较", "评估", "实践", "项目", "风险", "下一步",
			"detailed", "comprehensive", "complete", "in-depth", "roadmap", "guide",
			"plan", "compare", "comparison", "evaluate", "practice", "project", "next steps",
		) {
			scale += 0.08
		}
		if wantsTechnicalResearch(lower) || wantsAcademicResearch(lower) {
			scale += 0.04
		}
		target := int(float64(capTokens) * scale)
		if target > tokens {
			tokens = target
		}
	}

	if tokens < config.ResearchMinTokens {
		tokens = config.ResearchMinTokens
	}
	if tokens > capTokens {
		tokens = capTokens
	}
	return tokens
}

// researchEvidenceExcerptLimit 给单条证据摘录一个随预算缩放的 rune 上限。
func researchEvidenceExcerptLimit(budgetTokens int) int {
	switch {
	case budgetTokens >= 64000:
		return 12000
	case budgetTokens >= 32000:
		return 8000
	case budgetTokens >= 12000:
		return 5000
	case budgetTokens >= 8000:
		return 4000
	case budgetTokens >= 4000:
		return 3000
	default:
		return 2000
	}
}

func (s *Server) synthesizeVerifiedResearchAnswer(ctx context.Context, query string, evidence []ResearchEvidence, conflictReport ResearchConflictReport, maxTokens int) (string, ResearchVerificationReport) {
	answer := s.synthesizeResearchAnswer(ctx, query, evidence, maxTokens)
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
	b.WriteString("结论：已完成联网检索，但综合答案模型当前不可用（未配置应用驱动 AI 的 provider/model，或综合调用失败）。下面先给出已采纳来源的证据摘要。\n\n")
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
	case researchHostMatches(host, "gitlab.com"):
		return "github"
	case researchHostMatches(host, "arxiv.org"),
		researchHostMatches(host, "openreview.net"),
		researchHostMatches(host, "acm.org"),
		researchHostMatches(host, "ieee.org"),
		researchHostMatches(host, "semanticscholar.org"),
		researchHostMatches(host, "openalex.org"),
		researchHostMatches(host, "doi.org"),
		researchHostMatches(host, "crossref.org"),
		researchHostMatches(host, "pubmed.ncbi.nlm.nih.gov"),
		researchHostMatches(host, "europepmc.org"),
		strings.HasSuffix(host, ".scholar.google.com"):
		return "paper"
	case researchHostMatches(host, "npmjs.com"),
		researchHostMatches(host, "crates.io"),
		researchHostMatches(host, "central.sonatype.com"),
		researchHostMatches(host, "search.maven.org"):
		return "docs"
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
	for _, token := range meaningfulResearchQueryTokens(query) {
		if researchTextMatchesToken(lower, token) {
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
	requiredMatches := min(2, len(meaningfulResearchQueryTokens(query)))
	if (sourceType == "community" || sourceType == "social") && quality.MatchedQueryTerms <= 1 && score < 0.62 {
		quality.Reason = "weak source with low relevance"
		return quality
	}
	if requiredMatches > 0 && quality.MatchedQueryTerms < requiredMatches {
		quality.Reason = "low query relevance"
		return quality
	}
	return quality
}

func countResearchQueryMatches(query string, doc fetchedDocument) int {
	haystack := strings.ToLower(doc.Title + " " + doc.Domain + " " + doc.Content)
	return matchedResearchTextConceptCount(haystack, meaningfulResearchQueryTokens(query))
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

// researchQueryConceptTokens 与 researchQueryTokens 相同的分词方式，但不对 CJK 串做 2-gram 展开，
// 只保留整词（含较长 CJK 串）。用于相关度的分母，避免中文被碎片化。
func researchQueryConceptTokens(query string) []string {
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
		runes := []rune(token)
		if len(runes) >= 2 {
			tokens = append(tokens, token)
		}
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

// researchWeakClaimQueries 从校验报告里挑出无支撑/弱支撑结论文本，整理成补充检索 query。
// 优先无支撑结论；去掉引用标记，做长度裁剪与去重，最多返回 3 条，控制额外检索成本。
func researchWeakClaimQueries(report ResearchVerificationReport) []string {
	raw := append(append([]string{}, report.UnsupportedClaimTexts...), report.WeakClaimTexts...)
	queries := []string{}
	seen := map[string]bool{}
	for _, text := range raw {
		text = strings.TrimSpace(stripResearchCitations(text))
		if len([]rune(text)) < 6 {
			continue
		}
		if len([]rune(text)) > 60 {
			text = string([]rune(text)[:60])
		}
		key := strings.ToLower(text)
		if seen[key] {
			continue
		}
		seen[key] = true
		queries = append(queries, text)
		if len(queries) >= 3 {
			break
		}
	}
	return queries
}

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
	citationNotes := []string{}
	if len(report.InvalidCitations) > 0 {
		citationNotes = append(citationNotes, fmt.Sprintf("已移除无效引用 ID %s。", formatCitationIDs(report.InvalidCitations)))
	}
	needsEvidenceReview := report.UnsupportedClaims > 0 || report.WeaklySupportedClaims > 0
	if !needsEvidenceReview {
		if len(citationNotes) == 0 {
			return strings.TrimSpace(answer)
		}
		return strings.TrimSpace(answer) + "\n\n证据校验提示：" + strings.Join(citationNotes, " ")
	}
	notes := []string{"部分结论的证据支撑偏弱或不足，建议复核关键来源后再采用。"}
	reviewClaims := append([]string{}, report.UnsupportedClaimTexts...)
	reviewClaims = append(reviewClaims, report.WeakClaimTexts...)
	if len(reviewClaims) > 0 {
		notes = append(notes, "优先复核："+formatResearchReviewClaims(reviewClaims))
	}
	notes = append(citationNotes, notes...)
	if len(notes) == 0 {
		return strings.TrimSpace(answer)
	}
	return strings.TrimSpace(answer) + "\n\n证据复核提示：" + strings.Join(notes, " ")
}

func formatResearchReviewClaims(claims []string) string {
	out := []string{}
	seen := map[string]bool{}
	for _, claim := range claims {
		claim = strings.TrimSpace(citationRefRe.ReplaceAllString(claim, ""))
		if claim == "" {
			continue
		}
		claim = clampResearchText(claim, 80)
		key := strings.ToLower(claim)
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, "“"+claim+"”")
		if len(out) >= 2 {
			break
		}
	}
	return strings.Join(out, "、")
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
		// 逐句校验：一行常常塞多个独立结论 + 一组尾部引用（如「…[2][5]」）。
		// 整行打散成 token 去比对会让分母虚高、相似度被稀释，导致有据结论被误判为弱/无支撑。
		// 拆成句子后，每句单独跟它自己（或同行尾部）的引用算重叠，判定更贴近真实支撑度。
		lineCitations := researchLineCitationIDs(line, evidenceByCitation)
		sentences := splitResearchClaimSentences(line)
		if len(sentences) == 0 {
			if len([]rune(line)) < 6 {
				continue
			}
			checks = append(checks, checkResearchAnswerClaim(line, lineCitations, evidenceByCitation))
			continue
		}
		for _, sentence := range sentences {
			if len([]rune(strings.TrimSpace(stripResearchCitations(sentence)))) < 6 {
				continue
			}
			// 句内自带引用优先；没有就回退到整行尾部引用（中文常把引用放在段末）。
			sentCitations := researchLineCitationIDs(sentence, evidenceByCitation)
			if len(sentCitations) == 0 {
				sentCitations = lineCitations
			}
			checks = append(checks, checkResearchAnswerClaim(sentence, sentCitations, evidenceByCitation))
		}
	}
	if len(checks) == 0 && strings.TrimSpace(answer) != "" {
		// 没有抽出任何可校验句子。若全文确实带了有效引用，按弱支撑处理而非直接判无支撑，
		// 避免把“结构紧凑但有引用”的答案误报为缺乏证据。
		status := "unsupported"
		if citationRefRe.MatchString(answer) {
			status = "weak"
		}
		checks = append(checks, researchAnswerClaimCheck{Text: clampResearchText(answer, 180), Status: status})
	}
	return checks
}

// splitResearchClaimSentences 把答案里的一行拆成可独立校验的结论句。
// 与 splitResearchEvidenceSentences 不同：这里保留引用标记（校验需要按句取引用），
// 且不丢弃短句（中文结论常很短但仍是独立断言）。
func splitResearchClaimSentences(line string) []string {
	line = strings.TrimSpace(line)
	if line == "" {
		return nil
	}
	parts := researchClaimSentenceSplitRe.Split(line, -1)
	sentences := []string{}
	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		sentences = append(sentences, part)
		if len(sentences) >= 60 {
			break
		}
	}
	return sentences
}

var researchClaimSentenceSplitRe = regexp.MustCompile(`[。！？!?；;]+|\.\s+`)

func isResearchVerifierProcessLine(line string) bool {
	line = strings.TrimSpace(line)
	return strings.Contains(line, "已完成联网检索") ||
		strings.Contains(line, "当前没有可用模型进行深度综合") ||
		strings.Contains(line, "证据冲突提示") ||
		strings.Contains(strings.ToLower(line), "completed online research")
}

func checkResearchAnswerClaim(line string, citations []int, evidenceByCitation map[int]ResearchEvidence) researchAnswerClaimCheck {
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
		// 没有可比对的主题 token，但既然带了有效引用，至少算弱支撑，不再直接判为无支撑。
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
	// 阈值放宽：中文结论经常很短、token 少，旧的“>=3 overlap 才算支撑”过于苛刻，
	// 导致大量有引用、且与证据共享主题的结论被误判。
	// 但仍保留“零重叠=无支撑”，以便抓出引用了无关来源的臆测结论。
	switch {
	case bestOverlap >= 2 || (bestOverlap >= 1 && bestSimilarity >= 0.12):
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
