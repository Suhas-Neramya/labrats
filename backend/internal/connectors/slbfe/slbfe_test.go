package slbfe_test

import (
	"compress/gzip"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"gov-ai/backend/internal/connectors"
	"gov-ai/backend/internal/connectors/slbfe"
)

var today = time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC)

func fixture(t *testing.T, name string) string {
	t.Helper()
	f, err := os.Open("testdata/" + name + ".html.gz")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	z, err := gzip.NewReader(f)
	if err != nil {
		t.Fatal(err)
	}
	b, err := io.ReadAll(z)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func server(t *testing.T, hits *atomic.Int32) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if hits != nil {
			hits.Add(1)
		}
		if r.Method != http.MethodPost || r.URL.Path != "/feb/la/la_details.asp" || !strings.Contains(r.Header.Get("User-Agent"), "Mozilla/5.0") {
			t.Errorf("unexpected request: %s %s UA=%q", r.Method, r.URL.Path, r.Header.Get("User-Agent"))
		}
		_ = r.ParseForm()
		page := ""
		switch {
		case r.PostForm.Get("an") == "1259":
			page = "licence_1259"
		case r.PostForm.Get("an") == "9999":
			page = "licence_9999_none"
		case r.PostForm.Get("agency") == "lanka":
			page = "name_lanka"
		case r.PostForm.Get("agency") == "zzqxjv":
			page = "name_none"
		case r.PostForm.Get("District") == "D":
			page = "district_kandy"
		default:
			t.Errorf("unexpected form: %v", r.PostForm)
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "text/html")
		_, _ = io.WriteString(w, fixture(t, page))
	}))
	t.Cleanup(srv.Close)
	return srv
}

func stub(t *testing.T, h http.HandlerFunc) *slbfe.Client {
	t.Helper()
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	return slbfe.NewClientAt(srv.URL, today)
}

func TestSearchByLicenceNumber(t *testing.T) {
	c := slbfe.NewClientAt(server(t, nil).URL, today)
	out, err := c.SearchAgencies(context.Background(), slbfe.Search{LicenceNumber: " 1259 "})
	if err != nil {
		t.Fatal(err)
	}
	if out.Found != 1 || len(out.Agencies) != 1 || out.Searched != "licence_number" || out.Notice == "" {
		t.Fatalf("unexpected result: %+v", out)
	}
	want := slbfe.Agency{
		Name: "LANKA SINGO ENTERPRISES (PVT) LTD", LicenceNumber: "1259",
		Licensee: "Mrs. ADIKARI MUDIYANSELAGE VIOLET APONSO", Address: "NO.03 DEHELGAMUWA JUNCTION IBBAGAMUWA",
		Telephone: "0377116000,0704007738", Email: "lankasin57@gmail.com", ValidUpto: "24-September-2027", Status: "valid",
	}
	if out.Agencies[0] != want {
		t.Fatalf("got %+v\nwant %+v", out.Agencies[0], want)
	}
}

func TestSearchByNameLimits(t *testing.T) {
	c := slbfe.NewClientAt(server(t, nil).URL, today)
	for limit, want := range map[int]int{0: 10, 3: 3, 25: 25} {
		out, err := c.SearchAgencies(context.Background(), slbfe.Search{Name: "lanka", Limit: limit})
		if err != nil {
			t.Fatal(err)
		}
		if out.Found != 100 || len(out.Agencies) != want || !strings.Contains(out.Notice, "of 100") {
			t.Fatalf("limit %d: found %d, returned %d, notice %q", limit, out.Found, len(out.Agencies), out.Notice)
		}
	}
}

