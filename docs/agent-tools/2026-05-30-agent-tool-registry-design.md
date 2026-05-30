# Agent Tool Registry Design

Date: 2026-05-30

## Context

LazyTool already has the foundations for local agent automation:

- A Go backend with `internal/automation` for preview, execute, permission checks, whitelist, receipts, and audit.
- A macOS app that calls the backend and hosts local workflows.
- Hosted agent sessions for Codex, Claude Code, and OpenCode under `internal/agenthost`.
- A small set of hard-coded automation actions, including opening apps, opening URLs, reading frontmost context, running shortcuts, searching Lark, and dispatching development tasks.

The current limitation is that tools are not a first-class registry. Action policy, summaries, adapters, and API behavior are spread across several hard-coded maps and switches. This makes it slow to add many tools and risky to expose them to external agents.

The goal of this design is to turn LazyTool into a local tool substrate for agents: one registry, one permission model, one preview/execute flow, and multiple protocol entry points.

## Goals

The first milestone will provide:

1. A unified tool registry used by internal LazyTool agents, the macOS app, HTTP clients, and external MCP clients.
2. HTTP APIs for listing, previewing, executing, and auditing tools.
3. A lightweight MCP server that exposes the same tools to Codex, Claude Code, OpenCode, and other local MCP-capable agents.
4. A risk-based permission model where low-risk tools can be whitelisted and medium/high-risk tools require confirmation.
5. Five migrated example tools that exercise the full path from discovery to audit.
6. Compatibility for the existing `/api/automation/*` endpoints during the migration.

## Non-goals

The first milestone will not include:

- Arbitrary shell execution as a general tool.
- Remote device execution.
- A tool marketplace or complex App-side tool management UI.
- Loading and enabling third-party declarative tool packs.
- Keyboard/mouse control, screen control, or message sending tools.
- A second execution path inside MCP that bypasses the LazyTool backend.

## Architecture

The core change is to introduce an Agent Tool Registry as the single source of truth for tool definitions and execution.

```text
Internal Agent / App / HTTP Client / MCP Client
        -> Tool Registry
        -> Policy + Permission + Preview
        -> Confirmation / Whitelist
        -> Tool Executor
        -> Receipt + Audit
```

Suggested package boundaries:

- `internal/tools`: tool definitions, registry, schemas, validation, caller context, preview models, execution models, result models, and shared errors.
- `internal/automation`: compatibility and persistence layer for existing automation behavior, including permission checks, whitelist, receipts, and audit.
- `internal/api`: HTTP routes for `/api/tools/*` plus compatibility routes for `/api/automation/*`.
- `cmd/lazytool-mcp`: a stdio MCP server that maps registry definitions to MCP tools and calls the local LazyTool HTTP API.

The registry is the canonical model. HTTP and MCP are protocol adapters. They must not define separate tool metadata, permission rules, or execution behavior.

## Tool Definition

Each tool will be registered with a typed definition:

```text
ToolDefinition
- name: globally unique id, for example browser.open_url
- title: short human-readable label
- description: description shown to UI and agents
- category: macos | browser | dev | lark | shortcut | system
- input_schema: JSON Schema for validation and MCP exposure
- output_schema: optional JSON Schema for structured output
- risk: low | medium | high
- permissions: automation | accessibility | screen_recording | shell | network
- scopes: reserved for future caller/session authorization
- supports_preview: whether preview is available
- allow_whitelist: whether low-risk calls may be remembered
- fingerprint: tool-specific stable input fingerprint strategy
- executor: Go handler for the tool
```

The registry rejects duplicate tool names and invalid definitions at startup. Tool names use dotted namespaces such as `macos.open_app`, `browser.open_url`, and `dev.run_cli_task`.

The first milestone will use Go-registered tools only. The model leaves room for declarative tool packs later, but tool pack loading is intentionally out of scope.

## First Tools

The first registry will include five tools, migrated from existing behavior:

| Tool | Risk | Permissions | Whitelist | Purpose |
| --- | --- | --- | --- | --- |
| `macos.open_app` | low | automation | yes | Open or switch to a local macOS app. |
| `macos.read_frontmost_context` | medium | accessibility | no | Read the frontmost app and window title. |
| `browser.open_url` | low | automation, network | yes | Open a URL, optionally in a target browser. |
| `shortcut.run` | medium | shell, automation | no | Run a named macOS Shortcut. |
| `dev.run_cli_task` | medium | shell | no | Dispatch a task to Codex, Claude Code, or OpenCode. |

These tools are enough to validate discovery, schema export, preview, confirmation, execution, audit, and MCP exposure without adding broad dangerous capabilities.

## Preview And Execute Flow

All calls use a two-step flow.

Preview request:

```text
preview_tool_call(tool_name, input, device_id, caller)
```

Preview behavior:

1. Validate the tool name.
2. Validate `input` against `input_schema`.
3. Resolve tool definition, risk, permissions, and whitelist behavior.
4. Check required system permissions.
5. Build a human-readable summary.
6. Compute the tool-specific `input_fingerprint`.
7. Return a preview with `preview_id`, risk, required permissions, summary, expiration, and confirmation requirement.

Execute request:

```text
execute_tool_call(preview_id, confirmed, remember_for_low_risk)
```

