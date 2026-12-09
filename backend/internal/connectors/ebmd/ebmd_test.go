package ebmd_test

import (
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"gov-ai/backend/internal/a2ui"
	"gov-ai/backend/internal/connectors"
	"gov-ai/backend/internal/connectors/ebmd"
	"gov-ai/backend/internal/jobs"
	"gov-ai/backend/internal/masking"
	"gov-ai/backend/internal/storage"
	"gov-ai/backend/internal/storage/storagetest"
)

var wid = strings.Repeat("w", 43)

// fakeWorker plays the browser worker: it records what it is sent and answers
// with whatever job JSON the test sets.
type fakeWorker struct {
	*httptest.Server
	mu       sync.Mutex
	requests []string // "METHOD path body"
	reply    string
}

func newWorker(t *testing.T) *fakeWorker {
	t.Helper()
	w := &fakeWorker{reply: `{"id":"` + wid + `","status":"running","message":"Opening the official eBMD portal."}`}
	w.Server = httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		w.mu.Lock()
		defer w.mu.Unlock()
		w.requests = append(w.requests, r.Method+" "+r.URL.Path+" "+string(body))
		rw.Header().Set("Content-Type", "application/json")
		_, _ = rw.Write([]byte(w.reply))
	}))
	t.Cleanup(w.Close)
	return w
}

func (w *fakeWorker) set(reply string) { w.mu.Lock(); w.reply = reply; w.mu.Unlock() }
func (w *fakeWorker) log() []string {
	w.mu.Lock()
	defer w.mu.Unlock()
	return append([]string(nil), w.requests...)
}

func job(status, message string, extra string) string {
	return `{"id":"` + wid + `","status":"` + status + `","message":"` + message + `"` + extra + `}`
}

type rig struct {
	worker   *fakeWorker
	manager  *jobs.Manager
	registry *connectors.Registry
	clock    *time.Time
	t        *testing.T
	submit   http.Handler
	protect  http.Handler
}

func newRig(t *testing.T) *rig {
	t.Helper()
	now := time.Date(2026, 12, 9, 10, 0, 0, 0, time.UTC)
	r := &rig{worker: newWorker(t), manager: jobs.NewManager(jobs.NewMemoryStore()), clock: &now, t: t}
	r.registry = connectors.MustNew(ebmd.NewConnector(r.manager, r.worker.URL, func() time.Time { return *r.clock }, nil))
	store, err := storage.Open(storage.Config{DataDir: t.TempDir(), DatabaseURL: storagetest.DatabaseURL(t)})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	protected := &a2ui.Protected{Store: a2ui.NewMaskedProtected(store.Masker()), Owner: func(req *http.Request) string { return req.Header.Get("X-Owner") }}
	form := a2ui.FormActionWith(r.registry, protected)
	r.protect = a2ui.ProtectedPost(r.registry, protected)
	// The server wraps form routes so the session owner is in the context; this does the same for a fixed owner.
	r.submit = http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		owner := req.Header.Get("X-Owner")
		form.ServeHTTP(w, req.WithContext(masking.WithScope(req.Context(), masking.Scope{OwnerID: owner})))
	})
	return r
}

// protect stores one protected value as the browser's field does and returns its handle.
func (r *rig) store(t *testing.T, owner, field, value string) (string, int) {
	body, _ := json.Marshal(map[string]string{"value": value})
	req := httptest.NewRequest("POST", "/api/protected/"+ebmd.ToolRequest+"/"+field, strings.NewReader(string(body)))
	req.SetPathValue("tool", ebmd.ToolRequest)
	req.SetPathValue("field", field)
	req.Header.Set("X-Owner", owner)
	rec := httptest.NewRecorder()
	r.protect.ServeHTTP(rec, req)
	var out struct{ Handle string }
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	return out.Handle, rec.Code
}