func TestDistrictPageStatuses(t *testing.T) {
	all, err := slbfe.Parse(fixture(t, "district_kandy"), today)
	if err != nil || len(all) != 50 {
		t.Fatalf("parsed %d agencies: %v", len(all), err)
	}
	counts := map[string]int{}
	for _, a := range all {
		counts[a.Status]++
		if a.Name == "" || a.LicenceNumber == "" || a.ValidUpto == "" {
			t.Fatalf("incomplete agency: %+v", a)
		}
	}
	if counts["renewal_pending"] != 1 || counts["valid"] < 40 {
		t.Fatalf("statuses: %v", counts)
	}
	late, err := slbfe.Parse(fixture(t, "district_kandy"), time.Date(2030, 1, 1, 0, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatal(err)
	}
	for _, a := range late {
		if a.Status == "valid" {
			t.Fatalf("valid after its expiry: %+v", a)
		}
	}
}

func TestSearchByDistrict(t *testing.T) {
	c := slbfe.NewClientAt(server(t, nil).URL, today)
	out, err := c.SearchAgencies(context.Background(), slbfe.Search{District: " kandy ", Limit: 25})
	if err != nil || out.Found != 50 || len(out.Agencies) != 25 || out.Searched != "district" {
		t.Fatalf("unexpected: %+v %v", out, err)
	}
}

func TestNoMatchIsAnAnswerNotAnError(t *testing.T) {
	c := slbfe.NewClientAt(server(t, nil).URL, today)
	for _, s := range []slbfe.Search{{LicenceNumber: "9999"}, {Name: "zzqxjv"}} {
		out, err := c.SearchAgencies(context.Background(), s)
		if err != nil {
			t.Fatal(err)
		}
		if out.Found != 0 || out.Agencies == nil || len(out.Agencies) != 0 || !strings.Contains(out.Notice, "does not prove") {
			t.Fatalf("unexpected: %+v", out)
		}
	}
}

func TestBadSearchesNeverReachTheSite(t *testing.T) {
	var hits atomic.Int32
	c := slbfe.NewClientAt(server(t, &hits).URL, today)
	for name, s := range map[string]slbfe.Search{
		"empty":        {},
		"two criteria": {Name: "lanka", District: "Kandy"},
		"letters":      {LicenceNumber: "12a"},
		"too long":     {LicenceNumber: "12345"},
		"short name":   {Name: "ab"},
		"long address": {Address: strings.Repeat("x", 101)},
		"district":     {District: "Atlantis"},
		"limit":        {Name: "lanka", Limit: 26},
		"neg limit":    {Name: "lanka", Limit: -1},
	} {
		if _, err := c.SearchAgencies(context.Background(), s); err == nil {
			t.Errorf("%s accepted", name)
		}
	}
	if hits.Load() != 0 {
		t.Fatalf("%d requests sent", hits.Load())
	}
}

func TestDistrictTableMatchesTheOfficialForm(t *testing.T) {
	main := fixture(t, "main")
	opts := regexp.MustCompile(`<option value= ([A-Y]) ><b><i>([A-Z ]+)</i>`).FindAllStringSubmatch(main, -1)
	if len(opts) != 25 {
		t.Fatalf("expected 25 districts on the saved form, found %d", len(opts))
	}
	for _, o := range opts {
		got := make(chan string, 1)
		c := stub(t, func(w http.ResponseWriter, r *http.Request) {
			_ = r.ParseForm()
			got <- r.PostForm.Get("District")
			_, _ = io.WriteString(w, fixture(t, "name_none"))
		})
		if _, err := c.SearchAgencies(context.Background(), slbfe.Search{District: o[2]}); err != nil {
			t.Fatalf("%s: %v", o[2], err)
		}
		if code := <-got; code != o[1] {
			t.Fatalf("%s: sent %q, form uses %q", o[2], code, o[1])
		}
	}
}

func TestUnrecognizedPages(t *testing.T) {
	for name, body := range map[string]string{
		"no cards":     "<html><body>maintenance</body></html>",
		"empty":        "",
		"all agencies": strings.Replace(fixture(t, "licence_1259"), "Local Agency Details of Licence No. :1259,", "All agencies,", 1),
		"count lies":   strings.Replace(fixture(t, "licence_1259"), "[ 1070 Agencies found. ]", "", 1) + "bgcolor=\"#ECECDB\"><b>X</b></td>",
		"no licence":   strings.Replace(fixture(t, "licence_1259"), "Labour", "Lab", 1),
	} {
		c := stub(t, func(w http.ResponseWriter, r *http.Request) { _, _ = io.WriteString(w, body) })
		if _, err := c.SearchAgencies(context.Background(), slbfe.Search{Name: "lanka"}); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

func TestUpstreamFailures(t *testing.T) {
	c := stub(t, func(w http.ResponseWriter, r *http.Request) { http.Error(w, "boom", 500) })
	if _, err := c.SearchAgencies(context.Background(), slbfe.Search{Name: "lanka"}); err == nil || !strings.Contains(err.Error(), "HTTP 500") {
		t.Fatalf("got %v", err)
	}
	c = stub(t, func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(strings.Repeat("x", slbfe.MaxBody+1)))
	})
	if _, err := c.SearchAgencies(context.Background(), slbfe.Search{Name: "lanka"}); err == nil || !strings.Contains(err.Error(), "8 MiB") {
		t.Fatalf("oversized: %v", err)
	}
	c = stub(t, func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "https://example.com/feb/la/la_details.asp", http.StatusFound)
	})
	if _, err := c.SearchAgencies(context.Background(), slbfe.Search{Name: "lanka"}); err == nil || !strings.Contains(err.Error(), "redirect") {
		t.Fatalf("redirect: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := slbfe.NewClientAt("http://127.0.0.1:1", today).SearchAgencies(ctx, slbfe.Search{Name: "lanka"}); err == nil {
		t.Fatal("cancelled context accepted")
	}
}

