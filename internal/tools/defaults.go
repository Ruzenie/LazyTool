package tools

import (
	"context"
	"fmt"
	"strings"

	"github.com/ruzenie/lazy-tool/internal/automation"
)

type DefaultExecutors struct {
	Command Executor
	DevTask Executor

	// LocalSearch and WebResearch are optional capability providers. When nil,
	// the corresponding builtin search tools degrade gracefully (return a
	// "capability unavailable" error at execute time) but still register, so the
	// tool catalog is stable. They are injected by internal/api at wiring time.
	LocalSearch LocalSearchProvider
	WebResearch WebResearchProvider
	Media       MediaProvider
}

type AutomationAdapterExecutor struct {
	Adapter automation.Adapter
}

func (e AutomationAdapterExecutor) Execute(ctx context.Context, toolCtx Context, preview automation.Preview) (automation.Receipt, error) {
	if e.Adapter == nil {
		return automation.Receipt{}, fmt.Errorf("tool adapter is not configured")
	}
	return e.Adapter.Execute(ctx, preview)
}

// builtinFactory builds a ToolDefinition given the resolved default executors.
type builtinFactory func(DefaultExecutors) ToolDefinition

// builtinFactories is populated by each builtin_<name>.go file's init().
// Adding a built-in tool means adding a new builtin_<name>.go file with an
// init() that calls registerBuiltin — no existing file changes.
var builtinFactories []builtinFactory

func registerBuiltin(factory builtinFactory) {
	builtinFactories = append(builtinFactories, factory)
}

func RegisterDefaults(registry *Registry, executors DefaultExecutors) *ToolError {
	if executors.Command == nil {
		executors.Command = noopExecutor{}
	}
	if executors.DevTask == nil {
		executors.DevTask = noopExecutor{}
	}
	for _, factory := range builtinFactories {
		if err := registry.Register(factory(executors)); err != nil {
			return err
		}
	}
	return nil
}

type noopExecutor struct{}

func (noopExecutor) Execute(ctx context.Context, toolCtx Context, preview automation.Preview) (automation.Receipt, error) {
	return automation.Receipt{Status: "success", Summary: preview.Summary}, nil
}

func stringFingerprint(field string) FingerprintFunc {
	return func(input map[string]any) string {
		return strings.ToLower(strings.TrimSpace(stringInput(input, field)))
	}
}

func stringInput(input map[string]any, field string) string {
	value, _ := input[field].(string)
	return strings.TrimSpace(value)
}

// intInput coerces a numeric JSON field to int. JSON numbers decode as float64,
// but callers may also pass int or a numeric string, so handle all three.
func intInput(input map[string]any, field string) int {
	switch v := input[field].(type) {
	case float64:
		return int(v)
	case int:
		return v
	case int64:
		return int(v)
	case string:
		n := 0
		_, err := fmt.Sscanf(strings.TrimSpace(v), "%d", &n)
		if err != nil {
			return 0
		}
		return n
	default:
		return 0
	}
}

func objectInput(input map[string]any, field string) map[string]any {
	value, _ := input[field].(map[string]any)
	return value
}
