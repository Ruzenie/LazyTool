package tools

import "context"

// This file defines capability contracts that builtin tools call through. The
// concrete implementations live in internal/api (the Server's engines)
// and are injected at wiring time via DefaultExecutors — internal/tools must
// never import internal/api, so the dependency arrow stays correct.

// SearchScope mirrors the agent router's scope vocabulary without importing it.
type SearchScope string

const (
	SearchScopeLocal   SearchScope = "local"
	SearchScopeProject SearchScope = "project"
	SearchScopeGlobal  SearchScope = "global"
)

// SearchHit is one provider-neutral result row.
type SearchHit struct {
	Title   string  `json:"title,omitempty"`
	Path    string  `json:"path,omitempty"`
	URL     string  `json:"url,omitempty"`
	Snippet string  `json:"snippet,omitempty"`
	Source  string  `json:"source,omitempty"`
	Score   float64 `json:"score,omitempty"`
}

// LocalSearchRequest asks the local engine (LazyTool data + this machine) for hits.
type LocalSearchRequest struct {
	Query string      `json:"query"`
	Scope SearchScope `json:"scope,omitempty"`
	Limit int         `json:"limit,omitempty"`
}

// LocalSearchResult is the structured payload a search.local tool returns.
type LocalSearchResult struct {
	Query string      `json:"query"`
	Scope SearchScope `json:"scope,omitempty"`
	Hits  []SearchHit `json:"hits"`
}

// WebResearchRequest asks the networked research engine for an answer + sources.
type WebResearchRequest struct {
	Query        string `json:"query"`
	AllowNetwork bool   `json:"allow_network,omitempty"`
	MaxResults   int    `json:"max_results,omitempty"`
}

// WebResearchResult is the structured payload a search.web tool returns.
type WebResearchResult struct {
	Query          string      `json:"query"`
	Answer         string      `json:"answer,omitempty"`
	Sources        []SearchHit `json:"sources"`
	UsedNetwork    bool        `json:"used_network"`
	NetworkMessage string      `json:"network_message,omitempty"`
}

type MediaImageRequest struct {
	Prompt   string         `json:"prompt"`
	Provider string         `json:"provider,omitempty"`
	Model    string         `json:"model,omitempty"`
	Size     string         `json:"size,omitempty"`
	Count    int            `json:"count,omitempty"`
	Options  map[string]any `json:"options,omitempty"`
}

type MediaVideoRequest struct {
	Prompt          string         `json:"prompt"`
	Provider        string         `json:"provider,omitempty"`
	Model           string         `json:"model,omitempty"`
	DurationSeconds int            `json:"duration_seconds,omitempty"`
	AspectRatio     string         `json:"aspect_ratio,omitempty"`
	Options         map[string]any `json:"options,omitempty"`
}

type MediaItem struct {
	ID       string `json:"id"`
	Kind     string `json:"kind"`
	LocalURL string `json:"local_url,omitempty"`
}

type MediaImageResult struct {
	Items []MediaItem `json:"items"`
}

type MediaTask struct {
	ID     string `json:"id"`
	Kind   string `json:"kind"`
	Status string `json:"status"`
}

// LocalSearchProvider is implemented in internal/api over the existing local
// search engine and injected via DefaultExecutors.LocalSearch.
type LocalSearchProvider interface {
	SearchLocal(ctx context.Context, req LocalSearchRequest) (LocalSearchResult, error)
}

// WebResearchProvider is implemented in internal/api over the existing research
// pipeline and injected via DefaultExecutors.WebResearch.
type WebResearchProvider interface {
	ResearchWeb(ctx context.Context, req WebResearchRequest) (WebResearchResult, error)
}

type MediaProvider interface {
	GenerateImage(ctx context.Context, req MediaImageRequest) (MediaImageResult, error)
	StartVideo(ctx context.Context, req MediaVideoRequest) (MediaTask, error)
}