func TestThroughTheRegistry(t *testing.T) {
	srv := server(t, nil)
	r, err := connectors.New(slbfe.NewConnector(slbfe.NewClientAt(srv.URL, today)))
	if err != nil {
		t.Fatal(err)
	}
	out, err := r.Call(context.Background(), "slbfe_search_agencies", map[string]any{"licence_number": "1259"})
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(out.Data)
	if !strings.Contains(string(raw), "LANKA SINGO ENTERPRISES") {
		t.Fatalf("unexpected: %s", raw)
	}
	if _, err := r.Call(context.Background(), "slbfe_search_agencies", map[string]any{"licence_number": "1259", "name": "lanka"}); err == nil {
		t.Fatal("two criteria accepted")
	}
	if len(r.Tools()) != 1 {
		t.Fatalf("expected 1 tool, got %d", len(r.Tools()))
	}
}

func TestDiscoveryFindsTheServiceForATypicalNeed(t *testing.T) {
	r, err := connectors.New(slbfe.NewConnector(nil))
	if err != nil {
		t.Fatal(err)
	}
	d, err := r.Discover(connectors.Query{Need: "is this foreign employment agency licensed?"})
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range d.Services {
		if s.ID == "slbfe-agency-search" {
			if !s.Connected {
				t.Fatal("service not marked connected")
			}
			return
		}
	}
	t.Fatalf("not found in %+v", d)
}

func TestToolTakesNoURLOrPrivateValue(t *testing.T) {
	for _, tool := range slbfe.NewConnector(nil).Tools() {
		raw, _ := json.Marshal(tool.InputSchema)
		schema := strings.ToLower(string(raw))
		for _, banned := range []string{`"url"`, `"nic"`, "password", "otp", "captcha", "passport"} {
			if strings.Contains(schema, banned) {
				t.Errorf("%s schema takes %s: %s", tool.Name, banned, schema)
			}
		}
	}
}

func TestStatusEdges(t *testing.T) {
	page := fixture(t, "licence_1259") // valid upto 24-September-2027
	at := func(y int, m time.Month, d, h, min, sec int) string {
		all, err := slbfe.Parse(page, time.Date(y, m, d, h, min, sec, 0, time.FixedZone("x", 5*3600+1800)))
		if err != nil || len(all) == 0 {
			t.Fatal(err)
		}
		return all[0].Status
	}
	if got := at(2027, 9, 24, 23, 59, 59); got != "valid" {
		t.Fatalf("last second of the expiry day: %s", got)
	}
	if got := at(2027, 9, 25, 0, 0, 0); got != "expired" {
		t.Fatalf("day after expiry: %s", got)
	}
	odd := strings.Replace(page, "24-September-2027", "24-Sept-2027", 1)
	all, err := slbfe.Parse(odd, today)
	if err != nil || all[0].Status != "unknown" {
		t.Fatalf("unreadable date: %+v %v", all, err)
	}
}
