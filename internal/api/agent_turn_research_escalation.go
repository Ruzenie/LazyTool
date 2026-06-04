package api

import (
	"strings"

	"github.com/ruzenie/lazy-tool/internal/agentruntime/contract"
	"github.com/ruzenie/lazy-tool/internal/config"
)

func shouldEscalateToResearch(route contract.AgentRoute, evidence []contract.AgentEvidence, cfg *config.Config, req contract.AgentTurnRequest) (bool, contract.ResearchEscalationReason) {
	if req.ControlAction == contract.ControlSupplementWithResearch {
		return true, contract.UserResearchEscalation("用户明确选择联网补充", true)
	}
	if cfg != nil && !cfg.Agent.SmartResearchEscalationEnabled() {
		return false, contract.ResearchEscalationReason{}
	}
	if len(evidence) > 0 || localResearchEscalationBlocked(route, req) {
		return false, contract.ResearchEscalationReason{}
	}
	query := strings.TrimSpace(firstNonEmptyResearchEscalationValue(route.Query, req.Message))
	if !hasFreshnessResearchSignal(route, query) {
		return false, contract.ResearchEscalationReason{}
	}
	return true, contract.SmartResearchEscalation("问题依赖最新或当前信息，直接回答证据不足，自动启动联网补研", true)
}

func localResearchEscalationBlocked(route contract.AgentRoute, req contract.AgentTurnRequest) bool {
	if route.Scope == contract.ScopeLocal || route.Name == contract.IntentNameLocalMachineSearch || route.Name == contract.IntentNameTaskHistorySearch || route.Name == contract.IntentNameDiscussionHistorySearch {
		return true
	}
	for _, tag := range route.Tags {
		switch strings.TrimSpace(tag) {
		case contract.TagLocal, contract.TagFile, contract.TagTask, contract.TagHistory, contract.TagDiscussion:
			return true
		}
	}
	query := strings.ToLower(strings.TrimSpace(firstNonEmptyResearchEscalationValue(route.Query, req.Message)))
	return containsAnyResearchEscalationSignal(query,
		"本机", "本地", "我电脑", "电脑里", "文件", "目录", "项目里", "任务历史", "讨论历史", "上次", "之前",
	)
}

func hasFreshnessResearchSignal(route contract.AgentRoute, query string) bool {
	for _, tag := range route.Tags {
		if strings.TrimSpace(tag) == contract.TagFreshness || strings.TrimSpace(tag) == contract.TagNetwork {
			return true
		}
	}
	lower := strings.ToLower(query)
	return containsAnyResearchEscalationSignal(lower,
		"最新", "最近", "当前", "现在", "今天", "今年", "价格", "版本", "新闻", "动态",
		"latest", "recent", "current", "currently", "today", "this year", "price", "version", "news",
	)
}

func containsAnyResearchEscalationSignal(value string, needles ...string) bool {
	for _, needle := range needles {
		if strings.Contains(value, needle) {
			return true
		}
	}
	return false
}

func firstNonEmptyResearchEscalationValue(values ...string) string {
	for _, value := range values {
		if trimmed := strings.TrimSpace(value); trimmed != "" {
			return trimmed
		}
	}
	return ""
}
