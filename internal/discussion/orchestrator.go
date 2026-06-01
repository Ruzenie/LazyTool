package discussion

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/ruzenie/lazy-tool/internal/agent"
)

// ──────────────────────────────────────────────
// Pipeline Orchestrator — DAG-based agent pipeline
// ──────────────────────────────────────────────

// PipelineStage defines one step in an agent pipeline.
type PipelineStage struct {
	ID        string        `json:"id"`
	AgentID   string        `json:"agent_id"`   // SystemAgent ID
	Prompt    string        `json:"prompt"`      // stage-specific prompt (overrides topic)
	DependsOn []string      `json:"depends_on"`  // stage IDs this stage waits for
	Timeout   time.Duration `json:"timeout"`     // per-stage timeout (0 = 120s default)
}

// PipelineStatus is the outcome of a single pipeline stage.
type PipelineStatus string

const (
	PipelinePending  PipelineStatus = "pending"
	PipelineRunning  PipelineStatus = "running"
	PipelineComplete PipelineStatus = "completed"
	PipelineFailed   PipelineStatus = "failed"
	PipelineSkipped  PipelineStatus = "skipped"
	PipelineTimedOut PipelineStatus = "timed_out"
)

// StageResult captures the outcome of one pipeline stage.
type StageResult struct {
	StageID  string         `json:"stage_id"`
	AgentID  string         `json:"agent_id"`
	Status   PipelineStatus `json:"status"`
	Response string         `json:"response,omitempty"`
	Error    string         `json:"error,omitempty"`
	Duration time.Duration  `json:"duration"`
}

// PipelineResult is the aggregate outcome of a pipeline run.
type PipelineResult struct {
	RunID    string        `json:"run_id"`
	Stages   []StageResult `json:"stages"`
	Success  bool          `json:"success"`
	Duration time.Duration `json:"duration"`
}

// Orchestrator executes a pipeline of agent stages against a SharedKnowledgeBase.
// Stages run in dependency order; independent stages run concurrently.
// After each stage completes, the agent's output is stored as an Artifact in
// the KB's Layer 2, making it available to downstream stages.
type Orchestrator struct {
	kb            *agent.SharedKnowledgeBase
	llm           LLMClient
	participants  map[string]Participant // agentID → Participant
	maxTokens     int
}

// NewOrchestrator creates an orchestrator bound to a KB and LLM client.
// participants maps agent IDs to their LLM provider/model config.
func NewOrchestrator(kb *agent.SharedKnowledgeBase, llm LLMClient, participants []Participant, maxTokens int) *Orchestrator {
	pm := map[string]Participant{}
	for _, p := range participants {
		pm[p.ID] = p
	}
	if maxTokens <= 0 {
		maxTokens = 1000
	}
	return &Orchestrator{
		kb:           kb,
		llm:          llm,
		participants: pm,
		maxTokens:    maxTokens,
	}
}

