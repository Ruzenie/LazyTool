package tools

import (
	"context"
	"math"
	"reflect"
	"strings"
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

func TestSchemaValidateRejectsUnsupportedURLScheme(t *testing.T) {
	schema := Schema{
		Type: "object",
		Properties: map[string]SchemaProperty{
			"url": {Type: "string", Format: "uri", Schemes: []string{"http", "https"}},
		},
		Required: []string{"url"},
	}
	err := schema.Validate(map[string]any{"url": "file:///etc/passwd"})
	if err == nil || err.Code != ErrInvalidInput.Code {
		t.Fatalf("expected invalid input for unsupported URL scheme, got %#v", err)
	}
}

func TestSchemaValidateAcceptsHTTPSURL(t *testing.T) {
	schema := Schema{
		Type: "object",
		Properties: map[string]SchemaProperty{
			"url": {Type: "string", Format: "uri", Schemes: []string{"http", "https"}},
		},
		Required: []string{"url"},
	}
	if err := schema.Validate(map[string]any{"url": "https://example.com/path"}); err != nil {
		t.Fatalf("expected valid HTTPS URL, got %v", err)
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

func TestDefaultDefinitionsExposeCoreAndMediaTools(t *testing.T) {
	registry := NewRegistry()
	if err := RegisterDefaults(registry, DefaultExecutors{}); err != nil {
		t.Fatal(err)
	}
	items := registry.List()
	names := map[string]bool{}
	for _, item := range items {
		names[item.Name] = true
	}
	for _, name := range []string{"macos.open_app", "macos.read_frontmost_context", "browser.open_url", "shortcut.run", "dev.run_cli_task", "media.generate_image", "media.generate_video"} {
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

func TestDefaultBrowserOpenURLFingerprintPreservesPathAndQueryCase(t *testing.T) {
	registry := NewRegistry()
	if err := RegisterDefaults(registry, DefaultExecutors{}); err != nil {
		t.Fatal(err)
	}
	def, ok := registry.Get("browser.open_url")
	if !ok {
		t.Fatal("browser.open_url missing")
	}

	got := def.Fingerprint(map[string]any{"url": " HTTPS://Example.COM/Mixed Path?Q=Value "})

	if got != "https://example.com/Mixed%20Path?Q=Value" {
		t.Fatalf("fingerprint = %q", got)
	}
}

type recordingAutomationAdapter struct {
	ctx     context.Context
	preview automation.Preview
	receipt automation.Receipt
}

func (a *recordingAutomationAdapter) Execute(ctx context.Context, preview automation.Preview) (automation.Receipt, error) {
	a.ctx = ctx
	a.preview = preview
	return a.receipt, nil
}

func TestAutomationAdapterExecutorForwardsContextAndPreview(t *testing.T) {
	ctx := context.WithValue(context.Background(), "request-id", "req-1")
	preview := automation.Preview{ID: "preview-1", Action: "browser.open_url", Summary: "open"}
	adapter := &recordingAutomationAdapter{receipt: automation.Receipt{Status: "success", Summary: "opened"}}

	receipt, err := (AutomationAdapterExecutor{Adapter: adapter}).Execute(ctx, Context{DeviceID: "local-mac"}, preview)
	if err != nil {
		t.Fatal(err)
	}
	if receipt.Status != "success" || receipt.Summary != "opened" {
		t.Fatalf("receipt = %#v", receipt)
	}
	if adapter.ctx != ctx {
		t.Fatal("adapter did not receive original context")
	}
	if !reflect.DeepEqual(adapter.preview, preview) {
		t.Fatalf("adapter preview = %#v, want %#v", adapter.preview, preview)
	}
}

func TestAutomationAdapterExecutorReturnsControlledErrorWhenAdapterMissing(t *testing.T) {
	_, err := (AutomationAdapterExecutor{}).Execute(context.Background(), Context{}, automation.Preview{})
	if err == nil || !strings.Contains(err.Error(), "tool adapter is not configured") {
		t.Fatalf("expected controlled adapter configuration error, got %v", err)
	}
}

func TestRegistryCopiesOriginalSchemaOnRegister(t *testing.T) {
	registry := NewRegistry()
	def := mutableSchemaToolDefinition()
	if err := registry.Register(def); err != nil {
		t.Fatal(err)
	}

	def.InputSchema.Properties["target"] = SchemaProperty{Type: "number", Enum: []string{"mutated"}}
	def.InputSchema.Required[0] = "mutated"
	def.InputSchema.Properties["mode"].Enum[0] = "mutated"

	got, ok := registry.Get("test.mutable_schema")
	if !ok {
		t.Fatal("definition missing")
	}
	if got.InputSchema.Properties["target"].Type != "string" {
		t.Fatalf("registered property mutated: %#v", got.InputSchema.Properties["target"])
	}
	if got.InputSchema.Required[0] != "target" {
		t.Fatalf("registered required mutated: %#v", got.InputSchema.Required)
	}
	if got.InputSchema.Properties["mode"].Enum[0] != "safe" {
		t.Fatalf("registered enum mutated: %#v", got.InputSchema.Properties["mode"].Enum)
	}
}

func TestRegistryGetReturnsSchemaCopy(t *testing.T) {
	registry := NewRegistry()
	if err := registry.Register(mutableSchemaToolDefinition()); err != nil {
		t.Fatal(err)
	}

	got, ok := registry.Get("test.mutable_schema")
	if !ok {
		t.Fatal("definition missing")
	}
	got.InputSchema.Properties["target"] = SchemaProperty{Type: "number"}
	got.InputSchema.Required[0] = "mutated"
	got.InputSchema.Properties["mode"].Enum[0] = "mutated"
	got.OutputSchema.Properties["status"] = SchemaProperty{Type: "number"}

	gotAgain, ok := registry.Get("test.mutable_schema")
	if !ok {
		t.Fatal("definition missing on second get")
	}
	if gotAgain.InputSchema.Properties["target"].Type != "string" {
		t.Fatalf("stored input property mutated: %#v", gotAgain.InputSchema.Properties["target"])
	}
	if gotAgain.InputSchema.Required[0] != "target" {
		t.Fatalf("stored required mutated: %#v", gotAgain.InputSchema.Required)
	}
	if gotAgain.InputSchema.Properties["mode"].Enum[0] != "safe" {
		t.Fatalf("stored enum mutated: %#v", gotAgain.InputSchema.Properties["mode"].Enum)
	}
	if gotAgain.OutputSchema == nil || gotAgain.OutputSchema.Properties["status"].Type != "string" {
		t.Fatalf("stored output schema mutated: %#v", gotAgain.OutputSchema)
	}
}

func TestRegistryListReturnsSchemaCopy(t *testing.T) {
	registry := NewRegistry()
	if err := registry.Register(mutableSchemaToolDefinition()); err != nil {
		t.Fatal(err)
	}

	items := registry.List()
	if len(items) != 1 {
		t.Fatalf("unexpected definitions: %#v", items)
	}
	items[0].InputSchema.Properties["target"] = SchemaProperty{Type: "number"}
	items[0].InputSchema.Required[0] = "mutated"
	items[0].InputSchema.Properties["mode"].Enum[0] = "mutated"
	items[0].OutputSchema.Properties["status"] = SchemaProperty{Type: "number"}

	itemsAgain := registry.List()
	if len(itemsAgain) != 1 {
		t.Fatalf("unexpected definitions on second list: %#v", itemsAgain)
	}
	if itemsAgain[0].InputSchema.Properties["target"].Type != "string" {
		t.Fatalf("stored public input property mutated: %#v", itemsAgain[0].InputSchema.Properties["target"])
	}
	if itemsAgain[0].InputSchema.Required[0] != "target" {
		t.Fatalf("stored public required mutated: %#v", itemsAgain[0].InputSchema.Required)
	}
	if itemsAgain[0].InputSchema.Properties["mode"].Enum[0] != "safe" {
		t.Fatalf("stored public enum mutated: %#v", itemsAgain[0].InputSchema.Properties["mode"].Enum)
	}
	if itemsAgain[0].OutputSchema == nil || itemsAgain[0].OutputSchema.Properties["status"].Type != "string" {
		t.Fatalf("stored public output schema mutated: %#v", itemsAgain[0].OutputSchema)
	}
}

func mutableSchemaToolDefinition() ToolDefinition {
	outputSchema := Schema{Type: "object", Properties: map[string]SchemaProperty{
		"status": {Type: "string", Enum: []string{"success", "failed"}},
	}, Required: []string{"status"}}
	return ToolDefinition{
		Name:        "test.mutable_schema",
		Title:       "Mutable Schema",
		Description: "Tool with mutable schemas.",
		Category:    CategorySystem,
		InputSchema: Schema{
			Type: "object",
			Properties: map[string]SchemaProperty{
				"target": {Type: "string"},
				"mode":   {Type: "string", Enum: []string{"safe", "fast"}},
			},
			Required: []string{"target"},
		},
		OutputSchema:    &outputSchema,
		Risk:            RiskLow,
		SupportsPreview: true,
		Fingerprint:     func(input map[string]any) string { return "fp" },
		Summary:         func(input map[string]any) string { return "summary" },
	}
}
