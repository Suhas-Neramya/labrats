package connectors

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"gov-ai/backend/internal/a2ui"
	"gov-ai/backend/internal/connectors/contract"
	"gov-ai/backend/internal/jobs"
	"gov-ai/backend/internal/lookups"
	"gov-ai/backend/internal/masking"
)

type fakeConnector struct {
	agency   contract.Agency
	services []contract.Service
	tools    []contract.Tool
}

func (f fakeConnector) Agency() contract.Agency      { return f.agency }
func (f fakeConnector) Services() []contract.Service { return f.services }
func (f fakeConnector) Tools() []contract.Tool       { return f.tools }

func fake(agencyID string, tools ...contract.Tool) fakeConnector {
	return fakeConnector{
		agency: contract.Agency{ID: agencyID, Name: contract.I18n{En: "Fake agency", Si: "ව්‍යාජ"}, HomeURL: "https://example.gov.lk/"},
		services: []contract.Service{{
			ID: "drp-nic-info", AgencyID: agencyID, Category: "identity", Kind: contract.KindInfo, Connected: true,
			Title: contract.I18n{En: "NIC requirements", Si: "ජා.හැ.කා. අවශ්‍යතා"}, OfficialURL: "https://drp.gov.lk/",
			Steps: []contract.I18n{{En: "Bring your birth certificate."}}, Keywords: []string{"nic"},
		}},
		tools: tools,
	}
}

func echoTool(name string) contract.Tool {
	return contract.NewTool(name, "Echo.", func(_ context.Context, in struct {
		Value string `json:"value"`
	}) (any, error) {
		return map[string]string{"value": in.Value}, nil
	})
}

