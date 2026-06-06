package agent

import (
	"os"
	"path/filepath"
	"strings"

	"gopkg.in/yaml.v3"
)

// ──────────────────────────────────────────────
// Domain Rules — Layer 3 知识注入
// ──────────────────────────────────────────────

// defaultDomainRules is the compiled-in fallback when no YAML config files
// are present. Users can override by placing *.yaml files in configs/domain_rules/.
var defaultDomainRules = map[string][]DomainRule{
	"security": {
		{ID: "SEC-001", Category: "security", Severity: "critical", Description: "硬编码的密钥/密码/Token — 攻击者可以通过代码审查或反编译获取", Fix: "改用环境变量或密钥管理服务"},
		{ID: "SEC-002", Category: "security", Severity: "critical", Description: "明文云服务密钥或私钥 — 泄露后攻击者可直接访问云资源", Fix: "立即轮换密钥，使用环境变量注入"},
		{ID: "SEC-003", Category: "security", Severity: "high", Description: "SQL 字符串拼接 — 可能导致 SQL 注入攻击", Fix: "使用参数化查询或 ORM"},
		{ID: "SEC-004", Category: "security", Severity: "high", Description: "外部命令执行 — 参数来自用户输入可能导致命令注入", Fix: "对用户输入做严格校验和白名单过滤"},
		{ID: "SEC-005", Category: "security", Severity: "medium", Description: "使用 HTTP 而非 HTTPS — 数据在传输中可能被窃听", Fix: "改用 HTTPS，生产环境强制 TLS"},
		{ID: "SEC-006", Category: "security", Severity: "medium", Description: "错误信息直接返回给客户端 — 可能泄露内部实现细节", Fix: "对外返回通用错误，内部日志记录详情"},
		{ID: "SEC-007", Category: "privacy", Severity: "high", Description: "敏感个人信息处理 — 需确认合规要求（个人信息保护法）", Fix: "加密存储，日志脱敏，实现数据删除权"},
		{ID: "SEC-008", Category: "permissions", Severity: "high", Description: "特权操作 — 确认是否有越权风险", Fix: "最小权限原则，特权操作二次认证"},
	},
	"code-review": {
		{ID: "GO-001", Category: "code-review", Severity: "high", Description: "error 返回值未检查 — Go 中忽略 error 是常见 bug 来源", Fix: "必须检查 error 返回值，不允许使用 _ 忽略"},
		{ID: "GO-002", Category: "code-review", Severity: "medium", Description: "defer Close() 未检查错误 — 可能导致资源泄漏", Fix: "检查 Close() 的 error 返回值并记录"},
		{ID: "GO-003", Category: "code-review", Severity: "medium", Description: "类型断言未使用 comma-ok 模式 — 断言失败会 panic", Fix: "使用 value, ok := x.(Type) 模式"},
		{ID: "GO-004", Category: "code-review", Severity: "low", Description: "使用 context.Background() 而非传入的 context", Fix: "接收 context 参数，使用传入的 ctx"},
		{ID: "GO-005", Category: "code-review", Severity: "medium", Description: "使用 sync.Mutex — 检查并发安全，读多写少考虑 RWMutex", Fix: "确保 Unlock 使用 defer"},
		{ID: "GO-006", Category: "code-review", Severity: "low", Description: "空 slice 未预分配容量 — 频繁 append 多次分配", Fix: "使用 make([]T, 0, capacity) 预估容量"},
	},
	"architecture": {
		{ID: "ARCH-001", Category: "architecture", Severity: "critical", Description: "循环依赖 — 模块 A 依赖 B 且 B 依赖 A，破坏分层", Fix: "引入接口层（依赖倒置）或提取共享模块"},
		{ID: "ARCH-002", Category: "architecture", Severity: "high", Description: "模块边界模糊 — 直接访问其他模块内部实现", Fix: "通过公开接口暴露能力，隐藏实现细节"},
		{ID: "ARCH-003", Category: "architecture", Severity: "medium", Description: "接口过大（接口隔离原则）— 实现方被迫实现不需要的方法", Fix: "拆分为多个小接口，每个只包含紧密相关的方法"},
		{ID: "ARCH-004", Category: "architecture", Severity: "high", Description: "数据库直接暴露给上层 — 切换存储成本极高", Fix: "引入 Repository 模式，业务层只依赖接口"},
		{ID: "ARCH-005", Category: "maintainability", Severity: "medium", Description: "配置散落各处 — 修改需要重新编译", Fix: "配置集中管理（环境变量 / 配置中心）"},
		{ID: "ARCH-006", Category: "architecture", Severity: "medium", Description: "缺乏幂等性设计 — 重试可能导致重复副作用", Fix: "关键操作实现幂等键"},
		{ID: "ARCH-007", Category: "architecture", Severity: "medium", Description: "同步调用链路过长 — 延迟叠加且单点故障放大", Fix: "异步消息队列解耦，或断路器模式"},
	},
	"general": {
		{ID: "GEN-001", Category: "general", Severity: "medium", Description: "代码中的 TODO/FIXME/HACK 标记 — 可能表示未完成工作或已知缺陷", Fix: "为每个标记创建跟踪任务"},
		{ID: "GEN-002", Category: "general", Severity: "low", Description: "使用 panic — 除非不可恢复，否则应返回 error", Fix: "改为返回 error；不可恢复时加注释说明原因"},
		{ID: "GEN-003", Category: "general", Severity: "medium", Description: "过度设计（YAGNI）— 实现了当前不需要的抽象层", Fix: "只在明确有第二个用例时才引入抽象"},
	},
}

