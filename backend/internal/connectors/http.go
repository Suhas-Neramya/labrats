package connectors

import (
	"encoding/json"
	"net/http"
)

// Register adds the catalog routes: discovery and planning over HTTP.
func (r *Registry) Register(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/services", func(w http.ResponseWriter, req *http.Request) {
		q := req.URL.Query()
		d, err := r.Discover(Query{Need: q.Get("need"), Category: q.Get("category"), Language: q.Get("language")})
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, d)
	})
	mux.HandleFunc("GET /api/services/{serviceId}/plan", func(w http.ResponseWriter, req *http.Request) {
		p, err := r.Plan(req.PathValue("serviceId"), req.URL.Query().Get("task"), req.URL.Query().Get("language"))
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, p)
	})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
