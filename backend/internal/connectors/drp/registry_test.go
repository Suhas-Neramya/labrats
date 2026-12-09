package drp_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"gov-ai/backend/internal/connectors"
	"gov-ai/backend/internal/connectors/drp"
)

func registry(t *testing.T) *connectors.Registry {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		lang, file, _ := strings.Cut(strings.TrimPrefix(r.URL.Path, "/"), "/")
		body, err := os.ReadFile("testdata/" + strings.TrimSuffix(file, ".php") + "_" + lang + ".html")
		if err != nil {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write(body)
	}))
	t.Cleanup(srv.Close)
	r, err := connectors.New(drp.NewConnector(drp.NewClientAt(nil, srv.URL)))
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func call(t *testing.T, r *connectors.Registry, tool string, args map[string]any) string {
	t.Helper()
	out, err := r.Call(context.Background(), tool, args)
	if err != nil {
		t.Fatalf("%s: %v", tool, err)
	}
	raw, err := json.Marshal(out.Data)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func TestEveryToolThroughTheRegistry(t *testing.T) {
	r := registry(t)
	for tool, want := range map[string]struct {
		args map[string]any
		text string
	}{
		"drp_list_nic_services":    {map[string]any{}, `"id":"one-day"`},
		"drp_get_nic_requirements": {map[string]any{"service": "lost", "language": "en"}, "Original copy of the police complaint"},
		"drp_list_other_services":  {map[string]any{"language": "en"}, "Translation of National Identity cards into English"},
		"drp_list_forms":           {nil, "https://drp.gov.lk/en/assets/formats/application.pdf"},
	} {
		if got := call(t, r, tool, want.args); !strings.Contains(got, want.text) {
			t.Errorf("%s: %q not in %s", tool, want.text, got)
		}
	}
	if len(r.Tools()) != 4 {
		t.Fatalf("expected 4 tools, got %d", len(r.Tools()))
	}
	if _, err := r.Call(context.Background(), "drp_get_nic_requirements", map[string]any{"service": "passport"}); err == nil {
		t.Fatal("unknown service accepted")
	}
}

func TestToolsTakeNoURLOrNIC(t *testing.T) {
	for _, tool := range drp.NewConnector(nil).Tools() {
		raw, _ := json.Marshal(tool.InputSchema)
		schema := strings.ToLower(string(raw))
		for _, banned := range []string{`"url"`, `"nic"`, "password", "otp"} {
			if strings.Contains(schema, banned) {
				t.Errorf("%s schema takes %s: %s", tool.Name, banned, schema)
			}
		}
	}
}

// The plan for a new NIC must list the real requirements, and every requirement
// in it must be on the saved official page.
func TestPlanForNewNICListsOfficialRequirements(t *testing.T) {
	r := registry(t)
	plan, err := r.Plan("drp-nic-info", "get a new NIC", "en")
	if err != nil {
		t.Fatal(err)
	}
	if !plan.Connected || plan.OfficialURL != "https://drp.gov.lk/en/normal.php" || plan.Agency != "Department for Registration of Persons" {
		t.Fatalf("unexpected plan: %+v", plan)
	}
	steps := strings.ToLower(strings.Join(plan.Steps, "\n"))
	page := strings.ToLower(call(t, r, "drp_get_nic_requirements", map[string]any{"service": "first-time"}) +
		call(t, r, "drp_get_nic_requirements", map[string]any{"service": "one-day"}))
	for _, requirement := range []string{
		"citizen of sri lanka and who has attained or attains the age of 15 years shall apply for a national identity card",
		"principal or parivenadhipathi",
		"estate superintendent",
		"grama niladhari of the area of residence",
		"counter signature of the divisional secretary is mandatory",
		"duly completed application (form d.r.p/1,7,8)",
		"birth certificate or extract of the birth registry certified by the additional district registrar",
		"icao standard photograph obtained within 06 month period",
		"receipt of payment of application fee",
		"fees can be paid through the certifying officers certifying the application",
		"fee for issuance of national identity card for the first time",
		"head office in battaramulla or galle provincial office",
		"terminal d on the 9th floor",
		"between 7.30 am to 12.30 pm",
		"rs.2000",
		"rs.200",
		"originals",
	} {
		if !strings.Contains(steps, requirement) {
			t.Errorf("plan is missing %q", requirement)
		}
		if !strings.Contains(page, requirement) {
			t.Errorf("%q is not on the official page", requirement)
		}
	}
}

func TestDiscoveryFindsNICService(t *testing.T) {
	r := registry(t)
	for _, need := range []string{"I need a new identity card", "lost my NIC", "one day service for NIC"} {
		d, err := r.Discover(connectors.Query{Need: need})
		if err != nil || len(d.Services) == 0 || d.Services[0].ID != "drp-nic-info" || !d.Services[0].Connected {
			t.Fatalf("%q: %+v %v", need, d.Services, err)
		}
	}
}
