//go:build !darwin

package probes

import "runtime"

func newLocalProbe(deviceID, deviceName string) Probe {
	return NewNoopProbe(deviceID, deviceName, runtime.GOOS)
}
