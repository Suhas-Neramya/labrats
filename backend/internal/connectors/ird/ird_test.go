package ird_test

import (
	"compress/gzip"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"gov-ai/backend/internal/connectors"
	"gov-ai/backend/internal/connectors/ird"
)

// The fixtures are real IRD pages saved on 2026-12-09 (see testdata/SOURCES.txt).
var fixtureDay = time.Date(2026, 12, 9, 10, 30, 0, 0, time.UTC)

var fixturePaths = map[string]string{
	"/sitepages/default.aspx":                   "home",
	"/SitePages/News and Notices.aspx":          "news",
	"/SitePages/UpcomingDueDatesList.aspx":      "duedates",
	"/publications/SitePages/Tax Calendar.aspx": "calendar",
	"/Downloads/SitePages/Quick Guides.aspx":    "quick",
}

var fixtureCache sync.Map

func fixture(t *testing.T, name string) []byte {
	t.Helper()
	if body, ok := fixtureCache.Load(name); ok {
		return body.([]byte)
	}
	f, err := os.Open(filepath.Join("testdata", name+".html.gz"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	z, err := gzip.NewReader(f)
	if err != nil {
		t.Fatal(err)
	}
	body, err := io.ReadAll(z)
	if err != nil {
		t.Fatal(err)
	}
	fixtureCache.Store(name, body)
	return body
}

// fixtureServer serves the saved pages at their official paths and fails the
// test on any other request.
func fixtureServer(t *testing.T) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		lang, path, _ := strings.Cut(strings.TrimPrefix(r.URL.Path, "/"), "/")
		name, ok := fixturePaths["/"+path]
		if !ok || r.Method != http.MethodGet || !strings.Contains(r.UserAgent(), "Mozilla/5.0") {
			t.Errorf("unexpected upstream request %s %s", r.Method, r.URL)
			http.NotFound(w, r)
			return
		}
		if _, err := os.Stat(filepath.Join("testdata", name+"_"+lang+".html.gz")); err != nil {
			t.Errorf("no fixture for %s", r.URL.Path)
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write(fixture(t, name+"_"+lang))
	}))
	t.Cleanup(srv.Close)
	return srv
}

func newClient(t *testing.T, now time.Time) *ird.Client {
	return ird.NewTestClient(fixtureServer(t).URL, nil, now)
}

func assertOfficial(t *testing.T, link string) {
	t.Helper()
	u, err := url.Parse(link)
	if err != nil || u.Scheme != "https" || (u.Host != "www.ird.gov.lk" && u.Host != "eservices.ird.gov.lk") {
		t.Fatalf("link is not an official https IRD link: %q", link)
	}
}

func TestNoticesFromSavedPage(t *testing.T) {
	c := newClient(t, fixtureDay)
	out, err := c.Notices(context.Background(), ird.Request{})
	if err != nil {
		t.Fatal(err)
	}
	if len(out.Items) != 10 || out.Source != "https://www.ird.gov.lk/en/SitePages/News%20and%20Notices.aspx" || out.Language != "en" {
		t.Fatalf("unexpected listing: %+v", out)
	}
	first := out.Items[0]
	want := ird.Item{
		Category: "Betting & Gaming Levy (BGL)",
		Title:    "Payment of Levy on the Gross Collection of Bookmaker & Gaming Business",
		Date:     "07-12-2026",
		URL:      "https://www.ird.gov.lk/en/Lists/Latest%20News%20%20Notices/Attachments/830/BGL_07122026_E.pdf",
	}
	if first != want {
		t.Fatalf("first notice:\n got %+v\nwant %+v", first, want)
	}
	for _, item := range out.Items {
		if item.Title == "" || item.Date == "" {
			t.Fatalf("incomplete notice: %+v", item)
		}
		assertOfficial(t, item.URL)
	}

	vat, err := c.Notices(context.Background(), ird.Request{Query: "value added tax", Limit: 1})
	if err != nil || len(vat.Items) != 1 || vat.Items[0].Category != "Value Added Tax (VAT)" || vat.Items[0].Date != "16-11-2026" {
		t.Fatalf("query filter: %+v %v", vat, err)
	}
	none, err := c.Notices(context.Background(), ird.Request{Query: "zzzz"})
	if err != nil || len(none.Items) != 0 || !strings.Contains(none.Notice, "None of the latest 10") {
		t.Fatalf("no match should say so: %+v %v", none, err)
	}
}

