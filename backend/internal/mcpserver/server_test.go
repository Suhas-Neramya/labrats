package mcpserver

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"gov-ai/backend/internal/lookups"
)

func TestMCPInitializeListAndCall(t *testing.T) {
	worker := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/lookups" {
			t.Fatalf("worker request %s %s", r.Method, r.URL.Path)
		}
		var in lookups.Request
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
			t.Fatal(err)
		}
		if in.IndexNumber != "1234567" {
			t.Fatalf("index=%q", in.IndexNumber)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":"012345676789abcdef012345676789abcdef","status":"awaiting_verification"}`))
	}))
	defer worker.Close()
	svc := New(&lookups.Client{BaseURL: worker.URL})
	httpServer := httptest.NewServer(svc.HTTP)
	defer httpServer.Close()
	client := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "1"}, nil)
	s, err := client.Connect(t.Context(), &mcp.StreamableClientTransport{Endpoint: httpServer.URL}, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	listed, err := s.ListTools(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(listed.Tools) != 4 {
		t.Fatalf("listed %d tools", len(listed.Tools))
	}
	guide, err := s.CallTool(t.Context(), &mcp.CallToolParams{Name: "get_exam_service", Arguments: map[string]any{"exam": "ol"}})
	if err != nil || guide.IsError {
		t.Fatalf("guide call: %#v %v", guide, err)
	}
	if guide.StructuredContent == nil {
		t.Fatalf("guide missing structured content: %#v", guide)
	}
	started, err := s.CallTool(t.Context(), &mcp.CallToolParams{Name: "start_exam_lookup", Arguments: map[string]any{"exam": "al", "year": "2025", "indexNumber": "1234567"}})
	if err != nil || started.IsError {
		t.Fatalf("start call: %#v %v", started, err)
	}
	if started.StructuredContent == nil {
		t.Fatalf("lookup missing structured content: %#v", started)
	}
}
