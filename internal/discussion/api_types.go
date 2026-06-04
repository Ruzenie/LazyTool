package discussion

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
