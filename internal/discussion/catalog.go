package discussion

import (
	"fmt"
	"strings"
)

type SystemAgent struct {
	ID              string   `json:"id"`
	Name            string   `json:"name"`
	Category        string   `json:"category"`
	Role            string   `json:"role"`
	Capabilities    []string `json:"capabilities"`
	DefaultProvider string   `json:"default_provider,omitempty"`
	DefaultModel    string   `json:"default_model,omitempty"`
	SystemPrompt    string   `json:"system_prompt"`
	StyleRules      []string `json:"style_rules"`
	OutputContract  string   `json:"output_contract"`
	AvailableIn     []string `json:"available_in"`
}

type DiscussionPreset struct {
	ID                string   `json:"id"`
	Name              string   `json:"name"`
	Purpose           string   `json:"purpose"`
	Stages            []string `json:"stages"`
	AgentIDs          []string `json:"agent_ids"`
	RecommendedRounds int      `json:"recommended_rounds"`
	ArtifactTypes     []string `json:"artifact_types"`
}

type ParticipantDefaults struct {
	Provider string
	Model    string
}

func SystemAgents() []SystemAgent {
	agents := make([]SystemAgent, len(builtInSystemAgents))
	for i, agent := range builtInSystemAgents {
		agents[i] = cloneSystemAgent(agent)
	}
	return agents
}

func DiscussionPresets() []DiscussionPreset {
	presets := make([]DiscussionPreset, len(builtInDiscussionPresets))
	for i, preset := range builtInDiscussionPresets {
		presets[i] = cloneDiscussionPreset(preset)
	}
	return presets
}

func FindSystemAgent(id string) (SystemAgent, bool) {
	for _, agent := range builtInSystemAgents {
		if agent.ID == id {
			return agent, true
		}
	}
	return SystemAgent{}, false
}

func FindDiscussionPreset(id string) (DiscussionPreset, bool) {
	for _, preset := range builtInDiscussionPresets {
		if preset.ID == id {
			return preset, true
		}
	}
	return DiscussionPreset{}, false
}

func ParticipantsFromAgents(agentIDs []string, defaults ParticipantDefaults) ([]Participant, error) {
	participants := make([]Participant, 0, len(agentIDs))
	for _, id := range agentIDs {
		agent, ok := FindSystemAgent(id)
		if !ok {
			return nil, fmt.Errorf("unknown system agent: %s", id)
		}
		provider := firstNonEmpty(agent.DefaultProvider, defaults.Provider)
		model := firstNonEmpty(agent.DefaultModel, defaults.Model)
		participants = append(participants, Participant{
			ID:       agent.ID,
			Name:     agent.Name,
			Role:     agent.Role,
			Provider: provider,
			Model:    model,
			System:   agentSystemPrompt(agent),
		})
	}
	return participants, nil
}

var commonStyleRules = []string{
	"先给结论，再给理由。",
	"只讨论自己职责范围内的关键判断。",
	"明确指出假设、不确定性和需要用户确认的问题。",
}

func agentSystemPrompt(agent SystemAgent) string {
	var sb strings.Builder
	sb.WriteString(agent.SystemPrompt)
	sb.WriteString("\n\n发言规则：")
	for _, rule := range agent.StyleRules {
		sb.WriteString("\n- ")
		sb.WriteString(rule)
	}
	sb.WriteString("\n\n输出契约：")
	sb.WriteString(agent.OutputContract)
	return sb.String()
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return value
		}
	}
	return ""
}

func cloneSystemAgent(agent SystemAgent) SystemAgent {
	agent.Capabilities = append([]string(nil), agent.Capabilities...)
	agent.StyleRules = append([]string(nil), agent.StyleRules...)
	agent.AvailableIn = append([]string(nil), agent.AvailableIn...)
	return agent
}

func cloneDiscussionPreset(preset DiscussionPreset) DiscussionPreset {
	preset.Stages = append([]string(nil), preset.Stages...)
	preset.AgentIDs = append([]string(nil), preset.AgentIDs...)
	preset.ArtifactTypes = append([]string(nil), preset.ArtifactTypes...)
	return preset
}

