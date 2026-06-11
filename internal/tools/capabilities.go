package tools

import "context"

// This file defines the search/research CAPABILITY contract that builtin tools
// (builtin_search_local.go, builtin_search_web.go) call through. The concrete
// implementations live in internal/api (the Server's search/research engines)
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

type AssetPlanRequest struct {
	AssetIDs  []string `json:"asset_ids"`
	Operation string   `json:"operation"`
	TargetDir string   `json:"target_dir,omitempty"`
	NewName   string   `json:"new_name,omitempty"`
}

type AssetPlanResult struct {
	PlanID  string `json:"plan_id"`
	Status  string `json:"status"`
	Summary string `json:"summary"`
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

type AssetPlanProvider interface {
	CreateAssetPlan(ctx context.Context, req AssetPlanRequest) (AssetPlanResult, error)
}