func TestNewRejectsBadConnectors(t *testing.T) {
	cases := map[string][]contract.Connector{
		"tool without agency prefix": {fake("drp", echoTool("lookup"))},
		"tool with only a prefix":    {fake("drp", echoTool("drp_"))},
		"core tool name":             {fake("drp", echoTool("discover_government_services"))},
		"duplicate agency":           {fake("drp"), fake("drp")},
		"agency id with underscore":  {fake("drp_x")},
	}
	for name, cs := range cases {
		if _, err := New(cs...); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	twice := fake("drp")
	twice.services = append(twice.services, twice.services[0])
	if _, err := New(twice); err == nil {
		t.Error("duplicate service accepted")
	}
}

func TestConnectorServiceReplacesInventoryEntry(t *testing.T) {
	r := MustNew(fake("drp", echoTool("drp_echo")))
	d, err := r.Discover(Query{Need: "nic", Language: "si"})
	if err != nil {
		t.Fatal(err)
	}
	count := 0
	for _, s := range d.Services {
		if s.ID == "drp-nic-info" {
			count++
			if !s.Connected || s.Title != "ජා.හැ.කා. අවශ්‍යතා" || s.Agency != "ව්‍යාජ" {
				t.Fatalf("connector entry not used: %+v", s)
			}
		}
	}
	if count != 1 {
		t.Fatalf("drp-nic-info listed %d times", count)
	}
	result, err := r.Call(context.Background(), "drp_echo", map[string]any{"value": "hi"})
	if err != nil || result.Data.(map[string]string)["value"] != "hi" {
		t.Fatalf("dispatch: %+v %v", result, err)
	}
	if _, err := r.Call(context.Background(), "discover_government_services", nil); err == nil {
		t.Fatal("core tools must not be dispatched as connector tools")
	}
}

func TestDiscoverFiltersByNeedAndCategory(t *testing.T) {
	r := MustNew()
	all, err := r.Discover(Query{})
	if err != nil || len(all.Services) != len(inventory) || len(all.Categories) != len(Categories) {
		t.Fatalf("empty query should list the whole inventory: %d %v", len(all.Services), err)
	}
	for _, s := range all.Services {
		if s.Connected || s.OfficialURL == "" || s.Agency == "" || s.Title == "" {
			t.Fatalf("guidance entry incomplete: %+v", s)
		}
	}
	d, _ := r.Discover(Query{Need: "I lost my birth certificate and need a copy"})
	if len(d.Services) == 0 || d.Services[0].ID != "ebmd-certificate-copy" {
		t.Fatalf("birth certificate need: %+v", d.Services)
	}
	d, _ = r.Discover(Query{Need: "is this foreign job agency licensed?"})
	if len(d.Services) == 0 || d.Services[0].ID != "slbfe-agency-search" {
		t.Fatalf("agency licence need: %+v", d.Services)
	}
	d, _ = r.Discover(Query{Category: "tax"})
	if len(d.Services) == 0 {
		t.Fatal("tax category empty")
	}
	for _, s := range d.Services {
		if s.Category != "tax" {
			t.Fatalf("category filter leaked %+v", s)
		}
	}
	d, _ = r.Discover(Query{Need: "zzzz qqqq"})
	if len(d.Services) != 0 || d.Notice == "" {
		t.Fatalf("no match should say so: %+v", d)
	}
	if _, err := r.Discover(Query{Category: "not-a-category"}); err == nil {
		t.Fatal("unknown category accepted")
	}
}

func TestPlanKeepsUnconnectedServicesHonest(t *testing.T) {
	r := MustNew(fake("drp"))
	p, err := r.Plan("drp-nic-info", "get a new NIC", "en")
	if err != nil || !p.Connected || len(p.Steps) != 1 || p.Steps[0] != "Bring your birth certificate." {
		t.Fatalf("connected plan: %+v %v", p, err)
	}
	p, err = r.Plan("ird-guides", "file my tax", "en")
	if err != nil || p.Connected || len(p.Steps) == 0 || p.OfficialURL == "" || !strings.Contains(p.Notice, "cannot") {
		t.Fatalf("guidance plan: %+v %v", p, err)
	}
	if _, err := r.Plan("not-a-service", "x", "en"); err == nil {
		t.Fatal("unknown service accepted")
	}
	if _, err := r.Plan("ird-guides", " ", "en"); err == nil {
		t.Fatal("empty task accepted")
	}
}

func TestInventoryIsWellFormed(t *testing.T) {
	agencies := map[string]bool{}
	for _, a := range inventoryAgencies {
		agencies[a.ID] = true
	}
	seen := map[string]bool{}
	for _, s := range inventory {
		if seen[s.ID] || !agencies[s.AgencyID] || !strings.HasPrefix(s.OfficialURL, "http") || s.Connected {
			t.Fatalf("bad inventory entry %+v", s)
		}
		known := false
		for _, c := range Categories {
			known = known || c == s.Category
		}
		if !known {
			t.Fatalf("unknown category in %+v", s)
		}
		seen[s.ID] = true
	}
}

func TestCatalogRoutes(t *testing.T) {
	mux := http.NewServeMux()
	MustNew().Register(mux)
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, httptest.NewRequest("GET", "/api/services?need=tax", nil))
	var d Discovery
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &d) != nil || len(d.Services) == 0 {
		t.Fatalf("discovery route: %d %s", w.Code, w.Body)
	}
	w = httptest.NewRecorder()
	mux.ServeHTTP(w, httptest.NewRequest("GET", "/api/services/ird-guides/plan?task=file", nil))
	if w.Code != 200 {
		t.Fatalf("plan route: %d %s", w.Code, w.Body)
	}
	w = httptest.NewRecorder()
	mux.ServeHTTP(w, httptest.NewRequest("GET", "/api/services?category=nope", nil))
	if w.Code != 400 {
		t.Fatalf("bad category status %d", w.Code)
	}
}

type stubMasker struct{ masking.Masker }

func (stubMasker) UnmaskArgs(_ context.Context, args map[string]any) (map[string]any, error) {
	out := map[string]any{}
	for k, v := range args {
		s, _ := v.(string)
		if strings.Contains(s, "⟦pii:bad:") {
			return nil, masking.ErrUnknownHandle
		}
		out[k] = strings.ReplaceAll(s, "⟦pii:nic:1⟧", "912345678V")
	}
	return out, nil
}

