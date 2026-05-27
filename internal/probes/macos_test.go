//go:build darwin

package probes

import (
	"context"
	"runtime"
	"testing"
	"time"
)

func TestMacOSProbe_Name(t *testing.T) {
	p := NewMacOSProbe("test-mac", "Test MacBook")
	if p.Name() != "macos" {
		t.Fatalf("expected macos, got %s", p.Name())
	}
}

func TestMacOSProbe_DetectsApps(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("macOS only")
	}
	p := NewMacOSProbe("test-mac", "Test MacBook")
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	if err := p.Start(ctx); err != nil {
		t.Fatal(err)
	}
	defer p.Stop()

	select {
	case ev := <-p.Subscribe():
		if ev.Platform != "macos" {
			t.Fatalf("expected macos, got %s", ev.Platform)
		}
		if len(ev.Apps) == 0 {
			t.Fatal("expected at least one running app")
		}
		hasFront := false
		for _, app := range ev.Apps {
			if app.IsFront {
				hasFront = true
				break
			}
		}
		if !hasFront {
			t.Fatal("expected at least one foreground app")
		}
	case <-ctx.Done():
		t.Fatal("timeout waiting for device event")
	}
}
