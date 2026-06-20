package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"
)

const maxContentLength = 1 << 20

type request struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
	hasID   bool
}

type response struct {
	JSONRPC string           `json:"jsonrpc"`
	ID      *json.RawMessage `json:"id"`
	Result  any              `json:"result,omitempty"`
	Error   *responseError   `json:"error,omitempty"`
}

func (r *request) UnmarshalJSON(data []byte) error {
	type requestAlias request
	var alias requestAlias
	if err := json.Unmarshal(data, &alias); err != nil {
		return err
	}
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}
	*r = request(alias)
	_, r.hasID = raw["id"]
	return nil
}

type responseError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

type mcpServer struct {
	backendURL string
	authToken  string
	client     *http.Client
}

func main() {
	defaultBackend := os.Getenv("LAZYTOOL_BACKEND")
	if defaultBackend == "" {
		defaultBackend = "http://127.0.0.1:8080"
	}
	backend := flag.String("backend", defaultBackend, "LazyTool backend URL")
	authToken := flag.String("auth-token", os.Getenv("LAZYTOOL_AUTH_TOKEN"), "LazyTool backend bearer token")
	flag.Parse()
	backendURL, err := normalizeBackendURL(*backend)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}

	server := mcpServer{
		backendURL: backendURL,
		authToken:  strings.TrimSpace(*authToken),
		client:     &http.Client{Timeout: 30 * time.Second},
	}
	if err := runStdio(os.Stdin, os.Stdout, server); err != nil && !errors.Is(err, io.EOF) {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func normalizeBackendURL(raw string) (string, error) {
	parsed, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || parsed.Scheme == "" || parsed.Host == "" {
		return "", fmt.Errorf("backend must be an absolute local HTTP URL")
	}
	if strings.ToLower(parsed.Scheme) != "http" {
		return "", fmt.Errorf("backend must use http")
	}
	host := strings.ToLower(parsed.Hostname())
	switch host {
	case "127.0.0.1", "localhost", "::1":
		return strings.TrimRight(parsed.String(), "/"), nil
	default:
		return "", fmt.Errorf("backend host must be local loopback")
	}
}

func runStdio(input io.Reader, output io.Writer, server mcpServer) error {
	reader := bufio.NewReader(input)
	for {
		msg, err := readMessage(reader)
		if err != nil {
			if errors.Is(err, io.EOF) {
				return nil
			}
			resp := parseErrorResponse(err)
			if writeErr := writeMessage(output, resp); writeErr != nil {
				return writeErr
			}
			return err
		}

		var req request
		if err := json.Unmarshal(msg, &req); err != nil {
			if writeErr := writeMessage(output, parseErrorResponse(err)); writeErr != nil {
				return writeErr
			}
			continue
		}
		if !req.hasID {
			continue
		}
		if err := writeMessage(output, server.handle(req)); err != nil {
			return err
		}
	}
}

func readMessage(reader *bufio.Reader) ([]byte, error) {
	contentLength := -1
	for {
		line, err := reader.ReadString('\n')
		if err != nil {
			return nil, err
		}
		line = strings.TrimRight(line, "\r\n")
		if line == "" {
			break
		}
		name, value, ok := strings.Cut(line, ":")
		if !ok {
			return nil, fmt.Errorf("invalid header: %s", line)
		}
		if strings.EqualFold(strings.TrimSpace(name), "Content-Length") {
			parsed, err := strconv.Atoi(strings.TrimSpace(value))
			if err != nil || parsed < 0 {
				return nil, fmt.Errorf("invalid Content-Length: %s", strings.TrimSpace(value))
			}
			if parsed > maxContentLength {
				return nil, fmt.Errorf("Content-Length %d exceeds maximum %d", parsed, maxContentLength)
			}
			contentLength = parsed
		}
	}
	if contentLength < 0 {
		return nil, errors.New("missing Content-Length")
	}
	body := make([]byte, contentLength)
	if _, err := io.ReadFull(reader, body); err != nil {
		return nil, err
	}
	return body, nil
}

func writeMessage(w io.Writer, resp response) error {
	if resp.JSONRPC == "" {
		resp.JSONRPC = "2.0"
	}
	body, err := json.Marshal(resp)
	if err != nil {
		return err
	}
	if _, err := fmt.Fprintf(w, "Content-Length: %d\r\n\r\n", len(body)); err != nil {
		return err
	}
	_, err = w.Write(body)
	return err
}

func (s mcpServer) handle(req request) response {
	switch req.Method {
	case "initialize":
		return response{
			JSONRPC: "2.0",
			ID:      responseID(req.ID),
			Result: map[string]any{
				"protocolVersion": "2024-11-05",
				"capabilities": map[string]any{
					"tools": map[string]any{},
				},
				"serverInfo": map[string]any{
					"name":    "lazytool-mcp",
					"version": "0.1.0",
				},
			},
		}
	case "tools/list":
		return s.handleToolsList(req)
	case "tools/call":
		return s.handleToolsCall(req)
	default:
		return errorResponse(req.ID, -32601, "method not found")
	}
}

func (s mcpServer) handleToolsList(req request) response {
	var backendResp struct {
		Tools []struct {
			Name        string          `json:"name"`
			Description string          `json:"description"`
			InputSchema json.RawMessage `json:"input_schema"`
		} `json:"tools"`
	}
	if err := s.getJSON("/api/tools", &backendResp); err != nil {
		return backendErrorResponse(req.ID, err)
	}
	tools := make([]map[string]any, 0, len(backendResp.Tools))
	for _, tool := range backendResp.Tools {
		entry := map[string]any{
			"name":        tool.Name,
			"description": tool.Description,
		}
		if len(tool.InputSchema) > 0 {
			var schema any
			if err := json.Unmarshal(tool.InputSchema, &schema); err != nil {
				return backendErrorResponse(req.ID, fmt.Errorf("backend_invalid_json: %w", err))
			}
			entry["inputSchema"] = schema
		}
		tools = append(tools, entry)
	}
	return response{JSONRPC: "2.0", ID: responseID(req.ID), Result: map[string]any{"tools": tools}}
}

func (s mcpServer) handleToolsCall(req request) response {
	var params struct {
		Name      string          `json:"name"`
		Arguments json.RawMessage `json:"arguments"`
	}
	if err := json.Unmarshal(req.Params, &params); err != nil {
		return errorResponse(req.ID, -32602, "invalid params")
	}
	if len(params.Arguments) == 0 {
		params.Arguments = json.RawMessage(`{}`)
	}
	var args any
	if err := json.Unmarshal(params.Arguments, &args); err != nil {
		return errorResponse(req.ID, -32602, "invalid params")
	}

	body := map[string]any{
		"tool_name": params.Name,
		"input":     args,
		"device_id": "local-mac",
		"caller": map[string]any{
			"type":  "mcp",
			"id":    "lazytool-mcp",
			"scope": "mcp:lazytool",
		},
	}
	var backendResp struct {
		Preview struct {
			ID                   string `json:"id"`
			ToolName             string `json:"tool_name"`
			RequiresConfirmation bool   `json:"requires_confirmation"`
			Summary              string `json:"summary"`
		} `json:"preview"`
	}
	if err := s.postJSON("/api/tools/preview", body, &backendResp); err != nil {
		return backendErrorResponse(req.ID, err)
	}

	if !backendResp.Preview.RequiresConfirmation {
		var executeResp struct {
			Receipt struct {
				ID        string `json:"id"`
				PreviewID string `json:"preview_id"`
				Status    string `json:"status"`
				Summary   string `json:"summary"`
			} `json:"receipt"`
		}
		executeBody := map[string]any{
			"preview_id": backendResp.Preview.ID,
			"confirmed":  false,
		}
		if err := s.postJSON("/api/tools/execute", executeBody, &executeResp); err != nil {
			return backendErrorResponse(req.ID, err)
		}
		text := executeResp.Receipt.Summary
		if text == "" {
			text = fmt.Sprintf("Executed %s", backendResp.Preview.ToolName)
		}
		return response{
			JSONRPC: "2.0",
			ID:      responseID(req.ID),
			Result: map[string]any{
				"content": []map[string]any{
					{"type": "text", "text": text},
				},
				"structuredContent": map[string]any{
					"preview_id": backendResp.Preview.ID,
					"receipt_id": executeResp.Receipt.ID,
					"tool_name":  backendResp.Preview.ToolName,
					"status":     executeResp.Receipt.Status,
					"summary":    executeResp.Receipt.Summary,
				},
			},
		}
	}

	status := "preview_ready"
	if backendResp.Preview.RequiresConfirmation {
		status = "confirmation_required"
	}
	text := backendResp.Preview.Summary
	if text == "" {
		text = fmt.Sprintf("Preview created for %s", backendResp.Preview.ToolName)
	}
	return response{
		JSONRPC: "2.0",
		ID:      responseID(req.ID),
		Result: map[string]any{
			"content": []map[string]any{
				{"type": "text", "text": text},
			},
			"structuredContent": map[string]any{
				"preview_id":            backendResp.Preview.ID,
				"tool_name":             backendResp.Preview.ToolName,
				"requires_confirmation": backendResp.Preview.RequiresConfirmation,
				"status":                status,
				"summary":               backendResp.Preview.Summary,
			},
		},
	}
}

func (s mcpServer) getJSON(path string, out any) error {
	httpReq, err := http.NewRequest(http.MethodGet, s.backendURL+path, nil)
	if err != nil {
		return err
	}
	return s.doJSON(httpReq, out)
}

func (s mcpServer) postJSON(path string, body any, out any) error {
	payload, err := json.Marshal(body)
	if err != nil {
		return err
	}
	httpReq, err := http.NewRequest(http.MethodPost, s.backendURL+path, bytes.NewReader(payload))
	if err != nil {
		return err
	}
	httpReq.Header.Set("Content-Type", "application/json")
	return s.doJSON(httpReq, out)
}

func (s mcpServer) doJSON(req *http.Request, out any) error {
	client := s.client
	if client == nil {
		client = http.DefaultClient
	}
	if strings.TrimSpace(s.authToken) != "" {
		req.Header.Set("Authorization", "Bearer "+strings.TrimSpace(s.authToken))
	}
	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("backend_unavailable: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return err
	}
	if resp.StatusCode >= http.StatusBadRequest {
		message := fmt.Sprintf("backend_error: status %d", resp.StatusCode)
		if len(body) > 0 {
			message += ": " + string(body)
		}
		return errors.New(message)
	}
	if err := json.Unmarshal(body, out); err != nil {
		return fmt.Errorf("backend_invalid_json: %w", err)
	}
	return nil
}

func parseErrorResponse(err error) response {
	return response{
		JSONRPC: "2.0",
		ID:      nil,
		Error: &responseError{
			Code:    -32700,
			Message: "parse error: " + err.Error(),
		},
	}
}

func backendErrorResponse(id json.RawMessage, err error) response {
	return errorResponse(id, -32000, err.Error())
}

func errorResponse(id json.RawMessage, code int, message string) response {
	return response{
		JSONRPC: "2.0",
		ID:      responseID(id),
		Error: &responseError{
			Code:    code,
			Message: message,
		},
	}
}

func responseID(id json.RawMessage) *json.RawMessage {
	if id == nil {
		return nil
	}
	return &id
}
