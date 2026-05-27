package executors

import (
	"context"
	"time"
)

type ExecutorStatus string

const (
	StatusReady   ExecutorStatus = "ready"
	StatusBusy    ExecutorStatus = "busy"
	StatusOffline ExecutorStatus = "offline"
)

type Executor interface {
	Name() string
	Capabilities() []string
	Execute(ctx context.Context, task Task) (Result, error)
	Status() ExecutorStatus
}

type Task struct {
	ID          string
	Prompt      string
	Context     map[string]any
	Priority    int
	Timeout     time.Duration
	TriggeredBy string
	Workdir     string
}

type Result struct {
	TaskID    string
	Output    string
	Artifacts []string
	Duration  time.Duration
	Status    string
}
