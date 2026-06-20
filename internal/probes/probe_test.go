package probes

import (
	"context"
	"testing"
	"time"
)

func TestNewLocalProbeReturnsUsableProbe(t *testing.T) {
	probe := NewLocalProbe("local", "Local Machine")
	if probe == nil {
		t.Fatal("probe is nil")
	}
	if probe.Name() == "" {
		t.Fatal("probe name is empty")
	}
	if err := probe.Start(context.Background()); err != nil {
		t.Fatal(err)
	}
	defer probe.Stop()
	select {
	case <-probe.Subscribe():
	case <-time.After(20 * time.Millisecond):
	}
}
