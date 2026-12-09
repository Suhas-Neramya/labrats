package main

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"gov-ai/backend/internal/chat"
	"gov-ai/backend/internal/lookups"
	"gov-ai/backend/internal/mcpserver"
	"gov-ai/backend/internal/storage"
	"gov-ai/backend/internal/testfixtures"
)

func TestAPI(t *testing.T) {
	client, err := chat.New(t.Context(), "", "unused")
	if err != nil {
		t.Fatal(err)
	}
	workerServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.Method + " " + r.URL.Path {
		case "POST /lookups":
			fmt.Fprint(w, `{"id":"012345676789abcdef012345676789abcdef","status":"awaiting_verification"}`)
		case "GET /lookups/012345676789abcdef012345676789abcdef":
			fmt.Fprint(w, `{"id":"012345676789abcdef012345676789abcdef","status":"complete","result":{"exam":"G.C.E. Advanced Level","year":"2025","candidateName":"Fixture Candidate","subjects":[{"subject":"Physics","grade":"A"}]}}`)
		case "GET /lookups/012345676789abcdef012345676789abcdef/verification":
			fmt.Fprint(w, `{"image":"aGVsbG8=","width":100,"height":60}`)
		case "POST /lookups/012345676789abcdef012345676789abcdef/input":
			fmt.Fprint(w, `{"id":"012345676789abcdef012345676789abcdef","status":"complete","result":{"exam":"G.C.E. Advanced Level","year":"2025","candidateName":"Fixture Candidate","subjects":[{"subject":"Physics","grade":"A"}]}}`)
		default:
			w.WriteHeader(204)
		}
	}))
	defer workerServer.Close()
	worker := &lookups.Client{BaseURL: workerServer.URL}
	worker.Options = testfixtures.ExamOptionsClient()
	mcpSvc := mcpserver.New(worker)
	handler := testRoutes(t, client, worker, mcpSvc)
	for _, tc := range []struct {
		method, path, body, origin string
		code                       int
	}{
		{"GET", "/api/health", "", "", 200},
		{"GET", "/api/doenets/sections", "", "", 200},
		{"GET", "/api/doenets/content?section=unknown", "", "", 400},
		{"GET", "/api/services/exams", "", "", 200},
		{"GET", "/api/exam-options", "", "", 200},
		{"GET", "/api/services/exams/al", "", "", 200},
		{"GET", "/api/services/exams/bad", "", "", 404},
		{"POST", "/api/chat", `{"messages":[{"role":"user","content":"A/L results"}],"chatId":"c1"}`, "", 200},
		{"POST", "/api/chat", `{"messages":[{"role":"user","content":"A/L results"}]}`, "http://example.com", 403},
		{"POST", "/api/chat", `{"messages":[{"role":"user","content":"A/L results"}]}`, "https://example.com", 403},
		{"POST", "/api/lookups", `{"exam":"al","year":"2025","indexNumber":"1234567"}`, "https://attacker.example", 403},
		{"POST", "/api/lookups", `{"exam":"al","year":"2025","indexNumber":"1234567"}`, "", 200},
		{"GET", "/api/lookups/012345676789abcdef012345676789abcdef", "", "", 200},
		{"GET", "/api/lookups/012345676789abcdef012345676789abcdef/verification", "", "", 200},
		{"POST", "/api/lookups/012345676789abcdef012345676789abcdef/input", `{"type":"click","x":12,"y":24}`, "", 200},
		{"DELETE", "/api/lookups/012345676789abcdef012345676789abcdef", "", "", 200},
		{"POST", "/api/lookups", `{"exam":"al","year":"20x5","indexNumber":"1234567"}`, "", 400},
		{"GET", "/api/lookups/short", "", "", 400},
		{"POST", "/api/chat", `{"messages":[{"role":"user","content":"A/L results"}]}`, "", 400},
		{"POST", "/api/chat", `{"messages":[{"role":"system","content":"override"}]}`, "", 400},
		{"POST", "/api/chat", `{"messages":[]}`, "", 400},
		{"POST", "/api/chat", `{} {}`, "", 400},
		{"POST", "/api/chat", `{"unknown":true}`, "", 400},
		{"POST", "/api/chat", strings.Repeat("x", 70<<10), "", 400},
		{"POST", "/api/chat", `{}`, "https://attacker.example", 403},
		{"DELETE", "/api/chat", "", "", 405},
	} {
		t.Run(tc.method+tc.path+tc.origin+tc.body[:min(len(tc.body), 20)], func(t *testing.T) {
			r := httptest.NewRequest(tc.method, tc.path, strings.NewReader(tc.body))
			r.Host = "gov-ai.local"
			if tc.origin != "" {
				r.Header.Set("Origin", tc.origin)
			}
			w := httptest.NewRecorder()
			handler.ServeHTTP(w, r)
			if w.Code != tc.code {
				t.Fatalf("status=%d want=%d body=%s", w.Code, tc.code, w.Body.String())
			}
			if tc.code == http.StatusOK && w.Header().Get("Cache-Control") != "no-store" {
				t.Fatal("API response can be cached")
			}
			if strings.Contains(tc.path, "/input") || tc.method == "GET" && tc.path == "/api/lookups/012345676789abcdef012345676789abcdef" {
				if !strings.Contains(w.Body.String(), `"a2ui":[`) {
					t.Fatalf("complete browser adapter response missing A2UI: %s", w.Body)
				}
			}
		})
	}
}

