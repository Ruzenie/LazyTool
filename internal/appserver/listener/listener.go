package listener

import (
	"fmt"
	"net"
	"strings"
)

type Mode string

const (
	ModeTCP  Mode = "tcp"
	ModeUnix Mode = "unix"
	ModeIPC  Mode = "ipc"
)

type Options struct {
	Mode       Mode
	Host       string
	Port       int
	SocketPath string
}

func New(opts Options) (net.Listener, error) {
	switch opts.Mode {
	case "", ModeTCP:
		if err := ValidateTCPHost(opts.Host); err != nil {
			return nil, err
		}
		return net.Listen("tcp", fmt.Sprintf("%s:%d", opts.Host, opts.Port))
	case ModeUnix, ModeIPC:
		return newUnixLikeListener(opts)
	default:
		return nil, fmt.Errorf("unsupported listen mode %q", opts.Mode)
	}
}

func ValidateTCPHost(host string) error {
	switch strings.ToLower(strings.TrimSpace(host)) {
	case "127.0.0.1", "localhost", "::1":
		return nil
	default:
		return fmt.Errorf("tcp debug listener must bind loopback, got %q", host)
	}
}
