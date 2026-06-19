//go:build windows

package api

import (
	"fmt"
	"os"
)

func (s *Server) SignalProcess(pid int, force bool) (string, error) {
	proc, err := os.FindProcess(pid)
	if err != nil {
		return "", fmt.Errorf("process not found: %w", err)
	}
	if err := proc.Kill(); err != nil {
		return "", err
	}
	return "KILL", nil
}
