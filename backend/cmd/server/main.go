package main

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"os"
	"regexp"
	"strings"
	"time"

	"gov-ai/backend/internal/chat"
	"gov-ai/backend/internal/lookups"
	"gov-ai/backend/internal/mcpserver"
	"gov-ai/backend/internal/services"
)

func jsonResponse(w http.ResponseWriter, code int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(code)
	if err := json.NewEncoder(w).Encode(value); err != nil {
		log.Print("response write failed")
	}
}

func sameOrigin(r *http.Request) bool {
	origin := r.Header.Get("Origin")
	return origin == "" || origin == "http://"+r.Host || origin == "https://"+r.Host
}

func routes(client *chat.Client, worker *lookups.Client, mcpSvc *mcpserver.Server) http.Handler {
	mux := http.NewServeMux()
	mux.Handle("/mcp", mcpSvc.HTTP)
	mux.Handle("/mcp/", mcpSvc.HTTP)
	mux.HandleFunc("GET /api/health", func(w http.ResponseWriter, r *http.Request) {
		jsonResponse(w, 200, map[string]string{"status": "ok", "mode": client.Mode()})
	})
	mux.HandleFunc("GET /api/services/exams", func(w http.ResponseWriter, r *http.Request) { jsonResponse(w, 200, services.Exams()) })
	mux.HandleFunc("GET /api/services/exams/{exam}", func(w http.ResponseWriter, r *http.Request) {
		g, err := services.ExamGuide(r.PathValue("exam"))
		if err != nil {
			jsonResponse(w, 400, map[string]string{"error": err.Error()})
			return
		}
		jsonResponse(w, 200, g)
	})
	validID := regexp.MustCompile(`^[A-Za-z0-9_-]{16,128}$`)
	lookupSlots := make(chan struct{}, 8)
	enterLookup := func(w http.ResponseWriter) bool {
		select {
		case lookupSlots <- struct{}{}:
			return true
		default:
			jsonResponse(w, 429, map[string]string{"error": "exam lookup service is busy; try again shortly"})
			return false
		}
	}
	idParam := func(r *http.Request) (string, bool) { id := r.PathValue("id"); return id, validID.MatchString(id) }
	writeGuard := func(w http.ResponseWriter, r *http.Request) bool {
		if !sameOrigin(r) {
			jsonResponse(w, 403, map[string]string{"error": "cross-origin request denied"})
			return false
		}
		return true
	}
	mux.HandleFunc("POST /api/lookups", func(w http.ResponseWriter, r *http.Request) {
		if !writeGuard(w, r) {
			return
		}
		var in lookups.Request
		if err := decodeJSON(w, r, 4096, &in); err != nil {
			jsonResponse(w, 400, map[string]string{"error": err.Error()})
			return
		}
		if !enterLookup(w) {
			return
		}
		defer func() { <-lookupSlots }()
		ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
		defer cancel()
		out, err := worker.Start(ctx, in)
		if err != nil {
			lookupError(w, err)
			return
		}
		jsonResponse(w, 200, out)
	})
	mux.HandleFunc("GET /api/lookups/{id}", func(w http.ResponseWriter, r *http.Request) {
		id, ok := idParam(r)
		if !ok {
			jsonResponse(w, 400, map[string]string{"error": "invalid lookup id"})
			return
		}
		if !enterLookup(w) {
			return
		}
		defer func() { <-lookupSlots }()
		ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
		defer cancel()
		out, err := worker.Get(ctx, id)
		if err != nil {
			lookupError(w, err)
			return
		}
		jsonResponse(w, 200, out)
	})
	mux.HandleFunc("GET /api/lookups/{id}/verification", func(w http.ResponseWriter, r *http.Request) {
		id, ok := idParam(r)
		if !ok {
			jsonResponse(w, 400, map[string]string{"error": "invalid lookup id"})
			return
		}
		if !enterLookup(w) {
			return
		}
		defer func() { <-lookupSlots }()
		ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
		defer cancel()
		out, err := worker.Verification(ctx, id)
		if err != nil {
			lookupError(w, err)
			return
		}
		jsonResponse(w, 200, out)
	})
	mux.HandleFunc("POST /api/lookups/{id}/input", func(w http.ResponseWriter, r *http.Request) {
		if !writeGuard(w, r) {
			return
		}
		id, ok := idParam(r)
		if !ok {
			jsonResponse(w, 400, map[string]string{"error": "invalid lookup id"})
			return
		}
		var in lookups.Input
		if err := decodeJSON(w, r, 4096, &in); err != nil {
			jsonResponse(w, 400, map[string]string{"error": err.Error()})
			return
		}
		if !enterLookup(w) {
			return
		}
		defer func() { <-lookupSlots }()
		ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
		defer cancel()
		out, err := worker.Input(ctx, id, in)
		if err != nil {
			lookupError(w, err)
			return
		}
		jsonResponse(w, 200, out)
	})
	mux.HandleFunc("POST /api/lookups/{id}/captcha", func(w http.ResponseWriter, r *http.Request) {
		if !writeGuard(w, r) {
			return
		}
		id, ok := idParam(r)
		if !ok {
			jsonResponse(w, 400, map[string]string{"error": "invalid lookup id"})
			return
		}
		var in struct {
			Token string `json:"token"`
		}
		if err := decodeJSON(w, r, 32<<10, &in); err != nil {
			jsonResponse(w, 400, map[string]string{"error": err.Error()})
			return
		}
		if !enterLookup(w) {
			return
		}
		defer func() { <-lookupSlots }()
		ctx, cancel := context.WithTimeout(r.Context(), 25*time.Second)
		defer cancel()
		out, err := worker.CompleteCaptcha(ctx, id, in.Token)
		if err != nil {
			lookupError(w, err)
			return
		}
		jsonResponse(w, 200, out)
	})
	mux.HandleFunc("DELETE /api/lookups/{id}", func(w http.ResponseWriter, r *http.Request) {
		if !writeGuard(w, r) {
			return
		}
		id, ok := idParam(r)
		if !ok {
			jsonResponse(w, 400, map[string]string{"error": "invalid lookup id"})
			return
		}
		if !enterLookup(w) {
			return
		}
		defer func() { <-lookupSlots }()
		ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
		defer cancel()
		if err := worker.Delete(ctx, id); err != nil {
			lookupError(w, err)
			return
		}
		jsonResponse(w, 200, map[string]string{"status": "deleted"})
	})
	// Bound simultaneous model requests as well as request size and duration.
	slots := make(chan struct{}, 4)
	mux.HandleFunc("POST /api/chat", func(w http.ResponseWriter, r *http.Request) {
		if !sameOrigin(r) {
			jsonResponse(w, 403, map[string]string{"error": "cross-origin request denied"})
			return
		}
		var body struct {
			Messages []chat.Message `json:"messages"`
		}
		r.Body = http.MaxBytesReader(w, r.Body, 64<<10)
		decoder := json.NewDecoder(r.Body)
		decoder.DisallowUnknownFields()
		if err := decoder.Decode(&body); err != nil {
			jsonResponse(w, 400, map[string]string{"error": "invalid or oversized JSON request"})
			return
		}
		if err := decoder.Decode(new(any)); err != io.EOF {
			jsonResponse(w, 400, map[string]string{"error": "send one JSON object"})
			return
		}
		if err := chat.Validate(body.Messages); err != nil {
			jsonResponse(w, 400, map[string]string{"error": err.Error()})
			return
		}
		select {
		case slots <- struct{}{}:
			defer func() { <-slots }()
		default:
			jsonResponse(w, 429, map[string]string{"error": "assistant is busy; try again shortly"})
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 45*time.Second)
		defer cancel()
		answer, lookupID, err := client.ReplyWithLookup(ctx, body.Messages)
		if err != nil {
			log.Print("chat provider request failed; check model configuration and credentials")
			jsonResponse(w, 502, map[string]string{"error": "The AI provider could not respond. Check the server API key, model and quota, then try again."})
			return
		}
		response := map[string]any{"message": answer, "mode": client.Mode()}
		if lookupID != "" {
			response["lookupId"] = lookupID
		}
		jsonResponse(w, 200, response)
	})
	return mux
}

