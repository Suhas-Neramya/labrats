package main

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"os"
	"regexp"
	"slices"
	"strings"
	"time"

	"gov-ai/backend/internal/a2ui"
	"gov-ai/backend/internal/chat"
	"gov-ai/backend/internal/connectors"
	"gov-ai/backend/internal/connectors/contract"
	"gov-ai/backend/internal/connectors/doenets"
	"gov-ai/backend/internal/documents"
	"gov-ai/backend/internal/examoptions"
	"gov-ai/backend/internal/jobs"
	"gov-ai/backend/internal/lookups"
	"gov-ai/backend/internal/masking"
	"gov-ai/backend/internal/mcpserver"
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

// publicOrigins are the browser-facing origins when a proxy (the Cloud Run frontend) forwards
// requests with this service's own Host header. PUBLIC_ORIGIN is a comma-separated list.
var publicOrigins = parseOrigins(os.Getenv("PUBLIC_ORIGIN"))

func parseOrigins(list string) []string {
	var out []string
	for _, o := range strings.Split(list, ",") {
		if o = strings.TrimRight(strings.TrimSpace(o), "/"); o != "" {
			out = append(out, o)
		}
	}
	return out
}

func sameOrigin(r *http.Request) bool {
	origin := r.Header.Get("Origin")
	return origin == "" || origin == "http://"+r.Host || origin == "https://"+r.Host || slices.Contains(publicOrigins, origin)
}

var chatIDRE = regexp.MustCompile(`^[A-Za-z0-9_-]{1,80}$`)

// formSource is the tool source of the form routes: the registry's form
// allowlist, with a started lookup job claimed for the session that submitted
// the form and reduced to what the form route may return.
type formSource struct {
	tools   a2ui.ToolLookup
	manager *jobs.Manager
}

func (f formSource) Tool(name string) (contract.Tool, bool) {
	tool, ok := f.tools.Tool(name)
	if !ok {
		return tool, ok
	}
	inner := tool.Handler
	// A form submit carries the session's owner the way a chat request does, so connectors read it from one place.
	handler := func(ctx context.Context, in map[string]any) (contract.Result, error) {
		return inner(masking.WithScope(ctx, masking.Scope{OwnerID: storage.OwnerID(ctx)}), in)
	}
	tool.Handler = handler
	if name != "doenets_start_exam_lookup" {
		return tool, true
	}
	tool.Handler = func(ctx context.Context, in map[string]any) (contract.Result, error) {
		result, err := handler(ctx, in)
		var lookupErr *lookups.Error
		if errors.As(err, &lookupErr) {
			return result, &a2ui.UserError{Status: lookupErr.Status, Message: lookupErr.Message}
		}
		if err != nil {
			return result, err
		}
		if started, ok := result.Data.(jobs.AgentView); ok {
			if err := f.manager.Claim(ctx, started.ID, storage.OwnerID(ctx)); err != nil {
				return contract.Result{}, errors.New("could not claim the started job")
			}
			result.Data = a2ui.Outcome{Summary: "Lookup started. The user completes human verification in the app.", LookupID: started.ID}
		}
		return result, err
	}
	return tool, true
}

