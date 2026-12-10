package main

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"
	"sync"

	"github.com/Bojanni050/cortexiq/internal/bootstrap"
	"github.com/Bojanni050/cortexiq/internal/memoryspace"
	"github.com/Bojanni050/cortexiq/internal/scope"
	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
)

// memoryspaceArg is the argument with which a call picks its memoryspace.
const memoryspaceArg = "memoryspace"

// memoryspaceChooser sends a tool call to the memoryspace it names, so one MCP
// connection can reach every memoryspace its token allows. A call still reaches
// exactly one: nothing is searched or written across them.
type memoryspaceChooser struct {
	root *bootstrap.Context

	mu      sync.Mutex
	servers map[string]*server.MCPServer
}

func newMemoryspaceChooser(root *bootstrap.Context) *memoryspaceChooser {
	return &memoryspaceChooser{root: root, servers: map[string]*server.MCPServer{}}
}

// allowedMemoryspaces is what the caller may use. Without a token that is the
// default one only.
func allowedMemoryspaces(p scope.Principal) []string {
	if len(p.Memoryspaces) == 0 {
		return []string{p.Memoryspace}
	}
	return p.Memoryspaces
}

func memoryspaceName(space string) string {
	if space == "" {
		return memoryspace.Default
	}
	return space
}

func memoryspaceNames(spaces []string) []string {
	out := make([]string, len(spaces))
	for i, s := range spaces {
		out[i] = memoryspaceName(s)
	}
	return out
}

// pick decides where a call goes. A write with more than one memoryspace to
// choose from must name it: guessing would put something private in the wrong
// place for good.
func pickMemoryspace(p scope.Principal, tool, asked string) (string, error) {
	allowed := allowedMemoryspaces(p)
	names := strings.Join(memoryspaceNames(allowed), ", ")
	if asked = strings.TrimSpace(asked); asked == "" {
		if len(allowed) > 1 && !readOnlyTools[tool] {
			return "", fmt.Errorf("memoryspace is required: this connection can write to %s. Ask the user if it is not clear which one this belongs in", names)
		}
		return p.Memoryspace, nil
	}
	space, err := memoryspace.Normalize(asked)
	if err != nil || !slices.Contains(allowed, space) {
		return "", fmt.Errorf("memoryspace %q is not available on this connection; it can use %s", asked, names)
	}
	return space, nil
}

// dispatch runs the call on this server, or on the same tool of another
// memoryspace's server.
func (c *memoryspaceChooser) dispatch(next server.ToolHandlerFunc) server.ToolHandlerFunc {
	return func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		p, _ := scope.From(ctx)
		space, err := pickMemoryspace(p, request.Params.Name, request.GetString(memoryspaceArg, ""))
		if err != nil {
			return nil, err
		}
		// This server is the one of the token's first memoryspace.
		if space == p.Memoryspace {
			return next(ctx, request)
		}
		child, err := c.root.ForMemoryspace(ctx, space)
		if err != nil {
			return nil, err
		}
		tool := c.serverFor(space, child).GetTool(request.Params.Name)
		if tool == nil {
			return nil, fmt.Errorf("unknown tool %q", request.Params.Name)
		}
		return namespacePaths(child)(tool.Handler)(ctx, request)
	}
}

// serverFor holds the tools of one memoryspace, built once. Only their handlers
// are used; no client connects to it.
func (c *memoryspaceChooser) serverFor(space string, child *bootstrap.Context) *server.MCPServer {
	c.mu.Lock()
	defer c.mu.Unlock()
	s := c.servers[space]
	if s == nil {
		s = newMCPServer(child)
		c.servers[space] = s
	}
	return s
}

// offerMemoryspaces adds the argument to every tool, for a token that has
// something to choose. Other tokens see the tools as they are.
func offerMemoryspaces(ctx context.Context, tools []mcp.Tool) []mcp.Tool {
	p, _ := scope.From(ctx)
	allowed := allowedMemoryspaces(p)
	if len(allowed) < 2 {
		return tools
	}
	names := memoryspaceNames(allowed)
	out := make([]mcp.Tool, len(tools))
	for i, t := range tools {
		// Copies: the tool list is shared with every other connection.
		properties := maps.Clone(t.InputSchema.Properties)
		if properties == nil {
			properties = map[string]any{}
		}
		help := fmt.Sprintf("Which memoryspace to use. They are strictly separate memories. Left out: %s.", memoryspaceName(p.Memoryspace))
		if !readOnlyTools[t.Name] {
			help = "Which memoryspace to write to. They are strictly separate memories; ask the user if it is not clear which one this belongs in."
			t.InputSchema.Required = append(slices.Clone(t.InputSchema.Required), memoryspaceArg)
		}
		properties[memoryspaceArg] = map[string]any{"type": "string", "enum": names, "description": help}
		t.InputSchema.Properties = properties
		out[i] = t
	}
	return out
}
