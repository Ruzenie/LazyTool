package agenthost

import (
	"fmt"
	"sync"
	"testing"
	"time"
)

// fakeCodexScript emits codex-shaped JSONL. It echoes the resume id it was given
// (via an env-free arg convention) so the test can assert resume propagation.
func headlessTestBuilder(prompt, resume string) (CommandSpec, string) {
	// Emit: thread.started (only first turn, with a fixed id), an agent_message
	// echoing the prompt, then turn.completed.
	var script string
	if resume == "" {
		script = `printf '%s\n' '{"type":"thread.started","thread_id":"thread-123"}' '{"type":"item.completed","item":{"id":"i0","type":"agent_message","text":"reply:` + prompt + `"}}' '{"type":"turn.completed","usage":{}}'`
	} else {
		script = `printf '%s\n' '{"type":"item.completed","item":{"id":"i1","type":"agent_message","text":"resumed:` + resume + `:` + prompt + `"}}' '{"type":"turn.completed","usage":{}}'`
	}
	return CommandSpec{Name: "/bin/sh", Args: []string{"-c", script}}, ""
}

func TestHeadlessSession_ProcessingFlagOnInputEvent(t *testing.T) {
	var mu sync.Mutex
	var inputProcessing, startProcessing *bool
	completed := make(chan struct{}, 4)

	manager := NewManager(Options{
		HeadlessCommandBuilder: func(executor, prompt, resume string) (CommandSpec, string) {
			return headlessTestBuilder(prompt, resume)
		},
		OnEvent: func(e Event) {
			mu.Lock()
			switch e.Type {
			case EventStarted:
				v := e.Session.Processing
				startProcessing = &v
			case EventInput:
				v := e.Session.Processing
				inputProcessing = &v
			case EventCompleted:
				completed <- struct{}{}
			}
			mu.Unlock()
		},
	})

	// Idle start (no prompt): started event should report Processing=false.
	snap, err := manager.Start(StartRequest{Executor: "codex", Mode: ModeHeadless})
	if err != nil {
		t.Fatal(err)
	}
	mu.Lock()
	if startProcessing == nil || *startProcessing {
		t.Fatalf("idle start should report Processing=false, got %v", startProcessing)
	}
	mu.Unlock()

	// Sending input must mark the session processing on the input event itself,
	// so the UI can show "thinking" before the first reply arrives.
	if err := manager.Input(snap.ID, "hello"); err != nil {
		t.Fatal(err)
	}
	mu.Lock()
	if inputProcessing == nil || !*inputProcessing {
		t.Fatalf("input event should report Processing=true, got %v", inputProcessing)
	}
	mu.Unlock()

	waitForTurn(t, completed)

	// After completion the session must no longer be processing.
	got, _ := manager.Get(snap.ID)
	if got.Processing {
		t.Fatalf("completed session should report Processing=false")
	}
}

func TestHeadlessSession_RunsTurnAndResumes(t *testing.T) {
	var mu sync.Mutex
	var messages []Message
	completed := make(chan struct{}, 4)

	manager := NewManager(Options{
		HeadlessCommandBuilder: func(executor, prompt, resume string) (CommandSpec, string) {
			return headlessTestBuilder(prompt, resume)
		},
		OnEvent: func(e Event) {
			if e.Type == EventMessage && e.Message != nil {
				mu.Lock()
				messages = append(messages, *e.Message)
				mu.Unlock()
			}
			if e.Type == EventCompleted {
				completed <- struct{}{}
			}
		},
	})

	snap, err := manager.Start(StartRequest{Executor: "codex", Mode: ModeHeadless, Prompt: "hello"})
	if err != nil {
		t.Fatal(err)
	}
	if snap.Mode != ModeHeadless {
		t.Fatalf("expected headless mode, got %q", snap.Mode)
	}

	waitForTurn(t, completed)

	// The assistant reply for the first turn should be present.
	if !hasMessageText(&mu, &messages, "reply:hello") {
		t.Fatalf("missing first-turn reply; messages=%+v", snapshotMessages(&mu, &messages))
	}

	// The provider session id should have been captured for resume.
	got, _ := manager.Get(snap.ID)
	if got.Status != StatusCompleted {
		t.Fatalf("expected completed after first turn, got %q", got.Status)
	}

	// Follow-up turn must resume using the captured thread id.
	if err := manager.Input(snap.ID, "again"); err != nil {
		t.Fatal(err)
	}
	waitForTurn(t, completed)

	if !hasMessageText(&mu, &messages, "resumed:thread-123:again") {
		t.Fatalf("follow-up turn did not resume; messages=%+v", snapshotMessages(&mu, &messages))
	}
}

func TestHeadlessSession_EmptyPromptStartsIdle(t *testing.T) {
	completed := make(chan struct{}, 4)
	manager := NewManager(Options{
		HeadlessCommandBuilder: func(executor, prompt, resume string) (CommandSpec, string) {
			return headlessTestBuilder(prompt, resume)
		},
		OnEvent: func(e Event) {
			if e.Type == EventCompleted {
				completed <- struct{}{}
			}
		},
	})

	// No prompt: session should be created idle (running, no turn) without error.
	snap, err := manager.Start(StartRequest{Executor: "codex", Mode: ModeHeadless})
	if err != nil {
		t.Fatalf("empty-prompt headless start should succeed, got %v", err)
	}
	if snap.Status != StatusRunning {
		t.Fatalf("expected running idle session, got %q", snap.Status)
	}
	if len(snap.Messages) != 0 {
		t.Fatalf("idle session should have no messages, got %+v", snap.Messages)
	}

	// The first user message drives the first turn.
	if err := manager.Input(snap.ID, "hello"); err != nil {
		t.Fatal(err)
	}
	waitForTurn(t, completed)

	got, _ := manager.Get(snap.ID)
	if got.Status != StatusCompleted {
		t.Fatalf("expected completed after first turn, got %q", got.Status)
	}
}

func waitForTurn(t *testing.T, ch chan struct{}) {
	t.Helper()
	select {
	case <-ch:
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for turn to complete")
	}
}

func hasMessageText(mu *sync.Mutex, messages *[]Message, want string) bool {
	mu.Lock()
	defer mu.Unlock()
	for _, m := range *messages {
		if m.Text == want {
			return true
		}
	}
	return false
}

func snapshotMessages(mu *sync.Mutex, messages *[]Message) string {
	mu.Lock()
	defer mu.Unlock()
	return fmt.Sprintf("%+v", *messages)
}