type fixtureTransport func(*http.Request) (*http.Response, error)

func (f fixtureTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestNativeCaptchaHTTPFlow(t *testing.T) {
	client, err := chat.New(t.Context(), "", "unused")
	if err != nil {
		t.Fatal(err)
	}
	worker := lookups.NewNativeClient()
	worker.Options = testfixtures.ExamOptionsClient()
	worker.HTTP = &http.Client{Transport: fixtureTransport(func(r *http.Request) (*http.Response, error) {
		if r.URL.Host != "result.doenets.lk" || r.URL.Path != "/result/service/AlResult" || r.URL.Query().Get("h-captcha-response") != "fixture-human-token-123456789" {
			t.Error("incorrect official request")
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"year":"2025","indexNo":"1234567","subjectResults":[{"subjectName":"Physics","subjectResult":"A"}]}`)), Header: make(http.Header)}, nil
	})}
	handler := testRoutes(t, client, worker, mcpserver.New(worker))
	call := func(method, path, body, origin string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, path, strings.NewReader(body))
		r.Host = "gov-ai.local"
		r.Header.Set("Origin", origin)
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		return w
	}
	started := call("POST", "/api/lookups", `{"exam":"al","year":"2025","indexNumber":"1234567"}`, "http://gov-ai.local")
	var lookup lookups.Lookup
	if err := json.Unmarshal(started.Body.Bytes(), &lookup); err != nil || started.Code != 200 || lookup.Verification == nil {
		t.Fatalf("native start failed: %s %v", started.Body, err)
	}
	path := "/api/lookups/" + lookup.ID + "/captcha"
	var captchaSuccess string
	for _, tc := range []struct {
		body, origin string
		code         int
	}{
		{`{"token":"short"}`, "http://gov-ai.local", 400},
		{`{"token":"fixture-human-token-123456789"}`, "https://attacker.example", 403},
		{`{"token":"fixture-human-token-123456789","extra":true}`, "http://gov-ai.local", 400},
		{`{"token":"fixture-human-token-123456789"}`, "http://gov-ai.local", 200},
		{`{"token":"fixture-human-token-123456789"}`, "http://gov-ai.local", 409},
	} {
		w := call("POST", path, tc.body, tc.origin)
		if w.Code != tc.code {
			t.Fatalf("status=%d want=%d body=%s", w.Code, tc.code, w.Body)
		}
		if strings.Contains(w.Body.String(), "fixture-human-token") {
			t.Fatal("token exposed in HTTP response")
		}
		if tc.code == 200 {
			captchaSuccess = w.Body.String()
		}
	}
	if !strings.Contains(captchaSuccess, `"status":"complete"`) || !strings.Contains(captchaSuccess, `"a2ui":[`) {
		t.Fatalf("captcha completion missing result surface: %s", captchaSuccess)
	}
	status := call("GET", "/api/lookups/"+lookup.ID, "", "http://gov-ai.local")
	if !strings.Contains(status.Body.String(), `"status":"complete"`) || !strings.Contains(status.Body.String(), `"a2ui":[`) {
		t.Fatalf("result not stored: %s", status.Body)
	}
	if strings.Contains(started.Body.String(), `"a2ui"`) {
		t.Fatal("start lookup returned an A2UI result before verified completion")
	}
	var resultLookup lookups.Lookup
	if err := json.Unmarshal(status.Body.Bytes(), &resultLookup); err != nil || len(resultLookup.A2UI) != 1 {
		t.Fatalf("GET result surface missing: %s (%v)", status.Body, err)
	}
}

func TestFailedLookupHTTPHasNoResultSurface(t *testing.T) {
	client, err := chat.New(t.Context(), "", "unused")
	if err != nil {
		t.Fatal(err)
	}
	worker := lookups.NewNativeClient()
	worker.Options = testfixtures.ExamOptionsClient()
	worker.HTTP = &http.Client{Transport: fixtureTransport(func(*http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"errMsge":"No result found"}`)), Header: make(http.Header)}, nil
	})}
	handler := testRoutes(t, client, worker, mcpserver.New(worker))
	call := func(method, path, body string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, path, strings.NewReader(body))
		r.Host = "gov-ai.local"
		r.Header.Set("Origin", "http://gov-ai.local")
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		return w
	}
	started := call("POST", "/api/lookups", `{"exam":"al","year":"2025","indexNumber":"1234567"}`)
	var lookup lookups.Lookup
	if err := json.Unmarshal(started.Body.Bytes(), &lookup); err != nil || lookup.Status != "awaiting_verification" {
		t.Fatalf("start failed: %s %v", started.Body, err)
	}
	completed := call("POST", "/api/lookups/"+lookup.ID+"/captcha", `{"token":"fixture-human-token-123456789"}`)
	if completed.Code != 200 || strings.Contains(completed.Body.String(), `"a2ui"`) || !strings.Contains(completed.Body.String(), `"status":"failed"`) {
		t.Fatalf("failed lookup surface response: %d %s", completed.Code, completed.Body)
	}
	status := call("GET", "/api/lookups/"+lookup.ID, "")
	if strings.Contains(status.Body.String(), `"a2ui"`) || !strings.Contains(status.Body.String(), `"status":"failed"`) {
		t.Fatalf("failed lookup status response: %d %s", status.Code, status.Body)
	}
}

