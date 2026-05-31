import Foundation

public enum SystemAgentCatalog {
    public static func displayName(for id: String) -> String {
        switch id {
        case "requirements_analyst": "需求分析师"
        case "product_analyst": "产品分析师"
        case "architecture_engineer": "架构工程师"
        case "implementation_planner": "实现规划员"
        case "risk_assessor": "风险评估员"
        case "test_engineer": "测试工程师"
        case "frontend_engineer": "前端工程师"
        case "backend_engineer": "后端工程师"
        case "data_modeling_engineer": "数据建模工程师"
        case "security_engineer": "安全工程师"
        case "performance_engineer": "性能工程师"
        case "operations_engineer": "运维工程师"
        case "solution_writer": "方案整理员"
        case "plan_decomposer": "计划拆解员"
        case "task_dispatcher": "任务调度员"
        case "code_reviewer": "代码审查员"
        default: id
        }
    }

    public static func displayRole(for id: String) -> String {
        switch id {
        case "requirements_analyst": "澄清目标、约束、边界、验收标准，识别未定义问题"
        case "product_analyst": "判断用户价值、范围控制、交互路径和优先级"
        case "architecture_engineer": "设计模块边界、数据流、接口契约和长期可维护性"
        case "implementation_planner": "把方案转成可落地步骤，关注依赖、顺序和成本"
        case "risk_assessor": "主动指出风险、缺口、反例、回滚点和验证盲点"
        case "test_engineer": "设计测试策略、验收用例、回归范围和可观测结果"
        case "frontend_engineer": "评审 UI 信息架构、交互状态、响应式布局和视觉一致性"
        case "backend_engineer": "评审 API、服务边界、错误处理、并发和兼容性"
        case "data_modeling_engineer": "评审实体、schema、迁移、索引和数据生命周期"
        case "security_engineer": "评审权限、密钥、注入、越权、隐私和供应链风险"
        case "performance_engineer": "评审延迟、吞吐、资源占用、缓存和容量边界"
        case "operations_engineer": "评审部署、配置、日志、监控、故障恢复和发布策略"
        case "solution_writer": "从讨论中提炼结构化方案，保留共识、分歧和取舍"
        case "plan_decomposer": "把方案拆成里程碑、任务、依赖、测试和回滚点"
        case "task_dispatcher": "把计划整理成可派发任务单或命令草案，不直接执行"
        case "code_reviewer": "针对实现结果做缺陷、回归风险和测试缺口审查"
        default: "系统 Agent"
        }
    }
}
