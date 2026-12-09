package chat

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestProviderSelection(t *testing.T) {
	for _, provider := range []string{"", "gemini", "openrouter"} {
		c, err := NewWithProvider(t.Context(), provider, "", "")
		if err != nil || c.Mode() != "demo" {
			t.Fatalf("provider %q: %v %v", provider, c, err)
		}
	}
	if _, err := NewWithProvider(t.Context(), "typo", "", ""); err == nil {
		t.Fatal("accepted unknown provider")
	}
}

func TestOpenRouterToolAndHistory(t *testing.T) {
	original := http.DefaultTransport
	t.Cleanup(func() { http.DefaultTransport = original })
	calls := 0
	http.DefaultTransport = roundTripFunc(func(r *http.Request) (*http.Response, error) {
		if r.URL.String() == "https://result.doenets.lk/result/service/examDetails" {
			body := `{"desAlResult":"G.C.E.(A/L) EXAMINATION-(After Rescrutiny)","yearAlResult":"2025","desOlResult":"G.C.E. (O/L) EXAMINATION(After Rescrutiny)","yearOlResult":"2025(2026)","desGvResult":"Grade 5 Scholarship Examination-(After Appeals)","yearGvResult":"2026"}`
			return &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": {"application/json"}}, Body: io.NopCloser(strings.NewReader(body)), Request: r}, nil
		}
		calls++
		if r.URL.String() != "https://openrouter.ai/api/v1/chat/completions" || r.Header.Get("Authorization") != "Bearer test-key" {
			t.Errorf("incorrect endpoint or authentication")
		}
		var body struct {
			Model    string           `json:"model"`
			Messages []map[string]any `json:"messages"`
			Tools    []any            `json:"tools"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Fatal(err)
		}
		if body.Model != "test/model" || len(body.Tools) == 0 {
			t.Errorf("model or exam tool missing: %+v", body)
		}
		payload := `{"id":"reply","choices":[{"index":0,"finish_reason":"tool_calls","message":{"role":"assistant","tool_calls":[{"id":"call_1","type":"function","function":{"name":"doenets_get_exam_service","arguments":"{\"exam\":\"ol\"}"}}]}}]}`
		if calls == 1 {
			data, _ := json.Marshal(body.Messages)
			if !strings.Contains(string(data), "I took O/L") || !strings.Contains(string(data), "How can I help?") {
				t.Error("history missing")
			}
		} else {
			found := false
			for _, m := range body.Messages {
				if m["role"] == "tool" && m["tool_call_id"] == "call_1" && strings.Contains(fmt.Sprint(m["content"]), "interactive_lookup_available") {
					found = true
				}
			}
			if !found {
				t.Error("exam tool response missing")
			}
			payload = `{"id":"reply","choices":[{"index":0,"finish_reason":"stop","message":{"role":"assistant","content":"Open the official portal for O/L."}}]}`
		}
		return &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": {"application/json"}}, Body: io.NopCloser(strings.NewReader(payload)), Request: r}, nil
	})
	c, err := NewWithProvider(t.Context(), "openrouter", "test-key", "test/model")
	if err != nil {
		t.Fatal(err)
	}
	if c.Mode() != "openrouter" {
		t.Fatalf("mode=%q", c.Mode())
	}
	answer, err := c.Reply(t.Context(), []Message{{"user", "I took O/L"}, {"assistant", "How can I help?"}, {"user", "Where are my results?"}})
	if err != nil || answer != "Open the official portal for O/L." || calls != 2 {
		t.Fatalf("answer=%q calls=%d err=%v", answer, calls, err)
	}
}
