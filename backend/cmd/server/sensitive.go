package main

import (
	"errors"
	"net/http"
	"regexp"
	"sync"
	"time"

	"gov-ai/backend/internal/masking"
	"gov-ai/backend/internal/storage"
)

const (
	resolveBurst   = 30 // requests per owner per window; one page load needs one
	resolveWindow  = time.Minute
	resolveMaxIDs  = 50
	resolveMaxBody = 8 << 10
)

var handleRE = regexp.MustCompile(`^⟦pii:[a-z_]+:[0-9a-f]{32}⟧$`)

// ownerLimiter is a fixed-window counter per owner, held in memory.
type ownerLimiter struct {
	mu      sync.Mutex
	windows map[string]*struct {
		start time.Time
		n     int
	}
}

func (l *ownerLimiter) allow(owner string, now time.Time) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.windows == nil {
		l.windows = map[string]*struct {
			start time.Time
			n     int
		}{}
	}
	for id, w := range l.windows {
		if now.Sub(w.start) >= resolveWindow {
			delete(l.windows, id)
		}
	}
	w := l.windows[owner]
	if w == nil {
		w = &struct {
			start time.Time
			n     int
		}{start: now}
		l.windows[owner] = w
	}
	w.n++
	return w.n <= resolveBurst
}

func registerSensitiveValues(mux *http.ServeMux, masker masking.Masker) {
	limiter := &ownerLimiter{}
	// Resolve gives a signed-in browser back the caller's own values for one chat, so a reloaded
	// chat can show what the person typed. Handles of another owner or another chat are left out,
	// the same as unknown ones. Values are never logged.
	mux.HandleFunc("POST /api/sensitive-values/resolve", func(w http.ResponseWriter, r *http.Request) {
		if !sameOrigin(r) {
			jsonResponse(w, 403, map[string]string{"error": "cross-origin request denied"})
			return
		}
		owner := storage.OwnerID(r.Context())
		if owner == "" {
			jsonResponse(w, 404, map[string]string{"error": "value not found for this session"})
			return
		}
		if !limiter.allow(owner, time.Now()) {
			w.Header().Set("Retry-After", "60")
			jsonResponse(w, 429, map[string]string{"error": "too many requests"})
			return
		}
		var body struct {
			ChatID  string   `json:"chatId"`
			Handles []string `json:"handles"`
		}
		if err := decodeJSON(w, r, resolveMaxBody, &body); err != nil || !chatIDRE.MatchString(body.ChatID) || len(body.Handles) > resolveMaxIDs {
			jsonResponse(w, 400, map[string]string{"error": "invalid request"})
			return
		}
		values := map[string]map[string]string{}
		for _, handle := range body.Handles {
			if !handleRE.MatchString(handle) {
				jsonResponse(w, 400, map[string]string{"error": "invalid request"})
				return
			}
			value, err := masker.Unmask(r.Context(), handle)
			if err != nil || value.OwnerID != owner || value.ChatID != body.ChatID {
				continue
			}
			values[handle] = map[string]string{"kind": string(value.Kind), "value": value.Text}
		}
		jsonResponse(w, 200, map[string]any{"values": values})
	})
	mux.HandleFunc("POST /api/sensitive-values/reveal", func(w http.ResponseWriter, r *http.Request) {
		if !sameOrigin(r) {
			jsonResponse(w, 403, map[string]string{"error": "cross-origin request denied"})
			return
		}
		var body struct {
			Handle string `json:"handle"`
		}
		if err := decodeJSON(w, r, 1<<10, &body); err != nil {
			jsonResponse(w, 400, map[string]string{"error": "invalid request"})
			return
		}
		value, err := masker.Unmask(r.Context(), body.Handle)
		if err != nil || value.OwnerID != storage.OwnerID(r.Context()) {
			status := 404
			if err != nil && !errors.Is(err, masking.ErrUnknownHandle) {
				status = 500
			}
			jsonResponse(w, status, map[string]string{"error": "value not found for this session"})
			return
		}
		jsonResponse(w, 200, map[string]string{"kind": string(value.Kind), "value": value.Text})
	})
}