func routes(client *chat.Client, worker *lookups.Client, mcpSvc *mcpserver.Server, store *storage.Store, manager *jobs.Manager) http.Handler {
	mux := http.NewServeMux()
	store.Register(mux)
	client.SetMasker(withLocalModels(store.Masker()))
	layouts := newLayoutStore()
	worker.Layouts = layouts
	mcpSvc.Registry.SetMasker(store.Masker())
	registerSensitiveValues(mux, store.Masker())
	if worker.Options == nil {
		worker.Options = &examoptions.Client{}
	}
	services.Register(mux, worker.Options)
	mcpSvc.Registry.Register(mux)
	doenets.RegisterWithClient(mux, doenets.NewCachedClient(nil))
	documents.Register(mux, store, client.ExtractDocument)
	jobRoutes := &jobs.Routes{Manager: manager, Owner: storage.OwnerID, SameOrigin: sameOrigin, Inputs: map[string]func(json.RawMessage) (any, error){"exams": lookups.ParseInput}}
	jobRoutes.Register(mux)
	forms := formSource{mcpSvc.Registry, manager}
	protected := &a2ui.Protected{Store: a2ui.NewMaskedProtected(store.Masker()), Owner: func(r *http.Request) string { return storage.OwnerID(r.Context()) }}
	formAction := a2ui.FormActionWith(forms, protected)
	formStep := a2ui.FormStepAction(forms)
	protectedPost := a2ui.ProtectedPost(forms, protected)
	mux.HandleFunc("POST /api/protected/{tool}/{field}", func(w http.ResponseWriter, r *http.Request) {
		if !sameOrigin(r) {
			jsonResponse(w, 403, map[string]string{"error": "cross-origin request denied"})
			return
		}
		protectedPost.ServeHTTP(w, r)
	})
	mux.HandleFunc("POST /api/forms/{tool}/steps/{step}", func(w http.ResponseWriter, r *http.Request) {
		if !sameOrigin(r) {
			jsonResponse(w, 403, map[string]string{"error": "cross-origin request denied"})
			return
		}
		formStep.ServeHTTP(w, r)
	})
	mux.HandleFunc("POST /api/forms/{tool}/submit", func(w http.ResponseWriter, r *http.Request) {
		if !sameOrigin(r) {
			jsonResponse(w, 403, map[string]string{"error": "cross-origin request denied"})
			return
		}
		formAction.ServeHTTP(w, r)
	})
	// The deployed backend is reachable from the internet, so it turns the outside MCP endpoint off.
	if os.Getenv("DISABLE_MCP_HTTP") != "1" {
		mux.Handle("/mcp", mcpSvc.HTTP)
		mux.Handle("/mcp/", mcpSvc.HTTP)
	}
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
		if errors.Is(err, chat.ErrPrivacyUnavailable) {
			log.Printf("chat refused: privacy check unavailable (%T)", errors.Unwrap(err))
			jsonResponse(w, 503, map[string]string{"error": chat.ErrPrivacyUnavailable.Error()})
			return
		}
		if err != nil {
			log.Print("chat provider request failed; check model configuration and credentials")
			jsonResponse(w, 502, map[string]string{"error": "The AI provider could not respond. Check the server API key, model and quota, then try again."})
			return
		}
		// A layout waits only when this turn opened a form or started a lookup; otherwise it is dropped.
		if answer.Layout != nil && (len(answer.A2UI) > 0 || answer.LookupID != "") {
			layouts.Hold(storage.OwnerID(r.Context()), answer.Layout)
		} else {
			layouts.Hold(storage.OwnerID(r.Context()), nil)
		}
		response := map[string]any{"message": answer.Message, "mode": client.Mode()}
		if answer.LookupID != "" {
			if err := manager.Claim(r.Context(), answer.LookupID, storage.OwnerID(r.Context())); err != nil {
				log.Print("could not claim the job the agent started")
			} else {
				response["jobId"] = answer.LookupID
			}
		}
		if len(answer.A2UI) > 0 {
			response["a2ui"] = answer.A2UI
		}
		jsonResponse(w, 200, response)
	})
	return jsonErrors(store.SessionMiddleware(mux))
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
	var err error
	dataDir := os.Getenv("DATA_DIR")
	if dataDir == "" {
		dataDir = ".govai-data"
	}
	cfg := storage.Config{DatabaseURL: os.Getenv("DATABASE_URL"), DataDir: dataDir, BlobBucket: os.Getenv("GCS_BUCKET")}
	if v := strings.TrimSpace(os.Getenv("VAULT_KEY")); v != "" {
		if cfg.VaultKey, err = base64.StdEncoding.DecodeString(v); err != nil {
			log.Fatal("VAULT_KEY must be base64 of 32 bytes")
		}
	}
	store, err := storage.Open(cfg)
	if err != nil {
		log.Fatal("cannot initialize private application storage: ", err)
	}
	defer store.Close()
	worker := mcpserver.DefaultWorker()
	manager := jobs.NewManager(store)
	mcpSvc := mcpserver.NewFromRegistry(connectors.Default(connectors.Deps{Lookups: worker, Jobs: manager}))
	client, err := chat.NewWithProviderAndMCP(context.Background(), provider, key, modelName, mcpSvc)
	if err != nil {
		log.Fatal("cannot initialize chat client: ", err)
	}
	addr := os.Getenv("ADDR")
	if addr == "" {
		addr = "127.0.0.1:8080"
	}
	server := &http.Server{Addr: addr, Handler: routes(client, worker, mcpSvc, store, manager), ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 10 * time.Second, WriteTimeout: 55 * time.Second, IdleTimeout: 60 * time.Second}
	log.Printf("Gov AI listening on %s (%s mode)", addr, client.Mode())
	defer client.Close()
	if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		log.Print("HTTP server stopped: ", err)
	}
}
