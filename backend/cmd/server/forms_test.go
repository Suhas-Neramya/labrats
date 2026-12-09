package main

import (
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"

	"gov-ai/backend/internal/chat"
	"gov-ai/backend/internal/lookups"
	"gov-ai/backend/internal/testfixtures"
)

// A submitted form reaches the DoENETS lookup tool through the real routes
// (session, origin guard, allowlist) and never goes through the chat client.
func TestFormSubmitRunsTheLookupToolWithoutTheChatModel(t *testing.T) {
	client, err := chat.New(t.Context(), "", "unused")
	if err != nil {
		t.Fatal(err)
	}
	worker := lookups.NewNativeClient()
	worker.Options = testfixtures.ExamOptionsClient()
	handler, _ := testRoutes(t, client, worker, t.TempDir())
	call := func(origin, path, body string) *httptest.ResponseRecorder {
		r := httptest.NewRequest("POST", path, strings.NewReader(body))
		r.Host = "gov-ai.local"
		if origin != "" {
			r.Header.Set("Origin", origin)
		}
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		return w
	}
	const submit = "/api/forms/doenets_start_exam_lookup/submit"
	const values = `{"values":{"exam":"al","year":"2025","indexNumber":"1234567"}}`
	ok := call("http://gov-ai.local", submit, values)
	if ok.Code != 200 || !strings.Contains(ok.Body.String(), `"lookupId":"`) || !strings.Contains(ok.Body.String(), "Lookup started.") || strings.Contains(ok.Body.String(), "1234567") {
		t.Fatalf("submit: %d %s", ok.Code, ok.Body)
	}
	var started struct {
		LookupID string `json:"lookupId"`
	}
	_ = json.Unmarshal(ok.Body.Bytes(), &started)
	get := httptest.NewRequest("GET", "/api/jobs/"+started.LookupID, nil)
	get.Host = "gov-ai.local"
	for _, c := range ok.Result().Cookies() {
		get.AddCookie(c)
	}
	if w := httptest.NewRecorder(); func() int { handler.ServeHTTP(w, get); return w.Code }() != 200 {
		t.Fatal("the session that submitted the form owns the lookup it started")
	}
	if denied := call("https://evil.example", submit, values); denied.Code != 403 {
		t.Fatalf("cross-origin submit must be denied before the tool runs: %d", denied.Code)
	}
	if year := call("http://gov-ai.local", submit, `{"values":{"exam":"al","year":"1999","indexNumber":"1234567"}}`); year.Code != 400 || !strings.Contains(year.Body.String(), "not currently offered") {
		t.Fatalf("the official year hint reaches the user: %d %s", year.Code, year.Body)
	}
	if invalid := call("http://gov-ai.local", submit, `{"values":{"exam":"al","year":"2025","indexNumber":"12"}}`); invalid.Code != 422 {
		t.Fatalf("schema checks run on the server: %d", invalid.Code)
	}
}

// Only allowlisted tools have form routes; every other connector tool is refused
// on both the submit and the steps route.
func TestFormRoutesRefuseToolsOutsideTheAllowlist(t *testing.T) {
	client, err := chat.New(t.Context(), "", "unused")
	if err != nil {
		t.Fatal(err)
	}
	worker := lookups.NewNativeClient()
	worker.Options = testfixtures.ExamOptionsClient()
	handler, _ := testRoutes(t, client, worker, t.TempDir())
	for _, tool := range []string{"doenets_get_exam_lookup", "doenets_read_content", "get_service_form", "nope"} {
		for _, path := range []string{"/api/forms/" + tool + "/submit", "/api/forms/" + tool + "/steps/0"} {
			r := httptest.NewRequest("POST", path, strings.NewReader(`{"values":{}}`))
			r.Host = "gov-ai.local"
			w := httptest.NewRecorder()
			handler.ServeHTTP(w, r)
			if w.Code != 404 {
				t.Fatalf("%s: %d", path, w.Code)
			}
		}
	}
}
