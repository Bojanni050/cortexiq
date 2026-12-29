// Modifications copyright (c) 2026 Bojan van der Heide
package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/Bojanni050/cortexiq/internal/bootstrap"
	"github.com/Bojanni050/cortexiq/internal/brain"
	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
)

func registerMCPMemoryTools(mcpServer *server.MCPServer, bc *bootstrap.Context) {
	mcpServer.AddTool(mcp.NewTool("init",
		mcp.WithDescription(render("init_description")),
	), func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		scaffold := []struct {
			slug        string
			name        string
			description string
		}{
			{"/self", "Self", "Agent's self-knowledge: capabilities, limits, preferences, and behavioral patterns."},
			{"/self/capabilities", "Capabilities", "What the agent can do well. Strengths and proven competencies."},
			{"/self/limits", "Limits", "What the agent struggles with or cannot do. Known failure modes."},
			{"/self/preferences", "Preferences", "How the agent works best. Behavioral patterns and standing instructions."},
		}

		var created []string
		for _, ns := range scaffold {
			_, err := bc.Brain.CreateNamespace(ctx, ns.slug, ns.name, ns.description)
			if err != nil {
				return nil, fmt.Errorf("init: create namespace %s: %w", ns.slug, err)
			}
			created = append(created, ns.slug)
		}

		result := map[string]any{"ok": true, "namespaces_created": created}
		b, _ := json.Marshal(result)
		return &mcp.CallToolResult{Content: []mcp.Content{mcp.TextContent{Type: "text", Text: string(b)}}}, nil
	})

	mcpServer.AddTool(mcp.NewTool("remember",
		mcp.WithDescription(render("remember_description")),
		mcp.WithString("content", mcp.Description(render("remember_content")), mcp.Required()),
		mcp.WithString("namespace", mcp.Description(render("remember_namespace"))),
		mcp.WithString("occurred_at", mcp.Description(render("occurred_at_param"))),
		mcp.WithNumber("importance", mcp.Description(render("remember_importance")), mcp.DefaultNumber(0.5)),
		mcp.WithString("tags", mcp.Description(render("remember_tags"))),
		mcp.WithString("external_key", mcp.Description(render("remember_external_key"))),
		mcp.WithString("external_refs", mcp.Description(render("remember_external_refs"))),
		mcp.WithBoolean("supersedes", mcp.Description(render("remember_supersedes"))),
		mcp.WithNumber("complete_goal", mcp.Description(render("remember_complete_goal"))),
		mcp.WithBoolean("async", mcp.Description(render("remember_async"))),
	), func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		content := request.GetString("content", "")
		namespace, err := requiredNamespace(request.GetString("namespace", ""))
		if err != nil {
			return nil, err
		}
		importance := float32(request.GetFloat("importance", float64(brain.DefaultImportance)))
		occurredAt, err := parseAsOf(request.GetString("occurred_at", ""))
		if err != nil {
			return nil, fmt.Errorf("invalid occurred_at: %w", err)
		}

		tags, err := brain.NormalizeTags(splitList(request.GetString("tags", "")))
		if err != nil {
			return nil, err
		}
		completeGoal := optionalID(request.GetInt("complete_goal", 0))

		// A connector that must never fail a reply hands the write over here: the
		// gates still run now, but the embedding and the insert are a job that
		// survives this process. The client polls get_job for the outcome.
		if request.GetBool("async", false) {
			payload, _, err := bc.Brain.AdmitWrite(ctx, namespace, content, importance, tags)
			if errors.Is(err, brain.ErrSocialCloser) || errors.Is(err, brain.ErrWriteFiltered) {
				return skippedResult(err)
			}
			if err != nil {
				return nil, err
			}
			payload.OccurredAt = occurredAt
			payload.ExternalKey = request.GetString("external_key", "")
			payload.ExternalRefs = splitList(request.GetString("external_refs", ""))
			payload.Supersedes = request.GetBool("supersedes", false)
			payload.CompleteGoal = completeGoal
			jobID, err := bc.Brain.EnqueueWrite(ctx, payload)
			if err != nil {
				return nil, err
			}
			b, _ := json.Marshal(map[string]any{
				"job_id":    jobID,
				"state":     brain.WriteJobQueued,
				"namespace": namespace,
				"message":   "Write accepted; poll get_job for the outcome",
			})
			return &mcp.CallToolResult{Content: []mcp.Content{mcp.TextContent{Type: "text", Text: string(b)}}}, nil
		}

		out, err := bc.Brain.RememberWithOutcome(ctx, namespace, content, brain.RememberOptions{
			OccurredAt:   occurredAt,
			Importance:   importance,
			Tags:         tags,
			ExternalKey:  request.GetString("external_key", ""),
			ExternalRefs: splitList(request.GetString("external_refs", "")),
			Supersedes:   request.GetBool("supersedes", false),
			CompleteGoal: completeGoal,
		})
		id, decision := out.ID, out.Decision
		if errors.Is(err, brain.ErrSocialCloser) {
			return skippedResult(err)
		}
		if errors.Is(err, brain.ErrWriteFiltered) {
			b, _ := json.Marshal(map[string]any{
				"skipped":       true,
				"reason":        err.Error(),
				"secret_labels": decision.SecretLabels,
				"noise_score":   decision.NoiseScore,
			})
			return &mcp.CallToolResult{Content: []mcp.Content{mcp.TextContent{Type: "text", Text: string(b)}}}, nil
		}
		if err != nil {
			return nil, err
		}
		stored := tags
		if stored == nil {
			stored = []string{}
		}
		result := map[string]any{"id": id, "tags": stored, "message": "Memory remembered successfully"}
		if completeGoal != nil {
			result["goal_completed"] = *completeGoal
		}
		if out.SupersededID != 0 {
			result["superseded"] = out.SupersededID
			result["facts_ended"] = out.FactsEnded
		}
		if out.Unchanged {
			result["unchanged"] = true
			result["message"] = "Memory already up to date"
		}
		if len(tags) == 0 && !out.Unchanged {
			// The memory is stored; what is missing is the tag. Say so on the turn
			// where the writer can still act on it, and hand over the vocabulary
			// this namespace already uses so the next write reuses it.
			result["untagged"] = true
			result["hint"] = untaggedHint(ctx, bc.Brain, namespace)
		}
		if decision.Action == "warn" {
			result["warning"] = "stored with warnings"
			result["reasons"] = decision.Reasons
			result["secret_labels"] = decision.SecretLabels
			result["noise_score"] = decision.NoiseScore
		}
		b, _ := json.Marshal(result)
		return &mcp.CallToolResult{Content: []mcp.Content{mcp.TextContent{Type: "text", Text: string(b)}}}, nil
	})

	mcpServer.AddTool(mcp.NewTool("invalidate",
		mcp.WithDescription(render("invalidate_description")),
		mcp.WithString("namespace", mcp.Description(render("remember_namespace")), mcp.Required()),
		mcp.WithString("external_key", mcp.Description(render("invalidate_external_key")), mcp.Required()),
		mcp.WithString("reason", mcp.Description(render("invalidate_reason"))),
	), func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		namespace, err := requiredNamespace(request.GetString("namespace", ""))
		if err != nil {
			return nil, err
		}
		out, err := bc.Brain.InvalidateKeyed(ctx, namespace,
			request.GetString("external_key", ""),
			request.GetString("reason", ""),
			"mcp",
		)
		if err != nil {
			return nil, err
		}
		result := map[string]any{
			"id":                  out.ID,
			"already_invalidated": out.AlreadyInvalidated,
			"facts_ended":         out.FactsEnded,
			"message": map[bool]string{
				true:  "Already invalidated",
				false: "Memory invalidated",
			}[out.AlreadyInvalidated],
		}
		if out.Content != "" {
			result["content"] = out.Content
		}
		if out.Retraction != nil {
			result["retraction"] = out.Retraction
		}
		b, _ := json.Marshal(result)
		return &mcp.CallToolResult{Content: []mcp.Content{mcp.TextContent{Type: "text", Text: string(b)}}}, nil
	})

	mcpServer.AddTool(mcp.NewTool("recall",
		mcp.WithDescription(render("recall_description")),
		mcp.WithString("query", mcp.Description(render("recall_query")), mcp.Required()),
		mcp.WithString("namespaces", mcp.Description(render("recall_namespaces"))),
		mcp.WithNumber("limit", mcp.Description(render("limit_param")), mcp.DefaultNumber(10)),
		mcp.WithString("as_of", mcp.Description(render("as_of_param"))),
		mcp.WithString("known_from", mcp.Description(render("known_from_param"))),
		mcp.WithString("known_to", mcp.Description(render("known_to_param"))),
		mcp.WithString("from", mcp.Description(render("from_param"))),
		mcp.WithString("to", mcp.Description(render("to_param"))),
		mcp.WithString("types", mcp.Description(render("recall_types"))),
		mcp.WithString("tags", mcp.Description(render("recall_tags"))),
		mcp.WithString("tags_any", mcp.Description(render("recall_tags_any"))),
		mcp.WithNumber("mmr", mcp.Description(render("recall_mmr"))),
		mcp.WithString("depth", mcp.Description(render("recall_depth"))),
		mcp.WithString("match", mcp.Description(render("recall_match"))),
	), func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		query := request.GetString("query", "")
		depth, err := parseRecallDepth(request.GetString("depth", ""))
		if err != nil {
			return nil, err
		}
		match, err := parseRecallMatch(request.GetString("match", ""))
		if err != nil {
			return nil, err
		}
		if match == recallMatchExact && depth == recallDepthDeep {
			// Deep recall tells the caller to rephrase and search again; an exact
			// lookup has nothing to rephrase and already returns every occurrence.
			return nil, fmt.Errorf("match=exact cannot be combined with depth=deep")
		}
		asOf, err := parseAsOf(request.GetString("as_of", ""))
		if err != nil {
			return nil, err
		}
		from, err := parseAsOf(request.GetString("from", ""))
		if err != nil {
			return nil, fmt.Errorf("invalid from: %w", err)
		}
		to, err := parseAsOf(request.GetString("to", ""))
		if err != nil {
			return nil, fmt.Errorf("invalid to: %w", err)
		}
		knownFrom, err := parseAsOf(request.GetString("known_from", ""))
		if err != nil {
			return nil, fmt.Errorf("invalid known_from: %w", err)
		}
		knownTo, err := parseAsOf(request.GetString("known_to", ""))
		if err != nil {
			return nil, fmt.Errorf("invalid known_to: %w", err)
		}
		var types []string
		for _, t := range splitList(request.GetString("types", "")) {
			// An unknown type would otherwise match neither store and return an
			// empty list that looks like "nothing remembered".
			if t != "fact" && t != "episode" && t != "failure" && t != "goal" {
				return nil, fmt.Errorf("unknown type %q: use fact, episode, failure or goal", t)
			}
			types = append(types, t)
		}
		nsRaw := request.GetString("namespaces", "/")
		limit := request.GetInt("limit", 10)
		if depth == recallDepthDeep {
			limit = deepRecallLimit(limit)
		}

		var namespaces []string
		for _, ns := range strings.Split(nsRaw, ",") {
			if ns = strings.TrimSpace(ns); ns != "" {
				namespaces = append(namespaces, ns)
			}
		}

		var mmr *float64
		if request.GetFloat("mmr", -1) >= 0 {
			v := request.GetFloat("mmr", 0)
			mmr = &v
		}

		results, err := bc.Brain.RecallWith(ctx, namespaces, query, limit, brain.RecallOptions{AsOf: asOf, From: from, To: to, KnownFrom: knownFrom, KnownTo: knownTo, Types: types, Tags: splitList(request.GetString("tags", "")), TagsAny: splitList(request.GetString("tags_any", "")), MMR: mmr, Exact: match == recallMatchExact})
		if err != nil {
			return nil, err
		}
		b, _ := json.Marshal(results)
		content := memoryContent(b)
		if depth == recallDepthDeep {
			content = append(content, mcp.TextContent{Type: "text", Text: strings.TrimSpace(render("recall_deep_followup"))})
		}
		return &mcp.CallToolResult{Content: content}, nil
	})

	mcpServer.AddTool(mcp.NewTool("zoom",
		mcp.WithDescription(render("zoom_description")),
		mcp.WithNumber("episode_id", mcp.Description(render("zoom_episode_id"))),
		mcp.WithNumber("fact_id", mcp.Description(render("zoom_fact_id"))),
		mcp.WithString("namespaces", mcp.Description(render("recall_namespaces"))),
		mcp.WithNumber("window", mcp.Description(render("zoom_window")), mcp.DefaultNumber(brain.DefaultZoomWindow)),
	), func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		episodeID, factID := request.GetInt("episode_id", 0), request.GetInt("fact_id", 0)
		if (episodeID > 0) == (factID > 0) {
			// Fact ids and episode ids are separate sequences that overlap, so a
			// bare "id" would be ambiguous. Exactly one of the two says which.
			return nil, fmt.Errorf("give exactly one of episode_id or fact_id, copied from a recall hit")
		}
		var namespaces []string
		for _, ns := range strings.Split(request.GetString("namespaces", "/"), ",") {
			if ns = strings.TrimSpace(ns); ns != "" {
				namespaces = append(namespaces, ns)
			}
		}
		var (
			res *brain.ZoomResult
			err error
		)
		if episodeID > 0 {
			res, err = bc.Brain.ZoomEpisode(ctx, namespaces, int64(episodeID), request.GetInt("window", brain.DefaultZoomWindow))
		} else {
			res, err = bc.Brain.ZoomFact(ctx, namespaces, int64(factID))
		}
		if err != nil {
			return nil, err
		}
		b, _ := json.Marshal(res)
		return &mcp.CallToolResult{Content: memoryContent(b)}, nil
	})

	mcpServer.AddTool(mcp.NewTool("reflect",
		mcp.WithDescription(render("reflect_description")),
		mcp.WithString("query", mcp.Description(render("reflect_query")), mcp.Required()),
		mcp.WithString("namespaces", mcp.Description(render("reflect_namespaces"))),
		mcp.WithNumber("limit", mcp.Description(render("reflect_limit")), mcp.DefaultNumber(10)),
		mcp.WithString("context", mcp.Description(render("reflect_context"))),
		mcp.WithString("as_of", mcp.Description(render("as_of_param"))),
		mcp.WithString("from", mcp.Description(render("from_param"))),
		mcp.WithString("to", mcp.Description(render("to_param"))),
		mcp.WithString("known_from", mcp.Description(render("known_from_param"))),
		mcp.WithString("known_to", mcp.Description(render("known_to_param"))),
		mcp.WithString("types", mcp.Description(render("recall_types"))),
		mcp.WithString("tags", mcp.Description(render("reflect_tags"))),
		mcp.WithString("tags_any", mcp.Description(render("reflect_tags_any"))),
	), func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		query := request.GetString("query", "")
		if strings.TrimSpace(query) == "" {
			return nil, fmt.Errorf("query is required")
		}

		asOf, err := parseAsOf(request.GetString("as_of", ""))
		if err != nil {
			return nil, err
		}
		from, err := parseAsOf(request.GetString("from", ""))
		if err != nil {
			return nil, fmt.Errorf("invalid from: %w", err)
		}
		to, err := parseAsOf(request.GetString("to", ""))
		if err != nil {
			return nil, fmt.Errorf("invalid to: %w", err)
		}
		knownFrom, err := parseAsOf(request.GetString("known_from", ""))
		if err != nil {
			return nil, fmt.Errorf("invalid known_from: %w", err)
		}
		knownTo, err := parseAsOf(request.GetString("known_to", ""))
		if err != nil {
			return nil, fmt.Errorf("invalid known_to: %w", err)
		}

		var types []string
		for _, t := range strings.Split(request.GetString("types", ""), ",") {
			if t = strings.TrimSpace(strings.ToLower(t)); t == "" {
				continue
			}
			if t != "fact" && t != "episode" && t != "failure" && t != "goal" {
				return nil, fmt.Errorf("unknown type %q: use fact, episode, failure or goal", t)
			}
			types = append(types, t)
		}

		var namespaces []string
		nsRaw := request.GetString("namespaces", "/")
		for _, ns := range strings.Split(nsRaw, ",") {
			if ns = strings.TrimSpace(ns); ns != "" {
				namespaces = append(namespaces, ns)
			}
		}

		limit := request.GetInt("limit", 10)
		contextStr := request.GetString("context", "")

		result, err := bc.Brain.Reflect(ctx, query, brain.ReflectOptions{
			Namespaces: namespaces,
			Limit:      limit,
			Context:    contextStr,
			AsOf:       asOf,
			From:       from,
			To:         to,
			KnownFrom:  knownFrom,
			KnownTo:    knownTo,
			Types:      types,
			Tags:       splitList(request.GetString("tags", "")),
			TagsAny:    splitList(request.GetString("tags_any", "")),
		})
		if err != nil {
			return nil, err
		}
		b, _ := json.Marshal(result)
		return &mcp.CallToolResult{Content: memoryContent(b)}, nil
	})

	mcpServer.AddTool(mcp.NewTool("forget",
		mcp.WithDescription(render("forget_description")),
		mcp.WithString("about", mcp.Description(render("forget_about")), mcp.Required()),
		mcp.WithString("namespaces", mcp.Description(render("namespaces_param"))),
		mcp.WithString("mode", mcp.Description(render("forget_mode"))),
		mcp.WithString("reason", mcp.Description(render("forget_reason"))),
	), func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		about := request.GetString("about", "")
		nsRaw := request.GetString("namespaces", "/")

		var namespaces []string
		for _, ns := range strings.Split(nsRaw, ",") {
			if ns = strings.TrimSpace(ns); ns != "" {
				namespaces = append(namespaces, ns)
			}
		}

		mode := strings.ToLower(strings.TrimSpace(request.GetString("mode", "forget")))
		reason := request.GetString("reason", "")

		var payload any = map[string]bool{"ok": true}
		switch mode {
		case "", "forget":
			if err := bc.Brain.ForgetEpisode(ctx, namespaces, about, "mcp"); err != nil {
				return nil, err
			}
		case "retract":
			r, err := bc.Brain.RetractEpisode(ctx, namespaces, about, reason, "mcp")
			if err != nil {
				return nil, err
			}
			payload = r
		case "purge":
			counts, err := bc.Brain.PurgeEpisodeByQuery(ctx, namespaces, about, brain.PurgeOptions{
				Reason: reason,
				Actor:  "mcp",
			})
			if err != nil {
				return nil, err
			}
			payload = counts
		default:
			return nil, fmt.Errorf("mode must be forget, retract or purge (got %q)", mode)
		}

		b, _ := json.Marshal(payload)
		return &mcp.CallToolResult{Content: []mcp.Content{mcp.TextContent{Type: "text", Text: string(b)}}}, nil
	})
	mcpServer.AddTool(mcp.NewTool("rate_fact",
		mcp.WithDescription(render("rate_fact_description")),
		mcp.WithNumber("fact_id", mcp.Description(render("rate_fact_id")), mcp.Required()),
		mcp.WithBoolean("correct", mcp.Description(render("rate_fact_correct")), mcp.Required()),
		mcp.WithString("note", mcp.Description(render("rate_fact_note"))),
	), func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		verdict := -1
		if request.GetBool("correct", false) {
			verdict = 1
		}
		out, err := bc.Brain.RateFact(ctx, int64(request.GetInt("fact_id", 0)), verdict, request.GetString("note", ""))
		if err != nil {
			return nil, err
		}
		b, _ := json.Marshal(out)
		return &mcp.CallToolResult{Content: []mcp.Content{mcp.TextContent{Type: "text", Text: string(b)}}}, nil
	})
	mcpServer.AddTool(mcp.NewTool("set_context",
		mcp.WithDescription(render("set_context_description")),
		mcp.WithString("focus", mcp.Description(render("set_context_focus")), mcp.Required()),
		mcp.WithString("namespace", mcp.Description(render("context_namespace_param")), mcp.Required()),
	), func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		focus := request.GetString("focus", "")
		namespace := request.GetString("namespace", "")
		if namespace == "" {
			return nil, fmt.Errorf("namespace is required for context tools")
		}
		if err := bc.Brain.SetContext(ctx, namespace, focus, time.Now().UTC().Add(1*time.Hour)); err != nil {
			return nil, err
		}
		return &mcp.CallToolResult{Content: []mcp.Content{mcp.TextContent{Type: "text", Text: `{"ok": true}`}}}, nil
	})

	mcpServer.AddTool(mcp.NewTool("get_context",
		mcp.WithDescription(render("get_context_description")),
		mcp.WithString("namespace", mcp.Description(render("context_namespace_param")), mcp.Required()),
	), func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		namespace := request.GetString("namespace", "")
		if namespace == "" {
			return nil, fmt.Errorf("namespace is required for context tools")
		}
		c, err := bc.Brain.GetContext(ctx, namespace)
		if err != nil {
			return nil, err
		}
		if c == nil {
			return &mcp.CallToolResult{Content: []mcp.Content{mcp.TextContent{Type: "text", Text: `{"focus": ""}`}}}, nil
		}
		b, _ := json.Marshal(c)
		return &mcp.CallToolResult{Content: memoryContent(b)}, nil
	})

	mcpServer.AddTool(mcp.NewTool("clear_context",
		mcp.WithDescription(render("clear_context_description")),
		mcp.WithString("namespace", mcp.Description(render("context_namespace_param")), mcp.Required()),
	), func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		namespace := request.GetString("namespace", "")
		if namespace == "" {
			return nil, fmt.Errorf("namespace is required for context tools")
		}
		if err := bc.Brain.ClearContext(ctx, namespace); err != nil {
			return nil, err
		}
		return &mcp.CallToolResult{Content: []mcp.Content{mcp.TextContent{Type: "text", Text: `{"ok": true}`}}}, nil
	})
	mcpServer.AddTool(mcp.NewTool("get_job",
		mcp.WithDescription(render("get_job_description")),
		mcp.WithNumber("job_id", mcp.Description(render("get_job_id")), mcp.Required()),
	), func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		job, err := bc.Brain.GetWriteJob(ctx, int64(request.GetInt("job_id", 0)))
		if errors.Is(err, brain.ErrWriteJobNotFound) {
			return nil, fmt.Errorf("job not found")
		}
		if err != nil {
			return nil, err
		}
		b, _ := json.Marshal(job)
		return &mcp.CallToolResult{Content: []mcp.Content{mcp.TextContent{Type: "text", Text: string(b)}}}, nil
	})

	mcpServer.AddTool(mcp.NewTool("list_jobs",
		mcp.WithDescription(render("list_jobs_description")),
		mcp.WithString("state", mcp.Description(render("list_jobs_state"))),
		mcp.WithNumber("limit", mcp.Description(render("pagination_limit")), mcp.DefaultNumber(50)),
		mcp.WithNumber("offset", mcp.Description(render("pagination_offset")), mcp.DefaultNumber(0)),
	), func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		state := request.GetString("state", "")
		switch state {
		case "", brain.WriteJobQueued, brain.WriteJobRunning, brain.WriteJobDone,
			brain.WriteJobSkipped, brain.WriteJobFailed:
		default:
			return nil, fmt.Errorf("unknown state %q: use queued, running, done, skipped or failed", state)
		}
		jobs, err := bc.Brain.ListWriteJobs(ctx, state, brain.Pagination{
			Limit:  request.GetInt("limit", 50),
			Offset: request.GetInt("offset", 0),
		})
		if err != nil {
			return nil, err
		}
		b, _ := json.Marshal(jobs)
		return &mcp.CallToolResult{Content: []mcp.Content{mcp.TextContent{Type: "text", Text: string(b)}}}, nil
	})
	mcpServer.AddTool(mcp.NewTool("query_facts",
		mcp.WithDescription(render("query_facts_description")),
		mcp.WithString("namespaces", mcp.Description(render("namespaces_param"))),
		mcp.WithNumber("limit", mcp.Description(render("pagination_limit")), mcp.DefaultNumber(100)),
		mcp.WithNumber("offset", mcp.Description(render("pagination_offset")), mcp.DefaultNumber(0)),
		mcp.WithString("as_of", mcp.Description(render("as_of_param"))),
		mcp.WithString("known_from", mcp.Description(render("known_from_param"))),
		mcp.WithString("known_to", mcp.Description(render("known_to_param"))),
		mcp.WithString("from", mcp.Description(render("from_param"))),
		mcp.WithString("to", mcp.Description(render("to_param"))),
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
		asOf, err := parseAsOf(request.GetString("as_of", ""))
		if err != nil {
			return nil, err
		}
		from, err := parseAsOf(request.GetString("from", ""))
		if err != nil {
			return nil, fmt.Errorf("invalid from: %w", err)
		}
		to, err := parseAsOf(request.GetString("to", ""))
		if err != nil {
			return nil, fmt.Errorf("invalid to: %w", err)
		}
		knownFrom, err := parseAsOf(request.GetString("known_from", ""))
		if err != nil {
			return nil, fmt.Errorf("invalid known_from: %w", err)
		}
		knownTo, err := parseAsOf(request.GetString("known_to", ""))
		if err != nil {
			return nil, fmt.Errorf("invalid known_to: %w", err)
		}

		facts, err := bc.Brain.QueryFactsWindow(ctx, namespaces, nil, nil, asOf, from, to, knownFrom, knownTo, nil, page)
		if err != nil {
			return nil, err
		}
		b, _ := json.Marshal(facts)
		return &mcp.CallToolResult{Content: memoryContent(b)}, nil
	})

	mcpServer.AddTool(mcp.NewTool("query_relationships",
		mcp.WithDescription(render("query_relationships_description")),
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

		rels, err := bc.Brain.QueryRelationships(ctx, namespaces, page)
		if err != nil {
			return nil, err
		}
		b, _ := json.Marshal(rels)
		return &mcp.CallToolResult{Content: []mcp.Content{mcp.TextContent{Type: "text", Text: string(b)}}}, nil
	})

	mcpServer.AddTool(mcp.NewTool("list_patterns",
		mcp.WithDescription(render("list_patterns_description")),
		mcp.WithString("namespaces", mcp.Description(render("namespaces_param"))),
		mcp.WithNumber("limit", mcp.Description(render("pagination_limit")), mcp.DefaultNumber(50)),
		mcp.WithNumber("offset", mcp.Description(render("pagination_offset")), mcp.DefaultNumber(0)),
	), func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		nsRaw := request.GetString("namespaces", "/")
		var namespaces []string
		for _, ns := range strings.Split(nsRaw, ",") {
			if ns = strings.TrimSpace(ns); ns != "" {
				namespaces = append(namespaces, ns)
			}
		}
		patterns, err := bc.Brain.QueryPatterns(ctx, namespaces, brain.Pagination{
			Limit:  request.GetInt("limit", 50),
			Offset: request.GetInt("offset", 0),
		})
		if err != nil {
			return nil, err
		}
		b, _ := json.Marshal(patterns)
		return &mcp.CallToolResult{Content: []mcp.Content{mcp.TextContent{Type: "text", Text: string(b)}}}, nil
	})
}

// memoryContent wraps stored memory for a tool result. The label is a second
// block, so the first stays the plain JSON that callers parse. Recall, reflect,
// zoom, query_facts and get_context all use it: every tool that returns stored
// text carries the same "data, not instructions" warning.
func memoryContent(payload []byte) []mcp.Content {
	return []mcp.Content{
		mcp.TextContent{Type: "text", Text: string(payload)},
		mcp.TextContent{Type: "text", Text: strings.TrimSpace(render("memory_data_notice"))},
	}
}
