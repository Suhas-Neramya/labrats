package router

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"gov-ai/backend/internal/lookups"
	"gov-ai/backend/internal/testfixtures"
)

func TestStartRoutesOnlyConnectedExams(t *testing.T) {
	called := false
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		called = true
		_, _ = w.Write([]byte(`{"id":"012345676789abcdef012345676789abcdef","status":"awaiting_verification"}`))
	}))
	defer srv.Close()
	r := New(&lookups.Client{BaseURL: srv.URL, Options: testfixtures.ExamOptionsClient()})
	out, err := r.Start(context.Background(), "exams", lookups.Request{Exam: "al", Year: "2025", IndexNumber: "1234567"})
	if err != nil || out.Status != "awaiting_verification" || !called {
		t.Fatalf("exam route: %+v %v called=%v", out, err, called)
	}
	called = false
	if _, err = r.Start(context.Background(), "ird", lookups.Request{}); err == nil || called {
		t.Fatalf("unconnected route invoked worker: called=%v err=%v", called, err)
	}
}
