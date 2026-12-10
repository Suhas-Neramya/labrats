package govlk_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"gov-ai/backend/internal/connectors"
	"gov-ai/backend/internal/connectors/contract"
	"gov-ai/backend/internal/connectors/govlk"
)

// Fixtures were fetched once from https://www.gov.lk on 2026-12-09 with a
// desktop browser User-Agent; only the anonymous CSRF tokens were replaced.
var fixtures = map[string]string{
	"/?lang=en":                        "home.html",
	"/services?service=cizreg&lang=en": "services-cizreg.html",
	"/services?service=cizreg&lang=si": "services-cizreg-si.html",
	"/government/eservices?lang=en":    "eservices.html",
}

// rewrite sends requests for https://www.gov.lk to a test server, so the
// client keeps its fixed host while tests never reach the live site.
type rewrite struct {
	t      *testing.T
	target *url.URL
	next   http.RoundTripper
}

func (r rewrite) RoundTrip(req *http.Request) (*http.Response, error) {
	if req.URL.Scheme != "https" || req.URL.Host != "www.gov.lk" || req.Method != http.MethodGet || !strings.HasPrefix(req.Header.Get("User-Agent"), "Mozilla/5.0") {
		r.t.Errorf("unexpected upstream request %s %s (User-Agent %q)", req.Method, req.URL, req.Header.Get("User-Agent"))
		return nil, errors.New("unexpected request")
	}
	out := req.Clone(req.Context())
	out.URL.Scheme, out.URL.Host = r.target.Scheme, r.target.Host
	return r.next.RoundTrip(out)
}

func clientFor(t *testing.T, handler http.HandlerFunc) *govlk.Client {
	t.Helper()
	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)
	target, _ := url.Parse(srv.URL)
	return govlk.NewClient(&http.Client{Transport: rewrite{t, target, srv.Client().Transport}})
}

func fixtureServer(t *testing.T) *govlk.Client {
	return clientFor(t, func(w http.ResponseWriter, r *http.Request) {
		name := fixtures[r.URL.RequestURI()]
		if name == "" {
			http.NotFound(w, r)
			return
		}
		body, err := os.ReadFile("testdata/" + name)
		if err != nil {
			t.Fatal(err)
		}
		w.Header().Set("Content-Type", "text/html; charset=UTF-8")
		_, _ = w.Write(body)
	})
}

