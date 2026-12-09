package main

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"gov-ai/backend/internal/chat"
	"gov-ai/backend/internal/connectors"
	"gov-ai/backend/internal/jobs"
	"gov-ai/backend/internal/lookups"
	"gov-ai/backend/internal/mcpserver"
	"gov-ai/backend/internal/storage"
	"gov-ai/backend/internal/storage/storagetest"
	"gov-ai/backend/internal/testfixtures"

	_ "github.com/jackc/pgx/v5/stdlib"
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
	handler, _ := testRoutes(t, client, worker, t.TempDir())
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
		{"POST", "/api/chat", `{"messages":[{"role":"user","content":"A/L results"}]}`, "", 400},
		{"POST", "/api/chat", `{"messages":[{"role":"system","content":"override"}]}`, "", 400},
		{"POST", "/api/chat", `{"messages":[]}`, "", 400},
		{"POST", "/api/jobs", `{"serviceId":"exams","input":{"exam":"al","year":"2025","indexNumber":"1234567"}}`, "https://attacker.example", 403},
		{"POST", "/api/jobs", `{"serviceId":"exams","input":{"exam":"al","year":"20x5","indexNumber":"1234567"}}`, "", 400},
		{"POST", "/api/jobs", `{"serviceId":"ird","input":{}}`, "", 404},
		{"GET", "/api/jobs/short", "", "", 400},
		{"GET", "/api/jobs/012345676789abcdef012345676789abcdef", "", "", 404},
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
		})
	}
}

func TestBrowserWorkerJobFlow(t *testing.T) {
	client, err := chat.New(t.Context(), "", "unused")
	if err != nil {
		t.Fatal(err)
	}
	const workerID = "012345676789abcdef012345676789abcdef"
	const complete = `{"id":"` + workerID + `","status":"complete","result":{"exam":"G.C.E. Advanced Level","year":"2025","candidateName":"Fixture Candidate","subjects":[{"subject":"Physics","grade":"A"}]}}`
	deleted := false
	workerServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.Method + " " + r.URL.Path {
		case "POST /lookups":
			fmt.Fprint(w, `{"id":"`+workerID+`","status":"awaiting_verification"}`)
		case "GET /lookups/" + workerID:
			fmt.Fprint(w, `{"id":"`+workerID+`","status":"awaiting_verification"}`)
		case "GET /lookups/" + workerID + "/verification":
			fmt.Fprint(w, `{"image":"aGVsbG8=","width":100,"height":60,"viewportId":"v1"}`)
		case "POST /lookups/" + workerID + "/input":
			fmt.Fprint(w, complete)
		case "DELETE /lookups/" + workerID:
			deleted = true
			w.WriteHeader(204)
		default:
			w.WriteHeader(404)
		}
	}))
	defer workerServer.Close()
	worker := &lookups.Client{BaseURL: workerServer.URL, Options: testfixtures.ExamOptionsClient()}
	handler, _ := testRoutes(t, client, worker, t.TempDir())
	call := caller(handler)
	started := call("POST", "/api/jobs", `{"serviceId":"exams","input":{"exam":"al","year":"2025","indexNumber":"1234567"}}`)
	job := decodeJob(t, started)
	if job.Status != jobs.NeedsInput || job.Pending == nil || job.Pending.Kind != "captcha_image" || job.Pending.ImageURL != "/api/jobs/"+job.ID+"/step/image" {
		t.Fatalf("browser job should wait on an image captcha: %s", started.Body)
	}
	if w := call("GET", "/api/jobs/"+job.ID, ""); w.Code != 200 || decodeJob(t, w).Status != jobs.NeedsInput {
		t.Fatalf("poll: %d %s", w.Code, w.Body)
	}
	if w := call("GET", job.Pending.ImageURL, ""); w.Code != 200 || !strings.Contains(w.Body.String(), `"viewportId":"v1"`) {
		t.Fatalf("image: %d %s", w.Code, w.Body)
	}
	if w := call("POST", "/api/jobs/"+job.ID+"/step", `{"type":"click","x":-1,"y":24}`); w.Code != 400 {
		t.Fatalf("invalid click accepted: %d %s", w.Code, w.Body)
	}
	answered := call("POST", "/api/jobs/"+job.ID+"/step", `{"type":"click","x":12,"y":24,"viewportId":"v1"}`)
	done := decodeJob(t, answered)
	if done.Status != jobs.Done || len(done.Surface) != 1 {
		t.Fatalf("answer should finish with a result surface: %s", answered.Body)
	}
	if w := call("DELETE", "/api/jobs/"+job.ID, ""); w.Code != 200 {
		t.Fatalf("delete: %d %s", w.Code, w.Body)
	}
	if deleted {
		t.Fatal("a finished job has no worker session left to release")
	}
	if w := call("GET", "/api/jobs/"+job.ID, ""); w.Code != 404 {
		t.Fatalf("deleted job readable: %d", w.Code)
	}
	second := decodeJob(t, call("POST", "/api/jobs", `{"serviceId":"exams","input":{"exam":"al","year":"2025","indexNumber":"1234567"}}`))
	if w := call("DELETE", "/api/jobs/"+second.ID, ""); w.Code != 200 || !deleted {
		t.Fatalf("cancelling an open job must release the worker session: %d deleted=%v", w.Code, deleted)
	}
}

