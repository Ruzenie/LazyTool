//go:build darwin

package agenthost

/*
#cgo darwin LDFLAGS: -lutil
#include <stdlib.h>
#include <sys/ioctl.h>
#include <util.h>
*/
import "C"

import (
	"fmt"
	"os"
	"os/exec"
	"syscall"
)

func startAttachedProcess(cmd *exec.Cmd) (*processHandle, error) {
	master, slave, err := openPTY()
	if err != nil {
		return nil, err
	}
	cmd.Stdin = slave
	cmd.Stdout = slave
	cmd.Stderr = slave
	cmd.SysProcAttr = &syscall.SysProcAttr{
		Setsid:  true,
		Setctty: true,
		Ctty:    0,
	}
	if err := cmd.Start(); err != nil {
		_ = master.Close()
		_ = slave.Close()
		return nil, err
	}
	_ = slave.Close()
	return &processHandle{
		input:  master,
		output: master,
		cleanup: func() error {
			return master.Close()
		},
	}, nil
}

func openPTY() (*os.File, *os.File, error) {
	var master C.int
	var slave C.int
	// PTY dimensions MUST match the frontend TerminalScreenRenderer grid
	// (rowCount × columnCount). The agent CLI lays out its full-screen TUI for
	// this size using absolute cursor positioning; if the renderer assumes a
	// different size, every position is off and the UI looks garbled/stuck.
	winsize := C.struct_winsize{
		ws_row: C.ushort(defaultPTYRows),
		ws_col: C.ushort(defaultPTYCols),
	}
	if _, err := C.openpty(&master, &slave, nil, nil, &winsize); err != nil {
		return nil, nil, fmt.Errorf("open pty: %w", err)
	}
	return os.NewFile(uintptr(master), "/dev/ptmx"), os.NewFile(uintptr(slave), "/dev/ttys"), nil
}
