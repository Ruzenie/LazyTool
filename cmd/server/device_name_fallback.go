//go:build !darwin

package main

func platformDeviceNames() []string {
	return []string{hostname()}
}