func TestGuidesFromSavedPages(t *testing.T) {
	c := newClient(t, fixtureDay)
	out, err := c.Guides(context.Background(), ird.Request{Limit: 50})
	if err != nil {
		t.Fatal(err)
	}
	want := map[ird.Item]bool{
		{Category: "Individuals", Title: "Guide to File Individual Return of Income Online", URL: "https://www.ird.gov.lk/en/Downloads/IT_Individuals_Doc/Guide_to_IIT_2526_E.pdf"}:                false,
		{Category: "Payment & Refund", Title: "How to obtain a Tax Refund", URL: "https://www.ird.gov.lk/en/Downloads/QuickGuides_Payments/Quick%20guide%20-%20Refund%20v0%205.pdf"}:               false,
		{Category: "Other taxes administered by IRD", Title: "Capital Gain Tax (CGT)", URL: "https://www.ird.gov.lk/en/Type%20of%20Taxes/SitePages/Capital%20Gain%20Tax%20(CGT).aspx?menuid=1208"}: false,
	}
	for _, item := range out.Items {
		assertOfficial(t, item.URL)
		if _, ok := want[item]; ok {
			want[item] = true
		}
	}
	for item, found := range want {
		if !found {
			t.Errorf("missing guide %+v in %+v", item, out.Items)
		}
	}

	refund, err := c.Guides(context.Background(), ird.Request{Query: "refund"})
	if err != nil || len(refund.Items) == 0 {
		t.Fatalf("refund guides: %+v %v", refund, err)
	}
	for _, item := range refund.Items {
		if !strings.Contains(strings.ToLower(item.Title+" "+item.Category), "refund") {
			t.Fatalf("query leaked %+v", item)
		}
	}
}

func TestGuidesInSinhalaAndTamil(t *testing.T) {
	c := newClient(t, fixtureDay)
	for lang, category := range map[string]string{"si": "පුද්ගලයින්", "ta": "தனிநபர்கள்"} {
		out, err := c.Guides(context.Background(), ird.Request{Language: lang, Limit: 50})
		if err != nil || len(out.Items) == 0 || out.Language != lang || !strings.HasPrefix(out.Source, "https://www.ird.gov.lk/"+lang+"/") {
			t.Fatalf("%s guides: %+v %v", lang, out, err)
		}
		found := false
		for _, item := range out.Items {
			assertOfficial(t, item.URL)
			found = found || item.Category == category
		}
		if !found {
			t.Errorf("%s: no %q section in %+v", lang, category, out.Items)
		}
	}
}

func TestDeadlinesCopiedAsPublished(t *testing.T) {
	out, err := newClient(t, fixtureDay).Deadlines(context.Background(), ird.Request{})
	if err != nil {
		t.Fatal(err)
	}
	if len(out.Deadlines) != 20 {
		t.Fatalf("want the 20 published rows, got %d: %+v", len(out.Deadlines), out.Deadlines)
	}
	first := out.Deadlines[0]
	if first.Kind != "Return Filing Due Dates" || first.Event != "Statement of Stamp Duty Compounded – 3ʳᵈ Quarter 2024" ||
		first.TaxType != "SD" || first.TaxTypeCode != "60" || first.PeriodCode != "2430" || first.DueDate != "15 Oct 2024" {
		t.Fatalf("first row not copied exactly: %+v", first)
	}
	kinds := map[string]bool{}
	for _, d := range out.Deadlines {
		kinds[d.Kind] = true
		if d.Past == nil || !*d.Past {
			t.Fatalf("2024 date not marked past on the fixture day: %+v", d)
		}
	}
	if !kinds["Payment Due Dates"] || len(kinds) != 2 {
		t.Fatalf("sections: %v", kinds)
	}
	if !strings.Contains(out.Notice, "does not calculate") || !strings.Contains(out.Notice, "no upcoming due date") {
		t.Fatalf("stale page not flagged: %q", out.Notice)
	}
	if len(out.Calendars) != 1 || out.Calendars[0].Title != "Tax Calendar 2026" ||
		out.Calendars[0].URL != "https://www.ird.gov.lk/en/publications/Tax%20Calendar_Documents/Tax_Calendar_2026_E.pdf" {
		t.Fatalf("calendar documents: %+v", out.Calendars)
	}
}

