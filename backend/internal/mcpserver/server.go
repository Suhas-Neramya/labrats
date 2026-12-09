// Package mcpserver is GOVAIMCP: the MCP server built from the connector
// registry, shared by outside MCP clients and the built-in agent.
package mcpserver

import (
	"context"
	"net/http"
	"os"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"google.golang.org/adk/v2/tool"
	"google.golang.org/adk/v2/tool/mcptoolset"
	"gov-ai/backend/internal/connectors"
	"gov-ai/backend/internal/connectors/contract"
	"gov-ai/backend/internal/connectors/doenets"
	"gov-ai/backend/internal/examoptions"
	"gov-ai/backend/internal/jobs"
	"gov-ai/backend/internal/lookups"
)

type Server struct {
	MCP      *mcp.Server
	HTTP     http.Handler
	Registry *connectors.Registry
}

// New builds GOVAIMCP from every connector in connectors.All, with jobs kept
// in memory. The server binary uses NewFromRegistry with stored jobs instead.
func New(worker *lookups.Client, doeClients ...*doenets.Client) *Server {
	var doeClient *doenets.Client
	if len(doeClients) > 0 {
		doeClient = doeClients[0]
	}
	return NewFromRegistry(connectors.Default(connectors.Deps{Lookups: worker, DoENETS: doeClient, Jobs: jobs.NewManager(jobs.NewMemoryStore())}))
}

// NewFromRegistry registers the core tools and every connector tool. Connector
// calls go through the registry's dispatcher.
func NewFromRegistry(registry *connectors.Registry) *Server {
	s := mcp.NewServer(&mcp.Implementation{Name: "govaimcp", Version: "1.0.0"}, nil)
	for _, t := range registry.CoreTools() {
		addTool(s, t, t.Handler)
	}
	for _, t := range registry.Tools() {
		addTool(s, t, func(ctx context.Context, args map[string]any) (contract.Result, error) {
			return registry.Call(ctx, t.Name, args)
		})
	}
	return &Server{MCP: s, Registry: registry, HTTP: mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return s }, &mcp.StreamableHTTPOptions{Stateless: true})}
}

// addTool registers a tool with the SDK's typed path, so arguments are validated
// against the tool's schema and results are encoded as before.
func addTool(s *mcp.Server, t contract.Tool, call func(context.Context, map[string]any) (contract.Result, error)) {
	mcp.AddTool(s, &mcp.Tool{Name: t.Name, Description: t.Description, InputSchema: t.InputSchema}, func(ctx context.Context, _ *mcp.CallToolRequest, in map[string]any) (*mcp.CallToolResult, any, error) {
		result, err := call(ctx, in)
		return nil, result.Data, err
	})
}

// NewADKToolset connects ADK to this exact MCP server through the official SDK's in-memory transport.
func (s *Server) NewADKToolset(ctx context.Context) (tool.Toolset, func(), error) {
	clientTransport, serverTransport := mcp.NewInMemoryTransports()
	serveCtx, cancel := context.WithCancel(ctx)
	go func() { _ = s.MCP.Run(serveCtx, serverTransport) }()
	ts, err := mcptoolset.New(mcptoolset.Config{Transport: clientTransport})
	if err != nil {
		cancel()
		return nil, nil, err
	}
	stop := func() {
		cancel()
		if c, ok := ts.(interface{ Close() error }); ok {
			_ = c.Close()
		}
	}
	return ts, stop, nil
}

func DefaultWorker() *lookups.Client {
	optionsClient := &examoptions.Client{}
	if os.Getenv("LOOKUP_MODE") != "browser" {
		worker := lookups.NewNativeClient()
		worker.Options = optionsClient
		return worker
	}
	return &lookups.Client{BaseURL: "http://127.0.0.1:8081", HTTP: &http.Client{Timeout: 12 * time.Second}, Options: optionsClient}
}
