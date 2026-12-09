package main

import (
	"errors"
	"net/http"

	"gov-ai/backend/internal/masking"
	"gov-ai/backend/internal/storage"
)

// registerSensitiveValues serves masked values to their owner for display. The
// value goes to the browser only; it never passes through the model. A handle
// that is unknown or belongs to another owner gets the same answer.
func registerSensitiveValues(mux *http.ServeMux, masker masking.Masker) {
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