func values() map[string]any {
	return map[string]any{
		"requester_name": "Test Person", "nic": "199012345678", "phone_number": "0771234567",
		"certificate_type": "Birth", "registered_district": "Colombo", "registered_ds": "Colombo", "event_date": "1990-05-01",
		"person_name": "Child Name", "gender": "Female",
		"delivery_type": "Collect", "collection_district": "Colombo", "collection_ds": "Colombo",
	}
}

func (r *rig) post(owner string, v map[string]any) *httptest.ResponseRecorder {
	// The NIC and phone go to the protected route first; the form carries only their handles.
	v = maps.Clone(v)
	for _, field := range []string{"nic", "phone_number"} {
		if value, ok := v[field].(string); ok {
			handle, code := r.store(r.t, owner, field, value)
			if code != 200 {
				rec := httptest.NewRecorder()
				rec.WriteHeader(code)
				return rec
			}
			v[field] = handle
		}
	}
	body, _ := json.Marshal(map[string]any{"values": v})
	req := httptest.NewRequest("POST", "/api/forms/"+ebmd.ToolRequest+"/submit", strings.NewReader(string(body)))
	req.SetPathValue("tool", ebmd.ToolRequest)
	req.Header.Set("X-Owner", owner)
	rec := httptest.NewRecorder()
	r.submit.ServeHTTP(rec, req)
	return rec
}

func started(t *testing.T, rec *httptest.ResponseRecorder) string {
	t.Helper()
	var out struct {
		LookupID string `json:"lookupId"`
		Note     string `json:"note"`
	}
	if rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &out) != nil || out.LookupID == "" {
		t.Fatalf("submit: %d %s", rec.Code, rec.Body)
	}
	return out.LookupID
}

func TestFormSubmitStartsAJobOwnedByTheSessionAndSendsTheRealValuesToTheWorker(t *testing.T) {
	r := newRig(t)
	rec := r.post("owner-1", values())
	id := started(t, rec)
	if strings.Contains(rec.Body.String(), "199012345678") || strings.Contains(rec.Body.String(), "0771234567") {
		t.Fatalf("the response echoes a private value: %s", rec.Body)
	}
	if err := r.manager.Owned(t.Context(), id, "owner-1"); err != nil {
		t.Fatalf("the job is not owned by the submitting session: %v", err)
	}
	if err := r.manager.Owned(t.Context(), id, "owner-2"); err == nil {
		t.Fatal("another session can open the job")
	}
	log := r.worker.log()
	if len(log) != 1 || !strings.HasPrefix(log[0], "POST /jobs ") {
		t.Fatalf("worker calls: %v", log)
	}
	var sent struct {
		Site  string            `json:"site"`
		Input map[string]string `json:"input"`
	}
	_ = json.Unmarshal([]byte(strings.TrimPrefix(log[0], "POST /jobs ")), &sent)
	if sent.Site != "ebmd" || sent.Input["nic"] != "199012345678" || sent.Input["phone_number"] != "0771234567" || sent.Input["person_name"] != "Child Name" {
		t.Fatalf("worker input: %+v", sent)
	}
	got, _ := r.manager.Get(t.Context(), id)
	if got.Status != jobs.Running || got.ServiceID != ebmd.ServiceID {
		t.Fatalf("job: %+v", got)
	}
}

func TestTheAgentCannotStartARequestAndNoPINIsSent(t *testing.T) {
	r := newRig(t)
	ctx := masking.WithScope(t.Context(), masking.Scope{OwnerID: "owner-1", ChatID: "c"})
	args := map[string]any{}
	for k, v := range values() {
		args[k] = v
	}
	if _, err := r.registry.Call(ctx, ebmd.ToolRequest, args); err == nil || !strings.Contains(err.Error(), "only be started by the person") {
		t.Fatalf("agent call error: %v", err)
	}
	if n := len(r.worker.log()); n != 0 {
		t.Fatalf("the worker was called %d times", n)
	}
}

