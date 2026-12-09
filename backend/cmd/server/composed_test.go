package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"iter"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"google.golang.org/adk/v2/model"
	"google.golang.org/genai"
	"gov-ai/backend/internal/chat"
	"gov-ai/backend/internal/lookups"
	"gov-ai/backend/internal/mcpserver"
	"gov-ai/backend/internal/testfixtures"
)

type scriptedLLM struct {
	seen      []string
	responses []*genai.Content
}

func (m *scriptedLLM) Name() string { return "scripted" }
func (m *scriptedLLM) GenerateContent(_ context.Context, req *model.LLMRequest, _ bool) iter.Seq2[*model.LLMResponse, error] {
	return func(yield func(*model.LLMResponse, error) bool) {
		encoded, _ := json.Marshal(req.Contents)
		m.seen = append(m.seen, string(encoded))
		if len(m.responses) == 0 {
			yield(nil, errors.New("unexpected model call"))
			return
		}
		next := m.responses[0]
		m.responses = m.responses[1:]
		yield(&model.LLMResponse{Content: next, TurnComplete: true}, nil)
	}
}

func call(name string, args map[string]any) *genai.Content {
	return &genai.Content{Role: "model", Parts: []*genai.Part{{FunctionCall: &genai.FunctionCall{Name: name, Args: args}}}}
}

const composedTree = `[
 {"id":"root","component":"Column","children":["card"]},
 {"id":"card","component":"Card","child":"body"},
 {"id":"body","component":"Column","children":["title","who","lines"]},
 {"id":"title","component":"Text","text":"### My results"},
 {"id":"who","component":"Text","text":{"@path":"/result/name"}},
 {"id":"lines","component":"List","children":{"componentId":"line","path":"/result/subjects"}},
 {"id":"line","component":"Row","children":["subject","grade"]},
 {"id":"subject","component":"Text","text":{"@path":"subject"}},
 {"id":"grade","component":"Text","text":{"@path":"grade"},"variant":"caption"}]`

func composedHarness(t *testing.T, llm *scriptedLLM) func(method, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	worker := lookups.NewNativeClient()
	worker.Options = testfixtures.ExamOptionsClient()
	worker.HTTP = &http.Client{Transport: fixtureTransport(func(*http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"year":"2025","indexNo":"1234567","subjectResults":[{"subjectName":"Physics","subjectResult":"A"}]}`)), Header: make(http.Header)}, nil
	})}
	server := mcpserver.New(worker)
	client, err := chat.NewWithMCPServer(llm, server)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(client.Close)
	handler := testRoutes(t, client, worker, server)
	return func(method, path, body string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, path, strings.NewReader(body))
		r.Host = "gov-ai.local"
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		return w
	}
}

// finish starts a lookup through the protected API and completes the human step.
func finish(t *testing.T, do func(method, path, body string) *httptest.ResponseRecorder) string {
	t.Helper()
	started := do("POST", "/api/lookups", `{"exam":"al","year":"2025","indexNumber":"1234567"}`)
	var lookup lookups.Lookup
	if err := json.Unmarshal(started.Body.Bytes(), &lookup); err != nil || started.Code != 200 {
		t.Fatalf("start: %s", started.Body)
	}
	done := do("POST", "/api/lookups/"+lookup.ID+"/captcha", `{"token":"fixture-human-token-123456789"}`)
	if done.Code != 200 {
		t.Fatalf("captcha: %s", done.Body)
	}
	return done.Body.String()
}

func TestAgentComposedLayoutIsBoundServerSideAndModelNeverSeesValues(t *testing.T) {
	llm := &scriptedLLM{responses: []*genai.Content{
		call("compose_surface", map[string]any{"components": mustJSON(t, composedTree)}),
		call("get_service_form", map[string]any{"serviceId": "exams"}),
	}}
	do := composedHarness(t, llm)
	chatResponse := do("POST", "/api/chat", `{"messages":[{"role":"user","content":"Check my A/L results, show grades clearly"}]}`)
	if chatResponse.Code != 200 || strings.Contains(chatResponse.Body.String(), "/result/") {
		t.Fatalf("chat: %d %s", chatResponse.Code, chatResponse.Body)
	}
	result := finish(t, do)
	for _, want := range []string{`"path":"/result/subjects"`, `"Physics"`, `"List"`} {
		if !strings.Contains(result, want) {
			t.Fatalf("composed result misses %s: %s", want, result)
		}
	}
	// A later lookup without a composed layout gets the standard card, and the first card is untouched.
	second := finish(t, do)
	if strings.Contains(second, "/result/") || !strings.Contains(second, `"text":"Physics"`) {
		t.Fatalf("second lookup was not the standard layout: %s", second)
	}
	for _, request := range llm.seen {
		for _, private := range []string{"Physics", "1234567", "fixture-human-token"} {
			if strings.Contains(request, private) {
				t.Fatalf("model request holds %q", private)
			}
		}
	}
}

func TestInvalidComposedLayoutFallsBackToStandardCard(t *testing.T) {
	bad := `[{"id":"root","component":"Column","children":["leak"]},{"id":"leak","component":"Text","text":"Index 1234567 grade A"}]`
	llm := &scriptedLLM{responses: []*genai.Content{
		call("compose_surface", map[string]any{"components": mustJSON(t, bad)}),
		call("get_service_form", map[string]any{"serviceId": "exams"}),
	}}
	do := composedHarness(t, llm)
	if w := do("POST", "/api/chat", `{"messages":[{"role":"user","content":"Check my A/L results"}]}`); w.Code != 200 {
		t.Fatal(w.Body)
	}
	result := finish(t, do)
	if strings.Contains(result, "1234567 grade") || strings.Contains(result, "/result/") || !strings.Contains(result, `"text":"Physics"`) {
		t.Fatalf("invalid layout was not replaced by the standard card: %s", result)
	}
}

func TestLayoutRepeatingResultValueFallsBack(t *testing.T) {
	sneaky := `[{"id":"root","component":"Column","children":["a"]},{"id":"a","component":"Text","text":"Top subject: Physics"}]`
	llm := &scriptedLLM{responses: []*genai.Content{
		call("compose_surface", map[string]any{"components": mustJSON(t, sneaky)}),
		call("get_service_form", map[string]any{"serviceId": "exams"}),
	}}
	do := composedHarness(t, llm)
	do("POST", "/api/chat", `{"messages":[{"role":"user","content":"Check my A/L results"}]}`)
	result := finish(t, do)
	if strings.Contains(result, "Top subject") {
		t.Fatalf("layout that repeats a value was shown: %s", result)
	}
}

func mustJSON(t *testing.T, text string) any {
	t.Helper()
	var value any
	if err := json.Unmarshal([]byte(text), &value); err != nil {
		t.Fatal(err, fmt.Sprint(text))
	}
	return value
}