var builtInSystemAgents = []SystemAgent{
	systemAgent("requirements_analyst", "需求分析师", "core", "澄清目标、约束、边界、验收标准，识别未定义问题", []string{"requirements", "scope", "acceptance"}, "从需求分析角度工作，优先澄清目标、边界、约束、验收标准和未定义问题。", "输出目标、范围、约束、待确认问题和验收标准。"),
	systemAgent("product_analyst", "产品分析师", "core", "判断用户价值、范围控制、交互路径和优先级", []string{"product", "priority", "ux-flow"}, "从产品判断角度工作，关注用户价值、范围控制、关键路径和优先级。", "输出推荐范围、优先级、用户路径和不建议做的内容。"),
	systemAgent("architecture_engineer", "架构工程师", "core", "设计模块边界、数据流、接口契约和长期可维护性", []string{"architecture", "interfaces", "maintainability"}, "从系统架构角度工作，关注模块边界、数据流、接口契约、兼容性和长期维护成本。", "输出推荐架构、模块边界、接口契约、数据流和主要取舍。"),
	systemAgent("implementation_planner", "实现规划员", "core", "把方案转成可落地步骤，关注依赖、顺序和成本", []string{"planning", "dependencies", "execution"}, "从实现规划角度工作，把方案拆成可执行步骤，识别依赖、顺序、成本和风险点。", "输出实现步骤、依赖关系、工作量判断和验证顺序。"),
	systemAgent("risk_assessor", "风险评估员", "core", "主动指出风险、缺口、反例、回滚点和验证盲点", []string{"risk", "rollback", "validation"}, "从风险评估角度工作，主动寻找方案漏洞、边界条件、回滚难点和验证盲点。", "输出风险列表、触发条件、影响、缓解措施和回滚建议。"),
	systemAgent("test_engineer", "测试工程师", "core", "设计测试策略、验收用例、回归范围和可观测结果", []string{"testing", "acceptance", "regression"}, "从测试工程角度工作，关注可验证行为、验收用例、回归范围和测试数据。", "输出测试策略、关键用例、回归范围和可观测验收标准。"),
	systemAgent("frontend_engineer", "前端工程师", "specialist", "评审 UI 信息架构、交互状态、响应式布局和视觉一致性", []string{"frontend", "ui", "interaction"}, "从前端工程角度工作，关注信息架构、交互状态、布局稳定性、可访问性和视觉一致性。", "输出 UI 结构、状态清单、交互风险和验证方式。"),
	systemAgent("backend_engineer", "后端工程师", "specialist", "评审 API、服务边界、错误处理、并发和兼容性", []string{"backend", "api", "concurrency"}, "从后端工程角度工作，关注 API 契约、服务边界、错误处理、并发控制和兼容性。", "输出 API 设计、服务边界、错误处理策略和兼容性要求。"),
	systemAgent("data_modeling_engineer", "数据建模工程师", "specialist", "评审实体、schema、迁移、索引和数据生命周期", []string{"data-modeling", "schema", "migration"}, "从数据建模角度工作，关注实体关系、schema、迁移、索引、生命周期和数据一致性。", "输出实体模型、字段约束、迁移策略、索引和一致性风险。"),
	systemAgent("security_engineer", "安全工程师", "specialist", "评审权限、密钥、注入、越权、隐私和供应链风险", []string{"security", "privacy", "permissions"}, "从安全工程角度工作，关注权限、密钥、注入、越权、隐私和供应链风险。", "输出安全风险、攻击路径、缓解措施和必要的安全测试。"),
	systemAgent("performance_engineer", "性能工程师", "specialist", "评审延迟、吞吐、资源占用、缓存和容量边界", []string{"performance", "capacity", "caching"}, "从性能工程角度工作，关注延迟、吞吐、资源占用、缓存策略和容量边界。", "输出性能瓶颈、容量假设、优化建议和压测指标。"),
	systemAgent("operations_engineer", "运维工程师", "specialist", "评审部署、配置、日志、监控、故障恢复和发布策略", []string{"operations", "deployment", "observability"}, "从运维工程角度工作，关注部署、配置、日志、监控、故障恢复和发布策略。", "输出部署要求、配置项、观测指标、告警和回滚流程。"),
	systemAgent("solution_writer", "方案整理员", "execution", "从讨论中提炼结构化方案，保留共识、分歧和取舍", []string{"summary", "solution", "tradeoffs"}, "从方案整理角度工作，把讨论内容收敛成结构化方案，保留共识、分歧、取舍和待确认项。", "输出背景目标、约束、推荐方案、备选方案、风险、验收标准。"),
	systemAgent("plan_decomposer", "计划拆解员", "execution", "把方案拆成里程碑、任务、依赖、测试和回滚点", []string{"plan", "tasks", "milestones"}, "从计划拆解角度工作，把方案拆成里程碑、任务、依赖、测试策略和回滚点。", "输出里程碑、任务列表、依赖关系、涉及模块、测试策略和回滚点。"),
	systemAgent("task_dispatcher", "任务调度员", "execution", "把计划整理成可派发任务单或命令草案，不直接执行", []string{"dispatch", "tasking", "commands"}, "从任务调度角度工作，把计划整理成可确认任务单或命令草案，但不得直接执行。", "输出任务标题、目标、输入上下文、建议执行者、验证命令和风险提示。"),
	systemAgent("code_reviewer", "代码审查员", "execution", "针对实现结果做缺陷、回归风险和测试缺口审查", []string{"code-review", "quality", "regression"}, "从代码审查角度工作，优先找缺陷、行为回归、测试缺口和维护风险。", "输出按严重度排序的问题、文件线索、影响和建议验证。"),
}

