package a2ui

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/google/jsonschema-go/jsonschema"

	"gov-ai/backend/internal/connectors/contract"
)

func schemaFrom(t *testing.T, source string) *jsonschema.Schema {
	t.Helper()
	var schema jsonschema.Schema
	if err := json.Unmarshal([]byte(source), &schema); err != nil {
		t.Fatal(err)
	}
	return &schema
}

func doenetsSchema(t *testing.T) *jsonschema.Schema {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("testdata", "doenets_lookup_schema.json"))
	if err != nil {
		t.Fatal(err)
	}
	return schemaFrom(t, string(raw))
}

type tools map[string]contract.Tool

func (m tools) Tool(name string) (contract.Tool, bool) { t, ok := m[name]; return t, ok }

func lookupTool(t *testing.T, handler func(context.Context, map[string]any) (contract.Result, error)) contract.Tool {
	return contract.Tool{Name: "doenets_start_lookup", Description: "Start a results lookup.", InputSchema: doenetsSchema(t), Handler: handler}
}

func checkCalls(c map[string]any) []string {
	var calls []string
	for _, entry := range c["@checks"].([]any) {
		calls = append(calls, entry.(map[string]any)["condition"].(map[string]any)["@call"].(string))
	}
	return calls
}

func TestFormFromToolBuildsDoenetsLookupFromSchema(t *testing.T) {
	steps, err := FormFromTool(lookupTool(t, nil), map[string]any{"exam": "ol", "year": "2025(2026)", "indexNumber": "12345678"}, "en")
	if err != nil || len(steps) != 1 {
		t.Fatalf("steps=%d err=%v", len(steps), err)
	}
	v := view(t, steps[0].Surface)
	if v.CreateSurface.DataModel["exam"].([]any)[0] != "ol" || v.CreateSurface.DataModel["year"] != "2025(2026)" {
		t.Fatalf("prefill not applied exactly: %#v", v.CreateSurface.DataModel)
	}
	if v.CreateSurface.DataModel["indexNumber"] != "" {
		t.Fatalf("a sensitive field must start empty even when the agent passed a value: %#v", v.CreateSurface.DataModel)
	}
	if strings.Contains(string(steps[0].Surface[0]), "12345678") {
		t.Fatal("sensitive prefill reached the surface")
	}
	exam, year, index := v.component("f1"), v.component("f2"), v.component("sf3")
	if exam["component"] != "ChoicePicker" || year["component"] != "TextField" || index["component"] != "TextField" || index["variant"] != "obscured" {
		t.Fatalf("schema types map to components: %v %v %v", exam, year, index)
	}
	if got := checkCalls(index); len(got) != 1 || got[0] != "required" {
		t.Fatalf("a protected field only checks that a handle exists; the server checks the value: index checks: %v", got)
	}
	button := v.component("submit")["action"].(map[string]any)["event"].(map[string]any)
	if button["name"] != "submit:doenets_start_lookup" {
		t.Fatalf("event: %v", button)
	}
	if ctx := button["context"].(map[string]any); len(ctx) != 3 || ctx["indexNumber"].(map[string]any)["@path"] != "/indexNumber" {
		t.Fatalf("context holds bindings only: %v", ctx)
	}
}