func TestDeadlinesPastFlagFollowsTheClockNotTheDate(t *testing.T) {
	early := time.Date(2024, 9, 1, 0, 0, 0, 0, time.UTC)
	out, err := newClient(t, early).Deadlines(context.Background(), ird.Request{Query: "stamp duty compounded"})
	if err != nil || len(out.Deadlines) == 0 {
		t.Fatalf("%+v %v", out, err)
	}
	if d := out.Deadlines[0]; d.DueDate != "15 Oct 2024" || d.Past == nil || *d.Past {
		t.Fatalf("future date changed or marked past: %+v", d)
	}
	vat, err := newClient(t, fixtureDay).Deadlines(context.Background(), ird.Request{Query: "vat", Limit: 2})
	if err != nil || len(vat.Deadlines) != 2 {
		t.Fatalf("query and limit: %+v %v", vat, err)
	}
	for _, d := range vat.Deadlines {
		if !strings.Contains(strings.ToLower(d.Event+" "+d.TaxType), "vat") {
			t.Fatalf("query leaked %+v", d)
		}
	}
}

func TestIsPast(t *testing.T) {
	now := time.Date(2026, 12, 9, 20, 0, 0, 0, time.UTC) // 10 December in Colombo
	for published, want := range map[string]string{
		"09 Dec 2026": "true", "10 Dec 2026": "false", "15 Oct 2024": "true",
		"15 ඔක් 2024": "true", "15 அக்டோபர் 2026": "unknown", "soon": "unknown",
	} {
		got := "unknown"
		if p := ird.IsPast(published, now); p != nil {
			got = map[bool]string{true: "true", false: "false"}[*p]
		}
		if got != want {
			t.Errorf("%q: got %s, want %s", published, got, want)
		}
	}
}

func TestRequestValidation(t *testing.T) {
	c := ird.NewTestClient("https://127.0.0.1:1", &http.Client{Transport: failTransport{t}}, fixtureDay)
	for _, in := range []ird.Request{{Language: "fr"}, {Limit: 51}, {Limit: -1}, {Query: strings.Repeat("x", 201)}} {
		if _, err := c.Notices(context.Background(), in); err == nil {
			t.Errorf("accepted %+v", in)
		}
	}
}

type failTransport struct{ t *testing.T }

func (f failTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	f.t.Errorf("unexpected request %s", r.URL)
	return nil, http.ErrUseLastResponse
}

func callAll(c *ird.Client) map[string]error {
	ctx := context.Background()
	_, notices := c.Notices(ctx, ird.Request{})
	_, guides := c.Guides(ctx, ird.Request{})
	_, deadlines := c.Deadlines(ctx, ird.Request{})
	return map[string]error{"notices": notices, "guides": guides, "deadlines": deadlines}
}

func TestBadUpstreams(t *testing.T) {
	handlers := map[string]http.HandlerFunc{
		"malformed": func(w http.ResponseWriter, r *http.Request) {
			_, _ = w.Write([]byte("<html><body>Maintenance</body></html>"))
		},
		"oversized": func(w http.ResponseWriter, r *http.Request) {
			_, _ = w.Write([]byte(strings.Repeat("a", ird.MaxBody+1)))
		},
		"unavailable": func(w http.ResponseWriter, r *http.Request) { http.Error(w, "down", http.StatusServiceUnavailable) },
	}
	wantErr := map[string]string{"malformed": "layout was not recognized", "oversized": "exceeded 2 MiB", "unavailable": "HTTP 503"}
	for name, h := range handlers {
		t.Run(name, func(t *testing.T) {
			srv := httptest.NewServer(h)
			defer srv.Close()
			for tool, err := range callAll(ird.NewTestClient(srv.URL, nil, fixtureDay)) {
				if err == nil || !strings.Contains(err.Error(), wantErr[name]) {
					t.Errorf("%s: want error containing %q, got %v", tool, wantErr[name], err)
				}
			}
		})
	}
	t.Run("unreachable", func(t *testing.T) {
		srv := httptest.NewServer(http.NotFoundHandler())
		srv.Close()
		for tool, err := range callAll(ird.NewTestClient(srv.URL, nil, fixtureDay)) {
			if err == nil || !strings.Contains(err.Error(), "request failed") {
				t.Errorf("%s: %v", tool, err)
			}
		}
	})
}

