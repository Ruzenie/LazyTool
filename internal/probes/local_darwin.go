//go:build darwin

package probes

func newLocalProbe(deviceID, deviceName string) Probe {
	return NewMacOSProbe(deviceID, deviceName)
}