// LoadDefaultDomainRules populates the KB's Layer 3 with compiled-in defaults.
// Call after NewSharedKnowledgeBase, before the first agent invocation.
func LoadDefaultDomainRules(kb *SharedKnowledgeBase) {
	if kb == nil {
		return
	}
	for category, rules := range defaultDomainRules {
		kb.LoadDomainRules(category, rules)
	}
}

// LoadDomainRulesFromDir reads all *.yaml files from a directory and loads
// the rules into the KB. Files are read in alphabetical order; rules with
// the same ID override previously loaded rules (user config wins over defaults).
// Returns the number of extra files loaded (0 if dir doesn't exist or is empty).
func LoadDomainRulesFromDir(kb *SharedKnowledgeBase, dir string) (int, error) {
	if kb == nil {
		return 0, nil
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return 0, nil
		}
		return 0, err
	}
	count := 0
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		if !strings.HasSuffix(entry.Name(), ".yaml") && !strings.HasSuffix(entry.Name(), ".yml") {
			continue
		}
		data, err := os.ReadFile(filepath.Join(dir, entry.Name()))
		if err != nil {
			return count, err
		}
		rules, err := parseDomainRulesYAML(data)
		if err != nil {
			return count, err
		}
		for category, categoryRules := range rules {
			kb.LoadDomainRules(category, categoryRules)
		}
		count++
	}
	return count, nil
}

// domainRulesFile is the YAML structure for a rules file.
type domainRulesFile struct {
	Rules []DomainRule `yaml:"rules"`
}

// parseDomainRulesYAML parses a single YAML rules file.
func parseDomainRulesYAML(data []byte) (map[string][]DomainRule, error) {
	var file domainRulesFile
	if err := yaml.Unmarshal(data, &file); err != nil {
		return nil, err
	}
	rules := map[string][]DomainRule{}
	for _, rule := range file.Rules {
		if rule.Category == "" {
			rule.Category = "general"
		}
		rules[rule.Category] = append(rules[rule.Category], rule)
	}
	return rules, nil
}

// InitKBWithDomainRules is a convenience function that creates a KB, loads
// default rules, and optionally overlays rules from a config directory.
// This is the recommended entry point for discussion initialization.
func InitKBWithDomainRules(discussionID, rulesDir string) *SharedKnowledgeBase {
	kb := NewSharedKnowledgeBase(discussionID)
	LoadDefaultDomainRules(kb)
	if rulesDir != "" {
		LoadDomainRulesFromDir(kb, rulesDir)
	}
	return kb
}
