package mcpserver

import (
	"context"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"google.golang.org/adk/v2/tool"
	"google.golang.org/adk/v2/tool/mcptoolset"
	"gov-ai/backend/internal/doenets"
	"gov-ai/backend/internal/examoptions"
	"gov-ai/backend/internal/lookups"
	"gov-ai/backend/internal/services"
)

type Server struct {
	MCP     *mcp.Server
	HTTP    http.Handler
	Options *examoptions.Client
	Doenets *doenets.Client // shared so HTTP and MCP reads hit one cache
}

func New(worker *lookups.Client, doeClients ...*doenets.Client) *Server {
	optionsClient := worker.Options
	if optionsClient == nil {
		optionsClient = &examoptions.Client{}
		worker.Options = optionsClient
	}
	doeClient := doenets.NewClient(nil)
	if len(doeClients) > 0 && doeClients[0] != nil {
		doeClient = doeClients[0]
	}
	s := mcp.NewServer(&mcp.Implementation{Name: "gov-ai-exam-services", Version: "1.0.0"}, nil)
	mcp.AddTool(s, &mcp.Tool{Name: "list_doenets_sections", Description: "List public Department of Examinations website sections and clearly identify read, protected lookup, and external-only workflows."}, func(context.Context, *mcp.CallToolRequest, struct{}) (*mcp.CallToolResult, any, error) {
		return nil, map[string]any{"sections": doenets.ListSections()}, nil
	})
	mcp.AddTool(s, &mcp.Tool{Name: "read_doenets_content", Description: "Read current public Department content. section: " + sectionIDs() + ". query searches titles; language en|si|ta; limit defaults to 5, raise only when more items are needed."}, func(ctx context.Context, _ *mcp.CallToolRequest, in struct {
		Section  string `json:"section"`
		Query    string `json:"query,omitempty"`
		Language string `json:"language,omitempty"`
		Limit    int    `json:"limit,omitempty"`
	}) (*mcp.CallToolResult, any, error) {
		if in.Limit == 0 {
			in.Limit = 5
		}
		content, err := doeClient.Read(ctx, in.Section, in.Query, in.Language, in.Limit)
		for i := range content.Items {
			content.Items[i].Summary = excerpt(content.Items[i].Summary)
		}
		return nil, content, err
	})
	mcp.AddTool(s, &mcp.Tool{Name: "list_exam_services", Description: "List examinations currently offered by the official result service. For exact year labels, use get_exam_options."}, func(ctx context.Context, _ *mcp.CallToolRequest, _ struct{}) (*mcp.CallToolResult, any, error) {
		options, err := optionsClient.Cached(ctx)
		if err != nil {
			return nil, nil, err
		}
		return nil, map[string]any{"services": options.Exams}, nil
	})
	mcp.AddTool(s, &mcp.Tool{Name: "get_exam_options", Description: "Official exam names and exact offered year labels. Only needed when they are not already known."}, func(ctx context.Context, _ *mcp.CallToolRequest, _ struct{}) (*mcp.CallToolResult, any, error) {
		options, err := optionsClient.Cached(ctx)
		return nil, options, err
	})
	mcp.AddTool(s, &mcp.Tool{Name: "get_exam_service", Description: "Steps and offered years for exam al, ol or scholarship. Read-only."}, func(ctx context.Context, _ *mcp.CallToolRequest, in struct {
		Exam string `json:"exam"`
	}) (*mcp.CallToolResult, any, error) {
		options, err := optionsClient.Cached(ctx)
		if err != nil {
			return nil, nil, err
		}
		guide, err := services.ExamGuide(in.Exam, options)
		return nil, guide, err
	})
	mcp.AddTool(s, &mcp.Tool{Name: "start_exam_lookup", Description: "Start a results lookup with an exact offered year label and index number (8 digits for ol, otherwise 7). Prefer get_service_form, which keeps the index number out of the conversation."}, func(ctx context.Context, _ *mcp.CallToolRequest, in lookups.Request) (*mcp.CallToolResult, any, error) {
		out, err := worker.Start(ctx, in)
		return nil, out, err
	})
	mcp.AddTool(s, &mcp.Tool{Name: "get_exam_lookup", Description: "Read status of a started lookup. Private candidate details are displayed directly in the app, never returned to the agent."}, func(ctx context.Context, _ *mcp.CallToolRequest, in struct {
		ID string `json:"id"`
	}) (*mcp.CallToolResult, any, error) {
		out, err := worker.Get(ctx, in.ID)
		if err != nil {
			return nil, nil, err
		}
		return nil, map[string]any{"id": out.ID, "status": out.Status, "message": "Lookup status updated. Any private results are available only in the app result card."}, nil
	})
	mcp.AddTool(s, &mcp.Tool{Name: "discover_government_services", Description: "List Sri Lankan government services and identify which have verified live integrations."}, func(context.Context, *mcp.CallToolRequest, struct{}) (*mcp.CallToolResult, any, error) {
		return nil, map[string]any{"services": services.Catalog()}, nil
	})
	mcp.AddTool(s, &mcp.Tool{Name: "plan_service_task", Description: "Give a truthful, non-executing plan for a service task. Unconnected services receive guidance only."}, func(_ context.Context, _ *mcp.CallToolRequest, in struct {
		ServiceID string `json:"serviceId"`
		Task      string `json:"task"`
	}) (*mcp.CallToolResult, any, error) {
		plan, err := services.Plan(in.ServiceID, in.Task)
		return nil, plan, err
	})
	mcp.AddTool(s, &mcp.Tool{Name: "get_service_form", Description: "Return a trusted form ONLY when the user asks for a candidate lookup (serviceId exams; optional exam al|ol|scholarship and exact year label) or to browse services (serviceId doenets). Never for information questions. Never pass protected values."}, func(ctx context.Context, _ *mcp.CallToolRequest, in struct {
		ServiceID string `json:"serviceId"`
		Exam      string `json:"exam,omitempty"`
		Year      string `json:"year,omitempty"`
	}) (*mcp.CallToolResult, any, error) {
		if in.ServiceID == "doenets" {
			return nil, map[string]any{"serviceId": "doenets", "connected": true, "a2ui": doenets.Form()}, nil
		}
		if in.ServiceID != "exams" {
			return nil, map[string]any{"serviceId": in.ServiceID, "connected": false, "actions": []any{}}, nil
		}
		options, err := optionsClient.Cached(ctx)
		if err != nil {
			return nil, nil, err
		}
		form, err := services.PrepareExamLookup(in.Exam, in.Year, options)
		return nil, form, err
	})
	return &Server{MCP: s, Options: optionsClient, Doenets: doeClient, HTTP: mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return s }, &mcp.StreamableHTTPOptions{Stateless: true})}
}

