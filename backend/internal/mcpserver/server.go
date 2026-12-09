package mcpserver

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"google.golang.org/adk/v2/tool"
	"google.golang.org/adk/v2/tool/mcptoolset"
	"gov-ai/backend/internal/a2ui"
	"gov-ai/backend/internal/doenets"
	"gov-ai/backend/internal/examoptions"
	"gov-ai/backend/internal/lookups"
	"gov-ai/backend/internal/services"
)

type Server struct {
	MCP  *mcp.Server
	HTTP http.Handler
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
	mcp.AddTool(s, &mcp.Tool{Name: "read_doenets_content", Description: "Read current public Department of Examinations content from the verified official site. Supports published news, calendar, downloads, past papers, reports, statistics, notices and services. Never submits forms or performs candidate-result searches."}, func(ctx context.Context, _ *mcp.CallToolRequest, in struct {
		Section  string `json:"section"`
		Query    string `json:"query,omitempty"`
		Language string `json:"language,omitempty"`
		Limit    int    `json:"limit,omitempty"`
	}) (*mcp.CallToolResult, any, error) {
		content, err := doeClient.Read(ctx, in.Section, in.Query, in.Language, in.Limit)
		return nil, content, err
	})
	mcp.AddTool(s, &mcp.Tool{Name: "list_exam_services", Description: "List examinations currently offered by the official result service. For exact year labels, use get_exam_options."}, func(ctx context.Context, _ *mcp.CallToolRequest, _ struct{}) (*mcp.CallToolResult, any, error) {
		options, err := optionsClient.Fetch(ctx)
		if err != nil {
			return nil, nil, err
		}
		return nil, map[string]any{"services": options.Exams}, nil
	})
	mcp.AddTool(s, &mcp.Tool{Name: "get_exam_options", Description: "Fetch the current official exam names and exact offered year labels from the Department of Examinations. Use to answer availability questions. This is read-only and does not start a candidate lookup."}, func(ctx context.Context, _ *mcp.CallToolRequest, _ struct{}) (*mcp.CallToolResult, any, error) {
		options, err := optionsClient.Fetch(ctx)
		return nil, options, err
	})
	mcp.AddTool(s, &mcp.Tool{Name: "get_exam_service", Description: "Read examination guidance and currently offered official year labels for al, ol or scholarship. Use for information questions; does not start a lookup or show a form."}, func(ctx context.Context, _ *mcp.CallToolRequest, in struct {
		Exam string `json:"exam"`
	}) (*mcp.CallToolResult, any, error) {
		options, err := optionsClient.Fetch(ctx)
		if err != nil {
			return nil, nil, err
		}
		guide, err := services.ExamGuide(in.Exam, options)
		return nil, guide, err
	})
	mcp.AddTool(s, &mcp.Tool{Name: "start_exam_lookup", Description: "Start a results lookup on the fixed Department of Examinations portal. Requires an exact official offered year label and numeric index number (8 digits for O/L; 7 for A/L or scholarship). Never use passwords or NICs. The user completes human verification in the chat UI."}, func(ctx context.Context, _ *mcp.CallToolRequest, in lookups.Request) (*mcp.CallToolResult, any, error) {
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
	mcp.AddTool(s, &mcp.Tool{Name: "describe_result_schema", Description: "Describe the SHAPE of a verified examination result: data paths, types, meanings and the layout components you may use. It contains no values. Call it before compose_surface."}, func(context.Context, *mcp.CallToolRequest, struct{}) (*mcp.CallToolResult, any, error) {
		return nil, a2ui.ResultSchema(), nil
	})
	mcp.AddTool(s, &mcp.Tool{Name: "compose_surface", Description: "Design the layout of the examination result card the user will see after their lookup. Send a flat A2UI component tree (root: Column id \"root\") using Column, Row, Card, List, Divider and Text only. Show data only through {\"@path\": ...} bindings listed by describe_result_schema; literal text is for short labels and headings. You never see result values: the server fills the layout with the verified result when the lookup completes, and falls back to the standard layout if the tree is invalid. Call it before opening the lookup form, at most once per lookup, and only when a custom layout helps the user (for example emphasising grades or a compact summary)."}, func(_ context.Context, _ *mcp.CallToolRequest, in struct {
		Components []map[string]any `json:"components" jsonschema:"flat component list"`
	}) (*mcp.CallToolResult, any, error) {
		encoded, err := json.Marshal(map[string]any{"components": in.Components})
		if err == nil {
			_, err = a2ui.ParseLayout(encoded)
		}
		if err != nil {
			return nil, map[string]any{"accepted": false, "error": err.Error(), "note": "The standard layout will be used unless you send a corrected tree."}, nil
		}
		return nil, map[string]any{"accepted": true, "layout": map[string]any{"components": in.Components}, "note": "Layout accepted. It will be filled with the verified result in the app; you will not see the values."}, nil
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
	mcp.AddTool(s, &mcp.Tool{Name: "get_service_form", Description: "Return a trusted A2UI form ONLY after the user requests a candidate lookup, an explicit form, or service browsing. Do not call to answer information questions. For serviceId exams, optional exam id (al, ol, scholarship) and exact official year label are public context only. The first stage asks only for an official exam choice; after the user selects it, the next stage shows the exam's official year labels. A mismatching year is left blank with a notice. The requiredFields, missingFields and availableYears metadata describe the form. Never pass protected values. Use serviceId doenets only to browse public services/news/resources."}, func(ctx context.Context, _ *mcp.CallToolRequest, in struct {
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
		options, err := optionsClient.Fetch(ctx)
		if err != nil {
			return nil, nil, err
		}
		form, err := services.PrepareExamLookup(in.Exam, in.Year, options)
		return nil, form, err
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
	optionsClient := &examoptions.Client{}
	if os.Getenv("LOOKUP_MODE") != "browser" {
		worker := lookups.NewNativeClient()
		worker.Options = optionsClient
		return worker
	}
	return &lookups.Client{BaseURL: "http://127.0.0.1:8081", HTTP: &http.Client{Timeout: 12 * time.Second}, Options: optionsClient}
}
