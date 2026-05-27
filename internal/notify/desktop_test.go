//go:build darwin

package notify

import (
	"context"
	"testing"
)

func TestDesktopNotifier_Name(t *testing.T) {
	n := NewDesktopNotifier()
	if n.Name() != "desktop" {
		t.Fatalf("expected desktop, got %s", n.Name())
	}
}

func TestDesktopNotifier_Send(t *testing.T) {
	n := NewDesktopNotifier()
	err := n.Send(context.Background(), Message{
		Title: "Test",
		Body:  "Hello from lazy-tool test",
	})
	if err != nil {
		t.Fatal(err)
	}
}
