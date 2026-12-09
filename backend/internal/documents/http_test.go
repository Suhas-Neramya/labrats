package documents

import (
	"bytes"
	"context"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/textproto"
	"path/filepath"
	"testing"

	"gov-ai/backend/internal/storage"
	"gov-ai/backend/internal/storage/storagetest"
)

func TestTextUploadAndOwnerIsolation(t *testing.T) {
	store, err := storage.Open(storage.Config{DataDir: filepath.Join(t.TempDir(), "data"), DatabaseURL: storagetest.DatabaseURL(t)})
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	mux := http.NewServeMux()
	Register(mux, store, func(context.Context, []byte, string) (string, error) {
		t.Fatal("plain text should not call model extraction")
		return "", nil
	})
	app := store.SessionMiddleware(mux)
	body, contentType := textUpload(t, "notice.txt", "text/plain", []byte("Department notice"))
	req := httptest.NewRequest("POST", "/api/documents", body)
	req.Header.Set("Content-Type", contentType)
	w := httptest.NewRecorder()
	app.ServeHTTP(w, req)
	if w.Code != 201 {
		t.Fatalf("upload status=%d body=%s", w.Code, w.Body)
	}
	var uploaded storage.Document
	if err := json.Unmarshal(w.Body.Bytes(), &uploaded); err != nil {
		t.Fatal(err)
	}
	var cookie *http.Cookie
	for _, c := range w.Result().Cookies() {
		if c.Name == "govai_session" {
			cookie = c
		}
	}
	if cookie == nil {
		t.Fatal("session cookie missing")
	}
	first := httptest.NewRequest("GET", "/api/documents", nil)
	first.AddCookie(cookie)
	w = httptest.NewRecorder()
	app.ServeHTTP(w, first)
	if w.Code != 200 || !bytes.Contains(w.Body.Bytes(), []byte("Department notice")) {
		t.Fatalf("list status=%d body=%s", w.Code, w.Body)
	}

	otherMux := http.NewServeMux()
	Register(otherMux, store, nil)
	otherApp := store.SessionMiddleware(otherMux)
	otherReq := httptest.NewRequest("GET", "/api/documents/"+uploaded.ID, nil)
	w = httptest.NewRecorder()
	otherApp.ServeHTTP(w, otherReq)
	var otherCookie *http.Cookie
	for _, c := range w.Result().Cookies() {
		if c.Name == "govai_session" {
			otherCookie = c
		}
	}
	if otherCookie == nil {
		t.Fatal("second owner session missing")
	}
	otherReq = httptest.NewRequest("GET", "/api/documents/"+uploaded.ID, nil)
	otherReq.AddCookie(otherCookie)
	w = httptest.NewRecorder()
	otherApp.ServeHTTP(w, otherReq)
	if w.Code != 404 {
		t.Fatalf("cross-owner read status=%d body=%s", w.Code, w.Body)
	}
	withoutOwner := httptest.NewRecorder()
	mux.ServeHTTP(withoutOwner, httptest.NewRequest("GET", "/api/documents", nil))
	if withoutOwner.Code != 401 {
		t.Fatalf("request without owner status=%d", withoutOwner.Code)
	}
}

func TestUploadRejectsForgedMIME(t *testing.T) {
	store, err := storage.Open(storage.Config{DataDir: filepath.Join(t.TempDir(), "data"), DatabaseURL: storagetest.DatabaseURL(t)})
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	mux := http.NewServeMux()
	Register(mux, store, nil)
	app := store.SessionMiddleware(mux)
	body, contentType := textUpload(t, "fake.pdf", "application/pdf", []byte("not a pdf"))
	req := httptest.NewRequest("POST", "/api/documents", body)
	req.Header.Set("Content-Type", contentType)
	w := httptest.NewRecorder()
	app.ServeHTTP(w, req)
	if w.Code != 400 {
		t.Fatalf("forged MIME status=%d body=%s", w.Code, w.Body)
	}
}

func textUpload(t *testing.T, name, mime string, data []byte) (*bytes.Buffer, string) {
	t.Helper()
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	part, err := mw.CreatePart(textHeader(name, mime))
	if err != nil {
		t.Fatal(err)
	}
	if _, err = part.Write(data); err != nil {
		t.Fatal(err)
	}
	if err = mw.Close(); err != nil {
		t.Fatal(err)
	}
	return &body, mw.FormDataContentType()
}

func textHeader(name, mime string) textproto.MIMEHeader {
	return textproto.MIMEHeader{"Content-Disposition": {`form-data; name="file"; filename="` + name + `"`}, "Content-Type": {mime}}
}
