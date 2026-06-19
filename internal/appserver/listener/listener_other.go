//go:build !darwin && !linux

package listener

import (
	"fmt"
	"net"
)

func newUnixLikeListener(opts Options) (net.Listener, error) {
	return nil, fmt.Errorf("%s listener is not supported on this platform yet", opts.Mode)
}