// Run executes the pipeline stages in dependency order and returns the result.
// Independent stages are run in parallel. If a stage fails, downstream stages
// that depend on it are marked as skipped.
func (o *Orchestrator) Run(ctx context.Context, stages []PipelineStage) (*PipelineResult, error) {
	runID := uuid.New().String()
	start := time.Now()

	// Build stage index and dependency graph.
	stageIndex := map[string]*PipelineStage{}
	for i := range stages {
		stageIndex[stages[i].ID] = &stages[i]
	}

	results := map[string]*StageResult{}
	var mu sync.Mutex
	pending := map[string]bool{}
	for _, s := range stages {
		pending[s.ID] = true
	}

	// Resolve dependencies: which stages are blocked by which.
	blockedBy := map[string]map[string]bool{} // blockedBy[stageID] = set of stage IDs it depends on
	for _, s := range stages {
		blockedBy[s.ID] = map[string]bool{}
		for _, dep := range s.DependsOn {
			blockedBy[s.ID][dep] = true
		}
	}

	// Execute stages in waves. Each wave: all stages whose dependencies are complete.
	for len(pending) > 0 {
		// Find stages ready to run (no pending dependencies).
		var ready []*PipelineStage
		for id := range pending {
			allDone := true
			for dep := range blockedBy[id] {
				if pending[dep] {
					allDone = false
					break
				}
			}
			// Also check if any dependency failed — if so, skip this stage.
			skip := false
			for dep := range blockedBy[id] {
				r, ok := results[dep]
				if ok && (r.Status == PipelineFailed || r.Status == PipelineSkipped || r.Status == PipelineTimedOut) {
					skip = true
					break
				}
			}
			if allDone && !skip {
				ready = append(ready, stageIndex[id])
			} else if skip && allDone {
				// Mark as skipped, remove from pending.
				mu.Lock()
				results[id] = &StageResult{
					StageID: id,
					AgentID: stageIndex[id].AgentID,
					Status:  PipelineSkipped,
				}
				mu.Unlock()
				delete(pending, id)
			}
		}

		if len(ready) == 0 && len(pending) > 0 {
			// Deadlock: remaining stages have unmet dependencies.
			for id := range pending {
				mu.Lock()
				results[id] = &StageResult{
					StageID: id,
					AgentID: stageIndex[id].AgentID,
					Status:  PipelineSkipped,
					Error:   "unmet dependency (possible deadlock)",
				}
				mu.Unlock()
			}
			break
		}

		// Run ready stages in parallel.
		var wg sync.WaitGroup
		for _, stage := range ready {
			wg.Add(1)
			go func(s *PipelineStage) {
				defer wg.Done()
				result := o.runStage(ctx, s)
				mu.Lock()
				results[s.ID] = result
				mu.Unlock()
				delete(pending, s.ID)
			}(stage)
		}
		wg.Wait()
	}

	// Build final result.
	allSuccess := true
	ordered := make([]StageResult, len(stages))
	for i, s := range stages {
		if r, ok := results[s.ID]; ok {
			ordered[i] = *r
			if r.Status != PipelineComplete {
				allSuccess = false
			}
		} else {
			ordered[i] = StageResult{StageID: s.ID, AgentID: s.AgentID, Status: PipelineSkipped}
			allSuccess = false
		}
	}

	return &PipelineResult{
		RunID:    runID,
		Stages:   ordered,
		Success:  allSuccess,
		Duration: time.Since(start),
	}, nil
}

// runStage executes a single pipeline stage: build prompt, call LLM, collect artifact.
func (o *Orchestrator) runStage(ctx context.Context, stage *PipelineStage) *StageResult {
	start := time.Now()

	// Apply timeout.
	timeout := stage.Timeout
	if timeout <= 0 {
		timeout = 120 * time.Second
	}
	stageCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	// Find participant config.
	participant, hasParticipant := o.participants[stage.AgentID]

	// Look up system agent.
	sa, found := agent.FindSystemAgent(stage.AgentID)
	if !found {
		return &StageResult{
			StageID:  stage.ID,
			AgentID:  stage.AgentID,
			Status:   PipelineFailed,
			Error:    "unknown agent: " + stage.AgentID,
			Duration: time.Since(start),
		}
	}

	// Build system prompt.
	system := o.buildStageSystem(sa, participant)

	// Build user prompt.
	prompt := stage.Prompt
	if prompt == "" {
		prompt = fmt.Sprintf("请完成你的分析任务。产出符合 OutputSchema 的 JSON。")
	}

	// Call LLM.
	provider := ""
	model := ""
	if hasParticipant {
		provider = participant.Provider
		model = participant.Model
	}

	resp, err := o.llm.Chat(stageCtx, provider, model, system, prompt, o.maxTokens)
	duration := time.Since(start)

	if err != nil {
		errStr := err.Error()
		if stageCtx.Err() == context.DeadlineExceeded {
			return &StageResult{
				StageID:  stage.ID,
				AgentID:  stage.AgentID,
				Status:   PipelineTimedOut,
				Error:    errStr,
				Duration: duration,
			}
		}
		return &StageResult{
			StageID:  stage.ID,
			AgentID:  stage.AgentID,
			Status:   PipelineFailed,
			Error:    errStr,
			Duration: duration,
		}
	}

	// Store artifact in KB Layer 2.
	artifact := agent.Artifact{
		ID:        fmt.Sprintf("%s-%s", stage.ID, uuid.New().String()[:8]),
		AgentID:   stage.AgentID,
		AgentName: saName(sa),
		Schema:    stage.ID,
		Status:    "completed",
	}
	// Try to parse as JSON; if it fails, store as raw text.
	artifact.Content = normalizeArtifactContent(resp)
	o.kb.AddArtifact(artifact)

	return &StageResult{
		StageID:  stage.ID,
		AgentID:  stage.AgentID,
		Status:   PipelineComplete,
		Response: resp,
		Duration: duration,
	}
}

