package main

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/jsonschema-go/jsonschema"

	"gov-ai/backend/internal/a2ui"
	"gov-ai/backend/internal/chat"
	"gov-ai/backend/internal/lookups"
	"gov-ai/backend/internal/mcpserver"
)

type oneTool struct{ tool a2ui.Tool }

func (o oneTool) Tool(name string) (a2ui.Tool, bool) { return o.tool, name == o.tool.Name }

// A submitted form reaches the tool through the real routes (session, origin
// guard) and never goes through the chat client.
func TestFormSubmitRunsToolThroughRoutesWithoutTheChatModel(t *testing.T) {
	var schema jsonschema.Schema
	if err := json.Unmarshal([]byte(`{"type":"object","properties":{"indexNumber":{"type":"string","pattern":"^\\d{7}$","x-govai-protected":"sensitive"}},"required":["indexNumber"]}`), &schema); err != nil {
		t.Fatal(err)
	}
	var got map[string]any
	previous := formTools
	formTools = oneTool{a2ui.Tool{Name: "demo_lookup", InputSchema: &schema, Handler: func(_ context.Context, in map[string]any) (a2ui.Result, error) {
		got = in
		return a2ui.Result{Summary: "Lookup started."}, nil
	}}}
	t.Cleanup(func() { formTools = previous })
	client, err := chat.New(t.Context(), "", "unused")
	if err != nil {
		t.Fatal(err)
	}
	worker := lookups.NewNativeClient()
	handler := testRoutes(t, client, worker, mcpserver.New(worker))
	call := func(origin, path string) *httptest.ResponseRecorder {
		r := httptest.NewRequest("POST", path, strings.NewReader(`{"values":{"indexNumber":"1234567"}}`))
		r.Host = "gov-ai.local"
		if origin != "" {
			r.Header.Set("Origin", origin)
		}
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		return w
	}
	ok := call("http://gov-ai.local", "/api/forms/demo_lookup/submit")
	if ok.Code != 200 || got["indexNumber"] != "1234567" || !strings.Contains(ok.Body.String(), "Lookup started.") || strings.Contains(ok.Body.String(), "1234567") {
		t.Fatalf("submit: %d %s input=%v", ok.Code, ok.Body, got)
	}
	got = nil
	if denied := call("https://evil.example", "/api/forms/demo_lookup/submit"); denied.Code != 403 || got != nil {
		t.Fatalf("cross-origin submit must be denied before the tool runs: %d", denied.Code)
	}
	if missing := call("http://gov-ai.local", "/api/forms/other_tool/submit"); missing.Code != 404 {
		t.Fatalf("unknown tool: %d", missing.Code)
	}
}
