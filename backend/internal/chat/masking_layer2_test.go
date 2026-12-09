package chat

import (
	"context"
	"errors"
	"strings"
	"testing"

	"google.golang.org/genai"

	"gov-ai/backend/internal/masking"
	"gov-ai/backend/internal/storage"
	"gov-ai/backend/internal/storage/storagetest"
)

type scriptedClassifier struct{ calls []string }

func (s *scriptedClassifier) GenerateJSON(_ context.Context, instruction, text string) (string, error) {
	s.calls = append(s.calls, text)
	if strings.Contains(instruction, `"sensitive"`) {
		return `{"sensitive":true}`, nil
	}
	return `{"values":[{"kind":"name","text":"Nimal Perera"},{"kind":"address","text":"12 Temple Road, Kandy"}]}`, nil
}

func TestLayer2NameAndAddressReachModelOnlyAsPlaceholders(t *testing.T) {
	store, err := storage.Open(storage.Config{DataDir: t.TempDir(), DatabaseURL: storagetest.DatabaseURL(t)})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	m := &scriptedModel{responses: []*genai.Content{genai.NewContentFromText("Noted", genai.RoleModel)}}
	c, err := testClientWithModel(m)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(c.Close)
	cls := &scriptedClassifier{}
	l2, err := masking.WithLayer2(store.Masker(), cls)
	if err != nil {
		t.Fatal(err)
	}
	c.SetMasker(l2)
	ctx := masking.WithScope(t.Context(), masking.Scope{OwnerID: "o1", ChatID: "c1"})
	msgs := []Message{
		{Role: "user", Content: "I am Nimal Perera, 12 Temple Road, Kandy"},
		{Role: "assistant", Content: "Hello"},
		{Role: "user", Content: "Also Nimal Perera, 12 Temple Road, Kandy"},
	}
	if _, err := c.ReplyWithDocumentsLanguage(ctx, msgs, nil, "en"); err != nil {
		t.Fatal(err)
	}
	seen := modelSaw(m)
	for _, raw := range []string{"Nimal", "Perera", "Temple", "Kandy"} {
		if strings.Contains(seen, raw) {
			t.Fatalf("model saw %q:\n%s", raw, seen)
		}
	}
	if !strings.Contains(seen, "⟦pii:name:") || !strings.Contains(seen, "⟦pii:address:") {
		t.Fatalf("placeholders missing:\n%s", seen)
	}
	if len(cls.calls) == 0 {
		t.Fatal("classifier never ran")
	}
	for _, call := range cls.calls {
		if call != msgs[0].Content && call != msgs[2].Content {
			t.Fatalf("classifier got more than the one message: %q", call)
		}
	}
}

func TestLayer2ClassifierErrorRefusesMessage(t *testing.T) {
	store, err := storage.Open(storage.Config{DataDir: t.TempDir(), DatabaseURL: storagetest.DatabaseURL(t)})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	m := &scriptedModel{responses: []*genai.Content{genai.NewContentFromText("never", genai.RoleModel)}}
	c, err := testClientWithModel(m)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(c.Close)
	l2, err := masking.WithLayer2(store.Masker(), failingClassifier{})
	if err != nil {
		t.Fatal(err)
	}
	c.SetMasker(l2)
	ctx := masking.WithScope(t.Context(), masking.Scope{OwnerID: "o1", ChatID: "c1"})
	_, err = c.ReplyWithDocumentsLanguage(ctx, []Message{{Role: "user", Content: "hello"}}, nil, "en")
	if err == nil || len(m.requests) != 0 {
		t.Fatalf("err=%v model calls=%d", err, len(m.requests))
	}
	if !errors.Is(err, ErrPrivacyUnavailable) {
		t.Fatalf("layer 2 failure must be a privacy-check error, got %v", err)
	}
	if strings.Contains(err.Error(), "503") || strings.Contains(strings.ToLower(err.Error()), "provider") {
		t.Fatalf("user-facing error leaks the cause: %v", err)
	}
}

type failingClassifier struct{}

func (failingClassifier) GenerateJSON(context.Context, string, string) (string, error) {
	return "", errors.New("503")
}
