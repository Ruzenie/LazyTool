//go:build darwin

package main

import (
	"os/exec"
	"strings"
)

func platformDeviceNames() []string {
	return []string{
		macSystemName("ComputerName"),
		macSystemName("LocalHostName"),
		hostname(),
	}
}

func macSystemName(key string) string {
	output, err := exec.Command("scutil", "--get", key).Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(output))
}
