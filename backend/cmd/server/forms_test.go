package main

import (
	"context"
	"encoding/json"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/google/jsonschema-go/jsonschema"

	"gov-ai/backend/internal/a2ui"
	"gov-ai/backend/internal/chat"
	"gov-ai/backend/internal/connectors"
	"gov-ai/backend/internal/connectors/contract"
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
	stored := call("http://gov-ai.local", "/api/protected/doenets_start_exam_lookup/indexNumber", `{"value":"1234567"}`)
	if stored.Code != 200 || strings.Contains(stored.Body.String(), "1234567") {
		t.Fatalf("protected post: %d %s", stored.Code, stored.Body)
	}
	var index struct{ Handle string }
	_ = json.Unmarshal(stored.Body.Bytes(), &index)
	values := `{"values":{"exam":"al","year":"2025","indexNumber":"` + index.Handle + `"}}`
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
	if year := call("http://gov-ai.local", submit, `{"values":{"exam":"al","year":"1999","indexNumber":"`+index.Handle+`"}}`); year.Code != 400 || !strings.Contains(year.Body.String(), "not currently offered") {
		t.Fatalf("the official year hint reaches the user: %d %s", year.Code, year.Body)
	}
	if typed := call("http://gov-ai.local", submit, `{"values":{"exam":"al","year":"2025","indexNumber":"1234567"}}`); typed.Code != 410 {
		t.Fatalf("a typed value is not a handle: %d", typed.Code)
	}
	if short := call("http://gov-ai.local", "/api/protected/doenets_start_exam_lookup/indexNumber", `{"value":"123456"}`); short.Code != 422 {
		t.Fatalf("schema checks run on the value when it is posted: %d", short.Code)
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

// A protected value goes to the protected-post route, only its handle goes
// into the submit, the connector gets the real value, another session cannot
// use the handle, and the value is neither echoed nor logged.
func TestProtectedPostAndSubmitThroughRoutes(t *testing.T) {
	var schema jsonschema.Schema
	if err := json.Unmarshal([]byte(`{"type":"object","properties":{"nic":{"type":"string","pattern":"^\\d{12}$","x-govai-protected":"sensitive"},"password":{"type":"string","x-govai-protected":"secret"}},"required":["nic","password"]}`), &schema); err != nil {
		t.Fatal(err)
	}
	var got map[string]any
	// The form allowlist is fixed, so the demo connector takes the allowlisted tool's name.
	registry := connectors.MustNew(demoConnector{contract.Tool{Name: "doenets_start_exam_lookup", Description: "Demo.", InputSchema: &schema, Handler: func(_ context.Context, in map[string]any) (contract.Result, error) {
		got = in
		return contract.Result{Data: a2ui.Outcome{Summary: "Signed in."}}, nil
	}}})
	var logs strings.Builder
	log.SetOutput(&logs)
	t.Cleanup(func() { log.SetOutput(os.Stderr) })
	client, err := chat.New(t.Context(), "", "unused")
	if err != nil {
		t.Fatal(err)
	}
	worker := lookups.NewNativeClient()
	dir := t.TempDir()
	mine, _ := testRoutesWith(t, client, worker, dir, registry)
	theirs, _ := testRoutesWith(t, client, worker, dir, registry)
	call := func(h http.Handler, path, body string) *httptest.ResponseRecorder {
		r := httptest.NewRequest("POST", path, strings.NewReader(body))
		r.Host = "gov-ai.local"
		r.Header.Set("Origin", "http://gov-ai.local")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}
	handleOf := func(w *httptest.ResponseRecorder) string {
		var out struct{ Handle string }
		if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil || out.Handle == "" {
			t.Fatalf("no handle: %d %s", w.Code, w.Body)
		}
		return out.Handle
	}
	nic := call(mine, "/api/protected/doenets_start_exam_lookup/nic", `{"value":"199012345678"}`)
	pw := call(mine, "/api/protected/doenets_start_exam_lookup/password", `{"value":"correct-horse"}`)
	if strings.Contains(nic.Body.String()+pw.Body.String(), "199012345678") || strings.Contains(nic.Body.String()+pw.Body.String(), "correct-horse") {
		t.Fatal("value echoed")
	}
	body := `{"values":{"nic":"` + handleOf(nic) + `","password":"` + handleOf(pw) + `"}}`
	if w := call(theirs, "/api/forms/doenets_start_exam_lookup/submit", body); w.Code != http.StatusGone || got != nil {
		t.Fatalf("another owner used the handle: %d", w.Code)
	}
	if w := call(mine, "/api/forms/doenets_start_exam_lookup/submit", body); w.Code != 200 || got["nic"] != "199012345678" || got["password"] != "correct-horse" {
		t.Fatalf("submit: %d %s %v", w.Code, w.Body, got)
	}
	if w := call(mine, "/api/protected/doenets_start_exam_lookup/nic", `{"value":"1"}`); w.Code != 422 {
		t.Fatalf("pattern: %d", w.Code)
	}
	if w := func() *httptest.ResponseRecorder {
		r := httptest.NewRequest("POST", "/api/protected/doenets_start_exam_lookup/nic", strings.NewReader(`{"value":"199012345678"}`))
		r.Host = "gov-ai.local"
		r.Header.Set("Origin", "https://evil.example")
		w := httptest.NewRecorder()
		mine.ServeHTTP(w, r)
		return w
	}(); w.Code != 403 {
		t.Fatalf("cross-origin: %d", w.Code)
	}
	if strings.Contains(logs.String(), "199012345678") || strings.Contains(logs.String(), "correct-horse") {
		t.Fatalf("value logged: %s", logs.String())
	}
}

// demoConnector offers one tool under the DoENETS agency id.
type demoConnector struct{ tool contract.Tool }

func (demoConnector) Agency() contract.Agency {
	return contract.Agency{ID: "doenets", Name: contract.I18n{En: "Demo"}, HomeURL: "https://example.gov.lk/"}
}
func (demoConnector) Services() []contract.Service { return nil }
func (d demoConnector) Tools() []contract.Tool     { return []contract.Tool{d.tool} }

// With no browser worker running, a valid certificate request fails as "worker unavailable".
// That answer, and not "a session is required", shows the form route put the
// session's owner in the tool's context; and no PIN was requested.
func TestEBMDFormSubmitReachesTheConnectorWithTheSessionOwner(t *testing.T) {
	client, err := chat.New(t.Context(), "", "unused")
	if err != nil {
		t.Fatal(err)
	}
	worker := lookups.NewNativeClient()
	worker.Options = testfixtures.ExamOptionsClient()
	handler, _ := testRoutes(t, client, worker, t.TempDir())
	call := func(path, body string) *httptest.ResponseRecorder {
		r := httptest.NewRequest("POST", path, strings.NewReader(body))
		r.Host = "gov-ai.local"
		r.Header.Set("Origin", "http://gov-ai.local")
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		return w
	}
	handle := func(field, value string) string {
		rec := call("/api/protected/ebmd_request_certificate/"+field, `{"value":"`+value+`"}`)
		var out struct{ Handle string }
		_ = json.Unmarshal(rec.Body.Bytes(), &out)
		if rec.Code != 200 || out.Handle == "" {
			t.Fatalf("protected post %s: %d %s", field, rec.Code, rec.Body)
		}
		return out.Handle
	}
	values := `{"values":{"requester_name":"Test Person","nic":"` + handle("nic", "199012345678") + `","phone_number":"` + handle("phone_number", "0771234567") + `","certificate_type":"Birth","registered_district":"Colombo","registered_ds":"Colombo","event_date":"1990-05-01","person_name":"Child Name","gender":"Female","delivery_type":"Collect","collection_district":"Colombo","collection_ds":"Colombo"}}`
	rec := call("/api/forms/ebmd_request_certificate/submit", values)
	if rec.Code != http.StatusServiceUnavailable || !strings.Contains(rec.Body.String(), "browser worker") {
		t.Fatalf("submit: %d %s", rec.Code, rec.Body)
	}
}
