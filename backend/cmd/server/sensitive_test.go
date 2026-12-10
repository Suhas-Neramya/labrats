package main

import (
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"slices"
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

func resolveHarness(t *testing.T) (store *storage.Store, do func(cookies []*http.Cookie, path, body string) *httptest.ResponseRecorder, whoami func() *httptest.ResponseRecorder) {
	t.Helper()
	store, err := storage.Open(storage.Config{DataDir: t.TempDir(), DatabaseURL: storagetest.DatabaseURL(t)})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { store.Close() })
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
	return store, func(cookies []*http.Cookie, path, body string) *httptest.ResponseRecorder {
			return visit(cookies, "POST", path, body)
		},
		func() *httptest.ResponseRecorder { return visit(nil, "GET", "/whoami", "") }
}

func TestResolveReturnsOnlyTheCallersValuesForOneChat(t *testing.T) {
	var logs strings.Builder
	log.SetOutput(&logs)
	defer log.SetOutput(os.Stderr)
	store, do, whoami := resolveHarness(t)
	owner, stranger := whoami(), whoami()
	findHandle := regexp.MustCompile(`⟦pii:[a-z_]+:[0-9a-f]{32}⟧`)
	mask := func(ownerID, chat, text string) string {
		masked, err := store.Masker().Mask(t.Context(), masking.Scope{OwnerID: ownerID, ChatID: chat}, text)
		if err != nil {
			t.Fatal(err)
		}
		return findHandle.FindString(masked)
	}
	mine := mask(owner.Body.String(), "c1", "My NIC is 912345678V")
	otherChat := mask(owner.Body.String(), "c2", "My NIC is 200012345678")
	theirs := mask(stranger.Body.String(), "c1", "My NIC is 855555555V")
	unknown := "⟦pii:nic:00000000000000000000000000000000⟧"
	body := func(chat string, handles ...string) string {
		b, _ := json.Marshal(map[string]any{"chatId": chat, "handles": handles})
		return string(b)
	}

	w := do(owner.Result().Cookies(), "/api/sensitive-values/resolve", body("c1", mine, otherChat, theirs, unknown))
	if w.Code != 200 || w.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("owner: %d %s", w.Code, w.Body)
	}
	var got struct {
		Values map[string]struct{ Kind, Value string } `json:"values"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if len(got.Values) != 1 || got.Values[mine].Value != "912345678V" || got.Values[mine].Kind != "nic" {
		t.Fatalf("want only the caller's handle from this chat, got %v", got.Values)
	}
	for _, leak := range []string{"200012345678", "855555555V"} {
		if strings.Contains(w.Body.String(), leak) {
			t.Fatalf("response leaked %s", leak)
		}
	}
	if w := do(stranger.Result().Cookies(), "/api/sensitive-values/resolve", body("c1", mine)); w.Code != 200 || strings.Contains(w.Body.String(), "912345678") || strings.Contains(w.Body.String(), mine) {
		t.Fatalf("another owner: %d %s", w.Code, w.Body)
	}
	if w := do(nil, "/api/sensitive-values/resolve", body("c1", mine)); strings.Contains(w.Body.String(), "912345678") {
		t.Fatalf("no session: %d %s", w.Code, w.Body)
	}
	for name, bad := range map[string]string{"no chat": body("", mine), "bad chat": body("../x", mine), "bad handle": body("c1", "nope"), "too many": body("c1", slices.Repeat([]string{mine}, 51)...), "junk": "{"} {
		if w := do(owner.Result().Cookies(), "/api/sensitive-values/resolve", bad); w.Code != 400 {
			t.Fatalf("%s: %d %s", name, w.Code, w.Body)
		}
	}
	if strings.Contains(logs.String(), "912345678") || strings.Contains(logs.String(), "200012345678") {
		t.Fatalf("a value reached the logs: %s", logs.String())
	}
}

func TestResolveIsRateLimitedPerOwner(t *testing.T) {
	_, do, whoami := resolveHarness(t)
	owner, other := whoami(), whoami()
	body := `{"chatId":"c1","handles":[]}`
	var last int
	for i := 0; i < resolveBurst+1; i++ {
		last = do(owner.Result().Cookies(), "/api/sensitive-values/resolve", body).Code
	}
	if last != 429 {
		t.Fatalf("want 429 after %d calls, got %d", resolveBurst, last)
	}
	if w := do(other.Result().Cookies(), "/api/sensitive-values/resolve", body); w.Code != 200 {
		t.Fatalf("another owner shares the limit: %d", w.Code)
	}
}
