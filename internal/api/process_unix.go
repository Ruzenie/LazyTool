//go:build !windows

package api

import (
	"fmt"
	"os"
	"syscall"
)

func (s *Server) SignalProcess(pid int, force bool) (string, error) {
	sig := syscall.SIGTERM
	if force {
		sig = syscall.SIGKILL
	}
	proc, err := os.FindProcess(pid)
	if err != nil {
		return "", fmt.Errorf("process not found: %w", err)
	}
	if err := proc.Signal(sig); err != nil {
		return "", err
	}
	return sig.String(), nil
}
