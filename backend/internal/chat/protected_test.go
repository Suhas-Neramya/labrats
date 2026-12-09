package chat

import (
	"context"
	"encoding/json"
	"fmt"
	"gov-ai/backend/internal/connectors/contract"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/jsonschema-go/jsonschema"
	"google.golang.org/genai"

	"gov-ai/backend/internal/a2ui"
	"gov-ai/backend/internal/storage"
	"gov-ai/backend/internal/storage/storagetest"
)

type oneFormTool struct{ tool contract.Tool }

func (o oneFormTool) Tool(name string) (contract.Tool, bool) { return o.tool, name == o.tool.Name }

// A password and an NIC typed into a generated form go to the protected-post
// route and the form action; what the chat then holds is the action's note.
// No model request, with or without that note, contains either value or its handle.
func TestProtectedFormValuesNeverReachModelRequests(t *testing.T) {
	const nic, password = "199012345678", "correct-horse-battery"
	var schema jsonschema.Schema
	if err := json.Unmarshal([]byte(`{"type":"object","properties":{"nic":{"type":"string","x-govai-protected":"sensitive"},"password":{"type":"string","x-govai-protected":"secret"}},"required":["nic","password"]}`), &schema); err != nil {
		t.Fatal(err)
	}
	var received map[string]any
	tools := oneFormTool{contract.Tool{Name: "demo_login", InputSchema: &schema, Handler: func(_ context.Context, in map[string]any) (contract.Result, error) {
		received = in
		return contract.Result{Data: a2ui.Outcome{Summary: "Signed in."}}, nil
	}}}
	stored, err := storage.Open(storage.Config{DataDir: t.TempDir(), DatabaseURL: storagetest.DatabaseURL(t)})
	if err != nil {
		t.Fatal(err)
	}
	defer stored.Close()
	store := a2ui.NewMaskedProtected(stored.Masker())
	kit := &a2ui.Protected{Store: store, Owner: func(*http.Request) string { return "owner-1" }}
	send := func(h http.Handler, path, body string) string {
		r := httptest.NewRequest("POST", path, strings.NewReader(body))
		r.SetPathValue("tool", "demo_login")
		r.SetPathValue("field", strings.TrimPrefix(path[strings.LastIndex(path, "/"):], "/"))
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w.Body.String()
	}
	post := a2ui.ProtectedPost(tools, kit)
	handle := func(field, value string) string {
		var out struct{ Handle string }
		_ = json.Unmarshal([]byte(send(post, "/api/protected/demo_login/"+field, fmt.Sprintf(`{"value":%q}`, value))), &out)
		return out.Handle
	}
	hNIC, hPW := handle("nic", nic), handle("password", password)
	var out struct{ Note string }
	_ = json.Unmarshal([]byte(send(a2ui.FormActionWith(tools, kit), "/api/forms/demo_login/submit", `{"values":{"nic":"`+hNIC+`","password":"`+hPW+`"}}`)), &out)
	if received["nic"] != nic || received["password"] != password || out.Note == "" {
		t.Fatalf("connector input %v note %q", received, out.Note)
	}

	m := &scriptedModel{responses: []*genai.Content{genai.NewContentFromText("Done.", genai.RoleModel)}}
	c, err := testClientWithModel(m)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	if _, err := c.Reply(t.Context(), []Message{{Role: "user", Content: out.Note}}); err != nil {
		t.Fatal(err)
	}
	if len(m.requests) == 0 {
		t.Fatal("expected a model request")
	}
	for _, req := range m.requests {
		raw, _ := json.Marshal(req.Contents)
		for _, secret := range []string{nic, password, hNIC, hPW} {
			if strings.Contains(string(raw), secret) {
				t.Fatalf("model request contains a protected value or handle")
			}
		}
	}
}
