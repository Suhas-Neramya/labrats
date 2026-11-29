package chat

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"

	"google.golang.org/adk/v2/model"
	"google.golang.org/genai"
	"gov-ai/backend/internal/doenets"
	"gov-ai/backend/internal/lookups"
	"gov-ai/backend/internal/mcpserver"
	"gov-ai/backend/internal/testfixtures"
)

// payloadBytes is what a request costs: instruction, tool declarations and
// contents. Tokens are roughly bytes/4 for English; only ratios are asserted.
func payloadBytes(t *testing.T, requests []*model.LLMRequest) int {
	t.Helper()
	total := 0
	for _, request := range requests {
		for _, part := range []any{request.Config.SystemInstruction, request.Config.Tools, request.Contents} {
			raw, err := json.Marshal(part)
			if err != nil {
				t.Fatal(err)
			}
			total += len(raw)
		}
	}
	return total
}

func call(name string, args map[string]any) *genai.Content {
	return &genai.Content{Role: "model", Parts: []*genai.Part{{FunctionCall: &genai.FunctionCall{Name: name, Args: args}}}}
}

func newsFixture() *doenets.Client {
	var rows []string
	for i := range 20 {
		rows = append(rows, fmt.Sprintf(`{"title":{"en":"Notice %d about the examination timetable"},"description":{"en":%q},"readMoreLink":"/news/%d","created_date":"2026-11-01"}`, i, strings.Repeat("Details of the published notice. ", 25), i))
	}
	body := `{"resources":[` + strings.Join(rows, ",") + `]}`
	return doenets.NewClient(&http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(body)), Request: r}, nil
	})})
}

func TestModelPayloadBudget(t *testing.T) {
	long := []Message{}
	for i := range 10 {
		long = append(long, Message{"user", fmt.Sprintf("Question %d about exams?", i)}, Message{"assistant", strings.Repeat("A detailed answer about examinations. ", 30)})
	}
	long = append(long, Message{"user", "And the next step?"})
	text := func() *genai.Content { return genai.NewContentFromText("Answer.", genai.RoleModel) }
	for _, tc := range []struct {
		name      string
		messages  []Message
		responses []*genai.Content
		maxBytes  int
	}{
		{"greeting", []Message{{"user", "Hello"}}, []*genai.Content{text()}, 5500},
		{"exam years", []Message{{"user", "Which years can I check?"}}, []*genai.Content{call("get_exam_options", map[string]any{}), text()}, 11500},
		{"news", []Message{{"user", "Latest news?"}}, []*genai.Content{call("read_doenets_content", map[string]any{"section": "news"}), text()}, 13500},
		{"long chat", long, []*genai.Content{text()}, 10500},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := &scriptedModel{responses: tc.responses}
			c, err := NewWithMCPServer(m, mcpserver.New(&lookups.Client{Options: testfixtures.ExamOptionsClient()}, newsFixture()))
			if err != nil {
				t.Fatal(err)
			}
			defer c.Close()
			if _, err := c.ReplyWithDocumentsLanguage(t.Context(), tc.messages, nil, "en"); err != nil {
				t.Fatal(err)
			}
			got := payloadBytes(t, m.requests)
			t.Logf("calls=%d bytes=%d approx_tokens=%d", len(m.requests), got, got/4)
			if got > tc.maxBytes {
				t.Errorf("payload %d bytes exceeds budget %d", got, tc.maxBytes)
			}
		})
	}
}

func TestIdenticalPublicQuestionCostsNoModelCall(t *testing.T) {
	m := &scriptedModel{responses: []*genai.Content{genai.NewContentFromText("First.", genai.RoleModel)}}
	c, err := testClientWithModel(m)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	for _, question := range []string{"How can I check A/L results?", "  how can I  check a/l results? "} {
		got, err := c.Reply(t.Context(), []Message{{"user", question}})
		if err != nil || got != "First." {
			t.Fatalf("%q: %q %v", question, got, err)
		}
	}
	if len(m.requests) != 1 {
		t.Fatalf("model calls=%d, want 1", len(m.requests))
	}
	// Another language is a different answer.
	m.responses = []*genai.Content{genai.NewContentFromText("Second.", genai.RoleModel)}
	got, err := c.ReplyWithDocumentsLanguage(t.Context(), []Message{{"user", "How can I check A/L results?"}}, nil, "si")
	if err != nil || got.Message != "Second." {
		t.Fatalf("language shared a cached answer: %+v %v", got, err)
	}
}

func TestPrivateContextualAndFailedRepliesAreNotCached(t *testing.T) {
	for _, question := range []string{"my index is 1234567", "NIC 123 456 789V", "mail me a@b.lk", strings.Repeat("x", 201)} {
		if _, ok := replyKey([]Message{{"user", question}}, nil, "en"); ok {
			t.Errorf("cacheable: %q", question)
		}
	}
	if _, ok := replyKey([]Message{{"user", "Hi"}}, []DocumentContext{{ID: "d"}}, "en"); ok {
		t.Error("document answer cacheable")
	}
	if _, ok := replyKey([]Message{{"user", "a"}, {"assistant", "b"}, {"user", "c"}}, nil, "en"); ok {
		t.Error("contextual answer cacheable")
	}
	m := &scriptedModel{}
	c, err := testClientWithModel(m)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	for range 2 {
		m.responses = []*genai.Content{call("get_exam_service", map[string]any{"exam": "unknown"}), genai.NewContentFromText("Unavailable.", genai.RoleModel)}
		if _, err := c.Reply(t.Context(), []Message{{"user", "Guide please"}}); err != nil {
			t.Fatal(err)
		}
	}
	if len(m.requests) != 4 {
		t.Fatalf("tool failure was cached: calls=%d", len(m.requests))
	}
}

func TestRecentHistoryKeepsWholeNewestExchanges(t *testing.T) {
	big := strings.Repeat("x", 3000)
	history := []Message{{"user", "old"}, {"assistant", big}, {"user", "mid"}, {"assistant", big}, {"user", "new"}, {"assistant", "ok"}}
	if got := recentHistory(history); len(got) != 4 || got[0].Content != "mid" {
		t.Fatalf("history: %d", len(got))
	}
	if got := recentHistory([]Message{{"user", "q"}, {"assistant", strings.Repeat("x", 8000)}}); len(got) != 2 {
		t.Fatal("latest exchange dropped")
	}
	if len(recentHistory(nil)) != 0 {
		t.Fatal("empty history")
	}
}