func TestFormFromToolGoldenFixture(t *testing.T) {
	steps, err := FormFromTool(lookupTool(t, nil), nil, "en")
	if err != nil {
		t.Fatal(err)
	}
	var pretty any
	_ = json.Unmarshal(steps[0].Surface[0], &pretty)
	encoded, _ := json.MarshalIndent([]any{pretty}, "", "  ")
	got := idSuffix.ReplaceAllString(string(encoded), "_0123456789abcdef01234567") + "\n"
	const name = "form_doenets_lookup.json"
	if os.Getenv("UPDATE_FIXTURES") != "" {
		for _, dir := range []string{"testdata", filepath.Join("..", "..", "..", "frontend", "src", "lib", "a2ui", "fixtures")} {
			if err := os.WriteFile(filepath.Join(dir, name), []byte(got), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		return
	}
	if want, err := os.ReadFile(filepath.Join("testdata", name)); err != nil || string(want) != got {
		t.Fatalf("%s differs; run UPDATE_FIXTURES=1 go test ./internal/a2ui\n%s", name, got)
	}
}

func TestFormFromToolSchemaChecks(t *testing.T) {
	schema := schemaFrom(t, `{"type":"object","properties":{
		"note":{"type":"string","minLength":2,"maxLength":5},
		"count":{"type":"integer"},
		"kind":{"type":"string","enum":["a","b"]}},
		"required":["kind"]}`)
	steps, err := FormFromTool(contract.Tool{Name: "demo_tool", InputSchema: schema}, map[string]any{"kind": "zzz"}, "en")
	if err != nil {
		t.Fatal(err)
	}
	v := view(t, steps[0].Surface)
	// required first, then optional by name: kind, count, note
	kind, count, note := v.component("f1"), v.component("f2"), v.component("f3")
	if kind["component"] != "ChoicePicker" || len(v.CreateSurface.DataModel["kind"].([]any)) != 0 {
		t.Fatalf("a prefill outside the enum must be dropped: %v %v", kind, v.CreateSurface.DataModel)
	}
	if got := checkCalls(kind); len(got) != 1 || got[0] != "required" {
		t.Fatalf("kind checks %v", got)
	}
	if got := checkCalls(count); len(got) != 1 || got[0] != "regex" {
		t.Fatalf("count checks %v", got)
	}
	pattern := note["@checks"].([]any)[0].(map[string]any)["condition"].(map[string]any)["args"].(map[string]any)["pattern"]
	if pattern != `^(?:$|(?:^[\s\S]{2,5}$))$` {
		t.Fatalf("optional length pattern: %v", pattern)
	}
}

func TestFormFromToolFailsClosed(t *testing.T) {
	cases := map[string]string{
		"boolean":        `{"type":"object","properties":{"a":{"type":"boolean"}}}`,
		"protected int":  `{"type":"object","properties":{"pw":{"type":"integer","x-govai-protected":"secret"}}}`,
		"bad kind":       `{"type":"object","properties":{"pw":{"type":"string","x-govai-protected":"public"}}}`,
		"bad regex":      `{"type":"object","properties":{"a":{"type":"string","pattern":"(?=x)"}}}`,
		"bad name":       `{"type":"object","properties":{"a/b":{"type":"string"}}}`,
		"empty":          `{"type":"object"}`,
		"enum int":       `{"type":"object","properties":{"a":{"type":"string","enum":[1]}}}`,
		"long title":     `{"type":"object","properties":{"a":{"type":"string","title":"` + strings.Repeat("t", 101) + `"}}}`,
		"long pattern":   `{"type":"object","properties":{"a":{"type":"string","pattern":"` + strings.Repeat("a", 251) + `"}}}`,
		"flag group":     `{"type":"object","properties":{"a":{"type":"string","pattern":"(?i)x"}}}`,
		"min over max":   `{"type":"object","properties":{"a":{"type":"string","minLength":5,"maxLength":2}}}`,
		"negative min":   `{"type":"object","properties":{"a":{"type":"string","minLength":-1}}}`,
		"long enum":      `{"type":"object","properties":{"a":{"type":"string","enum":["` + strings.Repeat("e", 201) + `"]}}}`,
		"sensitive enum": `{"type":"object","properties":{"a":{"type":"string","enum":["x"],"x-govai-protected":"sensitive"}}}`,
		"untitled step":  `{"type":"object","properties":{"a":{"type":"string"}},"x-govai-steps":[{"title":"","fields":["a"]}]}`,
		"step gap":       `{"type":"object","properties":{"a":{"type":"string"},"b":{"type":"string"}},"x-govai-steps":[{"title":"One","fields":["a"]}]}`,
		"step dup":       `{"type":"object","properties":{"a":{"type":"string"}},"x-govai-steps":[{"title":"One","fields":["a"]},{"title":"Two","fields":["a"]}]}`,
		"step ghost":     `{"type":"object","properties":{"a":{"type":"string"}},"x-govai-steps":[{"title":"One","fields":["a","z"]}]}`,
	}
	for name, source := range cases {
		if steps, err := FormFromTool(contract.Tool{Name: "demo_tool", InputSchema: schemaFrom(t, source)}, nil, "en"); err == nil {
			t.Errorf("%s: expected an error, got %d steps", name, len(steps))
		}
	}
	if _, err := FormFromTool(contract.Tool{Name: "Bad Name", InputSchema: doenetsSchema(t)}, nil, "en"); err == nil {
		t.Error("tool name must be validated")
	}
	if _, err := FormFromTool(lookupTool(t, nil), nil, "fr"); err == nil {
		t.Error("language must be validated")
	}
}

func TestFormFromToolRepeatedRequiredNamesMakeOneField(t *testing.T) {
	schema := schemaFrom(t, `{"type":"object","properties":{"a":{"type":"string"}},"required":["a","a"]}`)
	steps, err := FormFromTool(contract.Tool{Name: "demo_tool", InputSchema: schema}, nil, "en")
	if err != nil || len(steps[0].Fields) != 1 {
		t.Fatalf("%v %v", steps, err)
	}
}

func TestFormFromToolMultiStepEmitsOneSurfacePerStep(t *testing.T) {
	schema := schemaFrom(t, `{"type":"object","properties":{
		"name":{"type":"string","title":"Full name"},"email":{"type":"string"},"district":{"type":"string","enum":["Colombo","Kandy"]}},
		"required":["name","district"],
		"x-govai-steps":[{"title":"About you","fields":["name","email"]},{"title":"Where","fields":["district"]}]}`)
	steps, err := FormFromTool(contract.Tool{Name: "demo_apply", InputSchema: schema}, nil, "en")
	if err != nil || len(steps) != 2 {
		t.Fatalf("steps=%d err=%v", len(steps), err)
	}
	first, second := view(t, steps[0].Surface), view(t, steps[1].Surface)
	if first.CreateSurface.SurfaceID == second.CreateSurface.SurfaceID {
		t.Fatal("each step is its own surface")
	}
	if first.component("title")["text"] != "### About you" || len(first.CreateSurface.DataModel) != 2 || len(second.CreateSurface.DataModel) != 1 {
		t.Fatalf("steps hold only their own fields: %v %v", first.CreateSurface.DataModel, second.CreateSurface.DataModel)
	}
	next := first.component("submit")["action"].(map[string]any)["event"].(map[string]any)["name"]
	last := second.component("submit")["action"].(map[string]any)["event"].(map[string]any)["name"]
	if next != "next:demo_apply" || last != "submit:demo_apply" {
		t.Fatalf("only the last step submits: %v %v", next, last)
	}
}

// protectedKit is a Protected backed by the stand-in store with one owner,
// plus a helper that stores a value for the lookup tool's index field and
// returns its handle (what the browser gets back from the protected-post route).
func protectedKit(t *testing.T) (*Protected, func(value string) string) {
	t.Helper()
	store := newTestProtected(t)
	kit := &Protected{Store: store, Owner: func(*http.Request) string { return "owner-1" }}
	return kit, func(value string) string {
		handle, err := store.StoreSensitive(context.Background(), Binding{OwnerID: "owner-1", Tool: "doenets_start_lookup", Field: "indexNumber"}, value)
		if err != nil {
			t.Fatal(err)
		}
		return handle
	}
}

func post(handler http.Handler, tool, body string) *httptest.ResponseRecorder {
	request := httptest.NewRequest(http.MethodPost, "/api/forms/"+tool+"/submit", strings.NewReader(body))
	request.SetPathValue("tool", tool)
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	return recorder
}

func TestFormActionCallsToolWithoutModelAndReturnsNoteAndSurface(t *testing.T) {
	var received map[string]any
	result, err := ExamResult(ResultData{Exam: "G.C.E. Advanced Level", Year: "2025", CandidateName: "Candidate", Subjects: []ResultSubject{{Subject: "Physics", Grade: "A"}}})
	if err != nil {
		t.Fatal(err)
	}
	tool := lookupTool(t, func(_ context.Context, in map[string]any) (contract.Result, error) {
		received = in
		return contract.Result{Data: Outcome{Summary: "Lookup started.", A2UI: result}}, nil
	})
	kit, handle := protectedKit(t)
	mux := http.NewServeMux()
	mux.Handle("POST /api/forms/{tool}/submit", FormActionWith(tools{tool.Name: tool}, kit))
	ts := httptest.NewServer(mux)
	defer ts.Close()
	response, err := http.Post(ts.URL+"/api/forms/"+tool.Name+"/submit", "application/json",
		bytes.NewBufferString(`{"values":{"exam":"al","year":"2025","indexNumber":"`+handle("1234567")+`"}}`))
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	var out struct {
		Note string            `json:"note"`
		A2UI []json.RawMessage `json:"a2ui"`
	}
	if err := json.NewDecoder(response.Body).Decode(&out); err != nil || response.StatusCode != 200 {
		t.Fatalf("status=%d err=%v", response.StatusCode, err)
	}
	if received["exam"] != "al" || received["indexNumber"] != "1234567" || len(received) != 3 {
		t.Fatalf("handler input: %v", received)
	}
	if out.Note != "The user submitted the doenets_start_lookup form. Lookup started." || strings.Contains(out.Note, "1234567") || len(out.A2UI) != 1 {
		t.Fatalf("note=%q surface=%d", out.Note, len(out.A2UI))
	}
	if response.Header.Get("Cache-Control") != "no-store" {
		t.Fatal("responses are private")
	}
}

func TestFormActionRejectsInvalidSubmissionsBeforeCallingTheTool(t *testing.T) {
	var calls atomic.Int32
	tool := lookupTool(t, func(context.Context, map[string]any) (contract.Result, error) {
		calls.Add(1)
		return contract.Result{}, nil
	})
	kit, handle := protectedKit(t)
	handler := FormActionWith(tools{tool.Name: tool}, kit)
	good := handle("1234567")
	bad := map[string]string{
		"missing required":          `{"values":{"exam":"al","year":"2025"}}`,
		"not in enum":               `{"values":{"exam":"mba","year":"2025","indexNumber":"` + good + `"}}`,
		"pattern":                   `{"values":{"exam":"al","year":"2025","indexNumber":"` + handle("123456") + `"}}`,
		"extra field":               `{"values":{"exam":"al","year":"2025","indexNumber":"` + good + `","admin":"1"}}`,
		"non string":                `{"values":{"exam":"al","year":"2025","indexNumber":1234567}}`,
		"typed value, not a handle": `{"values":{"exam":"al","year":"2025","indexNumber":"1234567"}}`,
		"extra key":                 `{"values":{},"model":"x"}`,
		"not json":                  `nope`,
	}
	for name, body := range bad {
		if code := post(handler, tool.Name, body).Code; code < 400 || code >= 500 {
			t.Errorf("%s: status %d", name, code)
		}
	}
	if post(handler, "unknown_tool", `{"values":{}}`).Code != http.StatusNotFound {
		t.Error("unknown tool is 404")
	}
	if calls.Load() != 0 {
		t.Fatalf("tool ran %d times for invalid submissions", calls.Load())
	}
}

func TestFormActionKeepsHandlerErrorsAndBadSurfacesFromTheUser(t *testing.T) {
	leaky := lookupTool(t, func(context.Context, map[string]any) (contract.Result, error) {
		return contract.Result{}, errors.New("portal rejected index 1234567")
	})
	kit, handle := protectedKit(t)
	body := `{"values":{"exam":"al","year":"2025","indexNumber":"` + handle("1234567") + `"}}`
	recorder := post(FormActionWith(tools{leaky.Name: leaky}, kit), leaky.Name, body)
	if recorder.Code != http.StatusBadGateway || strings.Contains(recorder.Body.String(), "1234567") {
		t.Fatalf("error must be generic: %d %s", recorder.Code, recorder.Body)
	}
	unsafe := lookupTool(t, func(context.Context, map[string]any) (contract.Result, error) {
		return contract.Result{Data: Outcome{A2UI: []json.RawMessage{json.RawMessage(`{"version":"1.0","createSurface":{}}`)}}}, nil
	})
	if code := post(FormActionWith(tools{unsafe.Name: unsafe}, kit), unsafe.Name, body).Code; code != http.StatusBadGateway {
		t.Fatalf("a result surface that fails validation is not forwarded: %d", code)
	}
	panicking := lookupTool(t, func(context.Context, map[string]any) (contract.Result, error) { panic("boom") })
	if code := post(FormActionWith(tools{panicking.Name: panicking}, kit), panicking.Name, body).Code; code != http.StatusBadGateway {
		t.Fatalf("a panicking handler is contained: %d", code)
	}
}

func TestFormActionConvertsIntegersAndDropsEmptyOptionals(t *testing.T) {
	var received map[string]any
	tool := contract.Tool{Name: "demo_count", InputSchema: schemaFrom(t, `{"type":"object","properties":{"count":{"type":"integer"},"note":{"type":"string"}},"required":["count"]}`),
		Handler: func(_ context.Context, in map[string]any) (contract.Result, error) {
			received = in
			return contract.Result{}, nil
		}}
	if code := post(FormAction(tools{tool.Name: tool}), tool.Name, `{"values":{"count":"42","note":""}}`).Code; code != 200 {
		t.Fatalf("status %d", code)
	}
	if received["count"] != int64(42) || len(received) != 1 {
		t.Fatalf("input: %#v", received)
	}
	if code := post(FormAction(tools{tool.Name: tool}), tool.Name, `{"values":{"count":"4x"}}`).Code; code != http.StatusUnprocessableEntity {
		t.Fatalf("status %d", code)
	}
}

func TestGetServiceFormReturnsSurfacesForTheUIAndAStatusLineForTheAgent(t *testing.T) {
	tool := lookupTool(t, nil)
	result, err := GetServiceForm(tools{tool.Name: tool}, tool.Name, map[string]any{"exam": "al"}, "en")
	out := OutcomeOf(result.Data)
	if err != nil || len(out.A2UI) != 1 || Validate(out.A2UI) != nil {
		t.Fatalf("surface=%d err=%v", len(out.A2UI), err)
	}
	if strings.Contains(out.Summary, "al") && strings.Contains(out.Summary, "exam") {
		t.Fatalf("summary should not repeat values: %q", out.Summary)
	}
	if _, err := GetServiceForm(tools{tool.Name: tool}, "nope", nil, "en"); err == nil {
		t.Fatal("unknown tool must fail")
	}
}

func TestFormSurfaceIDIsStableAndUpdatesInPlace(t *testing.T) {
	tool := lookupTool(t, nil)
	a, err := FormFromTool(tool, nil, "en")
	if err != nil {
		t.Fatal(err)
	}
	b, _ := FormFromTool(tool, nil, "en")
	idOf := func(m json.RawMessage) string { return view(t, []json.RawMessage{m}).CreateSurface.SurfaceID }
	id := idOf(a[0].Surface[0])
	if id != idOf(b[0].Surface[0]) || id != FormSurfaceID(tool.Name, 0) || id == FormSurfaceID(tool.Name, 1) {
		t.Fatalf("form surface ids must be stable per tool and step: %s", id)
	}
	messages, err := FormUpdate(tool, 0, map[string]any{"exam": "al"})
	if err != nil {
		t.Fatal(err)
	}
	if err := Validate(messages); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(messages[0]), `"updateComponents"`) || !strings.Contains(string(messages[0]), id) || !strings.Contains(string(messages[1]), `"updateDataModel"`) {
		t.Fatalf("update shape: %s", messages)
	}
	if _, err := FormUpdate(tool, 5, nil); err == nil {
		t.Fatal("an unknown step must fail")
	}
}

func TestFormStepActionServesLaterStepsAndFormUpdateSkipsSensitiveFields(t *testing.T) {
	schema := schemaFrom(t, `{"type":"object","properties":{
		"name":{"type":"string"},"nic":{"type":"string","x-govai-protected":"sensitive"},"district":{"type":"string","enum":["Colombo","Kandy"]}},
		"x-govai-steps":[{"title":"About you","fields":["name","nic"]},{"title":"Where","fields":["district"]}]}`)
	tool := contract.Tool{Name: "demo_apply", InputSchema: schema}
	handler := FormStepAction(stubTools{tool})
	call := func(path string) *httptest.ResponseRecorder {
		r := httptest.NewRequest("POST", path, nil)
		r.SetPathValue("tool", "demo_apply")
		r.SetPathValue("step", path[strings.LastIndex(path, "/")+1:])
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		return w
	}
	if w := call("/api/forms/demo_apply/steps/1"); w.Code != 200 || !strings.Contains(w.Body.String(), FormSurfaceID("demo_apply", 1)) {
		t.Fatalf("step 1: %d %s", w.Code, w.Body)
	}
	if w := call("/api/forms/demo_apply/steps/2"); w.Code != 404 {
		t.Fatalf("a step past the end: %d", w.Code)
	}
	messages, err := FormUpdate(tool, 0, map[string]any{"name": "Nimal"})
	if err != nil {
		t.Fatal(err)
	}
	if joined := fmt.Sprintf("%s", messages[1:]); !strings.Contains(joined, "/name") || strings.Contains(joined, "/nic") {
		t.Fatalf("a sensitive field must not be written by an update: %s", joined)
	}
}

type stubTools struct{ tool contract.Tool }

func (s stubTools) Tool(name string) (contract.Tool, bool) { return s.tool, name == s.tool.Name }

func TestGetServiceFormShowsOnlyTheFirstStepOfAMultiStepForm(t *testing.T) {
	tool := contract.Tool{Name: "demo_steps", InputSchema: schemaFrom(t, `{"type":"object","properties":{"a":{"type":"string"},"b":{"type":"string"}},"x-govai-steps":[{"title":"One","fields":["a"]},{"title":"Two","fields":["b"]}]}`)}
	result, err := GetServiceForm(tools{tool.Name: tool}, tool.Name, nil, "en")
	out := OutcomeOf(result.Data)
	if err != nil || len(out.A2UI) != 1 || Validate(out.A2UI) != nil {
		t.Fatalf("the UI takes one surface per reply; later steps come from the steps route: surfaces=%d err=%v", len(out.A2UI), err)
	}
	if !strings.Contains(string(out.A2UI[0]), FormSurfaceID(tool.Name, 0)) {
		t.Fatal("the first step is shown")
	}
}
