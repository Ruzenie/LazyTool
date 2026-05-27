//go:build darwin

package probes

import (
	"context"
	"os/exec"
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
	p.ch <- DeviceEvent{
		DeviceID:   p.deviceID,
		DeviceName: p.deviceName,
		Platform:   "macos",
		Apps:       apps,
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
