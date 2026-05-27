package rules

import (
	"strings"
	"github.com/ruzenie/lazy-tool/internal/probes"
)

type Engine struct {
	rules []Rule
}

func NewEngine(rules []Rule) *Engine {
	return &Engine{rules: rules}
}

func (e *Engine) SetRules(rules []Rule) {
	e.rules = rules
}

type TriggeredRule struct {
	Rule    Rule
	Name    string
	Actions []Action
}

func (e *Engine) Evaluate(ev probes.DeviceEvent) []TriggeredRule {
	var triggered []TriggeredRule
	for _, r := range e.rules {
		if matchRule(r, ev) {
			triggered = append(triggered, TriggeredRule{
				Rule:    r,
				Name:    r.Name,
				Actions: r.Then,
			})
		}
	}
	return triggered
}

func matchRule(r Rule, ev probes.DeviceEvent) bool {
	if r.When.Device != "" && r.When.Device != ev.DeviceID {
		return false
	}
	return matchAppCondition(r.When, ev.Apps)
}

func matchAppCondition(cond Condition, apps []probes.RunningApp) bool {
	targets := []string{}
	if cond.App != "" {
		targets = append(targets, cond.App)
	}
	targets = append(targets, cond.AppAny...)

	if len(targets) == 0 {
		return true
	}

	for _, app := range apps {
		for _, target := range targets {
			nameMatch := strings.EqualFold(app.Name, target) || app.BundleID == target
			if !nameMatch {
				continue
			}
			switch cond.Condition {
			case "foreground":
				if app.IsFront {
					return true
				}
			case "running", "app_running", "":
				return true
			}
		}
	}
	return false
}
