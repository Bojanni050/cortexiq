// Modifications copyright (c) 2026 Bojan van der Heide
package main

import (
	"bytes"
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"sync"
	"syscall"
	"text/template"
	"time"

	"github.com/Bojanni050/cortexiq/internal/bootstrap"
	"github.com/Bojanni050/cortexiq/internal/brain"
	"github.com/Bojanni050/cortexiq/internal/oauth"
	"github.com/Bojanni050/cortexiq/internal/observability"
	"github.com/Bojanni050/cortexiq/internal/scope"
	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	"github.com/urfave/cli/v3"
)

//go:embed mcp_prompts.tmpl
var mcpPromptsFS string

var mcpTmpl *template.Template

func init() {
	var err error
	mcpTmpl, err = template.New("mcp_prompts").Parse(mcpPromptsFS)
	if err != nil {
		panic(fmt.Sprintf("parse mcp_prompts.tmpl: %v", err))
	}
}

func render(name string) string {
	var buf strings.Builder
	if err := mcpTmpl.ExecuteTemplate(&buf, name, nil); err != nil {
		return ""
	}
	return buf.String()
}

// skippedResult answers a write that was refused as phatic noise with a normal
// tool result instead of an error: the caller did nothing wrong, and an MCP error
// would invite a retry or an apology instead of the next step.
func skippedResult(err error) (*mcp.CallToolResult, error) {
	payload, _ := json.Marshal(map[string]any{"skipped": true, "reason": err.Error()})
	return &mcp.CallToolResult{Content: []mcp.Content{mcp.TextContent{Type: "text", Text: string(payload)}}}, nil
}

// splitList parses the comma-separated form MCP arguments use for lists
// (namespaces, types, tags). Empty entries are dropped so a trailing comma is
// harmless.
func splitList(raw string) []string {
	var out []string
	for _, v := range strings.Split(raw, ",") {
		if v = strings.TrimSpace(v); v != "" {
			out = append(out, v)
		}
	}
	return out
}

const (
	mmAutoRefreshHelp = "Let consolidation refresh the model when it is stale (default true). mental_model_refresh works either way."
	mmIntervalHelp    = "Shortest time between two automatic refreshes (default 3600, at most 2592000). -1 restores the default."
	mmSourceTagsHelp  = "Comma-separated tags: write the content only from memories carrying at least one of them. Empty means no tag filter."
	mmSourceTypesHelp = "Comma-separated memory types to write from: fact, episode, failure, goal. Empty means facts and episodes."
	mmSourceLimitHelp = "How many memories are recalled to write the content (1-100, default 20)."
)

// mentalModelSettingsPatch reads the settings arguments. Only arguments the
// caller actually passed are set, so an update leaves the rest alone.
func mentalModelSettingsPatch(request mcp.CallToolRequest) brain.MentalModelSettingsPatch {
	args := request.GetArguments()
	has := func(key string) bool { _, ok := args[key]; return ok }

	var p brain.MentalModelSettingsPatch
	if has("auto_refresh") {
		v := request.GetBool("auto_refresh", true)
		p.AutoRefresh = &v
	}
	if has("min_refresh_interval_seconds") {
		v := request.GetInt("min_refresh_interval_seconds", -1)
		p.MinRefreshIntervalSeconds = &v
	}
	if has("source_tags") {
		v := splitList(request.GetString("source_tags", ""))
		p.SourceTags = &v
	}
	if has("source_types") {
		v := splitList(request.GetString("source_types", ""))
		p.SourceTypes = &v
	}
	if has("source_limit") {
		v := request.GetInt("source_limit", 0)
		p.SourceLimit = &v
	}
	return p
}

// optionalID turns an optional numeric argument into a pointer, so "not set" and
// "set to zero" stay different things. Ids start at 1, so 0 or less is absent.
func optionalID(id int) *int64 {
	if id <= 0 {
		return nil
	}
	v := int64(id)
	return &v
}

// ErrNamespaceRequired is what a write tool answers when it was handed no
// namespace. It names the tool that answers "where does this belong" instead of
// only saying what is missing: the client reads this text and can correct itself
// in the next call, which a bare "namespace is required" does not allow.
var ErrNamespaceRequired = errors.New(
	`namespace is required: a memory filed without one disappears into everything else. ` +
		`Call list_namespaces and pass the path this belongs to, for example /projects/myapp. ` +
		`Pass "/" explicitly if it really belongs at the root.`)

// requiredNamespace validates the namespace a write was handed. An explicit "/"
// is a choice and is kept — the refusal catches the silence, it does not forbid
// the root.
func requiredNamespace(raw string) (string, error) {
	ns := strings.TrimSpace(raw)
	if ns == "" {
		return "", ErrNamespaceRequired
	}
	return ns, nil
}

