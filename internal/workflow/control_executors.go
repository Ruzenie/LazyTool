package workflow

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"time"
)

// switchDefaultCase is the synthetic case selected when no condition matches.
// Outgoing edges labeled default/else/空 are treated as the default branch.
const switchDefaultCase = "default"

// SwitchExecutor evaluates an ordered set of labeled conditions and selects the
// first matching branch. Cases are provided as a label -> expression map; the
// engine then skips every outgoing edge whose label is not the selected case.
type SwitchExecutor struct{}

func NewSwitchExecutor() SwitchExecutor { return SwitchExecutor{} }

func (SwitchExecutor) Execute(ctx context.Context, req NodeExecuteRequest, _ NodeEventSink) (NodeOutput, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	cases := caseExpressions(req.Input["cases"])
	if len(cases) == 0 {
		cases = caseExpressions(req.Node.Config["cases"])
	}

	labels := make([]string, 0, len(cases))
	for label := range cases {
		labels = append(labels, label)
	}
	sort.Strings(labels)

	selected := ""
	for _, label := range labels {
		expression := strings.TrimSpace(cases[label])
		if expression == "" {
			continue
		}
		matched, err := evaluateConditionExpression(req.Context, expression)
		if err != nil {
			return nil, err
		}
		if matched {
			selected = label
			break
		}
	}

	matched := selected != ""
	if !matched {
		selected = switchDefaultCase
	}
	return NodeOutput{
		"selected_case": selected,
		"matched":       matched,
		"cases":         labels,
	}, nil
}

// caseExpressions normalizes a switch "cases" config value into a label ->
// expression string map, skipping blank labels.
func caseExpressions(value any) map[string]string {
	raw, ok := value.(map[string]any)
	if !ok {
		return nil
	}
	cases := map[string]string{}
	for label, expr := range raw {
		label = strings.TrimSpace(label)
		if label == "" || expr == nil {
			continue
		}
		cases[label] = fmt.Sprint(expr)
	}
	if len(cases) == 0 {
		return nil
	}
	return cases
}

func switchSelectedCase(output NodeOutput) (string, bool) {
	if output == nil {
		return "", false
	}
	value, ok := output["selected_case"]
	if !ok {
		return "", false
	}
	selected, ok := value.(string)
	if !ok || strings.TrimSpace(selected) == "" {
		return "", false
	}
	return selected, true
}

func switchEdgeSelected(label, selected string) bool {
	normalizedLabel := strings.ToLower(strings.TrimSpace(label))
	normalizedSelected := strings.ToLower(strings.TrimSpace(selected))
	if normalizedLabel == normalizedSelected {
		return true
	}
	if normalizedSelected == switchDefaultCase && isDefaultBranchLabel(normalizedLabel) {
		return true
	}
	return false
}

func isDefaultBranchLabel(label string) bool {
	switch label {
	case "", "default", "else", "默认", "其他":
		return true
	default:
		return false
	}
}

// DataSetExecutor exposes a set of named values as node output so downstream
// nodes can reference them via {{nodes.<id>.output.<name>}}. Values are already
// template-rendered by the engine before Execute runs.
type DataSetExecutor struct{}

func NewDataSetExecutor() DataSetExecutor { return DataSetExecutor{} }

func (DataSetExecutor) Execute(ctx context.Context, req NodeExecuteRequest, _ NodeEventSink) (NodeOutput, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	output := NodeOutput{}
	if assignments, ok := req.Input["assignments"].(map[string]any); ok {
		for key, value := range assignments {
			key = strings.TrimSpace(key)
			if key == "" {
				continue
			}
			output[key] = value
		}
	}
	return output, nil
}

// DelayExecutor pauses the run for a configured number of seconds, honoring
// context cancellation so it can be cancelled mid-wait.
type DelayExecutor struct{}

func NewDelayExecutor() DelayExecutor { return DelayExecutor{} }

func (DelayExecutor) Execute(ctx context.Context, req NodeExecuteRequest, _ NodeEventSink) (NodeOutput, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	seconds := configInt(req.Input, "seconds")
	if seconds < 0 {
		seconds = 0
	}
	if seconds > 0 {
		timer := time.NewTimer(time.Duration(seconds) * time.Second)
		defer timer.Stop()
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-timer.C:
		}
	}
	return NodeOutput{"waited_seconds": seconds}, nil
}

// ForEachExecutor normalizes an input array-like value into indexed items that
// downstream nodes can reference. This is the first safe loop slice for the DAG
// engine; future work can add subgraph execution per item.
type ForEachExecutor struct{}

func NewForEachExecutor() ForEachExecutor { return ForEachExecutor{} }

func (ForEachExecutor) Execute(ctx context.Context, req NodeExecuteRequest, _ NodeEventSink) (NodeOutput, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	items, err := normalizeForEachItems(req.Input["items"])
	if err != nil {
		return nil, err
	}
	indexed := make([]map[string]any, len(items))
	for i, item := range items {
		indexed[i] = map[string]any{
			"index": i,
			"value": item,
		}
	}
	return NodeOutput{
		"count":         len(items),
		"items":         items,
		"indexed_items": indexed,
	}, nil
}

// NormalizeForEachItems exposes for-each item normalization so executors that
// run a subgraph per item (e.g. the API-level ForEach executor) can reuse the
// exact same array/JSON/comma-list parsing as the pure ForEachExecutor.
func NormalizeForEachItems(value any) ([]any, error) {
	return normalizeForEachItems(value)
}

func normalizeForEachItems(value any) ([]any, error) {
	switch typed := value.(type) {
	case []any:
		return typed, nil
	case []string:
		items := make([]any, len(typed))
		for i, item := range typed {
			items[i] = item
		}
		return items, nil
	case string:
		trimmed := strings.TrimSpace(typed)
		if trimmed == "" {
			return nil, fmt.Errorf("items is required")
		}
		var decoded []any
		if strings.HasPrefix(trimmed, "[") {
			if err := json.Unmarshal([]byte(trimmed), &decoded); err != nil {
				return nil, fmt.Errorf("items must be a JSON array or comma-separated list: %w", err)
			}
			return decoded, nil
		}
		parts := strings.Split(trimmed, ",")
		items := make([]any, 0, len(parts))
		for _, part := range parts {
			part = strings.TrimSpace(part)
			if part != "" {
				items = append(items, part)
			}
		}
		return items, nil
	case nil:
		return nil, fmt.Errorf("items is required")
	default:
		return nil, fmt.Errorf("items must be an array or string, got %T", value)
	}
}
