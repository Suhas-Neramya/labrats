package chat

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"google.golang.org/genai"

	"gov-ai/backend/internal/masking"
	"gov-ai/backend/internal/storage"
	"gov-ai/backend/internal/storage/storagetest"
)

// benchExample is one message of the PII benchmark test set (synthetic; tools/pii-bench/data/test.jsonl).
// Spans are in code points.
type benchExample struct {
	ID    string `json:"id"`
	Lang  string `json:"lang"`
	Text  string `json:"text"`
	Spans []struct {
		Start, End int
		Type       string
	} `json:"spans"`
	ContainsPII bool `json:"contains_pii"`
}

func loadBench(t *testing.T) []benchExample {
	t.Helper()
	f, err := os.Open("../../../tools/pii-bench/data/test.jsonl")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	var out []benchExample
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 1<<20), 1<<20)
	for sc.Scan() {
		var e benchExample
		if err := json.Unmarshal(sc.Bytes(), &e); err != nil {
			t.Fatal(err)
		}
		out = append(out, e)
	}
	return out
}

// benchRuntime stands in for the local models: the gate fires on messages the set labels sensitive, and the
// extractor returns the labelled names, addresses and dates of birth. Layer 1 has to find the ID formats itself,
// so the test covers the union and not just the fake.
type benchRuntime struct{ byText map[string]benchExample }

func (b benchRuntime) Score(_ context.Context, text string) (float64, error) {
	if b.byText[text].ContainsPII {
		return 1, nil
	}
	return 0, nil
}

func (b benchRuntime) Extract(_ context.Context, text string) ([]masking.Span, error) {
	var out []masking.Span
	runes := []rune(text)
	for _, s := range b.byText[text].Spans {
		switch s.Type {
		case "PERSON", "ADDRESS", "DOB":
			out = append(out, masking.Span{Start: len(string(runes[:s.Start])), End: len(string(runes[:s.End])), Label: map[string]string{"PERSON": "PERSON", "ADDRESS": "ADDRESS", "DOB": "DATE"}[s.Type]})
		}
	}
	return out, nil
}

func localClient(t *testing.T, m *scriptedModel, gate masking.Gate, ext masking.Extractor) *Client {
	t.Helper()
	store, err := storage.Open(storage.Config{DataDir: t.TempDir(), DatabaseURL: storagetest.DatabaseURL(t)})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	c, err := testClientWithModel(m)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(c.Close)
	l2, err := masking.WithLocalModels(store.Masker(), gate, ext, masking.DefaultGateThreshold)
	if err != nil {
		t.Fatal(err)
	}
	c.SetMasker(l2)
	return c
}

// withoutPlaceholders drops ⟦pii:kind:id⟧ tokens, whose random hex ids can hold any short digit string.
func withoutPlaceholders(s string) string {
	for {
		i := strings.Index(s, "⟦pii:")
		if i < 0 {
			return s
		}
		j := strings.Index(s[i:], "⟧")
		if j < 0 {
			return s
		}
		s = s[:i] + s[i+j+len("⟧"):]
	}
}

func TestModelRequestHoldsNoRawValuesFromTheBenchmarkSet(t *testing.T) {
	examples := loadBench(t)
	rt := benchRuntime{byText: map[string]benchExample{}}
	for _, e := range examples {
		rt.byText[e.Text] = e
	}
	m := &scriptedModel{}
	c := localClient(t, m, rt, rt)
	ctx := masking.WithScope(t.Context(), masking.Scope{OwnerID: "o1", ChatID: "c1"})
	checked := 0
	for _, e := range examples {
		if !e.ContainsPII {
			continue
		}
		m.requests, m.responses = nil, []*genai.Content{genai.NewContentFromText("Noted", genai.RoleModel)}
		if _, err := c.ReplyWithDocumentsLanguage(ctx, []Message{{Role: "user", Content: e.Text}}, nil, "en"); err != nil {
			t.Fatalf("%s: %v", e.ID, err)
		}
		seen := withoutPlaceholders(modelSaw(m))
		runes := []rune(e.Text)
		for _, s := range e.Spans {
			if raw := string(runes[s.Start:s.End]); strings.Contains(seen, raw) {
				t.Fatalf("%s (%s): model saw %s %q in %q", e.ID, e.Lang, s.Type, raw, e.Text)
			}
		}
		checked++
	}
	if checked < 100 {
		t.Fatalf("only %d sensitive examples checked", checked)
	}
}