// buildStageSystem builds the system prompt for a pipeline stage.
// Uses the same KB injection pattern as Room.buildSystem.
func (o *Orchestrator) buildStageSystem(sa agent.SystemAgent, p Participant) string {
	if o.kb == nil {
		return fmt.Sprintf("You are %s (role: %s).\n%s\nKeep responses concise.", sa.Name, sa.Role, sa.SystemPrompt)
	}

	// Use AgentRuntime for tool-enriched prompt when agent has tools.
	if len(sa.ToolSet) > 0 {
		rt := agent.NewAgentRuntime(o.kb)
		return rt.EnrichSystemPrompt(sa)
	}

	// Standard KB mode.
	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("You are %s (role: %s).\n", sa.Name, sa.Role))
	sb.WriteString(o.kb.RenderSharedPrefix(sa))
	sb.WriteString("\n---\n")
	sb.WriteString(agent.SystemPrompt(sa))
	sb.WriteString("\nKeep responses concise.")
	return sb.String()
}

// saName returns the agent name, or the ID if not found.
func saName(sa agent.SystemAgent) string {
	if sa.Name != "" {
		return sa.Name
	}
	return sa.ID
}

// normalizeArtifactContent attempts to parse the response as JSON for
// structured storage; falls back to raw text if parsing fails.
func normalizeArtifactContent(raw string) json.RawMessage {
	raw = strings.TrimSpace(raw)
	// Try to extract JSON from markdown code blocks.
	if strings.HasPrefix(raw, "```json") {
		raw = strings.TrimPrefix(raw, "```json")
		if idx := strings.LastIndex(raw, "```"); idx >= 0 {
			raw = raw[:idx]
		}
		raw = strings.TrimSpace(raw)
	} else if strings.HasPrefix(raw, "```") {
		raw = strings.TrimPrefix(raw, "```")
		if idx := strings.LastIndex(raw, "```"); idx >= 0 {
			raw = raw[:idx]
		}
		raw = strings.TrimSpace(raw)
	}

	// Validate JSON.
	if json.Valid([]byte(raw)) {
		return json.RawMessage(raw)
	}
	// Wrap as plain text artifact.
	wrapped, _ := json.Marshal(map[string]string{"raw_text": raw})
	return wrapped
}

// ── Convenience builders ──────────────────────

// BuildReviewPipeline creates a standard code review pipeline.
func BuildReviewPipeline(prefix string, topic string) []PipelineStage {
	return []PipelineStage{
		{ID: prefix + "_requirements", AgentID: "requirements_analyst", Prompt: topic},
		{ID: prefix + "_architecture", AgentID: "architecture_engineer", DependsOn: []string{prefix + "_requirements"}, Prompt: topic},
		{ID: prefix + "_risk", AgentID: "risk_assessor", DependsOn: []string{prefix + "_architecture"}, Prompt: topic},
		{ID: prefix + "_security", AgentID: "security_engineer", DependsOn: []string{prefix + "_architecture"}, Prompt: topic},
		{ID: prefix + "_plan", AgentID: "implementation_planner", DependsOn: []string{prefix + "_risk", prefix + "_security"}, Prompt: topic},
		{ID: prefix + "_tasks", AgentID: "task_dispatcher", DependsOn: []string{prefix + "_plan"}, Prompt: topic},
	}
}

// BuildCodeReviewPipeline creates a focused code review pipeline.
func BuildCodeReviewPipeline(prefix string) []PipelineStage {
	return []PipelineStage{
		{ID: prefix + "_review", AgentID: "code_reviewer", Prompt: "请审查 Layer 1 中的代码变更，给出结构化审查报告。"},
		{ID: prefix + "_security", AgentID: "security_engineer", DependsOn: []string{}, Prompt: "请审查 Layer 1 中的代码安全风险。"},
		{ID: prefix + "_tests", AgentID: "test_engineer", DependsOn: []string{prefix + "_review"}, Prompt: "基于审查结果，给出测试策略和关键用例。"},
		{ID: prefix + "_summary", AgentID: "solution_writer", DependsOn: []string{prefix + "_review", prefix + "_security", prefix + "_tests"}, Prompt: "汇总审查结果，给出最终方案。"},
	}
}
