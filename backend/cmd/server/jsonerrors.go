package main

import (
	"encoding/json"
	"net/http"
	"strings"
)

// jsonErrors makes every error from /api/ a JSON {"error": ...} body, so the
// browser never has to parse text such as "session unavailable" or "404 page not found".
func jsonErrors(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasPrefix(r.URL.Path, "/api/") {
			next.ServeHTTP(w, r)
			return
		}
		next.ServeHTTP(&errorWriter{ResponseWriter: w}, r)
	})
}

type errorWriter struct {
	http.ResponseWriter
	replaced bool
}

func (w *errorWriter) WriteHeader(code int) {
	if code >= 400 && !strings.HasPrefix(w.Header().Get("Content-Type"), "application/json") {
		w.replaced = true
		header := w.Header()
		header.Set("Content-Type", "application/json")
		header.Set("Cache-Control", "no-store")
		header.Del("Content-Length")
		w.ResponseWriter.WriteHeader(code)
		_ = json.NewEncoder(w.ResponseWriter).Encode(map[string]string{"error": errorText(code)})
		return
	}
	w.ResponseWriter.WriteHeader(code)
}

func (w *errorWriter) Write(b []byte) (int, error) {
	if w.replaced {
		return len(b), nil
	}
	return w.ResponseWriter.Write(b)
}

func (w *errorWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }

func errorText(code int) string {
	switch {
	case code == http.StatusNotFound:
		return "This page or service is not available."
	case code == http.StatusMethodNotAllowed:
		return "This request is not allowed here."
	case code == http.StatusRequestEntityTooLarge:
		return "That request is too large."
	case code >= 500:
		return "The service is temporarily unavailable. Please try again shortly."
	}
	return "The request could not be completed."
}
