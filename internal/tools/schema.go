package tools

import (
	"fmt"
	"math"
	"net/url"
	"strings"
)

type Schema struct {
	Type                 string                    `json:"type"`
	Properties           map[string]SchemaProperty `json:"properties,omitempty"`
	Required             []string                  `json:"required,omitempty"`
	AdditionalProperties bool                      `json:"additionalProperties"`
}

type SchemaProperty struct {
	Type        string   `json:"type"`
	Description string   `json:"description,omitempty"`
	Enum        []string `json:"enum,omitempty"`
	Format      string   `json:"format,omitempty"`
	Schemes     []string `json:"schemes,omitempty"`
}

func (s Schema) Validate(input map[string]any) *ToolError {
	if s.Type != "" && s.Type != "object" {
		err := ErrInvalidInput
		err.Message = "only object schemas are supported"
		return &err
	}
	if input == nil {
		input = map[string]any{}
	}
	for _, name := range s.Required {
		value, ok := input[name]
		if !ok || value == nil {
			err := ErrInvalidInput
			err.Message = fmt.Sprintf("%s is required", name)
			return &err
		}
	}
	for name, value := range input {
		prop, ok := s.Properties[name]
		if !ok {
			if s.AdditionalProperties {
				continue
			}
			err := ErrInvalidInput
			err.Message = fmt.Sprintf("%s is not allowed", name)
			return &err
		}
		if prop.Type == "" || value == nil {
			continue
		}
		if !matchesType(value, prop.Type) {
			err := ErrInvalidInput
			err.Message = fmt.Sprintf("%s must be %s", name, prop.Type)
			return &err
		}
		if len(prop.Enum) > 0 {
			text, _ := value.(string)
			found := false
			for _, item := range prop.Enum {
				if text == item {
					found = true
					break
				}
			}
			if !found {
				err := ErrInvalidInput
				err.Message = fmt.Sprintf("%s must be one of %v", name, prop.Enum)
				return &err
			}
		}
		if prop.Format == "uri" {
			text, _ := value.(string)
			if err := validateURI(text, prop.Schemes); err != nil {
				return err
			}
		}
	}
	return nil
}

func validateURI(raw string, allowedSchemes []string) *ToolError {
	parsed, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || parsed.Scheme == "" || parsed.Host == "" {
		toolErr := ErrInvalidInput
		toolErr.Message = "url must be an absolute URI"
		return &toolErr
	}
	if len(allowedSchemes) == 0 {
		return nil
	}
	scheme := strings.ToLower(parsed.Scheme)
	for _, allowed := range allowedSchemes {
		if scheme == strings.ToLower(strings.TrimSpace(allowed)) {
			return nil
		}
	}
	toolErr := ErrInvalidInput
	toolErr.Message = fmt.Sprintf("url scheme must be one of %v", allowedSchemes)
	return &toolErr
}

func matchesType(value any, schemaType string) bool {
	switch schemaType {
	case "string":
		_, ok := value.(string)
		return ok
	case "boolean":
		_, ok := value.(bool)
		return ok
	case "number":
		switch n := value.(type) {
		case float64:
			return !math.IsNaN(n) && !math.IsInf(n, 0)
		case float32:
			return !math.IsNaN(float64(n)) && !math.IsInf(float64(n), 0)
		case int, int64, int32, uint, uint64, uint32:
			return true
		default:
			return false
		}
	case "integer":
		switch n := value.(type) {
		case int, int64, int32, uint, uint64, uint32:
			return true
		case float64:
			return !math.IsNaN(n) && !math.IsInf(n, 0) && math.Trunc(n) == n
		default:
			return false
		}
	case "object":
		_, ok := value.(map[string]any)
		return ok
	case "array":
		_, ok := value.([]any)
		return ok
	default:
		return true
	}
}
