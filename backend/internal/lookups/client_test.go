package lookups

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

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

func TestWorkerURLMustBeLoopback(t *testing.T) {
	c := &Client{BaseURL: "https://example.com"}
	if _, err := c.Get(context.Background(), "0123456789abcdef0123456789abcdef"); err == nil {
		t.Fatal("allowed non-loopback worker URL")
	}
}
