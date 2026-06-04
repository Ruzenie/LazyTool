package discussion

type AgentModelSelection struct {
	Provider string `json:"provider"`
	Model    string `json:"model"`
}

type StartRequest struct {
	Topic            string                         `json:"topic"`
	Participants     []Participant                  `json:"participants"`
	MaxRounds        int                            `json:"max_rounds"`
	PresetID         string                         `json:"preset_id"`
	AgentIDs         []string                       `json:"agent_ids"`
	AgentModels      map[string]AgentModelSelection `json:"agent_models"`
	Provider         string                         `json:"provider"`
	Model            string                         `json:"model"`
	StageMode        string                         `json:"stage_mode"`
	StartImmediately *bool                          `json:"start_immediately"`
}

type Response struct {
	ID               string         `json:"id"`
	ConsensusReached bool           `json:"consensus_reached"`
	ConsensusScore   float64        `json:"consensus_score"`
	RoundsUsed       int            `json:"rounds_used"`
	FinalPlan        string         `json:"final_plan"`
	History          []RoundMessage `json:"history"`
}

type StreamEvent struct {
	Type             string  `json:"type"`
	ID               string  `json:"id,omitempty"`
	Participant      string  `json:"participant,omitempty"`
	Content          string  `json:"content,omitempty"`
	Round            int     `json:"round,omitempty"`
	ConsensusReached bool    `json:"consensus_reached,omitempty"`
	ConsensusScore   float64 `json:"consensus_score,omitempty"`
	RoundsUsed       int     `json:"rounds_used,omitempty"`
	FinalPlan        string  `json:"final_plan,omitempty"`
	Message          string  `json:"message,omitempty"`
}

type ArtifactRequest struct {
	Topic         string         `json:"topic"`
	ArtifactType  string         `json:"artifact_type"`
	Summary       string         `json:"summary"`
	SolutionDraft string         `json:"solution_draft"`
	PlanDraft     string         `json:"plan_draft"`
	Messages      []RoundMessage `json:"messages"`
	Provider      string         `json:"provider"`
	Model         string         `json:"model"`
}

type ArtifactResponse struct {
	ArtifactType string         `json:"artifact_type"`
	Content      string         `json:"content"`
	ContentJSON  map[string]any `json:"content_json"`
	AgentID      string         `json:"agent_id"`
	AgentName    string         `json:"agent_name"`
}

type MessageRequest struct {
	Content string `json:"content"`
	Mode    string `json:"mode"`
}

type MessageResponse struct {
	SessionID       string   `json:"session_id"`
	MessageID       string   `json:"message_id"`
	Classification  string   `json:"classification"`
	Confidence      float64  `json:"confidence"`
	TargetAgentIDs  []string `json:"target_agent_ids"`
	SuggestedAction string   `json:"suggested_action"`
	Reason          string   `json:"reason"`
}

type StageActionRequest struct {
	Action          string `json:"action"`
	ClientRequestID string `json:"client_request_id"`
}

type StageActionResponse struct {
	SessionID string `json:"session_id"`
	RunID     string `json:"run_id"`
	Stage     string `json:"stage"`
	Status    string `json:"status"`
	StreamURL string `json:"stream_url"`
}
