//go:build darwin || linux

package listener

import (
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"
)

func newUnixLikeListener(opts Options) (net.Listener, error) {
	path := strings.TrimSpace(opts.SocketPath)
	if path == "" {
		return nil, fmt.Errorf("socket path is required for %s listener", opts.Mode)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, err
	}
	_ = os.Remove(path)
	ln, err := net.Listen("unix", path)
	if err != nil {
		return nil, err
	}
	if err := os.Chmod(path, 0o600); err != nil {
		_ = ln.Close()
		return nil, err
	}
	return &unixListener{Listener: ln, path: path}, nil
}

type unixListener struct {
	net.Listener
	path string
}

func (l *unixListener) Close() error {
	err := l.Listener.Close()
	_ = os.Remove(l.path)
	return err
}
