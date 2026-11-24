package mcpserver

import (
	"context"
	"net/http"
	"os"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"google.golang.org/adk/v2/tool"
	"google.golang.org/adk/v2/tool/mcptoolset"
	"gov-ai/backend/internal/lookups"
	"gov-ai/backend/internal/services"
)

type Server struct {
	MCP  *mcp.Server
	HTTP http.Handler
}

func New(worker *lookups.Client) *Server {
	s := mcp.NewServer(&mcp.Implementation{Name: "gov-ai-exam-services", Version: "1.0.0"}, nil)
	mcp.AddTool(s, &mcp.Tool{Name: "list_exam_services", Description: "List supported Sri Lankan examination result services."}, func(context.Context, *mcp.CallToolRequest, struct{}) (*mcp.CallToolResult, any, error) {
		return nil, map[string]any{"services": services.Exams()}, nil
	})
	mcp.AddTool(s, &mcp.Tool{Name: "get_exam_service", Description: "Get official result portal instructions for al, ol or scholarship."}, func(_ context.Context, _ *mcp.CallToolRequest, in struct {
		Exam string `json:"exam"`
	}) (*mcp.CallToolResult, any, error) {
		guide, err := services.ExamGuide(in.Exam)
		return nil, guide, err
	})
	mcp.AddTool(s, &mcp.Tool{Name: "start_exam_lookup", Description: "Start a results lookup on the fixed Department of Examinations portal. Requires exam, four-digit year and numeric index number (8 digits for O/L; 7 for A/L or scholarship). Never use passwords or NICs. The user completes human verification in the chat UI."}, func(ctx context.Context, _ *mcp.CallToolRequest, in lookups.Request) (*mcp.CallToolResult, any, error) {
		out, err := worker.Start(ctx, in)
		return nil, out, err
	})
	mcp.AddTool(s, &mcp.Tool{Name: "get_exam_lookup", Description: "Read status and actual result of a started lookup using its returned lookup id."}, func(ctx context.Context, _ *mcp.CallToolRequest, in struct {
		ID string `json:"id"`
	}) (*mcp.CallToolResult, any, error) {
		out, err := worker.Get(ctx, in.ID)
		return nil, out, err
	})
	return &Server{MCP: s, HTTP: mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return s }, &mcp.StreamableHTTPOptions{Stateless: true})}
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
	if os.Getenv("LOOKUP_MODE") != "browser" {
		return lookups.NewNativeClient()
	}
	return &lookups.Client{BaseURL: "http://127.0.0.1:8081", HTTP: &http.Client{Timeout: 12 * time.Second}}
}
