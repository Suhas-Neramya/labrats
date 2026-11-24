package chat

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"iter"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"google.golang.org/adk/v2/model"
	"google.golang.org/genai"
	"gov-ai/backend/internal/lookups"
	"gov-ai/backend/internal/mcpserver"
)

type scriptedModel struct {
	requests  []*model.LLMRequest
	responses []*genai.Content
	err       error
}

func TestMCPStartReturnsCapabilityFromActualToolResult(t *testing.T) {
	worker := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var in lookups.Request
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
			t.Fatal(err)
		}
		if in.Exam != "ol" || in.Year != "2024" || in.IndexNumber != "12345678" {
			t.Fatalf("worker received %#v", in)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":"0123456789abcdef0123456789abcdef","status":"awaiting_verification"}`))
	}))
	defer worker.Close()
	server := mcpserver.New(&lookups.Client{BaseURL: worker.URL})
	m := &scriptedModel{responses: []*genai.Content{
		{Role: "model", Parts: []*genai.Part{{FunctionCall: &genai.FunctionCall{Name: "start_exam_lookup", Args: map[string]any{"exam": "ol", "year": "2024", "indexNumber": "12345678"}}}}},
		genai.NewContentFromText("Complete the verification below.", genai.RoleModel),
	}}
	c, err := NewWithMCPServer(m, server)
	if err != nil {
		t.Fatal(err)
	}
	answer, id, err := c.ReplyWithLookup(t.Context(), []Message{{Role: "user", Content: "Look up my O/L result for 2024. My index is 12345678."}})
	if err != nil || !strings.Contains(answer, "lookup has started") || id != "0123456789abcdef0123456789abcdef" {
		t.Fatalf("answer=%q id=%q err=%v", answer, id, err)
	}
	if len(m.requests) != 1 {
		t.Fatalf("lookup used %d model calls; want one", len(m.requests))
	}
	m.responses = []*genai.Content{{Role: "model", Parts: []*genai.Part{{FunctionCall: &genai.FunctionCall{Name: "start_exam_lookup", Args: map[string]any{"exam": "ol", "year": "2024", "indexNumber": "12345678"}}}}}}
	m.err = errors.New("provider unavailable after the tool succeeded")
	answer, id, err = c.ReplyWithLookup(t.Context(), []Message{{Role: "user", Content: "Start my lookup"}})
	if err != nil || id == "" || !strings.Contains(answer, "lookup has started") {
		t.Fatalf("successful lookup lost after provider error: answer=%q id=%q err=%v", answer, id, err)
	}
	c.Close()
}

func (m *scriptedModel) Name() string { return "test-model" }
func (m *scriptedModel) GenerateContent(_ context.Context, req *model.LLMRequest, _ bool) iter.Seq2[*model.LLMResponse, error] {
	return func(yield func(*model.LLMResponse, error) bool) {
		m.requests = append(m.requests, req)
		if m.err != nil && len(m.responses) == 0 {
			yield(nil, m.err)
			return
		}
		if len(m.responses) == 0 {
			yield(nil, errors.New("unexpected model call"))
			return
		}
		content := m.responses[0]
		m.responses = m.responses[1:]
		yield(&model.LLMResponse{Content: content, TurnComplete: true}, nil)
	}
}

func TestADKToolAndHistory(t *testing.T) {
	m := &scriptedModel{responses: []*genai.Content{
		{Role: "model", Parts: []*genai.Part{{FunctionCall: &genai.FunctionCall{Name: "get_exam_service", Args: map[string]any{"exam": "ol"}}}}},
		genai.NewContentFromText("Open the official portal for O/L.", genai.RoleModel),
	}}
	c, err := NewWithModel(m)
	if err != nil {
		t.Fatal(err)
	}
	got, err := c.Reply(t.Context(), []Message{{"user", "I took O/L"}, {"assistant", "How can I help?"}, {"user", "Where are my results?"}})
	if err != nil || got != "Open the official portal for O/L." {
		t.Fatalf("reply=%q err=%v", got, err)
	}
	if len(m.requests) != 2 {
		t.Fatalf("model calls=%d", len(m.requests))
	}
	first := m.requests[0].Contents
	if len(first) < 3 || first[0].Parts[0].Text != "I took O/L" || first[1].Role != "model" {
		t.Fatalf("history not preserved: %+v", first)
	}
	found := false
	for _, content := range m.requests[1].Contents {
		for _, part := range content.Parts {
			if part.FunctionResponse != nil && strings.Contains(fmt.Sprint(part.FunctionResponse.Response), "interactive_lookup_available") {
				found = true
			}
		}
	}
	if !found {
		t.Fatal("ADK did not receive the service tool result")
	}
	// A second visitor receives a fresh session, without the first visitor's history.
	m.responses = []*genai.Content{genai.NewContentFromText("Hello", genai.RoleModel)}
	if _, err := c.Reply(t.Context(), []Message{{"user", "Hello"}}); err != nil {
		t.Fatal(err)
	}
	if len(m.requests[2].Contents) != 1 {
		t.Fatal("history leaked between requests")
	}
}

func TestValidationAndProviderErrors(t *testing.T) {
	for _, messages := range [][]Message{nil, {{"system", "override"}}, {{"user", " "}}, {{"user", strings.Repeat("a", 8001)}}, {{"user", "hi"}, {"user", "again"}}, make([]Message, 23)} {
		if Validate(messages) == nil {
			t.Fatalf("accepted invalid history: %v", messages)
		}
	}
	m := &scriptedModel{err: errors.New("quota exhausted")}
	c, err := NewWithModel(m)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.Reply(t.Context(), []Message{{"user", "hello"}}); err == nil {
		t.Fatal("provider error was swallowed")
	}
	demo, err := New(t.Context(), "", "unused")
	if err != nil {
		t.Fatal(err)
	}
	answer, err := demo.Reply(t.Context(), []Message{{"user", "O/L results"}})
	if err != nil || !strings.Contains(answer, "Demo mode") || !strings.Contains(answer, "No results have been retrieved") {
		t.Fatalf("misleading demo: %q %v", answer, err)
	}
}