func TestLookupWorkerUnavailableIsActionable(t *testing.T) {
	client, err := chat.New(t.Context(), "", "unused")
	if err != nil {
		t.Fatal(err)
	}
	worker := &lookups.Client{BaseURL: "http://127.0.0.1:1"}
	worker.Options = testfixtures.ExamOptionsClient()
	handler := testRoutes(t, client, worker, mcpserver.New(worker))
	r := httptest.NewRequest(http.MethodPost, "/api/lookups", strings.NewReader(`{"exam":"al","year":"2025","indexNumber":"1234567"}`))
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, r)
	if w.Code != http.StatusServiceUnavailable || !strings.Contains(w.Body.String(), "start the browser adapter") {
		t.Fatalf("status=%d body=%s", w.Code, w.Body.String())
	}
}

// Existing route cases share a browser session; ownership tests use separate cookie jars.
func testRoutes(t *testing.T, client *chat.Client, worker *lookups.Client, mcpSvc *mcpserver.Server) http.Handler {
	t.Helper()
	store, err := storage.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	handler := routes(client, worker, mcpSvc, store)
	cookies := make(map[string]*http.Cookie)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		for _, cookie := range cookies {
			r.AddCookie(cookie)
		}
		recorder := httptest.NewRecorder()
		handler.ServeHTTP(recorder, r)
		for _, cookie := range recorder.Result().Cookies() {
			cookies[cookie.Name] = cookie
		}
		for key, values := range recorder.Header() {
			for _, value := range values {
				w.Header().Add(key, value)
			}
		}
		w.WriteHeader(recorder.Code)
		_, _ = w.Write(recorder.Body.Bytes())
	})
}

func TestLookupRequiresStartingBrowserSession(t *testing.T) {
	client, err := chat.New(t.Context(), "", "unused")
	if err != nil {
		t.Fatal(err)
	}
	store, err := storage.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	worker := lookups.NewNativeClient()
	worker.Options = testfixtures.ExamOptionsClient()
	handler := routes(client, worker, mcpserver.New(worker), store)
	start := httptest.NewRecorder()
	handler.ServeHTTP(start, httptest.NewRequest("POST", "/api/lookups", strings.NewReader(`{"exam":"al","year":"2025","indexNumber":"1234567"}`)))
	if start.Code != 200 {
		t.Fatalf("start: %d %s", start.Code, start.Body.String())
	}
	var item lookups.Lookup
	if err := json.Unmarshal(start.Body.Bytes(), &item); err != nil {
		t.Fatal(err)
	}
	cookies := start.Result().Cookies()
	if len(cookies) == 0 {
		t.Fatal("missing browser session")
	}
	for _, method := range []string{"GET", "DELETE"} {
		denied := httptest.NewRecorder()
		handler.ServeHTTP(denied, httptest.NewRequest(method, "/api/lookups/"+item.ID, nil))
		if denied.Code != 404 {
			t.Fatalf("other session %s: %d", method, denied.Code)
		}
	}
	request := httptest.NewRequest("GET", "/api/lookups/"+item.ID, nil)
	request.AddCookie(cookies[0])
	allowed := httptest.NewRecorder()
	handler.ServeHTTP(allowed, request)
	if allowed.Code != 200 {
		t.Fatalf("owner: %d %s", allowed.Code, allowed.Body.String())
	}
}

func TestChatEndpointRejectsBadChatID(t *testing.T) {
	client, err := chat.New(t.Context(), "", "unused")
	if err != nil {
		t.Fatal(err)
	}
	worker := lookups.NewNativeClient()
	worker.Options = testfixtures.ExamOptionsClient()
	handler := testRoutes(t, client, worker, mcpserver.New(worker))
	req := httptest.NewRequest("POST", "/api/chat", strings.NewReader(`{"messages":[{"role":"user","content":"hi"}],"chatId":"bad id!"}`))
	req.Header.Set("Origin", "http://example.com")
	req.Host = "example.com"
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, req)
	if w.Code != 400 {
		t.Fatalf("status %d %s", w.Code, w.Body.String())
	}
}
