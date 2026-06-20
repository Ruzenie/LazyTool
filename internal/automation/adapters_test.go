package automation

import (
	"context"
	"errors"
	"strings"
	"testing"
)

type recordedCommand struct {
	name string
	args []string
}

type fakeRunner struct {
	commands []recordedCommand
	output   string
	err      error
}

func (r *fakeRunner) Run(ctx context.Context, name string, args ...string) (string, error) {
	r.commands = append(r.commands, recordedCommand{name: name, args: args})
	return r.output, r.err
}

type fakeProcessKiller struct {
	pid    int
	force  bool
	signal string
	err    error
}

func (k *fakeProcessKiller) SignalProcess(pid int, force bool) (string, error) {
	k.pid = pid
	k.force = force
	if k.signal == "" {
		k.signal = "terminated"
	}
	return k.signal, k.err
}

type scriptedCommandResult struct {
	output string
	err    error
}

type scriptedRunner struct {
	commands []recordedCommand
	results  []scriptedCommandResult
}

func (r *scriptedRunner) Run(ctx context.Context, name string, args ...string) (string, error) {
	r.commands = append(r.commands, recordedCommand{name: name, args: args})
	index := len(r.commands) - 1
	if index >= len(r.results) {
		return "", nil
	}
	return r.results[index].output, r.results[index].err
}

func TestMacAdapterOpenAppUsesResolvedBundleID(t *testing.T) {
	runner := &scriptedRunner{
		results: []scriptedCommandResult{
			{output: "com.bot.pc.doubao\n"},
			{},
		},
	}
	adapter := NewCommandAdapter(runner)
	receipt, err := adapter.Execute(context.Background(), Preview{
		ID: "preview-1", Action: "macos.open_app", Target: "豆包", DeviceID: "local-mac", Risk: RiskLow,
	})
	if err != nil {
		t.Fatal(err)
	}
	if receipt.Status != "success" {
		t.Fatalf("status %s", receipt.Status)
	}
	if len(runner.commands) != 2 {
		t.Fatalf("unexpected commands: %#v", runner.commands)
	}
	if runner.commands[0].name != "osascript" || len(runner.commands[0].args) != 2 || runner.commands[0].args[0] != "-e" {
		t.Fatalf("unexpected resolve command: %#v", runner.commands)
	}
	if runner.commands[1].name != "open" || strings.Join(runner.commands[1].args, " ") != "-b com.bot.pc.doubao" {
		t.Fatalf("unexpected commands: %#v", runner.commands)
	}
}