func decodeJSON(w http.ResponseWriter, r *http.Request, limit int64, out any) error {
	r.Body = http.MaxBytesReader(w, r.Body, limit)
	d := json.NewDecoder(r.Body)
	d.DisallowUnknownFields()
	if err := d.Decode(out); err != nil {
		return errors.New("invalid or oversized JSON request")
	}
	if d.Decode(new(any)) != io.EOF {
		return errors.New("send one JSON object")
	}
	return nil
}
func lookupError(w http.ResponseWriter, err error) {
	var lookupErr *lookups.Error
	if errors.As(err, &lookupErr) {
		jsonResponse(w, lookupErr.Status, map[string]string{"error": lookupErr.Message})
		return
	}
	status := 502
	msg := err.Error()
	if strings.HasPrefix(msg, "exam, year or index number is invalid") || strings.HasPrefix(msg, "invalid lookup id") || strings.HasPrefix(msg, "invalid lookup id or input") {
		status = 400
	}
	if strings.Contains(msg, "unavailable") || strings.Contains(msg, "connection refused") || strings.Contains(msg, "dial tcp") {
		status = 503
		msg = "exam lookup worker is unavailable; start the browser adapter on 127.0.0.1:8081"
	}
	jsonResponse(w, status, map[string]string{"error": msg})
}

func main() {
	if mode := os.Getenv("LOOKUP_MODE"); mode != "" && mode != "native" && mode != "browser" {
		log.Fatal("LOOKUP_MODE must be native or browser")
	}
	provider := os.Getenv("AI_PROVIDER")
	key, modelName := os.Getenv("GOOGLE_API_KEY"), os.Getenv("GEMINI_MODEL")
	if provider == "openrouter" {
		key, modelName = os.Getenv("OPENROUTER_API_KEY"), os.Getenv("OPENROUTER_MODEL")
	}
	worker := mcpserver.DefaultWorker()
	mcpSvc := mcpserver.New(worker)
	client, err := chat.NewWithProviderAndMCP(context.Background(), provider, key, modelName, mcpSvc)
	if err != nil {
		log.Fatal("cannot initialize chat client: ", err)
	}
	addr := os.Getenv("ADDR")
	if addr == "" {
		addr = "127.0.0.1:8080"
	}
	server := &http.Server{Addr: addr, Handler: routes(client, worker, mcpSvc), ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 10 * time.Second, WriteTimeout: 55 * time.Second, IdleTimeout: 60 * time.Second}
	log.Printf("Gov AI listening on %s (%s mode)", addr, client.Mode())
	defer client.Close()
	if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		log.Print("HTTP server stopped: ", err)
	}
}
