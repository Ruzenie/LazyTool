//go:build darwin

package search

import (
	"context"
	"os/exec"
)

func NewSpotlightSearchProvider() LocalFileSearchProvider {
	return &spotlightSearchProvider{runner: execSpotlightCommandRunner{}}
}

type execSpotlightCommandRunner struct{}

func (execSpotlightCommandRunner) Run(ctx context.Context, name string, args ...string) ([]byte, error) {
	return exec.CommandContext(ctx, name, args...).Output()
}
