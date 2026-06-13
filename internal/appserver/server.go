package appserver

import (
	"net/http"

	"github.com/ruzenie/lazy-tool/internal/api"
	"github.com/ruzenie/lazy-tool/internal/appserver/httpapi"
	"github.com/ruzenie/lazy-tool/internal/config"
	"github.com/ruzenie/lazy-tool/internal/core"
	"github.com/ruzenie/lazy-tool/internal/discussion"
	"github.com/ruzenie/lazy-tool/internal/executors"
)

type DiscussionConfig struct {
	MaxRounds        int
	MaxTokensPerTurn int
	ConsensusThresh  float64
}

type Options struct {
	Store           *core.Store
	Bus             *core.EventBus
	ExecutorManager *executors.Manager
	Discussion      DiscussionConfig
	Config          *config.Config
	ConfigPath      string
	LLMClient       discussion.LLMClient
}

type Server struct {
	apiServer *api.Server
}

func New(opts Options) *Server {
	return &Server{
		apiServer: api.NewServerWithDeps(api.Deps{
			Store:   opts.Store,
			Bus:     opts.Bus,
			ExecMgr: opts.ExecutorManager,
			Discussion: api.DiscussionCfg{
				MaxRounds:        opts.Discussion.MaxRounds,
				MaxTokensPerTurn: opts.Discussion.MaxTokensPerTurn,
				ConsensusThresh:  opts.Discussion.ConsensusThresh,
			},
			Cfg:       opts.Config,
			CfgPath:   opts.ConfigPath,
			LLMClient: opts.LLMClient,
		}),
	}
}

func (s *Server) Router() http.Handler {
	if s == nil || s.apiServer == nil {
		return http.NewServeMux()
	}
	return httpapi.NewRouter(s.apiServer)
}
