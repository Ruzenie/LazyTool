package workflow

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// httpResponseBodyLimit bounds how much of a response body we read into memory.
const httpResponseBodyLimit = 1 << 20 // 1 MiB

// httpMethods is the whitelist of methods the HTTP request node accepts.
var httpMethods = map[string]bool{
	http.MethodGet:    true,
	http.MethodPost:   true,
	http.MethodPut:    true,
	http.MethodPatch:  true,
	http.MethodDelete: true,
	http.MethodHead:   true,
}

// HTTPRequestExecutor performs an outbound HTTP request and returns the
// response as node output. URL, headers and body are already rendered from the
// workflow context by the engine before they reach Execute.
type HTTPRequestExecutor struct {
	client *http.Client
}

// NewHTTPRequestExecutor builds an executor. Pass nil to use a default client
// with a 30s timeout; inject a client in tests.
func NewHTTPRequestExecutor(client *http.Client) HTTPRequestExecutor {
	if client == nil {
		client = &http.Client{Timeout: 30 * time.Second}
	}
	return HTTPRequestExecutor{client: client}
}

func (e HTTPRequestExecutor) Execute(ctx context.Context, req NodeExecuteRequest, emit NodeEventSink) (NodeOutput, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	method := strings.ToUpper(strings.TrimSpace(firstNonEmpty(configString(req.Input, "method"), configString(req.Node.Config, "method"), http.MethodGet)))
	if !httpMethods[method] {
		return nil, fmt.Errorf("unsupported http method %q", method)
	}

	rawURL := firstNonEmpty(configString(req.Input, "url"), configString(req.Node.Config, "url"))
	if rawURL == "" {
		return nil, fmt.Errorf("url is required")
	}
	if !strings.HasPrefix(rawURL, "http://") && !strings.HasPrefix(rawURL, "https://") {
		return nil, fmt.Errorf("url must start with http:// or https://")
	}

	if seconds := configInt(req.Input, "timeout_seconds"); seconds > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, time.Duration(seconds)*time.Second)
		defer cancel()
	}

	var bodyReader io.Reader
	body := firstNonEmpty(configString(req.Input, "body"), configString(req.Node.Config, "body"))
	if body != "" && method != http.MethodGet && method != http.MethodHead {
		bodyReader = strings.NewReader(body)
	}

	httpReq, err := http.NewRequestWithContext(ctx, method, rawURL, bodyReader)
	if err != nil {
		return nil, err
	}
	headers := httpHeaderMap(req.Input["headers"])
	for key, value := range headers {
		httpReq.Header.Set(key, value)
	}

	emitNodeHTTPLog(emit, fmt.Sprintf("%s %s", method, rawURL))

	started := time.Now()
	resp, err := e.client.Do(httpReq)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	rawBody, err := io.ReadAll(io.LimitReader(resp.Body, httpResponseBodyLimit))
	if err != nil {
		return nil, err
	}
	durationMS := time.Since(started).Milliseconds()

	output := NodeOutput{
		"method":      method,
		"url":         rawURL,
		"status_code": resp.StatusCode,
		"ok":          resp.StatusCode >= 200 && resp.StatusCode < 300,
		"headers":     responseHeaderMap(resp.Header),
		"body":        string(rawBody),
		"duration_ms": durationMS,
	}
	var parsed any
	if err := json.Unmarshal(rawBody, &parsed); err == nil {
		output["json"] = parsed
	}
	return output, nil
}

func emitNodeHTTPLog(emit NodeEventSink, message string) {
	if emit == nil || strings.TrimSpace(message) == "" {
		return
	}
	emit(RunEventNodeLog, map[string]any{"message": message})
}

// httpHeaderMap normalizes a config headers value (map[string]any) into a
// string map, skipping blank keys and nil values.
func httpHeaderMap(value any) map[string]string {
	raw, ok := value.(map[string]any)
	if !ok {
		return nil
	}
	headers := map[string]string{}
	for key, item := range raw {
		key = strings.TrimSpace(key)
		if key == "" || item == nil {
			continue
		}
		headers[key] = fmt.Sprint(item)
	}
	if len(headers) == 0 {
		return nil
	}
	return headers
}

// responseHeaderMap flattens response headers into a single-value string map so
// the result is easy to render and reference downstream.
func responseHeaderMap(header http.Header) map[string]any {
	if len(header) == 0 {
		return nil
	}
	out := make(map[string]any, len(header))
	for key, values := range header {
		out[key] = strings.Join(values, ", ")
	}
	return out
}

// configInt reads an integer-ish config value (accepts numbers or numeric
// strings) and returns 0 when absent or unparseable.
func configInt(config map[string]any, key string) int {
	if config == nil {
		return 0
	}
	switch typed := config[key].(type) {
	case int:
		return typed
	case int64:
		return int(typed)
	case float64:
		return int(typed)
	case json.Number:
		if n, err := typed.Int64(); err == nil {
			return int(n)
		}
	case string:
		trimmed := strings.TrimSpace(typed)
		if trimmed == "" {
			return 0
		}
		var n int
		if _, err := fmt.Sscanf(trimmed, "%d", &n); err == nil {
			return n
		}
	}
	return 0
}
