package main

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"

	"gov-ai/backend/internal/masking"
	"gov-ai/backend/internal/storage"
	"gov-ai/backend/internal/storage/storagetest"
)

func TestRevealRefusesOtherOwners(t *testing.T) {
	store, err := storage.Open(storage.Config{DataDir: t.TempDir(), DatabaseURL: storagetest.DatabaseURL(t)})
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	mux := http.NewServeMux()
	mux.HandleFunc("GET /whoami", func(w http.ResponseWriter, r *http.Request) { fmt.Fprint(w, storage.OwnerID(r.Context())) })
	registerSensitiveValues(mux, store.Masker())
	handler := store.SessionMiddleware(mux)

	visit := func(cookies []*http.Cookie, method, path, body string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, path, strings.NewReader(body))
		for _, c := range cookies {
			r.AddCookie(c)
		}
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		return w
	}
	owner := visit(nil, "GET", "/whoami", "")
	stranger := visit(nil, "GET", "/whoami", "")
	masked, err := store.Masker().Mask(t.Context(), masking.Scope{OwnerID: owner.Body.String(), ChatID: "c1"}, "My NIC is 912345678V")
	if err != nil {
		t.Fatal(err)
	}
	handle := regexp.MustCompile(`⟦pii:nic:[0-9a-f]{32}⟧`).FindString(masked)
	body := `{"handle":"` + handle + `"}`

	w := visit(owner.Result().Cookies(), "POST", "/api/sensitive-values/reveal", body)
	if w.Code != 200 || !strings.Contains(w.Body.String(), "912345678V") || w.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("owner: %d %s", w.Code, w.Body)
	}
	for name, cookies := range map[string][]*http.Cookie{"another owner": stranger.Result().Cookies(), "no session": nil} {
		if w := visit(cookies, "POST", "/api/sensitive-values/reveal", body); w.Code != 404 || strings.Contains(w.Body.String(), "912345678") {
			t.Fatalf("%s: %d %s", name, w.Code, w.Body)
		}
	}
	unknown := `{"handle":"⟦pii:nic:00000000000000000000000000000000⟧"}`
	if w := visit(owner.Result().Cookies(), "POST", "/api/sensitive-values/reveal", unknown); w.Code != 404 {
		t.Fatalf("unknown handle: %d", w.Code)
	}
}

func TestRevealReturnsEveryNICShapeToItsOwner(t *testing.T) {
	store, err := storage.Open(storage.Config{DataDir: t.TempDir(), DatabaseURL: storagetest.DatabaseURL(t)})
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	mux := http.NewServeMux()
	mux.HandleFunc("GET /whoami", func(w http.ResponseWriter, r *http.Request) { fmt.Fprint(w, storage.OwnerID(r.Context())) })
	registerSensitiveValues(mux, store.Masker())
	handler := store.SessionMiddleware(mux)
	do := func(cookies []*http.Cookie, method, path, body string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, path, strings.NewReader(body))
		for _, c := range cookies {
			r.AddCookie(c)
		}
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		return w
	}
	owner := do(nil, "GET", "/whoami", "")
	for _, nic := range []string{"912345678V", "200012345678", "1220934811234"} {
		masked, err := store.Masker().Mask(t.Context(), masking.Scope{OwnerID: owner.Body.String(), ChatID: "c1"}, "Hi My Nic is "+nic)
		if err != nil {
			t.Fatal(err)
		}
		handle := regexp.MustCompile(`⟦pii:nic:[0-9a-f]{32}⟧`).FindString(masked)
		if handle == "" || strings.Contains(masked, nic) {
			t.Fatalf("%s was not masked as a NIC: %q", nic, masked)
		}
		w := do(owner.Result().Cookies(), "POST", "/api/sensitive-values/reveal", `{"handle":"`+handle+`"}`)
		if w.Code != 200 || !strings.Contains(w.Body.String(), nic) {
			t.Fatalf("%s: %d %s", nic, w.Code, w.Body)
		}
	}
}
