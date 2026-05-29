//go:build !darwin

package agenthost

import (
	"io"
	"os/exec"
	"sync"
)

func startAttachedProcess(cmd *exec.Cmd) (*processHandle, error) {
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	stderr, err := cmd.StderrPipe()
	if err != nil {
		return nil, err
	}
	outputReader, outputWriter := io.Pipe()
	if err := cmd.Start(); err != nil {
		_ = outputReader.Close()
		_ = outputWriter.Close()
		return nil, err
	}
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		_, _ = io.Copy(outputWriter, stdout)
	}()
	go func() {
		defer wg.Done()
		_, _ = io.Copy(outputWriter, stderr)
	}()
	go func() {
		wg.Wait()
		_ = outputWriter.Close()
	}()
	return &processHandle{
		input:  stdin,
		output: outputReader,
		cleanup: func() error {
			_ = stdin.Close()
			return outputReader.Close()
		},
	}, nil
}
