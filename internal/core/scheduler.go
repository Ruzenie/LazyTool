package core

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"time"

	"github.com/ruzenie/lazy-tool/internal/executors"
	"github.com/ruzenie/lazy-tool/internal/notify"
	"github.com/ruzenie/lazy-tool/internal/probes"
	"github.com/ruzenie/lazy-tool/internal/rules"
)

type Scheduler struct {
	bus          *EventBus
	store        *Store
	engine       *rules.Engine
	execMgr      *executors.Manager
	notifiers    map[string]notify.Notifier
	eventCh      <-chan Event
	lastTriggered map[string]bool
}

func NewScheduler(
	bus *EventBus,
	store *Store,
	engine *rules.Engine,
	execMgr *executors.Manager,
	notifiers map[string]notify.Notifier,
) *Scheduler {
	return &Scheduler{
		bus:           bus,
		store:         store,
		engine:        engine,
		execMgr:       execMgr,
		notifiers:     notifiers,
		eventCh:       bus.Subscribe("device.update"),
		lastTriggered: make(map[string]bool),
	}
}

func (s *Scheduler) Start(ctx context.Context) {
	ch := s.eventCh
	for {
		select {
		case <-ctx.Done():
			return
		case ev := <-ch:
			devEvent, ok := ev.Payload.(probes.DeviceEvent)
			if !ok {
				continue
			}
			meta, _ := json.Marshal(map[string]any{
				"Apps":      devEvent.Apps,
				"Processes": devEvent.Processes,
			})
			s.store.SaveDevice(Device{
				ID:       devEvent.DeviceID,
				Name:     devEvent.DeviceName,
				Platform: devEvent.Platform,
				Status:   "online",
				Meta:     string(meta),
				LastSeen: devEvent.Timestamp,
			})
			s.processRules(ctx, devEvent)
		}
	}
}

func (s *Scheduler) processRules(ctx context.Context, ev probes.DeviceEvent) {
	triggered := s.engine.Evaluate(ev)
	currentSet := make(map[string]bool, len(triggered))
	for _, tr := range triggered {
		currentSet[tr.Name] = true
	}
	for _, tr := range triggered {
		if s.lastTriggered[tr.Name] {
			continue
		}
		for _, action := range tr.Actions {
			if action.Execute != nil {
				go s.executeTask(ctx, action.Execute, ev)
			}
			if action.Notify != nil {
				go s.sendNotification(ctx, action.Notify)
			}
		}
	}
	s.lastTriggered = currentSet
}

func (s *Scheduler) executeTask(ctx context.Context, exec *rules.ExecuteAction, ev probes.DeviceEvent) {
	task := executors.Task{
		ID:      fmt.Sprintf("task-%d", time.Now().UnixNano()),
		Prompt:  exec.Prompt,
		Workdir: exec.Workdir,
		Timeout: 5 * time.Minute,
		Context: map[string]any{
			"device_id": ev.DeviceID,
			"platform":  ev.Platform,
		},
	}
	result, err := s.execMgr.Execute(ctx, exec.Executor, task)
	if err != nil {
		log.Printf("executor error: %v", err)
		return
	}
	s.store.SaveTaskResult(TaskResult{
		TaskID:   result.TaskID,
		Output:   result.Output,
		Status:   result.Status,
		Duration: result.Duration,
	})
	s.bus.Publish(Event{Type: "task.completed", Payload: result})
}

func (s *Scheduler) sendNotification(ctx context.Context, action *rules.NotifyAction) {
	n, ok := s.notifiers[action.Channel]
	if !ok {
		log.Printf("notifier %q not found", action.Channel)
		return
	}
	n.Send(ctx, notify.Message{
		Title: "偷懒工具",
		Body:  action.Message,
	})
}