func caller(handler http.Handler) func(method, path, body string, origin ...string) *httptest.ResponseRecorder {
	return func(method, path, body string, origin ...string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, path, strings.NewReader(body))
		r.Host = "gov-ai.local"
		r.Header.Set("Origin", "http://gov-ai.local")
		if len(origin) > 0 {
			r.Header.Set("Origin", origin[0])
		}
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		return w
	}
}

func decodeJob(t *testing.T, w *httptest.ResponseRecorder) jobs.Job {
	t.Helper()
	var job jobs.Job
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &job) != nil {
		t.Fatalf("job response: %d %s", w.Code, w.Body)
	}
	return job
}

type fixtureTransport func(*http.Request) (*http.Response, error)

func (f fixtureTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

const fixtureToken = "fixture-human-token-123456789"

func nativeWorker(t *testing.T, body string) *lookups.Client {
	worker := lookups.NewNativeClient()
	worker.Options = testfixtures.ExamOptionsClient()
	worker.HTTP = &http.Client{Transport: fixtureTransport(func(r *http.Request) (*http.Response, error) {
		if r.URL.Host != "result.doenets.lk" || r.URL.Path != "/result/service/AlResult" || r.URL.Query().Get("h-captcha-response") != fixtureToken {
			t.Error("incorrect official request")
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body)), Header: make(http.Header)}, nil
	})}
	return worker
}

const fixtureResult = `{"year":"2025","indexNo":"1234567","name":"Fixture Candidate","subjectResults":[{"subjectName":"Physics","subjectResult":"A"}]}`

func TestNativeCaptchaJobFlow(t *testing.T) {
	client, err := chat.New(t.Context(), "", "unused")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	dbURL := storagetest.DatabaseURL(t)
	handler, manager := testRoutesDB(t, client, nativeWorker(t, fixtureResult), dir, dbURL, nil)
	call := caller(handler)
	started := call("POST", "/api/jobs", `{"serviceId":"exams","input":{"exam":"al","year":"2025","indexNumber":"1234567"}}`)
	job := decodeJob(t, started)
	if job.Status != jobs.NeedsInput || job.Pending == nil || job.Pending.Widget == nil || job.Pending.Widget.Type != "hcaptcha" || len(job.Surface) != 0 {
		t.Fatalf("native job should wait on the hCaptcha widget: %s", started.Body)
	}
	if strings.Contains(started.Body.String(), "1234567") {
		t.Fatal("index number returned in the job")
	}
	path := "/api/jobs/" + job.ID + "/step"
	var success string
	for _, tc := range []struct {
		body, origin string
		code         int
	}{
		{`{"type":"token","token":"short"}`, "http://gov-ai.local", 400},
		{`{"type":"token","token":"` + fixtureToken + `"}`, "https://attacker.example", 403},
		{`{"type":"token","token":"` + fixtureToken + `","extra":true}`, "http://gov-ai.local", 400},
		{`{"type":"token","token":"` + fixtureToken + `"}`, "http://gov-ai.local", 200},
		{`{"type":"token","token":"` + fixtureToken + `"}`, "http://gov-ai.local", 409},
	} {
		w := call("POST", path, tc.body, tc.origin)
		if w.Code != tc.code {
			t.Fatalf("status=%d want=%d body=%s", w.Code, tc.code, w.Body)
		}
		if strings.Contains(w.Body.String(), "fixture-human-token") {
			t.Fatal("token exposed in HTTP response")
		}
		if tc.code == 200 {
			success = w.Body.String()
		}
	}
	if !strings.Contains(success, `"status":"done"`) || !strings.Contains(success, `"surface":[`) {
		t.Fatalf("captcha answer missing result surface: %s", success)
	}
	status := call("GET", "/api/jobs/"+job.ID, "")
	if done := decodeJob(t, status); done.Status != jobs.Done || len(done.Surface) != 1 {
		t.Fatalf("result not kept for the owner: %s", status.Body)
	}
	agent, err := manager.Status(t.Context(), job.ID)
	encoded, _ := json.Marshal(agent)
	if err != nil || agent.Status != jobs.Done || strings.Contains(string(encoded), "Fixture Candidate") || strings.Contains(string(encoded), "surface") || strings.Contains(string(encoded), "fixture-human-token") {
		t.Fatalf("agent view leaks private data: %s %v", encoded, err)
	}
	// Captcha answers are never stored, and private results only encrypted.
	db, err := sql.Open("pgx", dbURL)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var body, ciphertext []byte
	if err = db.QueryRow(`SELECT body, ciphertext FROM jobs WHERE id=$1`, job.ID).Scan(&body, &ciphertext); err != nil {
		t.Fatal(err)
	}
	for _, data := range [][]byte{body, ciphertext} {
		if bytes.Contains(data, []byte(fixtureToken)) || bytes.Contains(data, []byte("Fixture Candidate")) {
			t.Fatal("stored job holds a captcha answer or a plaintext result")
		}
	}
}

