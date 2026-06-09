package contract

type IntentKind string

const (
	IntentKindQA         IntentKind = "qa"
	IntentKindSearch     IntentKind = "search"
	IntentKindResearch   IntentKind = "research"
	IntentKindAction     IntentKind = "action"
	IntentKindDiscussion IntentKind = "discussion"
	IntentKindMedia      IntentKind = "media"
	IntentKindSkill      IntentKind = "skill"
	IntentKindWorkflow   IntentKind = "workflow"
)

const (
	IntentNameGeneralQA               = "general_qa"
	IntentNameLocalMachineSearch      = "local_machine_search"
	IntentNameTaskHistorySearch       = "task_history_search"
	IntentNameDiscussionHistorySearch = "discussion_history_search"
	IntentNameWebResearch             = "web_research"
	IntentNameOpenApp                 = "open_app"
	IntentNameOpenURL                 = "open_url"
	IntentNameKillProcess             = "kill_process"
	IntentNameRunWorkflow             = "run_workflow"
	IntentNameStartDiscussionProposal = "start_discussion_proposal"
	IntentNameGenerateImage           = "generate_image"
	IntentNameRunSkill                = "run_skill"
	IntentNameCreateWorkflowDraft     = "create_workflow_draft"
)

const (
	TagFile       = "file"
	TagTask       = "task"
	TagHistory    = "history"
	TagDiscussion = "discussion"
	TagApp        = "app"
	TagDevice     = "device"
	TagWorkflow   = "workflow"
	TagLocal      = "local"
	TagNetwork    = "network"
	TagFreshness  = "freshness"
)

const (
	ScopeLocal   = "local"
	ScopeNetwork = "network"
	ScopeAuto    = "auto"
)

var knownIntentNames = map[string]bool{
	IntentNameGeneralQA:               true,
	IntentNameLocalMachineSearch:      true,
	IntentNameTaskHistorySearch:       true,
	IntentNameDiscussionHistorySearch: true,
	IntentNameWebResearch:             true,
	IntentNameOpenApp:                 true,
	IntentNameOpenURL:                 true,
	IntentNameKillProcess:             true,
	IntentNameRunWorkflow:             true,
	IntentNameStartDiscussionProposal: true,
	IntentNameGenerateImage:           true,
	IntentNameRunSkill:                true,
	IntentNameCreateWorkflowDraft:     true,
}

func KnownIntentName(name string) bool {
	return knownIntentNames[name]
}

func NormalizeKind(value string) IntentKind {
	switch IntentKind(value) {
	case IntentKindQA, IntentKindSearch, IntentKindResearch, IntentKindAction, IntentKindDiscussion, IntentKindMedia, IntentKindSkill, IntentKindWorkflow:
		return IntentKind(value)
	default:
		return ""
	}
}