func registry(t *testing.T, client *govlk.Client) *connectors.Registry {
	t.Helper()
	r, err := connectors.New(govlk.NewConnector(client))
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func call[T any](t *testing.T, r *connectors.Registry, tool string, args map[string]any) T {
	t.Helper()
	res, err := r.Call(context.Background(), tool, args)
	if err != nil {
		t.Fatalf("%s: %v", tool, err)
	}
	out, ok := res.Data.(T)
	if !ok {
		t.Fatalf("%s: unexpected data %T", tool, res.Data)
	}
	return out
}

func TestListCategoriesFromFixture(t *testing.T) {
	out := call[govlk.Categories](t, registry(t, fixtureServer(t)), "govlk_list_categories", nil)
	if out.Source != "https://www.gov.lk/?lang=en" || out.Language != "en" || len(out.Categories) != 12 {
		t.Fatalf("unexpected categories: %+v", out)
	}
	got := out.Categories[2]
	want := govlk.Category{ID: "cizreg", Title: "CITIZEN'S REGISTRATIONS", Summary: "Birth, Marriage, Death, Driving License, Visa & citizenship related services", URL: "https://www.gov.lk/services?service=cizreg"}
	if got != want {
		t.Fatalf("category = %+v, want %+v", got, want)
	}
	if last := out.Categories[11]; last.ID != "ttnl" || last.Title == "" {
		t.Fatalf("last category = %+v", last)
	}
}

func TestListServicesByCategoryFromFixture(t *testing.T) {
	r := registry(t, fixtureServer(t))
	out := call[govlk.Listing](t, r, "govlk_list_services", map[string]any{"category": "cizreg"})
	if out.Source != "https://www.gov.lk/services?service=cizreg&lang=en" || out.Category != "cizreg" || out.Total != 5 || len(out.Items) != 5 {
		t.Fatalf("unexpected listing: %+v", out)
	}
	want := govlk.Item{Title: "eBirth Marriage Death (eBMD) by Registrar General Department", Summary: "eBirth Marriage Death (eBMD) by Registrar General Department", URL: "https://www.rgd.gov.lk/web/index.php/en/online-services/e-bmd.html"}
	if out.Items[0] != want {
		t.Fatalf("first item = %+v", out.Items[0])
	}
	if out.Items[4].Title != "Registrar General's Department" {
		t.Fatalf("entity or whitespace not cleaned: %q", out.Items[4].Title)
	}

	si := call[govlk.Listing](t, r, "govlk_list_services", map[string]any{"category": "cizreg", "language": "si", "limit": 2})
	if si.Language != "si" || si.Total != 5 || len(si.Items) != 2 || si.Items[1].Title != "ශ්‍රී ලංකා මැතිවරණ කොමිසම" || si.Items[1].URL != "https://eservices.elections.gov.lk/pages/home.aspx" {
		t.Fatalf("unexpected Sinhala listing: %+v", si)
	}

	if _, err := r.Call(context.Background(), "govlk_list_services", map[string]any{"category": "zzzz"}); err == nil || !strings.Contains(err.Error(), "govlk_list_categories") {
		t.Fatalf("unknown category error = %v", err)
	}
}

// Asking about a service GOVAI has not connected returns its official link.
func TestListEServicesReturnsOfficialLinkForUnconnectedService(t *testing.T) {
	r := registry(t, fixtureServer(t))
	out := call[govlk.Listing](t, r, "govlk_list_eservices", map[string]any{"query": "Police Clearance"})
	if out.Total != 1 || len(out.Items) != 1 {
		t.Fatalf("unexpected matches: %+v", out)
	}
	if got := out.Items[0]; got.Title != "Police Clearance Certificate Status Inquiry" || got.URL != "https://eservices.police.lk/ClearanceCertificate/home.action" {
		t.Fatalf("police clearance = %+v", got)
	}
	if !strings.Contains(out.Notice, "official link") {
		t.Fatalf("notice = %q", out.Notice)
	}

	all := call[govlk.Listing](t, r, "govlk_list_eservices", nil)
	if all.Total != 96 || len(all.Items) != 25 {
		t.Fatalf("total %d, items %d", all.Total, len(all.Items))
	}
	for _, item := range call[govlk.Listing](t, r, "govlk_list_eservices", map[string]any{"limit": 100}).Items {
		if item.Title == "" || item.URL != "" && !strings.HasPrefix(item.URL, "http://") && !strings.HasPrefix(item.URL, "https://") {
			t.Fatalf("bad item %+v", item)
		}
	}

	// gov.lk publishes this link without a scheme; it is dropped, not guessed.
	ep := call[govlk.Listing](t, r, "govlk_list_eservices", map[string]any{"query": "eParticipation Portal"})
	if len(ep.Items) != 1 || ep.Items[0].URL != "" {
		t.Fatalf("eParticipation = %+v", ep.Items)
	}

	none := call[govlk.Listing](t, r, "govlk_list_eservices", map[string]any{"query": "no such service zzz"})
	if none.Total != 0 || len(none.Items) != 0 || none.Notice == "" {
		t.Fatalf("no-match listing = %+v", none)
	}
}

func TestDiscoveryFindsDirectoryAndKeepsGuidanceLinks(t *testing.T) {
	r := registry(t, fixtureServer(t))
	d, err := r.Discover(connectors.Query{Need: "list of government e-services"})
	if err != nil || len(d.Services) == 0 || d.Services[0].ID != "govlk-directory" || !d.Services[0].Connected || d.Services[0].OfficialURL == "" {
		t.Fatalf("directory not found first: %+v, %v", d.Services, err)
	}
	d, err = r.Discover(connectors.Query{Need: "police clearance certificate"})
	if err != nil || len(d.Services) == 0 {
		t.Fatalf("discover: %+v, %v", d, err)
	}
	for _, s := range d.Services {
		if s.Connected || !strings.HasPrefix(s.OfficialURL, "http") {
			t.Fatalf("guidance entry without official link: %+v", s)
		}
	}
	if d.Services[0].ID != "police-clearance-status" && d.Services[0].ID != "police-clearance-application" {
		t.Fatalf("unexpected first service %+v", d.Services[0])
	}
}

func TestToolsTakeNoURLAndValidateArguments(t *testing.T) {
	c := govlk.NewConnector(nil)
	for _, tool := range c.Tools() {
		for name := range tool.InputSchema.Properties {
			if strings.Contains(strings.ToLower(name), "url") {
				t.Fatalf("%s accepts %q", tool.Name, name)
			}
		}
	}
	r := registry(t, fixtureServer(t))
	for name, tc := range map[string]struct {
		tool string
		args map[string]any
	}{
		"language":     {"govlk_list_categories", map[string]any{"language": "fr"}},
		"category":     {"govlk_list_services", map[string]any{"category": "../eservices"}},
		"no category":  {"govlk_list_services", nil},
		"long query":   {"govlk_list_eservices", map[string]any{"query": strings.Repeat("x", 201)}},
		"limit high":   {"govlk_list_eservices", map[string]any{"limit": 101}},
		"limit low":    {"govlk_list_services", map[string]any{"category": "cizreg", "limit": -1}},
		"bad language": {"govlk_list_eservices", map[string]any{"language": "de"}},
	} {
		if _, err := r.Call(context.Background(), tc.tool, tc.args); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

func TestUpstreamFailures(t *testing.T) {
	cases := map[string]http.HandlerFunc{
		"malformed": func(w http.ResponseWriter, _ *http.Request) {
			_, _ = w.Write([]byte("<html><body>maintenance</body></html>"))
		},
		"oversized": func(w http.ResponseWriter, _ *http.Request) {
			_, _ = w.Write([]byte(`<div id="searchResultsContainer">` + strings.Repeat(" ", 2<<20)))
		},
		"unavailable": func(w http.ResponseWriter, _ *http.Request) {
			http.Error(w, "down", http.StatusServiceUnavailable)
		},
		"redirect to other host": func(w http.ResponseWriter, r *http.Request) {
			http.Redirect(w, r, "https://evil.example/", http.StatusFound)
		},
		"redirect to http": func(w http.ResponseWriter, r *http.Request) {
			http.Redirect(w, r, "http://www.gov.lk/", http.StatusFound)
		},
	}
	tools := []struct {
		name string
		args map[string]any
	}{
		{"govlk_list_categories", nil},
		{"govlk_list_services", map[string]any{"category": "cizreg"}},
		{"govlk_list_eservices", map[string]any{"query": "police"}},
	}
	for name, handler := range cases {
		r := registry(t, clientFor(t, handler))
		for _, tool := range tools {
			if _, err := r.Call(context.Background(), tool.name, tool.args); err == nil {
				t.Errorf("%s %s: no error", name, tool.name)
			}
		}
	}

	offline := govlk.NewClient(&http.Client{Transport: roundTripFunc(func(*http.Request) (*http.Response, error) { return nil, errors.New("offline") })})
	if _, err := offline.ListEServices(context.Background(), "", "en", 0); err == nil {
		t.Fatal("network error not reported")
	}
}

func TestRedirectWithinGovLKIsFollowed(t *testing.T) {
	home, err := os.ReadFile("testdata/home.html")
	if err != nil {
		t.Fatal(err)
	}
	c := clientFor(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/" {
			http.Redirect(w, r, "/index?lang=en", http.StatusFound)
			return
		}
		_, _ = w.Write(home)
	})
	out, err := c.ListCategories(context.Background(), "")
	if err != nil || len(out.Categories) != 12 {
		t.Fatalf("same-host redirect: %+v, %v", out, err)
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestClientCapsTimeout(t *testing.T) {
	if c := govlk.NewClient(&http.Client{Timeout: time.Minute}); c.HTTP.Timeout != 8*time.Second {
		t.Fatalf("timeout = %s", c.HTTP.Timeout)
	}
	if c := govlk.NewClient(nil); c.HTTP.Timeout != 8*time.Second || c.HTTP.CheckRedirect == nil {
		t.Fatal("default client lacks timeout or redirect check")
	}
}

var _ contract.Connector = (*govlk.Connector)(nil)