func TestRedirectToAnotherHostDenied(t *testing.T) {
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Errorf("redirect followed to %s", r.URL)
	}))
	defer other.Close()
	for _, target := range []string{other.URL + "/en/sitepages/default.aspx", "https://evil.example/phish"} {
		srv := httptest.NewServer(http.RedirectHandler(target, http.StatusFound))
		for tool, err := range callAll(ird.NewTestClient(srv.URL, nil, fixtureDay)) {
			if err == nil || !strings.Contains(err.Error(), "redirect to another host denied") {
				t.Errorf("%s to %s: %v", tool, target, err)
			}
		}
		srv.Close()
	}
}

func TestSameHostRedirectFollowed(t *testing.T) {
	fixtures := fixtureServer(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("moved") == "" {
			http.Redirect(w, r, r.URL.Path+"?moved=1", http.StatusFound)
			return
		}
		req, _ := http.NewRequest(http.MethodGet, fixtures.URL+r.URL.EscapedPath(), nil)
		req.Header.Set("User-Agent", r.UserAgent())
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Error(err)
			return
		}
		defer resp.Body.Close()
		_, _ = io.Copy(w, resp.Body)
	}))
	defer srv.Close()
	out, err := ird.NewTestClient(srv.URL, nil, fixtureDay).Notices(context.Background(), ird.Request{Limit: 1})
	if err != nil || len(out.Items) != 1 {
		t.Fatalf("%+v %v", out, err)
	}
}

func TestClientCapsTimeout(t *testing.T) {
	for _, configured := range []time.Duration{0, time.Minute} {
		if got := ird.TimeoutOf(ird.NewClient(&http.Client{Timeout: configured})); got != 8*time.Second {
			t.Errorf("timeout %v became %v", configured, got)
		}
	}
	if got := ird.TimeoutOf(ird.NewClient(&http.Client{Timeout: 3 * time.Second})); got != 3*time.Second {
		t.Errorf("short timeout raised to %v", got)
	}
}

func TestThroughRegistry(t *testing.T) {
	r, err := connectors.New(ird.NewConnector(ird.NewTestClient(fixtureServer(t).URL, nil, fixtureDay)))
	if err != nil {
		t.Fatal(err)
	}
	names := map[string]bool{}
	for _, tool := range r.Tools() {
		names[tool.Name] = true
		if props := tool.InputSchema.Properties; props["url"] != nil || len(props) != 3 {
			t.Errorf("%s must take only query, language and limit: %v", tool.Name, props)
		}
	}
	for _, name := range []string{"ird_list_notices", "ird_list_guides", "ird_get_deadlines"} {
		if !names[name] {
			t.Fatalf("tool %s not registered: %v", name, names)
		}
	}
	ctx := context.Background()
	res, err := r.Call(ctx, "ird_list_notices", map[string]any{"query": "income tax", "limit": 2})
	if notices, ok := res.Data.(ird.Listing); err != nil || !ok || len(notices.Items) != 2 {
		t.Fatalf("ird_list_notices: %+v %v", res.Data, err)
	}
	res, err = r.Call(ctx, "ird_list_guides", map[string]any{"language": "ta", "limit": 5})
	if guides, ok := res.Data.(ird.Listing); err != nil || !ok || len(guides.Items) != 5 {
		t.Fatalf("ird_list_guides: %+v %v", res.Data, err)
	}
	res, err = r.Call(ctx, "ird_get_deadlines", map[string]any{"query": "income tax"})
	if deadlines, ok := res.Data.(ird.Deadlines); err != nil || !ok || len(deadlines.Deadlines) == 0 || len(deadlines.Calendars) != 1 {
		t.Fatalf("ird_get_deadlines: %+v %v", res.Data, err)
	}
	if _, err := r.Call(ctx, "ird_get_deadlines", map[string]any{"language": "fr"}); err == nil {
		t.Fatal("bad language accepted through the registry")
	}

	d, err := r.Discover(connectors.Query{Need: "income tax deadline"})
	if err != nil || len(d.Services) == 0 || d.Services[0].ID != "ird-guides" || !d.Services[0].Connected {
		t.Fatalf("discovery: %+v %v", d.Services, err)
	}
	p, err := r.Plan("ird-guides", "when is my income tax due", "en")
	if err != nil || !p.Connected || len(p.Steps) != 3 {
		t.Fatalf("plan: %+v %v", p, err)
	}
	ramis, err := r.Plan("ramis", "file my return", "en")
	if err != nil || ramis.Connected {
		t.Fatalf("ramis must stay guidance-only: %+v %v", ramis, err)
	}
}