func TestModelRequestKeepsCleanBenchmarkMessagesIntact(t *testing.T) {
	examples := loadBench(t)
	rt := benchRuntime{byText: map[string]benchExample{}}
	for _, e := range examples {
		rt.byText[e.Text] = e
	}
	m := &scriptedModel{}
	c := localClient(t, m, rt, rt)
	ctx := masking.WithScope(t.Context(), masking.Scope{OwnerID: "o1", ChatID: "c1"})
	for _, e := range examples {
		if e.ContainsPII {
			continue
		}
		m.requests, m.responses = nil, []*genai.Content{genai.NewContentFromText("Noted", genai.RoleModel)}
		if _, err := c.ReplyWithDocumentsLanguage(ctx, []Message{{Role: "user", Content: e.Text}}, nil, "en"); err != nil {
			t.Fatalf("%s: %v", e.ID, err)
		}
		if seen := modelSaw(m); !strings.Contains(seen, e.Text) {
			t.Fatalf("%s: a clean message was changed: %q", e.ID, e.Text)
		}
	}
}

func TestUploadedDocumentTextIsMaskedByTheLocalModels(t *testing.T) {
	text := "Applicant: Nimal Perera, 12 Temple Road, Kandy."
	rt := benchRuntime{byText: map[string]benchExample{text: {Text: text, ContainsPII: true, Spans: []struct {
		Start, End int
		Type       string
	}{{11, 23, "PERSON"}, {25, 46, "ADDRESS"}}}}}
	m := &scriptedModel{responses: []*genai.Content{genai.NewContentFromText("Noted", genai.RoleModel)}}
	c := localClient(t, m, rt, rt)
	ctx := masking.WithScope(t.Context(), masking.Scope{OwnerID: "o1", ChatID: "c1"})
	docs := []DocumentContext{{ID: "d1", Name: "form.txt", Text: text}}
	if _, err := c.ReplyWithDocumentsLanguage(ctx, []Message{{Role: "user", Content: "Summarise my form"}}, docs, "en"); err != nil {
		t.Fatal(err)
	}
	seen := modelSaw(m)
	for _, raw := range []string{"Nimal", "Perera", "Temple", "Kandy"} {
		if strings.Contains(seen, raw) {
			t.Fatalf("model saw %q:\n%s", raw, seen)
		}
	}
}

// Fail closed: whatever goes wrong with the local models, the message is refused and no model call is made.
func TestLocalModelFailureRefusesTheMessage(t *testing.T) {
	down := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusServiceUnavailable) }))
	defer down.Close()
	slow := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { time.Sleep(300 * time.Millisecond) }))
	defer slow.Close()
	mk := func(url string, timeout time.Duration) *masking.Sidecar {
		s, err := masking.NewSidecar(url, timeout)
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	unreachable := mk("http://127.0.0.1:1", time.Second)
	for name, s := range map[string]*masking.Sidecar{
		"unreachable":     unreachable,
		"not ready (503)": mk(down.URL, time.Second),
		"timeout":         mk(slow.URL, 50*time.Millisecond),
	} {
		t.Run(name, func(t *testing.T) {
			m := &scriptedModel{responses: []*genai.Content{genai.NewContentFromText("never", genai.RoleModel)}}
			c := localClient(t, m, s, s)
			ctx := masking.WithScope(t.Context(), masking.Scope{OwnerID: "o1", ChatID: "c1"})
			_, err := c.ReplyWithDocumentsLanguage(ctx, []Message{{Role: "user", Content: "hello"}}, nil, "en")
			if !errors.Is(err, ErrPrivacyUnavailable) || len(m.requests) != 0 {
				t.Fatalf("err=%v model calls=%d", err, len(m.requests))
			}
			if !strings.Contains(err.Error(), "Privacy check is unavailable") {
				t.Fatalf("message=%q", err)
			}
		})
	}
}
