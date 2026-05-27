package probes

import (
	"context"
	"time"
)

type Probe interface {
	Name() string
	Start(ctx context.Context) error
	Stop() error
	Subscribe() <-chan DeviceEvent
}

type DeviceEvent struct {
	DeviceID   string
	DeviceName string
	Platform   string
	Apps       []RunningApp
	Timestamp  time.Time
}

type RunningApp struct {
	BundleID string
	Name     string
	PID      int
	IsFront  bool
}
