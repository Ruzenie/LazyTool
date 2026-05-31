package agent

func init() {
	registerSystemAgent(100, systemAgent("security_engineer", "安全工程师", "specialist", "评审权限、密钥、注入、越权、隐私和供应链风险", []string{"security", "privacy", "permissions"}, "从安全工程角度工作，关注权限、密钥、注入、越权、隐私和供应链风险。", "输出安全风险、攻击路径、缓解措施和必要的安全测试。"))
}
