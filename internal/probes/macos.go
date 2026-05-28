//go:build darwin

package probes

import (
	"context"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

type MacOSProbe struct {
	deviceID   string
	deviceName string
	ch         chan DeviceEvent
	cancel     context.CancelFunc
}

func NewMacOSProbe(deviceID, deviceName string) *MacOSProbe {
	return &MacOSProbe{
		deviceID:   deviceID,
		deviceName: deviceName,
		ch:         make(chan DeviceEvent, 16),
	}
}

func (p *MacOSProbe) Name() string { return "macos" }

func (p *MacOSProbe) Subscribe() <-chan DeviceEvent { return p.ch }

func (p *MacOSProbe) Start(ctx context.Context) error {
	ctx, p.cancel = context.WithCancel(ctx)
	go p.loop(ctx)
	return nil
}

func (p *MacOSProbe) Stop() error {
	if p.cancel != nil {
		p.cancel()
	}
	return nil
}

func (p *MacOSProbe) loop(ctx context.Context) {
	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()

	go p.poll()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			go p.poll()
		}
	}
}

func (p *MacOSProbe) poll() {
	apps, err := listMacOSApps()
	if err != nil {
		return
	}
	processes, _ := listMacOSProcesses()
	p.ch <- DeviceEvent{
		DeviceID:   p.deviceID,
		DeviceName: p.deviceName,
		Platform:   "macos",
		Apps:       apps,
		Processes:  processes,
		Timestamp:  time.Now(),
	}
}

func listMacOSApps() ([]RunningApp, error) {
	// Get frontmost app PID
	frontPID := 0
	if out, err := exec.Command("lsappinfo", "front").Output(); err == nil {
		asn := strings.TrimSpace(string(out))
		if pidOut, err2 := exec.Command("lsappinfo", "info", "-only", "pid", asn).Output(); err2 == nil {
			// output: "pid"=1234
			pidStr := strings.TrimSpace(string(pidOut))
			if idx := strings.Index(pidStr, "="); idx >= 0 {
				frontPID, _ = strconv.Atoi(strings.TrimSpace(pidStr[idx+1:]))
			}
		}
	}

	out, err := exec.Command("lsappinfo", "list").Output()
	if err != nil {
		return nil, err
	}

	var apps []RunningApp
	var curName, curBundleID string
	var curPID int

	for _, line := range strings.Split(string(out), "\n") {
		line = strings.TrimSpace(line)

		// App name line: N) "AppName" ASN:...
		if len(line) > 0 && line[0] >= '0' && line[0] <= '9' {
			if idx := strings.Index(line, `"`); idx >= 0 {
				rest := line[idx+1:]
				if end := strings.Index(rest, `"`); end >= 0 {
					curName = rest[:end]
					curBundleID = ""
					curPID = 0
				}
			}
			continue
		}

		if strings.HasPrefix(line, "bundleID=") {
			val := strings.TrimPrefix(line, "bundleID=")
			val = strings.Trim(val, `"`)
			if val != "[ NULL ]" {
				curBundleID = val
			}
			continue
		}

		if strings.HasPrefix(line, "pid =") {
			parts := strings.Fields(line)
			// parts: ["pid", "=", "1234", "type=...", ...]
			if len(parts) >= 3 {
				curPID, _ = strconv.Atoi(parts[2])
			}
			// Only include Foreground apps (visible, non-background-only)
			if strings.Contains(line, `type="Foreground"`) && curName != "" && curPID != 0 {
				apps = append(apps, RunningApp{
					BundleID: curBundleID,
					Name:     curName,
					PID:      curPID,
					IsFront:  curPID == frontPID,
				})
			}
		}
	}
	return apps, nil
}

func listMacOSProcesses() ([]RunningProcess, error) {
	out, err := exec.Command("ps", "-axo", "pid=,ppid=,pcpu=,pmem=,comm=,args=").Output()
	if err != nil {
		return nil, err
	}

	processes := []RunningProcess{}
	for _, line := range strings.Split(string(out), "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 5 {
			continue
		}
		pid, pidErr := strconv.Atoi(fields[0])
		ppid, ppidErr := strconv.Atoi(fields[1])
		cpu, cpuErr := strconv.ParseFloat(fields[2], 64)
		mem, memErr := strconv.ParseFloat(fields[3], 64)
		if pidErr != nil || ppidErr != nil || cpuErr != nil || memErr != nil {
			continue
		}
		command := fields[4]
		args := ""
		if len(fields) > 5 {
			args = strings.Join(fields[5:], " ")
		}
		name := processDisplayName(command, args)
		kind, isAgent := classifyProcess(name, command, args)
		workingDir := ""
		if isAgent {
			workingDir = processWorkingDir(pid)
		}
		processes = append(processes, RunningProcess{
			PID:           pid,
			PPID:          ppid,
			Name:          name,
			Command:       command,
			Args:          args,
			WorkingDir:    workingDir,
			CPUPercent:    cpu,
			MemoryPercent: mem,
			Kind:          kind,
			IsAgent:       isAgent,
		})
	}

	sort.SliceStable(processes, func(i, j int) bool {
		if processes[i].IsAgent != processes[j].IsAgent {
			return processes[i].IsAgent
		}
		left := processes[i].CPUPercent + processes[i].MemoryPercent
		right := processes[j].CPUPercent + processes[j].MemoryPercent
		return left > right
	})
	const maxNonAgent = 50
	agentCount := 0
	for _, p := range processes {
		if p.IsAgent {
			agentCount++
		}
	}
	if len(processes) > agentCount+maxNonAgent {
		processes = processes[:agentCount+maxNonAgent]
	}
	return processes, nil
}

func processWorkingDir(pid int) string {
	out, err := exec.Command("lsof", "-a", "-p", strconv.Itoa(pid), "-d", "cwd", "-Fn").Output()
	if err != nil {
		return ""
	}
	return parseLsofWorkingDir(string(out))
}

func parseLsofWorkingDir(output string) string {
	lines := strings.Split(output, "\n")
	for index, line := range lines {
		if strings.TrimSpace(line) == "fcwd" && index+1 < len(lines) {
			next := strings.TrimSpace(lines[index+1])
			if strings.HasPrefix(next, "n") {
				return strings.TrimSpace(strings.TrimPrefix(next, "n"))
			}
		}
	}
	return ""
}

func processDisplayName(command, args string) string {
	if idx := strings.Index(args, "/Applications/"); idx >= 0 {
		rest := args[idx+len("/Applications/"):]
		if end := strings.Index(rest, ".app/"); end > 0 {
			return filepath.Base(rest[:end])
		}
	}
	if args != "" {
		first := strings.Fields(args)
		if len(first) > 0 {
			name := filepath.Base(first[0])
			if name != "" && name != "." && name != "/" {
				return name
			}
		}
	}
	name := filepath.Base(command)
	if name == "" || name == "." || name == "/" {
		return command
	}
	return name
}

func classifyProcess(name, command, args string) (string, bool) {
	value := strings.ToLower(name + " " + command + " " + args)
	agentNames := []string{"codex", "claude", "opencode", "aider", "gemini", "cursor-agent"}
	for _, agent := range agentNames {
		if strings.Contains(value, agent) {
			return "agent", true
		}
	}
	if strings.Contains(command, "/Applications/") || strings.Contains(args, "/Applications/") {
		return "app", false
	}
	return "process", false
}
