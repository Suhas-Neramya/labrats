package mcpserver

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"gov-ai/backend/internal/lookups"
	"gov-ai/backend/internal/testfixtures"
)

func TestMCPInitializeListAndCall(t *testing.T) {
	worker := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			w.Header().Set("Content-Type", "application/json")
			fmtData := `{"id":"012345676789abcdef012345676789abcdef","status":"complete","message":"Candidate private-name","result":{"candidateName":"private-name","exam":"al","year":"2025","subjects":[]},"a2ui":[{"createSurface":{"surfaceId":"exam_result_0123456789abcdef01234567","candidateName":"private-name"}}]}`
			_, _ = w.Write([]byte(fmtData))
			return
		}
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
	svc := New(&lookups.Client{BaseURL: worker.URL, Options: testfixtures.ExamOptionsClient()})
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
	connectorTools := map[string]bool{}
	for _, tool := range svc.Registry.Tools() {
		connectorTools[tool.Name] = true
	}
	if len(listed.Tools) != 7+len(connectorTools) {
		t.Fatalf("listed %d tools, want 7 core tools plus %d connector tools", len(listed.Tools), len(connectorTools))
	}
	core := map[string]bool{"discover_government_services": true, "plan_service_task": true, "get_service_form": true, "show_sensitive_value": true, "get_job_status": true, "describe_result_schema": true, "compose_surface": true}
	toolNames := map[string]bool{}
	for _, item := range listed.Tools {
		toolNames[item.Name] = true
		if !core[item.Name] && !connectorTools[item.Name] {
			t.Fatalf("tool %q is neither a core tool nor a registered connector tool", item.Name)
		}
		if item.Name == "get_service_form" {
			schema, _ := json.Marshal(item.InputSchema)
			if !strings.Contains(string(schema), `"serviceId"`) || !strings.Contains(string(schema), `"exam"`) || !strings.Contains(string(schema), `"year"`) || strings.Contains(string(schema), `"indexNumber"`) {
				t.Fatalf("form tool exposes unexpected input schema: %s", schema)
			}
		}
	}
	for name := range core {
		if !toolNames[name] {
			t.Fatalf("core tool %s missing: %v", name, toolNames)
		}
	}
	if !toolNames["doenets_list_sections"] || !toolNames["doenets_read_content"] {
		t.Fatalf("DoE tools missing: %v", toolNames)
	}
	sections, err := s.CallTool(t.Context(), &mcp.CallToolParams{Name: "doenets_list_sections"})
	if err != nil || sections.IsError || sections.StructuredContent == nil {
		t.Fatalf("DoE section catalog: %#v %v", sections, err)
	}
	external, err := s.CallTool(t.Context(), &mcp.CallToolParams{Name: "doenets_read_content", Arguments: map[string]any{"section": "tellcommissioner"}})
	if err != nil || external.IsError || external.StructuredContent == nil {
		t.Fatalf("DoE external-only response: %#v %v", external, err)
	}
	guide, err := s.CallTool(t.Context(), &mcp.CallToolParams{Name: "doenets_get_exam_service", Arguments: map[string]any{"exam": "ol"}})
	if err != nil || guide.IsError {
		t.Fatalf("guide call: %#v %v", guide, err)
	}
	if guide.StructuredContent == nil {
		t.Fatalf("guide missing structured content: %#v", guide)
	}
	discovery, err := s.CallTool(t.Context(), &mcp.CallToolParams{Name: "discover_government_services"})
	if err != nil || discovery.IsError {
		t.Fatalf("discovery: %#v %v", discovery, err)
	}
	discovery, err = s.CallTool(t.Context(), &mcp.CallToolParams{Name: "discover_government_services", Arguments: map[string]any{"need": "my O/L exam results"}})
	if err != nil || discovery.IsError {
		t.Fatalf("discovery by need: %#v %v", discovery, err)
	}
	var found struct {
		Services []struct {
			ID          string `json:"id"`
			Connected   bool   `json:"connected"`
			OfficialURL string `json:"officialUrl"`
		} `json:"services"`
	}
	raw, _ := json.Marshal(discovery.StructuredContent)
	if err := json.Unmarshal(raw, &found); err != nil || len(found.Services) == 0 || found.Services[0].ID != "exams" || !found.Services[0].Connected {
		t.Fatalf("exam results need should find the connected exams service first: %s", raw)
	}
	// Passports stay guidance-only in the PoC, so this holds as connectors are added.
	discovery, err = s.CallTool(t.Context(), &mcp.CallToolParams{Name: "discover_government_services", Arguments: map[string]any{"need": "passport appointment", "category": "travel"}})
	raw, _ = json.Marshal(discovery.StructuredContent)
	if err != nil || discovery.IsError || json.Unmarshal(raw, &found) != nil || len(found.Services) == 0 || found.Services[0].ID != "passport-appointments" || found.Services[0].Connected || found.Services[0].OfficialURL == "" {
		t.Fatalf("passport need should return guidance with an official link: %s %v", raw, err)
	}
	plan, err := s.CallTool(t.Context(), &mcp.CallToolParams{Name: "plan_service_task", Arguments: map[string]any{"serviceId": "exams", "task": "check my results"}})
	if err != nil || plan.IsError || !strings.Contains(fmt.Sprint(plan.StructuredContent), "Complete the official portal's human verification.") {
		t.Fatalf("exam plan should come from connector metadata: %#v %v", plan, err)
	}
	shown, err := s.CallTool(t.Context(), &mcp.CallToolParams{Name: "show_sensitive_value", Arguments: map[string]any{"handle": "x"}})
	if err != nil || !shown.IsError {
		t.Fatalf("show_sensitive_value must report that it is not available yet: %#v %v", shown, err)
	}
	form, err := s.CallTool(t.Context(), &mcp.CallToolParams{Name: "get_service_form", Arguments: map[string]any{"serviceId": "exams"}})
	if err != nil || form.IsError || form.StructuredContent == nil {
		t.Fatalf("trusted form: %#v %v", form, err)
	}
	form, err = s.CallTool(t.Context(), &mcp.CallToolParams{Name: "get_service_form", Arguments: map[string]any{"serviceId": "exams", "exam": "al", "year": "2025"}})
	if err != nil || form.IsError || form.StructuredContent == nil {
		t.Fatalf("contextual trusted form: %#v %v", form, err)
	}
	formJSON, _ := json.Marshal(form.StructuredContent)
	if !strings.Contains(string(formJSON), `"missingFields":["indexNumber"]`) || regexp.MustCompile(`"indexNumber":"[^"]`).Match(formJSON) {
		t.Fatalf("contextual form metadata/model invalid: %s", formJSON)
	}
	invalidForm, invalidErr := s.CallTool(t.Context(), &mcp.CallToolParams{Name: "get_service_form", Arguments: map[string]any{"serviceId": "exams", "exam": "ol", "year": "2025"}})
	if invalidErr != nil || invalidForm.IsError || invalidForm.StructuredContent == nil {
		t.Fatalf("mismatching year should produce a notice and official choices: %#v %v", invalidForm, invalidErr)
	}
	form, err = s.CallTool(t.Context(), &mcp.CallToolParams{Name: "get_service_form", Arguments: map[string]any{"serviceId": "ird"}})
	if err != nil || form.IsError {
		t.Fatalf("unconnected form metadata: %#v %v", form, err)
	}
	form, err = s.CallTool(t.Context(), &mcp.CallToolParams{Name: "get_service_form", Arguments: map[string]any{"serviceId": "doenets"}})
	if err != nil || form.IsError || form.StructuredContent == nil {
		t.Fatalf("Department services form: %#v %v", form, err)
	}
	formJSON, _ = json.Marshal(form.StructuredContent)
	if !strings.Contains(string(formJSON), "doenets_services_") || !strings.Contains(string(formJSON), "readDoenetsService") {
		t.Fatalf("Department form missing A2UI service browser: %s", formJSON)
	}
	started, err := s.CallTool(t.Context(), &mcp.CallToolParams{Name: "doenets_start_exam_lookup", Arguments: map[string]any{"exam": "al", "year": "2025", "indexNumber": "1234567"}})
	if err != nil || started.IsError {
		t.Fatalf("start call: %#v %v", started, err)
	}
	var job struct {
		ID     string `json:"id"`
		Status string `json:"status"`
	}
	raw, _ = json.Marshal(started.StructuredContent)
	if err := json.Unmarshal(raw, &job); err != nil || job.Status != "needs_input" || len(job.ID) < 16 {
		t.Fatalf("lookup should start as a job waiting on the user: %s", raw)
	}
	status, err := s.CallTool(t.Context(), &mcp.CallToolParams{Name: "get_job_status", Arguments: map[string]any{"id": job.ID}})
	if err != nil || status.IsError || !strings.Contains(fmt.Sprint(status.StructuredContent), "done") {
		t.Fatalf("status: %v %v", status, err)
	}
	encoded, _ := json.Marshal(status)
	if strings.Contains(string(encoded), "private-name") || strings.Contains(string(encoded), "candidateName") || strings.Contains(string(encoded), `"a2ui"`) || strings.Contains(string(encoded), "exam_result_") {
		t.Fatal("private results leaked to model tool")
	}
	if started.StructuredContent == nil {
		t.Fatalf("lookup missing structured content: %#v", started)
	}
}