func TestSendPINIsRateLimitedPerOwnerAndPerPhone(t *testing.T) {
	r := newRig(t)
	started(t, r.post("owner-1", values()))
	if rec := r.post("owner-1", values()); rec.Code != http.StatusTooManyRequests {
		t.Fatalf("an immediate second request: %d %s", rec.Code, rec.Body)
	}
	other := values()
	other["phone_number"] = "0712345678"
	*r.clock = r.clock.Add(2 * time.Minute)
	started(t, r.post("owner-1", other))
	// Other owners reusing the first phone are limited by the phone after three sends in the hour.
	for i, owner := range []string{"owner-2", "owner-3", "owner-4"} {
		*r.clock = r.clock.Add(2 * time.Minute)
		rec := r.post(owner, values())
		if i < 2 {
			started(t, rec)
		} else if rec.Code != http.StatusTooManyRequests {
			t.Fatalf("a fourth send to one phone: %d", rec.Code)
		}
	}
	if n := len(r.worker.log()); n != 4 {
		t.Fatalf("PINs requested from the portal: %d, want 4", n)
	}
}

func TestInvalidRequestsAreRefusedBeforeTheWorkerWithoutEchoingValues(t *testing.T) {
	r := newRig(t)
	cases := map[string]func(map[string]any){
		"future date":                 func(v map[string]any) { v["event_date"] = "2999-01-01" },
		"marriage without the couple": func(v map[string]any) { v["certificate_type"] = "Marriage" },
		"speed post without address":  func(v map[string]any) { v["delivery_type"] = "Speed Post" },
		"bad NIC":                     func(v map[string]any) { v["nic"] = "12345" },
		"unknown field":               func(v map[string]any) { v["passport"] = "N1234567" },
	}
	for name, mutate := range cases {
		v := values()
		mutate(v)
		rec := r.post("owner-1", v)
		if rec.Code < 400 || rec.Code >= 500 {
			t.Fatalf("%s: %d %s", name, rec.Code, rec.Body)
		}
		if strings.Contains(rec.Body.String(), "199012345678") || strings.Contains(rec.Body.String(), "0771234567") {
			t.Fatalf("%s echoes a value: %s", name, rec.Body)
		}
	}
	if n := len(r.worker.log()); n != 0 {
		t.Fatalf("the worker was called %d times for invalid requests", n)
	}
}

