package main

import "testing"

func TestChooseDeviceNamePrefersComputerName(t *testing.T) {
	got := chooseDeviceName(" ruzenie的MacBook Pro \n", "LocalHost", "Mac.lan")
	if got != "ruzenie的MacBook Pro" {
		t.Fatalf("chooseDeviceName() = %q", got)
	}
}

func TestChooseDeviceNameFallsBackToLocalHostName(t *testing.T) {
	got := chooseDeviceName("", "ruzeniedeMacBook-Pro", "Mac.lan")
	if got != "ruzeniedeMacBook-Pro" {
		t.Fatalf("chooseDeviceName() = %q", got)
	}
}

func TestChooseDeviceNameFallsBackToHostname(t *testing.T) {
	got := chooseDeviceName("", "", "Mac.lan")
	if got != "Mac.lan" {
		t.Fatalf("chooseDeviceName() = %q", got)
	}
}

func TestNormalizeServeOptionsDefaultsToLoopbackTCPWithToken(t *testing.T) {
	opts, err := normalizeServeOptions(serveOptions{}, func(key string) string {
		if key == "LAZYTOOL_AUTH_TOKEN" {
			return "dev-token"
		}
		return ""
	}, 8080)
	if err != nil {
		t.Fatal(err)
	}
	if opts.ListenMode != "tcp" || opts.Host != "127.0.0.1" || opts.Port != 8080 {
		t.Fatalf("opts = %#v", opts)
	}
	if opts.AuthToken != "dev-token" {
		t.Fatalf("AuthToken = %q", opts.AuthToken)
	}
}

func TestNormalizeServeOptionsRequiresTokenForTCPUnlessDevNoAuth(t *testing.T) {
	_, err := normalizeServeOptions(serveOptions{ListenMode: "tcp"}, func(string) string { return "" }, 8080)
	if err == nil {
		t.Fatal("expected tcp without token to be rejected")
	}
}

func TestNormalizeServeOptionsRejectsPublicTCPHost(t *testing.T) {
	_, err := normalizeServeOptions(serveOptions{ListenMode: "tcp", Host: "0.0.0.0"}, func(string) string { return "token" }, 8080)
	if err == nil {
		t.Fatal("expected public host rejection")
	}
}

func TestNormalizeServeOptionsRequiresTokenForIPC(t *testing.T) {
	_, err := normalizeServeOptions(serveOptions{ListenMode: "ipc", SocketPath: "/tmp/lazytool.sock"}, func(string) string { return "" }, 8080)
	if err == nil {
		t.Fatal("expected missing token rejection")
	}
}

func TestNormalizeServeOptionsAllowsDevNoAuthOnlyForTCP(t *testing.T) {
	if _, err := normalizeServeOptions(serveOptions{ListenMode: "tcp", DevNoAuth: true}, func(string) string { return "" }, 8080); err != nil {
		t.Fatalf("tcp dev-no-auth rejected: %v", err)
	}
	if _, err := normalizeServeOptions(serveOptions{ListenMode: "ipc", SocketPath: "/tmp/lazytool.sock", DevNoAuth: true}, func(string) string { return "" }, 8080); err == nil {
		t.Fatal("ipc dev-no-auth accepted")
	}
}
