package jobs

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"time"
)

// Routes are the jobs HTTP API. The UI drives every job through it; answers to
// human steps arrive here and go straight to the flow.
type Routes struct {
	Manager *Manager
	// Owner returns the request's owner ID.
	Owner func(context.Context) string
	// SameOrigin guards writes.
	SameOrigin func(*http.Request) bool
	// Inputs validates and decodes a service's start input from the request body.
	Inputs map[string]func(json.RawMessage) (any, error)
	slots  chan struct{}
}

// Register adds the routes. At most 8 job requests run at once.
func (h *Routes) Register(mux *http.ServeMux) {
	h.slots = make(chan struct{}, 8)
	mux.HandleFunc("POST /api/jobs", h.write(h.start))
	mux.HandleFunc("GET /api/jobs/{id}", h.owned(func(w http.ResponseWriter, r *http.Request, id string) {
		h.reply(w, func(ctx context.Context) (any, error) { return h.Manager.Get(ctx, id) }, r, 15*time.Second)
	}))
	mux.HandleFunc("GET /api/jobs/{id}/step/image", h.owned(func(w http.ResponseWriter, r *http.Request, id string) {
		h.reply(w, func(ctx context.Context) (any, error) { return h.Manager.Image(ctx, id) }, r, 15*time.Second)
	}))
	mux.HandleFunc("POST /api/jobs/{id}/step", h.write(h.owned(func(w http.ResponseWriter, r *http.Request, id string) {
		var a Answer
		if err := decode(w, r, 32<<10, &a); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		h.reply(w, func(ctx context.Context) (any, error) { return h.Manager.Answer(ctx, id, a) }, r, 25*time.Second)
	})))
	mux.HandleFunc("DELETE /api/jobs/{id}", h.write(h.owned(func(w http.ResponseWriter, r *http.Request, id string) {
		h.reply(w, func(ctx context.Context) (any, error) {
			return map[string]string{"status": "deleted"}, h.Manager.Cancel(ctx, id)
		}, r, 15*time.Second)
	})))
}

func (h *Routes) start(w http.ResponseWriter, r *http.Request) {
	var in struct {
		ServiceID string          `json:"serviceId"`
		Input     json.RawMessage `json:"input"`
	}
	if err := decode(w, r, 4096, &in); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	parse, ok := h.Inputs[in.ServiceID]
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "This service cannot run jobs."})
		return
	}
	input, err := parse(in.Input)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	h.reply(w, func(ctx context.Context) (any, error) {
		return h.Manager.Start(ctx, h.Owner(r.Context()), in.ServiceID, input)
	}, r, 15*time.Second)
}

func (h *Routes) write(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !h.SameOrigin(r) {
			writeJSON(w, http.StatusForbidden, map[string]string{"error": "cross-origin request denied"})
			return
		}
		next(w, r)
	}
}

func (h *Routes) owned(next func(http.ResponseWriter, *http.Request, string)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id := r.PathValue("id")
		if !ValidID(id) {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "Invalid job id."})
			return
		}
		if err := h.Manager.Owned(r.Context(), id, h.Owner(r.Context())); err != nil {
			fail(w, err)
			return
		}
		next(w, r, id)
	}
}

func (h *Routes) reply(w http.ResponseWriter, call func(context.Context) (any, error), r *http.Request, limit time.Duration) {
	select {
	case h.slots <- struct{}{}:
		defer func() { <-h.slots }()
	default:
		writeJSON(w, http.StatusTooManyRequests, map[string]string{"error": "The service is busy. Try again shortly."})
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), limit)
	defer cancel()
	out, err := call(ctx)
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func fail(w http.ResponseWriter, err error) {
	var status interface{ HTTPStatus() int }
	if errors.As(err, &status) {
		writeJSON(w, status.HTTPStatus(), map[string]string{"error": err.Error()})
		return
	}
	// Errors may come from flows; log the type of failure, never answers or inputs.
	log.Print("job request failed")
	writeJSON(w, http.StatusBadGateway, map[string]string{"error": "The official service could not be reached. Try again shortly."})
}

func decode(w http.ResponseWriter, r *http.Request, limit int64, out any) error {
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

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
