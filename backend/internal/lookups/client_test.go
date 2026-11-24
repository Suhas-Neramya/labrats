package lookups

import (
	"context"
	"errors"
	"gov-ai/backend/internal/examoptions"
	"net/http"
	"net/http/httptest"
	"testing"
)

type failedMetadataTransport struct{}

func (failedMetadataTransport) RoundTrip(*http.Request) (*http.Response, error) {
	return nil, errors.New("fixture metadata failure")
}

func TestValidationPrecedesWorkerRequests(t *testing.T) {
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		_, _ = w.Write([]byte(`{"id":"0123456789abcdef0123456789abcdef","status":"loading"}`))
	}))
	defer srv.Close()
	c := &Client{BaseURL: srv.URL}
	for _, in := range []Request{{Exam: "bad", Year: "2025", IndexNumber: "123"}, {Exam: "al", Year: "20x5", IndexNumber: "123"}, {Exam: "ol", Year: "2025", IndexNumber: ""}} {
		if _, err := c.Start(context.Background(), in); err == nil {
			t.Fatalf("accepted %#v", in)
		}
	}
	if _, err := c.Input(context.Background(), "../../escape", Input{Type: "click", X: 0, Y: 0}); err == nil {
		t.Fatal("accepted malformed capability id")
	}
	if calls != 0 {
		t.Fatalf("invalid input reached worker %d times", calls)
	}
}

func TestMetadataFailurePreventsLookupCreation(t *testing.T) {
	client := NewNativeClient()
	client.Options = &examoptions.Client{HTTP: &http.Client{Transport: failedMetadataTransport{}}}
	_, err := client.Start(context.Background(), Request{Exam: "al", Year: "2025", IndexNumber: "1234567"})
	var lookupErr *Error
	if !errors.As(err, &lookupErr) || lookupErr.Status != http.StatusServiceUnavailable {
		t.Fatalf("metadata error=%v; want 503", err)
	}
	if len(client.native.entries) != 0 {
		t.Fatal("allocated CAPTCHA before official metadata was available")
	}
}

func TestWorkerURLMustBeLoopback(t *testing.T) {
	c := &Client{BaseURL: "https://example.com"}
	if _, err := c.Get(context.Background(), "0123456789abcdef0123456789abcdef"); err == nil {
		t.Fatal("allowed non-loopback worker URL")
	}
}
