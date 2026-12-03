// Modifications copyright (c) 2026 Bojan van der Heide
package main

import (
	"context"
	"encoding/json"
	"strconv"
	"strings"

	"github.com/Bojanni050/cortexiq/internal/bootstrap"
	"github.com/Bojanni050/cortexiq/internal/brain"
	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
)

func registerMCPReasoningTools(mcpServer *server.MCPServer, bc *bootstrap.Context) {
	mcpServer.AddTool(mcp.NewTool("list_contradictions",
		mcp.WithDescription(render("list_contradictions_description")),
		mcp.WithString("namespaces", mcp.Description(render("namespaces_param"))),
		mcp.WithNumber("limit", mcp.Description(render("pagination_limit")), mcp.DefaultNumber(100)),
		mcp.WithNumber("offset", mcp.Description(render("pagination_offset")), mcp.DefaultNumber(0)),
	), func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		nsRaw := request.GetString("namespaces", "/")
		var namespaces []string
		for _, ns := range strings.Split(nsRaw, ",") {
			if ns = strings.TrimSpace(ns); ns != "" {
				namespaces = append(namespaces, ns)
			}
		}

		page := brain.Pagination{
			Limit:  request.GetInt("limit", 100),
			Offset: request.GetInt("offset", 0),
		}

		contradictions, err := bc.Brain.ListContradictions(ctx, namespaces, "", page)
		if err != nil {
			return nil, err
		}
		b, _ := json.Marshal(contradictions)
		return &mcp.CallToolResult{Content: []mcp.Content{mcp.TextContent{Type: "text", Text: string(b)}}}, nil
	})

	mcpServer.AddTool(mcp.NewTool("resolve_contradiction",
		mcp.WithDescription(render("resolve_contradiction_description")),
		mcp.WithNumber("id", mcp.Description(render("resolve_contradiction_id")), mcp.Required()),
		mcp.WithString("resolution", mcp.Description(render("resolve_contradiction_resolution"))),
	), func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		id := request.GetInt("id", 0)
		resolution := request.GetString("resolution", "resolved")

		if err := bc.Brain.ResolveContradiction(ctx, int64(id), resolution); err != nil {
			return nil, err
		}
		return &mcp.CallToolResult{Content: []mcp.Content{mcp.TextContent{Type: "text", Text: `{"ok": true}`}}}, nil
	})

	mcpServer.AddTool(mcp.NewTool("list_causal_links",
		mcp.WithDescription(render("list_causal_links_description")),
		mcp.WithString("namespaces", mcp.Description(render("namespaces_param"))),
		mcp.WithNumber("limit", mcp.Description(render("pagination_limit")), mcp.DefaultNumber(100)),
		mcp.WithNumber("offset", mcp.Description(render("pagination_offset")), mcp.DefaultNumber(0)),
	), func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		nsRaw := request.GetString("namespaces", "/")
		var namespaces []string
		for _, ns := range strings.Split(nsRaw, ",") {
			if ns = strings.TrimSpace(ns); ns != "" {
				namespaces = append(namespaces, ns)
			}
		}

		page := brain.Pagination{
			Limit:  request.GetInt("limit", 100),
			Offset: request.GetInt("offset", 0),
		}

		links, err := bc.Brain.ListCausalLinks(ctx, namespaces, page)
		if err != nil {
			return nil, err
		}
		b, _ := json.Marshal(links)
		return &mcp.CallToolResult{Content: []mcp.Content{mcp.TextContent{Type: "text", Text: string(b)}}}, nil
	})

	mcpServer.AddTool(mcp.NewTool("create_causal_link",
		mcp.WithDescription(render("create_causal_link_description")),
		mcp.WithNumber("cause_id", mcp.Description(render("create_causal_link_cause_id")), mcp.Required()),
		mcp.WithNumber("effect_id", mcp.Description(render("create_causal_link_effect_id")), mcp.Required()),
		mcp.WithNumber("confidence", mcp.Description(render("create_causal_link_confidence")), mcp.DefaultNumber(0.8)),
		mcp.WithString("namespace", mcp.Description(render("namespace_param"))),
	), func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		causeID := request.GetInt("cause_id", 0)
		effectID := request.GetInt("effect_id", 0)
		confidence := float32(request.GetFloat("confidence", 0.8))
		namespace, err := requiredNamespace(request.GetString("namespace", ""))
		if err != nil {
			return nil, err
		}

		nsID, err := bc.Brain.NamespaceIDByPath(ctx, namespace)
		if err != nil {
			return nil, err
		}

		link, err := bc.Brain.CreateCausalLink(ctx, nsID, int64(causeID), int64(effectID), confidence)
		if err != nil {
			return nil, err
		}
		b, _ := json.Marshal(link)
		return &mcp.CallToolResult{Content: []mcp.Content{mcp.TextContent{Type: "text", Text: string(b)}}}, nil
	})

	mcpServer.AddTool(mcp.NewTool("trace_causal_chain",
		mcp.WithDescription(render("trace_causal_chain_description")),
		mcp.WithNumber("fact_id", mcp.Description(render("trace_causal_chain_fact_id")), mcp.Required()),
		mcp.WithString("direction", mcp.Description(render("trace_causal_chain_direction")), mcp.DefaultString("forward")),
		mcp.WithNumber("max_depth", mcp.Description(render("trace_causal_chain_max_depth")), mcp.DefaultNumber(10)),
	), func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		factID := request.GetInt("fact_id", 0)
		direction := request.GetString("direction", "forward")
		maxDepth := request.GetInt("max_depth", 10)

		chain, err := bc.Brain.TraceCausalChain(ctx, int64(factID), direction, maxDepth)
		if err != nil {
			return nil, err
		}
		b, _ := json.Marshal(chain)
		return &mcp.CallToolResult{Content: []mcp.Content{mcp.TextContent{Type: "text", Text: string(b)}}}, nil
	})

	mcpServer.AddTool(mcp.NewTool("list_hypotheses",
		mcp.WithDescription(render("list_hypotheses_description")),
		mcp.WithString("namespaces", mcp.Description(render("namespaces_param"))),
		mcp.WithString("status", mcp.Description(render("list_hypotheses_status"))),
		mcp.WithNumber("limit", mcp.Description(render("pagination_limit")), mcp.DefaultNumber(100)),
		mcp.WithNumber("offset", mcp.Description(render("pagination_offset")), mcp.DefaultNumber(0)),
	), func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		nsRaw := request.GetString("namespaces", "/")
		var namespaces []string
		for _, ns := range strings.Split(nsRaw, ",") {
			if ns = strings.TrimSpace(ns); ns != "" {
				namespaces = append(namespaces, ns)
			}
		}

		page := brain.Pagination{
			Limit:  request.GetInt("limit", 100),
			Offset: request.GetInt("offset", 0),
		}
		status := request.GetString("status", "")

		hypotheses, err := bc.Brain.ListHypotheses(ctx, namespaces, status, page)
		if err != nil {
			return nil, err
		}
		b, _ := json.Marshal(hypotheses)
		return &mcp.CallToolResult{Content: []mcp.Content{mcp.TextContent{Type: "text", Text: string(b)}}}, nil
	})

	mcpServer.AddTool(mcp.NewTool("create_hypothesis",
		mcp.WithDescription(render("create_hypothesis_description")),
		mcp.WithString("content", mcp.Description(render("create_hypothesis_content")), mcp.Required()),
		mcp.WithString("verification_plan", mcp.Description(render("create_hypothesis_verification_plan")), mcp.Required()),
		mcp.WithNumber("confidence", mcp.Description(render("create_hypothesis_confidence")), mcp.DefaultNumber(0.5)),
		mcp.WithString("namespace", mcp.Description(render("namespace_param"))),
		mcp.WithString("source_fact_ids", mcp.Description(render("create_hypothesis_source_fact_ids"))),
	), func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		content := request.GetString("content", "")
		verificationPlan := request.GetString("verification_plan", "")
		confidence := float32(request.GetFloat("confidence", 0.5))
		namespace, err := requiredNamespace(request.GetString("namespace", ""))
		if err != nil {
			return nil, err
		}

		var sourceFactIDs []int64
		if raw := request.GetString("source_fact_ids", ""); raw != "" {
			for _, s := range strings.Split(raw, ",") {
				if id, err := strconv.ParseInt(strings.TrimSpace(s), 10, 64); err == nil {
					sourceFactIDs = append(sourceFactIDs, id)
				}
			}
		}

		nsID, err := bc.Brain.NamespaceIDByPath(ctx, namespace)
		if err != nil {
			return nil, err
		}

		h, err := bc.Brain.CreateHypothesis(ctx, nsID, content, verificationPlan, confidence, sourceFactIDs)
		if err != nil {
			return nil, err
		}
		// The counter is part of the answer: a belief handed back without the
		// case against it invites the caller to stop reading at "proposed".
		out := map[string]any{"hypothesis": h}
		if counter, err := bc.Brain.CounterHypothesisFor(ctx, h.ID); err == nil && counter != nil {
			out["counter_hypothesis"] = counter
		}
		b, _ := json.Marshal(out)
		return &mcp.CallToolResult{Content: []mcp.Content{mcp.TextContent{Type: "text", Text: string(b)}}}, nil
	})

	mcpServer.AddTool(mcp.NewTool("confirm_hypothesis",
		mcp.WithDescription(render("confirm_hypothesis_description")),
		mcp.WithNumber("id", mcp.Description(render("confirm_hypothesis_id")), mcp.Required()),
	), func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		id := request.GetInt("id", 0)

		h, f, err := bc.Brain.ConfirmHypothesis(ctx, int64(id))
		if err != nil {
			return nil, err
		}
		result := map[string]any{
			"hypothesis": h,
			"fact":       f,
		}
		b, _ := json.Marshal(result)
		return &mcp.CallToolResult{Content: []mcp.Content{mcp.TextContent{Type: "text", Text: string(b)}}}, nil
	})

	mcpServer.AddTool(mcp.NewTool("reject_hypothesis",
		mcp.WithDescription(render("reject_hypothesis_description")),
		mcp.WithNumber("id", mcp.Description(render("reject_hypothesis_id")), mcp.Required()),
		mcp.WithString("reason", mcp.Description(render("reject_hypothesis_reason"))),
	), func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		id := request.GetInt("id", 0)
		reason := request.GetString("reason", "")

		h, err := bc.Brain.RejectHypothesis(ctx, int64(id), reason)
		if err != nil {
			return nil, err
		}
		b, _ := json.Marshal(h)
		return &mcp.CallToolResult{Content: []mcp.Content{mcp.TextContent{Type: "text", Text: string(b)}}}, nil
	})

	mcpServer.AddTool(mcp.NewTool("list_hypothesis_events",
		mcp.WithDescription(render("list_hypothesis_events_description")),
		mcp.WithString("namespaces", mcp.Description(render("namespaces_param"))),
		mcp.WithNumber("hypothesis_id", mcp.Description(render("list_hypothesis_events_id"))),
		mcp.WithNumber("limit", mcp.Description(render("pagination_limit")), mcp.DefaultNumber(100)),
		mcp.WithNumber("offset", mcp.Description(render("pagination_offset")), mcp.DefaultNumber(0)),
	), func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		nsRaw := request.GetString("namespaces", "/")
		var namespaces []string
		for _, ns := range strings.Split(nsRaw, ",") {
			if ns = strings.TrimSpace(ns); ns != "" {
				namespaces = append(namespaces, ns)
			}
		}

		page := brain.Pagination{
			Limit:  request.GetInt("limit", 100),
			Offset: request.GetInt("offset", 0),
		}

		events, err := bc.Brain.ListHypothesisEvents(ctx, namespaces, int64(request.GetInt("hypothesis_id", 0)), page)
		if err != nil {
			return nil, err
		}
		b, _ := json.Marshal(events)
		return &mcp.CallToolResult{Content: []mcp.Content{mcp.TextContent{Type: "text", Text: string(b)}}}, nil
	})

	mcpServer.AddTool(mcp.NewTool("list_goal_events",
		mcp.WithDescription(render("list_goal_events_description")),
		mcp.WithString("namespaces", mcp.Description(render("namespaces_param"))),
		mcp.WithNumber("goal_id", mcp.Description(render("list_goal_events_id"))),
		mcp.WithNumber("limit", mcp.Description(render("pagination_limit")), mcp.DefaultNumber(100)),
		mcp.WithNumber("offset", mcp.Description(render("pagination_offset")), mcp.DefaultNumber(0)),
	), func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		nsRaw := request.GetString("namespaces", "/")
		var namespaces []string
		for _, ns := range strings.Split(nsRaw, ",") {
			if ns = strings.TrimSpace(ns); ns != "" {
				namespaces = append(namespaces, ns)
			}
		}

		page := brain.Pagination{
			Limit:  request.GetInt("limit", 100),
			Offset: request.GetInt("offset", 0),
		}

		events, err := bc.Brain.ListGoalEvents(ctx, namespaces, int64(request.GetInt("goal_id", 0)), page)
		if err != nil {
			return nil, err
		}
		b, _ := json.Marshal(events)
		return &mcp.CallToolResult{Content: []mcp.Content{mcp.TextContent{Type: "text", Text: string(b)}}}, nil
	})

	mcpServer.AddTool(mcp.NewTool("list_goals",
		mcp.WithDescription(render("list_goals_description")),
		mcp.WithString("namespaces", mcp.Description(render("namespaces_param"))),
		mcp.WithString("status", mcp.Description(render("list_goals_status"))),
		mcp.WithNumber("parent_id", mcp.Description(render("list_goals_parent_id"))),
		mcp.WithNumber("limit", mcp.Description(render("pagination_limit")), mcp.DefaultNumber(100)),
		mcp.WithNumber("offset", mcp.Description(render("pagination_offset")), mcp.DefaultNumber(0)),
	), func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		nsRaw := request.GetString("namespaces", "/")
		var namespaces []string
		for _, ns := range strings.Split(nsRaw, ",") {
			if ns = strings.TrimSpace(ns); ns != "" {
				namespaces = append(namespaces, ns)
			}
		}

		page := brain.Pagination{
			Limit:  request.GetInt("limit", 100),
			Offset: request.GetInt("offset", 0),
		}
		status := request.GetString("status", "")

		var parentID *int64
		if pid := request.GetInt("parent_id", 0); pid != 0 {
			pid64 := int64(pid)
			parentID = &pid64
		}

		goals, err := bc.Brain.ListGoals(ctx, namespaces, status, parentID, page)
		if err != nil {
			return nil, err
		}
		b, _ := json.Marshal(goals)
		return &mcp.CallToolResult{Content: []mcp.Content{mcp.TextContent{Type: "text", Text: string(b)}}}, nil
	})

	mcpServer.AddTool(mcp.NewTool("create_goal",
		mcp.WithDescription(render("create_goal_description")),
		mcp.WithString("content", mcp.Description(render("create_goal_content")), mcp.Required()),
		mcp.WithNumber("parent_id", mcp.Description(render("create_goal_parent_id"))),
		mcp.WithNumber("priority", mcp.Description(render("create_goal_priority")), mcp.DefaultNumber(0)),
		mcp.WithString("namespace", mcp.Description(render("namespace_param"))),
	), func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		content := request.GetString("content", "")
		priority := request.GetInt("priority", 0)
		namespace, err := requiredNamespace(request.GetString("namespace", ""))
		if err != nil {
			return nil, err
		}

		var parentID *int64
		if pid := request.GetInt("parent_id", 0); pid != 0 {
			pid64 := int64(pid)
			parentID = &pid64
		}

		nsID, err := bc.Brain.NamespaceIDByPath(ctx, namespace)
		if err != nil {
			return nil, err
		}

		g, err := bc.Brain.CreateGoal(ctx, nsID, content, parentID, priority)
		if err != nil {
			return nil, err
		}
		b, _ := json.Marshal(g)
		return &mcp.CallToolResult{Content: []mcp.Content{mcp.TextContent{Type: "text", Text: string(b)}}}, nil
	})

	mcpServer.AddTool(mcp.NewTool("complete_goal",
		mcp.WithDescription(render("complete_goal_description")),
		mcp.WithNumber("id", mcp.Description(render("complete_goal_id")), mcp.Required()),
		mcp.WithString("notes", mcp.Description(render("complete_goal_notes"))),
	), func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		id := request.GetInt("id", 0)
		notes := request.GetString("notes", "")

		g, err := bc.Brain.CompleteGoal(ctx, int64(id), notes)
		if err != nil {
			return nil, err
		}
		b, _ := json.Marshal(g)
		return &mcp.CallToolResult{Content: []mcp.Content{mcp.TextContent{Type: "text", Text: string(b)}}}, nil
	})

	mcpServer.AddTool(mcp.NewTool("abandon_goal",
		mcp.WithDescription(render("abandon_goal_description")),
		mcp.WithNumber("id", mcp.Description(render("abandon_goal_id")), mcp.Required()),
		mcp.WithString("notes", mcp.Description(render("abandon_goal_notes"))),
	), func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		id := request.GetInt("id", 0)
		notes := request.GetString("notes", "")

		g, err := bc.Brain.AbandonGoal(ctx, int64(id), notes)
		if err != nil {
			return nil, err
		}
		b, _ := json.Marshal(g)
		return &mcp.CallToolResult{Content: []mcp.Content{mcp.TextContent{Type: "text", Text: string(b)}}}, nil
	})

	mcpServer.AddTool(mcp.NewTool("list_failures",
		mcp.WithDescription(render("list_failures_description")),
		mcp.WithString("namespaces", mcp.Description(render("namespaces_param"))),
		mcp.WithNumber("goal_id", mcp.Description(render("list_failures_goal_id"))),
		mcp.WithNumber("limit", mcp.Description(render("pagination_limit")), mcp.DefaultNumber(100)),
		mcp.WithNumber("offset", mcp.Description(render("pagination_offset")), mcp.DefaultNumber(0)),
	), func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		nsRaw := request.GetString("namespaces", "/")
		var namespaces []string
		for _, ns := range strings.Split(nsRaw, ",") {
			if ns = strings.TrimSpace(ns); ns != "" {
				namespaces = append(namespaces, ns)
			}
		}

		page := brain.Pagination{
			Limit:  request.GetInt("limit", 100),
			Offset: request.GetInt("offset", 0),
		}

		var goalID *int64
		if gid := request.GetInt("goal_id", 0); gid != 0 {
			gid64 := int64(gid)
			goalID = &gid64
		}

		failures, err := bc.Brain.ListFailures(ctx, namespaces, goalID, page)
		if err != nil {
			return nil, err
		}
		b, _ := json.Marshal(failures)
		return &mcp.CallToolResult{Content: []mcp.Content{mcp.TextContent{Type: "text", Text: string(b)}}}, nil
	})

	mcpServer.AddTool(mcp.NewTool("create_failure",
		mcp.WithDescription(render("create_failure_description")),
		mcp.WithString("content", mcp.Description(render("create_failure_content")), mcp.Required()),
		mcp.WithString("reason", mcp.Description(render("create_failure_reason")), mcp.Required()),
		mcp.WithString("lesson", mcp.Description(render("create_failure_lesson")), mcp.Required()),
		mcp.WithNumber("goal_id", mcp.Description(render("create_failure_goal_id"))),
		mcp.WithString("namespace", mcp.Description(render("namespace_param"))),
	), func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		content := request.GetString("content", "")
		reason := request.GetString("reason", "")
		lesson := request.GetString("lesson", "")
		namespace, err := requiredNamespace(request.GetString("namespace", ""))
		if err != nil {
			return nil, err
		}

		var goalID *int64
		if gid := request.GetInt("goal_id", 0); gid != 0 {
			gid64 := int64(gid)
			goalID = &gid64
		}

		nsID, err := bc.Brain.NamespaceIDByPath(ctx, namespace)
		if err != nil {
			return nil, err
		}

		f, err := bc.Brain.CreateFailure(ctx, nsID, content, reason, lesson, goalID)
		if err != nil {
			return nil, err
		}
		b, _ := json.Marshal(f)
		return &mcp.CallToolResult{Content: []mcp.Content{mcp.TextContent{Type: "text", Text: string(b)}}}, nil
	})

	mcpServer.AddTool(mcp.NewTool("delete_failure",
		mcp.WithDescription(render("delete_failure_description")),
		mcp.WithNumber("id", mcp.Description(render("delete_failure_id")), mcp.Required()),
	), func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		id := request.GetInt("id", 0)

		if err := bc.Brain.DeleteFailure(ctx, int64(id)); err != nil {
			return nil, err
		}
		return &mcp.CallToolResult{Content: []mcp.Content{mcp.TextContent{Type: "text", Text: `{"ok": true}`}}}, nil
	})
}
