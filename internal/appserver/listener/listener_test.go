package listener

import (
	"net"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestValidateTCPHostAllowsLoopbackOnly(t *testing.T) {
	for _, host := range []string{"127.0.0.1", "localhost", "::1"} {
		if err := ValidateTCPHost(host); err != nil {
			t.Fatalf("host %q rejected: %v", host, err)
		}
	}
	for _, host := range []string{"", "0.0.0.0", "::", "192.168.1.10"} {
		if err := ValidateTCPHost(host); err == nil {
			t.Fatalf("host %q accepted, want rejection", host)
		}
	}
}

func TestNewTCPListenerBindsLoopback(t *testing.T) {
	ln, err := New(Options{Mode: ModeTCP, Host: "127.0.0.1", Port: 0})
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	if host, _, err := net.SplitHostPort(ln.Addr().String()); err != nil || host != "127.0.0.1" {
		t.Fatalf("addr = %q err=%v", ln.Addr().String(), err)
	}
}

func TestNewUnixListenerCreatesPrivateSocket(t *testing.T) {
	if runtime.GOOS != "darwin" && runtime.GOOS != "linux" {
		t.Skip("unix sockets are covered on darwin/linux")
	}
	dir, err := os.MkdirTemp("/tmp", "lazytool-listener-test")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(dir)
	path := filepath.Join(dir, "lazytool.sock")
	ln, err := New(Options{Mode: ModeUnix, SocketPath: path})
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm()&0o077 != 0 {
		t.Fatalf("socket permissions = %v, want no group/world access", info.Mode().Perm())
	}
}
