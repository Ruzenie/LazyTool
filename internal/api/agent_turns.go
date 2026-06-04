package api

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"sync"

	"github.com/ruzenie/lazy-tool/internal/agentruntime"
	"github.com/ruzenie/lazy-tool/internal/agentruntime/contract"
	"github.com/ruzenie/lazy-tool/internal/agentruntime/pipeline"
	agrouter "github.com/ruzenie/lazy-tool/internal/agentruntime/router"
)

func (s *Server) AgentTurnStream(w http.ResponseWriter, r *http.Request) {
	var req contract.AgentTurnRequest
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20))
	if err := decoder.Decode(&req); err != nil {
		http.Error(w, "invalid request", http.StatusBadRequest)
		return
	}
	if err := decoder.Decode(&struct{}{}); err != io.EOF {
		http.Error(w, "invalid request", http.StatusBadRequest)
		return
	}
	if req.ProtocolVersion != "" && req.ProtocolVersion != contract.ProtocolVersionV2 {
		http.Error(w, "unsupported protocol_version", http.StatusBadRequest)
		return
	}
	req.Message = strings.TrimSpace(req.Message)
	if req.Message == "" {
		http.Error(w, "message is required", http.StatusBadRequest)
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

	reg := pipeline.NewRegistry()
	handler := agentTurnLegacyHandler{s: s}
	reg.Register(contract.IntentKindQA, handler)
	reg.Register(contract.IntentKindSearch, agentTurnSearchHandler{s: s})
	reg.Register(contract.IntentKindResearch, agentTurnResearchHandler{s: s})
	reg.Register(contract.IntentKindAction, agentTurnActionHandler{s: s})
	reg.Register(contract.IntentKindDiscussion, handler)
	rt := agentruntime.New(agentruntime.RuntimeOptions{
		Router:   agrouter.New(nil),
		Registry: reg,
	})

	encoder := json.NewEncoder(w)
	ctx, cancel := context.WithCancel(r.Context())
	defer cancel()
	var writeMu sync.Mutex
	var writeErr error
	_, _ = rt.Run(ctx, req, func(event contract.AgentTurnEvent) {
		writeMu.Lock()
		defer writeMu.Unlock()
		if writeErr != nil {
			return
		}
		if err := encoder.Encode(event); err != nil {
			writeErr = err
			cancel()
			return
		}
		flusher.Flush()
	})
}

type agentTurnLegacyHandler struct {
	s *Server
}

func (h agentTurnLegacyHandler) Handle(ctx context.Context, turn pipeline.Turn, emit pipeline.EventSink) (contract.AgentTurnResult, error) {
	switch turn.Route.Kind {
	case contract.IntentKindDiscussion:
		if emit != nil {
			emit(contract.EventPipelineStarted, map[string]any{"kind": string(turn.Route.Kind)})
		}
		proposalID := turn.Request.TurnID + "-discussion-proposal"
		if proposalID == "-discussion-proposal" {
			proposalID = "discussion-proposal"
		}
		proposal := contract.AgentProposal{
			Type:  "discussion.start",
			ID:    proposalID,
			Title: "开始讨论",
			Payload: map[string]any{
				"topic":  turn.Route.Query,
				"status": "proposal_created",
			},
		}
		if emit != nil {
			emit(contract.EventDiscussionProposal, map[string]any{"proposal": proposal})
		}
		return contract.AgentTurnResult{
			Message:   "我可以为这个主题创建一个讨论室，确认后开始多角色推演。",
			Proposals: []contract.AgentProposal{proposal},
			Trace:     []contract.TraceItem{{Component: "discussion", Message: "discussion requires user confirmation"}},
		}, nil
	case contract.IntentKindQA:
		if h.s != nil {
			if ok, escalation := shouldEscalateToResearch(turn.Route, nil, h.s.cfg, turn.Request); ok {
				researchRoute := turn.Route
				researchRoute.Kind = contract.IntentKindResearch
				researchRoute.Name = contract.IntentNameWebResearch
				researchRoute.Scope = contract.ScopeNetwork
				researchRoute.AllowNetwork = true
				researchRoute.Reason = escalation.Reason
				return agentTurnResearchHandler{s: h.s}.Handle(ctx, pipeline.Turn{Request: turn.Request, Route: researchRoute}, emit)
			}
		}
		fallthrough
	default:
		if emit != nil {
			emit(contract.EventPipelineStarted, map[string]any{"kind": string(turn.Route.Kind)})
		}
		return contract.AgentTurnResult{
			Message: "v2 agent runtime foundation is active. This pipeline will be migrated in the next implementation phase.",
			Trace:   []contract.TraceItem{{Component: "pipeline", Message: "foundation handler used", Data: map[string]any{"kind": string(turn.Route.Kind)}}},
		}, nil
	}
}
