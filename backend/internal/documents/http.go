package documents

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"path"
	"strconv"
	"strings"
	"unicode/utf8"

	"gov-ai/backend/internal/masking"
	"gov-ai/backend/internal/storage"
)

const maxBytes = 10 << 20

// uploadScope is the masking scope for text masked at upload, before any chat is chosen.
const uploadScope = "documents"

type Extractor func(context.Context, []byte, string) (string, error)

func Register(mux *http.ServeMux, store *storage.Store, extract func(context.Context, []byte, string) (string, error)) {
	register(mux, store, extract, store.Masker())
}

func register(mux *http.ServeMux, store *storage.Store, extract Extractor, masker masking.Masker) {
	h := &handler{store: store, extract: extract, masker: masker}
	mux.HandleFunc("GET /api/documents", h.list)
	mux.HandleFunc("POST /api/documents", h.upload)
	mux.HandleFunc("GET /api/documents/{id}", h.get)
	mux.HandleFunc("GET /api/documents/{id}/content", h.content)
	mux.HandleFunc("DELETE /api/documents/{id}", h.delete)
}

type handler struct {
	store   *storage.Store
	extract Extractor
	masker  masking.Masker
}

func (h *handler) owner(w http.ResponseWriter, r *http.Request) string {
	id := storage.OwnerID(r.Context())
	if id == "" {
		write(w, 401, map[string]string{"error": "session required"})
	}
	return id
}
func (h *handler) list(w http.ResponseWriter, r *http.Request) {
	owner := h.owner(w, r)
	if owner == "" {
		return
	}
	docs, err := h.store.ListDocuments(r.Context(), owner)
	if err != nil {
		write(w, 500, map[string]string{"error": "document storage unavailable"})
		return
	}
	write(w, 200, docs)
}
func (h *handler) upload(w http.ResponseWriter, r *http.Request) {
	owner := h.owner(w, r)
	if owner == "" {
		return
	}
	if !sameOrigin(r) {
		write(w, 403, map[string]string{"error": "same-origin request required"})
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxBytes+(1<<20))
	if err := r.ParseMultipartForm(1 << 20); err != nil {
		write(w, 400, map[string]string{"error": "upload one file up to 10 MiB"})
		return
	}
	if r.MultipartForm != nil {
		defer r.MultipartForm.RemoveAll()
	}
	files := r.MultipartForm.File["file"]
	if len(files) != 1 {
		write(w, 400, map[string]string{"error": "provide exactly one file in field 'file'"})
		return
	}
	f := files[0]
	mime := strings.ToLower(strings.TrimSpace(strings.Split(f.Header.Get("Content-Type"), ";")[0]))
	if !allowed(mime) {
		write(w, 415, map[string]string{"error": "supported types: text/plain, application/pdf, image/png, image/jpeg, image/webp"})
		return
	}
	if f.Size <= 0 || f.Size > maxBytes {
		write(w, 413, map[string]string{"error": "file must be between 1 byte and 10 MiB"})
		return
	}
	file, err := f.Open()
	if err != nil {
		write(w, 400, map[string]string{"error": "could not read uploaded file"})
		return
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, maxBytes+1))
	if err != nil || len(data) == 0 || len(data) > maxBytes {
		write(w, 413, map[string]string{"error": "file must be between 1 byte and 10 MiB"})
		return
	}
	if !validContent(mime, data) {
		write(w, 400, map[string]string{"error": "file content does not match its declared type"})
		return
	}
	var text string
	if mime == "text/plain" {
		if !utf8.Valid(data) || strings.ContainsRune(string(data), '\x00') {
			write(w, 400, map[string]string{"error": "text file must contain valid UTF-8 text"})
			return
		}
		if len(data) > 50000 {
			write(w, 413, map[string]string{"error": "text file exceeds 50000 bytes"})
			return
		}
		text = string(data)
	} else {
		if h.extract == nil {
			write(w, 503, map[string]string{"error": "document extraction is not configured"})
			return
		}
		text, err = h.extract(r.Context(), data, mime)
		if err != nil {
			write(w, 422, map[string]string{"error": err.Error()})
			return
		}
	}
	if len(text) > 50000 {
		write(w, 422, map[string]string{"error": "extracted text exceeds 50000 bytes"})
		return
	}
	scope := masking.Scope{OwnerID: owner, ChatID: uploadScope}
	text, err = h.masker.Mask(r.Context(), scope, text)
	name, nameErr := h.masker.Mask(r.Context(), scope, path.Base(f.Filename))
	if err != nil || nameErr != nil {
		write(w, 503, map[string]string{"error": "could not protect the document; nothing was stored, please try again"})
		return
	}
	if len(text) > 50000 {
		write(w, 422, map[string]string{"error": "extracted text exceeds 50000 bytes"})
		return
	}
	d, err := h.store.CreateDocument(r.Context(), owner, name, mime, text, data)
	if err != nil {
		write(w, 500, map[string]string{"error": "document could not be stored"})
		return
	}
	write(w, 201, d)
}
func (h *handler) get(w http.ResponseWriter, r *http.Request) {
	owner := h.owner(w, r)
	if owner == "" {
		return
	}
	d, _, err := h.store.GetDocument(r.Context(), owner, r.PathValue("id"))
	if documentError(w, err) {
		return
	}
	write(w, 200, d)
}
func (h *handler) content(w http.ResponseWriter, r *http.Request) {
	owner := h.owner(w, r)
	if owner == "" {
		return
	}
	d, data, err := h.store.GetDocument(r.Context(), owner, r.PathValue("id"))
	if documentError(w, err) {
		return
	}
	w.Header().Set("Content-Type", d.MIME)
	w.Header().Set("Content-Length", strconv.Itoa(len(data)))
	w.Header().Set("Content-Disposition", "attachment; filename=\""+strings.ReplaceAll(d.Name, "\"", "")+"\"")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(200)
	_, _ = w.Write(data)
}
func (h *handler) delete(w http.ResponseWriter, r *http.Request) {
	owner := h.owner(w, r)
	if owner == "" {
		return
	}
	if !sameOrigin(r) {
		write(w, 403, map[string]string{"error": "same-origin request required"})
		return
	}
	err := h.store.DeleteDocument(r.Context(), owner, r.PathValue("id"))
	if documentError(w, err) {
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func allowed(m string) bool {
	return m == "text/plain" || m == "application/pdf" || m == "image/png" || m == "image/jpeg" || m == "image/webp"
}
func validContent(m string, b []byte) bool {
	switch m {
	case "text/plain":
		return !strings.ContainsRune(string(b), '\x00')
	case "application/pdf":
		return strings.HasPrefix(string(b), "%PDF-")
	case "image/png":
		return len(b) >= 8 && string(b[:8]) == "\x89PNG\r\n\x1a\n"
	case "image/jpeg":
		return len(b) >= 3 && string(b[:3]) == "\xff\xd8\xff"
	case "image/webp":
		return len(b) >= 12 && string(b[:4]) == "RIFF" && string(b[8:12]) == "WEBP"
	}
	return false
}
func sameOrigin(r *http.Request) bool {
	origin := r.Header.Get("Origin")
	return origin == "" || strings.EqualFold(origin, "http://"+r.Host) || strings.EqualFold(origin, "https://"+r.Host)
}
func documentError(w http.ResponseWriter, err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, storage.ErrNotFound) {
		write(w, 404, map[string]string{"error": "document not found"})
	} else {
		write(w, 500, map[string]string{"error": "document storage unavailable"})
	}
	return true
}
func write(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}