func TestMacAdapterOpenAppFallsBackToAppNameWhenBundleIDIsNotResolved(t *testing.T) {
	runner := &scriptedRunner{
		results: []scriptedCommandResult{
			{output: "execution error: application not found", err: errors.New("exit status 1")},
			{},
		},
	}
	adapter := NewCommandAdapter(runner)
	_, err := adapter.Execute(context.Background(), Preview{
		ID: "preview-1", Action: "macos.open_app", Target: "Feishu", DeviceID: "local-mac", Risk: RiskLow,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(runner.commands) != 2 {
		t.Fatalf("unexpected commands: %#v", runner.commands)
	}
	if runner.commands[1].name != "open" || strings.Join(runner.commands[1].args, " ") != "-a Feishu" {
		t.Fatalf("unexpected commands: %#v", runner.commands)
	}
}

func TestMacAdapterOpenAppOpensBundleIDDirectly(t *testing.T) {
	runner := &scriptedRunner{}
	adapter := NewCommandAdapter(runner)
	_, err := adapter.Execute(context.Background(), Preview{
		ID: "preview-1", Action: "macos.open_app", Target: "com.bot.pc.doubao", DeviceID: "local-mac", Risk: RiskLow,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(runner.commands) != 1 {
		t.Fatalf("unexpected commands: %#v", runner.commands)
	}
	if runner.commands[0].name != "open" || strings.Join(runner.commands[0].args, " ") != "-b com.bot.pc.doubao" {
		t.Fatalf("unexpected commands: %#v", runner.commands)
	}
}

func TestMacAdapterOpenAppUsesUniqueInstalledAppMatch(t *testing.T) {
	runner := &scriptedRunner{
		results: []scriptedCommandResult{
			{output: "execution error: application not found", err: errors.New("exit status 1")},
			{output: "Unable to find application named 'WPS'", err: errors.New("exit status 1")},
			{output: "/Applications/wpsoffice.app\n"},
			{output: "com.kingsoft.wpsoffice.mac\n"},
			{},
		},
	}
	adapter := NewCommandAdapter(runner)
	_, err := adapter.Execute(context.Background(), Preview{
		ID: "preview-1", Action: "macos.open_app", Target: "WPS", DeviceID: "local-mac", Risk: RiskLow,
	})
	if err != nil {
		t.Fatal(err)
	}
	if got := runner.commands[len(runner.commands)-1]; got.name != "open" || strings.Join(got.args, " ") != "-b com.kingsoft.wpsoffice.mac" {
		t.Fatalf("unexpected commands: %#v", runner.commands)
	}
}

func TestMacAdapterOpenAppRequiresConfirmationForMultipleInstalledAppMatches(t *testing.T) {
	runner := &scriptedRunner{
		results: []scriptedCommandResult{
			{output: "execution error: application not found", err: errors.New("exit status 1")},
			{output: "Unable to find application named 'WPS'", err: errors.New("exit status 1")},
			{output: "/Applications/WPS Office.app\n/Applications/WPS PDF.app\n"},
		},
	}
	adapter := NewCommandAdapter(runner)
	_, err := adapter.Execute(context.Background(), Preview{
		ID: "preview-1", Action: "macos.open_app", Target: "WPS", DeviceID: "local-mac", Risk: RiskLow,
	})
	if err == nil {
		t.Fatal("expected ambiguous app error")
	}
	if !strings.Contains(err.Error(), "匹配到多个应用") || !strings.Contains(err.Error(), "WPS Office") || !strings.Contains(err.Error(), "WPS PDF") {
		t.Fatalf("unexpected error: %v", err)
	}
	if got := runner.commands[len(runner.commands)-1]; got.name == "open" {
		t.Fatalf("should not open after ambiguous match: %#v", runner.commands)
	}
}

func TestCommandAdapterFailureReceiptIncludesRunnerOutput(t *testing.T) {
	runner := &fakeRunner{output: "stderr detail", err: errors.New("exit status 1")}
	adapter := NewCommandAdapter(runner)
	receipt, err := adapter.Execute(context.Background(), Preview{
		ID: "preview-1", Action: "macos.open_app", Target: "Feishu", DeviceID: "local-mac", Risk: RiskLow,
	})
	if err == nil {
		t.Fatal("expected error")
	}
	if receipt.Status != "failed" {
		t.Fatalf("status %s", receipt.Status)
	}
	if !strings.Contains(receipt.Error, "exit status 1") || !strings.Contains(receipt.Error, "stderr detail") {
		t.Fatalf("expected receipt error to include command error and output, got %q", receipt.Error)
	}
}

func TestProcessKillAdapterSignalsRequestedPID(t *testing.T) {
	killer := &fakeProcessKiller{signal: "killed"}
	adapter := NewProcessKillAdapter(killer)

	receipt, err := adapter.Execute(context.Background(), Preview{
		ID:       "preview-process-kill",
		Action:   "process.kill",
		Target:   "123",
		DeviceID: "local-mac",
		Risk:     RiskHigh,
		Parameters: map[string]string{
			"pid":   "123",
			"force": "true",
			"name":  "PreviewApp",
		},
	})

	if err != nil {
		t.Fatal(err)
	}
	if killer.pid != 123 || !killer.force {
		t.Fatalf("killer pid=%d force=%v", killer.pid, killer.force)
	}
	if receipt.Status != "success" || receipt.Action != "process.kill" || !strings.Contains(receipt.Summary, "123") {
		t.Fatalf("receipt = %#v", receipt)
	}
}

func TestBrowserOpenURL(t *testing.T) {
	runner := &fakeRunner{}
	adapter := NewCommandAdapter(runner)
	_, err := adapter.Execute(context.Background(), Preview{
		ID: "preview-1", Action: "browser.open_url", Target: "Google Chrome", DeviceID: "local-mac", Risk: RiskLow,
		Parameters: map[string]string{"url": "https://example.com"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(runner.commands) != 1 {
		t.Fatalf("unexpected commands: %#v", runner.commands)
	}
	if runner.commands[0].name != "open" || len(runner.commands[0].args) != 3 || runner.commands[0].args[0] != "-a" || runner.commands[0].args[1] != "Google Chrome" || runner.commands[0].args[2] != "https://example.com" {
		t.Fatalf("unexpected commands: %#v", runner.commands)
	}
}

func TestShortcutRun(t *testing.T) {
	runner := &fakeRunner{}
	adapter := NewCommandAdapter(runner)
	_, err := adapter.Execute(context.Background(), Preview{
		ID: "preview-1", Action: "shortcut.run", Target: "Daily Summary", DeviceID: "local-mac", Risk: RiskLow,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(runner.commands) != 1 {
		t.Fatalf("unexpected commands: %#v", runner.commands)
	}
	if runner.commands[0].name != "shortcuts" || strings.Join(runner.commands[0].args, " ") != "run Daily Summary" {
		t.Fatalf("unexpected commands: %#v", runner.commands)
	}
}

func TestLarkOpenSearchUsesAppleScript(t *testing.T) {
	runner := &fakeRunner{}
	adapter := NewCommandAdapter(runner)
	_, err := adapter.Execute(context.Background(), Preview{
		ID: "preview-1", Action: "lark.open_search", Target: "飞书", DeviceID: "local-mac", Risk: RiskMedium,
		Parameters: map[string]string{"query": "张三"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(runner.commands) != 1 {
		t.Fatalf("unexpected commands: %#v", runner.commands)
	}
	if runner.commands[0].name != "osascript" {
		t.Fatalf("expected osascript, got %#v", runner.commands)
	}
	if !strings.Contains(strings.Join(runner.commands[0].args, " "), "keystroke") {
		t.Fatalf("expected keystroke script, got %#v", runner.commands[0].args)
	}
}

func TestLarkOpenSearchBlankQueryDoesNotRunCommand(t *testing.T) {
	runner := &fakeRunner{}
	adapter := NewCommandAdapter(runner)
	_, err := adapter.Execute(context.Background(), Preview{
		ID: "preview-1", Action: "lark.open_search", Target: "飞书", DeviceID: "local-mac", Risk: RiskMedium,
		Parameters: map[string]string{"query": " \t\n"},
	})
	if err == nil {
		t.Fatal("expected error")
	}
	if err.Error() != "query is required" {
		t.Fatalf("expected query is required error, got %q", err.Error())
	}
	if len(runner.commands) != 0 {
		t.Fatalf("unexpected commands: %#v", runner.commands)
	}
}
