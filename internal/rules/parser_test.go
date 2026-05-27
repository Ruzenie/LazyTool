package rules

import (
	"os"
	"path/filepath"
	"testing"
)

func TestParseRules(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "rules.yaml")
	os.WriteFile(path, []byte(`
rules:
  - name: "test rule"
    when:
      device: "macbook"
      app: "com.apple.dt.Xcode"
      condition: "foreground"
    then:
      - execute:
          executor: "script"
          prompt: "echo hello"
      - notify:
          channel: "desktop"
          message: "Xcode is active"
`), 0644)

	rules, err := ParseFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(rules) != 1 {
		t.Fatalf("expected 1 rule, got %d", len(rules))
	}
	r := rules[0]
	if r.Name != "test rule" {
		t.Fatalf("expected 'test rule', got %s", r.Name)
	}
	if r.When.Device != "macbook" {
		t.Fatalf("expected macbook, got %s", r.When.Device)
	}
	if len(r.Then) != 2 {
		t.Fatalf("expected 2 actions, got %d", len(r.Then))
	}
}
