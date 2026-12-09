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
	"sync"
	"time"

	"gov-ai/backend/internal/a2ui"
	"gov-ai/backend/internal/chat"
	"gov-ai/backend/internal/documents"
	"gov-ai/backend/internal/doenets"
	"gov-ai/backend/internal/examoptions"
	"gov-ai/backend/internal/lookups"
	"gov-ai/backend/internal/masking"
	"gov-ai/backend/internal/mcpserver"
	"gov-ai/backend/internal/router"
	"gov-ai/backend/internal/services"
	"gov-ai/backend/internal/storage"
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

var chatIDRE = regexp.MustCompile(`^[A-Za-z0-9_-]{1,80}$`)

func routes(client *chat.Client, worker *lookups.Client, mcpSvc *mcpserver.Server, store *storage.Store) http.Handler {
	mux := http.NewServeMux()
	store.Register(mux)
	client.SetMasker(store.Masker())
	if worker.Options == nil {
		worker.Options = &examoptions.Client{}
	}
	services.Register(mux, worker.Options)
	doenets.RegisterWithClient(mux, doenets.NewCachedClient(nil))
	documents.Register(mux, store, client.ExtractDocument)
	integration := router.New(worker)
	type lookupOwner struct {
		owner   string
		expires time.Time
		layout  *a2ui.Layout
	}
	// A layout the agent composed waits for its owner's next lookup, then
	// belongs to that lookup alone. A newer layout replaces an unused one.
	type pendingLayout struct {
		layout  *a2ui.Layout
		expires time.Time
	}
	pending := make(map[string]pendingLayout)
	var ownershipMu sync.Mutex
	ownership := make(map[string]lookupOwner)
	sweep := func() { // callers hold ownershipMu
		for key, record := range ownership {
			if time.Now().After(record.expires) {
				delete(ownership, key)
			}
		}
		for key, wait := range pending {
			if time.Now().After(wait.expires) {
				delete(pending, key)
			}
		}
	}
	rememberLookup := func(r *http.Request, id string) {
		ownershipMu.Lock()
		defer ownershipMu.Unlock()
		sweep()
		owner := storage.OwnerID(r.Context())
		record := lookupOwner{owner: owner, expires: time.Now().Add(10 * time.Minute)}
		if wait, ok := pending[owner]; ok && time.Now().Before(wait.expires) {
			record.layout = wait.layout
		}
		delete(pending, owner)
		ownership[id] = record
	}
	holdLayout := func(r *http.Request, layout *a2ui.Layout) {
		ownershipMu.Lock()
		defer ownershipMu.Unlock()
		sweep()
		if layout == nil {
			delete(pending, storage.OwnerID(r.Context()))
			return
		}
		pending[storage.OwnerID(r.Context())] = pendingLayout{layout, time.Now().Add(10 * time.Minute)}
	}
	surface := func(id string, out lookups.Lookup) lookups.Lookup {
		ownershipMu.Lock()
		layout := ownership[id].layout
		ownershipMu.Unlock()
		return out.WithComposedSurface(layout)
	}
	mux.Handle("/mcp", mcpSvc.HTTP)
	mux.Handle("/mcp/", mcpSvc.HTTP)
	mux.HandleFunc("GET /api/health", func(w http.ResponseWriter, r *http.Request) {
		jsonResponse(w, 200, map[string]string{"status": "ok", "mode": client.Mode()})
	})
	mux.HandleFunc("GET /api/services/exams", func(w http.ResponseWriter, r *http.Request) {
		options, err := worker.Options.Cached(r.Context())
		if err != nil {
			jsonResponse(w, http.StatusServiceUnavailable, map[string]string{"error": "official examination options are unavailable"})
			return
		}
		jsonResponse(w, http.StatusOK, options.Exams)
	})
	for _, exam := range services.Exams() {
		mux.HandleFunc("GET /api/services/exams/"+exam.ID, func(w http.ResponseWriter, r *http.Request) {
			options, err := worker.Options.Cached(r.Context())
			if err != nil {
				jsonResponse(w, http.StatusServiceUnavailable, map[string]string{"error": "official examination options are unavailable"})
				return
			}
			g, err := services.ExamGuide(exam.ID, options)
			if err != nil {
				jsonResponse(w, 400, map[string]string{"error": err.Error()})
				return
			}
			jsonResponse(w, 200, g)
		})
	}

	validID := regexp.MustCompile(`^[A-Za-z0-9_-]{16,128}$`)
	lookupSlots := make(chan struct{}, 8)
	enterLookup := func(w http.ResponseWriter) bool {
		select {
		case lookupSlots <- struct{}{}:
			return true
		default:
			log.Print("exam lookup service busy; request rejected")
			jsonResponse(w, 429, map[string]string{"error": "exam lookup service is busy; try again shortly"})
			return false
		}
	}
	idParam := func(w http.ResponseWriter, r *http.Request) (string, bool) {
		id := r.PathValue("id")
		if !validID.MatchString(id) {
			log.Printf("invalid lookup id: %q", id)
			jsonResponse(w, 400, map[string]string{"error": "invalid lookup id"})
			return "", false
		}
		ownershipMu.Lock()
		record, ok := ownership[id]
		ownershipMu.Unlock()
		if !ok || record.owner != storage.OwnerID(r.Context()) || time.Now().After(record.expires) {
			log.Printf("lookup not found or expired: %s", id)
			jsonResponse(w, 404, map[string]string{"error": "Lookup expired or was closed. Start a new lookup."})
			return "", false
		}
		return id, true
	}
	writeGuard := func(w http.ResponseWriter, r *http.Request) bool {
		if !sameOrigin(r) {
			log.Printf("cross-origin request denied: %s %s", r.Method, r.URL.Path)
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
		out, err := integration.Start(ctx, "exams", in)
		if err != nil {
			log.Printf("exam lookup start failed: %v", err)
			lookupError(w, err)
			return
		}
		rememberLookup(r, out.ID)

		log.Printf("exam lookup started: %s", out.ID)
		jsonResponse(w, 200, surface(out.ID, out))
	})
	mux.HandleFunc("GET /api/lookups/{id}", func(w http.ResponseWriter, r *http.Request) {
		id, ok := idParam(w, r)
		if !ok {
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
		jsonResponse(w, 200, surface(id, out))
	})
	mux.HandleFunc("GET /api/lookups/{id}/verification", func(w http.ResponseWriter, r *http.Request) {
		id, ok := idParam(w, r)
		if !ok {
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
		id, ok := idParam(w, r)
		if !ok {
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
		jsonResponse(w, 200, surface(id, out))
	})
	mux.HandleFunc("POST /api/lookups/{id}/captcha", func(w http.ResponseWriter, r *http.Request) {
		if !writeGuard(w, r) {
			return
		}
		id, ok := idParam(w, r)
		if !ok {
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
		jsonResponse(w, 200, surface(id, out))
	})
	mux.HandleFunc("DELETE /api/lookups/{id}", func(w http.ResponseWriter, r *http.Request) {
		if !writeGuard(w, r) {
			return
		}
		id, ok := idParam(w, r)
		if !ok {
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
		ownershipMu.Lock()
		delete(ownership, id)
		ownershipMu.Unlock()
		log.Printf("lookup deleted: %s", id)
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
			Messages    []chat.Message `json:"messages"`
			DocumentIDs []string       `json:"documentIds,omitempty"`
			Language    string         `json:"language,omitempty"`
			ChatID      string         `json:"chatId,omitempty"`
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
		if !chatIDRE.MatchString(body.ChatID) {
			jsonResponse(w, 400, map[string]string{"error": "invalid chat id"})
			return
		}
		if body.Language == "" {
			body.Language = "en"
		}
		if body.Language != "en" && body.Language != "si" && body.Language != "ta" {
			jsonResponse(w, 400, map[string]string{"error": "language must be en, si, or ta"})
			return
		}
		log.Printf("chat request received (%d messages)", len(body.Messages))
		if len(body.DocumentIDs) > 3 {
			jsonResponse(w, 400, map[string]string{"error": "Attach at most three documents."})
			return
		}
		var contexts []chat.DocumentContext
		totalText := 0
		for _, id := range body.DocumentIDs {
			doc, _, err := store.GetDocument(r.Context(), storage.OwnerID(r.Context()), id)
			if err != nil {
				jsonResponse(w, 404, map[string]string{"error": "An attached document is unavailable for this session."})
				return
			}
			totalText += len(doc.Text)
			if totalText > 50000 {
				jsonResponse(w, 400, map[string]string{"error": "Selected document text exceeds the 50,000 byte context limit."})
				return
			}
			contexts = append(contexts, chat.DocumentContext{ID: doc.ID, Name: doc.Name, Text: doc.Text})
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
		ctx = masking.WithScope(ctx, masking.Scope{OwnerID: storage.OwnerID(r.Context()), ChatID: body.ChatID})
		answer, err := client.ReplyWithDocumentsLanguage(ctx, body.Messages, contexts, body.Language)
		if err != nil {
			log.Print("chat provider request failed; check model configuration and credentials")
			jsonResponse(w, 502, map[string]string{"error": "The AI provider could not respond. Check the server API key, model and quota, then try again."})
			return
		}
		response := map[string]any{"message": answer.Message, "mode": client.Mode()}
		// A layout waits only when this turn opened a form or started a lookup; otherwise it is dropped.
		if answer.Layout != nil && (len(answer.A2UI) > 0 || answer.LookupID != "") {
			holdLayout(r, answer.Layout)
		} else {
			holdLayout(r, nil)
		}
		if answer.LookupID != "" {
			rememberLookup(r, answer.LookupID)
			response["lookupId"] = answer.LookupID
		}
		if len(answer.A2UI) > 0 {
			response["a2ui"] = answer.A2UI
		}
		jsonResponse(w, 200, response)
	})
	return store.SessionMiddleware(mux)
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
	log.Printf("exam lookup error: %v", err)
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
	log.SetFlags(log.Lshortfile)
	if mode := os.Getenv("LOOKUP_MODE"); mode != "" && mode != "native" && mode != "browser" {
		log.Fatal("LOOKUP_MODE must be native or browser")
	}
	provider := os.Getenv("AI_PROVIDER")
	key, modelName := os.Getenv("GOOGLE_API_KEY"), os.Getenv("GEMINI_MODEL")
	if provider == "openrouter" {
		key, modelName = os.Getenv("OPENROUTER_API_KEY"), os.Getenv("OPENROUTER_MODEL")
	}
	dataDir := os.Getenv("DATA_DIR")
	if dataDir == "" {
		dataDir = ".govai-data"
	}
	store, err := storage.Open(dataDir)
	if err != nil {
		log.Fatal("cannot initialize private application storage: ", err)
	}
	defer store.Close()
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
	server := &http.Server{Addr: addr, Handler: routes(client, worker, mcpSvc, store), ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 10 * time.Second, WriteTimeout: 55 * time.Second, IdleTimeout: 60 * time.Second}
	log.Printf("Gov AI listening on %s (%s mode)", addr, client.Mode())
	defer client.Close()
	if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		log.Print("HTTP server stopped: ", err)
	}
}
