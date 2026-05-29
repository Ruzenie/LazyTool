package tools

import (
	"context"
	"math"
	"testing"

	"github.com/ruzenie/lazy-tool/internal/automation"
)

func TestSchemaValidateRequiresObject(t *testing.T) {
	schema := Schema{
		Type: "object",
		Properties: map[string]SchemaProperty{
			"url": {Type: "string"},
		},
		Required: []string{"url"},
	}
	err := schema.Validate(map[string]any{})
	if err == nil || err.Code != ErrInvalidInput.Code {
		t.Fatalf("expected invalid input for missing url, got %#v", err)
	}
}

func TestSchemaValidateAcceptsRequiredString(t *testing.T) {
	schema := Schema{
		Type: "object",
		Properties: map[string]SchemaProperty{
			"url": {Type: "string"},
		},
		Required: []string{"url"},
	}
	if err := schema.Validate(map[string]any{"url": "https://example.com"}); err != nil {
		t.Fatalf("expected valid input, got %v", err)
	}
}

func TestSchemaValidateRejectsWrongType(t *testing.T) {
	schema := Schema{
		Type: "object",
		Properties: map[string]SchemaProperty{
			"confirmed": {Type: "boolean"},
		},
	}
	err := schema.Validate(map[string]any{"confirmed": "true"})
	if err == nil || err.Code != ErrInvalidInput.Code {
		t.Fatalf("expected invalid input for wrong type, got %#v", err)
	}
}

func TestSchemaValidateRejectsNonFiniteFloat32Number(t *testing.T) {
	schema := Schema{
		Type: "object",
		Properties: map[string]SchemaProperty{
			"score": {Type: "number"},
		},
	}
	err := schema.Validate(map[string]any{"score": float32(math.Inf(1))})
	if err == nil || err.Code != ErrInvalidInput.Code {
		t.Fatalf("expected invalid input for non-finite number, got %#v", err)
	}
}

func TestSchemaValidateRejectsNonFiniteFloat64Integer(t *testing.T) {
	schema := Schema{
		Type: "object",
		Properties: map[string]SchemaProperty{
			"count": {Type: "integer"},
		},
	}
	err := schema.Validate(map[string]any{"count": math.Inf(1)})
	if err == nil || err.Code != ErrInvalidInput.Code {
		t.Fatalf("expected invalid input for non-finite integer, got %#v", err)
	}
}

func TestToolErrorImplementsError(t *testing.T) {
	err := ToolError{Code: "invalid_input", Message: "url is required"}
	if err.Error() != "invalid_input: url is required" {
		t.Fatalf("unexpected error string %q", err.Error())
	}
}

func TestRegistryRejectsDuplicateToolNames(t *testing.T) {
	registry := NewRegistry()
	def := ToolDefinition{
		Name:            "browser.open_url",
		Title:           "Open URL",
		Description:     "Open a URL",
		Category:        CategoryBrowser,
		InputSchema:     Schema{Type: "object"},
		Risk:            RiskLow,
		SupportsPreview: true,
		Fingerprint:     func(input map[string]any) string { return "fp" },
		Summary:         func(input map[string]any) string { return "summary" },
		Executor: ExecutorFunc(func(ctx context.Context, toolCtx Context, preview automation.Preview) (automation.Receipt, error) {
			return automation.Receipt{Status: "success"}, nil
		}),
	}
	if err := registry.Register(def); err != nil {
		t.Fatalf("first register failed: %v", err)
	}
	if err := registry.Register(def); err == nil || err.Code != ErrInvalidInput.Code {
		t.Fatalf("expected duplicate registration error, got %#v", err)
	}
}

func TestRegistryListsDefinitionsSorted(t *testing.T) {
	registry := NewRegistry()
	for _, name := range []string{"macos.open_app", "browser.open_url"} {
		err := registry.Register(ToolDefinition{
			Name:            name,
			Title:           name,
			Description:     name,
			Category:        CategorySystem,
			InputSchema:     Schema{Type: "object"},
			Risk:            RiskLow,
			SupportsPreview: true,
			Fingerprint:     func(input map[string]any) string { return "fp" },
			Summary:         func(input map[string]any) string { return "summary" },
			Executor: ExecutorFunc(func(ctx context.Context, toolCtx Context, preview automation.Preview) (automation.Receipt, error) {
				return automation.Receipt{Status: "success"}, nil
			}),
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	items := registry.List()
	if len(items) != 2 || items[0].Name != "browser.open_url" || items[1].Name != "macos.open_app" {
		t.Fatalf("unexpected list order: %#v", items)
	}
}

func TestDefaultDefinitionsExposeFiveTools(t *testing.T) {
	registry := NewRegistry()
	if err := RegisterDefaults(registry, DefaultExecutors{}); err != nil {
		t.Fatal(err)
	}
	items := registry.List()
	names := map[string]bool{}
	for _, item := range items {
		names[item.Name] = true
	}
	for _, name := range []string{"macos.open_app", "macos.read_frontmost_context", "browser.open_url", "shortcut.run", "dev.run_cli_task"} {
		if !names[name] {
			t.Fatalf("missing default tool %s in %#v", name, items)
		}
	}
	shortcut, ok := registry.Get("shortcut.run")
	if !ok {
		t.Fatal("shortcut.run missing")
	}
	if shortcut.Risk != RiskMedium || shortcut.AllowWhitelist {
		t.Fatalf("shortcut.run should be medium risk and not whitelistable: %#v", shortcut)
	}
}
