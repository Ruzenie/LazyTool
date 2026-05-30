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
}
