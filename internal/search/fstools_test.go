package search

import (
	"os"
	"path/filepath"
	"testing"
)

func TestFSSandboxRejectsOutsidePaths(t *testing.T) {
	root := t.TempDir()
	outside := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "main.go"), []byte("package main"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(outside, "secret.go"), []byte("package x"), 0o644); err != nil {
		t.Fatal(err)
	}
	sb := NewFSSandbox([]string{root})

	if _, err := sb.ReadFile(filepath.Join(root, "main.go")); err != nil {
		t.Fatalf("in-sandbox read should succeed: %v", err)
	}
	if _, err := sb.ReadFile(filepath.Join(outside, "secret.go")); err != ErrOutsideSandbox {
		t.Fatalf("outside read should be rejected, got %v", err)
	}
	if _, err := sb.ReadFile(filepath.Join(root, "..", filepath.Base(outside), "secret.go")); err != ErrOutsideSandbox {
		t.Fatalf("traversal read should be rejected, got %v", err)
	}
}

func TestFSSandboxRejectsSymlinkEscape(t *testing.T) {
	root := t.TempDir()
	outside := t.TempDir()
	target := filepath.Join(outside, "leak.go")
	if err := os.WriteFile(target, []byte("package leak"), 0o644); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(root, "link.go")
	if err := os.Symlink(target, link); err != nil {
		t.Skipf("symlink unsupported: %v", err)
	}
	sb := NewFSSandbox([]string{root})
	if _, err := sb.ReadFile(link); err != ErrOutsideSandbox {
		t.Fatalf("symlink escape should be rejected, got %v", err)
	}
}

func TestFSSandboxSkipsSecretFiles(t *testing.T) {
	root := t.TempDir()
	for _, name := range []string{".env", "service.pem", "app_secret.go", "config.yaml"} {
		if err := os.WriteFile(filepath.Join(root, name), []byte("x: 1"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	sb := NewFSSandbox([]string{root})
	entries, err := sb.ListDir(root)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if e.Name == ".env" || e.Name == "service.pem" || e.Name == "app_secret.go" {
			t.Fatalf("secret file leaked in listing: %s", e.Name)
		}
	}
	if _, err := sb.ReadFile(filepath.Join(root, ".env")); err == nil {
		t.Fatal("reading .env should fail")
	}
}

func TestFSSandboxFindAndGrep(t *testing.T) {
	root := t.TempDir()
	sub := filepath.Join(root, "search")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(sub, "store.go"), []byte("package search\nfunc Query() {}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	sb := NewFSSandbox([]string{root})

	found, err := sb.FindFiles("search store", 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(found) == 0 {
		t.Fatal("expected to find search/store.go")
	}
	matches, err := sb.GrepContent("func Query", 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(matches) == 0 {
		t.Fatal("expected grep to find func Query")
	}
}