// agentTools is the subset declared to the built-in agent on every model call.
// The omitted tools are covered by the instruction or the UI and stay available
// to external MCP clients.
var agentTools = []string{"get_exam_options", "get_exam_service", "read_doenets_content", "start_exam_lookup", "get_service_form"}

func sectionIDs() string {
	var ids []string
	for _, section := range doenets.ListSections() {
		if section.Mode != "lookup" {
			ids = append(ids, section.ID)
		}
	}
	return strings.Join(ids, ", ")
}

// excerpt bounds one summary in model context; the item URL leads to the rest.
func excerpt(summary string) string {
	const limit = 280
	runes := []rune(summary)
	if len(runes) <= limit {
		return summary
	}
	return string(runes[:limit]) + "…"
}

// NewADKToolset connects ADK to this exact MCP server through the official SDK's in-memory transport.
func (s *Server) NewADKToolset(ctx context.Context) (tool.Toolset, func(), error) {
	clientTransport, serverTransport := mcp.NewInMemoryTransports()
	serveCtx, cancel := context.WithCancel(ctx)
	go func() { _ = s.MCP.Run(serveCtx, serverTransport) }()
	ts, err := mcptoolset.New(mcptoolset.Config{Transport: clientTransport, ToolFilter: tool.StringPredicate(agentTools)})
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