Execute behavior:

1. Load the preview and reject missing or expired previews.
2. Re-check permissions.
3. Re-evaluate confirmation requirements.
4. Reject calls that require confirmation when `confirmed` is false.
5. Run the tool executor.
6. Fill receipt defaults.
7. Append audit.
8. Store whitelist only when the call succeeded, the tool is low-risk, and the user requested remembering it.

The preview step is never skipped for external MCP calls.

## Whitelist Key

Whitelist entries are scoped by tool, device, caller scope, and normalized input:

```text
tool_name + device_id + caller_scope + input_fingerprint
```

This prevents broad approvals. For example, whitelisting one URL does not whitelist all `browser.open_url` calls, and approving one `dev.run_cli_task` does not approve arbitrary future prompts.

Initial fingerprint strategies:

- `macos.open_app`: normalized app name or bundle id.
- `browser.open_url`: full normalized URL.
- `shortcut.run`: no whitelist in the first milestone.
- `macos.read_frontmost_context`: no whitelist in the first milestone.
- `dev.run_cli_task`: no whitelist in the first milestone.

## Error Model

HTTP and MCP adapters will map to the same stable error codes:

- `unsupported_tool`
- `invalid_input`
- `permission_required`
- `confirmation_required`
- `preview_not_found`
- `preview_expired`
- `backend_unavailable`
- `execution_failed`

Protocol adapters may format these errors differently, but they should preserve the code and a short message.

## HTTP API

The first HTTP surface:

```text
GET  /api/tools
GET  /api/tools/{name}
POST /api/tools/preview
POST /api/tools/execute
GET  /api/tools/audit
```

Preview request shape:

```json
{
  "tool_name": "browser.open_url",
  "input": {
    "url": "https://example.com"
  },
  "device_id": "local-mac",
  "caller": {
    "type": "app",
    "id": "lazytool"
  }
}
```

Execute request shape:

```json
{
  "preview_id": "preview-...",
  "confirmed": true,
  "remember_for_low_risk": false
}
```

The existing `/api/automation/preview` and `/api/automation/execute` endpoints stay available and translate legacy `automation.Intent` requests into tool calls. This protects current macOS app behavior while the new API is introduced.

## MCP Server

The first MCP server will be a lightweight stdio executable:

```text
cmd/lazytool-mcp
```

It will not duplicate tool logic. Instead, it calls the local LazyTool HTTP backend:

```text
External Agent
        -> lazytool-mcp stdio server
        -> http://127.0.0.1:<port>/api/tools/*
        -> registry / policy / executor / audit
```

Each registry `ToolDefinition` maps to one MCP tool:

- MCP tool name comes from `ToolDefinition.name`.
- MCP description comes from `ToolDefinition.description`.
- MCP input schema comes from `ToolDefinition.input_schema`.

When an MCP tool is called, the MCP server creates a preview through HTTP. If the preview requires confirmation, the MCP response returns a structured confirmation-required result instead of executing. The user confirms in LazyTool, or a later protocol extension can provide a safe confirmation round-trip.

If the LazyTool backend is unavailable, MCP returns `backend_unavailable` with a message explaining that the user should start the LazyTool app or backend service.

## Migration

Migration is incremental:

1. Introduce `internal/tools` and register the five initial tools.
2. Move existing action policies and summaries into tool definitions.
3. Route existing command adapters through tool executors.
4. Add HTTP `/api/tools/*` routes.
5. Keep `/api/automation/*` compatibility routes by translating legacy intents.
6. Add `cmd/lazytool-mcp` as an adapter over HTTP.
7. Update macOS API models only where needed to understand new preview/receipt fields.

This approach preserves existing app behavior while creating a new expansion surface.

## Testing

Required Go test coverage:

- Registry rejects duplicate or invalid tool definitions.
- Registry exports tools with stable metadata and schemas.
- Input schema validation rejects invalid inputs.
- Preview returns correct risk, permissions, summaries, confirmation requirement, and expiration.
- Execute re-checks permissions and confirmation.
- Low-risk whitelist behavior works only after successful execution.
- Medium and high risk tools cannot be auto-executed through whitelist.
- Legacy automation preview/execute routes still behave as before.
- HTTP `/api/tools/*` handles success and expected errors.
- MCP server lists tools from the backend and maps tool calls through HTTP.

Swift tests should continue to pass. The first milestone avoids large Swift UI changes.

## Acceptance Criteria

The milestone is complete when:

1. LazyTool can list the five initial tools through HTTP.
2. HTTP callers can preview and execute the initial tools.
3. Low-risk tools can be remembered by exact whitelist key.
4. Medium-risk tools require confirmation every time.
5. Every execution produces a receipt and audit entry.
6. The MCP server exposes the same five tools and routes calls through LazyTool HTTP.
7. Existing automation API tests still pass.

## Risks

The main risk is splitting execution logic between HTTP and MCP. The design avoids that by making MCP a protocol adapter over the same backend APIs.

The second risk is overly broad whitelist behavior. The design uses tool-specific fingerprints and low-risk-only whitelist behavior to keep approvals narrow.

The third risk is expanding the first milestone too far. The first milestone intentionally excludes arbitrary shell, remote devices, declarative packs, and complex UI management.
