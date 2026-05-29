package tools

import "testing"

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

func TestToolErrorImplementsError(t *testing.T) {
	err := ToolError{Code: "invalid_input", Message: "url is required"}
	if err.Error() != "invalid_input: url is required" {
		t.Fatalf("unexpected error string %q", err.Error())
	}
}
