package agenthost

import (
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestManagerStartInputAndComplete(t *testing.T) {
	var mu sync.Mutex
	events := []Event{}
	manager := NewManager(Options{
		Resolver: func(StartRequest) (CommandSpec, error) {
			return CommandSpec{
				Name: "/bin/sh",
				Args: []string{"-lc", "printf 'ready\\n'; read line; printf 'got:%s\\n' \"$line\""},
			}, nil
		},
		OnEvent: func(event Event) {
			mu.Lock()
			defer mu.Unlock()
			events = append(events, event)
		},
	})

	session, err := manager.Start(StartRequest{Executor: "codex"})
	if err != nil {
		t.Fatalf("start session: %v", err)
	}
	if session.Status != StatusRunning {
		t.Fatalf("expected running session, got %s", session.Status)
	}

	waitFor(t, time.Second, func() bool {
		snapshot, _ := manager.Get(session.ID)
		return strings.Contains(snapshot.Transcript, "ready")
	})

	if err := manager.Input(session.ID, "ping\n"); err != nil {
		t.Fatalf("send input: %v", err)
	}

	waitFor(t, 2*time.Second, func() bool {
		snapshot, _ := manager.Get(session.ID)
		return snapshot.Status == StatusCompleted && strings.Contains(snapshot.Transcript, "got:ping")
	})

	mu.Lock()
	defer mu.Unlock()
	if len(events) == 0 {
		t.Fatal("expected session events")
	}
	if events[0].Type != EventStarted {
		t.Fatalf("expected first event %q, got %q", EventStarted, events[0].Type)
	}
	if !hasEvent(events, EventOutput) || !hasEvent(events, EventCompleted) {
		t.Fatalf("expected output and completed events, got %#v", events)
	}
}

func TestManagerDetectsWaitingInput(t *testing.T) {
	var mu sync.Mutex
	events := []Event{}
	manager := NewManager(Options{
		Resolver: func(StartRequest) (CommandSpec, error) {
			return CommandSpec{
				Name: "/bin/sh",
				Args: []string{"-lc", "printf 'Proceed? (y/n) '; read answer; printf 'answer:%s\\n' \"$answer\""},
			}, nil
		},
		OnEvent: func(event Event) {
			mu.Lock()
			defer mu.Unlock()
			events = append(events, event)
		},
	})

	session, err := manager.Start(StartRequest{Executor: "codex"})
	if err != nil {
		t.Fatalf("start session: %v", err)
	}

	waitFor(t, time.Second, func() bool {
		snapshot, _ := manager.Get(session.ID)
		return snapshot.WaitingInput && strings.Contains(snapshot.LastPrompt, "Proceed?")
	})

	if err := manager.Input(session.ID, "y\n"); err != nil {
		t.Fatalf("send input: %v", err)
	}

	waitFor(t, 2*time.Second, func() bool {
		snapshot, _ := manager.Get(session.ID)
		return snapshot.Status == StatusCompleted && !snapshot.WaitingInput && strings.Contains(snapshot.Transcript, "answer:y")
	})

	mu.Lock()
	defer mu.Unlock()
	if !hasEvent(events, EventWaitingInput) {
		t.Fatalf("expected waiting input event, got %#v", events)
	}
}

func TestDetectWaitingInputKeepsPermissionContext(t *testing.T) {
	transcript := "\x1b[2JPermission request\nRun command:\nrg -n \"token\" .\nThis command wants shell access.\nAllow? (y/n)"

	prompt, ok := detectWaitingInput(transcript, "(y/n)")
	if !ok {
		t.Fatal("expected waiting input to be detected")
	}
	for _, want := range []string{"Permission request", "Run command:", "rg -n \"token\" .", "Allow? (y/n)"} {
		if !strings.Contains(prompt, want) {
			t.Fatalf("prompt missing %q: %q", want, prompt)
		}
	}
	if strings.Contains(prompt, "\x1b") {
		t.Fatalf("prompt should not contain terminal controls: %q", prompt)
	}
}

func TestManagerStartsPTYWithUsableWindowSize(t *testing.T) {
	manager := NewManager(Options{
		Resolver: func(StartRequest) (CommandSpec, error) {
			return CommandSpec{Name: "/bin/sh", Args: []string{"-lc", "stty size"}}, nil
		},
	})
	session, err := manager.Start(StartRequest{Executor: "codex"})
	if err != nil {
		t.Fatalf("start session: %v", err)
	}

	waitFor(t, 2*time.Second, func() bool {
		snapshot, _ := manager.Get(session.ID)
		return snapshot.Status == StatusCompleted
	})

	snapshot, _ := manager.Get(session.ID)
	// stty size prints "rows cols"; it must match the configured PTY size, which
	// in turn must match the frontend renderer grid.
	wantSize := fmt.Sprintf("%d %d", defaultPTYRows, defaultPTYCols)
	if !strings.Contains(snapshot.Transcript, wantSize) {
		t.Fatalf("expected PTY window size %q, got transcript %q", wantSize, snapshot.Transcript)
	}
}

func TestManagerStopCancelsRunningSession(t *testing.T) {
	manager := NewManager(Options{
		Resolver: func(StartRequest) (CommandSpec, error) {
			return CommandSpec{Name: "/bin/sh", Args: []string{"-lc", "sleep 30"}}, nil
		},
	})
	session, err := manager.Start(StartRequest{Executor: "claude-code"})
	if err != nil {
		t.Fatalf("start session: %v", err)
	}
	if err := manager.Stop(session.ID); err != nil {
		t.Fatalf("stop session: %v", err)
	}
	waitFor(t, 2*time.Second, func() bool {
		snapshot, _ := manager.Get(session.ID)
		return snapshot.Status == StatusCancelled
	})
}

func waitFor(t *testing.T, timeout time.Duration, check func() bool) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if check() {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("condition was not met before timeout")
}

func hasEvent(events []Event, eventType string) bool {
	for _, event := range events {
		if event.Type == eventType {
			return true
		}
	}
	return false
}