func TestJobSurvivesRestart(t *testing.T) {
	client, err := chat.New(t.Context(), "", "unused")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	dbURL := storagetest.DatabaseURL(t)
	store, err := storage.Open(storage.Config{DataDir: dir, DatabaseURL: dbURL})
	if err != nil {
		t.Fatal(err)
	}
	worker := nativeWorker(t, fixtureResult)
	start := httptest.NewRecorder()
	request := httptest.NewRequest("POST", "/api/jobs", strings.NewReader(`{"serviceId":"exams","input":{"exam":"al","year":"2025","indexNumber":"1234567"}}`))
	serve(client, worker, store).ServeHTTP(start, request)
	job := decodeJob(t, start)
	cookie := start.Result().Cookies()[0]
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}

	store, err = storage.Open(storage.Config{DataDir: dir, DatabaseURL: dbURL})
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	handler := serve(client, worker, store)
	call := func(method, path, body string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, path, strings.NewReader(body))
		r.AddCookie(cookie)
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		return w
	}
	if again := decodeJob(t, call("GET", "/api/jobs/"+job.ID, "")); again.Status != jobs.NeedsInput || again.Pending == nil {
		t.Fatalf("job lost on restart: %+v", again)
	}
	done := decodeJob(t, call("POST", "/api/jobs/"+job.ID+"/step", `{"type":"token","token":"`+fixtureToken+`"}`))
	if done.Status != jobs.Done || len(done.Surface) != 1 {
		t.Fatalf("job did not finish after restart: %+v", done)
	}
}

func TestFailedJobHasNoResultSurface(t *testing.T) {
	client, err := chat.New(t.Context(), "", "unused")
	if err != nil {
		t.Fatal(err)
	}
	handler, _ := testRoutes(t, client, nativeWorker(t, `{"errMsge":"No result found"}`), t.TempDir())
	call := caller(handler)
	job := decodeJob(t, call("POST", "/api/jobs", `{"serviceId":"exams","input":{"exam":"al","year":"2025","indexNumber":"1234567"}}`))
	completed := call("POST", "/api/jobs/"+job.ID+"/step", `{"type":"token","token":"`+fixtureToken+`"}`)
	if completed.Code != 200 || strings.Contains(completed.Body.String(), `"surface"`) || !strings.Contains(completed.Body.String(), `"status":"failed"`) {
		t.Fatalf("failed job response: %d %s", completed.Code, completed.Body)
	}
}

func TestLookupWorkerUnavailableIsActionable(t *testing.T) {
	client, err := chat.New(t.Context(), "", "unused")
	if err != nil {
		t.Fatal(err)
	}
	worker := &lookups.Client{BaseURL: "http://127.0.0.1:1", Options: testfixtures.ExamOptionsClient()}
	handler, _ := testRoutes(t, client, worker, t.TempDir())
	w := caller(handler)("POST", "/api/jobs", `{"serviceId":"exams","input":{"exam":"al","year":"2025","indexNumber":"1234567"}}`)
	if w.Code != http.StatusServiceUnavailable || !strings.Contains(w.Body.String(), "start the browser adapter") {
		t.Fatalf("status=%d body=%s", w.Code, w.Body.String())
	}
}

func serve(client *chat.Client, worker *lookups.Client, store *storage.Store) http.Handler {
	manager := jobs.NewManager(store)
	mcpSvc := mcpserver.NewFromRegistry(connectors.Default(connectors.Deps{Lookups: worker, Jobs: manager, BrowserWorkerURL: "http://127.0.0.1:1"}))
	return routes(client, worker, mcpSvc, store, manager)
}