func (stubMasker) Unmask(_ context.Context, handle string) (masking.Value, error) {
	if handle == "⟦pii:nic:"+strings.Repeat("a", 32)+"⟧" {
		return masking.Value{Kind: masking.PIIKind("nic"), Text: "912345678V"}, nil
	}
	return masking.Value{}, masking.ErrUnknownHandle
}

func TestCallUnmasksBeforeTheHandlerRuns(t *testing.T) {
	var got []string
	spy := contract.NewTool("drp_check", "Spy.", func(_ context.Context, in struct {
		Value string `json:"value"`
	}) (any, error) {
		got = append(got, in.Value)
		return nil, nil
	})
	r := MustNew(fake("drp", spy))
	r.SetMasker(stubMasker{})
	if _, err := r.Call(t.Context(), "drp_check", map[string]any{"value": "⟦pii:nic:1⟧"}); err != nil || len(got) != 1 || got[0] != "912345678V" {
		t.Fatalf("handler got %v, err %v", got, err)
	}
	if _, err := r.Call(t.Context(), "drp_check", map[string]any{"value": "⟦pii:bad:1⟧"}); err == nil || len(got) != 1 {
		t.Fatalf("an unresolved placeholder must stop the call: handler calls %v, err %v", got, err)
	}
}

func TestShowSensitiveValueReturnsASurfaceWithoutTheValue(t *testing.T) {
	r := MustNew()
	r.SetMasker(stubMasker{})
	var show contract.Tool
	for _, tool := range r.CoreTools() {
		if tool.Name == "show_sensitive_value" {
			show = tool
		}
	}
	handle := "⟦pii:nic:" + strings.Repeat("a", 32) + "⟧"
	res, err := show.Handler(t.Context(), map[string]any{"handle": handle, "label": "Your NIC"})
	if err != nil {
		t.Fatal(err)
	}
	encoded, err := json.Marshal(res.Data)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(encoded), "912345678") || !strings.Contains(string(encoded), handle) || !strings.Contains(string(encoded), `"createSurface"`) {
		t.Fatalf("result: %s", encoded)
	}
	if _, err := show.Handler(t.Context(), map[string]any{"handle": "⟦pii:nic:" + strings.Repeat("b", 32) + "⟧"}); err == nil {
		t.Fatal("unknown handle accepted")
	}
}

func coreTool(t *testing.T, r *Registry, name string) contract.Tool {
	t.Helper()
	for _, tool := range r.CoreTools() {
		if tool.Name == name {
			return tool
		}
	}
	t.Fatalf("no core tool %s", name)
	return contract.Tool{}
}

// The DoENETS lookup form is generated from the tool's schema, keeps the index
// number out of the agent's reach, and only allowlisted tools get a form.
func TestGetServiceFormBuildsTheLookupFormFromTheToolSchema(t *testing.T) {
	r := MustNew(All(Deps{Lookups: lookups.NewNativeClient(), Jobs: jobs.NewManager(nil)})...)
	form := coreTool(t, r, "get_service_form")
	result, err := form.Handler(context.Background(), map[string]any{"tool": "doenets_start_exam_lookup", "exam": "al", "year": "2025"})
	if err != nil {
		t.Fatal(err)
	}
	surface := a2ui.OutcomeOf(result.Data).A2UI
	raw, _ := json.Marshal(surface)
	if len(surface) != 1 || a2ui.Validate(surface) != nil || !strings.Contains(string(raw), "submit:doenets_start_exam_lookup") || !strings.Contains(string(raw), "@checks") {
		t.Fatalf("form: %s", raw)
	}
	if _, err := form.Handler(context.Background(), map[string]any{"tool": "doenets_get_exam_lookup"}); err == nil {
		t.Fatal("a tool outside the allowlist has no form")
	}
	if _, ok := r.Tool("doenets_start_exam_lookup"); !ok {
		t.Fatal("the lookup tool is allowlisted")
	}
}
