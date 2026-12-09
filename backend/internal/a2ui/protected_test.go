package a2ui

import (
	"context"
	"encoding/json"
	"errors"
	"gov-ai/backend/internal/connectors/contract"
	"gov-ai/backend/internal/storage"
	"gov-ai/backend/internal/storage/storagetest"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

func secretTool(t *testing.T, got *map[string]any) contract.Tool {
	return contract.Tool{Name: "demo_login", InputSchema: schemaFrom(t, `{"type":"object","properties":{"nic":{"type":"string","pattern":"^\\d{12}$","x-govai-protected":"sensitive"},"password":{"type":"string","minLength":8,"x-govai-protected":"secret"}},"required":["nic","password"]}`),
		Handler: func(_ context.Context, in map[string]any) (contract.Result, error) {
			*got = in
			return contract.Result{Data: Outcome{Summary: "Signed in."}}, nil
		}}
}

func postProtected(h http.Handler, tool, field, body string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(http.MethodPost, "/api/protected/"+tool+"/"+field, strings.NewReader(body))
	r.SetPathValue("tool", tool)
	r.SetPathValue("field", field)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

func TestSecretAndSensitiveFieldsBuildProtectedFieldsWithEmptyHandles(t *testing.T) {
	var got map[string]any
	steps, err := FormFromTool(secretTool(t, &got), map[string]any{"nic": "199012345678", "password": "hunter2hunter2"}, "en")
	if err != nil {
		t.Fatal(err)
	}
	raw := string(steps[0].Surface[0])
	if strings.Contains(raw, "199012345678") || strings.Contains(raw, "hunter2") {
		t.Fatal("prefill of a protected field reached the surface")
	}
	v := view(t, steps[0].Surface)
	// The NIC is sensitive (visible text, "sf" id); the password is a secret (masked, "f" id).
	for _, id := range []string{"sf1", "f2"} {
		if c := v.component(id); c["component"] != "TextField" || c["variant"] != "obscured" {
			t.Fatalf("%s: %v", id, c)
		}
	}
	for _, key := range []string{"nic", "password"} {
		if v.CreateSurface.DataModel[key] != "" {
			t.Fatalf("data model must start with an empty handle: %v", v.CreateSurface.DataModel)
		}
	}
}

func TestProtectedPostReturnsHandleAndNeverEchoesOrLogsTheValue(t *testing.T) {
	var got map[string]any
	tool := secretTool(t, &got)
	store := newTestProtected(t)
	owner := "owner-1"
	kit := &Protected{Store: store, Owner: func(*http.Request) string { return owner }}
	tl := tools{tool.Name: tool}
	var logs strings.Builder
	logSink(t, &logs)
	ph := ProtectedPost(tl, kit)

	nic := postProtected(ph, tool.Name, "nic", `{"value":"199012345678"}`)
	pw := postProtected(ph, tool.Name, "password", `{"value":"correct-horse"}`)
	if nic.Code != 200 || pw.Code != 200 {
		t.Fatalf("%d %d", nic.Code, pw.Code)
	}
	if strings.Contains(nic.Body.String(), "199012345678") || strings.Contains(pw.Body.String(), "correct-horse") {
		t.Fatal("value echoed")
	}
	if !strings.Contains(nic.Body.String(), "pii:") || !strings.Contains(pw.Body.String(), "vault:") {
		t.Fatalf("sensitive goes to the placeholder store, secret to the vault: %s %s", nic.Body, pw.Body)
	}
	if bad := postProtected(ph, tool.Name, "nic", `{"value":"12"}`); bad.Code != 422 || strings.Contains(bad.Body.String(), "12\"") {
		t.Fatalf("pattern enforced server-side: %d", bad.Code)
	}
	if postProtected(ph, tool.Name, "other", `{"value":"x"}`).Code != 404 || postProtected(ph, "nope", "nic", `{"value":"x"}`).Code != 404 {
		t.Fatal("only protected fields of known tools")
	}

	// Submit: handles are swapped for the stored values inside the action, for the owner only.
	handle := func(w *httptest.ResponseRecorder) string {
		s := w.Body.String()
		return s[strings.Index(s, "⟦") : strings.Index(s, "⟧")+len("⟧")]
	}
	body := `{"values":{"nic":"` + handle(nic) + `","password":"` + handle(pw) + `"}}`
	action := FormActionWith(tl, kit)
	if w := post(action, tool.Name, body); w.Code != 200 || got["nic"] != "199012345678" || got["password"] != "correct-horse" {
		t.Fatalf("connector must receive the real values: %d %v", w.Code, got)
	}
	got = nil
	owner = "owner-2"
	if w := post(action, tool.Name, body); w.Code != http.StatusGone || got != nil {
		t.Fatalf("another owner cannot use the handle: %d", w.Code)
	}
	if postProtected(ph, tool.Name, "nic", `{"value":"199012345678"}`).Code != 200 {
		t.Fatal("any session may post its own value")
	}
	if strings.Contains(logs.String(), "199012345678") || strings.Contains(logs.String(), "correct-horse") {
		t.Fatalf("value logged: %s", logs.String())
	}
	owner = ""
	if postProtected(ph, tool.Name, "nic", `{"value":"199012345678"}`).Code != 401 {
		t.Fatal("no session, no store")
	}
}

// logSink captures the standard logger for the test.
func logSink(t *testing.T, sink *strings.Builder) {
	t.Helper()
	log.SetOutput(sink)
	t.Cleanup(func() { log.SetOutput(os.Stderr) })
}

func submitBody(nic, password string) string {
	return `{"values":{"nic":"` + nic + `","password":"` + password + `"}}`
}

func handleFrom(t *testing.T, w *httptest.ResponseRecorder) string {
	t.Helper()
	var out struct{ Handle string }
	if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil || out.Handle == "" {
		t.Fatalf("no handle: %d %s", w.Code, w.Body)
	}
	return out.Handle
}

// A handle works only for the owner, tool and field it was stored for.
func TestProtectedHandlesAreBoundToOwnerToolAndField(t *testing.T) {
	var got map[string]any
	login := secretTool(t, &got)
	other := secretTool(t, &got)
	other.Name = "demo_other"
	tl := tools{login.Name: login, other.Name: other}
	store := newTestProtected(t)
	kit := &Protected{Store: store, Owner: func(*http.Request) string { return "owner-1" }}
	ph := ProtectedPost(tl, kit)
	nic := handleFrom(t, postProtected(ph, login.Name, "nic", `{"value":"199012345678"}`))
	pw := handleFrom(t, postProtected(ph, login.Name, "password", `{"value":"correct-horse"}`))
	action := FormActionWith(tl, kit)
	for name, body := range map[string]string{
		"password handle in the nic field": submitBody(pw, pw),
		"nic handle in the password field": submitBody(nic, nic),
		"handles swapped between fields":   submitBody(pw, nic),
		"made-up handle":                   submitBody(nic, "⟦vault:00000000000000000000000000000000⟧"),
	} {
		got = nil
		if w := post(action, login.Name, body); w.Code != http.StatusGone || got != nil {
			t.Errorf("%s: %d, tool ran=%v", name, w.Code, got != nil)
		}
	}
	got = nil
	if w := post(action, other.Name, submitBody(nic, pw)); w.Code != http.StatusGone || got != nil {
		t.Errorf("handles of one tool used on another: %d", w.Code)
	}
	if w := post(action, login.Name, submitBody(nic, pw)); w.Code != 200 || got["nic"] != "199012345678" {
		t.Fatalf("the right binding still works: %d %v", w.Code, got)
	}
}

// Once a form is accepted its handles are gone; a failed run keeps them so the
// user can retry without retyping.
func TestProtectedHandlesAreConsumedOnlyByASuccessfulSubmit(t *testing.T) {
	var got map[string]any
	fail := false
	tool := secretTool(t, &got)
	run := tool.Handler
	tool.Handler = func(ctx context.Context, in map[string]any) (contract.Result, error) {
		if fail {
			return contract.Result{}, errors.New("portal down")
		}
		return run(ctx, in)
	}
	store := newTestProtected(t)
	kit := &Protected{Store: store, Owner: func(*http.Request) string { return "owner-1" }}
	ph := ProtectedPost(tools{tool.Name: tool}, kit)
	nic := handleFrom(t, postProtected(ph, tool.Name, "nic", `{"value":"199012345678"}`))
	pw := handleFrom(t, postProtected(ph, tool.Name, "password", `{"value":"correct-horse"}`))
	action := FormActionWith(tools{tool.Name: tool}, kit)
	fail = true
	if w := post(action, tool.Name, submitBody(nic, pw)); w.Code != http.StatusBadGateway {
		t.Fatalf("tool failure: %d", w.Code)
	}
	fail = false
	if w := post(action, tool.Name, submitBody(nic, pw)); w.Code != 200 {
		t.Fatalf("a failed run must keep the handles: %d", w.Code)
	}
	got = nil
	if w := post(action, tool.Name, submitBody(nic, pw)); w.Code != http.StatusGone || got != nil {
		t.Fatalf("handles are single use after success: %d", w.Code)
	}
}

// newTestProtected is the real adapter over the real placeholder store.
func newTestProtected(t *testing.T) ProtectedStore {
	t.Helper()
	store, err := storage.Open(storage.Config{DataDir: t.TempDir(), DatabaseURL: storagetest.DatabaseURL(t)})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	return NewMaskedProtected(store.Masker())
}

// Sensitive values live in the placeholder store (their handles unmask there);
// a value the masker cannot place is refused; secrets never enter it.
func TestMaskedProtectedUsesThePlaceholderStoreForSensitiveValuesOnly(t *testing.T) {
	store := newTestProtected(t)
	ctx := context.Background()
	b := Binding{OwnerID: "owner-1", Tool: "demo_login", Field: "index"}
	handle, err := store.StoreSensitive(ctx, b, "1234567")
	if err != nil || !strings.HasPrefix(handle, "⟦pii:exam_index:") {
		t.Fatalf("sensitive handle %q: %v", handle, err)
	}
	if value, err := store.Resolve(ctx, b, handle); err != nil || value != "1234567" {
		t.Fatalf("resolve: %q %v", value, err)
	}
	if _, err := store.Resolve(ctx, Binding{OwnerID: "owner-2", Tool: b.Tool, Field: b.Field}, handle); err == nil {
		t.Fatal("another owner resolved the handle")
	}
	if _, err := store.StoreSensitive(ctx, b, "not a number"); !errors.Is(err, ErrUnrecognised) {
		t.Fatalf("unrecognised value: %v", err)
	}
	secret, err := store.StoreSecret(ctx, b, "hunter2hunter2")
	if err != nil || strings.Contains(secret, "pii") {
		t.Fatalf("secret handle %q: %v", secret, err)
	}
	store.Consume(ctx, secret)
	if _, err := store.Resolve(ctx, b, secret); err == nil {
		t.Fatal("a secret handle is single use")
	}
}

// The same value typed into two fields gets two handles, and a new handle for a field replaces its earlier one.
func TestProtectedHandlesAreOnePerFieldEvenForEqualValues(t *testing.T) {
	store := newTestProtected(t)
	ctx := context.Background()
	a := Binding{OwnerID: "owner-1", Tool: "demo_login", Field: "nic"}
	b := Binding{OwnerID: "owner-1", Tool: "demo_login", Field: "spouseNic"}
	ha, err := store.StoreSensitive(ctx, a, "199012345678")
	if err != nil {
		t.Fatal(err)
	}
	hb, err := store.StoreSensitive(ctx, b, "199012345678")
	if err != nil || ha == hb {
		t.Fatalf("handles %q %q: %v", ha, hb, err)
	}
	for binding, handle := range map[Binding]string{a: ha, b: hb} {
		if _, err := store.Resolve(ctx, binding, handle); err != nil {
			t.Fatalf("%v: %v", binding, err)
		}
	}
	s1, _ := store.StoreSecret(ctx, a, "first-password")
	s2, _ := store.StoreSecret(ctx, a, "second-password")
	if _, err := store.Resolve(ctx, a, s1); err == nil {
		t.Fatal("an older handle for the field stays valid")
	}
	if v, err := store.Resolve(ctx, a, s2); err != nil || v != "second-password" {
		t.Fatalf("latest handle: %q %v", v, err)
	}
}
