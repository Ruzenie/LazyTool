package api

import (
	"context"
	"strconv"
	"strings"
	"sync"
	"time"
)

// researchCaches groups the lazily-initialised caches used by the research
// pipeline, each with its own guarding mutex, so the Server struct carries one
// field instead of six. Accessed only through the ensure* getters below.
type researchCaches struct {
	fetch         *ResearchTTLCache
	fetchMu       sync.Mutex
	openAIWeb     *openAIWebSearchCapabilityCache
	openAIWebMu   sync.Mutex
	deepSeekWeb   *openAIWebSearchCapabilityCache
	deepSeekWebMu sync.Mutex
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
	return &ResearchTTLCache{ttl: ttl, now: time.Now, search: map[string]researchSearchCacheEntry{}, fetch: map[string]researchFetchCacheEntry{}}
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
	c.search[key] = researchSearchCacheEntry{createdAt: c.nowUTCLocked(), results: cloneWebSearchResults(results)}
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
	c.fetch[key] = researchFetchCacheEntry{createdAt: c.nowUTCLocked(), doc: doc}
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

type openAIWebSearchCapabilityCache struct {
	mu          sync.Mutex
	positiveTTL time.Duration
	negativeTTL time.Duration
	now         func() time.Time
	entries     map[string]openAIWebSearchCapabilityEntry
}

func newOpenAIWebSearchCapabilityCache(positiveTTL, negativeTTL time.Duration) *openAIWebSearchCapabilityCache {
	if positiveTTL <= 0 {
		positiveTTL = time.Hour
	}
	if negativeTTL <= 0 {
		negativeTTL = 5 * time.Minute
	}
	return &openAIWebSearchCapabilityCache{positiveTTL: positiveTTL, negativeTTL: negativeTTL, now: time.Now, entries: map[string]openAIWebSearchCapabilityEntry{}}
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
	c.entries[key] = openAIWebSearchCapabilityEntry{available: true, expiresAt: c.nowUTC().Add(c.positiveTTL)}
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
	c.entries[key] = openAIWebSearchCapabilityEntry{available: false, reason: reason, expiresAt: c.nowUTC().Add(c.negativeTTL)}
}
func (c *openAIWebSearchCapabilityCache) nowUTC() time.Time {
	if c.now != nil {
		return c.now().UTC()
	}
	return time.Now().UTC()
}