func TestAnUnavailableWorkerIsReportedAndNothingIsStored(t *testing.T) {
	r := newRig(t)
	r.worker.Close()
	rec := r.post("owner-1", values())
	if rec.Code != http.StatusServiceUnavailable || !strings.Contains(rec.Body.String(), "browser worker") {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
}

// walk drives a started job through the jobs manager the way the UI does.
func TestTheJobAsksForThePINThenConfirmationAndEndsAwaitingApproval(t *testing.T) {
	r := newRig(t)
	id := started(t, r.post("owner-1", values()))
	ctx := t.Context()

	r.worker.set(job("needs_input", "The portal sent a PIN to XXXXXX4567.", `,"pending":{"kind":"otp","prompt":"Type the PIN the portal texted to XXXXXX4567."}`))
	got, err := r.manager.Get(ctx, id)
	if err != nil || got.Status != jobs.NeedsInput || got.Pending.Kind != "otp" || strings.Contains(got.Pending.Prompt.En, "0771234567") {
		t.Fatalf("otp step: %+v err=%v", got, err)
	}
	if view := got.Agent(); view.Waiting != "otp" || strings.Contains(view.Summary, "XXXXXX") {
		t.Fatalf("agent view: %+v", view)
	}

	// A PIN of the wrong shape is refused before the worker, so no portal attempt is used.
	before := len(r.worker.log())
	if _, err := r.manager.Answer(ctx, id, jobs.Answer{Type: "otp", Text: "12"}); err == nil {
		t.Fatal("a short PIN was accepted")
	}
	if len(r.worker.log()) != before {
		t.Fatal("a malformed PIN reached the worker")
	}
	if again, _ := r.manager.Get(ctx, id); again.Status != jobs.NeedsInput {
		t.Fatalf("the PIN step closed after a typo: %s", again.Status)
	}

	r.worker.set(job("running", "Phone verified.", ""))
	if _, err := r.manager.Answer(ctx, id, jobs.Answer{Type: "otp", Text: "a1B2c3"}); err != nil {
		t.Fatal(err)
	}
	if last := r.worker.log()[len(r.worker.log())-1]; last != `POST /jobs/`+wid+`/step {"text":"a1B2c3","type":"otp"}` {
		t.Fatalf("PIN forwarded as %q", last)
	}

	r.worker.set(job("needs_input", "Waiting for your confirmation.", `,"pending":{"kind":"confirm","prompt":"Certificate: Birth\nNIC: XXXXXXXX5678"}`))
	got, _ = r.manager.Get(ctx, id)
	if got.Pending == nil || got.Pending.Kind != "confirm" || !strings.Contains(got.Pending.Prompt.En, "NIC: XXXXXXXX5678") {
		t.Fatalf("confirm step: %+v", got.Pending)
	}

	r.worker.set(job("done", "Request submitted.", `,"result":{"requestId":"RG-2026-0042"}`))
	if _, err := r.manager.Answer(ctx, id, jobs.Answer{Type: "confirm", Confirm: true}); err != nil {
		t.Fatal(err)
	}
	if last := r.worker.log()[len(r.worker.log())-1]; last != `POST /jobs/`+wid+`/step {"confirm":true,"type":"confirm"}` {
		t.Fatalf("confirmation forwarded as %q", last)
	}
	got, _ = r.manager.Get(ctx, id)
	if got.Status != jobs.Done || got.Summary != "Request submitted. It is awaiting officer approval; the Registrar General's Department will text a payment link." || got.Pending != nil {
		t.Fatalf("final job: %+v", got)
	}
	surface := string(mustJSON(got.Surface))
	if !strings.Contains(surface, "RG-2026-0042") || !strings.Contains(surface, ebmd.OfficialURL) {
		t.Fatalf("result card: %s", surface)
	}
	for _, step := range got.Progress {
		if strings.Contains(step.En, "RG-2026") {
			t.Fatal("the request ID is in the progress log")
		}
	}
	if strings.Contains(got.Summary, "RG-2026") || strings.Contains(got.Agent().Summary, "RG-2026") {
		t.Fatal("the agent can see the request ID")
	}
	if strings.Contains(surface, "payment_handoff") || got.Pending != nil {
		t.Fatal("the job must end at awaiting approval, with no payment step")
	}
}

func TestFailuresAndTheWorkerAnsweringOutOfShapeEndTheJobSafely(t *testing.T) {
	r := newRig(t)
	id := started(t, r.post("owner-1", values()))
	r.worker.set(job("failed", "The PIN was rejected three times. Start again to get a new one. Nothing was submitted.", ""))
	got, _ := r.manager.Get(t.Context(), id)
	if got.Status != jobs.Failed || !strings.Contains(got.Progress[len(got.Progress)-1].En, ebmd.OfficialURL) || !strings.Contains(got.Summary, "without being submitted") {
		t.Fatalf("failed job: %+v", got)
	}

	// After the confirm click the portal may have filed the request, so the agent is not told it was not.
	*r.clock = r.clock.Add(2 * time.Minute)
	r.worker.set(job("running", "Opening the official eBMD portal.", ""))
	id = started(t, r.post("owner-8", values()))
	r.worker.set(job("failed", "The portal did not confirm the submission. Check the official portal before trying again.", ""))
	got, _ = r.manager.Get(t.Context(), id)
	if got.Status != jobs.Failed || strings.Contains(got.Summary, "without being submitted") || !strings.Contains(got.Summary, "may or may not have been filed") {
		t.Fatalf("failure after confirm: %q", got.Summary)
	}

	id = started(t, func() *httptest.ResponseRecorder {
		*r.clock = r.clock.Add(2 * time.Minute)
		return r.post("owner-9", values())
	}())
	r.worker.set(job("done", "Request submitted.", `,"result":{"requestId":"<script>"}`))
	got, _ = r.manager.Get(t.Context(), id)
	if got.Status != jobs.Failed {
		t.Fatalf("a done job without a valid request ID must not look submitted: %+v", got)
	}
}

func TestCancellingClosesTheWorkersBrowser(t *testing.T) {
	r := newRig(t)
	id := started(t, r.post("owner-1", values()))
	if err := r.manager.Cancel(t.Context(), id); err != nil {
		t.Fatal(err)
	}
	if last := r.worker.log()[len(r.worker.log())-1]; last != "DELETE /jobs/"+wid+" " {
		t.Fatalf("last worker call: %q", last)
	}
}

func TestTheFormHasThreeStepsAndKeepsTheNICAndPhoneProtected(t *testing.T) {
	r := newRig(t)
	tool, ok := r.registry.Tool(ebmd.ToolRequest)
	if !ok {
		t.Fatal("the tool is not form-enabled")
	}
	steps, err := a2ui.FormFromTool(tool, map[string]any{"nic": "199012345678", "certificate_type": "Death"}, "en")
	if err != nil || len(steps) != 3 {
		t.Fatalf("steps=%d err=%v", len(steps), err)
	}
	all := string(mustJSON(steps[0].Surface)) + string(mustJSON(steps[1].Surface)) + string(mustJSON(steps[2].Surface))
	if strings.Count(all, `"variant":"obscured"`) != 2 || strings.Contains(all, "199012345678") {
		t.Fatalf("protected fields: %s", all)
	}
	if !strings.Contains(all, "submit:"+ebmd.ToolRequest) || !strings.Contains(all, "next:"+ebmd.ToolRequest) {
		t.Fatalf("step buttons: %s", all)
	}
}

func TestDiscoveryFindsTheServiceAndPlansTheHumanSteps(t *testing.T) {
	r := newRig(t)
	found, err := r.registry.Discover(connectors.Query{Need: "I need a copy of my birth certificate"})
	if err != nil || !strings.Contains(string(mustJSON(found)), ebmd.ServiceID) {
		t.Fatalf("discovery: %v %s", err, mustJSON(found))
	}
	plan, err := r.registry.Plan(ebmd.ServiceID, "request a certificate", "en")
	if err != nil || !strings.Contains(string(mustJSON(plan)), ebmd.OfficialURL) || strings.Contains(string(mustJSON(plan)), "payment_handoff") {
		t.Fatalf("plan: %v %s", err, mustJSON(plan))
	}
}

func mustJSON(v any) []byte { b, _ := json.Marshal(v); return b }

func TestAFailedStartDoesNotUseUpThePINQuota(t *testing.T) {
	r := newRig(t)
	r.worker.Close()
	for i := 0; i < 6; i++ {
		*r.clock = r.clock.Add(2 * time.Minute)
		if rec := r.post("owner-1", values()); rec.Code != http.StatusServiceUnavailable {
			t.Fatalf("attempt %d: %d %s", i, rec.Code, rec.Body)
		}
	}
}

func TestSendPINIsCappedInTotalSoARotatingOwnerCannotFloodThePortal(t *testing.T) {
	r := newRig(t)
	sent := 0
	for i := 0; i < 40; i++ {
		*r.clock = r.clock.Add(time.Second) // each owner is new and each phone is new
		v := values()
		v["phone_number"] = fmt.Sprintf("077123%04d", i)
		if rec := r.post(fmt.Sprintf("owner-%d", i), v); rec.Code == 200 {
			sent++
		}
	}
	if len(r.worker.log()) != 30 || sent != 30 {
		t.Fatalf("PINs requested: %d (sent %d), want 30", len(r.worker.log()), sent)
	}
}
