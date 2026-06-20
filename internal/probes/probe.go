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
	Processes  []RunningProcess
	Timestamp  time.Time
}

type RunningApp struct {
	BundleID string
	Name     string
	PID      int
	IsFront  bool
}

type RunningProcess struct {
	PID           int
	PPID          int
	Name          string
	Command       string
	Args          string
	WorkingDir    string
	CPUPercent    float64
	MemoryPercent float64
	Kind          string
	IsAgent       bool
}

func NewLocalProbe(deviceID, deviceName string) Probe {
	return newLocalProbe(deviceID, deviceName)
}