// Existing route cases share a browser session; ownership tests use separate cookie jars.
func testRoutes(t *testing.T, client *chat.Client, worker *lookups.Client, dir string) (http.Handler, *jobs.Manager) {
	t.Helper()
	return testRoutesWith(t, client, worker, dir, nil)
}

// testRoutesWith serves the routes over the given registry; nil means the default connectors.
func testRoutesWith(t *testing.T, client *chat.Client, worker *lookups.Client, dir string, registry *connectors.Registry) (http.Handler, *jobs.Manager) {
	t.Helper()
	return testRoutesDB(t, client, worker, dir, storagetest.DatabaseURL(t), registry)
}

func testRoutesDB(t *testing.T, client *chat.Client, worker *lookups.Client, dir, dbURL string, registry *connectors.Registry) (http.Handler, *jobs.Manager) {
	t.Helper()
	store, err := storage.Open(storage.Config{DataDir: dir, DatabaseURL: dbURL})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	manager := jobs.NewManager(store)
	if registry == nil {
		registry = connectors.Default(connectors.Deps{Lookups: worker, Jobs: manager})
	}
	mcpSvc := mcpserver.NewFromRegistry(registry)
	handler := routes(client, worker, mcpSvc, store, manager)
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
	}), manager
}

func TestJobRequiresStartingBrowserSession(t *testing.T) {
	client, err := chat.New(t.Context(), "", "unused")
	if err != nil {
		t.Fatal(err)
	}
	store, err := storage.Open(storage.Config{DataDir: t.TempDir(), DatabaseURL: storagetest.DatabaseURL(t)})
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	handler := serve(client, nativeWorker(t, fixtureResult), store)
	start := httptest.NewRecorder()
	handler.ServeHTTP(start, httptest.NewRequest("POST", "/api/jobs", strings.NewReader(`{"serviceId":"exams","input":{"exam":"al","year":"2025","indexNumber":"1234567"}}`)))
	item := decodeJob(t, start)
	cookies := start.Result().Cookies()
	if len(cookies) == 0 {
		t.Fatal("missing browser session")
	}
	for _, tc := range []struct{ method, path, body string }{{"GET", "", ""}, {"DELETE", "", ""}, {"POST", "/step", `{"type":"token","token":"` + fixtureToken + `"}`}} {
		denied := httptest.NewRecorder()
		handler.ServeHTTP(denied, httptest.NewRequest(tc.method, "/api/jobs/"+item.ID+tc.path, strings.NewReader(tc.body)))
		if denied.Code != 404 {
			t.Fatalf("other session %s%s: %d", tc.method, tc.path, denied.Code)
		}
	}
	request := httptest.NewRequest("GET", "/api/jobs/"+item.ID, nil)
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
	handler, _ := testRoutes(t, client, worker, t.TempDir())
	req := httptest.NewRequest("POST", "/api/chat", strings.NewReader(`{"messages":[{"role":"user","content":"hi"}],"chatId":"bad id!"}`))
	req.Header.Set("Origin", "http://example.com")
	req.Host = "example.com"
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, req)
	if w.Code != 400 {
		t.Fatalf("status %d %s", w.Code, w.Body.String())
	}
}

func TestSameOriginAcceptsConfiguredPublicOrigins(t *testing.T) {
	old := publicOrigins
	defer func() { publicOrigins = old }()
	req := httptest.NewRequest("POST", "http://backend.internal/api/x", nil)
	req.Header.Set("Origin", "https://app.example")
	publicOrigins = nil
	if sameOrigin(req) {
		t.Fatal("foreign origin accepted without PUBLIC_ORIGIN")
	}
	publicOrigins = parseOrigins(" https://other.example/ , https://app.example")
	if !sameOrigin(req) {
		t.Fatal("configured public origin rejected")
	}
	req.Header.Set("Origin", "https://evil.example")
	if sameOrigin(req) {
		t.Fatal("other origin accepted")
	}
}

func TestMCPEndpointCanBeDisabled(t *testing.T) {
	client, err := chat.New(t.Context(), "", "unused")
	if err != nil {
		t.Fatal(err)
	}
	worker := &lookups.Client{BaseURL: "http://127.0.0.1:1", Options: testfixtures.ExamOptionsClient()}
	handler, _ := testRoutes(t, client, worker, t.TempDir())
	if code := status(handler, "/mcp"); code == 404 {
		t.Fatal("/mcp missing by default")
	}
	t.Setenv("DISABLE_MCP_HTTP", "1")
	handler, _ = testRoutes(t, client, worker, t.TempDir())
	if code := status(handler, "/mcp"); code != 404 {
		t.Fatalf("/mcp served with DISABLE_MCP_HTTP=1: %d", code)
	}
}

func status(h http.Handler, path string) int {
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("GET", path, nil))
	return rec.Code
}
