//go:build darwin

package search

import (
	"bufio"
	"context"
	"io"
	"os/exec"
)

func NewSpotlightSearchProvider() LocalFileSearchProvider {
	return NewSpotlightSearchProviderWithOptions(SpotlightSearchOptions{})
}

func NewSpotlightSearchProviderWithOptions(options SpotlightSearchOptions) LocalFileSearchProvider {
	return newSpotlightSearchProvider(execSpotlightCommandRunner{}, options)
}

type execSpotlightCommandRunner struct{}

func (execSpotlightCommandRunner) Run(ctx context.Context, name string, args []string, onLine func(string) bool) error {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Stderr = io.Discard
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	stoppedEarly := false
	scanner := bufio.NewScanner(stdout)
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for scanner.Scan() {
		if onLine != nil && !onLine(scanner.Text()) {
			stoppedEarly = true
			if cmd.Process != nil {
				_ = cmd.Process.Kill()
			}
			break
		}
	}
	scanErr := scanner.Err()
	waitErr := cmd.Wait()
	if stoppedEarly {
		return nil
	}
	if scanErr != nil {
		return scanErr
	}
	return waitErr
}