// toolErrorResult turns a failed tool into a normal tool result carrying the
// error text. Without it the SDK answers a handler error with a JSON-RPC
// -32603, and hosted clients (Claude connectors, Le Chat) replace that with a
// generic "the connector returned an error or an invalid response": the caller
// learns nothing and cannot correct itself. A result with IsError is what the
// protocol asks for a tool that ran and failed, and the log line is the only
// trace a failed call leaves on the server.
func toolErrorResult(next server.ToolHandlerFunc) server.ToolHandlerFunc {
	return func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		result, err := next(ctx, request)
		if err == nil {
			return result, nil
		}
		log.Printf("tool %s failed: %v", request.Params.Name, err)
		return mcp.NewToolResultError(err.Error()), nil
	}
}

// namespacePaths puts the namespace path next to every namespace id in a tool
// answer.
func namespacePaths(bc *bootstrap.Context) server.ToolHandlerMiddleware {
	return func(next server.ToolHandlerFunc) server.ToolHandlerFunc {
		return func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			result, err := next(ctx, request)
			if err != nil || result == nil || result.IsError || bc == nil || bc.Brain == nil {
				return result, err
			}
			for i, c := range result.Content {
				if text, ok := c.(mcp.TextContent); ok {
					text.Text = string(bc.Brain.AnnotateNamespaces(ctx, []byte(text.Text)))
					result.Content[i] = text
				}
			}
			return result, nil
		}
	}
}

// newMCPServer builds the server of one memoryspace. With a chooser, a token
// that may use several memoryspaces picks one per call.
func newMCPServer(bc *bootstrap.Context, choose ...*memoryspaceChooser) *server.MCPServer {
	// WithInstructions is the field a client puts in front of the model on
	// initialize; WithDescription only labels the server. Both carry the same
	// text on purpose: the Prime Directive ("store without waiting to be asked")
	// only ever reaches the model through instructions, and a server that merely
	// describes itself gets a client that waits to be asked.
	primeDirective := render("server_description")
	options := []server.ServerOption{
		server.WithToolCapabilities(true),
		server.WithInstructions(primeDirective),
		server.WithDescription(primeDirective),
		server.WithToolHandlerMiddleware(toolErrorResult),
		server.WithToolHandlerMiddleware(readOnlyToolGuard),
	}
	// Before namespacePaths: a call that goes to another memoryspace must get
	// its paths from that one.
	for _, c := range choose {
		options = append(options,
			server.WithToolHandlerMiddleware(c.dispatch),
			server.WithToolFilter(offerMemoryspaces),
		)
	}
	options = append(options, server.WithToolHandlerMiddleware(namespacePaths(bc)))
	mcpServer := server.NewMCPServer("cortexiq", "0.3.0", options...)
	registerMCPMemoryTools(mcpServer, bc)
	registerMCPMentalModelTools(mcpServer, bc)
	registerMCPReasoningTools(mcpServer, bc)

	return mcpServer
}

// readOnlyTools are the MCP tools a read-only token may call. Everything else
// (remember, consolidate, create_*, delete_*, ...) is rejected before it reaches
// the server. init belongs to the rejected side: it creates the /self scaffold.
//
// reflect is here although it costs a model call: it reads, and it writes
// nothing, so refusing it would leave a read-only token unable to ask a question
// of the memory it is allowed to read. Its absence was reported as a 403 on a
// read tool, which is exactly the confusion this list exists to avoid.
var readOnlyTools = map[string]bool{
	"recall":                 true,
	"zoom":                   true,
	"reflect":                true,
	"query_facts":            true,
	"query_relationships":    true,
	"list_namespaces":        true,
	"list_tags":              true,
	"list_goals":             true,
	"list_goal_events":       true,
	"list_hypotheses":        true,
	"list_hypothesis_events": true,
	"list_contradictions":    true,
	"list_patterns":          true,
	"list_failures":          true,
	"list_causal_links":      true,
	"get_context":            true,
	"get_job":                true,
	"list_jobs":              true,
	"trace_causal_chain":     true,
	"memory_stats":           true,
	// Reading mental models only; create, update, refresh, clear and delete
	// stay on the refused side.
	"mental_model_list":    true,
	"mental_model_get":     true,
	"mental_model_search":  true,
	"mental_model_history": true,
}

