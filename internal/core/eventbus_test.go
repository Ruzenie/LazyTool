package core

import (
	"testing"
	"time"
)

func TestEventBus_PublishSubscribe(t *testing.T) {
	bus := NewEventBus()
	ch := bus.Subscribe("device.update")

	go bus.Publish(Event{Type: "device.update", Payload: "test"})

	select {
	case ev := <-ch:
		if ev.Type != "device.update" {
			t.Fatalf("expected device.update, got %s", ev.Type)
		}
		if ev.Payload != "test" {
			t.Fatalf("expected test, got %v", ev.Payload)
		}
	case <-time.After(time.Second):
		t.Fatal("timeout waiting for event")
	}
}

func TestEventBus_MultipleSubscribers(t *testing.T) {
	bus := NewEventBus()
	ch1 := bus.Subscribe("device.update")
	ch2 := bus.Subscribe("device.update")

	go bus.Publish(Event{Type: "device.update", Payload: "multi"})

	for _, ch := range []<-chan Event{ch1, ch2} {
		select {
		case ev := <-ch:
			if ev.Payload != "multi" {
				t.Fatalf("expected multi, got %v", ev.Payload)
			}
		case <-time.After(time.Second):
			t.Fatal("timeout")
		}
	}
}

func TestEventBus_Unsubscribe(t *testing.T) {
	bus := NewEventBus()
	ch := bus.Subscribe("device.update")
	bus.Unsubscribe("device.update", ch)

	go bus.Publish(Event{Type: "device.update", Payload: "gone"})

	select {
	case <-ch:
		t.Fatal("should not receive after unsubscribe")
	case <-time.After(100 * time.Millisecond):
	}
}