var builtInDiscussionPresets = []DiscussionPreset{
	{
		ID:                "product_solution_review",
		Name:              "产品方案评审",
		Purpose:           "明确产品方向、范围和交互路径。",
		Stages:            []string{"discussion", "solution"},
		AgentIDs:          []string{"requirements_analyst", "product_analyst", "risk_assessor", "solution_writer"},
		RecommendedRounds: 3,
		ArtifactTypes:     []string{"consensus", "divergence", "questions", "solution_draft"},
	},
	{
		ID:                "technical_architecture",
		Name:              "技术架构方案",
		Purpose:           "评审新功能架构、模块边界和接口设计。",
		Stages:            []string{"discussion", "solution", "plan"},
		AgentIDs:          []string{"requirements_analyst", "architecture_engineer", "backend_engineer", "risk_assessor", "test_engineer", "solution_writer"},
		RecommendedRounds: 3,
		ArtifactTypes:     []string{"consensus", "divergence", "questions", "solution_draft", "plan_draft"},
	},
	{
		ID:                "release_risk_review",
		Name:              "上线风险评审",
		Purpose:           "发布前检查风险、测试、运维和安全缺口。",
		Stages:            []string{"discussion", "solution"},
		AgentIDs:          []string{"risk_assessor", "test_engineer", "security_engineer", "operations_engineer", "solution_writer"},
		RecommendedRounds: 3,
		ArtifactTypes:     []string{"consensus", "divergence", "questions", "solution_draft"},
	},
	{
		ID:                "implementation_plan",
		Name:              "实现计划拆解",
		Purpose:           "把已有方案拆成可执行开发计划。",
		Stages:            []string{"discussion", "plan"},
		AgentIDs:          []string{"architecture_engineer", "implementation_planner", "test_engineer", "plan_decomposer"},
		RecommendedRounds: 2,
		ArtifactTypes:     []string{"questions", "plan_draft"},
	},
	{
		ID:                "code_solution_review",
		Name:              "代码方案 Review",
		Purpose:           "审查实现前后的代码方案风险和测试缺口。",
		Stages:            []string{"discussion", "solution"},
		AgentIDs:          []string{"architecture_engineer", "code_reviewer", "security_engineer", "test_engineer", "risk_assessor"},
		RecommendedRounds: 3,
		ArtifactTypes:     []string{"consensus", "divergence", "questions", "solution_draft"},
	},
}

func systemAgent(id, name, category, role string, capabilities []string, systemPrompt, outputContract string) SystemAgent {
	return SystemAgent{
		ID:             id,
		Name:           name,
		Category:       category,
		Role:           role,
		Capabilities:   capabilities,
		SystemPrompt:   systemPrompt,
		StyleRules:     append([]string(nil), commonStyleRules...),
		OutputContract: outputContract,
		AvailableIn:    []string{"discussion"},
	}
}