// readOnlyMCP rejects tools/call requests for mutating tools when the token is
// read-only. The MCP transport is POST-based, so the tool name is read from the
// JSON-RPC body; other methods (initialize, tools/list, ping) are read-only.
//
// challenge is the WWW-Authenticate value for the 403. The MCP spec asks for
// error="insufficient_scope" plus the metadata URL, which is how an OAuth client
// learns that it must request memory:write instead of treating this as a hard
// failure.
// readOnlyToolGuard enforces readOnlyTools on the tool call itself so no
// transport framing trick (batch JSON, oversized body, malformed payload) can
// slip a mutating tool past readOnlyMCP.
func readOnlyToolGuard(next server.ToolHandlerFunc) server.ToolHandlerFunc {
	return func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		if scope.ReadOnly(ctx) && !readOnlyTools[request.Params.Name] {
			principal := "unknown"
			if p, ok := scope.From(ctx); ok {
				principal = p.Name
			}
			log.Printf("read-only token %q tried to call %q; refused", principal, request.Params.Name)
			return mcp.NewToolResultError("read-only token: tool not allowed"), nil
		}
		return next(ctx, request)
	}
}

func readOnlyMCP(challenge string, next http.Handler) http.Handler {
	const maxMCPBody = 1 << 20
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !scope.ReadOnly(r.Context()) || r.Method != http.MethodPost {
			next.ServeHTTP(w, r)
			return
		}
		body, err := io.ReadAll(io.LimitReader(r.Body, maxMCPBody+1))
		if err != nil {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"error":"failed to read request body"}` + "\n"))
			return
		}
		if len(body) > maxMCPBody {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusRequestEntityTooLarge)
			_, _ = w.Write([]byte(`{"error":"request body too large"}` + "\n"))
			return
		}
		r.Body = io.NopCloser(bytes.NewReader(body))
		trimmed := bytes.TrimSpace(body)
		if len(trimmed) == 0 || trimmed[0] != '{' {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"error":"read-only token: single JSON-RPC object required"}` + "\n"))
			return
		}
		var msg struct {
			Method string `json:"method"`
			Params struct {
				Name string `json:"name"`
			} `json:"params"`
		}
		if err := json.Unmarshal(trimmed, &msg); err != nil {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"error":"invalid JSON-RPC request"}` + "\n"))
			return
		}
		if msg.Method == "tools/call" && !readOnlyTools[msg.Params.Name] {
			// A refused write used to be completely silent: the client saw a 403
			// and the server said nothing, so "my tool does nothing" had no trail.
			principal := "unknown"
			if p, ok := scope.From(r.Context()); ok {
				principal = p.Name
			}
			log.Printf("read-only token %q tried to call %q; refused", principal, msg.Params.Name)
			w.Header().Set("Content-Type", "application/json")
			if challenge != "" {
				w.Header().Set("WWW-Authenticate", challenge)
			}
			w.WriteHeader(http.StatusForbidden)
			_, _ = w.Write([]byte(`{"error":"read-only token: tool not allowed"}` + "\n"))
			return
		}
		next.ServeHTTP(w, r)
	})
}

// mcpKeepAliveInterval is how often an idle MCP stream is kept warm: a JSON-RPC
// ping on the SSE transport, a heartbeat on the streamable HTTP GET stream. The
// MCP javascript client (mcp-remote/undici) aborts a silent response body after
// 300s, and reverse proxies in front of us are often stricter.
const mcpKeepAliveInterval = 15 * time.Second

// mcpHandler routes the two MCP transports CortexIQ serves: SSE under /sse
// (with its POST channel /message) for clients that still speak it, and
// Streamable HTTP under /mcp for the rest. Hosted clients (Mistral Le Chat and
// Vibe, monday, Gemini Enterprise) only support Streamable HTTP.
//
// The OAuth discovery documents and endpoints live on the same mux, so a client
// that gets a 401 on /mcp can resolve them from the same origin. They must stay
// outside the Bearer check: discovery is how an unauthenticated client finds out
// where to authenticate.
func mcpHandler(sse *server.SSEServer, streamable *server.StreamableHTTPServer, oauthSrv *oauth.Server) http.Handler {
	mux := http.NewServeMux()
	mux.Handle("/sse", sse)
	mux.Handle("/message", sse)
	mux.Handle("/mcp", streamable)
	// The reasoner cost counters belong to the process that answers the tool
	// calls, and that is this one, not the dashboard. Without /metrics here the
	// cost of connector traffic is unreadable. It is behind the same Bearer
	// check as the transports and nginx does not proxy it.
	mux.Handle("/metrics", promhttp.Handler())
	if oauthSrv != nil {
		oauthSrv.Register(mux)
	}
	return mux
}

func mcpServeCmd(ctx context.Context, cmd *cli.Command) error {
	bc := getBootstrap(cmd)
	// Fetch the embedding model now, so the first recall after a restart is warm.
	bc.WarmEmbedder(ctx)
	choose := newMemoryspaceChooser(bc)
	mcpServer := newMCPServer(bc, choose)

	host := cmd.String("host")
	port := cmd.String("port")
	addr := host + ":" + port

	// The MCP transports are mounted behind the Bearer check: a static token from
	// CORTEXIQ_API_TOKENS or an OAuth access token issued by the built-in
	// authorization server. With neither configured, MCP stays open (as before).
	// ReadTimeout and WriteTimeout stay zero so long-lived /sse and /mcp streams
	// stay open; ReadHeaderTimeout still blocks slow-header stalls.
	httpSrv := &http.Server{
		Addr:              addr,
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       120 * time.Second,
	}
	// The SSE stream carries no traffic while the agent is thinking, and clients
	// sit behind proxies (tailscale serve/funnel) that drop idle connections.
	// undici/mcp-remote gives up after 300s without bytes, so we ping well
	// inside that window to keep the stream alive.
	sseServer := server.NewSSEServer(mcpServer,
		server.WithHTTPServer(httpSrv),
		server.WithKeepAliveInterval(mcpKeepAliveInterval),
	)
	// Streamable HTTP is a second, request-based transport on the same server.
	// Its optional long-lived GET stream gets the same treatment as SSE.
	streamableServer := server.NewStreamableHTTPServer(mcpServer,
		server.WithHeartbeatInterval(mcpKeepAliveInterval),
	)
	// Static tokens and OAuth access tokens are both accepted on the MCP
	// transports; discovery and the OAuth endpoints themselves stay open so an
	// unauthenticated client can find its way to the consent page.
	insufficient := ""
	if bc.OAuth.Enabled() {
		insufficient = bc.OAuth.InsufficientScopeChallenge()
	}
	transports := byMemoryspace(bc, mcpHandler(sseServer, streamableServer, bc.OAuth), choose.transports)
	httpSrv.Handler = bc.OAuth.RequireMCP(bc.Auth, readOnlyMCP(insufficient, transports))
	if !bc.Auth.Enabled() && !bc.OAuth.Enabled() {
		log.Println("WARNING: no API token and no OAuth issuer configured; the MCP server is unauthenticated")
	}
	if bc.OAuth.Enabled() {
		fmt.Printf("OAuth authorization server enabled for %s (resource %s)\n", bc.OAuth.Issuer(), bc.OAuth.Resource())
	}

	ctx, cancel := signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)
	defer cancel()

	// This process is the one that records the consolidation and reasoner
	// counters, so it owns their persistence. Without this a restart (or a
	// deploy) starts every counter at zero and the dashboard reads as if usage
	// stopped. Restore before serving, then keep saving while we run.
	store := observability.PGStore{Pool: bc.Pool}
	if err := observability.Restore(ctx, store); err != nil {
		log.Printf("restore persisted counters: %v", err)
	}

	if bc.OAuth.Enabled() {
		bc.OAuth.StartCleanup(ctx)
	}

	var wg sync.WaitGroup

	// The persister is part of the wait group: the process must not exit before
	// the final flush on shutdown has been written.
	wg.Add(1)
	go func() {
		defer wg.Done()
		observability.StartPersisting(ctx, store, observability.PersistInterval)
	}()

	if cmd.Bool("with-consolidation") {
		wg.Add(1)
		go func() {
			defer wg.Done()
			runConsolidationTicker(ctx, bc, cmd)
		}()
	}

	// A connector that writes with async:true gets a 202 from this process, so
	// something here has to honour it. Two workers over one queue are safe: the
	// claim skips rows and namespaces already in flight.
	if bc.Config.WriteWorker {
		wg.Add(1)
		go func() {
			defer wg.Done()
			runWriteWorkers(ctx, bc)
		}()
	} else {
		log.Println("write worker disabled: async remember jobs will stay queued")
	}

	fmt.Printf("Starting MCP server on %s (sse: /sse, streamable http: /mcp)\n", addr)

	errCh := make(chan error, 1)
	go func() {
		errCh <- sseServer.Start(addr)
	}()

	select {
	case <-ctx.Done():
		fmt.Println("\nMCP server shutting down")
		wg.Wait()
		return nil
	case err := <-errCh:
		cancel()
		wg.Wait()
		return err
	}
}

func mcpExecuteCmd(ctx context.Context, cmd *cli.Command) error {
	bc := getBootstrap(cmd)
	mcpServer := newMCPServer(bc)

	var wg sync.WaitGroup

	if cmd.Bool("with-consolidation") {
		ctx2, cancel := context.WithCancel(ctx)
		defer cancel()
		wg.Add(1)
		go func() {
			defer wg.Done()
			runConsolidationTicker(ctx2, bc, cmd)
		}()
	}

	err := server.ServeStdio(mcpServer)
	wg.Wait()
	return err
}

func runConsolidationTicker(ctx context.Context, bc *bootstrap.Context, cmd *cli.Command) {
	if err := runSchedule(ctx, bc, cmd.Duration("consolidate-interval"), cmd.StringSlice("consolidate-namespaces")); err != nil {
		log.Printf("Consolidation service stopped: %v", err)
	}
}
