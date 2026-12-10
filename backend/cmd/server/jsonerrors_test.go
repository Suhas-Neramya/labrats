package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestAPIErrorsAreJSON(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/api/down", func(w http.ResponseWriter, _ *http.Request) { http.Error(w, "session unavailable", 500) })
	mux.HandleFunc("GET /api/only-get", func(w http.ResponseWriter, _ *http.Request) {})
	mux.HandleFunc("/api/ok", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusConflict)
		_, _ = w.Write([]byte(`{"error":"Lookup expired."}`))
	})
	mux.HandleFunc("/mcp", func(w http.ResponseWriter, _ *http.Request) { http.Error(w, "plain", 400) })
	handler := jsonErrors(mux)
	for _, c := range []struct {
		method, path string
		status       int
		message      string
	}{
		{"GET", "/api/down", 500, "The service is temporarily unavailable. Please try again shortly."},
		{"GET", "/api/missing", 404, "This page or service is not available."},
		{"POST", "/api/only-get", 405, "This request is not allowed here."},
		{"GET", "/api/ok", 409, "Lookup expired."},
	} {
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, httptest.NewRequest(c.method, c.path, nil))
		var body map[string]string
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil || rec.Code != c.status || body["error"] != c.message || rec.Header().Get("Content-Type") != "application/json" {
			t.Errorf("%s %s: %d %q %v", c.method, c.path, rec.Code, rec.Body.String(), err)
		}
	}
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest("GET", "/mcp", nil))
	if rec.Body.String() != "plain\n" {
		t.Errorf("non-API paths must stay untouched, got %q", rec.Body.String())
	}
}
