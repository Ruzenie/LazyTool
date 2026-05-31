package agenthost

import (
	"fmt"
	"sort"
	"strings"
)

// hostedExecutor describes a hosted agent CLI: how to launch it (CommandSpec)
// and how to parse its structured output (Parser, nil if it has no headless
// parser and must use the terminal/PTY path).
type hostedExecutor struct {
	name    string
	aliases []string
	command CommandSpec
	parser  StreamParser
}

// executorRegistry is populated by each executor_<name>.go file's init() via
// registerExecutor. Adding an executor means adding a new executor_<name>.go
// file — no existing file changes.
var executorRegistry []hostedExecutor

func registerExecutor(e hostedExecutor) {
	executorRegistry = append(executorRegistry, e)
}

// lookupExecutor resolves a (possibly aliased, possibly cased) executor name to
// its registration. Empty input resolves to the default executor ("codex").
func lookupExecutor(executor string) (hostedExecutor, bool) {
	name := strings.ToLower(strings.TrimSpace(executor))
	if name == "" {
		name = defaultExecutorName
	}
	for _, e := range executorRegistry {
		if e.name == name {
			return e, true
		}
		for _, alias := range e.aliases {
			if alias == name {
				return e, true
			}
		}
	}
	return hostedExecutor{}, false
}

const defaultExecutorName = "codex"

// DefaultCommandResolver resolves a start request to the command used to launch
// the hosted agent. Unknown executors are rejected.
func DefaultCommandResolver(req StartRequest) (CommandSpec, error) {
	e, ok := lookupExecutor(req.Executor)
	if !ok {
		return CommandSpec{}, fmt.Errorf("unsupported hosted agent executor %q", strings.TrimSpace(req.Executor))
	}
	return e.command, nil
}

// ParserFor returns the stream parser matching an executor name. The boolean is
// false when the executor has no structured (headless) parser, in which case the
// caller should fall back to the terminal/PTY path.
func ParserFor(executor string) (StreamParser, bool) {
	e, ok := lookupExecutor(executor)
	if !ok || e.parser == nil {
		return nil, false
	}
	return e.parser, true
}

// RegisteredExecutorNames returns the canonical executor names in sorted order
// (useful for diagnostics/tests).
func RegisteredExecutorNames() []string {
	names := make([]string, 0, len(executorRegistry))
	for _, e := range executorRegistry {
		names = append(names, e.name)
	}
	sort.Strings(names)
	return names
}
