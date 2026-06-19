package probes

import (
	"context"
	"time"
)

type NoopProbe struct {
	deviceID   string
	deviceName string
	platform   string
	ch         chan DeviceEvent
}

func NewNoopProbe(deviceID, deviceName, platform string) *NoopProbe {
	return &NoopProbe{
		deviceID:   deviceID,
		deviceName: deviceName,
		platform:   platform,
		ch:         make(chan DeviceEvent, 1),
	}
}

func (p *NoopProbe) Name() string { return p.platform }
func (p *NoopProbe) Subscribe() <-chan DeviceEvent { return p.ch }
func (p *NoopProbe) Stop() error { return nil }

func (p *NoopProbe) Start(ctx context.Context) error {
	select {
	case p.ch <- DeviceEvent{DeviceID: p.deviceID, DeviceName: p.deviceName, Platform: p.platform, Timestamp: time.Now()}:
	default:
	}
	return nil
}
