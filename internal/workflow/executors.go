package workflow

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"
)

type NodeExecuteRequest struct {
	RunID   string
	Node    Node
	Context map[string]any
	Input   map[string]any
}

type NodeOutput map[string]any

type NodeEventSink func(eventType string, payload map[string]any)

type NodeExecutor interface {
	Execute(ctx context.Context, req NodeExecuteRequest, emit NodeEventSink) (NodeOutput, error)
}

type NodeExecutorFunc func(ctx context.Context, req NodeExecuteRequest, emit NodeEventSink) (NodeOutput, error)

func (f NodeExecutorFunc) Execute(ctx context.Context, req NodeExecuteRequest, emit NodeEventSink) (NodeOutput, error) {
	if f == nil {
		return nil, fmt.Errorf("node executor function is not configured")
	}
	return f(ctx, req, emit)
}

type ExecutorRegistry map[NodeType]NodeExecutor

type WaitError struct {
	Message string
	Output  NodeOutput
}

func (e WaitError) Error() string {
	if strings.TrimSpace(e.Message) != "" {
		return e.Message
	}
	return "node is waiting"
}

type TriggerExecutor struct{}

func NewTriggerExecutor() TriggerExecutor {
	return TriggerExecutor{}
}

func (TriggerExecutor) Execute(ctx context.Context, req NodeExecuteRequest, _ NodeEventSink) (NodeOutput, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	trigger := string(RunTriggerManual)
	if value, ok := workflowContextValue(req.Context, "run.trigger"); ok {
		if text := strings.TrimSpace(fmt.Sprint(value)); text != "" {
			trigger = text
		}
	}
	var input map[string]any
	if value, ok := workflowContextValue(req.Context, "input"); ok {
		if typed, ok := value.(map[string]any); ok {
			input = copyAnyMap(typed)
		}
	}
	return NodeOutput{
		"run_id":     req.RunID,
		"trigger":    trigger,
		"input":      input,
		"started_at": time.Now().UTC().Format(time.RFC3339Nano),
	}, nil
}

type NotifyExecutor struct {
	deliver func(message string, level string) error
}

func NewNotifyExecutor(deliver func(message string, level string) error) NotifyExecutor {
	return NotifyExecutor{deliver: deliver}
}

func (e NotifyExecutor) Execute(ctx context.Context, req NodeExecuteRequest, _ NodeEventSink) (NodeOutput, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	message := firstNonEmpty(configString(req.Input, "message"), configString(req.Input, "note"))
	if message == "" {
		message = firstNonEmpty(configString(req.Node.Config, "message"), configString(req.Node.Config, "note"))
	}
	message = strings.TrimSpace(message)
	if message == "" {
		return nil, fmt.Errorf("message is required")
	}

	level := firstNonEmpty(configString(req.Input, "level"), configString(req.Node.Config, "level"), "info")
	if e.deliver != nil {
		if err := e.deliver(message, level); err != nil {
			return nil, err
		}
	}

	return NodeOutput{
		"message":   message,
		"level":     level,
		"delivered": true,
	}, nil
}

type ConditionExecutor struct{}

func NewConditionExecutor() ConditionExecutor {
	return ConditionExecutor{}
}

func (ConditionExecutor) Execute(ctx context.Context, req NodeExecuteRequest, _ NodeEventSink) (NodeOutput, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	expression := firstNonEmpty(configString(req.Input, "expression"), configString(req.Node.Config, "expression"))
	if expression == "" {
		return nil, fmt.Errorf("expression is required")
	}
	result, err := evaluateConditionExpression(req.Context, expression)
	if err != nil {
		return nil, err
	}
	return NodeOutput{
		"expression": expression,
		"matched":    result,
		"result":     result,
	}, nil
}

type HumanConfirmExecutor struct{}

func NewHumanConfirmExecutor() HumanConfirmExecutor {
	return HumanConfirmExecutor{}
}

func (HumanConfirmExecutor) Execute(ctx context.Context, req NodeExecuteRequest, _ NodeEventSink) (NodeOutput, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	message := firstNonEmpty(configString(req.Input, "message"), configString(req.Node.Config, "message"))
	message = strings.TrimSpace(message)
	if message == "" {
		message = "Waiting for confirmation"
	}
	output := NodeOutput{
		"message":  message,
		"approved": false,
	}
	return nil, WaitError{
		Message: message,
		Output:  output,
	}
}

func evaluateConditionExpression(workflowContext map[string]any, expression string) (bool, error) {
	expression = strings.TrimSpace(expression)
	if strings.HasPrefix(expression, "exists(") && strings.HasSuffix(expression, ")") {
		path := strings.TrimSpace(strings.TrimSuffix(strings.TrimPrefix(expression, "exists("), ")"))
		_, ok := workflowContextValue(workflowContext, path)
		return ok, nil
	}
	if strings.HasPrefix(expression, "contains(") && strings.HasSuffix(expression, ")") {
		args := strings.TrimSpace(strings.TrimSuffix(strings.TrimPrefix(expression, "contains("), ")"))
		path, text, ok := splitContainsArgs(args)
		if !ok {
			return false, fmt.Errorf("unsupported condition expression %q", expression)
		}
		value, exists := workflowContextValue(workflowContext, path)
		if !exists {
			return false, nil
		}
		return strings.Contains(fmt.Sprint(value), text), nil
	}
	if strings.Contains(expression, "==") {
		parts := strings.SplitN(expression, "==", 2)
		left := strings.TrimSpace(parts[0])
		right := strings.TrimSpace(parts[1])
		want, err := unquoteConditionString(right)
		if err != nil {
			return false, fmt.Errorf("unsupported condition expression %q", expression)
		}
		value, ok := workflowContextValue(workflowContext, left)
		if !ok {
			return false, nil
		}
		return fmt.Sprint(value) == want, nil
	}
	return false, fmt.Errorf("unsupported condition expression %q", expression)
}

func splitContainsArgs(args string) (string, string, bool) {
	comma := strings.Index(args, ",")
	if comma < 0 {
		return "", "", false
	}
	path := strings.TrimSpace(args[:comma])
	quotedText := strings.TrimSpace(args[comma+1:])
	text, err := unquoteConditionString(quotedText)
	if err != nil || path == "" {
		return "", "", false
	}
	return path, text, true
}

func unquoteConditionString(value string) (string, error) {
	if len(value) < 2 {
		return "", fmt.Errorf("value is not quoted")
	}
	unquoted, err := strconv.Unquote(value)
	if err != nil {
		return "", err
	}
	return unquoted, nil
}
