package api

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/ruzenie/lazy-tool/internal/agentruntime/pipeline"
	"github.com/ruzenie/lazy-tool/internal/workflow"
)

func (s *Server) BuildWorkflowDraft(ctx context.Context, turn pipeline.Turn) (map[string]any, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	query := strings.TrimSpace(turn.Route.Query)
	if query == "" {
		query = strings.TrimSpace(turn.Request.Message)
	}
	if query == "" {
		return nil, errString("workflow request is empty")
	}
	now := time.Now().UTC()
	wf := workflow.Normalize(workflow.Workflow{
		ID:          fmt.Sprintf("workflow-draft-%d", now.UnixNano()),
		Name:        workflowDraftName(query),
		Description: query,
		Status:      workflow.StatusDraft,
		Source:      workflow.SourceAgentDraft,
		Nodes:       workflowDraftNodes(query),
		Edges:       workflowDraftEdges(query),
		CreatedAt:   now,
		UpdatedAt:   now,
	})
	if err := wf.Validate(); err != nil {
		return nil, err
	}
	return workflowDraftPayload(wf), nil
}

func workflowDraftNodes(query string) []workflow.Node {
	nodes := []workflow.Node{
		{
			ID:       "node-trigger",
			Type:     workflow.NodeTriggerManual,
			Title:    "手动开始",
			Summary:  "由用户在 LazyTool 中手动启动或预览",
			Position: workflow.Position{X: 120, Y: 180},
			Config:   map[string]any{},
		},
		{
			ID:       "node-agent",
			Type:     workflow.NodeAgentStep,
			Title:    "理解并拆解任务",
			Summary:  query,
			Position: workflow.Position{X: 360, Y: 180},
			Config: map[string]any{
				"role": "LazyTool Agent",
				"goal": query,
			},
		},
		{
			ID:       "node-confirm",
			Type:     workflow.NodeHumanConfirm,
			Title:    "人工确认",
			Summary:  "执行外部动作前确认风险和目标",
			Position: workflow.Position{X: 600, Y: 180},
			Config: map[string]any{
				"message": "确认后再预览可执行动作",
			},
		},
	}
	if strings.Contains(query, "打开") {
		nodes = append(nodes, workflow.Node{
			ID:       "node-action",
			Type:     workflow.NodeAutomationAction,
			Title:    "外部动作",
			Summary:  "需要补齐目标后生成预览",
			Position: workflow.Position{X: 840, Y: 180},
			Config: map[string]any{
				"capability": "macos.open_app",
			},
		})
	}
	return nodes
}

func workflowDraftEdges(query string) []workflow.Edge {
	edges := []workflow.Edge{
		{ID: "edge-trigger-agent", SourceNodeID: "node-trigger", TargetNodeID: "node-agent"},
		{ID: "edge-agent-confirm", SourceNodeID: "node-agent", TargetNodeID: "node-confirm"},
	}
	if strings.Contains(query, "打开") {
		edges = append(edges, workflow.Edge{ID: "edge-confirm-action", SourceNodeID: "node-confirm", TargetNodeID: "node-action"})
	}
	return edges
}

func workflowDraftName(query string) string {
	runes := []rune(strings.TrimSpace(query))
	if len(runes) == 0 {
		return "新工作流"
	}
	if len(runes) > 28 {
		runes = runes[:28]
	}
	return string(runes)
}

func workflowDraftPayload(wf workflow.Workflow) map[string]any {
	nodes := make([]map[string]any, 0, len(wf.Nodes))
	for _, node := range wf.Nodes {
		nodes = append(nodes, map[string]any{
			"id":       node.ID,
			"type":     string(node.Type),
			"title":    node.Title,
			"summary":  node.Summary,
			"position": map[string]any{"x": node.Position.X, "y": node.Position.Y},
			"status":   string(node.Status),
			"config":   node.Config,
		})
	}
	edges := make([]map[string]any, 0, len(wf.Edges))
	for _, edge := range wf.Edges {
		item := map[string]any{
			"id":             edge.ID,
			"source_node_id": edge.SourceNodeID,
			"target_node_id": edge.TargetNodeID,
		}
		if edge.Label != "" {
			item["label"] = edge.Label
		}
		edges = append(edges, item)
	}
	return map[string]any{
		"id":          wf.ID,
		"name":        wf.Name,
		"description": wf.Description,
		"status":      string(wf.Status),
		"source":      string(wf.Source),
		"nodes":       nodes,
		"edges":       edges,
		"created_at":  wf.CreatedAt.Format(time.RFC3339),
		"updated_at":  wf.UpdatedAt.Format(time.RFC3339),
	}
}
